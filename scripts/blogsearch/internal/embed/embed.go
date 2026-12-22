package embed

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

var (
	BaseURL = "http://localhost:11434"
	Model   = "nomic-embed-text"
	client  = &http.Client{Timeout: 300 * time.Second}
)

type batchRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
	// Truncate asks Ollama to cut inputs longer than the model's context. It
	// does not cover every input: Ollama 0.23.2 cuts long ASCII text but still
	// answers 400 to 2047 or more Chinese characters, so the chunker's cap is
	// what keeps chunks within the context.
	Truncate bool `json:"truncate"`
}

type batchResponse struct {
	Embeddings [][]float64 `json:"embeddings"`
}

// Text embeds a single string.
func Text(text string) ([]float32, error) {
	vecs, err := Batch([]string{text})
	if err != nil {
		return nil, err
	}
	return vecs[0], nil
}

// Batch embeds several strings in one request to Ollama's /api/embed.
func Batch(texts []string) ([][]float32, error) {
	body, err := json.Marshal(batchRequest{Model: Model, Input: texts, Truncate: true})
	if err != nil {
		return nil, err
	}

	resp, err := client.Post(BaseURL+"/api/embed", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("ollama embed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("ollama embed: status %d: %s", resp.StatusCode, bytes.TrimSpace(msg))
	}

	var r batchResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	if len(r.Embeddings) != len(texts) {
		return nil, fmt.Errorf("ollama embed: got %d embeddings for %d inputs", len(r.Embeddings), len(texts))
	}

	out := make([][]float32, len(r.Embeddings))
	for i, e := range r.Embeddings {
		v := make([]float32, len(e))
		for j, x := range e {
			v[j] = float32(x)
		}
		out[i] = v
	}
	return out, nil
}

// Ping reports whether Ollama answers and has the embedding model.
func Ping() error {
	resp, err := client.Get(BaseURL + "/api/tags")
	if err != nil {
		return fmt.Errorf("ollama not reachable at %s: %w", BaseURL, err)
	}
	defer resp.Body.Close()
	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tags); err != nil {
		return fmt.Errorf("ollama tags: %w", err)
	}
	for _, m := range tags.Models {
		if m.Name == Model || m.Name == Model+":latest" {
			return nil
		}
	}
	return fmt.Errorf("ollama has no model %q (run: ollama pull %s)", Model, Model)
}
