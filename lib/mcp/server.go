// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
)

// Protocol versions this server speaks, newest first. A client that asks for one of them gets it; any other request is
// answered with the newest, as the protocol says, and the client decides whether it can use that.
func supportedVersions() []string { return []string{"2025-06-18", "2025-03-26", "2024-11-05"} }

// JSON-RPC 2.0 error codes.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
)

// callQueue is how many tool calls may wait for the one that is running.
const callQueue = 256

// maxLine bounds one incoming message. A longer line is refused and skipped, so a client cannot make the server
// hold an unbounded buffer.
const maxLine = 4 << 20

// Tool is one tool the server offers.
type Tool struct {
	Name        string
	Title       string
	Description string
	// InputSchema is the JSON Schema of the arguments (an object schema).
	InputSchema map[string]any
	// ReadOnly says the tool changes nothing on this computer or at the services it calls (MCP's readOnlyHint).
	ReadOnly bool
	// Destructive says a change it makes can lose what was there; Idempotent that calling it again changes nothing more;
	// OpenWorld that it reaches services outside this computer (a send). They are MCP's hints to the client.
	Destructive, Idempotent, OpenWorld bool
	// Gated names arguments that are not in the schema because this server may not use them (save, apply, update): a call
	// that gives one gets this message as a read_only failure instead of "no such argument".
	Gated map[string]string
	// Toolset is the group the person switched the tool on with; it is not sent to the client.
	Toolset string
	// Handler runs the tool. A returned error is reported to the client as a failed tool call (isError), with its
	// message, so the model can read it and try again; it is not a protocol error.
	Handler func(ctx context.Context, args json.RawMessage) (Result, error)
}

// Result is what a tool returns: text for the model, and optionally the same as structured data.
type Result struct {
	Text       string
	Structured any
}

// Info names the server to the client.
type Info struct {
	Name, Version string
	// Instructions is a hint to the model about how to use the tools.
	Instructions string
}

// Server serves tools.
type Server struct {
	info      Info
	tools     []Tool
	resources []Resource
	prompts   []Prompt
	mu        sync.Mutex // guards out: replies are written whole
	out       io.Writer
	queue     chan func() // tool calls, in the order they came; one worker runs them one at a time
	cancelsMu sync.Mutex
	cancels   map[string]context.CancelFunc // by request id, for notifications/cancelled
}

// Option adds to a server.
type Option func(*Server)

// WithResources offers read-only documents (a skill) the client can list and read.
func WithResources(r ...Resource) Option {
	return func(s *Server) { s.resources = append(s.resources, r...) }
}

// WithPrompts offers prompts the client can list and get.
func WithPrompts(p ...Prompt) Option { return func(s *Server) { s.prompts = append(s.prompts, p...) } }

// New returns a server for the tools. Tool names must be unique.
func New(info Info, tools []Tool, opts ...Option) (*Server, error) {
	seen := map[string]bool{}
	for _, t := range tools {
		if t.Name == "" || t.Handler == nil || seen[t.Name] {
			return nil, fmt.Errorf("tool %q: the name is empty or repeated, or there is no handler", t.Name)
		}
		seen[t.Name] = true
	}
	s := &Server{info: info, tools: slices.Clone(tools), cancels: map[string]context.CancelFunc{}}
	for _, o := range opts {
		o(s)
	}
	return s, nil
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Serve reads messages from in and writes replies to out until in ends or ctx is cancelled. A tool call runs on its own
// goroutine, one at a time and in order, so the next messages (a ping, a cancellation) are still read while it runs; every
// other method is answered at once. It returns nil when the input ends, after the calls that are running have answered.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	s.out = out
	s.queue = make(chan func(), callQueue)
	worker := make(chan struct{})
	go func() {
		defer close(worker)
		for run := range s.queue {
			run()
		}
	}()
	defer func() {
		close(s.queue) // the calls still queued when the input ends are answered before Serve returns
		<-worker
	}()
	r := bufio.NewReaderSize(in, 64<<10)
	for ctx.Err() == nil {
		line, tooLong, err := readLine(r)
		if len(bytes.TrimSpace(line)) > 0 || tooLong {
			if herr := s.handleLine(ctx, line, tooLong); herr != nil {
				return herr
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading a message: %w", err)
		}
	}
	return ctx.Err()
}

// readLine reads one line of at most maxLine bytes; a longer line is read to its end and dropped (tooLong).
func readLine(r *bufio.Reader) (line []byte, tooLong bool, err error) {
	for {
		chunk, isPrefix, rerr := r.ReadLine()
		if len(line)+len(chunk) > maxLine {
			tooLong, line = true, nil
		} else if !tooLong {
			line = append(line, chunk...)
		}
		if rerr != nil || !isPrefix {
			return line, tooLong, rerr
		}
	}
}

func (s *Server) handleLine(ctx context.Context, line []byte, tooLong bool) error {
	if tooLong {
		return s.reply(response{ID: json.RawMessage("null"), Error: &rpcError{Code: codeInvalidRequest, Message: "the message is too long"}})
	}
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return s.reply(response{ID: json.RawMessage("null"), Error: &rpcError{Code: codeParse, Message: "the message is not valid JSON"}})
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return s.reply(response{ID: idOrNull(req.ID), Error: &rpcError{Code: codeInvalidRequest, Message: "not a JSON-RPC 2.0 request"}})
	}
	if len(req.ID) == 0 { // a notification: nothing is answered, whatever it is
		if req.Method == "notifications/cancelled" {
			s.cancelCall(req.Params)
		}
		return nil
	}
	if req.Method == "tools/call" {
		s.startCall(ctx, req)
		return nil
	}
	result, rerr := s.dispatch(req)
	if rerr != nil {
		return s.reply(response{ID: req.ID, Error: rerr})
	}
	return s.reply(response{ID: req.ID, Result: result})
}

func idOrNull(id json.RawMessage) json.RawMessage {
	if len(id) == 0 {
		return json.RawMessage("null")
	}
	return id
}

func (s *Server) reply(r response) error {
	r.JSONRPC = "2.0"
	data, err := json.Marshal(r)
	if err != nil {
		data, _ = json.Marshal(response{JSONRPC: "2.0", ID: idOrNull(r.ID), Error: &rpcError{Code: codeInternal, Message: "the reply could not be encoded"}})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.out.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("writing a reply: %w", err)
	}
	return nil
}

func (s *Server) dispatch(req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return s.initialize(req.Params)
	case "ping":
		return struct{}{}, nil
	case "tools/list":
		return map[string]any{"tools": s.toolList()}, nil
	case "resources/list":
		return map[string]any{"resources": s.resourceList()}, nil
	case "resources/templates/list":
		return map[string]any{"resourceTemplates": []any{}}, nil
	case "resources/read":
		return s.readResource(req.Params)
	case "prompts/list":
		return map[string]any{"prompts": s.promptList()}, nil
	case "prompts/get":
		return s.getPrompt(req.Params)
	}
	return nil, &rpcError{Code: codeMethodNotFound, Message: "unknown method " + req.Method}
}

func (s *Server) initialize(params json.RawMessage) (any, *rpcError) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, &rpcError{Code: codeInvalidParams, Message: "initialize wants the client's protocolVersion"}
	}
	version := supportedVersions()[0]
	if slices.Contains(supportedVersions(), p.ProtocolVersion) {
		version = p.ProtocolVersion
	}
	caps := map[string]any{"tools": map[string]any{"listChanged": false}}
	if len(s.resources) > 0 {
		caps["resources"] = map[string]any{"listChanged": false, "subscribe": false}
	}
	if len(s.prompts) > 0 {
		caps["prompts"] = map[string]any{"listChanged": false}
	}
	res := map[string]any{
		"protocolVersion": version,
		"capabilities":    caps,
		"serverInfo":      map[string]any{"name": s.info.Name, "version": s.info.Version},
	}
	if s.info.Instructions != "" {
		res["instructions"] = s.info.Instructions
	}
	return res, nil
}

func (s *Server) toolList() []map[string]any {
	out := make([]map[string]any, 0, len(s.tools))
	for _, t := range s.tools {
		entry := map[string]any{
			"name": t.Name, "description": t.Description, "inputSchema": t.InputSchema,
			"annotations": toolHints(t),
		}
		if t.Title != "" {
			entry["title"] = t.Title
		}
		out = append(out, entry)
	}
	return out
}

// startCall runs a tools/call on its own goroutine, after the one before it, and answers it. The id is kept while it runs
// so that a notifications/cancelled can cancel it.
func (s *Server) startCall(ctx context.Context, req request) {
	callCtx, cancel := context.WithCancel(ctx)
	key := string(req.ID)
	s.cancelsMu.Lock()
	s.cancels[key] = cancel
	s.cancelsMu.Unlock()
	s.queue <- func() {
		defer cancel()
		result, rerr := s.call(callCtx, req.Params)
		s.cancelsMu.Lock()
		delete(s.cancels, key)
		s.cancelsMu.Unlock()
		if rerr != nil {
			_ = s.reply(response{ID: req.ID, Error: rerr})
			return
		}
		_ = s.reply(response{ID: req.ID, Result: result})
	}
}

// cancelCall cancels the call a notifications/cancelled names; a call that is not running is ignored, as the protocol says.
func (s *Server) cancelCall(params json.RawMessage) {
	var p struct {
		RequestID json.RawMessage `json:"requestId"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	s.cancelsMu.Lock()
	cancel := s.cancels[string(p.RequestID)]
	s.cancelsMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func toolHints(t Tool) map[string]any {
	h := map[string]any{"readOnlyHint": t.ReadOnly, "openWorldHint": t.OpenWorld}
	if !t.ReadOnly {
		h["destructiveHint"] = t.Destructive
		h["idempotentHint"] = t.Idempotent
	}
	return h
}

func (s *Server) call(ctx context.Context, params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
		return nil, &rpcError{Code: codeInvalidParams, Message: "tools/call wants a tool name and its arguments"}
	}
	i := slices.IndexFunc(s.tools, func(t Tool) bool { return t.Name == p.Name })
	if i < 0 {
		names := make([]string, 0, len(s.tools))
		for _, t := range s.tools {
			names = append(names, t.Name)
		}
		near := Closest(p.Name, names, 3)
		if len(near) == 0 {
			near = names
		}
		return failureResult(Fail(CodeNotFound, "there is no tool %q; tools/list names them", p.Name).Suggesting(near...)), nil
	}
	if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
		p.Arguments = json.RawMessage("{}")
	}
	if f := validateArguments(p.Name, s.tools[i].InputSchema, s.tools[i].Gated, p.Arguments); f != nil {
		return failureResult(f), nil
	}
	if ctx.Err() != nil { // cancelled while it waited its turn: it must not run, least of all write
		return failureResult(Fail(CodeInternal, "the call was cancelled before it started")), nil
	}
	res, err := s.safeHandle(ctx, s.tools[i], p.Arguments)
	if err != nil {
		if ctx.Err() != nil {
			return failureResult(Fail(CodeInternal, "the call was cancelled")), nil
		}
		return failureResult(AsFailure(err)), nil
	}
	out := map[string]any{"content": []map[string]any{{"type": "text", "text": res.Text}}}
	if res.Structured != nil {
		out["structuredContent"] = res.Structured
	}
	return out, nil
}

// failureResult is a failed tool call: the text for the model to read, and the same as structured data.
func failureResult(f *Failure) map[string]any {
	return map[string]any{
		"isError":           true,
		"content":           []map[string]any{{"type": "text", "text": f.Text()}},
		"structuredContent": map[string]any{"error": f},
	}
}

// safeHandle runs a handler and turns a panic into an internal failure: one tool's bug must not end the session, which
// holds every handle the model is still reading.
func (s *Server) safeHandle(ctx context.Context, t Tool, args json.RawMessage) (res Result, err error) {
	defer func() {
		if r := recover(); r != nil {
			res, err = Result{}, Fail(CodeInternal, "the tool %s failed in a way it did not expect; nothing more was done by this call", t.Name)
		}
	}()
	return t.Handler(ctx, args)
}
