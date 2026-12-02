package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MrBrooks89/BatStat/internal/models"
	"github.com/gdamore/tcell/v2"
)

func TestDashboardVersionAcrossViews(t *testing.T) {
	for _, width := range []int{80, 160} {
		t.Run(fmt.Sprintf("%dx24", width), func(t *testing.T) {
			app, draw := versionTestDashboard(t)
			for _, step := range []struct {
				key    rune
				status string
				column string
			}{
				{0, "Baseline: Previous refresh", "Local Addr"},
				{'P', "Process View", "Listeners"},
				{'H', "Connection History", "Record"},
				{'H', "Process View", "Listeners"},
				{'P', "Baseline: Previous refresh", "Local Addr"},
			} {
				if step.key != 0 {
					processKey(app, tcell.KeyRune, step.key)
				}
				rows := draw(width, 24)
				if got := strings.TrimSpace(rows[0]); got != "BatStat (development build)" {
					t.Errorf("%s top row = %q", step.status, got)
				}
				if got := strings.TrimSpace(rows[1]); got != "Created by MrBrooks" {
					t.Errorf("%s row below title = %q", step.status, got)
				}
				list := strings.Join(rows[2:6], "\n")
				if !strings.Contains(list, step.column) || !strings.Contains(list, "example") {
					t.Errorf("%s list below credit:\n%s", step.status, list)
				}
				if wide := strings.Contains(rows[2], " Details "); wide != (width == 160) ||
					!strings.Contains(strings.Join(rows[2:19], "\n"), " Details ") {
					t.Errorf("%s details pane was misplaced:\n%s", step.status, strings.Join(rows[2:19], "\n"))
				}
				if !strings.Contains(rows[19], "Interface traffic") ||
					!strings.HasPrefix(rows[21], step.status) ||
					!strings.HasPrefix(rows[22], "Filter:") ||
					!strings.HasPrefix(rows[23], "h Help q Quit") {
					t.Errorf("%s bottom rows:\n%s", step.status, strings.Join(rows[19:], "\n"))
				}
			}
		})
	}
}

func TestDashboardVersionYieldsSpaceOnShortTerminals(t *testing.T) {
	app, draw := versionTestDashboard(t)
	processKey(app, tcell.KeyRune, 'P')
	processKey(app, tcell.KeyRune, 'H')

	for _, size := range []struct {
		height  int
		title   bool
		credit  bool
		traffic bool
		stacked bool
	}{
		{24, true, true, true, true},
		{21, true, false, true, true},
		{18, true, false, true, true},
		{17, true, false, true, false},
		{8, true, false, true, false},
		{7, false, false, true, false},
		{4, false, false, false, false},
		{24, true, true, true, true},
	} {
		rows := draw(80, size.height)
		frame := strings.Join(rows, "\n")
		if title := strings.TrimSpace(rows[0]) == "BatStat (development build)"; title != size.title {
			t.Errorf("height %d title row = %q", size.height, rows[0])
		}
		if credit := strings.Contains(frame, "Created by MrBrooks"); credit != size.credit {
			t.Errorf("height %d credit visible = %v", size.height, credit)
		}
		listTop := 0
		if size.title {
			listTop++
		}
		if size.credit {
			listTop++
		}
		if !strings.HasPrefix(rows[listTop], "Record") ||
			(size.height > 4 && strings.Contains(rows[listTop], " Details ") == size.stacked) {
			t.Errorf("height %d list and details placement:\n%s", size.height, frame)
		}
		if traffic := strings.Contains(frame, "Interface traffic"); traffic != size.traffic ||
			!strings.HasPrefix(rows[size.height-3], "Connection History") ||
			!strings.HasPrefix(rows[size.height-2], "Filter:") ||
			!strings.HasPrefix(rows[size.height-1], "h Help q Quit H Return") {
			t.Errorf("height %d traffic and footer placement:\n%s", size.height, frame)
		}
	}

	draw(80, 8)
	processKey(app, tcell.KeyRune, '/')
	processKey(app, tcell.KeyRune, 'x')
	if got := draw(80, 8)[6]; !strings.HasPrefix(got, "Filter: x") {
		t.Errorf("short terminal filter row = %q", got)
	}
	processKey(app, tcell.KeyEscape, 0)
	processKey(app, tcell.KeyRune, 'H')
	if got := draw(80, 8)[5]; !strings.HasPrefix(got, "Process View") {
		t.Errorf("short terminal return status = %q", got)
	}
}

func TestHelpShowsDashboardVersionAndReturnsToActiveView(t *testing.T) {
	app, draw := versionTestDashboard(t)
	processKey(app, tcell.KeyRune, 'P')
	for _, size := range []struct{ width, height int }{{80, 24}, {160, 24}, {80, 8}} {
		title := strings.TrimSpace(draw(size.width, size.height)[0])
		processKey(app, tcell.KeyRune, 'h')
		help := draw(size.width, size.height)
		if got := strings.TrimSpace(help[1]); got != title {
			t.Errorf("%dx%d Help title = %q, want %q", size.width, size.height, got, title)
		}
		if !strings.Contains(help[size.height-2], "Press 'h' or Esc to close") ||
			(size.height == 24 && !strings.Contains(strings.Join(help[2:], "\n"), "Move selection up/down")) {
			t.Errorf("%dx%d Help panel:\n%s", size.width, size.height, strings.Join(help, "\n"))
		}
		if size.width == 160 {
			processKey(app, tcell.KeyRune, 'h')
		} else {
			processKey(app, tcell.KeyEscape, 0)
		}
		rows := draw(size.width, size.height)
		if strings.TrimSpace(rows[0]) != title || !strings.HasPrefix(rows[size.height-3], "Process View") {
			t.Errorf("%dx%d dashboard after closing Help:\n%s", size.width, size.height, strings.Join(rows, "\n"))
		}
	}
}

func versionTestDashboard(t *testing.T) (*App, func(int, int) []string) {
	t.Helper()
	app := NewApp()
	app.view.Init()
	app.setKeybindings()
	app.applyRefresh(1, []models.Connection{{ProcessName: "example", Pid: 42, Laddr: ":8000"}}, time.Unix(1, 0))

	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	return app, func(width, height int) []string {
		screen.SetSize(width, height)
		screen.Clear()
		app.view.pages.SetRect(0, 0, width, height)
		app.view.pages.Draw(screen)
		rows := make([]string, height)
		for y := range rows {
			rows[y] = footerScreenLine(screen, y)
		}
		return rows
	}
}
