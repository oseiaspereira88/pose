package mcpserver

import (
	"github.com/harne8/pose-mcp/internal/core"

	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// handleAdminRefresh forces an immediate roots rescan (portal-workspace-scale),
// so a project onboarded/reindexed by the Conductor is discoverable without
// waiting for the next on-miss rescan.
func (s *Server) handleAdminRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	s.roots.Refresh()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]int{"projects": len(s.roots.Projects())})
}

// Handler returns the HTTP surface: POST /mcp request/response, GET /mcp SSE
// endpoint, /healthz, and POST /admin/refresh (gated by its own adminToken,
// independent of the general MCP bearer token).
func (s *Server) Handler(token, adminToken string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", s.handleMCP)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("/admin/refresh", AdminTokenAuth(adminToken, http.HandlerFunc(s.handleAdminRefresh)))
	return TokenAuth(token, mux)
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.handleSSE(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
		return
	}
	// Notifications (no id) are acknowledged without a body.
	if len(req.ID) == 0 || string(req.ID) == "null" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	switch req.Method {
	case "initialize":
		w.Header().Set("Mcp-Session-Id", fmt.Sprintf("session_%d", core.SystemClock().Now().UnixNano()))
		writeRPC(w, result(req.ID, map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": serverName, "version": serverVersion},
		}))
	case "ping":
		writeRPC(w, result(req.ID, map[string]any{}))
	case "tools/list":
		writeRPC(w, result(req.ID, map[string]any{"tools": toolDefinitions()}))
	case "tools/call":
		writeRPC(w, s.callTool(r.Context(), r, req))
	default:
		writeRPC(w, errorResp(req.ID, -32601, fmt.Sprintf("method %q not found", req.Method)))
	}
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		http.Error(w, "GET /mcp requires Accept: text/event-stream", http.StatusNotAcceptable)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32603, Message: "streaming not supported"}})
		return
	}
	sessionID := r.Header.Get("Mcp-Session-Id")
	if sessionID == "" {
		sessionID = fmt.Sprintf("session_%d", core.SystemClock().Now().UnixNano())
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Mcp-Session-Id", sessionID)
	w.WriteHeader(http.StatusOK)

	store := s.cursorStore()
	ctx := r.Context()

	// Streamable HTTP resumption (pose-mcp-enterprise-hardening): a client
	// reconnecting with Last-Event-ID gets everything it missed replayed
	// before the stream resumes live — the whole reason the cursor exists.
	// A missing/unparseable header is treated as "nothing to resume from"
	// (afterID=0), not an error: this is the same path a brand-new
	// connection takes.
	afterID := int64(0)
	if last := r.Header.Get("Last-Event-ID"); last != "" {
		if parsed, err := strconv.ParseInt(last, 10, 64); err == nil {
			afterID = parsed
		}
	}
	if missed, err := store.Since(ctx, sessionID, afterID); err == nil {
		for _, ev := range missed {
			writeSSEEvent(w, ev)
			afterID = ev.ID
		}
		if len(missed) > 0 {
			flusher.Flush()
		}
	}

	if err := s.emitSSE(ctx, w, sessionID, "endpoint", map[string]any{"uri": "/mcp", "session_id": sessionID}); err == nil {
		flusher.Flush()
	}

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.emitSSE(ctx, w, sessionID, "ping", map[string]any{"session_id": sessionID, "ts": core.SystemClock().Now().UTC().Format(time.RFC3339Nano)}); err == nil {
				flusher.Flush()
			}
		}
	}
}

// emitSSE appends event to sessionID's cursor log (assigning it its
// resumption ID) and writes it to w with that ID attached — the same event
// a reconnecting client would receive via replay, written once.
func (s *Server) emitSSE(ctx context.Context, w http.ResponseWriter, sessionID, event string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ev, err := s.cursorStore().Append(ctx, sessionID, event, data)
	if err != nil {
		// A store failure (e.g. Redis briefly unreachable) must not stop
		// the heartbeat itself — write without a resumption ID rather than
		// drop the client. The Restrição is "cursor durável quando Redis
		// habilitado", not "stream must halt if the store hiccups".
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
		return nil
	}
	writeSSEEvent(w, ev)
	return nil
}

func writeSSEEvent(w http.ResponseWriter, ev StreamEvent) {
	fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.ID, ev.Name, ev.Data)
}

// ServeStdio runs the MCP server over stdin/stdout (one JSON-RPC message per
// line). All diagnostic output goes to stderr. This is the transport for
// claude-native (subprocess) deployments — no HTTP daemon needed.
//
// Reading stdin blocks until a line or EOF arrives, so it runs apart from the
// loop: the loop must answer a cancelled context — SIGTERM, Ctrl+C — while
// idle, not when the next request happens to arrive. Checking the context
// only after a read left the server running after SIGTERM and closed the next
// request unanswered (spec pose-stdio-server-honours-sigterm). A requested
// shutdown returns nil: it is not a failure.
func (s *Server) ServeStdio(ctx context.Context) error {
	enc := json.NewEncoder(os.Stdout)
	lines := make(chan []byte)
	readErr := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 4*1024*1024), 4*1024*1024)
		for scanner.Scan() {
			line := append([]byte(nil), scanner.Bytes()...)
			select {
			case lines <- line:
			case <-ctx.Done():
				return
			}
		}
		readErr <- scanner.Err()
		close(lines)
	}()
	for {
		var raw []byte
		select {
		case <-ctx.Done():
			return nil
		case next, ok := <-lines:
			if !ok {
				return <-readErr
			}
			raw = next
		}
		line := bytes.TrimSpace(raw)
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		// Notifications (no id) require no response per JSON-RPC spec.
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}
		_ = enc.Encode(s.dispatchRPC(ctx, req))
	}
}
