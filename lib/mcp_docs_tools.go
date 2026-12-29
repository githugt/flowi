// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

// The notebook and docs tools. A notebook is a Markdown page in the collection with live blocks in it; the tools think in
// cells: a cell is a stretch of Markdown or one block (a request or a flow to run), numbered from 0 in page order.

const (
	// mcpCellInline is how much of one cell's text a result shows; a larger cell is kept under a handle.
	mcpCellInline = 1 << 10
	// mcpOutlineLimit and mcpFullLimit are the cells one page of a notebook holds in summary and in full.
	mcpOutlineLimit = 40
	mcpFullLimit    = 10
	// mcpFirstLine is how long the first line of a cell is when it is shown as an outline.
	mcpFirstLine = 80
)

// docsTools are the notebook tools and the docs preview. The edit tool is only offered to a server that may write: an
// *_edit tool that is off costs no tokens and cannot be called.
func (m *mcpTools) docsTools() []mcp.Tool {
	tools := []mcp.Tool{m.notebookTool(), m.notebookRunTool()}
	if m.o.AllowWrites {
		tools = append(tools, m.notebookEditTool())
	}
	return append(tools, m.docsPreviewTool())
}

func mcpBool(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func mcpEnum(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "enum": values, "description": desc}
}

func mcpStrings(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}

// docsRevisionOf is the revision of a page: a short hash of its text, which a write must name to prove it read the page it
// changes.
func docsRevisionOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:8])
}

// notebookRef is a notebook found in the pinned collection, read.
type notebookRef struct {
	Name     string
	Text     string
	Revision string
}

// cleanNotebookName turns what a model wrote into the name of a notebook: a name is folder/page, and the file name the
// model may have copied from a listing is accepted. Anything that looks like a path is refused: tools take names only.
func cleanNotebookName(raw string) (string, *mcp.Failure) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", mcp.Fail(mcp.CodeInvalidArguments, "the notebook argument is empty").With("how", "flowi_notebook without arguments lists the notebooks")
	}
	if strings.ContainsAny(name, "\\:") || strings.HasPrefix(name, "/") || slices.Contains(strings.Split(name, "/"), "..") || slices.Contains(strings.Split(name, "/"), ".") {
		return "", mcp.Fail(mcp.CodeInvalidArguments, "%q is a path: a notebook is named like guides/start, inside the collection", name).
			With("how", "give the name that flowi_notebook lists")
	}
	name = strings.TrimPrefix(name, notebooksDir+"/")
	name = strings.TrimSuffix(name, ".md")
	if !validNotebookName(name) {
		return "", mcp.Fail(mcp.CodeInvalidArguments, "%q is not a notebook name: %s", name, ErrNotebookName.Error())
	}
	return name, nil
}

// notebookNames lists the notebooks of the pinned collection. The list is read through a root that cannot leave the
// notebooks folder, so a link in it that points elsewhere is not a notebook.
func (m *mcpTools) notebookNames(c model.Collection) ([]NotebookInfo, error) {
	return m.w.Notebooks().List(c.Manifest.ID)
}

// readNotebook finds the notebook called name in the pinned collection and reads it, or fails with the nearest names.
func (m *mcpTools) readNotebook(c model.Collection, raw string) (notebookRef, *mcp.Failure) {
	name, f := cleanNotebookName(raw)
	if f != nil {
		return notebookRef{}, f
	}
	list, err := m.notebookNames(c)
	if err != nil {
		return notebookRef{}, mcp.AsFailure(err)
	}
	names := make([]string, 0, len(list))
	for _, n := range list {
		names = append(names, n.Name)
	}
	if !slices.Contains(names, name) {
		return notebookRef{}, m.notFoundNotebook(c, name, names)
	}
	page, err := m.w.Notebooks().Read(c.Manifest.ID, name)
	if errors.Is(err, ErrNoNotebook) {
		return notebookRef{}, m.notFoundNotebook(c, name, names)
	}
	if err != nil {
		return notebookRef{}, mcp.AsFailure(err)
	}
	return notebookRef{Name: name, Text: page.Text, Revision: docsRevisionOf(page.Text)}, nil
}

func (m *mcpTools) notFoundNotebook(c model.Collection, name string, names []string) *mcp.Failure {
	f := mcp.Fail(mcp.CodeNotFound, "no notebook %q in %s", name, c.Manifest.Name).Suggesting(mcp.Closest(name, names, 3)...)
	if len(f.Suggest) == 0 {
		f = f.Suggesting(names...)
	}
	return m.next(f, "flowi_notebook", nil, "list the notebooks")
}
