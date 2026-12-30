// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/names"
	"github.com/githugt/flowi/lib/internal/rootpath"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/vault"
)

// saveDir is where this request version's responses are kept.
func (x *execution) saveDir() string {
	key := ResponseKey(x.version.Label, x.c.overlayName())
	return filepath.Join(x.r.deps.DataDir(x.c.collection.Manifest.ID), "responses", string(x.c.request.ID), key)
}

// File modes. Before: every file written here was 0644, so saved responses, run reports and saved data in the data
// directory were readable by other users of the machine, though they can hold server-issued tokens.
const (
	dataFileMode   os.FileMode = 0o600 // the data directory: private to the person
	sharedFileMode os.FileMode = 0o644 // pinned examples: they live in the collection and are committed
)

// ResponseKey names the folder that keeps a version's saved responses. A send
// with a flowi overlay keeps its own, so a VIP response never overwrites the
// base one: "1" for the plain version, "1--vip" with the overlay vip. Version
// labels are numbers, so the double hyphen cannot be part of one.
func ResponseKey(version, overlay string) string {
	version, overlay = model.PathSafe(version), model.PathSafe(overlay)
	if overlay == "" {
		return version
	}
	return version + "--" + overlay
}

// saveRecord writes the masked record per the saving policy: none, last,
// or per-status (which also keeps last.json, so "last response" views
// always have something).
func saveRecord(rec *Record, dir, policy string, m vault.Masker) ([]string, error) {
	if rec == nil || policy == "none" || policy == "" {
		return nil, nil
	}
	// Before: MarshalIndent encoded the record and then indented a second copy of it, and append(data, '\n') made a
	// third; for a big response that was most of the cost of saving it. The text is now encoded into one buffer and
	// indented into another, both kept from one send to the next. The encoder ends the text with its newline, which
	// Indent keeps.
	re := recordEncoders.Get().(*recordEncoder)
	re.compact.Reset()
	re.indented.Reset()
	defer func() {
		if re.compact.Cap() <= maxPooledBuffer && re.indented.Cap() <= maxPooledBuffer { // a rare huge body is let go
			recordEncoders.Put(re)
		}
	}()
	if err := re.enc.Encode(rec.Masked(m)); err != nil {
		return nil, fmt.Errorf("encoding response record: %w", err)
	}
	if err := json.Indent(&re.indented, re.compact.Bytes(), "", "  "); err != nil {
		return nil, fmt.Errorf("encoding response record: %w", err)
	}
	data := re.indented.Bytes()
	names := []string{"last.json"}
	if policy == "per-status" {
		names = []string{statusFileName(rec) + ".json", "last.json"}
	}
	var written []string
	for _, name := range names {
		file := filepath.Join(dir, name)
		if err := writeFileAtomic(file, data, dataFileMode); err != nil {
			return written, err
		}
		written = append(written, file)
	}
	return written, nil
}

// recordEncoder is an encoder with the two buffers saveRecord works in.
type recordEncoder struct {
	compact, indented bytes.Buffer
	enc               *json.Encoder
}

// recordEncoders holds the encoders saveRecord uses.
var recordEncoders = sync.Pool{New: func() any { //nolint:gochecknoglobals // a buffer pool is process-wide by nature
	re := &recordEncoder{}
	re.enc = json.NewEncoder(&re.compact)
	return re
}}

// maxPooledBuffer is the largest buffer kept for reuse.
const maxPooledBuffer = 4 << 20

// statusFileName names the per-status file of a record: the status code,
// or the outcome for an async record (which has no status).
func statusFileName(rec *Record) string {
	if rec.HasMessages() {
		return rec.Outcome
	}
	return strconv.Itoa(rec.Status)
}

// example is a pinned example response: what impact analysis compares
// consumers against.
type example struct {
	Version string   `json:"version,omitempty"` // the request version it came from; unversioned examples apply to all
	Status  int      `json:"status"`
	Headers []Header `json:"headers,omitempty"`
	Body    any      `json:"body"`
}

// ErrExampleName is returned for a pin name that is not a plain file name.
var ErrExampleName = errors.New("example names use letters, digits, '.', '_' and '-', and do not start with '.'")

// ValidExampleName reports whether name can be a pinned example's file
// name: it must not reach outside the examples directory.
func ValidExampleName(name string) bool { return names.Valid(name) }

// PinExample writes rec as <request>.examples/<name>.json next to the
// request file (name defaults to the status code). rec must already be
// masked, as every record from a SendResult is.
func PinExample(rec Record, requestFile, name string) (string, error) {
	if name == "" {
		name = strconv.Itoa(rec.Status)
	}
	if !ValidExampleName(name) {
		return "", fmt.Errorf("pinning %q: %w", name, ErrExampleName)
	}
	var body any = rec.Body.Text
	if rec.Body.Parsed() != nil {
		body = rec.Body.Parsed()
	}
	// Before: only the values of known vault secrets were masked, so a login response put its access_token,
	// refresh_token and Set-Cookie into the repository. The importers' rule for credential names (the one that keeps
	// credentials out of imported files) now applies: the shape stays, which is all a contract check needs.
	body, _ = importers.RedactJSON(body)
	data, err := json.MarshalIndent(example{Version: rec.Version, Status: rec.Status, Headers: redactedHeaders(rec.Header), Body: body}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encoding example: %w", err)
	}
	file := ExampleFile(requestFile, name)
	if err := rootpath.Writable(file); err != nil {
		return "", err
	}
	if err := writeFileAtomic(file, append(data, '\n'), sharedFileMode); err != nil {
		return "", err
	}
	return file, nil
}

// pinLargeBody is the size from which a pinned body is worth a warning: it is committed with the collection.
const pinLargeBody = 256 << 10

// PinWarning says what is wrong with pinning rec, or "" when nothing is. A binary body is not written (the example
// keeps its headers and an empty body), and a big one lands in the repository.
//
// Before: a binary response pinned as an empty body and a 10 MiB JSON was committed, with no word on either.
func PinWarning(rec Record) string {
	b := rec.Body
	if b.Text == "" && b.Parsed() == nil && (b.Base64 != "" || b.File != "" || b.Size > 0) {
		return "The body is binary or a file, so the example keeps the headers and no body."
	}
	if b.Size > pinLargeBody {
		return fmt.Sprintf("The body is %d KiB: the example is committed with the collection.", b.Size>>10)
	}
	return ""
}

// redactedHeaders is headers with the value of each credential header (Set-Cookie, Authorization, X-Api-Key) replaced.
func redactedHeaders(headers []Header) []Header {
	out := make([]Header, len(headers))
	for i, h := range headers {
		if importers.SensitiveHeader(h.Name) {
			h.Value = importers.Redacted
		}
		out[i] = h
	}
	return out
}

// autoPin pins a finished send as an example, as the responses.pin setting
// says (see PinExample): "first" only when the status has no example yet,
// "last" always. It returns the file written, "" when nothing was pinned.
// A record without a status code (a cancelled or failed connection) is not an
// example of anything.
func autoPin(rec *Record, requestFile, policy string, m vault.Masker) (string, error) {
	if rec == nil || requestFile == "" || (policy != "first" && policy != "last") || rec.Status == 0 {
		return "", nil
	}
	name := strconv.Itoa(rec.Status)
	if policy == "first" {
		if _, err := os.Stat(ExampleFile(requestFile, name)); err == nil {
			return "", nil
		}
	}
	return PinExample(rec.Masked(m), requestFile, name)
}

// ExampleFile is where the pinned example called name of a request file lives.
func ExampleFile(requestFile, name string) string {
	return filepath.Join(strings.TrimSuffix(requestFile, ".req.yaml")+".examples", name+".json")
}

// writeFileAtomic writes through a temp file and a rename, so a reader
// never sees half a file. mode is dataFileMode for what lives in the data directory (responses, run reports: they
// can hold tokens the server issued) and sharedFileMode for what is meant to sit in a repository.
func writeFileAtomic(file string, data []byte, mode os.FileMode) error {
	return writeAtomic(file, mode, func(f *os.File) error { _, err := f.Write(data); return err })
}

// writeFileAtomicString is writeFileAtomic for text, which it writes without making a byte copy of it first.
func writeFileAtomicString(file, data string, mode os.FileMode) error {
	return writeAtomic(file, mode, func(f *os.File) error { _, err := f.WriteString(data); return err })
}

// writeAtomic writes through a temporary file in the same directory and renames it into place.
func writeAtomic(file string, mode os.FileMode, write func(*os.File) error) error {
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("writing %s: %w", file, err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // removes the temp file only if the rename did not happen
	err = write(tmp)
	if err == nil {
		err = tmp.Chmod(mode)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), file)
	}
	if err != nil {
		return fmt.Errorf("writing %s: %w", file, err)
	}
	return nil
}
