// SPDX-License-Identifier: Apache-2.0

// Package secretcmd reads a secret's value by running a command the person defined in their own settings.
//
// Safety rests on two rules. A provider (name, argv, timeout) is only ever built from the personal setting
// secrets.providers: a collection file names a provider and a reference and nothing more. And the reference is one
// argument of the command, handed to the program directly: there is no shell, so it cannot add commands, and one that
// starts with "-" is refused so it cannot become an option.
package secretcmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Limits.
const (
	// DefaultTimeout is how long a provider command may take unless its definition says otherwise.
	DefaultTimeout = 15 * time.Second
	// MaxTimeout caps a definition's timeout: a secret read that takes minutes is a hang.
	MaxTimeout = 5 * time.Minute
	// maxOutput caps what is read from a command: a secret is short.
	maxOutput = 64 << 10
	// maxDetail caps the part of a command's error output that is shown.
	maxDetail = 200
	// waitDelay is how long after the command is killed its output pipes are waited for.
	waitDelay = time.Second
)

// refPlaceholder is the argv word that is replaced by the reference. Without one the reference is appended.
const refPlaceholder = "{ref}"

// Provider is one defined provider.
type Provider struct {
	Name    string
	Argv    []string
	Timeout time.Duration
}

// Kind says why a read failed.
type Kind int

// Kinds of failure.
const (
	KindUnknown Kind = iota + 1 // the provider is not defined
	KindFailed                  // the command could not start, exited non-zero, or printed nothing
	KindTimeout                 // the command did not finish in time
)

// Error is a failed read. It never carries the command's output, only a short, single-line reason.
type Error struct {
	Kind     Kind
	Provider string
	Timeout  time.Duration // for KindTimeout
	Detail   string
}

func (e *Error) Error() string {
	switch e.Kind {
	case KindUnknown:
		return fmt.Sprintf("provider %q is not defined", e.Provider)
	case KindTimeout:
		return fmt.Sprintf("provider %q did not answer within %s", e.Provider, e.Timeout)
	}
	return fmt.Sprintf("provider %q: %s", e.Provider, e.Detail)
}

// Runner runs argv with ctx and returns what it printed to standard output. A non-zero exit is an *ExitError.
type Runner func(ctx context.Context, argv []string) (stdout []byte, err error)

// ExitError is a command that ran and failed.
type ExitError struct {
	Code   int
	Stderr string
}

func (e *ExitError) Error() string {
	if e.Stderr == "" {
		return fmt.Sprintf("exited with status %d", e.Code)
	}
	return fmt.Sprintf("exited with status %d: %s", e.Code, e.Stderr)
}

// ParseProviders reads the entries of secrets.providers: name=command or name@timeout=command, where the command is
// words separated by spaces (quote a word with " or ' to hold a space; there is no shell and no expansion).
func ParseProviders(entries []string) (map[string]Provider, error) {
	out := make(map[string]Provider, len(entries))
	for i, entry := range entries {
		p, err := parseProvider(entry)
		if err != nil {
			return nil, fmt.Errorf("secrets.providers[%d]: %w", i, err)
		}
		if _, dup := out[p.Name]; dup {
			return nil, fmt.Errorf("secrets.providers[%d]: provider %q is defined twice", i, p.Name)
		}
		out[p.Name] = p
	}
	return out, nil
}

func parseProvider(entry string) (Provider, error) {
	head, command, ok := strings.Cut(entry, "=")
	if !ok {
		return Provider{}, errors.New("want name=command, for example op=op read")
	}
	name, timeout, err := parseHead(strings.TrimSpace(head))
	if err != nil {
		return Provider{}, err
	}
	argv, err := SplitCommand(command)
	if err != nil {
		return Provider{}, err
	}
	if len(argv) == 0 {
		return Provider{}, fmt.Errorf("provider %q has no command", name)
	}
	return Provider{Name: name, Argv: argv, Timeout: timeout}, nil
}

func parseHead(head string) (string, time.Duration, error) {
	name, limit, hasLimit := strings.Cut(head, "@")
	if !validName(name) {
		return "", 0, fmt.Errorf("%q is not a provider name: use letters, digits, - and _", name)
	}
	if !hasLimit {
		return name, DefaultTimeout, nil
	}
	d, err := time.ParseDuration(limit)
	if err != nil || d <= 0 || d > MaxTimeout {
		return "", 0, fmt.Errorf("timeout %q of provider %q must be a duration up to %s, such as 30s", limit, name, MaxTimeout)
	}
	return name, d, nil
}

func validName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		ok := r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !ok {
			return false
		}
	}
	return true
}

// SplitCommand splits a command line into words: spaces separate, "..." and '...' group (a backslash inside double
// quotes escapes the next character). Nothing is expanded.
func SplitCommand(s string) ([]string, error) {
	var words []string
	var cur strings.Builder
	inWord := false
	var quote rune
	escaped := false
	for _, r := range s {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case quote == '"' && r == '\\':
			escaped = true
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			cur.WriteRune(r)
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case r == ' ' || r == '\t':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, errors.New("a quote is not closed")
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words, nil
}

// Resolver reads secrets through the defined providers and keeps every answer, so a command runs once per
// reference however often the secret is read. Make one per run. It is safe for concurrent use.
type Resolver struct {
	providers map[string]Provider
	defineErr error
	run       Runner

	mu    sync.Mutex // held while a command runs, so the same reference is never asked twice at once
	cache map[string]result
}

type result struct {
	value string
	err   error
}

// NewResolver builds a resolver over the entries of secrets.providers. A bad definition does not stop the run:
// it is reported when a secret needs a provider. A nil run uses ExecRunner.
func NewResolver(entries []string, run Runner) *Resolver {
	providers, err := ParseProviders(entries)
	if run == nil {
		run = ExecRunner
	}
	return &Resolver{providers: providers, defineErr: err, run: run, cache: map[string]result{}}
}

// Resolve returns the value the provider gives for ref. Failures are *Error.
func (r *Resolver) Resolve(provider, ref string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := provider + "\x00" + ref
	if res, ok := r.cache[key]; ok {
		return res.value, res.err
	}
	value, err := r.read(provider, ref)
	r.cache[key] = result{value, err}
	return value, err
}

func (r *Resolver) read(provider, ref string) (string, error) {
	p, ok := r.providers[provider]
	if !ok {
		if r.defineErr != nil {
			return "", &Error{Kind: KindFailed, Provider: provider, Detail: "the setting secrets.providers is not valid: " + r.defineErr.Error()}
		}
		return "", &Error{Kind: KindUnknown, Provider: provider}
	}
	if err := checkRef(ref); err != nil {
		return "", &Error{Kind: KindFailed, Provider: provider, Detail: err.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), p.Timeout)
	defer cancel()
	out, err := r.run(ctx, buildArgv(p.Argv, ref))
	if ctx.Err() != nil {
		return "", &Error{Kind: KindTimeout, Provider: provider, Timeout: p.Timeout}
	}
	if err != nil {
		return "", &Error{Kind: KindFailed, Provider: provider, Detail: oneLine(err.Error())}
	}
	value := strings.TrimRight(string(out), "\r\n")
	if value == "" {
		return "", &Error{Kind: KindFailed, Provider: provider, Detail: "the command printed nothing"}
	}
	return value, nil
}

// checkRef refuses a reference that is empty, holds a control character, or starts with "-" (it would be read as an
// option of the command).
func checkRef(ref string) error {
	switch {
	case ref == "":
		return errors.New("the reference is empty")
	case strings.HasPrefix(ref, "-"):
		return errors.New("the reference may not start with \"-\"")
	case strings.ContainsFunc(ref, func(r rune) bool { return r < ' ' || r == 0x7f }):
		return errors.New("the reference holds a control character")
	}
	return nil
}

// buildArgv puts ref where the {ref} word is, or at the end. The result shares nothing with argv.
func buildArgv(argv []string, ref string) []string {
	out := make([]string, 0, len(argv)+1)
	placed := false
	for _, w := range argv {
		if w == refPlaceholder {
			out, placed = append(out, ref), true
			continue
		}
		out = append(out, w)
	}
	if !placed {
		out = append(out, ref)
	}
	return out
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > maxDetail {
		s = strings.ToValidUTF8(s[:maxDetail], "") + "…"
	}
	if !utf8.ValidString(s) {
		return "unreadable error output"
	}
	return s
}

// ExecRunner runs argv directly (no shell) with no standard input, and returns its standard output.
func ExecRunner(ctx context.Context, argv []string) ([]byte, error) {
	if len(argv) == 0 {
		return nil, errors.New("no command")
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // argv comes from the person's own settings; the reference is one argument, never a shell
	var stdout, stderr limitedBuffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = waitDelay
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, &ExitError{Code: exit.ExitCode(), Stderr: oneLine(stderr.String())}
		}
		return nil, fmt.Errorf("starting %s: %w", argv[0], err)
	}
	return stdout.Bytes(), nil
}

// limitedBuffer keeps at most maxOutput bytes and drops the rest.
type limitedBuffer struct{ bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := maxOutput - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
