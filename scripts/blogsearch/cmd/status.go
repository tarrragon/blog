package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"blog/scripts/blogsearch/internal/chunk"
	"blog/scripts/blogsearch/internal/embed"
	"blog/scripts/blogsearch/internal/store"
)

// Status prints index stats and, when -content is given, how far the index
// is behind the content directory. Exit codes: 0 up to date, 1 error or no
// index, 3 index exists but is stale (content changed, or the scheme differs
// and only a full rebuild can update it).
func Status(args []string) int {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	indexDir := fs.String("index", ".blogsearch", "index directory")
	contentRoot := fs.String("content", "", "content directory to compare against (optional)")
	fs.Parse(args)

	if err := embed.Ping(); err != nil {
		fmt.Printf("ollama:     %v\n", err)
	} else {
		fmt.Printf("ollama:     ok (%s, %s)\n", embed.BaseURL, embed.Model)
	}

	idx, err := store.LoadHeader(*indexDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "no index found at %s\n", *indexDir)
		return 1
	}

	metaPath := filepath.Join(*indexDir, "meta.json")
	info, _ := os.Stat(metaPath)
	vecInfo, _ := os.Stat(filepath.Join(*indexDir, "vectors.bin"))

	fmt.Printf("index:      %s/\n", *indexDir)
	fmt.Printf("  chunks:   %d (dim %d)\n", idx.Count, idx.Dim)
	fmt.Printf("  files:    %d\n", len(idx.Files))
	fmt.Printf("  scheme:   chunker %q, model %q\n", idx.ChunkerVersion, idx.Model)
	if vecInfo != nil {
		fmt.Printf("  vectors:  %.1f MB\n", float64(vecInfo.Size())/(1024*1024))
	}
	if info != nil {
		fmt.Printf("  updated:  %s\n", info.ModTime().Format("2006-01-02 15:04:05"))
	}

	if *contentRoot == "" {
		return 0
	}

	if schemeDiffers(idx) {
		fmt.Printf("stale:      scheme differs from this binary (chunker %q, model %q): needs full rebuild (make -C scripts/blogsearch rebuild)\n",
			chunk.Version, embed.Model)
		return 3
	}

	files, err := listMarkdown(*contentRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "walk error: %v\n", err)
		return 1
	}
	seen := map[string]bool{}
	var changed, added int
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "read %s: %v\n", path, err)
			return 1
		}
		rel, _ := filepath.Rel(*contentRoot, path)
		rel = filepath.ToSlash(rel)
		seen[rel] = true
		sum := sha256.Sum256(data)
		prev, ok := idx.Files[rel]
		switch {
		case !ok:
			added++
		case prev.Hash != hex.EncodeToString(sum[:]):
			changed++
		}
	}
	removed := 0
	for src := range idx.Files {
		if !seen[src] {
			removed++
		}
	}
	fmt.Printf("content:    %d files [changed %d, added %d, removed %d]\n", len(files), changed, added, removed)
	if changed+added+removed > 0 {
		return 3
	}
	return 0
}
