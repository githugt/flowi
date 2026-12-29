// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"encoding/json"
	"slices"
)

// Resource is a read-only document the client can list and read: a skill, a guide.
type Resource struct {
	URI         string
	Name        string
	Description string
	MIMEType    string
	Text        string
}

// Prompt is a named instruction the client can offer the person, with no arguments: it returns one message.
type Prompt struct {
	Name        string
	Description string
	Text        string
}

func (s *Server) resourceList() []map[string]any {
	out := make([]map[string]any, 0, len(s.resources))
	for _, r := range s.resources {
		out = append(out, map[string]any{"uri": r.URI, "name": r.Name, "description": r.Description, "mimeType": r.MIMEType, "size": len(r.Text)})
	}
	return out
}

func (s *Server) readResource(params json.RawMessage) (any, *rpcError) {
	var p struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.URI == "" {
		return nil, &rpcError{Code: codeInvalidParams, Message: "resources/read wants a uri"}
	}
	i := slices.IndexFunc(s.resources, func(r Resource) bool { return r.URI == p.URI })
	if i < 0 {
		return nil, &rpcError{Code: -32002, Message: "no resource " + p.URI + "; resources/list names them"}
	}
	r := s.resources[i]
	return map[string]any{"contents": []map[string]any{{"uri": r.URI, "mimeType": r.MIMEType, "text": r.Text}}}, nil
}

func (s *Server) promptList() []map[string]any {
	out := make([]map[string]any, 0, len(s.prompts))
	for _, p := range s.prompts {
		out = append(out, map[string]any{"name": p.Name, "description": p.Description})
	}
	return out
}

func (s *Server) getPrompt(params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
		return nil, &rpcError{Code: codeInvalidParams, Message: "prompts/get wants a name"}
	}
	i := slices.IndexFunc(s.prompts, func(pr Prompt) bool { return pr.Name == p.Name })
	if i < 0 {
		return nil, &rpcError{Code: codeInvalidParams, Message: "no prompt " + p.Name + "; prompts/list names them"}
	}
	pr := s.prompts[i]
	return map[string]any{
		"description": pr.Description,
		"messages":    []map[string]any{{"role": "user", "content": map[string]any{"type": "text", "text": pr.Text}}},
	}, nil
}
