// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/secprobe"

	"github.com/githugt/flowi/app/internal/vm"
)

// SecurityService is the security check page. It runs one request at a time, so the page can show each row as it
// arrives and be stopped between two.
type SecurityService struct {
	app *App

	mu sync.Mutex
	// findings are what the last checks found, by request and check, for the buttons under a finding.
	findings map[string]secprobe.Finding
}

// SecurityCheckItem is a check that can be ticked.
type SecurityCheckItem struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Column string `json:"column"`
	Calls  int    `json:"calls"`
}

// SecurityCollection is a collection that has requests to check, and where it may be checked.
type SecurityCollection struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Envs      []string          `json:"envs"` // without the protected ones
	Protected []string          `json:"protected"`
	Requests  []SecurityRequest `json:"requests"`
}

// SecurityRequest is a request of the table.
type SecurityRequest struct {
	ID      string `json:"id"`
	Method  string `json:"method"`
	Path    string `json:"path"`    // of the request file
	Address string `json:"address"` // the path of its URL
	Writes  bool   `json:"writes"`
}

// SecurityCell is what one check says about one request.
type SecurityCell struct {
	Check   string `json:"check"`
	Verdict string `json:"verdict"`
	Why     string `json:"why"`
	Title   string `json:"title"` // of the finding, "" when there is none
	Sent    string `json:"sent"`
	Got     string `json:"got"`
	CanKeep bool   `json:"canKeep"`
}

// SecurityRow is a checked request.
type SecurityRow struct {
	Problem string         `json:"problem"`
	Cells   []SecurityCell `json:"cells"`
}

// SecurityAsk is what to check with.
type SecurityAsk struct {
	Collection string   `json:"collection"`
	Env        string   `json:"env"`
	Checks     []string `json:"checks"`
	Other      string   `json:"other"` // the secret that holds another user's token
	Writes     bool     `json:"writes"`
}

// Checks are the checks, in the order they are shown.
func (s *SecurityService) Checks() []SecurityCheckItem {
	out := []SecurityCheckItem{}
	for _, c := range secprobe.All() {
		label, column := securityWords(c)
		out = append(out, SecurityCheckItem{ID: string(c), Label: label, Column: column, Calls: c.Calls()})
	}
	return out
}

func securityWords(c secprobe.Check) (label, column string) {
	switch c {
	case secprobe.NoToken:
		return "No token", "No token"
	case secprobe.Altered:
		return "Altered token", "Altered"
	case secprobe.Other:
		return "Another user", "Other user"
	case secprobe.CORS:
		return "CORS from elsewhere", "CORS"
	case secprobe.Cookies:
		return "Cookie flags", "Cookies"
	case secprobe.Headers:
		return "Security headers", "Headers"
	case secprobe.Leaks:
		return "Secrets and stack traces", "Leaks"
	}
	return string(c), string(c)
}

// Collections are the collections with HTTP requests.
func (s *SecurityService) Collections() []SecurityCollection {
	out := []SecurityCollection{}
	for _, c := range s.app.backend.Collections() {
		item := SecurityCollection{ID: string(c.Manifest.ID), Name: c.Manifest.Name, Envs: []string{}, Protected: []string{}, Requests: []SecurityRequest{}}
		for _, e := range c.Environments {
			if e.Protected {
				item.Protected = append(item.Protected, e.Name)
			} else {
				item.Envs = append(item.Envs, e.Name)
			}
		}
		for _, r := range s.app.backend.SecurityRequests(c.Manifest.ID) {
			item.Requests = append(item.Requests, SecurityRequest{ID: string(r.ID), Method: r.Method, Path: r.Path, Address: addressPath(r.URL, r.Path), Writes: r.Writes})
		}
		if len(item.Requests) > 0 {
			slices.SortFunc(item.Requests, func(a, b SecurityRequest) int { return strings.Compare(a.Path, b.Path) })
			out = append(out, item)
		}
	}
	return out
}

// addressPath is the path of a URL as written, without the server ("{{env.base_url}}/orders" is "/orders"), else name.
func addressPath(url, name string) string {
	rest := url
	if _, after, ok := strings.Cut(rest, "://"); ok {
		rest = after
	}
	i := 0
	for strings.HasPrefix(rest[i:], "{{") {
		end := strings.Index(rest[i:], "}}")
		if end < 0 {
			break
		}
		i += end + 2
	}
	if slash := strings.IndexByte(rest[i:], '/'); slash >= 0 {
		path, _, _ := strings.Cut(rest[i+slash:], "?")
		return path
	}
	return name
}

// Check sends one request and its changed copies.
func (s *SecurityService) Check(ctx context.Context, ask SecurityAsk, request string) (SecurityRow, error) {
	checks := make([]secprobe.Check, len(ask.Checks))
	for i, c := range ask.Checks {
		checks[i] = secprobe.Check(c)
	}
	res, err := s.app.backend.CheckSecurity(ctx, flowi.SecurityOptions{
		Collection: model.ID(ask.Collection), Env: ask.Env, Checks: checks, OtherSecret: ask.Other, Writes: ask.Writes,
	}, model.ID(request))
	if err != nil {
		return SecurityRow{}, errors.New(vm.ErrorText(err))
	}
	row := SecurityRow{Problem: res.Problem, Cells: []SecurityCell{}}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.findings == nil {
		s.findings = map[string]secprobe.Finding{}
	}
	for _, c := range res.Cells {
		cell := SecurityCell{Check: string(c.Check), Verdict: string(c.Verdict), Why: c.Why}
		key := findingKey(request, string(c.Check))
		delete(s.findings, key)
		if f := c.Finding; f != nil {
			cell.Title, cell.Sent, cell.Got, cell.CanKeep = f.Title, f.Sent, f.Got, len(f.Remove)+len(f.Set) > 0
			s.findings[key] = *f
		}
		row.Cells = append(row.Cells, cell)
	}
	return row, nil
}

func findingKey(request, check string) string { return request + "\x00" + check }

func (s *SecurityService) finding(request, check string) (secprobe.Finding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.findings[findingKey(request, check)]
	if !ok {
		return f, errors.New("run the check again: this finding is no longer kept")
	}
	return f, nil
}

// Report is a finding written out for a bug report. title names the request ("GET /orders").
func (s *SecurityService) Report(request, check, title, why string) (string, error) {
	f, err := s.finding(request, check)
	if err != nil {
		return "", err
	}
	label, _ := securityWords(secprobe.Check(check))
	return fmt.Sprintf("## %s: %s\n\nCheck: %s\n\n%s\n\nSent:\n\n```\n%s\n```\n\nReceived:\n\n```\n%s\n```\n", title, f.Title, label, why, f.Sent, f.Got), nil
}

// Keep writes a finding as a request that expects to be refused, and opens it.
func (s *SecurityService) Keep(request, check string) error {
	f, err := s.finding(request, check)
	if err != nil {
		return err
	}
	s.app.actor.Do(func() {
		s.app.workspace.CreateSecurityTest(f,
			func(node string) { s.app.emit("open", node) },
			func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) })
	})
	return nil
}
