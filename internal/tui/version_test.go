package tui

import (
	"fmt"
	"runtime/debug"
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

func TestCompactConnectionsKeepsFirstRowVisibleAsTitleYields(t *testing.T) {
	_, draw := versionTestDashboard(t)
	for _, height := range []int{9, 8, 9} {
		rows := draw(80, height)
		frame := strings.Join(rows, "\n")
		if hasTitle := rows[0] == "BatStat (development build)"; hasTitle != (height == 9) ||
			strings.Contains(frame, "Created by MrBrooks") {
			t.Errorf("80x%d header did not yield the expected space:\n%s", height, frame)
		}
		dataRow := rows[height-5]
		if !strings.Contains(dataRow[:min(40, len(dataRow))], "example") {
			t.Errorf("80x%d first connection row missing from the list pane:\n%s", height, frame)
		}
		if !strings.HasPrefix(rows[height-4], "Interface traffic") ||
			!strings.HasPrefix(rows[height-3], "Baseline: Previous refresh") ||
			!strings.HasPrefix(rows[height-2], "Filter:") ||
			!strings.HasPrefix(rows[height-1], "h Help q Quit") {
			t.Errorf("80x%d compact traffic or footer misplaced:\n%s", height, frame)
		}
	}
}

func TestCompactConnectionsKeepsLiveAndVanishedRowsVisible(t *testing.T) {
	app, draw := versionTestDashboard(t)
	app.applyRefresh(2, []models.Connection{{ProcessName: "live", Pid: 43, Laddr: ":9000"}}, time.Unix(2, 0))
	rows := draw(80, 10)
	if !strings.Contains(rows[3], "│live") || !strings.HasPrefix(rows[5], "1") ||
		!strings.Contains(rows[5], "example") {
		t.Errorf("80x10 compact live and vanished lists:\n%s", strings.Join(rows, "\n"))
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

func TestBuildMetadataTitleOnDashboardAndHelp(t *testing.T) {
	for _, build := range []struct {
		version  string
		modified bool
		want     string
	}{
		{"v0.8.4", false, "BatStat v0.8.4"},
		{"v0.8.4+dirty", true, "BatStat v0.8.4 (modified build)"},
		{"v0.8.4", true, "BatStat v0.8.4 (modified build)"},
		{"v2.0.0+incompatible.dirty", true, "BatStat v2.0.0+incompatible (modified build)"},
		{"v0.8.5-0.20261202193344-fb99311cc0f9+dirty", true, "BatStat (development build)"},
		{"(devel)", false, "BatStat (development build)"},
	} {
		t.Run(fmt.Sprintf("%s/modified=%t", build.version, build.modified), func(t *testing.T) {
			info := &debug.BuildInfo{
				Main: debug.Module{Version: build.version},
				Settings: []debug.BuildSetting{
					{Key: "vcs.modified", Value: fmt.Sprint(build.modified)},
				},
			}
			app, draw := versionTestDashboard(t)
			app.view.title = titleFromBuildInfo(info)
			if got := draw(80, 24)[0]; got != build.want {
				t.Errorf("dashboard title = %q, want %q", got, build.want)
			}
			processKey(app, tcell.KeyRune, 'h')
			if got := strings.TrimSpace(draw(80, 24)[1]); got != build.want {
				t.Errorf("Help title = %q, want %q", got, build.want)
			}
		})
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
