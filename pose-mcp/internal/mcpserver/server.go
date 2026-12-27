// Package mcpserver implements a minimal MCP server over Streamable HTTP
// (POST /mcp, JSON-RPC 2.0) per ADR-012, exposing the read-only POSE tool
// surface defined by ADR-003. A stdio transport is also available for
// claude-native (subprocess) deployments.
package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	mcpenforce "github.com/harne8/mcp-enforce"
	"github.com/harne8/pose-mcp/internal/observability"
	"github.com/harne8/pose-mcp/internal/pose"
	usagepkg "github.com/harne8/pose-mcp/internal/usage"
	"github.com/harne8/pose-mcp/internal/version"
)

// Reporter is the interface for emitting Conductor run events (external-run-reporters).
// When nil, conductor_run_* tools return a configuration error instead of calling out.
type Reporter interface {
	// OpenRun opens an observed external run and returns the assigned run_id and task_id.
	OpenRun(ctx context.Context, title, specSlug, adapter, origin string) (runID, taskID string, err error)
	// PostEvent appends an event to an open external run.
	PostEvent(ctx context.Context, runID string, evtType string, payload map[string]any, costUSD float64) error
}

const sharedProjectIDDescription = "Optional project to scope the .pose root (multi-project); omit for the default root"

// ConductorClient implements Reporter via the Conductor run reporter HTTP API.
type ConductorClient struct {
	base      string
	projectID string
	token     string
	http      *http.Client
}

// NewConductorClient returns a Reporter that calls the Conductor API at baseURL
// for the given project and bearer token.
func NewConductorClient(baseURL, projectID, token string) *ConductorClient {
	return &ConductorClient{
		base:      strings.TrimRight(baseURL, "/"),
		projectID: projectID,
		token:     token,
		http:      &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *ConductorClient) OpenRun(ctx context.Context, title, specSlug, adapter, origin string) (string, string, error) {
	body, _ := json.Marshal(map[string]string{
		"title":     title,
		"spec_slug": specSlug,
		"adapter":   adapter,
		"origin":    origin,
	})
	resp, err := c.conductorPost(ctx, "/api/v1/projects/"+c.projectID+"/runs", body)
	if err != nil {
		return "", "", err
	}
	return resp["run_id"], resp["task_id"], nil
}

func (c *ConductorClient) PostEvent(ctx context.Context, runID string, evtType string, payload map[string]any, costUSD float64) error {
	body, _ := json.Marshal(map[string]any{
		"type":     evtType,
		"payload":  payload,
		"cost_usd": costUSD,
	})
	_, err := c.conductorPost(ctx, "/api/v1/projects/"+c.projectID+"/runs/"+runID+"/events", body)
	return err
}

func (c *ConductorClient) conductorPost(ctx context.Context, path string, body []byte) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("conductor: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("conductor: %s: %w", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("conductor: %s: HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out map[string]string
	_ = json.Unmarshal(raw, &out)
	return out, nil
}

const (
	protocolVersion = "2025-03-26"
	serverName      = "harne8-pose-mcp"
)

// serverVersion follows the authoritative binary version instead of an
// MCP-local one (spec pose-version-contract): serverInfo.version must match
// `pose version` and the release metadata for the same build.
var serverVersion = version.Version

// The engine package records the version in assessment bindings without
// importing internal/version (spec pose-engine-package-stays-mirrorable).
func init() { pose.EngineVersion = version.Version }

// Server dispatches MCP requests against a POSE store resolved per project_id
// (pose-mcp-multi-project). With a single root it behaves as before.
type Server struct {
	roots          *pose.Roots
	policy         *PolicyGate
	auditor        mcpenforce.Auditor // records allow+deny decisions
	identitySecret []byte             // verifies X-MCP-Execution-Identity (ADR-007); empty = disabled
	reporter       Reporter           // nil = conductor_run_* tools return config error
	harness        HarnessExecutor    // nil = pose_validate_submit returns config error
	delegateRunner DelegateRunner     // nil = the running pose binary (spec pose-delegation-mcp)
	orch           *orchestrator      // safe validation orchestration state (spec pose-safe-validate-orchestration)
	obs            *observability.Provider
	pageGenMu      sync.Mutex
	pageGenMemo    map[string]pageGenEntry
	pageKeyOnce    sync.Once // signs generation-bound query cursors (pose-generation-bound-query-cursors)
	pageKeyValue   []byte
	cursor         CursorStore // resumable SSE event log (pose-mcp-enterprise-hardening); defaults to in-process memory
	runtimeOnce    sync.Once
	startedAt      time.Time
	instanceID     string
}

type mcpTransportContextKey struct{}

type policyInputContextKey struct{}

func withMCPTransport(ctx context.Context, transport string) context.Context {
	return context.WithValue(ctx, mcpTransportContextKey{}, transport)
}

func mcpTransportFromContext(ctx context.Context) string {
	transport, _ := ctx.Value(mcpTransportContextKey{}).(string)
	if transport == "" {
		return "unknown"
	}
	return transport
}

func withPolicyInput(ctx context.Context, input PolicyInput) context.Context {
	return context.WithValue(ctx, policyInputContextKey{}, input)
}

func policyInputFromContext(ctx context.Context) PolicyInput {
	input, _ := ctx.Value(policyInputContextKey{}).(PolicyInput)
	return input
}

func (s *Server) federatedArtifactResolver(ctx context.Context) pose.ArtifactResolver {
	return pose.ArtifactResolver{Roots: s.roots, Authorize: func(projectID string) bool {
		if s.policy == nil {
			return false
		}
		candidate := policyInputFromContext(ctx)
		candidate.ProjectID, candidate.ProjectIDs = projectID, nil
		decision, err := s.policy.Evaluate(ctx, candidate)
		if err != nil {
			decision = mcpenforce.DenyDecision(candidate, "policy_error")
		}
		if s.auditor != nil {
			s.auditor.Record(ctx, decision)
		}
		return decision.Allow
	}}
}

func (s *Server) runtimeMetadata() (time.Time, string) {
	s.runtimeOnce.Do(func() {
		s.startedAt = time.Now().UTC()
		var raw [12]byte
		if _, err := rand.Read(raw[:]); err == nil {
			s.instanceID = "mcp_" + hex.EncodeToString(raw[:])
		} else {
			s.instanceID = fmt.Sprintf("mcp_%d", s.startedAt.UnixNano())
		}
	})
	return s.startedAt, s.instanceID
}

// WithIdentitySecret sets the HMAC secret used to verify the Execution Identity
// token (ADR-007). Empty disables identity binding (the header is ignored).
func (s *Server) WithIdentitySecret(secret []byte) *Server {
	s.identitySecret = secret
	return s
}

// WithReporter enables the Conductor run reporter tools (conductor_run_open,
// conductor_run_event, conductor_run_close). Returns the server for chaining.
func (s *Server) WithReporter(r Reporter) *Server {
	s.reporter = r
	return s
}

// WithHarnessExecutor enables pose_validate_submit by wiring a real Harness
// client (spec pose-safe-validate-orchestration). Without it, an approved
// request can be resolved and approved but never submitted — the same
// "optional tool, clear config error" pattern as WithReporter.
func (s *Server) WithHarnessExecutor(h HarnessExecutor) *Server {
	s.harness = h
	return s
}

// WithObservability wires the opt-in OpenTelemetry provider (spec
// pose-otel-observability). Every server has a working (no-op by default)
// obs field from construction, so this is optional — callers that never
// call it get zero-cost, zero-network tracing/metrics/logging.
func (s *Server) WithObservability(p *observability.Provider) *Server {
	if p != nil {
		s.obs = p
	}
	return s
}

func defaultObservability() *observability.Provider {
	p, _ := observability.Init(context.Background(), observability.Config{})
	return p
}

// WithCursorStore swaps the resumable-SSE event log backing (pose-mcp-
// enterprise-hardening). Every server already has a working in-process
// default from construction (memoryCursorStore) — this is only needed to
// opt into a durable, cross-replica store (redisCursorStore) when running
// with more than one instance. A nil store is a no-op, so callers can pass
// through an optional/conditionally-nil value without a guard.
func (s *Server) WithCursorStore(store CursorStore) *Server {
	if store != nil {
		s.cursor = store
	}
	return s
}

// cursorStore returns s.cursor, falling back to a fresh in-process store for
// a Server constructed as a bare struct literal (test fixtures) rather than
// via New/NewWithRoots — never nil, so call sites need no guard.
func (s *Server) cursorStore() CursorStore {
	if s.cursor != nil {
		return s.cursor
	}
	s.cursor = newMemoryCursorStore()
	return s.cursor
}

// observability returns s.obs, falling back to a shared no-op instance for
// a Server constructed as a bare struct literal (test fixtures) rather
// than via New/NewWithRoots — never nil, so call sites need no guard.
func (s *Server) observability() *observability.Provider {
	if s.obs != nil {
		return s.obs
	}
	return sharedNoopObservability
}

var sharedNoopObservability = defaultObservability()

// New builds a single-root server (legacy / dev): every request resolves to this
// store regardless of project_id only when project_id is empty.
func New(store pose.Store) *Server {
	server := &Server{roots: pose.NewRoots(pose.RootsConfig{DefaultRoot: store.Root}), policy: NewPolicyGate(PolicyConfig{}), auditor: defaultAuditor, orch: newOrchestrator(), obs: defaultObservability(), cursor: newMemoryCursorStore()}
	server.runtimeMetadata()
	return server
}

// NewWithRoots builds a project-aware server backed by a roots registry.
func NewWithRoots(roots *pose.Roots) *Server {
	return NewWithRootsAndPolicy(roots, NewPolicyGate(PolicyConfig{}))
}

// NewWithRootsAndPolicy builds a project-aware server with an explicit policy gate.
func NewWithRootsAndPolicy(roots *pose.Roots, policy *PolicyGate) *Server {
	if policy == nil {
		policy = NewPolicyGate(PolicyConfig{})
	}
	server := &Server{roots: roots, policy: policy, auditor: defaultAuditor, orch: newOrchestrator(), obs: defaultObservability(), cursor: newMemoryCursorStore()}
	server.runtimeMetadata()
	return server
}

// TokenAuth wraps next with Bearer token authentication. When token is empty
// the middleware is a no-op (dev mode). /healthz is always exempt.
func TokenAuth(token string, next http.Handler) http.Handler {
	if token == "" {
		return next
	}
	want := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		got := []byte(r.Header.Get("Authorization"))
		if subtle.ConstantTimeCompare(got, want) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// AdminTokenAuth wraps next with Bearer token authentication for the admin
// surface (portal-workspace-scale). When token is empty the middleware is a
// no-op (dev mode), same shape as TokenAuth but a separate secret so the
// refresh signal isn't gated by whatever token MCP clients carry.
func AdminTokenAuth(token string, next http.Handler) http.Handler {
	if token == "" {
		return next
	}
	want := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("Authorization"))
		if subtle.ConstantTimeCompare(got, want) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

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
		w.Header().Set("Mcp-Session-Id", fmt.Sprintf("session_%d", time.Now().UnixNano()))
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
		sessionID = fmt.Sprintf("session_%d", time.Now().UnixNano())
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
			if err := s.emitSSE(ctx, w, sessionID, "ping", map[string]any{"session_id": sessionID, "ts": time.Now().UTC().Format(time.RFC3339Nano)}); err == nil {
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

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// callTool is the HTTP-aware entry point for tools/call: reads principal and
// project_id from headers before delegating to callToolCtx.
func (s *Server) callTool(ctx context.Context, r *http.Request, req rpcRequest) rpcResponse {
	return s.callToolCtx(withMCPTransport(ctx, "streamable-http"),
		headerValue(r, "X-MCP-Principal", "X-Principal"),
		headerValue(r, "X-MCP-Project", "X-Project-Id", "X-Project-ID"),
		headerValue(r, mcpenforce.IdentityHeader),
		req,
	)
}

// callToolCtx is the transport-agnostic entry point for tools/call.
func (s *Server) callToolCtx(ctx context.Context, principal, projectIDFromHeader, identityToken string, req rpcRequest) rpcResponse {
	var p toolCallParams
	if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
		return errorResp(req.ID, -32602, "invalid tools/call params")
	}
	// A tool call that recorded activity delivers it to the declared sinks
	// as a CLI command does, under the same short deadline; the call's
	// result does not change (spec pose-activity-sink-delivery R2, R4;
	// batch round 23, MCPDelivery5).
	defer deliverRecordedActivity()

	// Opt-in OpenTelemetry signals (spec pose-otel-observability, R1/R2):
	// one span + one duration/outcome measurement per tool call, tagged
	// only with the tool name and its catalog risk class — both fixed,
	// low-cardinality values, never an argument, path or repo name.
	obs := s.observability()
	riskClass := string(catalogGovernance[p.Name].Risk)
	callAttrs := metric.WithAttributes(attribute.String("tool", p.Name))
	ctx, span := obs.Tracer.Start(ctx, p.Name, trace.WithAttributes(
		attribute.String("pose.mcp.tool", p.Name),
		attribute.String("pose.mcp.risk_class", riskClass),
	))
	obs.Instr.InFlight.Add(ctx, 1, callAttrs)
	start := time.Now()
	outcome, logMsg := "ok", "ok"
	defer func() {
		obs.Instr.InFlight.Add(ctx, -1, callAttrs)
		obs.Instr.CallDuration.Record(ctx, float64(time.Since(start).Microseconds())/1000,
			metric.WithAttributes(attribute.String("tool", p.Name), attribute.String("risk_class", riskClass), attribute.String("outcome", outcome)))
		if outcome != "ok" {
			span.SetStatus(codes.Error, outcome)
		}
		obs.Log.Emit(ctx, p.Name, riskClass, outcome, logMsg)
		span.End()
	}()

	projectID := projectIDFromArguments(p.Arguments)
	if projectID == "" {
		projectID = projectIDFromHeader
	}
	policyInput := PolicyInput{
		Principal: principal,
		ProjectID: projectID,
		Method:    req.Method,
		ToolName:  p.Name,
	}
	// Bind the Execution Identity (ADR-007) when a secret is configured: a
	// present-but-invalid token is denied; a valid one populates the scope fields.
	if len(s.identitySecret) > 0 && identityToken != "" {
		id, ierr := mcpenforce.ParseToken(identityToken, s.identitySecret)
		if ierr != nil {
			outcome, logMsg = "policy_denied", "invalid_identity"
			obs.Instr.PolicyDenials.Add(ctx, 1, callAttrs)
			decision := mcpenforce.DenyDecision(policyInput, "invalid_identity")
			s.auditor.Record(ctx, decision)
			return errorRespData(req.ID, -32004, "policy denied", decision.Metadata())
		}
		policyInput = id.Apply(policyInput)
	}
	decision, err := s.policy.Evaluate(ctx, policyInput)
	if err != nil {
		decision = mcpenforce.DenyDecision(policyInput, "policy_error")
	}
	// Auditable trail of every decision — allow and deny — through the shared
	// auditor (pose-mcp-enterprise-hardening): a complete record of who invoked
	// what, with no payload content.
	s.auditor.Record(ctx, decision)
	if !decision.Allow {
		outcome, logMsg = "policy_denied", "policy denied"
		obs.Instr.PolicyDenials.Add(ctx, 1, callAttrs)
		return errorRespData(req.ID, -32004, "policy denied", decision.Metadata())
	}
	// Carry the verified Execution Identity (if any) to dispatch so tools
	// that require explicit authorization beyond the server's default
	// policy mode — pose_validate_approve/submit (spec
	// pose-safe-validate-orchestration R2) — can enforce it per-call. By
	// this point any presented identity is guaranteed valid and unexpired
	// (PolicyGate.Evaluate denies otherwise); RunID is empty when no
	// identity was presented or identity binding is unconfigured.
	ctx = withCallerIdentity(ctx, policyInput.RunID, policyInput.Scopes)
	ctx = withPolicyInput(ctx, policyInput)
	out, err := s.dispatch(ctx, p.Name, p.Arguments)
	if err != nil {
		outcome = "error"
		logMsg = observability.Message(err.Error())
		span.RecordError(err)
		var unknown unknownToolError
		if errors.As(err, &unknown) {
			return errorResp(req.ID, -32602, err.Error())
		}
		// Project selection failures (spec pose-mcp-project-scope-contract
		// R2/R3): distinct, machine-readable error codes carrying only the
		// caller-supplied logical project_id — never the resolved filesystem
		// root — so a client can tell "retry with a known id" apart from
		// "pass project_id, the deployment has more than one project."
		var unknownProj pose.ProjectUnknownError
		var ambiguousProj pose.ProjectAmbiguousError
		var approvalRefusal *pose.ReviewApprovalRefusal
		var inconclusive *pose.GateExecutionError
		var journal *pose.ActionJournalError
		switch {
		case errors.As(err, &journal):
			// A journal that does not read is reported where it breaks, never
			// read around (spec pose-journal-checkpoint-and-lock-recovery R9).
			return result(req.ID, map[string]any{
				"content":           []map[string]any{{"type": "text", "text": err.Error()}},
				"structuredContent": map[string]any{"error_code": "action_journal_invalid", "journal": journal, "next_action": pose.ActionJournalNextAction(journal)},
				"isError":           true,
			})
		case errors.As(err, &inconclusive):
			// A gate subprocess stopped by its deadline or a cancellation has
			// no verdict (spec pose-cli-mcp-operation-results R5): it is an
			// execution error, never passed=false.
			return result(req.ID, map[string]any{
				"content": []map[string]any{{"type": "text", "text": err.Error()}},
				"structuredContent": map[string]any{
					"error_code": "execution_inconclusive", "outcome": pose.OutcomeInconclusive,
					"cause": inconclusive.Cause, "command": inconclusive.Command,
					"partial_output": inconclusive.PartialOutput, "partial_output_complete": false,
					"cleanup": inconclusive.Cleanup,
				},
				"isError": true,
			})
		case errors.As(err, &unknownProj):
			available, truncated := s.authorizedProjectIDs(ctx, policyInput)
			structured := map[string]any{
				"error_code":            "project_unknown",
				"project_id":            unknownProj.ProjectID,
				"available_project_ids": available,
				"remediation": map[string]any{
					"action":       "reload_or_restart_connection",
					"context_tool": "pose_mcp_context",
					"retry_with":   "an authorized project_id returned by pose_mcp_context",
				},
			}
			if truncated {
				structured["available_project_ids_truncated"] = true
			}
			return result(req.ID, map[string]any{
				"content":           []map[string]any{{"type": "text", "text": err.Error()}},
				"structuredContent": structured,
				"isError":           true,
			})
		case errors.As(err, &approvalRefusal):
			// The domain writer's typed approval refusal, the same blockers
			// every channel receives (spec pose-review-approval-domain-preflight).
			return result(req.ID, map[string]any{
				"content":           []map[string]any{{"type": "text", "text": err.Error()}},
				"structuredContent": map[string]any{"error_code": "review_approval_refused", "bundle_id": approvalRefusal.BundleID, "blockers": approvalRefusal.Blockers, "recorded": false},
				"isError":           true,
			})
		case errors.As(err, &ambiguousProj):
			return result(req.ID, map[string]any{
				"content":           []map[string]any{{"type": "text", "text": err.Error()}},
				"structuredContent": map[string]any{"error_code": "project_ambiguous", "reason": ambiguousProj.Reason},
				"isError":           true,
			})
		}
		// Tool execution failures are results with isError=true (MCP spec),
		// so the model can read the cause and adapt.
		return result(req.ID, map[string]any{
			"content": []map[string]any{{"type": "text", "text": err.Error()}},
			"isError": true,
		})
	}
	pretty, merr := json.MarshalIndent(out, "", "  ")
	if merr != nil {
		outcome, logMsg = "error", "internal error encoding tool result"
		return errorResp(req.ID, -32603, "internal error encoding tool result")
	}
	return result(req.ID, map[string]any{
		"content":           []map[string]any{{"type": "text", "text": string(pretty)}},
		"structuredContent": out,
		"isError":           false,
	})
}

// dispatchRPC handles one JSON-RPC request without any HTTP context.
// Used by ServeStdio for the stdio transport.
func (s *Server) dispatchRPC(ctx context.Context, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return result(req.ID, map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": serverName, "version": serverVersion},
		})
	case "ping":
		return result(req.ID, map[string]any{})
	case "tools/list":
		return result(req.ID, map[string]any{"tools": toolDefinitions()})
	case "tools/call":
		return s.callToolCtx(withMCPTransport(ctx, "stdio"), "", "", "", req)
	default:
		return errorResp(req.ID, -32601, fmt.Sprintf("method %q not found", req.Method))
	}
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

type unknownToolError struct{ name string }

func (e unknownToolError) Error() string { return fmt.Sprintf("unknown tool %q", e.name) }

func (s *Server) dispatch(ctx context.Context, name string, args json.RawMessage) (out any, err error) {
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	// Conductor reporter tools don't need a POSE store — handle them first.
	switch name {
	case "conductor_run_open", "conductor_run_event", "conductor_run_close":
		return s.dispatchReporter(ctx, name, args)
	}
	// Safe validation orchestration (spec pose-safe-validate-orchestration):
	// approve/submit/status/cancel act on an already-resolved request_id and
	// need no POSE store of their own — only pose_validate_request does.
	switch name {
	case "pose_validate_approve", "pose_validate_submit", "pose_validate_status", "pose_validate_cancel":
		return s.dispatchValidateOrchestration(ctx, name, args)
	}
	// Active connection context is intentionally handled before StoreFor. Its
	// purpose is to diagnose an absent, ambiguous or stale selection, so making
	// it depend on successful project resolution would reproduce the failure it
	// is meant to explain.
	if name == "pose_mcp_context" {
		return s.dispatchMCPContext(ctx, args)
	}
	// All other tools resolve their store from the optional project_id (multi-project).
	var sel struct {
		ProjectID string `json:"project_id"`
	}
	_ = json.Unmarshal(args, &sel)
	store, err := s.roots.StoreFor(sel.ProjectID)
	if err != nil {
		return nil, err
	}
	// One guard for every tool that reads a project: a layout this engine
	// does not know is refused before any reader or side effect (batch
	// review round 3 of pose-instance-path-resolver, mcp-layout-guard).
	if err := pose.CheckInstanceLayoutVersion(store.Root); err != nil {
		return nil, err
	}
	store.FederatedProjectID = sel.ProjectID
	if store.FederatedProjectID == "" {
		store.FederatedProjectID = s.roots.Context().DefaultProjectID
	}
	storeResolver := s.federatedArtifactResolver(ctx)
	store.FederatedResolver = &storeResolver
	usageStarted := time.Now()
	_, knownUsageTool := catalogGovernance[name]
	if name != "pose_usage" && knownUsageTool {
		defer func() {
			execution := "completed"
			summary := mcpUsageSummary{Semantic: "unknown"}
			if err != nil {
				execution = "error"
			} else {
				summary = summarizeMCPUsage(out)
			}
			_ = usagepkg.Record(store.Root, usagepkg.Observation{
				At: time.Now().UTC(), Tool: name, Surface: "mcp",
				DurationMS:       float64(time.Since(usageStarted).Microseconds()) / 1000,
				ExecutionOutcome: execution, SemanticOutcome: summary.Semantic,
				Findings: summary.Findings, FindingCount: summary.FindingCount, FindingsBySeverity: summary.FindingsBySeverity,
				FindingSetComplete: summary.Complete, Scope: canonicalUsageScope(args), Version: serverVersion,
			})
		}()
	}
	switch name {
	case "pose_delegate_start", "pose_delegate_status", "pose_delegate_wait", "pose_delegate_resume", "pose_delegate_handoff":
		return s.dispatchDelegate(ctx, store.Root, name, args)
	case "pose_get_spec":
		var a struct {
			Slug string `json:"slug"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Slug == "" {
			return nil, fmt.Errorf("pose_get_spec: required argument %q missing", "slug")
		}
		return s.getSpecThroughTransferRedirect(ctx, store, a.Slug)
	case "pose_requirement_trace":
		var a struct {
			Slug string `json:"slug"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Slug == "" {
			return nil, fmt.Errorf("pose_requirement_trace: required argument %q missing", "slug")
		}
		spec, err := s.getSpecThroughTransferRedirect(ctx, store, a.Slug)
		if err != nil {
			return nil, err
		}
		trace := pose.ParseRequirementTrace(spec.Body)
		return map[string]any{"slug": spec.Slug, "status": spec.Status, "trace": trace}, nil
	case "pose_spec_transfer_status":
		var a struct {
			OperationID string `json:"operation_id"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.OperationID == "" {
			return nil, fmt.Errorf("pose_spec_transfer_status: required argument %q missing", "operation_id")
		}
		projectID := store.FederatedProjectID
		if projectID == "" {
			projectID = policyInputFromContext(ctx).ProjectID
		}
		if projectID == "" {
			return nil, fmt.Errorf("pose_spec_transfer_status: explicit project_id is required")
		}
		return pose.ReadSpecTransferStatus(store, a.OperationID, projectID)
	case "pose_capability_state":
		assessment, err := store.LoadCapabilityAssessment()
		if err != nil {
			return nil, fmt.Errorf("pose_capability_state: %v", err)
		}
		issues := store.ValidateCapabilityEvidence(assessment)
		if issues == nil {
			issues = []string{}
		}
		ageDays := -1
		if assessed, err := time.Parse("2006-01-02", assessment.AssessedAt); err == nil {
			ageDays = int(time.Since(assessed).Hours() / 24)
		}
		return map[string]any{
			"schema_version":  assessment.SchemaVersion,
			"assessed_at":     assessment.AssessedAt,
			"baseline_commit": assessment.BaselineCommit,
			"method":          assessment.Method,
			"mechanisms":      assessment.Mechanisms,
			"evidence_issues": issues,
			"age_days":        ageDays,
		}, nil
	case "pose_capability_stale":
		// Read-only projection of pending StaleTrigger marks (spec
		// pose-capability-assessment-triggers) — marking/clearing stays a
		// write-layer act (`pose assess snapshot`/`pose assess request`);
		// this tool never mutates the assessment.
		assessment, err := store.LoadCapabilityAssessment()
		if err != nil {
			return nil, fmt.Errorf("pose_capability_stale: %v", err)
		}
		type staleMechanism struct {
			Mechanism string              `json:"mechanism"`
			Triggers  []pose.StaleTrigger `json:"triggers"`
		}
		mechanisms := []staleMechanism{}
		for _, m := range assessment.Mechanisms {
			if len(m.StaleTriggers) == 0 {
				continue
			}
			mechanisms = append(mechanisms, staleMechanism{Mechanism: m.ID, Triggers: m.StaleTriggers})
		}
		return map[string]any{"mechanisms": mechanisms, "count": len(mechanisms)}, nil
	case "pose_docs_state":
		// Read-only projection of `pose docs-check`'s live result (spec
		// pose-docs-governance-contract) — opt-in by presence of
		// .pose/docs.json, same degrade-by-absence contract as
		// pose_capability_state.
		if !store.HasDocsManifest() {
			return map[string]any{"manifest_present": false}, nil
		}
		manifest, err := store.LoadDocsManifest()
		if err != nil {
			return nil, fmt.Errorf("pose_docs_state: %v", err)
		}
		result := store.CheckDocs(ctx, manifest)
		return map[string]any{
			"manifest_present": true,
			"profile":          manifest.Profile,
			"roots":            manifest.Roots,
			"result":           result,
		}, nil
	case "pose_capability_history":
		var a struct {
			Cursor string `json:"cursor"`
			Limit  int    `json:"limit"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_capability_history: invalid arguments")
		}
		if err := requirePositiveLimit("pose_capability_history", args); err != nil {
			return nil, err
		}
		genBefore := s.pageGeneration(store)
		events, err := pose.LoadCapabilityHistory(store.CapabilityHistoryPath())
		if err != nil {
			return nil, fmt.Errorf("pose_capability_history: %v", err)
		}
		effective := pose.EffectiveSnapshots(events)
		if effective == nil {
			effective = []pose.CapabilitySnapshot{}
		}
		page, next, meta, err := pageList(s, store, "pose_capability_history", "", genBefore, effective, contentKeys(effective), a.Cursor, a.Limit)
		if err != nil {
			return nil, err
		}
		return map[string]any{"snapshots": page, "count": len(page), "next_cursor": next, "page": meta}, nil
	case "pose_spec_amendments":
		var a struct {
			Slug string `json:"slug"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Slug == "" {
			return nil, fmt.Errorf("pose_spec_amendments: required argument %q missing", "slug")
		}
		spec, err := store.GetSpec(a.Slug)
		if err != nil {
			return nil, err
		}
		events, err := pose.LoadAmendments(pose.AmendmentsPath(spec.Path))
		if err != nil {
			return nil, fmt.Errorf("pose_spec_amendments: %v", err)
		}
		adopted, err := store.ContractNodesAdopted()
		if err != nil {
			return nil, fmt.Errorf("pose_spec_amendments: %v", err)
		}
		pending := pose.UnacknowledgedNodeChanges(spec.Slug, spec.Body, events, adopted)
		if events == nil {
			events = []pose.Amendment{}
		}
		if pending == nil {
			pending = []string{}
		}
		return map[string]any{"slug": spec.Slug, "status": spec.Status, "events": events, "unacknowledged": pending,
			"contract_nodes": pose.ProjectContractNodes(spec.Slug, spec.Body), "capability_adopted": adopted}, nil
	case "pose_list_specs":
		// Arguments are decoded strictly and every value is validated before
		// the listing, as the CLI does: an unknown argument, an explicit zero
		// or an empty since would otherwise widen the result (spec
		// pose-cli-mcp-operation-results R3/R7).
		var a struct {
			Contract   string  `json:"discovery_contract"`
			Visibility string  `json:"visibility"`
			Storage    string  `json:"storage"`
			Status     string  `json:"status"`
			Components string  `json:"components"`
			Cursor     string  `json:"cursor"`
			Limit      *int    `json:"limit"`
			Recent     *int    `json:"recent"`
			Sort       string  `json:"sort"`
			Since      *string `json:"since"`
			ProjectID  string  `json:"project_id"`
		}
		decoder := json.NewDecoder(bytes.NewReader(args))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&a); err != nil {
			return nil, fmt.Errorf("pose_list_specs: invalid arguments: %v", err)
		}
		if err := requirePositiveLimit("pose_list_specs", args); err != nil {
			return nil, err
		}
		present, err := specListArguments(args)
		if err != nil {
			return nil, err
		}
		v2 := a.Contract == pose.SpecDiscoveryV2
		if present["discovery_contract"] && !v2 && a.Contract != "spec-discovery/v1" {
			return nil, fmt.Errorf("pose_list_specs: unsupported discovery_contract, request spec-discovery/v2 or omit the contract")
		}
		if !v2 && (present["visibility"] || present["storage"]) {
			return nil, fmt.Errorf("pose_list_specs: discovery-contract-required: set discovery_contract to spec-discovery/v2 for visibility and storage")
		}
		if v2 && (present["visibility"] && a.Visibility == "" || present["storage"] && a.Storage == "" || present["status"] && strings.TrimSpace(a.Status) == "") {
			return nil, fmt.Errorf("pose_list_specs: omit empty selection fields")
		}
		if present["sort"] && a.Sort != "date" && a.Sort != "slug" {
			return nil, fmt.Errorf("pose_list_specs: sort must be \"date\" or \"slug\"")
		}
		recent, limit := 0, 0
		if a.Recent != nil {
			if *a.Recent <= 0 {
				return nil, fmt.Errorf("pose_list_specs: recent must be a positive number")
			}
			recent = *a.Recent
		}
		if a.Limit != nil {
			if *a.Limit <= 0 {
				return nil, fmt.Errorf("pose_list_specs: limit must be a positive number")
			}
			limit = *a.Limit
		}
		genBefore := s.pageGeneration(store)
		if v2 {
			query := pose.SpecSelection{Visibility: a.Visibility, Storage: a.Storage, Status: a.Status, Components: a.Components, Recent: recent, Sort: a.Sort}
			if a.Since != nil {
				if strings.TrimSpace(*a.Since) == "" {
					return nil, fmt.Errorf("pose_list_specs: invalid since")
				}
				query.Since = *a.Since
			}
			selection, err := query.Resolve()
			if err != nil {
				return nil, fmt.Errorf("pose_list_specs: %w", err)
			}
			selection.Status = canonicalList(selection.Status)
			selection.Components = canonicalList(selection.Components)
			discovery, err := store.DiscoverSpecs(selection)
			if err != nil {
				return nil, err
			}
			encoded, _ := json.Marshal([]any{pose.SpecDiscoveryV2, selection, discovery.Catalogue})
			page, next, meta, err := pageList(s, store, "pose_list_specs", string(encoded), genBefore, discovery.Specs, contentKeys(discovery.Specs), a.Cursor, limit)
			if err != nil {
				return nil, err
			}
			result := discovery.Envelope(page)
			result["next_cursor"], result["page"] = next, meta
			return result, nil
		}
		var sinceDate time.Time
		if a.Since != nil {
			parsed, parseErr := pose.ParseSinceDate(*a.Since)
			if parseErr != nil {
				return nil, fmt.Errorf("pose_list_specs: %w", parseErr)
			}
			sinceDate = parsed
		}
		specs, err := store.ListSpecs(a.Status, a.Components)
		if err != nil {
			return nil, err
		}
		if a.Since != nil {
			filtered := []pose.Spec{}
			for _, sp := range specs {
				dateStr := sp.CreatedAt
				if dateStr == "" {
					dateStr = sp.CompletedAt
				}
				if dateStr != "" {
					if t, err := time.Parse("2006-01-02", dateStr); err == nil && !t.Before(sinceDate) {
						filtered = append(filtered, sp)
					}
				}
			}
			specs = filtered
		}
		if a.Sort == "slug" && recent == 0 {
			sort.Slice(specs, func(i, j int) bool { return specs[i].Slug < specs[j].Slug })
		}
		if a.Sort == "date" || recent > 0 {
			sort.Slice(specs, func(i, j int) bool {
				if specs[i].CreatedAt != specs[j].CreatedAt {
					return specs[i].CreatedAt > specs[j].CreatedAt
				}
				return specs[i].Slug < specs[j].Slug
			})
		}
		if recent > 0 && recent < len(specs) {
			specs = specs[:recent]
		}
		sinceFilter := ""
		if !sinceDate.IsZero() {
			sinceFilter = sinceDate.Format("2006-01-02")
		}
		// The listing is in slug order unless a date order is asked for, so an omitted
		// sort and an explicit "slug" are the same query.
		effectiveSort := a.Sort
		if effectiveSort == "" {
			effectiveSort = "slug"
		}
		if recent > 0 {
			effectiveSort = "date"
		}
		// An unambiguous encoding of the normalized tuple: a delimiter inside a value
		// must not make two different queries read the same.
		encoded, _ := json.Marshal([]any{canonicalList(a.Status), canonicalList(a.Components), effectiveSort, recent, sinceFilter})
		filters := string(encoded)
		page, next, meta, err := pageList(s, store, "pose_list_specs", filters, genBefore, specs, contentKeys(specs), a.Cursor, limit)
		if err != nil {
			return nil, err
		}
		result := map[string]any{"specs": page, "count": len(page), "total": len(specs), "next_cursor": next, "page": meta}
		if notice := listNotice(len(specs), `narrow with "status" (comma-separated, e.g. "draft,in-progress"), "components" (comma-separated, matches any tag), or page with "limit"/"cursor"`); notice != "" {
			result["notice"] = notice
		}
		return result, nil
	case "pose_spec_readiness":
		var a struct {
			Slug   string `json:"slug"`
			Phases bool   `json:"phases"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Slug == "" {
			return nil, fmt.Errorf("pose_spec_readiness: required argument %q missing", "slug")
		}
		resolver := pose.ArtifactResolver{Roots: s.roots, Authorize: func(projectID string) bool {
			candidate := policyInputFromContext(ctx)
			candidate.ProjectID, candidate.ProjectIDs = projectID, nil
			decision, err := s.policy.Evaluate(ctx, candidate)
			if err != nil {
				return false
			}
			if s.auditor != nil {
				s.auditor.Record(ctx, decision)
			}
			return decision.Allow
		}}
		project := sel.ProjectID
		if project == "" {
			project = s.roots.Context().DefaultProjectID
		}
		readiness, err := store.SpecReadinessWithResolver(a.Slug, project, resolver)
		if err != nil || !a.Phases {
			return readiness, err
		}
		// `ready` keeps its legacy meaning; partial eligibility lives only in
		// the separate phases block (spec pose-phase-scoped-readiness).
		phases, err := store.SpecPhaseReadiness(a.Slug)
		if err != nil {
			return nil, err
		}
		return struct {
			*pose.Readiness
			Phases []pose.PhaseReadiness `json:"phases"`
		}{readiness, phases.Phases}, nil
	case "pose_action_open":
		// The MCP equivalent of `pose action open` (spec pose-action-requests
		// R1): the same domain function, a preview unless apply is true.
		var a struct {
			Origin      string                 `json:"origin"`
			Kind        string                 `json:"kind"`
			Question    string                 `json:"question"`
			Context     string                 `json:"context"`
			RequestedBy string                 `json:"requested_by"`
			Execution   string                 `json:"execution"`
			Recipient   string                 `json:"recipient"`
			Role        string                 `json:"recipient_role"`
			Options     map[string]string      `json:"options"`
			Recommend   string                 `json:"recommend"`
			Targets     []string               `json:"targets"`
			Effects     []json.RawMessage      `json:"effects"`
			Subject     string                 `json:"subject"`
			RequestedAt string                 `json:"requested_at"`
			Supersedes  string                 `json:"supersedes"`
			Authority   *pose.ActionResolution `json:"authority"`
			Apply       bool                   `json:"apply"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_action_open: invalid arguments")
		}
		for name, value := range map[string]string{"origin": a.Origin, "kind": a.Kind, "question": a.Question, "requested_by": a.RequestedBy} {
			if strings.TrimSpace(value) == "" {
				return nil, fmt.Errorf("pose_action_open: required argument %q missing", name)
			}
		}
		if len(a.Targets) == 0 || len(a.Effects) == 0 {
			return nil, fmt.Errorf("pose_action_open: required argument %q missing", "targets/effects")
		}
		r := pose.ActionRequest{Origin: a.Origin, Kind: a.Kind, Question: a.Question, Context: a.Context,
			RequestedBy: pose.ActionPrincipal{Principal: a.RequestedBy, Execution: a.Execution},
			Recipient:   pose.ObligationActor{Principal: a.Recipient, Role: a.Role}, Recommend: a.Recommend, Supersedes: a.Supersedes, RequestedAt: a.RequestedAt}
		ids := make([]string, 0, len(a.Options))
		for id := range a.Options {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			r.Options = append(r.Options, pose.ActionOption{ID: id, Consequence: a.Options[id]})
		}
		for _, raw := range a.Targets {
			target, err := pose.ParseActionTarget(raw)
			if err != nil {
				return nil, fmt.Errorf("pose_action_open: invalid target %q", raw)
			}
			r.Targets = append(r.Targets, target)
		}
		for _, raw := range a.Effects {
			effect, err := pose.ParseActionEffect(raw)
			if err != nil {
				return nil, fmt.Errorf("pose_action_open: %w", err)
			}
			r.Effects = append(r.Effects, effect)
		}
		if a.Subject != "" {
			if path, ok := strings.CutPrefix(a.Subject, "path:"); ok {
				r.Subject = &pose.ActionSubject{Path: path}
			} else {
				node, err := pose.ParseActionTarget(a.Subject)
				if err != nil {
					return nil, fmt.Errorf("pose_action_open: invalid subject %q", a.Subject)
				}
				r.Subject = &pose.ActionSubject{Node: node}
			}
		}
		if a.Authority != nil {
			a.Authority.Channel = "mcp"
		}
		if !a.Apply {
			preflight, err := store.PreflightActionOpen(r, a.Authority, time.Now())
			prepared := preflight.Request
			if err != nil {
				return nil, err
			}
			if r.Supersedes != "" && a.Authority == nil {
				preflight.ProofPending = true
			}
			return map[string]any{"preview": true, "request": prepared, "preflight": preflight, "apply": "false (apply revalidates identity, authority and proof)"}, nil
		}
		if r.Supersedes != "" {
			if a.Authority == nil {
				return nil, fmt.Errorf("%w: MCP supersession needs predecessor authority and operation-bound proof", pose.ErrActionVerificationFailed)
			}
			a.Authority.Channel = "mcp"
		}
		return store.OpenActionRequestAuthorized(r, a.Authority, time.Now())
	case "pose_action_resolve":
		// The MCP way to record an answer (spec
		// pose-mcp-action-resolve-signed-only): only an answer the principal
		// proved — a signature by a key registered to it, or a trusted
		// issuer's claim. An agent writing a principal name proves nothing,
		// so no declared answer is accepted here under any assurance.
		var a struct {
			ID               string                     `json:"id"`
			Operation        string                     `json:"operation"`
			Reason           string                     `json:"reason"`
			Actor            string                     `json:"actor"`
			Answer           string                     `json:"answer"`
			RequestDigest    string                     `json:"request_digest"`
			ExpectedRevision int                        `json:"expected_revision"`
			IdempotencyKey   string                     `json:"idempotency_key"`
			Role             string                     `json:"role"`
			Evidence         []string                   `json:"evidence"`
			Execution        string                     `json:"execution"`
			Signature        string                     `json:"signature"`
			Claim            *pose.ActionAuthorityClaim `json:"claim"`
			Envelope         *pose.ActionClaimEnvelope  `json:"envelope"`
			Apply            bool                       `json:"apply"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_action_resolve: invalid arguments")
		}
		if a.Operation == "triage" {
			return store.TriageAction(a.ID, a.Actor, a.IdempotencyKey, a.Apply, time.Now())
		}
		if a.Operation == "" {
			a.Operation = pose.ActionEventAnswered
		}
		if a.Operation != pose.ActionEventAnswered && a.Operation != pose.ActionEventCancelled && a.Operation != pose.ActionEventWaived {
			return nil, fmt.Errorf("pose_action_resolve: unsupported actor operation %q", a.Operation)
		}
		if a.Operation == pose.ActionEventAnswered && a.Answer == "" {
			return nil, fmt.Errorf("pose_action_resolve: required argument \"answer\" missing")
		}
		for name, value := range map[string]string{"id": a.ID, "actor": a.Actor, "idempotency_key": a.IdempotencyKey} {
			if strings.TrimSpace(value) == "" {
				return nil, fmt.Errorf("pose_action_resolve: required argument %q missing", name)
			}
		}
		view, err := store.LoadActionRequest(a.ID)
		if err != nil {
			return nil, err
		}
		if !a.Apply {
			if a.RequestDigest == "" {
				a.RequestDigest = view.Request.RequestDigest
			}
			if a.ExpectedRevision == 0 {
				a.ExpectedRevision = view.Revision
			}
		}
		res := pose.ActionResolution{RequestID: a.ID, Type: a.Operation, Actor: a.Actor, Answer: a.Answer, Reason: a.Reason,
			RequestDigest: a.RequestDigest, ExpectedRevision: a.ExpectedRevision, IdempotencyKey: a.IdempotencyKey, Role: a.Role, Evidence: a.Evidence,
			Execution: a.Execution, Channel: "mcp", Signature: a.Signature, Claim: a.Claim, Envelope: a.Envelope}
		statementBytes := pose.AnswerStatement(view.Request, a.Actor, a.Answer, a.IdempotencyKey, a.Reason).Canonical()
		namespace := pose.ActionAnswerNamespace
		if a.Operation != pose.ActionEventAnswered {
			statementBytes = pose.LifecycleStatement(view.Request, res).Canonical()
			namespace = pose.ActionLifecycleNamespace
		}
		statementCommand := fmt.Sprintf("pose action statement %s --actor %s --answer %s --idempotency-key %s", a.ID, shellQuote(a.Actor), shellQuote(a.Answer), shellQuote(a.IdempotencyKey))
		if a.Operation != pose.ActionEventAnswered {
			statementCommand = fmt.Sprintf("pose action statement %s --actor %s --operation %s --expected-revision %d --request-digest %s --idempotency-key %s --reason %s", a.ID, shellQuote(a.Actor), shellQuote(a.Operation), a.ExpectedRevision, shellQuote(a.RequestDigest), shellQuote(a.IdempotencyKey), shellQuote(a.Reason))
		} else if a.Reason != "" {
			statementCommand += " --reason " + shellQuote(a.Reason)
		}
		if a.Role != "" {
			statementCommand += " --role " + shellQuote(a.Role)
		}
		if !a.Apply {
			preflight, err := store.PreflightActionResolution(res, time.Now())
			if err != nil {
				return nil, err
			}
			policy, err := pose.LoadActionPolicyIn(pose.FilesOrNative(store.FS), store.Root)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"preview":    true,
				"admissible": preflight.Admissible, "acceptance": preflight.Acceptance, "proof_pending": preflight.ProofPending, "audit_persisted": false,
				"request":             view,
				"presence_policy":     policy.PresencePolicy(),
				"presence_evaluation": "not-evaluated",
				"statement":           string(statementBytes),
				"operation":           a.Operation,
				"namespace":           namespace,
				"statement_command":   statementCommand,
				"sign_command":        "ssh-keygen -Y sign -f <private key registered to " + a.Actor + "> -n " + namespace,
				"apply":               "false (the principal signs the statement; call again with signature and apply: true)",
			}, nil
		}
		if strings.TrimSpace(a.Signature) == "" && (a.Claim == nil || a.Envelope == nil) {
			return nil, fmt.Errorf("pose_action_resolve: %w: an answer over MCP needs the principal's proof — a signature by a key registered to %s over the statement the preview returns, or a trusted issuer's claim; a principal name written by an agent is not one", pose.ErrActionVerificationFailed, a.Actor)
		}
		return store.ResolveActionRequest(res, time.Now())
	case "pose_action_fulfil":
		// The MCP channel of a delegated-review fulfilment (spec
		// pose-delegated-review-action-fulfillment R9): the same envelope the
		// CLI, a CI job and the Conductor submit, verified by the same engine;
		// the channel is this one, and the engine reads everything else from
		// the run.
		var a struct {
			ID               string `json:"id"`
			Run              string `json:"run"`
			Runner           string `json:"runner"`
			RequestDigest    string `json:"request_digest"`
			ExpectedRevision int    `json:"expected_revision"`
			IdempotencyKey   string `json:"idempotency_key"`
			Apply            bool   `json:"apply"`
			// Envelope is the canonical envelope `pose action fulfil
			// --envelope` reads, as the Conductor writes it (review round 1,
			// F08); its fields fill the call's.
			Envelope *pose.ActionFulfillmentEnvelope `json:"envelope"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_action_fulfil: invalid arguments")
		}
		channel := "mcp"
		if e := a.Envelope; e != nil {
			a.ID, a.Run, a.Runner, a.RequestDigest, a.ExpectedRevision, a.IdempotencyKey = e.RequestID, e.RunID, e.Runner, e.RequestDigest, e.ExpectedRevision, e.IdempotencyKey
			if e.Channel == "conductor" {
				channel = "conductor"
			}
		}
		for name, value := range map[string]string{"id": a.ID, "run": a.Run, "runner": a.Runner, "request_digest": a.RequestDigest, "idempotency_key": a.IdempotencyKey} {
			if strings.TrimSpace(value) == "" {
				return nil, fmt.Errorf("pose_action_fulfil: required argument %q missing", name)
			}
		}
		env := pose.ActionFulfillmentEnvelope{RequestID: a.ID, RequestDigest: a.RequestDigest, ExpectedRevision: a.ExpectedRevision, IdempotencyKey: a.IdempotencyKey,
			RunID: a.Run, Runner: a.Runner, Channel: channel}
		if !a.Apply {
			_, event, err := store.PreflightFulfillment(env, time.Now())
			if err != nil {
				return nil, err
			}
			return map[string]any{"preview": true, "fulfillment": event.Fulfillment, "apply": "false (call again with apply: true to record it)"}, nil
		}
		return store.FulfilActionRequest(env, time.Now())
	case "pose_review_prepare":
		// Read-only auto-attest preparation over MCP (spec
		// pose-mcp-review-attest-signed-only R6): the criteria automation can
		// answer from sealed evidence, and the rest as pendencies. It writes
		// nothing; recording goes through pose_review_attest with an envelope.
		var a struct {
			BundleID string `json:"bundle_id"`
			Reviewer string `json:"reviewer"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_review_prepare: invalid arguments")
		}
		for name, value := range map[string]string{"bundle_id": a.BundleID, "reviewer": a.Reviewer} {
			if strings.TrimSpace(value) == "" {
				return nil, fmt.Errorf("pose_review_prepare: required argument %q missing", name)
			}
		}
		return store.PrepareReviewAttestation(a.BundleID, a.Reviewer, time.Now())
	case "pose_review_attest":
		// The MCP way to record a review attestation (spec
		// pose-mcp-review-attest-signed-only): only inside a trusted issuer's
		// envelope, the proof `pose review attest --envelope` verifies. Without
		// apply it previews: a draft is completed as recording would and the
		// exact bytes to sign are returned; an envelope is verified, not stored.
		var a struct {
			Attestation *pose.ReviewAttestation         `json:"attestation"`
			Envelope    *pose.ReviewAttestationEnvelope `json:"envelope"`
			Apply       bool                            `json:"apply"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_review_attest: invalid arguments")
		}
		if a.Apply {
			if a.Envelope == nil {
				return nil, fmt.Errorf("pose_review_attest: a review attestation over MCP is recorded only inside a trusted issuer's envelope (the proof `pose review attest --envelope` verifies); a reviewer or confirming principal written by an agent is a declaration, not a proof")
			}
			// Refuse an untrusted envelope before the write guard discovers and
			// leases the affected bundle roots. The guarded writer verifies it
			// again against the bytes held through publication.
			if _, err := store.VerifyReviewAttestationEnvelope(*a.Envelope); err != nil {
				return nil, err
			}
			recorded, err := store.RecordReviewAttestationEnvelope(*a.Envelope, true)
			if err != nil {
				var durability *pose.PublishDurabilityError
				if errors.As(err, &durability) && recorded.AttestationID != "" {
					persisted, readErr := store.LoadReviewAttestation(recorded.AttestationID)
					if readErr == nil && persisted.BundleDigest == recorded.BundleDigest {
						return map[string]any{"recorded": true, "attestation": persisted, "durability_confirmed": false, "warning": durability.Error()}, nil
					}
				}
				return nil, err
			}
			return map[string]any{"recorded": true, "attestation": recorded}, nil
		}
		if a.Envelope != nil {
			verified, err := store.RecordReviewAttestationEnvelope(*a.Envelope, false)
			if err != nil {
				return nil, err
			}
			// A verified signature is identity, not admissibility: report what
			// the domain writer would refuse before apply is attempted.
			blockers := store.PreflightReviewAttestation(verified, time.Now())
			if blockers == nil {
				blockers = []string{}
			}
			return map[string]any{"preview": true, "verified": true, "attestation": verified, "verify_blockers": blockers, "apply": "false (call again with the same envelope and apply: true to record it)"}, nil
		}
		if a.Attestation == nil {
			return nil, fmt.Errorf("pose_review_attest: required argument %q missing", "attestation or envelope")
		}
		completed, canonical, err := store.SignableReviewAttestation(*a.Attestation, time.Now())
		if err != nil {
			return nil, err
		}
		blockers := store.PreflightReviewAttestation(completed, time.Now())
		if blockers == nil {
			blockers = []string{}
		}
		return map[string]any{
			"preview":         true,
			"attestation":     completed,
			"signing_bytes":   string(canonical),
			"verify_blockers": blockers,
			"sign":            "a trusted issuer signs signing_bytes with Ed25519 into a ReviewAttestationEnvelope (subject: the bundle id); call again with envelope and apply: true",
		}, nil
	case "pose_action_requests":
		var a struct {
			ID      string `json:"id"`
			State   string `json:"state"`
			Present bool   `json:"present"`
			Actor   string `json:"actor"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_action_requests: invalid arguments")
		}
		if a.ID != "" {
			return store.LoadActionRequest(a.ID)
		}
		views, err := store.ListActionRequests()
		if err != nil {
			return nil, err
		}
		if a.Present {
			return pose.PresentActionRequests(views, a.Actor), nil
		}
		filtered := []pose.ActionRequestView{}
		for _, v := range views {
			if a.State == "" || v.State == a.State {
				filtered = append(filtered, v)
			}
		}
		return map[string]any{"requests": filtered, "count": len(filtered)}, nil
	case "pose_next":
		var q struct {
			Queue string `json:"queue"`
			Claim bool   `json:"claim"`
		}
		if err := json.Unmarshal(args, &q); err != nil || q.Claim || q.Queue == "" {
			return nil, fmt.Errorf("pose_next: required argument queue must select a read-only query")
		}
		return store.NextWork(q.Queue)
	case "pose_obligations":
		var a struct {
			Holder string `json:"holder"`
			Scope  string `json:"scope"`
			Actor  string `json:"actor"`
			Kind   string `json:"kind"`
			Phase  string `json:"phase"`
			State  string `json:"state"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_obligations: invalid arguments")
		}
		// Same domain function as `pose state --attention`: the actor groups
		// the answer, it does not hide what blocks a phase.
		if a.Holder != "" && a.Actor != "" {
			return nil, fmt.Errorf("choose holder or actor")
		}
		report, err := store.ProjectObligations(pose.ObligationQuery{Holder: a.Holder, Scope: a.Scope, Category: a.Kind, Phase: a.Phase, Satisfaction: a.State})
		if err != nil {
			return nil, err
		}
		return struct {
			pose.ObligationReport
			Attention pose.Attention `json:"attention"`
		}{report, pose.BuildAttention(report, a.Actor)}, nil
	case "pose_project_state":
		var a struct {
			Section         string `json:"section"`
			GovernanceScope string `json:"governance_scope"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_project_state: invalid arguments")
		}
		// Effective governance is read live from the policies the gates read,
		// so it is current even when the persisted artifact is stale.
		governance, governanceErr := store.EffectiveGovernance(a.GovernanceScope)
		if governanceErr != nil {
			return nil, governanceErr
		}
		if !store.HasProjectState() {
			out := map[string]any{"initialized": false, "message": "project state not initialized (run `pose state init`)"}
			out["effective_governance"] = governance
			return out, nil
		}
		state, err := store.ProjectState(ctx, a.Section)
		if err == nil {
			state.EffectiveGovernance = &governance
		}
		return state, err
	case "pose_start_status":
		var a struct {
			Slug string `json:"slug"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Slug == "" {
			return nil, fmt.Errorf("pose_start_status: required argument %q missing", "slug")
		}
		plan, err := store.PreviewStart(a.Slug)
		if err != nil {
			return nil, fmt.Errorf("pose_start_status: %v", err)
		}
		status, err := store.GetStartStatus(a.Slug)
		if err != nil {
			return nil, fmt.Errorf("pose_start_status: %v", err)
		}
		return map[string]any{"preview": plan, "status": status}, nil
	case "pose_closeout_state":
		var a struct {
			Scope       string `json:"scope"`
			IncludePlan bool   `json:"include_plan,omitempty"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Scope == "" {
			return nil, fmt.Errorf("pose_closeout_state: required argument %q missing", "scope")
		}
		project := sel.ProjectID
		if project == "" {
			project = s.roots.Context().DefaultProjectID
		}
		// The optional execution plan uses the same fail-closed Git reader as
		// the CLI. Do not return an apparently usable state after a failed read.
		var plan *pose.CloseoutPlan
		if a.IncludePlan {
			resolved, err := store.PlanCloseout(a.Scope)
			if err != nil {
				return nil, fmt.Errorf("pose_closeout_state: %w", err)
			}
			plan = &resolved
		}
		state, err := store.GetCloseoutStateWithFederatedAcceptance(a.Scope, project, s.federatedArtifactResolver(ctx))
		if err != nil {
			return nil, err
		}
		if plan == nil {
			return state, nil
		}
		// The operation the plan leaves to another actor is described, never run: the
		// handoff carries structured arguments and the digests it was computed from.
		return struct {
			pose.CloseoutState
			ExecutionPlan *pose.CloseoutPlan     `json:"execution_plan"`
			Handoff       *pose.OperationHandoff `json:"handoff,omitempty"`
		}{state, plan, pose.CloseoutHandoff(*plan, pose.HandoffTarget{ProjectID: project})}, nil
	case "pose_review_plan":
		var a struct {
			Scope string `json:"scope"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Scope == "" {
			return nil, fmt.Errorf("pose_review_plan: required argument %q missing", "scope")
		}
		return store.ReviewPlan(a.Scope)
	case "pose_review_bundle":
		var a struct {
			Scope string `json:"scope"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Scope == "" {
			return nil, fmt.Errorf("pose_review_bundle: required argument %q missing", "scope")
		}
		return store.VerifyReviewBundle(a.Scope)
	case "pose_federated_roadmap_acceptance":
		var a struct {
			Slug string `json:"slug"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Slug == "" {
			return nil, fmt.Errorf("pose_federated_roadmap_acceptance: required argument %q missing", "slug")
		}
		project := sel.ProjectID
		if project == "" {
			project = s.roots.Context().DefaultProjectID
		}
		return store.FederatedRoadmapAcceptance(project, a.Slug, s.federatedArtifactResolver(ctx))
	case "pose_delivery_integrity":
		var a struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_delivery_integrity: invalid arguments")
		}
		return store.GetDeliveryIntegrity(a.Path)
	case "pose_surface_assurance":
		var a struct {
			Ref     string `json:"ref"`
			Roadmap string `json:"roadmap"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_surface_assurance: invalid arguments")
		}
		return store.GetSurfaceAssurance(a.Ref, a.Roadmap)
	case "pose_get_changelog":
		var a struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_get_changelog: invalid arguments")
		}
		return store.GetChangelog(a.Version)
	case "pose_release_status":
		var a struct {
			Scope   string `json:"scope"`
			Plan    bool   `json:"plan"`
			Version string `json:"version"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_release_status: invalid arguments")
		}
		if a.Plan {
			return store.PlanReleaseScope(a.Version, false, a.Scope)
		}
		if a.Scope != "" {
			return nil, fmt.Errorf("scope requires plan")
		}
		return store.GetReleaseStatus(a.Version)
	case "pose_list_roadmaps":
		var a struct {
			Cursor string `json:"cursor"`
			Limit  int    `json:"limit"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_list_roadmaps: invalid arguments")
		}
		if err := requirePositiveLimit("pose_list_roadmaps", args); err != nil {
			return nil, err
		}
		genBefore := s.pageGeneration(store)
		roadmaps, err := store.ListRoadmaps()
		if err != nil {
			return nil, err
		}
		page, next, meta, err := pageList(s, store, "pose_list_roadmaps", "", genBefore, roadmaps, contentKeys(roadmaps), a.Cursor, a.Limit)
		if err != nil {
			return nil, err
		}
		result := map[string]any{"roadmaps": page, "count": len(page), "total": len(roadmaps), "next_cursor": next, "page": meta}
		if notice := listNotice(len(roadmaps), `page with "limit"/"cursor" (no status filter exists for this tool)`); notice != "" {
			result["notice"] = notice
		}
		return result, nil
	case "pose_get_roadmap":
		var a struct {
			Slug string `json:"slug"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Slug == "" {
			return nil, fmt.Errorf("pose_get_roadmap: required argument %q missing", "slug")
		}
		return store.GetRoadmap(a.Slug)
	case "pose_suggest":
		var a struct {
			TaskType string `json:"task_type"`
			Domain   string `json:"domain"`
			Path     string `json:"path"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.TaskType == "" {
			return nil, fmt.Errorf("pose_suggest: required argument %q missing", "task_type")
		}
		return store.Suggest(ctx, a.TaskType, a.Domain, a.Path)
	case "pose_get_workflow":
		var a struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_get_workflow: invalid arguments")
		}
		if a.Name == "" {
			items, err := store.ListWorkflows()
			if err != nil {
				return nil, err
			}
			return map[string]any{"workflows": items, "count": len(items)}, nil
		}
		return store.GetWorkflow(a.Name)
	case "pose_get_rules":
		var a struct {
			Domain string `json:"domain"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_get_rules: invalid arguments")
		}
		if a.Domain == "" {
			items, err := store.ListRules()
			if err != nil {
				return nil, err
			}
			return map[string]any{"rules": items, "count": len(items)}, nil
		}
		return store.GetRule(a.Domain)
	case "pose_insights":
		var a struct {
			GroupBy   string `json:"group_by"`
			SinceDays int    `json:"since_days"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_insights: invalid arguments")
		}
		return store.Insights(a.GroupBy, a.SinceDays)
	case "pose_governance_stats":
		var a struct {
			Waits        bool   `json:"waits"`
			SinceDays    int    `json:"since_days"`
			MaturityDays int    `json:"maturity_days"`
			MinSample    int    `json:"min_sample"`
			Band         string `json:"band"`
			ReportType   string `json:"report_type"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_governance_stats: invalid arguments")
		}
		if a.Waits {
			w, err := store.GovernanceWaits(time.Now())
			return map[string]any{"waits": w}, err
		}
		report, err := store.GovernanceOutcomes(pose.GovernanceOutcomesQuery{
			ProjectID: store.FederatedProjectID,
			SinceDays: a.SinceDays, MaturityDays: a.MaturityDays, MinSample: a.MinSample,
			Band: a.Band, ReportType: a.ReportType,
		})
		if err != nil {
			return nil, fmt.Errorf("pose_governance_stats: %w", err)
		}
		return report, nil
	case "pose_design_delta":
		var a struct {
			Slug     string `json:"slug"`
			MaxFiles int    `json:"max_files"`
			MaxBytes int    `json:"max_bytes"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_design_delta: invalid arguments")
		}
		if a.Slug == "" {
			return nil, fmt.Errorf("pose_design_delta: required argument %q missing", "slug")
		}
		bundle, err := store.PrepareReviewBundle("spec:" + a.Slug)
		if err != nil {
			return nil, fmt.Errorf("pose_design_delta: %w", err)
		}
		report, err := pose.AssessDesignDelta(store.Root, bundle.Payload.Subject, "spec:"+a.Slug, pose.DesignDeltaOptions{MaxFiles: a.MaxFiles, MaxBytes: a.MaxBytes})
		if err != nil {
			return nil, fmt.Errorf("pose_design_delta: %w", err)
		}
		if len(bundle.Blockers) > 0 {
			report.Warnings = append(report.Warnings, "review subject blockers: "+strings.Join(bundle.Blockers, "; "))
			sort.Strings(report.Warnings)
		}
		return report, nil
	case "pose_usage":
		var a struct {
			SinceDays *int   `json:"since_days"`
			Tool      string `json:"tool"`
			Surface   string `json:"surface"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_usage: invalid arguments")
		}
		sinceDays := 30
		if a.SinceDays != nil {
			sinceDays = *a.SinceDays
		}
		report, err := usagepkg.Aggregate(store.Root, usagepkg.Query{SinceDays: sinceDays, Tool: a.Tool, Surface: a.Surface})
		if err != nil {
			return nil, fmt.Errorf("pose_usage: %w", err)
		}
		return report, nil
	case "pose_get_followups":
		var a struct {
			All    bool    `json:"all"`
			Triage *string `json:"triage,omitempty"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_get_followups: invalid arguments")
		}
		if a.Triage != nil {
			if a.All {
				return nil, fmt.Errorf("pose_get_followups: triage and all are mutually exclusive")
			}
			return store.PreviewResidualTriage(*a.Triage)
		}
		return store.Followups(ctx, a.All)
	case "pose_check":
		var a struct {
			Strict *bool `json:"strict"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_check: invalid arguments")
		}
		return store.Check(ctx, a.Strict == nil || *a.Strict)
	case "pose_extension_list":
		items, err := store.ListExtensions()
		if err != nil {
			return nil, err
		}
		return map[string]any{"extensions": items, "count": len(items)}, nil
	case "pose_skills_check":
		var a struct {
			Strict *bool `json:"strict"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_skills_check: invalid arguments")
		}
		return store.SkillsCheck(ctx, a.Strict == nil || *a.Strict)
	case "pose_lint_spec":
		var a struct {
			Slug        string `json:"slug"`
			Strict      *bool  `json:"strict"`
			DesignCheck *bool  `json:"design_check"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_lint_spec: invalid arguments")
		}
		return store.LintSpec(ctx, a.Slug, a.Strict == nil || *a.Strict, a.DesignCheck != nil && *a.DesignCheck)
	case "pose_list_knowledge":
		var a struct {
			Cursor string `json:"cursor"`
			Limit  int    `json:"limit"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_list_knowledge: invalid arguments")
		}
		if err := requirePositiveLimit("pose_list_knowledge", args); err != nil {
			return nil, err
		}
		genBefore := s.pageGeneration(store)
		items, err := store.ListKnowledge()
		if err != nil {
			return nil, err
		}
		page, next, meta, err := pageList(s, store, "pose_list_knowledge", "", genBefore, items, contentKeys(items), a.Cursor, a.Limit)
		if err != nil {
			return nil, err
		}
		result := map[string]any{"entries": page, "count": len(page), "total": len(items), "next_cursor": next, "page": meta}
		if notice := listNotice(len(items), `page with "limit"/"cursor" (no filter exists for this tool)`); notice != "" {
			result["notice"] = notice
		}
		return result, nil
	case "pose_get_knowledge":
		var a struct {
			Slug string `json:"slug"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Slug == "" {
			return nil, fmt.Errorf("pose_get_knowledge: required argument %q missing", "slug")
		}
		return store.GetKnowledge(a.Slug)
	case "pose_list_reports":
		var a struct {
			Cursor string `json:"cursor"`
			Limit  int    `json:"limit"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_list_reports: invalid arguments")
		}
		if err := requirePositiveLimit("pose_list_reports", args); err != nil {
			return nil, err
		}
		genBefore := s.pageGeneration(store)
		reports, err := store.ListReports()
		if err != nil {
			return nil, err
		}
		page, next, meta, err := pageList(s, store, "pose_list_reports", "", genBefore, reports, contentKeys(reports), a.Cursor, a.Limit)
		if err != nil {
			return nil, err
		}
		result := map[string]any{"reports": page, "count": len(page), "total": len(reports), "next_cursor": next, "page": meta}
		if notice := listNotice(len(reports), `page with "limit"/"cursor" (no filter exists for this tool)`); notice != "" {
			result["notice"] = notice
		}
		return result, nil
	case "pose_get_report":
		var a struct {
			Filename string `json:"filename"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Filename == "" {
			return nil, fmt.Errorf("pose_get_report: required argument %q missing", "filename")
		}
		return store.GetReport(a.Filename)
	case "pose_get_skill":
		var a struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_get_skill: invalid arguments")
		}
		if a.Name == "" {
			items, err := store.ListSkills()
			if err != nil {
				return nil, err
			}
			return map[string]any{"skills": items, "count": len(items)}, nil
		}
		return store.GetSkill(a.Name)
	case "pose_validate_request":
		var a struct {
			ProjectID    string `json:"project_id"`
			StackFilter  string `json:"stack_filter"`
			ModuleFilter string `json:"module_filter"`
			ChangedFrom  string `json:"changed_from"`
			ChangedTo    string `json:"changed_to"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("pose_validate_request: invalid arguments")
		}
		req, err := s.orch.request(store.Root, sel.ProjectID, a.StackFilter, a.ModuleFilter, a.ChangedFrom, a.ChangedTo)
		if err != nil {
			return nil, fmt.Errorf("pose_validate_request: %w", err)
		}
		return req, nil
	case "pose_component_discover":
		var a struct {
			ComponentPath string `json:"component_path"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.ComponentPath == "" {
			return nil, fmt.Errorf("pose_component_discover: required argument %q missing", "component_path")
		}
		return store.DiscoverComponent(a.ComponentPath)
	case "pose_list_assessments":
		items, err := store.ListAssessments()
		if err != nil {
			return nil, err
		}
		return map[string]any{"assessments": items, "count": len(items)}, nil
	case "pose_get_assessment":
		var a struct {
			Slug string `json:"slug"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Slug == "" {
			return nil, fmt.Errorf("pose_get_assessment: required argument %q missing", "slug")
		}
		return store.GetAssessment(a.Slug)
	case "pose_integration_check", "pose_get_integration_matrix":
		return store.AnalyzeIntegrations()
	case "pose_tech_debt_check", "pose_get_tech_debt_report":
		return store.AnalyzeTechDebt()
	default:
		return nil, unknownToolError{name}
	}
}

type mcpUsageSummary struct {
	Semantic           string
	Findings           []usagepkg.Finding
	FindingCount       int
	FindingsBySeverity map[string]int
	Complete           bool
}

func summarizeMCPUsage(out any) mcpUsageSummary {
	switch value := out.(type) {
	case *pose.GateResult:
		if value.Passed {
			return mcpUsageSummary{Semantic: "pass"}
		}
		// GateResult intentionally exposes human evidence rather than a stable
		// finding array. Do not turn output lines into fabricated identities;
		// record one conservative failed observation until that gate publishes a
		// typed finding contract.
		return mcpUsageSummary{Semantic: "fail", Findings: []usagepkg.Finding{{ID: value.Command, Severity: "error"}}, FindingCount: 1}
	case *pose.IntegrationMatrix:
		findings := make([]usagepkg.Finding, 0, len(value.Gaps))
		for _, gap := range value.Gaps {
			findings = append(findings, usagepkg.Finding{ID: gap.GapID, Severity: gap.Severity})
		}
		if len(findings) > 0 {
			return mcpUsageSummary{Semantic: "fail", Findings: findings, FindingCount: len(findings), Complete: true}
		}
		return mcpUsageSummary{Semantic: "pass", Complete: true}
	case *pose.TechDebtReportState:
		findings := make([]usagepkg.Finding, 0, value.Summary.UncoveredCount)
		for _, item := range value.Items {
			if item.Coverage == "uncovered" {
				findings = append(findings, usagepkg.Finding{ID: item.ID, Severity: "warning"})
			}
		}
		if len(findings) > 0 {
			return mcpUsageSummary{Semantic: "partial", Findings: findings, FindingCount: len(findings), Complete: value.Complete}
		}
		if !value.Complete {
			// Nothing found in what was read is not a pass for the files that were not.
			return mcpUsageSummary{Semantic: "partial", Complete: false}
		}
		return mcpUsageSummary{Semantic: "pass", Complete: true}
	case *pose.ComponentDiscoveryState:
		count := value.TechnicalDebt.TODOs + value.TechnicalDebt.FIXMEs + value.TechnicalDebt.Panics + value.TechnicalDebt.Stubs
		if count > 0 {
			return mcpUsageSummary{Semantic: "partial", FindingCount: count, FindingsBySeverity: map[string]int{"warning": count}, Complete: value.ScanComplete}
		}
		if !value.ScanComplete {
			// No marker in what was read is not a pass for the files that could not be.
			return mcpUsageSummary{Semantic: "partial", Complete: false}
		}
		return mcpUsageSummary{Semantic: "pass", Complete: true}
	case map[string]any:
		if docs, ok := value["result"].(pose.DocsCheckResult); ok {
			findings := make([]usagepkg.Finding, 0, len(docs.Issues))
			for _, issue := range docs.Issues {
				findings = append(findings, usagepkg.Finding{ID: issue.Rule + "\x00" + issue.Path + "\x00" + issue.Message, Severity: issue.Severity})
			}
			semantic := "pass"
			if docs.Totals.Errors > 0 {
				semantic = "fail"
			} else if docs.Totals.Warnings > 0 {
				semantic = "partial"
			}
			return mcpUsageSummary{Semantic: semantic, Findings: findings, FindingCount: len(findings), Complete: true}
		}
	default:
	}
	return mcpUsageSummary{Semantic: "unknown"}
}

func canonicalUsageScope(args json.RawMessage) string {
	var value any
	if len(args) == 0 || json.Unmarshal(args, &value) != nil {
		return string(args)
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return string(args)
	}
	return string(canonical)
}

// maxDiscoveryProbes bounds how many per-project authorization decisions one
// discovery call may trigger. Discovery also runs on the implicit
// project_unknown error path, so without a ceiling a client that keeps guessing
// project IDs would amplify each mistake into one policy evaluation and one
// audit record per registered project. Truncation is always reported to the
// caller (available_project_ids_truncated) — never silent.
const maxDiscoveryProbes = 64

// authorizedProjectIDs filters the registry through the caller's own policy
// input, one project at a time, auditing every decision as the ADR requires.
// Note that with no OPA endpoint configured PolicyGate allows by default, so
// this returns every registered project — the same dev-mode posture that
// already applies to every other tool.
func (s *Server) authorizedProjectIDs(ctx context.Context, base PolicyInput) (authorized []string, truncated bool) {
	if s.roots == nil || s.policy == nil {
		return []string{}, false
	}
	ids := s.roots.Context().ProjectIDs
	if len(ids) > maxDiscoveryProbes {
		ids, truncated = ids[:maxDiscoveryProbes], true
	}
	authorized = make([]string, 0, len(ids))
	for _, id := range ids {
		candidate := base
		candidate.ProjectID = id
		candidate.ProjectIDs = nil
		decision, err := s.policy.Evaluate(ctx, candidate)
		if err != nil {
			decision = mcpenforce.DenyDecision(candidate, "policy_error")
		}
		if s.auditor != nil {
			s.auditor.Record(ctx, decision)
		}
		if decision.Allow {
			authorized = append(authorized, id)
		}
	}
	return authorized, truncated
}

func rootsSelectionMode(snapshot pose.RootsContext) string {
	switch {
	case !snapshot.DefaultConfigured:
		return "explicit-required"
	case snapshot.StrictSelection && len(snapshot.ProjectIDs) > 1:
		return "strict-multi-project"
	case len(snapshot.ProjectIDs) > 1:
		return "legacy-default-multi-project"
	case snapshot.DefaultProjectID == "":
		return "single-root-default"
	default:
		return "single-project-default"
	}
}

func (s *Server) dispatchMCPContext(ctx context.Context, args json.RawMessage) (any, error) {
	var request struct {
		ProjectID string `json:"project_id"`
		TaskRef   string `json:"task_ref"`
	}
	if err := json.Unmarshal(args, &request); err != nil {
		return nil, fmt.Errorf("pose_mcp_context: invalid arguments")
	}
	if s.roots == nil {
		return nil, fmt.Errorf("pose_mcp_context: project registry unavailable")
	}

	snapshot := s.roots.Context()
	selectionMode := rootsSelectionMode(snapshot)
	authorized, truncated := s.authorizedProjectIDs(ctx, policyInputFromContext(ctx))
	startedAt, instanceID := s.runtimeMetadata()

	// Build remediation and the optional probe first, then assemble the
	// response once: an append that forgets to write the slice back would
	// otherwise drop guidance silently.
	remediation := make([]map[string]string, 0, 3)
	var requestedProject map[string]string
	selectedProjectID := snapshot.DefaultProjectID
	if request.ProjectID != "" {
		selectedProjectID = request.ProjectID
	}
	if request.ProjectID != "" {
		status := "unauthorized"
		if slices.Contains(authorized, request.ProjectID) {
			status = "resolved"
			if _, err := s.roots.StoreFor(request.ProjectID); err != nil {
				var unknown pose.ProjectUnknownError
				if !errors.As(err, &unknown) {
					return nil, err
				}
				status = "unknown"
			}
		} else if !slices.Contains(snapshot.ProjectIDs, request.ProjectID) {
			status = "unknown"
		}
		if status == "unknown" {
			remediation = append(remediation,
				map[string]string{"code": "verify-project-id", "action": "select an ID from available_project_ids"},
				map[string]string{"code": "reload-connection", "action": "restart or reconnect the MCP client after changing .mcp.json"},
			)
		}
		requestedProject = map[string]string{"project_id": request.ProjectID, "status": status}
	}
	var projectContext *pose.AgentProjectContext
	// A selected project whose layout this engine does not know is not read:
	// the context says to update the engine instead of digesting policies
	// it cannot interpret (spec pose-instance-path-resolver R3; batch round
	// 29, N2).
	// An invalid or unreadable declaration is repaired in the project, not
	// by updating the engine (batch round 30, Advice13).
	layoutRefusal, layoutCode, layoutStatus := "", "update-engine", "layout-unsupported"
	if selectedProjectID != "" && slices.Contains(authorized, selectedProjectID) {
		if store, err := s.roots.StoreFor(selectedProjectID); err == nil {
			if lerr := pose.CheckInstanceLayoutVersion(store.Root); lerr != nil {
				layoutRefusal = lerr.Error()
				if !errors.Is(lerr, pose.ErrInstanceLayoutNewer) {
					layoutCode, layoutStatus = "repair-layout-declaration", "layout-invalid"
				}
			}
		}
	}
	if layoutRefusal != "" {
		if request.TaskRef != "" {
			return nil, fmt.Errorf("pose_mcp_context: %s", layoutRefusal)
		}
		remediation = append(remediation, map[string]string{"code": layoutCode, "action": layoutRefusal})
		if requestedProject != nil {
			requestedProject["status"] = layoutStatus
		}
	} else if selectedProjectID != "" && slices.Contains(authorized, selectedProjectID) {
		resolvedContext, err := pose.ResolveAgentProjectContext(s.federatedArtifactResolver(ctx), selectedProjectID, request.TaskRef)
		if err != nil {
			return nil, fmt.Errorf("pose_mcp_context: %s", err.Error())
		}
		projectContext = &resolvedContext
	} else if request.TaskRef != "" {
		return nil, fmt.Errorf("pose_mcp_context: explicit authorized project_id is required for task context")
	}
	switch selectionMode {
	case "legacy-default-multi-project":
		remediation = append(remediation, map[string]string{
			"code":   "enable-strict-selection",
			"action": "set POSE_MCP_STRICT_PROJECT_SELECTION and pass project_id explicitly",
		})
	case "explicit-required":
		remediation = append(remediation, map[string]string{
			"code":   "select-project-explicitly",
			"action": "pass project_id on every call; this connection has no default root configured",
		})
	}

	response := map[string]any{
		"schema_version":           1,
		"connection_active":        true,
		"server_name":              serverName,
		"server_version":           serverVersion,
		"protocol_version":         protocolVersion,
		"server_instance_id":       instanceID,
		"server_started_at":        startedAt.Format(time.RFC3339Nano),
		"transport":                mcpTransportFromContext(ctx),
		"registry_refreshed_at":    snapshot.RefreshedAt.UTC().Format(time.RFC3339Nano),
		"strict_project_selection": snapshot.StrictSelection,
		"selection_mode":           selectionMode,
		"available_project_ids":    authorized,
		"remediation":              remediation,
	}
	if projectContext != nil {
		response["project_context"] = projectContext
	}
	if snapshot.DefaultProjectID != "" && slices.Contains(authorized, snapshot.DefaultProjectID) {
		response["default_project_id"] = snapshot.DefaultProjectID
	}
	if requestedProject != nil {
		response["requested_project"] = requestedProject
	}
	if truncated {
		response["available_project_ids_truncated"] = true
	}
	return response, nil
}

// dispatchValidateOrchestration handles the request-id-scoped orchestration
// tools (spec pose-safe-validate-orchestration): approve, submit, status,
// cancel. None resolves a POSE store — they act purely on the in-process
// request registry created by pose_validate_request.
func (s *Server) dispatchValidateOrchestration(ctx context.Context, name string, args json.RawMessage) (any, error) {
	switch name {
	case "pose_validate_approve":
		var a struct {
			RequestID  string `json:"request_id"`
			PlanDigest string `json:"plan_digest"`
			Decision   string `json:"decision"`
			Rationale  string `json:"rationale"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.RequestID == "" || a.PlanDigest == "" || a.Decision == "" {
			return nil, fmt.Errorf("pose_validate_approve: required arguments %q, %q and %q missing", "request_id", "plan_digest", "decision")
		}
		// R2: explicit authorization — a bound, verified Execution Identity
		// is mandatory for this tool specifically, independent of the
		// server's default policy mode (dev/allow-all still gates approval).
		caller := callerIdentityFromContext(ctx)
		if caller.RunID == "" {
			if mcpTransportFromContext(ctx) == "stdio" {
				// Identity binding (ADR-007) needs the X-MCP-Execution-Identity
				// HTTP header; stdio has no header channel, so this is not a
				// missing configuration but a structural transport gap (issue
				// #17, documented in
				// .pose/adr/2026-07-19-mcp-conductor-harness-trust-boundary-for-safe-validation-orchestration.md).
				// `pose review attest`/`pose review auto-attest` is the
				// supported local equivalent: it seals a review bundle
				// directly against the POSE store, with no MCP identity
				// requirement.
				return nil, fmt.Errorf("pose_validate_approve: this MCP server is running over stdio, which has no Execution Identity header — approval via this tool is unavailable on this transport (not a configuration error). Use `pose review attest`/`pose review auto-attest` on the CLI to seal the review bundle locally instead")
			}
			return nil, fmt.Errorf("pose_validate_approve: requires a bound Execution Identity (X-MCP-Execution-Identity) — approval cannot be anonymous")
		}
		return s.orch.approve(a.RequestID, a.PlanDigest, a.Decision, a.Rationale, caller.RunID, caller.Scopes)
	case "pose_validate_submit":
		var a struct {
			RequestID string `json:"request_id"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.RequestID == "" {
			return nil, fmt.Errorf("pose_validate_submit: required argument %q missing", "request_id")
		}
		if s.harness == nil {
			return nil, fmt.Errorf("harness executor not configured — set up a Harness client via WithHarnessExecutor")
		}
		return s.orch.submit(ctx, a.RequestID, s.harness)
	case "pose_validate_status":
		var a struct {
			RequestID string `json:"request_id"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.RequestID == "" {
			return nil, fmt.Errorf("pose_validate_status: required argument %q missing", "request_id")
		}
		return s.orch.status(a.RequestID)
	case "pose_validate_cancel":
		var a struct {
			RequestID string `json:"request_id"`
			Reason    string `json:"reason"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.RequestID == "" {
			return nil, fmt.Errorf("pose_validate_cancel: required argument %q missing", "request_id")
		}
		return s.orch.cancel(a.RequestID, a.Reason)
	default:
		return nil, unknownToolError{name}
	}
}

func (s *Server) getSpecThroughTransferRedirect(ctx context.Context, store pose.Store, slug string) (*pose.Spec, error) {
	projectID := store.FederatedProjectID
	if projectID == "" {
		projectID = policyInputFromContext(ctx).ProjectID
	}
	if projectID == "" || s.roots == nil {
		return store.GetSpec(slug)
	}
	ref := pose.ArtifactRef{Project: projectID, Kind: "spec", Slug: slug}
	resolver := s.federatedArtifactResolver(ctx)
	resolved := resolver.Resolve(projectID, ref.String())
	if !resolved.Resolved {
		if resolved.State == "unknown-spec" {
			return store.GetSpec(slug)
		}
		return nil, fmt.Errorf("spec artifact resolution failed: %s", resolved.State)
	}
	if !resolved.Redirected || resolved.CanonicalIdentity == nil {
		return store.GetSpec(slug)
	}
	canonical := *resolved.CanonicalIdentity
	final := resolver.Resolve(canonical.Project, canonical.String())
	if !final.Resolved {
		return nil, fmt.Errorf("redirect target resolution failed: %s", final.State)
	}
	if final.CanonicalIdentity != nil {
		canonical = *final.CanonicalIdentity
	} else {
		canonical = final.Identity
	}
	target, err := s.roots.StoreFor(canonical.Project)
	if err != nil {
		return nil, err
	}
	return target.GetSpec(canonical.Slug)
}

// dispatchReporter handles the conductor_run_* tools (external-run-reporters).
func (s *Server) dispatchReporter(ctx context.Context, name string, args json.RawMessage) (any, error) {
	if s.reporter == nil {
		return nil, fmt.Errorf("conductor reporter not configured — set CONDUCTOR_URL, CONDUCTOR_RUN_TOKEN, CONDUCTOR_PROJECT_ID")
	}
	switch name {
	case "conductor_run_open":
		var a struct {
			Title    string `json:"title"`
			SpecSlug string `json:"spec_slug"`
			Adapter  string `json:"adapter"`
			Origin   string `json:"origin"`
		}
		_ = json.Unmarshal(args, &a)
		adapter := a.Adapter
		if adapter == "" {
			adapter = "mcp"
		}
		runID, taskID, err := s.reporter.OpenRun(ctx, a.Title, a.SpecSlug, adapter, a.Origin)
		if err != nil {
			return nil, fmt.Errorf("conductor_run_open: %w", err)
		}
		return map[string]string{"run_id": runID, "task_id": taskID, "status": "open"}, nil

	case "conductor_run_event":
		var a struct {
			RunID   string         `json:"run_id"`
			Type    string         `json:"type"`
			Payload map[string]any `json:"payload"`
			CostUSD float64        `json:"cost_usd"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.RunID == "" {
			return nil, fmt.Errorf("conductor_run_event: required argument \"run_id\" missing")
		}
		evtType := a.Type
		if evtType == "" {
			evtType = "run.event"
		}
		if err := s.reporter.PostEvent(ctx, a.RunID, evtType, a.Payload, a.CostUSD); err != nil {
			return nil, fmt.Errorf("conductor_run_event: %w", err)
		}
		return map[string]string{"run_id": a.RunID, "status": "recorded"}, nil

	case "conductor_run_close":
		var a struct {
			RunID   string  `json:"run_id"`
			Outcome string  `json:"outcome"`
			CostUSD float64 `json:"cost_usd"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.RunID == "" {
			return nil, fmt.Errorf("conductor_run_close: required argument \"run_id\" missing")
		}
		evtType := terminalEventType(a.Outcome)
		if err := s.reporter.PostEvent(ctx, a.RunID, evtType, nil, a.CostUSD); err != nil {
			return nil, fmt.Errorf("conductor_run_close: %w", err)
		}
		return map[string]string{"run_id": a.RunID, "status": "closed", "event": evtType}, nil

	default:
		return nil, unknownToolError{name}
	}
}

// terminalEventType maps an outcome string to the canonical Conductor terminal event.
func terminalEventType(outcome string) string {
	switch strings.ToLower(outcome) {
	case "succeeded", "success", "completed", "finished":
		return "run.succeeded"
	case "failed", "failure", "error":
		return "run.failed"
	case "canceled", "cancelled":
		return "run.canceled"
	default:
		if outcome == "" {
			return "run.succeeded"
		}
		return "run." + outcome
	}
}

func toolDefinitions() []map[string]any {
	return append(baseToolDefinitions(), delegateToolDefinitions()...)
}

func baseToolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name": "pose_get_spec",
			"description": "Read one POSE spec by slug: lifecycle frontmatter (status, " +
				"created_at, completed_at, supersedes, depends_on, priority) plus the " +
				"full markdown body.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug": map[string]any{
						"type":        "string",
						"description": "Spec slug, e.g. \"semql-entity-aliases\"",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"slug"},
			},
		},
		{
			"name": "pose_requirement_trace",
			"description": "Bidirectional requirement-to-evidence trace of one POSE spec: every " +
				"declared R-ID with its trace disposition (satisfied, waived, withdrawn), " +
				"evidence text and structured refs (check:, test:, report:, commit:), plus the " +
				"reverse evidence→requirements index, missing and orphaned entries.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug": map[string]any{
						"type":        "string",
						"description": "Spec slug whose requirement trace to project",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"slug"},
			},
		},
		{
			"name": "pose_capability_state",
			"description": "Current capability assessment of the project: mechanisms with scores, " +
				"targets, typed evidence references and named gaps, plus evidence-resolution issues " +
				"and the assessment's age in days. Scores are human judgment; this projection never computes one.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_capability_stale",
			"description": "Mechanisms currently marked assessment-stale: each pending reassessment " +
				"demand (since, trigger — e.g. a spec closeout or a manual request, and the components " +
				"hit). Cleared by `pose assess snapshot`; never mutates a score.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_docs_state",
			"description": "Current docs-governance check (spec pose-docs-governance-contract): manifest " +
				"presence/profile/roots plus the live `pose docs-check` result (declared/undeclared/stale " +
				"counts by doc_type, per-doc issues with rule/severity, and any currently open " +
				"review-pending marks — spec pose-docs-assessment-followups). Opt-in by presence of " +
				"`.pose/docs.json`; absent manifest returns manifest_present:false, never an error.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_capability_history",
			"description": "Append-only capability-assessment snapshots (score vectors by timestamp, " +
				"supersede-aware), paginated — the mechanical basis for score diffs between dates or releases.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"cursor": map[string]any{
						"type":        "string",
						"description": "Opaque pagination cursor from a previous call's next_cursor",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "Maximum snapshots to return; 0 or omitted returns all remaining",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_spec_amendments",
			"description": "Append-only amendment history of one POSE spec: material requirement " +
				"changes with affected R-IDs, rationale, author/reviewer aliases and timestamps, " +
				"plus any current requirement state not yet acknowledged by an amendment event. " +
				"Also returns the versioned R/A/D contract-node projection and whether the " +
				"contract_nodes_version capability is adopted; only then do assumptions and decisions join the gate.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug": map[string]any{
						"type":        "string",
						"description": "Spec slug whose amendment history to read",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"slug"},
			},
		},
		{
			"name":        "pose_list_specs",
			"description": "List spec metadata. Legacy calls include all statuses. Request spec-discovery/v2 for active work by default and verify discovery_contract in the response. Use visibility=all for full history.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"discovery_contract": map[string]any{"type": "string", "enum": []string{"spec-discovery/v1", "spec-discovery/v2"}, "description": "Omit for the legacy complete listing. Only v2 supports visibility and storage."},
					"visibility":         map[string]any{"type": "string", "enum": []string{"active", "historical", "all"}, "description": "v2 only. Inferred from status, then archived storage, then recent or since, otherwise active."},
					"storage":            map[string]any{"type": "string", "enum": []string{"any", "tree", "archived"}, "description": "v2 only. Defaults to any. Active work cannot be archived."},
					"status": map[string]any{
						"type": "string",
						"description": "Optional lifecycle filter: draft, in-progress, done, blocked, " +
							"superseded or abandoned. Pass multiple as a comma-separated list in one " +
							"call, e.g. \"draft,in-progress,blocked\" for everything still open — " +
							"cheaper than one call per status.",
					},
					"components": map[string]any{
						"type": "string",
						"description": "Optional filter on the spec's `components:` frontmatter tags " +
							"(free-form, project-defined, e.g. component/module names). Comma-separated, " +
							"case-insensitive, OR semantics: a spec matches when at least one of its " +
							"tags matches at least one requested value. Specs without any `components:` " +
							"tag never match a non-empty filter.",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
					"recent": map[string]any{
						"type":        "integer",
						"description": "Optional limit to return only the N most recently created specifications (sorted date-descending)",
					},
					"sort": map[string]any{
						"type":        "string",
						"description": "Optional sort order: \"date\" (created_at descending) or \"slug\" (alphabetical)",
					},
					"since": map[string]any{
						"type":        "string",
						"description": "Optional relative time duration (e.g. \"14d\", \"30d\") or ISO date filter",
					},
					"cursor": map[string]any{
						"type":        "string",
						"description": sharedCursorDescription,
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": sharedLimitDescription,
					},
				},
			},
		},
		{
			"name": "pose_spec_readiness",
			"description": "Answer whether a POSE spec is eligible for work/execution: not in a " +
				"terminal status and every depends_on ref satisfied (spec refs need status done; " +
				"milestone:/roadmap: refs are fail-closed until roadmaps are projected). Returns " +
				"{ready, status, waiting_on: [{ref, reason}], reason}. Consult before acting on a spec.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug": map[string]any{
						"type":        "string",
						"description": "Spec slug to evaluate",
					},
					"phases": map[string]any{
						"type": "boolean",
						"description": "Also return phases: per phase (start, execution, review, closeout, release) " +
							"whether it is clear, restricted, partially-restricted on named nodes, or unknown because a " +
							"relevant producer was not read; `ready` keeps its legacy meaning",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"slug"},
			},
		},
		{
			"name": "pose_action_open",
			"description": "Open a material request to a person or an external system — the MCP equivalent of `pose action open`. " +
				"Open one only when a different answer would materially change execution, scope, authority, risk acceptance, " +
				"closeout or publication and no authorization already given covers it. Previews (writes nothing) unless apply " +
				"is true; previews run readonly domain admission and disclose missing proof without certifying apply. Supersession retries resume the same durable predecessor intent. An answer is recorded with " +
				"pose_action_resolve, only with the principal's signature or a trusted issuer's claim, or on the CLI.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"origin":         map[string]any{"type": "string", "description": "spec:<slug>, milestone:<roadmap>/<id> or roadmap:<slug>"},
					"kind":           map[string]any{"type": "string", "description": "decision, approval, input, external-operation or acceptance"},
					"question":       map[string]any{"type": "string", "description": "The question, as the person will read it"},
					"context":        map[string]any{"type": "string", "description": "Optional context"},
					"requested_by":   map[string]any{"type": "string", "description": "agent:<id> or human:<id> asking"},
					"execution":      map[string]any{"type": "string", "description": "Optional id of the asking execution"},
					"recipient":      map[string]any{"type": "string", "description": "Principal that must answer (or use recipient_role; neither means unassigned)"},
					"recipient_role": map[string]any{"type": "string", "description": "Role that must answer, from .pose/policy/actions.json"},
					"options":        map[string]any{"type": "object", "description": "Option id → its consequence; a decision needs at least two", "additionalProperties": map[string]any{"type": "string"}},
					"recommend":      map[string]any{"type": "string", "description": "Optional recommended option id"},
					"targets":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Restricted nodes: self, requirement:R4 inside the origin, or xref:..."},
					"effects": map[string]any{"type": "array", "items": map[string]any{"oneOf": []any{
						map[string]any{"type": "string"},
						map[string]any{"type": "object", "properties": map[string]any{"phase": map[string]any{"type": "string"}, "mode": map[string]any{"type": "string"}, "scope": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}, "required": []string{"phase", "mode"}, "additionalProperties": false},
					}}, "description": "phase:mode strings retain whole-source scope; objects add explicit qualified node scopes. Targets indicate relevance, not implicit blocking scope."},
					"subject":      map[string]any{"type": "string", "description": "Optional requirement:R4 or path:<file> whose change invalidates an answer"},
					"requested_at": map[string]any{"type": "string", "description": "RFC3339 timestamp returned by the replacement preview; preserve it to keep the signed successor ID stable"},
					"supersedes":   map[string]any{"type": "string", "description": "Optional predecessor; requires operation-bound authority proof"},
					"authority":    map[string]any{"type": "object", "description": "Predecessor lifecycle authorization: actor, request_digest, expected_revision, idempotency_key, reason, role and signature or schema-2 claim/envelope; binds successor ID/digest returned by preview"},
					"apply":        map[string]any{"type": "boolean", "description": "Record the request; without it the call is a preview"},
					"project_id":   map[string]any{"type": "string", "description": "Optional project to scope the .pose root (multi-project); omit for the default root"},
				},
				"required": []string{"origin", "kind", "question", "requested_by", "targets", "effects"},
			},
		},
		{
			"name": "pose_action_resolve",
			"description": "Record a principal's answer to an action request — only with the principal's proof: a signature by a key " +
				"registered to it in .pose/policy/actions.json (`pose identity add`), or a trusted issuer's claim. Without apply it is a " +
				"preview that returns the exact statement to sign and the ssh-keygen command; the principal signs it on their machine " +
				"and the signature is passed back with apply: true. A call without a proof is refused under any identity assurance: a " +
				"principal name written by an agent is a declaration, not a proof. Human presence follows actions.json's explicit scope; " +
				"an issuer claim alone proves no presence. Preview validates actor, option, digest, revision and state; missing proof remains pending and acceptance is not certified. Refusal records no journal event. A registered SK signature may accompany a claim; every supplied proof must verify. Optional operation cancelled or waived uses a pose-action-lifecycle statement; arbitrary actor invalidation is refused.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":                map[string]any{"type": "string", "description": "act-<16 hex> id"},
					"operation":         map[string]any{"type": "string", "enum": []string{"answered", "cancelled", "waived", "triage"}, "description": "Defaults to answered. Triage rechecks a recorded signed acceptance by ID, actor and key. Other lifecycle operations require distinct bound proof"},
					"reason":            map[string]any{"type": "string", "description": "Signed reason; required for lifecycle operations"},
					"actor":             map[string]any{"type": "string", "description": "The answering principal (human:<id> or agent:<id>)"},
					"answer":            map[string]any{"type": "string", "description": "An option id, or the text of an input"},
					"request_digest":    map[string]any{"type": "string", "description": "The request digest the answer was given for"},
					"expected_revision": map[string]any{"type": "integer", "description": "The journal revision the answer was given against"},
					"idempotency_key":   map[string]any{"type": "string", "description": "Key that makes a retry a no-op; it is part of the signed statement"},
					"role":              map[string]any{"type": "string", "description": "For an unassigned request: the role the actor answers under"},
					"evidence":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Evidence references (an external operation reported done needs one)"},
					"execution":         map[string]any{"type": "string", "description": "Optional id of the relaying execution"},
					"signature":         map[string]any{"type": "string", "description": "Armored SSH signature (ssh-keygen -Y sign -n pose-action-answer) over the preview's statement"},
					"claim":             map[string]any{"type": "object", "description": "A trusted issuer's identity/authority claim (with envelope); proves no presence. May accompany an SK signature; both proofs must verify"},
					"envelope":          map[string]any{"type": "object", "description": "The claim's Ed25519 envelope"},
					"apply":             map[string]any{"type": "boolean", "description": "Record the answer; without it the call is a preview"},
					"project_id":        map[string]any{"type": "string", "description": "Optional project to scope the .pose root (multi-project); omit for the default root"},
				},
				"required": []string{"id", "actor", "idempotency_key"},
			},
		},
		{
			"name": "pose_action_fulfil",
			"description": "Fulfil a delegated-review action request with a completed run: the same envelope `pose action fulfil`, a CI job and Harne8's Conductor submit. " +
				"The engine verifies the run — of the request's brief and bundle, of an accepted agent, its signed proof, its attempt ledger, its containment, and the conclusion " +
				"the engine recorded at the destination the request names — and records nothing it cannot verify. A rejecting run fulfils the request without approving " +
				"anything. A retry with the same idempotency key and run is a no-op. Without apply it previews the engine's reading of the run.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":                map[string]any{"type": "string", "description": "act-<16 hex> id of a delegated-review request"},
					"run":               map[string]any{"type": "string", "description": "The completed run (rrn-<16 hex>) whose conclusion the engine recorded"},
					"runner":            map[string]any{"type": "string", "description": "The runner's agent: principal; a fulfilment records no person"},
					"request_digest":    map[string]any{"type": "string", "description": "The request digest the run was performed for"},
					"expected_revision": map[string]any{"type": "integer", "description": "The journal revision the fulfilment is written against"},
					"idempotency_key":   map[string]any{"type": "string", "description": "Key that makes a retry a no-op"},
					"apply":             map[string]any{"type": "boolean", "description": "Record the fulfilment; without it the call is a preview"},
					"envelope":          map[string]any{"type": "object", "description": "The canonical envelope (request_id, request_digest, expected_revision, idempotency_key, run_id, runner, channel) instead of the fields above; channel conductor is kept, any other is recorded as mcp"},
					"project_id":        map[string]any{"type": "string", "description": "Optional project to scope the .pose root (multi-project); omit for the default root"},
				},
			},
		},
		{
			"name": "pose_review_prepare",
			"description": "Read-only auto-attest preparation of a sealed review bundle (the MCP form of `pose review auto-attest` without --apply): a draft " +
				"attestation answering every criterion automation may answer from sealed evidence, and the judgment criteria still pending. It writes nothing; " +
				"a person or reviewer completes the draft and records it with pose_review_attest inside a trusted issuer's envelope.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"bundle_id":  map[string]any{"type": "string", "description": "Sealed review bundle id (rvb-<16 hex>)"},
					"reviewer":   map[string]any{"type": "string", "description": "The reviewer principal the draft names (human:<id> or agent:<id>)"},
					"project_id": map[string]any{"type": "string", "description": "Optional project to scope the .pose root (multi-project); omit for the default root"},
				},
				"required": []string{"bundle_id", "reviewer"},
			},
		},
		{
			"name": "pose_review_attest",
			"description": "Record a review attestation — only inside a trusted issuer's ReviewAttestationEnvelope, the proof `pose review attest --envelope` " +
				"verifies (issuer pinned in the review policy's trusted_attestation_issuers). Without apply it is a preview: a draft attestation for a sealed " +
				"bundle is completed as recording would (bundle digest, attested time, id and, when it names confirmed_by, the confirmation digest) and the " +
				"exact bytes to sign are returned with the blockers verify would report; an envelope is verified without being stored. A confirmation by a " +
				"human is disclosed as verified only when the signed authority claim names that human. A call that applies without an envelope is refused " +
				"under any identity assurance: a reviewer or confirming principal written by an agent is a declaration, not a proof.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"attestation": map[string]any{"type": "object", "description": "Draft review attestation for a sealed bundle (bundle_id, reviewer, decision, criteria, tools, findings, attribution, authority) to complete and preview"},
					"envelope":    map[string]any{"type": "object", "description": "ReviewAttestationEnvelope signed by a trusted issuer over the completed attestation"},
					"apply":       map[string]any{"type": "boolean", "description": "Record the attestation in the envelope; without it the call is a preview"},
					"project_id":  map[string]any{"type": "string", "description": "Optional project to scope the .pose root (multi-project); omit for the default root"},
				},
			},
		},
		{
			"name": "pose_action_requests",
			"description": "Read material requests to a person or an external system (decision, approval, input, " +
				"external operation, acceptance): question, options with consequences, recipient, qualified targets, " +
				"per-phase effects, the request digest an answer must name, the append-only journal and the derived " +
				"state and satisfaction (answered is not satisfied: a declined approval leaves the condition unmet). " +
				"Read-only: open with pose_action_open or `pose action open`; resolve with pose_action_resolve (signed answers only) " +
				"or `pose action resolve` on the CLI, where a resolution names the digest and revision it answers and needs the recipient role.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":         map[string]any{"type": "string", "description": "Optional act-<16 hex> id; omit to list"},
					"state":      map[string]any{"type": "string", "description": "Optional state filter: open, answered, cancelled, waived, superseded, invalidated"},
					"present":    map[string]any{"type": "boolean", "description": "Group the requests still waiting for an answer for one conversation: by origin and earliest restricted phase, those restricting start or execution first; each keeps its id, digest and answer"},
					"actor":      map[string]any{"type": "string", "description": "With present: only requests addressed to this principal or role"},
					"project_id": map[string]any{"type": "string", "description": "Optional project to scope the .pose root (multi-project); omit for the default root"},
				},
			},
		},
		{
			"name": "pose_next", "description": "Read local implementation and review queues or a scoped next action without claiming work.", "inputSchema": map[string]any{"type": "object", "required": []string{"queue"}, "properties": map[string]any{"queue": map[string]any{"type": "string"}, "project_id": map[string]any{"type": "string", "description": "Optional project to scope the .pose root (multi-project); omit for the default root"}}},
		}, {
			"name": "pose_obligations",
			"description": "Read everything still owed, projected read-only from the subsystems that own it " +
				"(readiness, closeout, review judgment, start reconciliation, open follow-ups): one record per " +
				"obligation with a stable id, qualified source and targets, reason code, satisfaction condition, " +
				"recipient, per-phase effect (block or advisory), satisfaction, knowledge and waiting. Every answer " +
				"carries a snapshot (revision, dirty tree, policy and contract digests), snapshot.read_view " +
				"(schema version 1, observed-input identity, root bindings, versions and final-audit freshness) " +
				"and per-producer coverage. Read-view freshness is not write authorization; " +
				"a producer that failed or is not integrated is listed, so an empty list with incomplete coverage " +
				"never means nothing is owed. `attention` groups the same ids for the actor. Read-only: resolve an " +
				"obligation at its source, never here.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"scope":      map[string]any{"type": "string", "description": "Optional spec:<slug>, milestone:<roadmap>/<id> or roadmap:<slug>; omit for every non-terminal spec"},
					"holder":     map[string]any{"type": "string", "description": "Concrete principal matching configured action roles or direct recipients. Excludes actor. No authority granted."},
					"actor":      map[string]any{"type": "string", "description": "Literal principal or role, without membership expansion"},
					"kind":       map[string]any{"type": "string", "description": "Optional category filter: dependency, judgment, evidence, reconciliation, remediation, release, actor-action, residual-debt"},
					"phase":      map[string]any{"type": "string", "description": "Optional phase filter: start, execution, review, closeout, release"},
					"state":      map[string]any{"type": "string", "description": "Optional satisfaction filter: pending, satisfied, waived, cancelled, invalidated"},
					"project_id": map[string]any{"type": "string", "description": "Optional project to scope the .pose root (multi-project); omit for the default root"},
				},
			},
		},
		{
			"name": "pose_mcp_context",
			"description": "Inspect the active MCP server process and its authorized logical project context " +
				"without exposing filesystem roots. Returns server/version/instance/transport metadata, " +
				"registry refresh time, strict-selection mode, authorized project IDs, and a path-free " +
				"qualified task context with authority, revision, redirect state and context revision. " +
				"Use before the first governed read and after switching workspaces or changing .mcp.json.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
					"task_ref": map[string]any{
						"type":        "string",
						"description": "Optional local or xref-qualified artifact reference to resolve as the current task",
					},
				},
			},
		},
		{
			"name": "pose_project_state",
			"description": "Read the project-state artifact (.pose/state/project-state.md): the " +
				"current state of the project in one call instead of scanning specs, roadmaps, " +
				"follow-ups, capabilities, knowledge and reports individually. Each section is " +
				"either curated (human prose) or derived (counts + typed pointers, automatically " +
				"recomputed after spec closeout, amend, evidence reconciliation and capability " +
				"snapshot events); the response reports staleness (age/commits since the last " +
				"refresh), flags any section hand-edited since then, and surfaces " +
				"`refresh_pending` when an automatic refresh failed and has not succeeded since. " +
				"Returns {initialized: false, message} when the project has not run " +
				"`pose state init` yet — a project without this artifact is still valid everywhere " +
				"else. Every response carries effective_governance, computed live: for each " +
				"contract, capability and gate whether it is supported, configured, applicable and " +
				"effective here, with reason codes.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"governance_scope": map[string]any{
						"type": "string",
						"description": "Optional scope (spec:<slug>, milestone:<roadmap>/<id>, roadmap:<slug>) whose newest " +
							"sealed bundle is compared with the contracts the policy seals today in effective_governance",
					},
					"section": map[string]any{
						"type": "string",
						"description": "Optional exact section name (e.g. \"Follow-ups\") to fetch only " +
							"that section — cheaper than reading the full artifact",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_start_status",
			"description": "Read-only atomic start view of one spec: the digest-bound start preview " +
				"(readiness, dependencies, declared review obligations, R/A/D baseline) and the " +
				"start status (phase, node origins, reconciliation needs). Applying a start stays " +
				"a CLI action gated by the atomic_start_version capability.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug": map[string]any{
						"type":        "string",
						"description": "Spec slug",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"slug"},
			},
		},
		{
			"name": "pose_closeout_state",
			"description": "Read the evidence-backed hierarchical closeout projection for a typed " +
				"spec, milestone or roadmap scope. Returns current or stale review state, child " +
				"blockers, the smallest next governed action and terminal status, with the operation's " +
				"read_view bindings, freshness and limitations. An unknown input closure cannot certify " +
				"terminal status. For spec scopes, include_plan adds the CLI execution plan; unknown Git returns an error. " +
				"When the plan has steps left to apply, the result also carries a typed handoff: the CLI invocation as " +
				"structured arguments, the digests it was computed from, the authority it needs and when it stops being " +
				"valid. The handoff executes nothing and is not an approval.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"include_plan": map[string]any{"type": "boolean", "description": "Include the read-only closeout execution plan for a spec scope (default false)"},
					"scope": map[string]any{
						"type":        "string",
						"description": "Typed scope: spec:<slug>, milestone:<roadmap>/<id>, or roadmap:<slug>",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"scope"},
			},
		},
		{
			"name": "pose_review_plan",
			"description": "Resolve the immutable component-aware review plan for a typed " +
				"spec, milestone or roadmap scope. Returns mapped components and provenance, " +
				"selected profiles, criteria, safe native POSE tool recommendations, effective " +
				"reviewer independence, warnings, blockers and the plan digest used for freshness. " +
				"Also returns the derived band summary, which names the trigger, basis, source, " +
				"policy and obligations behind the effective plan, and the declared-scope " +
				"projection, which separates a preflight forecast from the obligations that only " +
				"observed provenance added. Neither derivation selects a profile or adds a " +
				"criterion, and neither enters the plan digest. When the scope changes review " +
				"policy or a review profile, the plan is resolved under the protected " +
				"contract at the change set's base revision and reports what the diff weakened " +
				"and what was restored for this review. When a profile selects on observed " +
				"structure, the plan also returns the material structural facts read from both " +
				"sides of the sealed subject, which a criterion declaring " +
				"requires_structural_mapping must answer for one by one. " +
				"This read-only tool never executes a recommendation or mutates the project.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"scope": map[string]any{
						"type":        "string",
						"description": "Typed scope: spec:<slug>, milestone:<roadmap>/<id>, or roadmap:<slug>",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"scope"},
			},
		},
		{
			"name": "pose_review_bundle",
			"description": "Read the current sealed review-bundle and attestation state for a typed " +
				"spec, milestone or roadmap scope. Returns semantic subject identity, freshness, " +
				"supersession delta, blockers and the smallest next governed action. This tool is " +
				"read-only: sealing and attestation import remain explicit CLI writes.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"scope": map[string]any{
						"type":        "string",
						"description": "Typed scope: spec:<slug>, milestone:<roadmap>/<id>, or roadmap:<slug>",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"scope"},
			},
		},
		{
			"name":        "pose_federated_roadmap_acceptance",
			"description": "Evaluate a governed roadmap against its authorized cross-project dependency snapshot, source closeout and review evidence, trust pins, active ownership, selected revisions and stable blockers. This read-only result is recomputed from current inputs.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug":       map[string]any{"type": "string", "description": "Roadmap slug to evaluate"},
					"project_id": map[string]any{"type": "string", "description": sharedProjectIDDescription},
				},
				"required": []string{"slug"},
			},
		},
		{
			"name":        "pose_spec_transfer_status",
			"description": "Read-only phase and endpoint identities for a spec authority transfer operation copied into the selected project. Requires an authorized project_id and never exposes filesystem paths or spec contents.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"operation_id": map[string]any{"type": "string", "description": "Transfer operation ID (stf-<24 lowercase hex>)"},
					"project_id":   map[string]any{"type": "string", "description": sharedProjectIDDescription},
				},
				"required": []string{"operation_id"},
			},
		},
		{
			"name": "pose_delivery_integrity",
			"description": "Read the project-scoped delivery-integrity graph: separate spec artifact " +
				"claims, Git-observed change sets, typed edges, reverse path provenance and stable " +
				"findings. Optionally narrow results to one exact path.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "Optional exact project-relative artifact path",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name":        "pose_surface_assurance",
			"description": "Read the project-scoped surface and composition projection from the shared delivery-integrity graph, including typed targets, entrypoints, current evidence, explainable paths, roadmap criteria and findings.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ref":        map[string]any{"type": "string", "description": "Optional typed delivery ref, e.g. surface:dashboard"},
					"roadmap":    map[string]any{"type": "string", "description": "Optional roadmap slug for cut-criterion status"},
					"project_id": map[string]any{"type": "string", "description": "Optional project to scope the .pose root (multi-project); omit for the default root"},
				},
			},
		},
		{
			"name": "pose_get_changelog",
			"description": "Read the changelog state (pose-release-changelog): pending unreleased " +
				"fragments (one per delivered spec) and consolidated release versions; pass a " +
				"version to load its full body.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"version": map[string]any{
						"type":        "string",
						"description": "Optional release version (e.g. \"v0.2.0\") to load its consolidated changelog",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name":        "pose_release_status",
			"description": "Read pending fragments and immutable prepared, tagged, published, verified, failed or yanked release projections from the project-scoped release ledger.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"scope":      map[string]any{"type": "string", "description": "Plan queue, spec:slug[,slug], milestone:slug/id or roadmap:slug."},
					"plan":       map[string]any{"type": "boolean", "description": "Evaluate the current cut for version without freezing it."},
					"version":    map[string]any{"type": "string", "description": "Optional exact release version, e.g. v0.16.0"},
					"project_id": map[string]any{"type": "string", "description": "Optional project to scope the .pose root (multi-project); omit for the default root"},
				},
			},
		},
		{
			"name": "pose_list_roadmaps",
			"description": "List every governed roadmap (pose-roadmap-artifact): status, depends_on " +
				"and milestones (id, after, target dates, specs). The order of N specs lives here.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
					"cursor": map[string]any{
						"type":        "string",
						"description": sharedCursorDescription,
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": sharedLimitDescription,
					},
				},
			},
		},
		{
			"name": "pose_get_roadmap",
			"description": "Read one governed roadmap by slug: frontmatter, milestones (with planned " +
				"dates and member specs) and the markdown body.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug": map[string]any{
						"type":        "string",
						"description": "Roadmap slug, e.g. \"sdd-serie\"",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"slug"},
			},
		},
		{
			"name": "pose_suggest",
			"description": "Canonical POSE trail for a task type (workflow + skill + cumulative " +
				"rules + validation command), straight from the deterministic CLI " +
				"(pose suggest --json). Use before starting any task to know which workflow " +
				"and rules apply. Optional domain or repo-relative path refine the rule set.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"task_type": map[string]any{
						"type": "string",
						"description": "Task type, e.g. feature, bugfix, refactor, documentation, " +
							"adr, knowledge, recurrence-escalation",
					},
					"domain": map[string]any{
						"type":        "string",
						"description": "Optional domain for extra rules (e.g. frontend, backend-go, k8s)",
					},
					"path": map[string]any{
						"type":        "string",
						"description": "Optional repo-relative path to infer the domain from",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"task_type"},
			},
		},
		{
			"name": "pose_get_workflow",
			"description": "Read one POSE workflow (.pose/workflows/<name>.md) with its full " +
				"checklist and execution modes. Without a name, lists every available workflow.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{
						"type":        "string",
						"description": "Workflow name, e.g. feature, bugfix, review; omit to list all",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_get_rules",
			"description": "Read one POSE domain rule (.pose/rules/<domain>.md). Without a " +
				"domain, lists every available rule. Rules apply cumulatively; in conflict the " +
				"most restrictive (usually security) prevails.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"domain": map[string]any{
						"type":        "string",
						"description": "Rule domain, e.g. security, backend-go, frontend-react; omit to list all",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_insights",
			"description": "Aggregate local POSE report history into deterministic outcome insights. " +
				"Returns the same structured contract as pose stats --json, without network access or writes.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"group_by": map[string]any{
						"type":        "string",
						"enum":        []string{"workflow", "task", "context"},
						"default":     "workflow",
						"description": "Dimension used to group outcomes",
					},
					"since_days": map[string]any{
						"type":        "integer",
						"minimum":     0,
						"default":     0,
						"description": "Optional rolling window in days; zero includes all history",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_governance_stats",
			"description": "Project local governance outcomes from report history, sealed review bundles and attestations. " +
				"Returns schema 2 with separate preparation, judgment, intervention, freshness, provenance and coverage dimensions. " +
				"Report type filters attempts; band filters reviews and explicit finding links. No quality score, identity, paths or network access.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"waits": map[string]any{"type": "boolean", "description": "Select v2 condition durations and current work counts instead of outcome history. Outcome filters do not apply."},
					"since_days": map[string]any{
						"type":        "integer",
						"minimum":     0,
						"default":     0,
						"description": "Optional rolling window in days; zero includes all history",
					},
					"maturity_days": map[string]any{
						"type":        "integer",
						"minimum":     0,
						"default":     30,
						"description": "Reserved maturity window for future remediation projections",
					},
					"min_sample": map[string]any{
						"type":        "integer",
						"minimum":     0,
						"default":     3,
						"description": "Reserved minimum sample for future effectiveness projections",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
					"band": map[string]any{
						"type":        "string",
						"enum":        []string{"baseline", "elevated", "critical", "unknown"},
						"description": "Optional review band filter; applies to reviews and explicit finding links only",
					},
					"report_type": map[string]any{
						"type":        "string",
						"enum":        []string{"standard", "doc-audit", "unknown"},
						"description": "Optional report type filter; applies to validation attempt history only",
					},
				},
			},
		},
		{
			"name": "pose_design_delta",
			"description": "Observe bounded structural deltas from the canonical sealed review subject. " +
				"Returns deterministic dependency, component, delivery-metadata, governance-contract and public-contract observations with explicit unknown/unsupported coverage; it never scores architecture or writes state.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug": map[string]any{
						"type":        "string",
						"description": "Spec slug whose canonical review subject will be assessed",
					},
					"max_files": map[string]any{
						"type":        "integer",
						"minimum":     1,
						"default":     4096,
						"description": "Optional bounded number of subject entries to inspect",
					},
					"max_bytes": map[string]any{
						"type":        "integer",
						"minimum":     1,
						"default":     16777216,
						"description": "Optional bounded bytes of manifest content to read",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"slug"},
			},
		},
		{
			"name": "pose_usage",
			"description": "Aggregate privacy-bounded local POSE tool usage and outcome events. " +
				"Shows which CLI/MCP tools are used, gate value signals, finding lifecycle and latency; " +
				"never returns command arguments, paths, output, source content or identities.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"since_days": map[string]any{
						"type":        "integer",
						"minimum":     0,
						"default":     30,
						"description": "Rolling window in days; zero includes all history",
					},
					"tool": map[string]any{
						"type":        "string",
						"description": "Optional exact POSE command or MCP tool name",
					},
					"surface": map[string]any{
						"type":        "string",
						"enum":        []string{"cli", "mcp"},
						"description": "Optional invocation surface filter",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_get_followups",
			"description": "Live backlog of spec follow-ups (pose followups --json): open " +
				"items with their source spec, disposition and lexical near-duplicate " +
				"candidates. Input for planning the next specs.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"triage": map[string]any{"type": "string", "description": "Read-only comparison against a JSON snapshot filename in project results. Omit all."},
					"all": map[string]any{
						"type":        "boolean",
						"description": "true = every follow-up (any disposition); default false = open backlog only",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_check",
			"description": "Evaluate the POSE structural integrity gate (pose check) in " +
				"read-only mode. Returns the verdict (passed/exit_code) plus the full output " +
				"as evidence — a failing gate is a result, not an error.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"strict": map[string]any{
						"type":        "boolean",
						"description": "Strict mode (default true); tolerant turns failures into warnings",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_extension_list",
			"description": "List installed POSE extensions (skills, workflows, rules or import " +
				"adapters installed via `pose extension install`): id, version, kind, installed_at, " +
				"digest, managed files and whether signature verification passed at install time. " +
				"Read-only — installing or removing an extension is a local CLI operation " +
				"(`pose extension install/remove`), never exposed as an MCP write.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_skills_check",
			"description": "Evaluate the Agent Skills conformance gate (pose skills-check) in " +
				"read-only mode: required metadata (name/description/when_to_use plus POSE's " +
				"pose_schema_range/clients/capabilities), linked-resource resolution, an offline " +
				"unsafe-instruction/secret-shaped-content scan, and claude-code client cross-check. " +
				"Returns the verdict (passed/exit_code) plus the full output as evidence.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"strict": map[string]any{
						"type":        "boolean",
						"description": "Strict mode (default true); tolerant turns failures into warnings",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_lint_spec",
			"description": "Evaluate the spec content + lifecycle gate (pose lint-spec) in " +
				"read-only mode: skeletal sections, done-without-completed_at, follow-ups " +
				"without disposition. Set design_check to project the structured Decisions " +
				"basis (assumptions/decisions) and objective diagnostics; it is advisory " +
				"and never writes. Without a slug, evaluates every spec.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug": map[string]any{
						"type":        "string",
						"description": "Spec slug; omit to lint all specs",
					},
					"strict": map[string]any{
						"type":        "boolean",
						"description": "Strict mode (default true)",
					},
					"design_check": map[string]any{
						"type":        "boolean",
						"description": "Project Assumption/Decision basis and objective diagnostics (advisory, default false)",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name": "pose_list_knowledge",
			"description": "List POSE knowledge entries (handoffs, decision-logs, notes) " +
				"from .pose/knowledge/. Excludes sensitivity:restricted entries. " +
				"Returns metadata only; use pose_get_knowledge for the full body.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
					"cursor": map[string]any{
						"type":        "string",
						"description": sharedCursorDescription,
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": sharedLimitDescription,
					},
				},
			},
		},
		{
			"name": "pose_get_knowledge",
			"description": "Get one POSE knowledge entry by slug (full body). " +
				"Returns error if the entry has sensitivity:restricted.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug": map[string]any{
						"type":        "string",
						"description": "Knowledge slug",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"slug"},
			},
		},
		{
			"name": "pose_list_reports",
			"description": "List all historical POSE compliance and validation reports from " +
				".pose/reports/history/*.jsonl. Returns structured execution metadata, " +
				"excluding full report bodies.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
					"cursor": map[string]any{
						"type":        "string",
						"description": sharedCursorDescription,
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": sharedLimitDescription,
					},
				},
			},
		},
		{
			"name": "pose_get_report",
			"description": "Get the full markdown content of a POSE validation report by its filename " +
				"from .pose/reports/.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"filename": map[string]any{
						"type":        "string",
						"description": "The report filename, e.g. \"2026-06-11-standard-semql-entity-aliases.md\"",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"filename"},
			},
		},
		{
			"name": "pose_get_skill",
			"description": "Read one agent skill by name (.agents/skills/<name>/SKILL.md): " +
				"full SKILL.md body with trigger keywords, steps, and output requirements. " +
				"Without a name, lists every available skill. Use before executing a skill-driven " +
				"task (e.g. pose-investigate) to get the exact execution protocol.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{
						"type":        "string",
						"description": "Skill name, e.g. \"pose-investigate\"; omit to list all",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		// Safe validation orchestration (external-side-effect, spec
		// pose-safe-validate-orchestration): request an immutable check plan,
		// require explicit approval bound to that plan's digest, and hand the
		// approved plan to a pluggable Harness executor. pose-mcp never runs
		// the plan itself on tools/call — only Submit reaches outside this
		// process, and only after project scope, policy allow and a bound
		// Execution Identity all pass.
		{
			"name": "pose_validate_request",
			"description": "Resolve an immutable, digest-pinned validation check plan (mirrors " +
				"pose validate's stack/module/changed-scope filters) without executing anything. " +
				"Returns {request_id, plan, state: \"pending_approval\"}. The plan's digest binds " +
				"every subsequent step — approve with the exact digest returned here.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
					"stack_filter": map[string]any{
						"type":        "string",
						"description": "Optional stack filter, same values as pose validate --stack",
					},
					"module_filter": map[string]any{
						"type":        "string",
						"description": "Optional module filter, same as pose validate --module",
					},
					"changed_from": map[string]any{
						"type":        "string",
						"description": "Optional changed-scope base revision, same as pose validate --changed-from",
					},
					"changed_to": map[string]any{
						"type":        "string",
						"description": "Optional changed-scope head revision, same as pose validate --changed-to",
					},
				},
			},
		},
		{
			"name": "pose_validate_approve",
			"description": "Approve or reject a pending validation request. Requires a bound " +
				"Execution Identity (X-MCP-Execution-Identity) — approval can never be anonymous, " +
				"regardless of the server's default policy mode. plan_digest must equal the exact " +
				"digest pose_validate_request returned; a mismatch is rejected as plan substitution.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"request_id": map[string]any{
						"type":        "string",
						"description": "Request id returned by pose_validate_request",
					},
					"plan_digest": map[string]any{
						"type":        "string",
						"description": "The exact plan.digest returned by pose_validate_request — binds the approval to that immutable plan",
					},
					"decision": map[string]any{
						"type":        "string",
						"enum":        []string{"approve", "reject"},
						"description": "Approval decision",
					},
					"rationale": map[string]any{
						"type":        "string",
						"description": "Why this decision was made; recorded on the request",
					},
				},
				"required": []string{"request_id", "plan_digest", "decision"},
			},
		},
		{
			"name": "pose_validate_submit",
			"description": "Hand an approved validation request to the configured Harness executor. " +
				"Only valid from state \"approved\"; idempotent — resubmitting an already-submitted " +
				"request returns the same execution_id without re-invoking the Harness. Requires a " +
				"Harness executor to be configured; otherwise returns a configuration error.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"request_id": map[string]any{
						"type":        "string",
						"description": "Request id to submit",
					},
				},
				"required": []string{"request_id"},
			},
		},
		{
			"name": "pose_validate_status",
			"description": "Read the current state of a validation request: pending_approval, " +
				"approved, rejected, submitted or cancelled, plus its plan, approver and execution_id " +
				"when present.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"request_id": map[string]any{
						"type":        "string",
						"description": "Request id to inspect",
					},
				},
				"required": []string{"request_id"},
			},
		},
		{
			"name": "pose_validate_cancel",
			"description": "Cancel a validation request that has not reached a terminal state. " +
				"Cancelling a submitted request marks it locally; propagating cancellation to a " +
				"running Harness execution is the executor's own responsibility.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"request_id": map[string]any{
						"type":        "string",
						"description": "Request id to cancel",
					},
					"reason": map[string]any{
						"type":        "string",
						"description": "Why this request is being cancelled",
					},
				},
				"required": []string{"request_id"},
			},
		},
		// Conductor run reporter tools (external-run-reporters): open, append events to,
		// and close an observed external run on the Conductor board. Requires
		// CONDUCTOR_URL / CONDUCTOR_RUN_TOKEN / CONDUCTOR_PROJECT_ID to be configured.
		{
			"name": "conductor_run_open",
			"description": "Open an observed external run on the Conductor board. Call this at the " +
				"start of a session to create a task visible in the board. Returns run_id and " +
				"task_id to pass to subsequent conductor_run_event / conductor_run_close calls. " +
				"Requires CONDUCTOR_URL, CONDUCTOR_PROJECT_ID (and optionally CONDUCTOR_RUN_TOKEN) " +
				"to be set when pose-mcp was started.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title": map[string]any{
						"type":        "string",
						"description": "Human-readable title for the run (e.g. 'Fix auth bug in session-store')",
					},
					"spec_slug": map[string]any{
						"type":        "string",
						"description": "POSE spec slug this run is associated with, e.g. 'portal-session-principal'",
					},
					"adapter": map[string]any{
						"type":        "string",
						"description": "Reporter adapter identifier, e.g. 'claude-code', 'codex'. Defaults to 'mcp'",
					},
					"origin": map[string]any{
						"type":        "string",
						"description": "Free-form origin label, e.g. 'ide', 'cli'",
					},
				},
			},
		},
		{
			"name": "conductor_run_event",
			"description": "Append an event to an open external run on the Conductor board. Use to " +
				"report intermediate progress (tool calls, cost increments, checkpoints). Terminal " +
				"event types (run.succeeded, run.failed, run.canceled) also close the run — prefer " +
				"conductor_run_close for that.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"run_id": map[string]any{
						"type":        "string",
						"description": "run_id returned by conductor_run_open",
					},
					"type": map[string]any{
						"type":        "string",
						"description": "Event type, e.g. 'run.event', 'run.tool_call', 'run.checkpoint'. Defaults to 'run.event'",
					},
					"payload": map[string]any{
						"type":        "object",
						"description": "Arbitrary JSON payload for the event (will be redacted server-side)",
					},
					"cost_usd": map[string]any{
						"type":        "number",
						"description": "Incremental cost in USD for this event (optional)",
					},
				},
				"required": []string{"run_id"},
			},
		},
		{
			"name": "conductor_run_close",
			"description": "Close an observed external run on the Conductor board by emitting a " +
				"terminal event. The run's task moves to CLOSED / FAILED / CANCELED. Call this at " +
				"the end of a session.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"run_id": map[string]any{
						"type":        "string",
						"description": "run_id returned by conductor_run_open",
					},
					"outcome": map[string]any{
						"type":        "string",
						"description": "Outcome of the run: 'succeeded' (default), 'failed', or 'canceled'",
					},
					"cost_usd": map[string]any{
						"type":        "number",
						"description": "Total cost in USD for the run (optional)",
					},
				},
				"required": []string{"run_id"},
			},
		},
		{
			"name": "pose_component_discover",
			"description": "Perform a deep discovery audit of a repository component: LOC count (prod vs test), " +
				"technical debt markers (TODO, FIXME, stub, panic), detected languages, and source metrics. " +
				"Persists JSON state to .pose/state/components/<slug>.json.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"component_path": map[string]any{
						"type":        "string",
						"description": "Relative path of the component to audit, e.g. \"services/catalog\"",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"component_path"},
			},
		},
		{
			"name":        "pose_list_assessments",
			"description": "List all component assessment markdown reports available in .pose/assessments/.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name":        "pose_get_assessment",
			"description": "Read the full markdown content of a component assessment report from .pose/assessments/<slug>.md.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug": map[string]any{
						"type":        "string",
						"description": "Assessment slug or filename, e.g. \"ast-engine\" or \"ast-engine.md\"",
					},
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
				"required": []string{"slug"},
			},
		},
		{
			"name": "pose_integration_check",
			"description": "Perform an integration assessment across repository components: evaluates contracts " +
				"(Protobuf, Kafka, REST, MCP tools) and reports integration gaps and unused capabilities.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name":        "pose_get_integration_matrix",
			"description": "Get the current structured provider-consumer integration matrix and gaps state.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name":        "pose_tech_debt_check",
			"description": "Audit technical debt markers (TODO, FIXME, stub, panic) across codebase with file links and recommended POSE backlog actions.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
		{
			"name":        "pose_get_tech_debt_report",
			"description": "Get the structured technical debt report state and items.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{
						"type":        "string",
						"description": "Optional project to scope the .pose root (multi-project); omit for the default root",
					},
				},
			},
		},
	}
}

func result(id json.RawMessage, res any) rpcResponse {
	return rpcResponse{JSONRPC: "2.0", ID: id, Result: res}
}

func errorResp(id json.RawMessage, code int, msg string) rpcResponse {
	return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}}
}

func errorRespData(id json.RawMessage, code int, msg string, data any) rpcResponse {
	return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg, Data: data}}
}

func projectIDFromArguments(args json.RawMessage) string {
	var sel struct {
		ProjectID string `json:"project_id"`
	}
	_ = json.Unmarshal(args, &sel)
	return sel.ProjectID
}

func headerValue(r *http.Request, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(r.Header.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

func writeRPC(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		log.Printf("pose-mcp: writing response: %v", err)
	}
}

// shellQuote quotes a value for a command line a person will paste.
func shellQuote(value string) string {
	if value != "" && strings.Trim(value, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789:._-/@") == "" {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// deliverRecordedActivity delivers the journal of every repository a call
// recorded activity in; a sink that fails is left to `pose activity status`
// and the next delivery (R3).
func deliverRecordedActivity() {
	roots := pose.TakeActivityRecorded()
	if len(roots) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), pose.ActivityDeliveryDeadline)
	defer cancel()
	for _, root := range roots {
		_, _ = pose.DeliverActivity(ctx, root, false)
	}
}

// The typed decoder accepts duplicate keys and case variants. Check the
// original scalar keys before relying on an explicit contract opt-in.
func specListArguments(raw json.RawMessage) (map[string]bool, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("pose_list_specs: expected an argument object")
	}
	fields := map[string]bool{}
	for d.More() {
		token, err = d.Token()
		key, ok := token.(string)
		if err != nil || !ok || fields[key] || strings.ToLower(key) != key {
			return nil, fmt.Errorf("pose_list_specs: duplicate or invalid argument %q", key)
		}
		fields[key] = true
		value, err := d.Token()
		if err != nil || value == nil {
			return nil, fmt.Errorf("pose_list_specs: %s must not be null, omit it instead", key)
		}
	}
	return fields, nil
}
