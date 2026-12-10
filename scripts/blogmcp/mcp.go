package main

// MCP 的 stdio 傳輸：stdin 每行一則 JSON-RPC 訊息，回應每行一則寫到 stdout；log 只寫 stderr。
// 只實作工具需要的方法：initialize、ping、tools/list、tools/call。

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

var supportedProtocols = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Server 持有目前的索引。索引在背景載入；載入完成之前的工具呼叫最多等 readyWait。
type Server struct {
	src       *Source
	mu        sync.RWMutex
	ix        *Index
	loadErr   error
	ready     chan struct{}
	lastLoad  time.Time
	reloading bool
	out       *json.Encoder
	outMu     sync.Mutex
}

const (
	readyWait     = 3 * time.Minute
	refreshEvery  = time.Hour
	serverVersion = "0.1.0"
)

func NewServer(src *Source) *Server {
	return &Server{src: src, ready: make(chan struct{}), out: json.NewEncoder(os.Stdout)}
}

func (s *Server) load() {
	l, err := s.src.Load()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloading = false
	s.lastLoad = time.Now()
	if err != nil {
		if s.ix == nil {
			s.loadErr = err
		}
		fmt.Fprintf(os.Stderr, "blogmcp: load failed: %v\n", err)
		return
	}
	ix := BuildIndex(l)
	s.ix, s.loadErr = ix, nil
	fmt.Fprintf(os.Stderr, "blogmcp: index ready: %d pages, %d sections, data built %s, %d shard(s) downloaded\n",
		len(ix.Pages), len(ix.Secs), ix.Generated, l.Fetched)
}

// index 等第一次載入完成，並在上次載入超過 refreshEvery 時在背景重新檢查 manifest。
func (s *Server) index() (*Index, error) {
	select {
	case <-s.ready:
	case <-time.After(readyWait):
		return nil, fmt.Errorf("blog data is still downloading; try again shortly")
	}
	s.mu.Lock()
	ix, err := s.ix, s.loadErr
	if s.src.Dir == "" && !s.reloading && time.Since(s.lastLoad) > refreshEvery {
		s.reloading = true
		go s.load()
	}
	s.mu.Unlock()
	return ix, err
}

func (s *Server) Serve(in io.Reader) error {
	go func() {
		s.load()
		close(s.ready)
	}()
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			s.send(rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
			continue
		}
		if len(req.ID) == 0 {
			continue // notification（例如 notifications/initialized），不回應
		}
		// 只有 tools/call 並行處理（可能要等資料下載）；其餘照收到的順序回應。
		if req.Method == "tools/call" {
			go s.handle(req)
		} else {
			s.handle(req)
		}
	}
	return sc.Err()
}

func (s *Server) handle(req rpcRequest) {
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(req.Params, &p)
		version := supportedProtocols[0]
		for _, v := range supportedProtocols {
			if v == p.ProtocolVersion {
				version = v
			}
		}
		resp.Result = map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "blogmcp", "version": serverVersion},
			"instructions": "Tools for Tarragon's blog (Traditional Chinese technical notes). " +
				"search_blog finds sections, read_section reads one, list_topics browses folders. Cite the URLs in answers.",
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": toolDefs}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = &rpcError{-32602, "invalid params"}
			break
		}
		resp.Result = s.call(p.Name, p.Arguments)
	default:
		resp.Error = &rpcError{-32601, "method not found: " + req.Method}
	}
	s.send(resp)
}

// call 的錯誤以 isError 的工具結果回傳，不用 JSON-RPC error：模型看得到錯誤訊息，才能改參數重試。
func (s *Server) call(name string, args map[string]any) map[string]any {
	text, err := func() (string, error) {
		ix, err := s.index()
		if err != nil {
			return "", err
		}
		return callTool(ix, name, args)
	}()
	if err != nil {
		return map[string]any{"content": []map[string]any{{"type": "text", "text": "Error: " + err.Error()}}, "isError": true}
	}
	return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
}

func (s *Server) send(r rpcResponse) {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	if err := s.out.Encode(r); err != nil {
		fmt.Fprintf(os.Stderr, "blogmcp: write response: %v\n", err)
	}
}
