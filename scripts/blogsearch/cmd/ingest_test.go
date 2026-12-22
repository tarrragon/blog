package cmd

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"blog/scripts/blogsearch/internal/embed"
	"blog/scripts/blogsearch/internal/store"
)

// fakeOllama serves embeddings derived from the text's hash, so equal texts
// get equal vectors and different texts get different ones. It returns a
// counter of the texts embedded so far.
func fakeOllama(t *testing.T) *int {
	t.Helper()
	embedded := new(int)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tags", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"models": []map[string]string{{"name": embed.Model}}})
	})
	mux.HandleFunc("/api/embed", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input []string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode embed request: %v", err)
		}
		*embedded += len(req.Input)
		out := make([][]float64, len(req.Input))
		for i, text := range req.Input {
			for _, b := range sha256.Sum256([]byte(text)) {
				out[i] = append(out[i], float64(b))
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"embeddings": out})
	})
	srv := httptest.NewServer(mux)
	old := embed.BaseURL
	embed.BaseURL = srv.URL
	t.Cleanup(func() { embed.BaseURL = old; srv.Close() })
	return embedded
}

func write(t *testing.T, root, name, text string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ingest(t *testing.T, want int, args ...string) {
	t.Helper()
	if got := Ingest(args); got != want {
		t.Fatalf("Ingest(%q) = %d, want %d", args, got, want)
	}
}

func load(t *testing.T, dir string) ([]store.Record, map[string]store.FileEntry) {
	t.Helper()
	recs, err := store.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	idx, err := store.LoadHeader(dir)
	if err != nil {
		t.Fatal(err)
	}
	return recs, idx.Files
}

const article = "---\ntitle: T\n---\nintro\n\n## A\n\nbody\n"

func TestIncrementalMatchesFull(t *testing.T) {
	fakeOllama(t)
	content, inc, full := t.TempDir(), filepath.Join(t.TempDir(), "inc"), filepath.Join(t.TempDir(), "full")
	for _, name := range []string{"a.md", "b.md", "sec/c.md"} {
		write(t, content, name, article+name)
	}
	write(t, content, "empty.md", "---\ntitle: E\n---\n")
	ingest(t, 0, "-full", "-content", content, "-out", inc)

	write(t, content, "a.md", article+"changed\n\n## New\n\ntext\n")
	write(t, content, "sec/new.md", article+"new")
	if err := os.Rename(filepath.Join(content, "b.md"), filepath.Join(content, "moved.md")); err != nil {
		t.Fatal(err)
	}
	if got := Status([]string{"-index", inc, "-content", content}); got != 3 {
		t.Errorf("Status before update = %d, want 3", got)
	}
	ingest(t, 0, "-content", content, "-out", inc)
	if got := Status([]string{"-index", inc, "-content", content}); got != 0 {
		t.Errorf("Status after update = %d, want 0", got)
	}
	ingest(t, 0, "-full", "-content", content, "-out", full)

	incRecs, incFiles := load(t, inc)
	fullRecs, fullFiles := load(t, full)
	if !reflect.DeepEqual(incFiles, fullFiles) {
		t.Errorf("files differ:\nincremental %v\nfull        %v", incFiles, fullFiles)
	}
	if len(incRecs) != len(fullRecs) || !reflect.DeepEqual(byChunk(incRecs), byChunk(fullRecs)) {
		t.Errorf("records differ:\nincremental %v\nfull        %v", incRecs, fullRecs)
	}
}

// byChunk keys records by source and chunk index: an incremental ingest writes
// kept files before re-embedded ones, so the stored order differs from a full one.
func byChunk(recs []store.Record) map[string]store.Record {
	out := map[string]store.Record{}
	for _, r := range recs {
		out[fmt.Sprintf("%s#%d", r.Meta.Source, r.Meta.ChunkIdx)] = r
	}
	return out
}

func TestIncrementalEmbedsOnlyChangedFiles(t *testing.T) {
	embedded := fakeOllama(t)
	content, index := t.TempDir(), filepath.Join(t.TempDir(), "index")
	write(t, content, "a.md", article)
	write(t, content, "b.md", article+"b")
	ingest(t, 0, "-full", "-content", content, "-out", index)

	*embedded = 0
	ingest(t, 0, "-content", content, "-out", index)
	if *embedded != 0 {
		t.Errorf("unchanged content: embedded %d texts, want 0", *embedded)
	}
	write(t, content, "b.md", article+"b changed")
	ingest(t, 0, "-content", content, "-out", index)
	if *embedded != 2 { // the intro chunk and the "A" chunk of b.md
		t.Errorf("one changed file: embedded %d texts, want 2", *embedded)
	}
}

// Without -full, ingest must not start a full rebuild or touch the index.
func TestIngestStopsWhenFullRebuildNeeded(t *testing.T) {
	fakeOllama(t)
	content, index := t.TempDir(), filepath.Join(t.TempDir(), "index")
	write(t, content, "a.md", article)
	args := []string{"-content", content, "-out", index}

	ingest(t, 3, args...)
	if _, err := os.Stat(index); !os.IsNotExist(err) {
		t.Errorf("ingest without an index created %s", index)
	}

	ingest(t, 0, append([]string{"-full"}, args...)...)
	recs, files := load(t, index)
	if err := store.Save(index, recs, store.Header{ChunkerVersion: "old", Model: embed.Model, Files: files}); err != nil {
		t.Fatal(err)
	}
	ingest(t, 3, args...)
	if idx, _ := store.LoadHeader(index); idx.ChunkerVersion != "old" {
		t.Errorf("index was rewritten: chunker version %q", idx.ChunkerVersion)
	}
}

func TestSaveAcceptsTrailingSlash(t *testing.T) {
	fakeOllama(t)
	content, parent := t.TempDir(), t.TempDir()
	write(t, content, "a.md", article)
	args := []string{"-full", "-content", content, "-out", filepath.Join(parent, "index") + "/"}
	ingest(t, 0, args...)
	ingest(t, 0, args...)
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("leftover directories: %v", entries)
	}
}
