// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/internal/names"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"
	"github.com/githugt/flowi/lib/serve/replay"
	"github.com/githugt/flowi/lib/store"
)

// ExampleInfo is what the list of a request's examples shows of one: facts about it, not its body. A short preview of
// the body is kept for a small file only.
type ExampleInfo struct {
	Name     string // the file name without .json
	Title    string // what the person called it; the name when it has none
	Scenario string
	Status   int
	Outcome  string
	Default  bool
	When     []examplefile.When
	Size     int64
	Preview  string
	// Problem is set when the file cannot be read: it is listed so it can be opened as text or deleted.
	Problem string
}

const (
	maxExampleRead    = 1 << 20  // a larger example is listed by its name only
	maxExamplePreview = 16 << 10 // a larger one has no preview
	previewRunes      = 140
)

// List lists the examples of request t, default first, then by name. A body is not read for the list beyond a
// short preview of a small file.
func (fa Examples) List(t RequestTarget) ([]ExampleInfo, error) {
	w := fa.w

	_, r, err := w.requestFor(t)
	if err != nil {
		return nil, err
	}
	return listExampleInfos(r.File), nil
}

func listExampleInfos(requestFile string) []ExampleInfo {
	if requestFile == "" {
		return nil
	}
	dir := strings.TrimSuffix(requestFile, ".req.yaml") + ".examples"
	entries, _ := os.ReadDir(dir) // no directory is the normal case
	var out []ExampleInfo
	for _, e := range entries {
		name, isJSON := strings.CutSuffix(e.Name(), ".json")
		if e.IsDir() || !isJSON || !names.Valid(name) {
			continue
		}
		info := ExampleInfo{Name: name, Title: name}
		if fi, err := e.Info(); err == nil {
			info.Size = fi.Size()
		}
		describeExample(filepath.Join(dir, e.Name()), &info)
		out = append(out, info)
	}
	slices.SortStableFunc(out, func(a, b ExampleInfo) int {
		if a.Default != b.Default {
			if a.Default {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

func describeExample(file string, info *ExampleInfo) {
	if info.Size > maxExampleRead {
		return
	}
	data, err := os.ReadFile(file) //nolint:gosec // the name was checked as a plain file name
	if err != nil {
		info.Problem = "the file cannot be read"
		return
	}
	f, err := examplefile.Parse(data)
	if err != nil {
		info.Problem = "the file is not a valid example"
		return
	}
	info.Status, info.Outcome, info.Scenario, info.Default, info.When = f.Status, f.Outcome, f.Scenario, f.Default, f.When
	if f.Title != "" {
		info.Title = f.Title
	}
	if info.Size <= maxExamplePreview {
		info.Preview = previewOf(examplefile.BodyText(f.Body))
	}
}

func previewOf(body string) string {
	flat := strings.Join(strings.Fields(body), " ")
	if r := []rune(flat); len(r) > previewRunes {
		return string(r[:previewRunes]) + "…"
	}
	return flat
}

// ErrExampleMissing is returned for an example that is not there.
var ErrExampleMissing = errors.New("that example is not there any more")

// Read reads one example of request t.
func (fa Examples) Read(t RequestTarget, name string) (examplefile.File, error) {
	w := fa.w

	file, err := w.exampleFile(t, name)
	if err != nil {
		return examplefile.File{}, err
	}
	data, err := os.ReadFile(file) //nolint:gosec // exampleFile checked the name
	if errors.Is(err, fs.ErrNotExist) {
		return examplefile.File{}, ErrExampleMissing
	}
	if err != nil {
		return examplefile.File{}, fmt.Errorf("reading the example %s: %w", name, err)
	}
	return examplefile.Parse(data)
}

func (w *Workspace) exampleFile(t RequestTarget, name string) (string, error) {
	_, r, err := w.requestFor(t)
	if err != nil {
		return "", err
	}
	if err := CheckExampleName(name); err != nil {
		return "", err
	}
	if name == "" {
		return "", errors.New("an example needs a name")
	}
	if r.File == "" {
		return "", errors.New("this request is not saved in a file yet")
	}
	return engine.ExampleFile(r.File, name), nil
}

// Save writes example name of request t. An empty name makes a new example, named after its title (or its
// outcome) and never over another one; the name used is returned. Saving an example as the default clears the mark
// on the others.
func (fa Examples) Save(t RequestTarget, name string, f examplefile.File) (string, error) {
	w := fa.w

	_, r, err := w.requestFor(t)
	if err != nil {
		return "", err
	}
	if r.File == "" {
		return "", errors.New("this request is not saved in a file yet")
	}
	if name == "" {
		name = freeExampleName(r.File, f)
	}
	if err := CheckExampleName(name); err != nil {
		return "", err
	}
	if f.Default {
		if err := w.clearDefaultExample(r.File, name); err != nil {
			return "", err
		}
	}
	data, err := f.Marshal()
	if err != nil {
		return "", err
	}
	return name, store.Apply([]store.FileChange{{File: engine.ExampleFile(r.File, name), New: data}})
}

// freeExampleName is a file name for a new example that no other example of the request has.
func freeExampleName(requestFile string, f examplefile.File) string {
	base := slugOf(f.Title)
	if base == "" {
		base = slugOf(f.Outcome)
	}
	if base == "" && f.Status != 0 {
		base = strconv.Itoa(f.Status)
	}
	if base == "" {
		base = "example"
	}
	name := base
	for i := 2; exampleFileThere(engine.ExampleFile(requestFile, name)); i++ {
		name = base + "-" + strconv.Itoa(i)
	}
	return name
}

func exampleFileThere(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

// slugOf turns a title into a file name: lowercase letters and digits, one dash between words.
func slugOf(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		default:
			dash = true
		}
	}
	name := b.String()
	if r := []rune(name); len(r) > 48 {
		name = strings.TrimRight(string(r[:48]), "-")
	}
	if !names.Valid(name) {
		return ""
	}
	return name
}

// SetDefault marks example name as the one served when nothing else decides, and clears the mark on the
// others; an empty name clears every mark.
func (fa Examples) SetDefault(t RequestTarget, name string) error {
	w := fa.w

	_, r, err := w.requestFor(t)
	if err != nil {
		return err
	}
	if name != "" {
		f, err := w.Examples().Read(t, name)
		if err != nil {
			return err
		}
		f.Default = true
		data, err := f.Marshal()
		if err != nil {
			return err
		}
		if err := store.Apply([]store.FileChange{{File: engine.ExampleFile(r.File, name), New: data}}); err != nil {
			return err
		}
	}
	return w.clearDefaultExample(r.File, name)
}

// clearDefaultExample removes the default mark from every example of the request file except keep.
func (w *Workspace) clearDefaultExample(requestFile, keep string) error {
	for _, info := range listExampleInfos(requestFile) {
		if !info.Default || info.Name == keep {
			continue
		}
		file := engine.ExampleFile(requestFile, info.Name)
		data, err := os.ReadFile(file) //nolint:gosec // the name came from the folder's own listing
		if err != nil {
			return fmt.Errorf("reading the example %s: %w", info.Name, err)
		}
		f, err := examplefile.Parse(data)
		if err != nil {
			continue
		}
		f.Default = false
		out, err := f.Marshal()
		if err != nil {
			return err
		}
		if err := store.Apply([]store.FileChange{{File: file, New: out}}); err != nil {
			return err
		}
	}
	return nil
}

// FromSaved makes an example from a saved response of request t: a copy, so later sends do not change it. Its
// headers have their credentials masked, as a pin does. The new example's name is returned.
func (fa Examples) FromSaved(t RequestTarget, version, saved string, with examplefile.File) (string, error) {
	w := fa.w

	rec, err := w.Responses().Record(t, version, saved)
	if err != nil {
		return "", err
	}
	_, r, err := w.requestFor(t)
	if err != nil {
		return "", err
	}
	name := freeExampleName(r.File, with)
	if _, err := engine.PinExample(rec, r.File, name); err != nil {
		return "", err
	}
	made, err := w.Examples().Read(t, name)
	if err != nil {
		return "", err
	}
	made.Title, made.Scenario, made.Outcome = with.Title, with.Scenario, cmp.Or(with.Outcome, rec.Outcome)
	data, err := made.Marshal()
	if err != nil {
		return "", err
	}
	return name, store.Apply([]store.FileChange{{File: engine.ExampleFile(r.File, name), New: data}})
}

// ExampleSample is a body that stands for an outcome of a request: an example, or a saved response.
type ExampleSample struct {
	From    string // the example's title, or "v3" for a saved response of version 3
	Name    string // the file's name
	Saved   bool
	Version string
	Body    any // the decoded JSON body; nil when it is not JSON
}

// Samples reads the JSON bodies of request t that answer with status (or, when outcome is set, that outcome):
// its examples, then its saved responses. Bodies that are not JSON are left out. The newest saved response of each
// version is the one read: that is what the replayer would serve.
func (fa Examples) Samples(t RequestTarget, status int, outcome string) ([]ExampleSample, error) {
	w := fa.w

	c, r, err := w.requestFor(t)
	if err != nil {
		return nil, err
	}
	var out []ExampleSample
	for _, info := range listExampleInfos(r.File) {
		if info.Problem != "" || !sameOutcome(info.Status, info.Outcome, status, outcome) {
			continue
		}
		f, err := w.Examples().Read(t, info.Name)
		if err != nil {
			continue
		}
		if body, ok := decodeJSON(f.Body); ok && body != nil {
			out = append(out, ExampleSample{From: info.Title, Name: info.Name, Body: body})
		}
	}
	root := filepath.Join(w.Collections().DataDir(c.Manifest.ID), "responses", string(r.ID))
	versions, _ := os.ReadDir(root)
	for _, v := range versions {
		if !v.IsDir() || !names.Valid(v.Name()) {
			continue
		}
		out = append(out, savedSamples(filepath.Join(root, v.Name()), v.Name(), status, outcome)...)
	}
	return out, nil
}

func sameOutcome(gotStatus int, gotOutcome string, status int, outcome string) bool {
	if outcome != "" {
		return gotOutcome == outcome
	}
	return gotStatus == status
}

func decodeJSON(raw []byte) (any, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || (raw[0] != '{' && raw[0] != '[') {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return nil, false
	}
	return v, true
}

// savedFiles lists the saved responses of one version folder: last.json repeats one of the per-status files, so it is
// left out when others exist, as the replayer does.
func savedFiles(dir string) []fs.DirEntry {
	entries, _ := os.ReadDir(dir)
	var out []fs.DirEntry
	for _, e := range entries {
		name, isJSON := strings.CutSuffix(e.Name(), ".json")
		if !e.IsDir() && isJSON && names.Valid(name) {
			out = append(out, e)
		}
	}
	if len(out) > 1 {
		out = slices.DeleteFunc(out, func(e fs.DirEntry) bool { return e.Name() == "last.json" })
	}
	return out
}

func savedSamples(dir, version string, status int, outcome string) []ExampleSample {
	var out []ExampleSample
	for _, e := range savedFiles(dir) {
		name := strings.TrimSuffix(e.Name(), ".json")
		if info, err := e.Info(); err != nil || info.Size() > maxExampleRead {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name())) //nolint:gosec // the name came from the folder's own listing
		if err != nil {
			continue
		}
		var rec struct {
			Status  int    `json:"status"`
			Outcome string `json:"outcome"`
			Body    struct {
				JSON json.RawMessage `json:"json"`
			} `json:"body"`
		}
		if json.Unmarshal(data, &rec) != nil || !sameOutcome(rec.Status, rec.Outcome, status, outcome) {
			continue
		}
		if body, ok := decodeJSON(rec.Body.JSON); ok {
			out = append(out, ExampleSample{From: "v" + version, Name: name, Saved: true, Version: version, Body: body})
		}
	}
	return out
}

// ExampleCall is a call to try against the examples of a request: the JSON body it carries, its query, and the
// steering headers it names.
type ExampleCall struct {
	Body    string
	Query   string // a raw query: page=2&sort=name
	Example string // X-Flowi-Example
	Status  int    // X-Flowi-Status
	// Sequence tries the call with the replayer's sequence mode on.
	Sequence bool
}

// TryCall says which example the replayer would answer a call to request t with, and why. It runs the
// replayer's own choosing code over the request's files.
func (fa Examples) TryCall(t RequestTarget, version string, call ExampleCall) (replay.Explanation, error) {
	w := fa.w

	c, r, err := w.requestFor(t)
	if err != nil {
		return replay.Explanation{}, err
	}
	data := examplefile.CallData{Query: url.Values{}}
	if body, ok := decodeJSON([]byte(call.Body)); ok {
		data.Body = body
	}
	if q, err := url.ParseQuery(call.Query); err == nil {
		data.Query = q
	}
	if version == "" {
		version = defaultVersion(r)
	}
	return replay.Explain(c, r, version, w.Collections().DataDir, data, replay.Steer{Example: call.Example, Status: call.Status}, call.Sequence), nil
}

// defaultVersion is the label of the version of r a bare call uses.
func defaultVersion(r model.Request) string {
	if r.Default != "" {
		return r.Default
	}
	if len(r.Versions) > 0 {
		return r.Versions[0].Label
	}
	return ""
}

// RequestExamples is one request in the replayer feed: what it has to answer with.
type RequestExamples struct {
	Target     RequestTarget
	Collection string // the collection's name
	Name       string // the request's name, as the tree shows it
	Path       string
	Version    model.RequestVersion
	Examples   []ExampleInfo
	// Saved counts the responses its sends kept.
	Saved int
	// SchemaStatuses are the response statuses a schema is kept for (learned, imported from a spec, or written), the
	// lowest first: what an example can be generated from.
	SchemaStatuses []int
}

// Overview lists every request of every collection with its examples, in one pass: the replayer feed.
func (fa Examples) Overview() []RequestExamples {
	w := fa.w

	var out []RequestExamples
	for _, c := range w.Collections().List() {
		for _, r := range c.Requests {
			t := RequestTarget{Collection: c.Manifest.ID, Request: r.ID}
			ver := defaultVersion(r)
			row := RequestExamples{Target: t, Collection: c.Manifest.Name, Name: r.Name, Path: r.Path, Examples: listExampleInfos(r.File)}
			for _, v := range r.Versions {
				if v.Label == ver {
					row.Version = v
				}
			}
			row.Saved = w.countSaved(c.Manifest.ID, r.ID)
			for _, p := range w.Schemas().List(t, ver) {
				if p.Kind == "response" {
					row.SchemaStatuses = append(row.SchemaStatuses, p.Status)
				}
			}
			out = append(out, row)
		}
	}
	return out
}

func (w *Workspace) countSaved(collection, request model.ID) int {
	root := filepath.Join(w.Collections().DataDir(collection), "responses", string(request))
	versions, _ := os.ReadDir(root)
	n := 0
	for _, v := range versions {
		if !v.IsDir() || !names.Valid(v.Name()) {
			continue
		}
		n += len(savedFiles(filepath.Join(root, v.Name())))
	}
	return n
}

// Generate makes an example for request t from the schema kept for its lowest 2xx response (or its lowest
// response when it has no 2xx), marked as the default when the request has no example yet. It returns the example's
// name, or "" when the request has no schema to make one from.
func (fa Examples) Generate(t RequestTarget) (string, error) {
	w := fa.w

	_, r, err := w.requestFor(t)
	if err != nil {
		return "", err
	}
	version := defaultVersion(r)
	var statuses []int
	for _, p := range w.Schemas().List(t, version) {
		if p.Kind == "response" {
			statuses = append(statuses, p.Status)
		}
	}
	if len(statuses) == 0 {
		return "", nil
	}
	status := statuses[0]
	for _, s := range statuses {
		if s >= 200 && s < 300 {
			status = s
			break
		}
	}
	schema, _, ok := w.Schemas().For(t, version, SchemaPart{Kind: "response", Status: status})
	if !ok {
		return "", nil
	}
	body, err := json.Marshal(schemainfer.Sample(schema))
	if err != nil {
		return "", fmt.Errorf("making an example from the schema: %w", err)
	}
	f := examplefile.File{Title: "Generated from the schema", Scenario: "Success", Status: status, Body: body,
		Default: len(listExampleInfos(r.File)) == 0, Headers: []examplefile.Header{{Name: "Content-Type", Value: "application/json"}}}
	return w.Examples().Save(t, "", f)
}
