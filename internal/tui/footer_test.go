package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/MrBrooks89/BatStat/internal/models"
	"github.com/gdamore/tcell/v2"
)

func TestDashboardShortcutFooter(t *testing.T) {
	app := NewApp()
	app.view.Init()
	app.setKeybindings()
	app.applyRefresh(1, []models.Connection{{ProcessName: "example", Laddr: ":8000"}}, time.Unix(1, 0))

	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)

	const height = 24
	for _, view := range []struct {
		name         string
		enter        rune
		narrow, wide string
	}{
		{
			name:   "Connections",
			narrow: "h Help q Quit H History P Process View i Interfaces Space Pause/Resume / Filter",
			wide:   "h Help q Quit H History P Process View i Interfaces Space Pause/Resume / Filter L Listening only Tab Switch lists v Toggle vanished B/b Pin/Switch baseline",
		},
		{
			name:   "Pinned Connections",
			enter:  'B',
			narrow: "h Help q Quit C Changes only H History P Process View i Interfaces",
			wide:   "h Help q Quit C Changes only H History P Process View i Interfaces Space Pause/Resume / Filter L Listening only Tab Switch lists v Toggle vanished",
		},
		{
			name:   "Process View",
			enter:  'P',
			narrow: "h Help q Quit H History P Connections i Interfaces Enter Expand/Details / Filter",
			wide:   "h Help q Quit H History P Connections i Interfaces Enter Expand/Details / Filter L Listening only Space Pause/Resume e Export",
		},
		{
			name:   "History",
			enter:  'H',
			narrow: "h Help q Quit H Return i Interfaces Tab List/Timeline / Filter L Listening only",
			wide:   "h Help q Quit H Return i Interfaces Tab List/Timeline / Filter L Listening only Space Pause/Resume",
		},
	} {
		t.Run(view.name, func(t *testing.T) {
			if view.enter != 0 {
				processKey(app, tcell.KeyRune, view.enter)
			}
			for _, width := range []int{80, 160} {
				want := view.narrow
				if width == 160 {
					want = view.wide
				}
				screen.SetSize(width, height)
				screen.Clear()
				app.view.pages.SetRect(0, 0, width, height)
				app.view.pages.Draw(screen)
				if got := footerScreenLine(screen, height-1); got != want {
					t.Errorf("%dx%d shortcut footer = %q, want %q", width, height, got, want)
				}
				if got := footerScreenLine(screen, height-2); !strings.HasPrefix(got, "Filter:") {
					t.Errorf("%dx%d row above shortcuts = %q, want filter immediately above", width, height, got)
				}
			}
		})
	}
}

func TestDashboardFooterStatusAndBindings(t *testing.T) {
	app := NewApp()
	app.view.Init()
	app.setKeybindings()

	screen := tcell.NewSimulationScreen("UTF-8")
	app.tviewApp.SetScreen(screen)
	screen.SetSize(160, 24)
	type frame struct {
		page   string
		footer string
	}
	frames := make(chan frame, 8)
	app.tviewApp.SetAfterDrawFunc(func(screen tcell.Screen) {
		page, _ := app.view.pages.GetFrontPage()
		frames <- frame{page: page, footer: footerScreenLine(screen, 23)}
	})
	done := make(chan struct{})
	var runErr error
	go func() {
		runErr = app.tviewApp.Run()
		close(done)
	}()
	t.Cleanup(func() {
		app.Stop()
		<-done
	})

	nextFrame := func() frame {
		t.Helper()
		select {
		case f := <-frames:
			return f
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for BatStat to draw")
			return frame{}
		}
	}
	press := func(key tcell.Key, r rune) {
		t.Helper()
		if err := screen.PostEvent(tcell.NewEventKey(key, r, tcell.ModNone)); err != nil {
			t.Fatal(err)
		}
	}
	assertFooter := func(step, want string) {
		t.Helper()
		if got := nextFrame().footer; got != want {
			t.Errorf("%s footer = %q, want %q", step, got, want)
		}
	}

	nextFrame()
	press(tcell.KeyRune, 'C')
	const message = "Status: Press B to pin the current snapshot first."
	assertFooter("status displayed", message)
	screen.SetSize(80, 24)
	if err := screen.PostEvent(tcell.NewEventResize(80, 24)); err != nil {
		t.Fatal(err)
	}
	assertFooter("after resize", message)
	press(tcell.KeyRune, 'P')
	assertFooter("after changing view", message)
	assertFooter("after status cleared", "h Help q Quit H History P Connections i Interfaces Enter Expand/Details / Filter")

	press(tcell.KeyRune, 'h')
	if got := nextFrame().page; got != "help_modal" {
		t.Errorf("h opened page %q, want Help", got)
	}
	press(tcell.KeyEscape, 0)
	if got := nextFrame().page; got != "main" {
		t.Fatalf("Escape left page %q open, want dashboard", got)
	}
	press(tcell.KeyRune, 'q')
	select {
	case <-done:
		if runErr != nil {
			t.Fatalf("q exited with error: %v", runErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("q did not quit BatStat")
	}
}

func footerScreenLine(screen tcell.Screen, y int) string {
	width, _ := screen.Size()
	var line strings.Builder
	for x := 0; x < width; x++ {
		main, _, _, _ := screen.GetContent(x, y)
		line.WriteRune(main)
	}
	return strings.TrimRight(line.String(), " ")
}
