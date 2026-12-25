package ai

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// A minimal MCP server (streamable HTTP, JSON responses) on 127.0.0.1. AI
// programs started by CirSSH (Claude Code) reach CirSSH's tools through it;
// each conversation has its own bearer token, and a tool call blocks until
// CirSSH has handled it (which may include waiting for the user's approval).

// mcpHandler handles the tool calls of one conversation.
type mcpHandler interface {
	mcpTools() []ToolSpec
	mcpCall(ctx context.Context, name string, args json.RawMessage) (string, bool)
}

type mcpServer struct {
	url  string
	mu   sync.Mutex
	byTo map[string]mcpHandler
}

var (
	mcpOnce sync.Once
	mcpSrv  *mcpServer
	mcpErr  error
)

// bridge returns the process-wide MCP server, starting it on first use.
func bridge() (*mcpServer, error) {
	mcpOnce.Do(func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			mcpErr = err
			return
		}
		s := &mcpServer{url: "http://" + ln.Addr().String() + "/mcp", byTo: map[string]mcpHandler{}}
		hs := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
		go hs.Serve(ln)
		mcpSrv = s
	})
	return mcpSrv, mcpErr
}

func newToken() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *mcpServer) register(h mcpHandler) string {
	t := newToken()
	s.mu.Lock()
	s.byTo[t] = h
	s.mu.Unlock()
	return t
}

func (s *mcpServer) unregister(token string) {
	s.mu.Lock()
	delete(s.byTo, token)
	s.mu.Unlock()
}

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *mcpServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/mcp" {
		http.NotFound(w, r)
		return
	}
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.mu.Lock()
	h := s.byTo[tok]
	s.mu.Unlock()
	if !ok || h == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodPost:
	case http.MethodDelete:
		w.WriteHeader(http.StatusOK)
		return
	default: // no server-sent stream
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req rpcReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&req); err != nil {
		writeRPC(w, nil, nil, &rpcErr{-32700, "parse error"})
		return
	}
	if len(req.ID) == 0 || string(req.ID) == "null" { // a notification
		w.WriteHeader(http.StatusAccepted)
		return
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		writeRPC(w, req.ID, map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "cirssh", "version": "1.0"},
			"instructions":    "Tools that act on the SSH server the user is connected to in CirSSH.",
		}, nil)
	case "ping":
		writeRPC(w, req.ID, map[string]any{}, nil)
	case "tools/list":
		var tools []map[string]any
		for _, t := range h.mcpTools() {
			tools = append(tools, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": schema(t.Properties)})
		}
		writeRPC(w, req.ID, map[string]any{"tools": tools}, nil)
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
			writeRPC(w, req.ID, nil, &rpcErr{-32602, "invalid params"})
			return
		}
		if len(p.Arguments) == 0 {
			p.Arguments = json.RawMessage("{}")
		}
		text, isErr := h.mcpCall(r.Context(), p.Name, p.Arguments)
		writeRPC(w, req.ID, map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
			"isError": isErr,
		}, nil)
	default:
		writeRPC(w, req.ID, nil, &rpcErr{-32601, "method not found: " + req.Method})
	}
}

func writeRPC(w http.ResponseWriter, id json.RawMessage, result any, e *rpcErr) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	resp := map[string]any{"jsonrpc": "2.0", "id": id}
	if e != nil {
		resp["error"] = e
	} else {
		resp["result"] = result
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
