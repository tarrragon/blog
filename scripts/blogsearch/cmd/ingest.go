package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"blog/scripts/blogsearch/internal/chunk"
	"blog/scripts/blogsearch/internal/embed"
	"blog/scripts/blogsearch/internal/store"
)

// Ingest builds or updates the index.
//
// By default it is incremental: files whose content hash matches the stored
// one keep their existing chunks and vectors; changed and new files are
// re-chunked and re-embedded; files no longer under -content are dropped.
// A full rebuild happens when there is no index, when -full is given, or when
// the stored chunker version or model differs from the current one.
func Ingest(args []string) int {
	fs := flag.NewFlagSet("ingest", flag.ExitOnError)
	contentRoot := fs.String("content", "content", "content directory to index")
	outDir := fs.String("out", ".blogsearch", "output directory for index")
	tokenCap := fs.Int("chunk-tokens", 400, "soft token cap per chunk")
	batchSize := fs.Int("batch", 32, "chunks per embedding request")
	full := fs.Bool("full", false, "ignore the existing index and rebuild everything")
	fs.Parse(args)

	start := time.Now()
	if err := embed.Ping(); err != nil {
		fmt.Fprintf(os.Stderr, "ingest: %v\n", err)
		return 1
	}

	files, err := listMarkdown(*contentRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "walk error: %v\n", err)
		return 1
	}

	// Reuse chunks from the existing index when its scheme matches.
	reuse := map[string][]store.Record{}
	oldFiles := map[string]store.FileEntry{}
	mode := "full"
	if !*full {
		if hdr, err := store.LoadHeader(*outDir); err == nil {
			if hdr.ChunkerVersion == chunk.Version && hdr.Model == embed.Model && hdr.Files != nil {
				old, err := store.Load(*outDir)
				if err != nil {
					fmt.Fprintf(os.Stderr, "ingest: existing index unreadable, rebuilding: %v\n", err)
				} else {
					mode = "incremental"
					oldFiles = hdr.Files
					for _, r := range old {
						reuse[r.Meta.Source] = append(reuse[r.Meta.Source], r)
					}
				}
			} else {
				fmt.Printf("index scheme changed (chunker %q→%q, model %q→%q): full rebuild\n",
					hdr.ChunkerVersion, chunk.Version, hdr.Model, embed.Model)
			}
		}
	}
	fmt.Printf("indexing %s (%s, %d files) ...\n", *contentRoot, mode, len(files))

	var records []store.Record
	newFiles := map[string]store.FileEntry{}
	var changed, added, kept int
	var pending []store.Record // chunks waiting for embeddings

	flushPending := func() error {
		for i := 0; i < len(pending); i += *batchSize {
			end := i + *batchSize
			if end > len(pending) {
				end = len(pending)
			}
			texts := make([]string, end-i)
			for j := range texts {
				texts[j] = pending[i+j].Text
			}
			vecs, err := embed.Batch(texts)
			if err != nil {
				return err
			}
			for j := range vecs {
				pending[i+j].Embedding = vecs[j]
			}
		}
		records = append(records, pending...)
		pending = pending[:0]
		return nil
	}

	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "read %s: %v\n", path, err)
			return 1
		}
		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:])
		meta := extractMeta(path, *contentRoot, string(data))

		if prev, ok := oldFiles[meta.source]; ok && prev.Hash == hash {
			if recs, ok := reuse[meta.source]; ok && len(recs) == prev.Chunks {
				records = append(records, recs...)
				newFiles[meta.source] = prev
				kept++
				continue
			}
		}
		if _, ok := oldFiles[meta.source]; ok {
			changed++
		} else {
			added++
		}

		chunks := chunk.Sections(string(data), meta.title, meta.description, *tokenCap)
		for _, c := range chunks {
			pending = append(pending, store.Record{
				Meta: store.ChunkMeta{
					Source:   meta.source,
					Title:    meta.title,
					Section:  meta.section,
					Heading:  c.Heading,
					Tags:     meta.tags,
					ChunkIdx: c.ChunkIdx,
				},
				Text: c.Text,
			})
		}
		newFiles[meta.source] = store.FileEntry{Hash: hash, Chunks: len(chunks)}
		if mode == "incremental" || len(pending) >= *batchSize*8 {
			fmt.Printf("  %s: %d chunks\n", meta.source, len(chunks))
		}
		if len(pending) >= *batchSize*8 {
			if err := flushPending(); err != nil {
				fmt.Fprintf(os.Stderr, "embed error: %v\n", err)
				return 1
			}
		}
	}
	if err := flushPending(); err != nil {
		fmt.Fprintf(os.Stderr, "embed error: %v\n", err)
		return 1
	}

	removed := 0
	for src := range oldFiles {
		if _, ok := newFiles[src]; !ok {
			removed++
			fmt.Printf("  removed: %s\n", src)
		}
	}

	hdr := store.Header{ChunkerVersion: chunk.Version, Model: embed.Model, Files: newFiles}
	if err := store.Save(*outDir, records, hdr); err != nil {
		fmt.Fprintf(os.Stderr, "save error: %v\n", err)
		return 1
	}

	fmt.Printf("done (%s): %d files [kept %d, changed %d, added %d, removed %d], %d chunks in %.1fs → %s/\n",
		mode, len(files), kept, changed, added, removed, len(records), time.Since(start).Seconds(), *outDir)
	return 0
}

func listMarkdown(root string) ([]string, error) {
	var files []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.HasSuffix(path, ".md") {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}

type fileMeta struct {
	source      string
	title       string
	description string
	section     string
	tags        []string
}

func extractMeta(path, contentRoot, text string) fileMeta {
	rel, _ := filepath.Rel(contentRoot, path)
	rel = filepath.ToSlash(rel)
	parts := strings.SplitN(rel, "/", 2)
	section := ""
	if len(parts) > 1 {
		section = parts[0]
	}

	title := strings.TrimSuffix(filepath.Base(path), ".md")
	var description string

	lines := strings.SplitN(text, "\n", 40)
	inFront := false
	var tags []string
	for _, line := range lines {
		if line == "---" {
			if inFront {
				break
			}
			inFront = true
			continue
		}
		if !inFront {
			continue
		}
		switch {
		case strings.HasPrefix(line, "title:"):
			if t := unquote(strings.TrimPrefix(line, "title:")); t != "" {
				title = t
			}
		case strings.HasPrefix(line, "description:"):
			description = unquote(strings.TrimPrefix(line, "description:"))
		case strings.HasPrefix(line, "tags:"):
			tagLine := strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "tags:")), "[]")
			for _, tag := range strings.Split(tagLine, ",") {
				if tag = unquote(tag); tag != "" {
					tags = append(tags, tag)
				}
			}
		}
	}

	return fileMeta{source: rel, title: title, description: description, section: section, tags: tags}
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "\"'")
	return s
}
