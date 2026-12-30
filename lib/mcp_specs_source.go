// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/mcp"
)

// The newer description a spec tool compares with is the one the collection recorded for the kept description: a one-line
// file beside it, descriptions/<name>.source, that the person writes (the model cannot: no tool writes it). The line is an
// http(s) address or a path inside the collection. A tool never takes an address or a path from the model, so what it
// fetches or reads is only what the person put there.

const (
	// specSourceSuffix is the suffix of the file that records where a kept description came from.
	specSourceSuffix = ".source"
	// maxSpecSourceFile bounds that file: it holds one line.
	maxSpecSourceFile = 2 << 10
)

// specSource is where the newer description is read from.
type specSource struct {
	URL   string // an http(s) address, or ""
	Rel   string // else a slash path inside the collection
	Label string // what the model is shown: no credentials, no query
}

func (s specSource) kind() string {
	if s.URL != "" {
		return "url"
	}
	return "file"
}

// recordedSource reads the source the collection recorded for a kept description.
func (m *mcpTools) recordedSource(kept KeptSpec) (specSource, *mcp.Failure) {
	file := filepath.Join(filepath.Dir(kept.File), kept.Name+specSourceSuffix)
	rel := "descriptions/" + kept.Name + specSourceSuffix
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return specSource{}, mcp.Fail(mcp.CodeNotFound, "the collection records no source for %q, so there is nothing to compare it with; the person records one by putting an https address or a path inside the collection, on one line, in %s", kept.Name, rel).
			With("how", "this tool never takes an address or a path from the model, so it cannot be given one here")
	}
	if info.Size() > maxSpecSourceFile {
		return specSource{}, mcp.Fail(mcp.CodeOutOfScope, "%s is larger than %d bytes: it should hold one line", rel, maxSpecSourceFile)
	}
	data, err := os.ReadFile(file) //nolint:gosec // the file sits beside the kept description, in the collection
	if err != nil {
		return specSource{}, mcp.Fail(mcp.CodeInternal, "%s cannot be read", rel)
	}
	line := firstSourceLine(string(data))
	if line == "" {
		return specSource{}, mcp.Fail(mcp.CodeNotFound, "%s is empty: the person writes the source there, one line", rel)
	}
	src, f := parseSpecSource(line, rel)
	if f != nil {
		return specSource{}, f
	}
	return src, nil
}

// firstSourceLine is the first line that is not blank and not a # comment.
func firstSourceLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			return l
		}
	}
	return ""
}

// parseSpecSource decides what a recorded line is and whether this server will read it.
func parseSpecSource(line, where string) (specSource, *mcp.Failure) {
	if IsImportURL(line) {
		return parseSourceURL(line, where)
	}
	if strings.Contains(line, "://") || filepath.IsAbs(line) || strings.HasPrefix(line, "/") || strings.HasPrefix(line, `\`) ||
		!filepath.IsLocal(filepath.FromSlash(line)) {
		return specSource{}, mcp.Fail(mcp.CodeOutOfScope, "the source in %s is not an http(s) address or a path inside the collection, so it is not read", where)
	}
	rel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(line)))
	return specSource{Rel: rel, Label: rel}, nil
}

// resolvesPrivate says whether a host name points at a private, link-local or unspecified address. A name that does not
// resolve is not private: the fetch will fail on its own.
func resolvesPrivate(host string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(addrs, func(a net.IPAddr) bool {
		return a.IP.IsPrivate() || a.IP.IsLinkLocalUnicast() || a.IP.IsUnspecified() || a.IP.IsMulticast() || a.IP.IsLoopback()
	})
}

// parseSourceURL accepts https, and http only for this computer; credentials in the address and addresses of a private
// network are refused. A name that resolves to a private address cannot be told here: the fetch sends no credentials and
// its answer is only compared, never shown.
func parseSourceURL(line, where string) (specSource, *mcp.Failure) {
	u, err := url.Parse(line)
	if err != nil || u.Hostname() == "" {
		return specSource{}, mcp.Fail(mcp.CodeOutOfScope, "the source in %s is not a valid address", where)
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	loopback := host == "localhost" || (ip != nil && ip.IsLoopback())
	switch {
	case u.User != nil:
		return specSource{}, mcp.Fail(mcp.CodeOutOfScope, "the source in %s holds credentials; a description that needs them cannot be read by this tool", where)
	case u.Scheme != "https" && !loopback:
		return specSource{}, mcp.Fail(mcp.CodeOutOfScope, "the source in %s is not encrypted (http); only https, or http on this computer, is read", where)
	case ip != nil && !loopback && (ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast()):
		return specSource{}, mcp.Fail(mcp.CodeOutOfScope, "the source in %s is an address of a private network, so it is not read", where)
	}
	if ip == nil && !loopback && resolvesPrivate(host) {
		return specSource{}, mcp.Fail(mcp.CodeOutOfScope, "the source in %s is a name that points into a private network, so it is not read", where)
	}
	label := u.Scheme + "://" + u.Host + u.EscapedPath()
	if u.RawQuery != "" {
		label += "?…"
	}
	return specSource{URL: line, Label: label}, nil
}

// readSource reads the newer description from its source: a fetch of the recorded address, with the library's own limits
// and time-out, or the recorded file.
func (m *mcpTools) readSource(ctx context.Context, root string, src specSource) ([]byte, *mcp.Failure) {
	if src.URL != "" {
		data, _, err := fetchRecordedSource(ctx, src.URL)
		if err != nil {
			return nil, m.sourceFailure(src, err)
		}
		return data, nil
	}
	data, err := readInside(root, src.Rel)
	if err != nil {
		return nil, m.sourceFailure(src, err)
	}
	return data, nil
}

// sourceFailure is a source that could not be read, said without the address' query.
func (m *mcpTools) sourceFailure(src specSource, err error) *mcp.Failure {
	text := err.Error()
	if src.URL != "" {
		if u, perr := url.Parse(src.URL); perr == nil {
			text = strings.ReplaceAll(text, u.Redacted(), src.Label)
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		text = "it did not answer in time"
	}
	return mcp.Fail(mcp.CodeUpstream, "the recorded source %s could not be read: %s", src.Label, clipText(specsFirstLine(m.mask.String(text)), specTextMax)).
		With("how", "the source is the person's to fix; try again later")
}

// readInside reads a file of the collection by its slash path, refusing a link that leads out of it.
func readInside(root, rel string) ([]byte, error) {
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, errors.New("the collection folder cannot be read")
	}
	target, err := filepath.EvalSymlinks(filepath.Join(rootReal, filepath.FromSlash(rel)))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("there is no file %s in the collection", rel)
		}
		return nil, fmt.Errorf("%s cannot be read", rel)
	}
	if inside, rerr := filepath.Rel(rootReal, target); rerr != nil || !filepath.IsLocal(inside) {
		return nil, fmt.Errorf("%s is a link that leads out of the collection", rel)
	}
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a file", rel)
	}
	if info.Size() > fetchMaxSize {
		return nil, fmt.Errorf("%s is larger than %d MiB", rel, fetchMaxSize>>20)
	}
	data, err := os.ReadFile(target) //nolint:gosec // resolved, and checked to be a plain file inside the collection
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read", rel)
	}
	return data, nil
}

// specTextMax is how much of a text that came from a description a result holds.
const specTextMax = 160

// clipText cuts s to n runes, with an ellipsis.
func clipText(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func specsFirstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}
