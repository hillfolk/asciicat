package code

import (
	"context"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// graphCount is how many commits the graph section draws.
const graphCount = 200

// connectorPrefix starts the row ID of a graph line that has no commit.
const connectorPrefix = "~"

// commitDot marks a commit on its lane (git draws "*").
const commitDot = "●"

// graphMsg is the result of Ops.Graph in load generation gen.
type graphMsg struct {
	gen   int
	lines []gitinfo.GraphLine
	err   error
}

// loadGraph reads the commit graph. It runs only when the graph section is shown.
func (t *tab) loadGraph() tea.Cmd {
	if t.graphPending {
		return nil
	}
	t.graphPending = true
	gen, ops := t.loadGen, t.d.Git
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
		defer cancel()
		ls, err := ops.Graph(ctx, graphCount)
		return graphMsg{gen: gen, lines: ls, err: err}
	}
}

func (t *tab) onGraph(m graphMsg) tea.Cmd {
	if m.gen != t.loadGen {
		// A reload happened meanwhile; ask again if the section is still shown.
		t.graphPending = false
		if t.section == secGraph {
			return t.loadGraph()
		}
		return nil
	}
	t.graphPending = false
	if m.err != nil {
		return kit.StatusErrCmd(actionErr(m.err))
	}
	t.graph, t.graphLoaded = m.lines, true
	if t.section != secGraph {
		return nil
	}
	t.rebuild()
	return t.syncSelection()
}

// graphRows turns graph lines into list rows: plain text for filtering and
// selection, a colored rendering for unselected rows.
func graphRows(lines []gitinfo.GraphLine) []kit.Row {
	rows := make([]kit.Row, 0, len(lines))
	for i, gl := range lines {
		gl.Graph = strings.ReplaceAll(gl.Graph, "*", commitDot)
		if gl.Hash == "" {
			rows = append(rows, kit.Row{ID: connectorPrefix + strconv.Itoa(i), Text: gl.Graph, Styled: colorGraph(gl.Graph)})
			continue
		}
		plain, styled := gl.Graph+" "+gl.Hash, colorGraph(gl.Graph)+" "+kit.StyleHash.Render(gl.Hash)
		if len(gl.Refs) > 0 {
			plain += " (" + strings.Join(gl.Refs, ", ") + ")"
			styled += " " + colorRefs(gl.Refs)
		}
		plain += " " + gl.Subject
		styled += " " + gl.Subject
		rows = append(rows, kit.Row{ID: gl.Hash, Text: plain, Styled: styled, Mark: gl.When})
	}
	return rows
}

// colorGraph colors each edge by its column so a branch keeps one color down the screen.
func colorGraph(g string) string {
	var b strings.Builder
	for col, r := range []rune(g) {
		switch r {
		case ' ':
			b.WriteRune(r)
		case '●':
			b.WriteString(kit.GraphStyle(col / 2).Bold(true).Render(commitDot))
		default:
			b.WriteString(kit.GraphStyle(col / 2).Render(string(r)))
		}
	}
	return b.String()
}

// colorRefs renders decorations: HEAD, local branches, remote branches and tags each in their own color.
func colorRefs(refs []string) string {
	parts := make([]string, len(refs))
	for i, r := range refs {
		var st lipgloss.Style
		switch {
		case strings.HasPrefix(r, "HEAD"):
			st = kit.StyleRefHead
		case strings.HasPrefix(r, "tag: "):
			st = kit.StyleRefTag
		case strings.Contains(r, "/"):
			st = kit.StyleRefRemote
		default:
			st = kit.StyleRefLocal
		}
		parts[i] = st.Render(r)
	}
	return kit.StyleDim.Render("(") + strings.Join(parts, kit.StyleDim.Render(", ")) + kit.StyleDim.Render(")")
}
