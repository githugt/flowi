// SPDX-License-Identifier: Apache-2.0

package notebook

import (
	"strings"
)

// Cell is one stretch of a page as an editor that thinks in cells sees it: a run of Markdown, or a block with the result
// a run left under it. Joining the cells of a page gives the page back byte for byte.
type Cell struct {
	// Block is the live block, nil for Markdown.
	Block *Block
	// Text is the Markdown, as written (line breaks included).
	Text string
	// Fence is a block's fence as written, and Result the result under it with its comment lines ("" for none).
	Fence, Result string
}

// Markdown says whether the cell is text.
func (c Cell) Markdown() bool { return c.Block == nil }

// Raw is the cell as the page holds it.
func (c Cell) Raw() string {
	if c.Block == nil {
		return c.Text
	}
	if c.Result != "" && !strings.HasSuffix(c.Fence, "\n") {
		return c.Fence + "\n" + c.Result
	}
	return c.Fence + c.Result
}

// Cells splits the page into cells, in order. A result that does not follow a block (nothing reads it) stays with the
// Markdown around it, so nothing of the page is lost.
func (n Notebook) Cells() []Cell {
	var out []Cell
	for _, p := range n.parts {
		switch p.kind {
		case partBlock:
			out = append(out, Cell{Block: p.block, Fence: p.raw})
		case partResult:
			if k := len(out) - 1; k >= 0 && out[k].Block != nil && out[k].Result == "" {
				out[k].Result = p.raw
				continue
			}
			out = appendMarkdown(out, p.raw)
		default:
			out = appendMarkdown(out, p.raw)
		}
	}
	return out
}

func appendMarkdown(cells []Cell, raw string) []Cell {
	if k := len(cells) - 1; k >= 0 && cells[k].Block == nil {
		cells[k].Text += raw
		return cells
	}
	return append(cells, Cell{Text: raw})
}

// MarkdownCell is a new cell of text; it ends in a line break.
func MarkdownCell(text string) Cell {
	return Cell{Text: strings.TrimRight(text, "\r\n") + "\n"}
}

// BlockCell is a new cell that runs b, written as a form writes it.
func BlockCell(b Block) Cell { return Cell{Block: &b, Fence: fenced(b)} }

// WithBlock is the cell with its block written again from b, and the result under it kept (a run replaces it).
func (c Cell) WithBlock(b Block) Cell {
	c.Block, c.Fence = &b, fenced(b)
	return c
}

// Join writes the cells as a page. tidy[i] asks for a blank line before cell i when the page does not already have one
// there: it is how an edited cell is set apart without touching the cells it was not asked to change.
func Join(cells []Cell, tidy []bool) string {
	var b strings.Builder
	prev := ""
	for i, c := range cells {
		raw := c.Raw()
		if i > 0 && i < len(tidy) && tidy[i] {
			if prev != "" && !strings.HasSuffix(prev, "\n") {
				b.WriteString("\n")
				prev += "\n"
			}
			if !strings.HasSuffix(prev, "\n\n") && !strings.HasPrefix(raw, "\n") {
				b.WriteString("\n")
			}
		}
		b.WriteString(raw)
		prev = raw
	}
	return b.String()
}

// SavedText is the result under a block cell as Markdown, without the comment lines that mark it.
func (c Cell) SavedText() string {
	var b strings.Builder
	for _, l := range splitKeep(c.Result) {
		if t := strings.TrimSpace(l); t != resultOpen && t != resultClose {
			b.WriteString(l)
		}
	}
	return strings.TrimSpace(b.String())
}

// SavedStatus is the verdict of the result under a block cell (passed, failed or skipped) and the line that says it, or
// "" when the cell has no result.
func (c Cell) SavedStatus() (status, summary string) {
	for _, l := range splitKeep(c.Result) {
		line, ok := strings.CutPrefix(strings.TrimSpace(l), "> ")
		if !ok {
			continue
		}
		switch {
		case strings.HasPrefix(line, "✓"):
			status = "passed"
		case strings.HasPrefix(line, "✗"):
			status = "failed"
		default:
			status = "skipped"
		}
		return status, strings.TrimSpace(strings.TrimLeft(line, "✓✗· "))
	}
	return "", ""
}
