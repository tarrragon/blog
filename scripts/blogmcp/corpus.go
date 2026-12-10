package main

// 讀網站建站時輸出的資料檔（layouts/index.mcp.json 產生）：/mcp.json 是 manifest，
// 每個第一層 section 一份分片，分片的網址帶內容雜湊。下載過的分片存在快取目錄，
// 網址沒變就不重抓，所以 blog 推送之後只有改到的 section 要重新下載。

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// dataVersion 是這支程式讀得懂的資料格式版本，跟模板輸出的 version 對照。
const dataVersion = 1

type Manifest struct {
	Version   int        `json:"version"`
	Generated string     `json:"generated"`
	Base      string     `json:"base"`
	Shards    []ShardRef `json:"shards"`
}

type ShardRef struct {
	Section string `json:"section"`
	URL     string `json:"url"`
	Pages   int    `json:"pages"`
}

type Heading struct {
	ID    string `json:"id"`
	Title string `json:"t"`
}

type Page struct {
	URL         string    `json:"u"` // RelPermalink，例如 /blog/llm/knowledge-cards/sandbox/
	File        string    `json:"f"` // content/ 底下的原始檔路徑
	Kind        string    `json:"k"` // page 或 section
	Title       string    `json:"t"`
	Description string    `json:"d"`
	Tags        []string  `json:"g"`
	H2          []Heading `json:"h"`
	Markdown    string    `json:"m"`
}

type Shard struct {
	Version int    `json:"version"`
	Section string `json:"section"`
	Pages   []Page `json:"pages"`
}

// Source 決定資料從哪裡來：Dir 不是空的時讀本機建好的網站（hugo -d 的輸出目錄），
// 否則從 Base 下載並存進 CacheDir。
type Source struct {
	Base     string
	Dir      string
	CacheDir string
	client   *http.Client
}

// Loaded 是一次載入的結果。Stale 為 true 代表這次抓不到 manifest，用的是快取裡上一次的版本。
type Loaded struct {
	Manifest Manifest
	Shards   []Shard
	Stale    bool
	Fetched  int // 這次實際下載的分片數
}

func (s *Source) Load() (*Loaded, error) {
	if s.client == nil {
		s.client = &http.Client{Timeout: 5 * time.Minute}
	}
	if s.Dir != "" {
		return s.loadDir()
	}
	return s.loadRemote()
}

func (s *Source) loadDir() (*Loaded, error) {
	raw, err := os.ReadFile(filepath.Join(s.Dir, "mcp.json"))
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	m, err := parseManifest(raw)
	if err != nil {
		return nil, err
	}
	basePath := sitePath(m.Base)
	out := &Loaded{Manifest: m}
	for _, ref := range m.Shards {
		rel := strings.TrimPrefix(ref.URL, basePath)
		b, err := os.ReadFile(filepath.Join(s.Dir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, fmt.Errorf("read shard %s: %w", ref.Section, err)
		}
		sh, err := parseShard(b)
		if err != nil {
			return nil, fmt.Errorf("shard %s: %w", ref.Section, err)
		}
		out.Shards = append(out.Shards, sh)
	}
	return out, nil
}

func (s *Source) loadRemote() (*Loaded, error) {
	shardDir := filepath.Join(s.CacheDir, "shards")
	if err := os.MkdirAll(shardDir, 0o755); err != nil {
		return nil, err
	}
	manifestCache := filepath.Join(s.CacheDir, "mcp.json")

	out := &Loaded{}
	raw, err := s.get(strings.TrimSuffix(s.Base, "/") + "/mcp.json")
	if err != nil {
		cached, cerr := os.ReadFile(manifestCache)
		if cerr != nil {
			return nil, fmt.Errorf("fetch manifest: %w (no cached copy)", err)
		}
		fmt.Fprintf(os.Stderr, "blogmcp: fetch manifest failed, using cached copy: %v\n", err)
		raw = cached
		out.Stale = true
	}
	m, err := parseManifest(raw)
	if err != nil {
		return nil, err
	}
	out.Manifest = m

	keep := map[string]bool{}
	for _, ref := range m.Shards {
		name := path.Base(ref.URL)
		keep[name] = true
		local := filepath.Join(shardDir, name)
		b, err := os.ReadFile(local)
		if err != nil {
			if out.Stale {
				return nil, fmt.Errorf("shard %s not in cache and site unreachable", ref.Section)
			}
			b, err = s.get(resolve(s.Base, ref.URL))
			if err != nil {
				return nil, fmt.Errorf("fetch shard %s: %w", ref.Section, err)
			}
			if err := writeAtomic(local, b); err != nil {
				return nil, err
			}
			out.Fetched++
		}
		sh, err := parseShard(b)
		if err != nil {
			return nil, fmt.Errorf("shard %s: %w", ref.Section, err)
		}
		out.Shards = append(out.Shards, sh)
	}
	if !out.Stale {
		if err := writeAtomic(manifestCache, raw); err != nil {
			return nil, err
		}
		// 刪掉 manifest 不再列出的舊分片；只動這支程式自己寫進快取目錄的 .json。
		entries, _ := os.ReadDir(shardDir)
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && !keep[e.Name()] {
				os.Remove(filepath.Join(shardDir, e.Name()))
			}
		}
	}
	return out, nil
}

func (s *Source) get(u string) ([]byte, error) {
	resp, err := s.client.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", u, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func parseManifest(raw []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("parse manifest: %w", err)
	}
	if m.Version != dataVersion {
		return m, fmt.Errorf("data version %d, this blogmcp reads version %d: update blogmcp", m.Version, dataVersion)
	}
	if len(m.Shards) == 0 {
		return m, errors.New("manifest lists no shards")
	}
	return m, nil
}

func parseShard(b []byte) (Shard, error) {
	var sh Shard
	if err := json.Unmarshal(b, &sh); err != nil {
		return sh, err
	}
	if sh.Version != dataVersion {
		return sh, fmt.Errorf("data version %d, want %d", sh.Version, dataVersion)
	}
	return sh, nil
}

// sitePath 取網站根目錄的路徑部分（https://host/blog/ → /blog/）。
func sitePath(base string) string {
	u, err := url.Parse(base)
	if err != nil || u.Path == "" {
		return "/"
	}
	return u.Path
}

// siteOrigin 取網站的 scheme 與 host（https://host/blog/ → https://host）。
func siteOrigin(base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func resolve(base, ref string) string {
	b, err := url.Parse(base)
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}

func writeAtomic(p string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(p), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), p)
}
