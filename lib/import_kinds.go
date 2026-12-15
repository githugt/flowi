// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/importers/bruno"
	"github.com/githugt/flowi/lib/importers/curl"
	"github.com/githugt/flowi/lib/importers/har"
	"github.com/githugt/flowi/lib/importers/hoppscotch"
	"github.com/githugt/flowi/lib/importers/httpfile"
	"github.com/githugt/flowi/lib/importers/insomnia"
	"github.com/githugt/flowi/lib/importers/openrpc"
	"github.com/githugt/flowi/lib/importers/postman"
	"github.com/githugt/flowi/lib/importers/thunderclient"
	"github.com/githugt/flowi/lib/mermaid"
	"github.com/githugt/flowi/lib/model"
)

// ImportSourceMode is how a kind's source is chosen.
type ImportSourceMode string

// Source modes.
const (
	SourceFile        ImportSourceMode = "file"   // a file
	SourceFolder      ImportSourceMode = "folder" // a folder (Bruno)
	SourceFileOrPaste ImportSourceMode = "paste"  // a file or pasted text (curl, Mermaid): usually pasted
)

// ImportKindInfo is what is known about one import kind: the one place that names it for people, the command line,
// the window, detection and the importer.
type ImportKindInfo struct {
	Kind ImportKind
	// Label is the name people see ("Thunder Client").
	Label string
	// Short is the one-line description of the import command.
	Short string
	// Group is the menu section the window lists the kind in.
	Group string
	// Extensions are the file extensions a document of the kind usually has.
	Extensions []string
	Source     ImportSourceMode
}

// importSpec is a kind with the code behind it.
type importSpec struct {
	ImportKindInfo
	// rank orders detection (lower first); 0 is a kind that is never detected from its text.
	rank int
	// detect says what a document is, as a description, when it is of this kind.
	detect func(d detectDoc) (string, bool)
	// transform reads the source; nil for the kinds planned by their own code (OpenAPI, AsyncAPI, .proto, Arazzo).
	transform importer
}

// detectDoc is a document head as the detectors see it.
type detectDoc struct {
	ext  string // lower-case extension of the name, or ""
	text string // the head without a byte order mark
	t    string // text, trimmed
}

// importTable lists the kinds in menu order.
func importTable() []importSpec {
	return []importSpec{
		{ImportKindInfo: ImportKindInfo{Kind: ImportOpenAPI, Label: "OpenAPI", Short: "Import an OpenAPI document", Group: "Descriptions", Extensions: []string{".yaml", ".yml", ".json"}, Source: SourceFile},
			rank: 8, detect: detectOpenAPI},
		{ImportKindInfo: ImportKindInfo{Kind: ImportAsyncAPI, Label: "AsyncAPI", Short: "Import an AsyncAPI document", Group: "Descriptions", Extensions: []string{".yaml", ".yml", ".json"}, Source: SourceFile},
			rank: 7, detect: markerDetector(reAsyncAPI, "AsyncAPI ")},
		{ImportKindInfo: ImportKindInfo{Kind: ImportProto, Label: "gRPC .proto", Short: "Import a .proto file as gRPC requests", Group: "Descriptions", Extensions: []string{".proto"}, Source: SourceFile},
			rank: 2, detect: detectProto},
		{ImportKindInfo: ImportKindInfo{Kind: ImportArazzo, Label: "Arazzo", Short: "Import an Arazzo document", Group: "Descriptions", Extensions: []string{".yaml", ".yml", ".json"}, Source: SourceFile},
			rank: 5, detect: markerDetector(reArazzo, "Arazzo ")},
		{ImportKindInfo: ImportKindInfo{Kind: ImportPostman, Label: "Postman", Short: "Import a Postman collection or environment", Group: "Other tools", Extensions: []string{".json"}, Source: SourceFile},
			rank: 10, detect: detectPostman,
			transform: func(s ImportSource, _ model.Collection) (importers.Result, diag.List) {
				return postman.Import(s.Data, s.Name)
			}},
		{ImportKindInfo: ImportKindInfo{Kind: ImportBruno, Label: "Bruno", Short: "Import a Bruno collection folder", Group: "Other tools", Source: SourceFolder},
			transform: func(s ImportSource, _ model.Collection) (importers.Result, diag.List) {
				return bruno.Import(os.DirFS(s.Dir), cmp.Or(s.Name, s.Dir))
			}},
		{ImportKindInfo: ImportKindInfo{Kind: ImportInsomnia, Label: "Insomnia", Short: "Import an Insomnia export", Group: "Other tools", Extensions: []string{".json", ".yaml", ".yml"}, Source: SourceFile},
			rank: 11, detect: detectInsomnia,
			transform: func(s ImportSource, _ model.Collection) (importers.Result, diag.List) {
				return insomnia.Import(s.Data, s.Name)
			}},
		{ImportKindInfo: ImportKindInfo{Kind: ImportThunderClient, Label: "Thunder Client", Short: "Import a Thunder Client collection or environment", Group: "Other tools", Extensions: []string{".json"}, Source: SourceFile},
			rank: 12, detect: detectThunder,
			transform: func(s ImportSource, _ model.Collection) (importers.Result, diag.List) {
				return thunderclient.Import(s.Data, s.Name)
			}},
		{ImportKindInfo: ImportKindInfo{Kind: ImportHoppscotch, Label: "Hoppscotch", Short: "Import a Hoppscotch collection or environment", Group: "Other tools", Extensions: []string{".json"}, Source: SourceFile},
			rank: 13, detect: detectHoppscotch,
			transform: func(s ImportSource, _ model.Collection) (importers.Result, diag.List) {
				return hoppscotch.Import(s.Data, s.Name)
			}},
		{ImportKindInfo: ImportKindInfo{Kind: ImportOpenRPC, Label: "OpenRPC", Short: "Import an OpenRPC document", Group: "Descriptions", Extensions: []string{".json", ".yaml", ".yml"}, Source: SourceFile},
			rank: 6, detect: markerDetector(reOpenRPC, "OpenRPC "),
			transform: func(s ImportSource, _ model.Collection) (importers.Result, diag.List) {
				return openrpc.Import(s.Data, s.Name)
			}},
		{ImportKindInfo: ImportKindInfo{Kind: ImportHAR, Label: "HAR", Short: "Import a HAR recording", Group: "Captures", Extensions: []string{".har", ".json"}, Source: SourceFile},
			rank: 9, detect: detectHAR,
			transform: func(s ImportSource, _ model.Collection) (importers.Result, diag.List) {
				return har.Import(s.Data, s.Name)
			}},
		{ImportKindInfo: ImportKindInfo{Kind: ImportHTTP, Label: ".http file", Short: "Import a .http / .rest file", Group: "Captures", Extensions: []string{".http", ".rest"}, Source: SourceFileOrPaste},
			rank: 3, detect: detectHTTP,
			transform: func(s ImportSource, _ model.Collection) (importers.Result, diag.List) {
				return httpfile.Import(s.Data, s.Name)
			}},
		{ImportKindInfo: ImportKindInfo{Kind: ImportCurl, Label: "curl", Short: "Import curl commands", Group: "Captures", Source: SourceFileOrPaste},
			rank: 1, detect: detectCurl,
			transform: func(s ImportSource, _ model.Collection) (importers.Result, diag.List) {
				return curl.Import(s.Data, s.Name)
			}},
		{ImportKindInfo: ImportKindInfo{Kind: ImportMermaid, Label: "Mermaid", Short: "Import a Mermaid flowchart as a flow", Group: "Sketches", Extensions: []string{".mmd", ".mermaid"}, Source: SourceFileOrPaste},
			rank: 4, detect: detectMermaid,
			transform: func(s ImportSource, c model.Collection) (importers.Result, diag.List) {
				return mermaid.Import(s.Data, s.Name, pathResolver{c: c})
			}},
	}
}

// ImportKinds are the kinds Flowi imports, in menu order.
func ImportKinds() []ImportKindInfo {
	out := make([]ImportKindInfo, len(importTable()))
	for i, s := range importTable() {
		out[i] = s.ImportKindInfo
	}
	return out
}

// ImportKindInfoOf is what is known about kind; ok is false for a kind that is not one.
func ImportKindInfoOf(kind ImportKind) (ImportKindInfo, bool) {
	table := importTable()
	i := slices.IndexFunc(table, func(s importSpec) bool { return s.Kind == kind })
	if i < 0 {
		return ImportKindInfo{}, false
	}
	return table[i].ImportKindInfo, true
}

// importerFor returns the transform for kinds that produce an importers.Result; OpenAPI, AsyncAPI, .proto and
// Arazzo have their own planning.
func importerFor(kind ImportKind) (importer, bool) {
	for _, s := range importTable() {
		if s.Kind == kind && s.transform != nil {
			return s.transform, true
		}
	}
	return nil, false
}

// detectOrder is the kinds that are detected from text, in the order they are tried.
func detectOrder() []importSpec {
	var out []importSpec
	for _, s := range importTable() {
		if s.rank > 0 {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b importSpec) int { return a.rank - b.rank })
	return out
}

func (d detectDoc) hasExt(exts ...string) bool { return d.ext != "" && slices.Contains(exts, d.ext) }

func markerDetector(re *regexp.Regexp, prefix string) func(detectDoc) (string, bool) {
	return func(d detectDoc) (string, bool) {
		if m := re.FindStringSubmatch(d.text); m != nil {
			return prefix + m[1], true
		}
		return "", false
	}
}

func detectCurl(d detectDoc) (string, bool) { return "a curl command", reCurl.MatchString(d.t) }

func detectProto(d detectDoc) (string, bool) {
	ok := d.ext == ".proto" || (d.ext == "" && reProto.MatchString(d.text) && !strings.HasPrefix(d.t, "{"))
	return "a gRPC .proto file", ok
}

func detectHTTP(d detectDoc) (string, bool) {
	return "a .http file", d.hasExt(".http", ".rest") || firstLineIsRequest(d.t)
}

func detectMermaid(d detectDoc) (string, bool) {
	return "a Mermaid flowchart", d.hasExt(".mmd", ".mermaid") || reMermaid.MatchString(firstLines(d.t, 3))
}

func detectOpenAPI(d detectDoc) (string, bool) {
	m := reOpenAPI.FindStringSubmatch(d.text)
	if m == nil {
		return "", false
	}
	if m[1] == "swagger" {
		return "Swagger " + m[2], true
	}
	return "OpenAPI " + m[2], true
}

func detectHAR(d detectDoc) (string, bool) {
	return "a HAR file", reHARLog.MatchString(d.text) && reHAREntry.MatchString(d.text)
}

func detectPostman(d detectDoc) (string, bool) {
	return "a Postman export", rePostman.MatchString(d.text)
}

func detectInsomnia(d detectDoc) (string, bool) {
	return "an Insomnia export", reInsomnia4.MatchString(d.text) || reInsomnia5.MatchString(d.text)
}

func detectThunder(d detectDoc) (string, bool) {
	return "a Thunder Client export", reThunder.MatchString(d.text) && strings.HasPrefix(d.t, "{")
}

func detectHoppscotch(d detectDoc) (string, bool) {
	json := strings.HasPrefix(d.t, "{") || strings.HasPrefix(d.t, "[")
	return "a Hoppscotch export", json && reHopp.MatchString(d.text) && reHoppShape.MatchString(d.text)
}

// extOf is the lower-case extension of a file name.
func extOf(name string) string { return strings.ToLower(filepath.Ext(name)) }
