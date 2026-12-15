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
	info  Info
	tools []Tool
	mu    sync.Mutex // guards out: replies are written whole
	out   io.Writer
}

// New returns a server for the tools. Tool names must be unique.
func New(info Info, tools []Tool) (*Server, error) {
	seen := map[string]bool{}
	for _, t := range tools {
		if t.Name == "" || t.Handler == nil || seen[t.Name] {
			return nil, fmt.Errorf("tool %q: the name is empty or repeated, or there is no handler", t.Name)
		}
		seen[t.Name] = true
	}
	return &Server{info: info, tools: slices.Clone(tools)}, nil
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

// Serve reads messages from in and writes replies to out until in ends or ctx is cancelled. Messages are handled one
// at a time, in order, so a long tool call holds the next message back. It returns nil when the input ends.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	s.out = out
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
		return nil
	}
	result, rerr := s.dispatch(ctx, req)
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

func (s *Server) dispatch(ctx context.Context, req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return s.initialize(req.Params)
	case "ping":
		return struct{}{}, nil
	case "tools/list":
		return map[string]any{"tools": s.toolList()}, nil
	case "tools/call":
		return s.call(ctx, req.Params)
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
	res := map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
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
			"annotations": map[string]any{"readOnlyHint": t.ReadOnly},
		}
		if t.Title != "" {
			entry["title"] = t.Title
		}
		out = append(out, entry)
	}
	return out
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
		return nil, &rpcError{Code: codeInvalidParams, Message: "unknown tool " + p.Name}
	}
	if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
		p.Arguments = json.RawMessage("{}")
	}
	res, err := s.tools[i].Handler(ctx, p.Arguments)
	if err != nil {
		return map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": err.Error()}}}, nil
	}
	out := map[string]any{"content": []map[string]any{{"type": "text", "text": res.Text}}}
	if res.Structured != nil {
		out["structuredContent"] = res.Structured
	}
	return out, nil
}
