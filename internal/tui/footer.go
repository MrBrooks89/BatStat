package tui

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

var (
	commonKeyHints     = []string{"[yellow]h[white] Help", "[yellow]q[white] Quit"}
	connectionKeyHints = []string{
		"[yellow]H[white] History",
		"[yellow]P[white] Process View",
		"[yellow]i[white] Interfaces",
		"[yellow]Space[white] Pause/Resume",
		"[yellow]/[white] Filter",
		"[yellow]L[white] Listening only",
		"[yellow]Tab[white] Switch lists",
		"[yellow]v[white] Toggle vanished",
		"[yellow]B/b[white] Pin/Switch baseline",
		"[yellow]e[white] Export",
	}
	pinnedKeyHints  = append([]string{"[yellow]C[white] Changes only"}, connectionKeyHints...)
	processKeyHints = []string{
		"[yellow]H[white] History",
		"[yellow]P[white] Connections",
		"[yellow]i[white] Interfaces",
		"[yellow]Enter[white] Expand/Details",
		"[yellow]/[white] Filter",
		"[yellow]L[white] Listening only",
		"[yellow]Space[white] Pause/Resume",
		"[yellow]e[white] Export",
	}
	historyKeyHints = []string{
		"[yellow]H[white] Return",
		"[yellow]i[white] Interfaces",
		"[yellow]Tab[white] List/Timeline",
		"[yellow]/[white] Filter",
		"[yellow]L[white] Listening only",
		"[yellow]Space[white] Pause/Resume",
	}
)

type shortcutFooter struct {
	*tview.TextView
	hints         func() []string
	showingStatus bool
}

func (footer *shortcutFooter) Draw(screen tcell.Screen) {
	if !footer.showingStatus {
		_, _, width, _ := footer.GetInnerRect()
		var text strings.Builder
	hints:
		for _, group := range [][]string{commonKeyHints, footer.hints()} {
			for _, hint := range group {
				separator := ""
				if text.Len() > 0 {
					separator = " "
				}
				cells := tview.TaggedStringWidth(hint) + len(separator)
				if cells > width {
					break hints
				}
				text.WriteString(separator)
				text.WriteString(hint)
				width -= cells
			}
		}
		footer.SetText(text.String())
	}
	footer.TextView.Draw(screen)
}

func (v *View) shortcutHints() []string {
	switch {
	case v.showHistory:
		return historyKeyHints
	case v.showProcesses:
		return processKeyHints
	default:
		if _, pinned := v.app.state.pinnedComparison(); pinned {
			return pinnedKeyHints
		}
		return connectionKeyHints
	}
}
