// blogmcp 讓 MCP client（Claude Code、agy、Muse Code 這類本機 agent）查 Tarragon 的 blog。
// 資料是網站建站時輸出的 JSON（layouts/index.mcp.json），從網站下載後快取在本機，
// 檢索在本機跑（BM25），不需要 Ollama 或任何伺服器。
//
// 用法：
//
//	blogmcp [flags] serve              以 stdio MCP server 執行（給 MCP client 設定用）
//	blogmcp [flags] search <query...>  在終端機測試搜尋
//	blogmcp [flags] read <url> [heading]
//	blogmcp [flags] topics [folder]
//	blogmcp [flags] sync               下載或更新快取，印出筆數
//
// flags：-base 網站根網址；-dir 改讀本機建好的網站目錄（hugo -d 的輸出），測試未部署的資料用；
// -cache 快取目錄。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	fs := flag.NewFlagSet("blogmcp", flag.ExitOnError)
	base := fs.String("base", "https://tarrragon.github.io/blog/", "site root URL")
	dir := fs.String("dir", "", "read a locally built site directory instead of downloading")
	cache := fs.String("cache", defaultCacheDir(), "cache directory for downloaded data")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: blogmcp [flags] serve | search <query> | read <url> [heading] | topics [folder] | sync")
		fs.PrintDefaults()
	}
	fs.Parse(os.Args[1:])
	args := fs.Args()
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	src := &Source{Base: *base, Dir: *dir, CacheDir: *cache}

	if cmd == "serve" {
		if err := NewServer(src).Serve(os.Stdin); err != nil {
			fmt.Fprintf(os.Stderr, "blogmcp: %v\n", err)
			os.Exit(1)
		}
		return
	}

	l, err := src.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "blogmcp: %v\n", err)
		os.Exit(1)
	}
	ix := BuildIndex(l)
	var out string
	switch cmd {
	case "sync":
		out = fmt.Sprintf("%d pages, %d sections, %d shard(s) downloaded, data built %s, stale=%v\n",
			len(ix.Pages), len(ix.Secs), l.Fetched, ix.Generated, ix.Stale)
	case "search":
		out, err = toolSearch(ix, strings.Join(args, " "), "", defaultLimit)
	case "read":
		if len(args) == 0 {
			err = fmt.Errorf("read needs a URL")
			break
		}
		h := ""
		if len(args) > 1 {
			h = strings.Join(args[1:], " ")
		}
		out, err = toolRead(ix, args[0], h, 0, defaultMaxChars)
	case "topics":
		out, err = toolTopics(ix, strings.Join(args, "/"))
	default:
		fs.Usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "blogmcp: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(out)
}

func defaultCacheDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "blogmcp")
	}
	return filepath.Join(d, "blogmcp")
}
