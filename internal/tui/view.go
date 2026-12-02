package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/MrBrooks89/BatStat/internal/models"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const (
	minStackedHeight = 15
	footerHeight     = 3 // Status, filter, and key hints.
)

type dashboardLayout struct {
	*tview.Flex
	header        *tview.Box
	main          *connectionLayout
	traffic       *trafficView
	status        *tview.TextView
	statusParts   []string
	minPaneHeight int
}

const statusSeparator = "  |  "

func (layout *dashboardLayout) Draw(screen tcell.Screen) {
	_, _, width, height := layout.GetRect()
	statusHeight := 1
	if len(layout.statusParts) > 1 {
		// Wrap between status parts so a count stays with its label.
		line := layout.statusParts[0]
		lines := make([]string, 0, len(layout.statusParts))
		for _, part := range layout.statusParts[1:] {
			combined := line + statusSeparator + part
			if tview.TaggedStringWidth(combined) <= width {
				line = combined
				continue
			}
			lines = append(lines, line)
			line = part
		}
		lines = append(lines, line)
		statusHeight = len(lines)
		layout.status.SetText(strings.Join(lines, "\n"))
	}
	layout.ResizeItem(layout.status, statusHeight, 0)

	footer := footerHeight + statusHeight - 1
	trafficHeight := 1
	if height >= minStackedHeight+footer+2 {
		trafficHeight = 2
	} else if height <= footer+1 {
		trafficHeight = 0
	}
	layout.ResizeItem(layout.traffic, trafficHeight, 0)

	paneSpace := height - footer - trafficHeight
	headerHeight := 0
	switch {
	case paneSpace >= minStackedHeight+2:
		headerHeight = 2
	case paneSpace > layout.minPaneHeight:
		headerHeight = 1
	}
	layout.ResizeItem(layout.header, headerHeight, 0)
	layout.main.headerHeight = headerHeight
	layout.Flex.Draw(screen)
}

type connectionLayout struct {
	*tview.Flex
	listPane     tview.Primitive
	tables       [2]*tview.Table
	tableWidth   int
	headerHeight int
	stacked      bool
}

func (layout *connectionLayout) Draw(screen tcell.Screen) {
	_, _, width, height := layout.GetRect()
	const minDetailsWidth = 36
	// Keep the stacking threshold stable as the header and traffic strip
	// change height.
	stacked := height+layout.headerHeight >= minStackedHeight-1 &&
		(width < 120 || width < layout.tableWidth+minDetailsWidth)
	if stacked {
		layout.SetDirection(tview.FlexRow)
		layout.ResizeItem(layout.listPane, 0, 1)
		if !layout.stacked {
			// Stacking shrinks the tables vertically. Reapply the selection so
			// tview brings it into the new viewport on the next draw.
			for _, table := range layout.tables {
				if table == nil {
					continue
				}
				if row, column := table.GetSelection(); row > 0 && row < table.GetRowCount() {
					table.Select(row, column)
				}
			}
		}
	} else {
		// Start with an even split and give the tables room for their columns.
		tableWidth := max(width/2, min(layout.tableWidth, width-minDetailsWidth))
		layout.SetDirection(tview.FlexColumn)
		layout.ResizeItem(layout.listPane, tableWidth, 1)
	}
	layout.stacked = stacked
	layout.Flex.Draw(screen)
}

type View struct {
	app                 *App
	title               string
	table               *tview.Table
	liveRows            []connectionRow
	comparison          comparisonRows
	changesOnly         bool
	vanishedTable       *tview.Table
	vanishedRows        []models.Connection
	connectionLists     *tview.Flex
	listPages           *tview.Pages
	mainLayout          *connectionLayout
	dashboard           *dashboardLayout
	processes           processView
	showProcesses       bool
	wasVanishedFocused  bool
	history             historyView
	showHistory         bool
	historyFromVanished bool
	baselineView        *tview.TextView
	vanishedCollapsed   bool
	vanishedVisible     bool
	detailsView         *tview.TextView
	filterInput         *tview.InputField
	hintView            *shortcutFooter
	pages               *tview.Pages
	statusMessageID     uint64
}

func NewView(app *App) *View {
	v := &View{app: app, title: runningTitle()}

	v.table = tview.NewTable().
		SetBorders(liveTableBorders).
		SetSelectable(true, false).
		SetFixed(1, 0)
	v.vanishedTable = tview.NewTable().SetBorders(vanishedTableBorders).SetSelectable(true, false).SetFixed(1, 0)
	v.processes = newProcessView()
	v.history.table = tview.NewTable().SetSelectable(true, false).SetFixed(1, 0)
	v.baselineView = tview.NewTextView()

	details := tview.NewTextView()
	details.SetDynamicColors(true)
	details.SetWordWrap(true)
	details.SetBorder(true)
	details.SetTitle(" Details ")
	v.detailsView = details

	v.filterInput = tview.NewInputField().
		SetLabel("Filter: ").
		SetLabelColor(tcell.ColorYellow).
		SetFieldBackgroundColor(tcell.ColorDarkSlateGray)

	v.hintView = &shortcutFooter{
		TextView: tview.NewTextView().SetDynamicColors(true).SetWrap(false),
		hints:    v.shortcutHints,
	}

	v.pages = tview.NewPages()

	return v
}

func (v *View) Init() {
	v.connectionLists = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(v.table, 0, 2, true).
		AddItem(v.vanishedTable, 0, 0, false)
	v.listPages = tview.NewPages().
		AddPage("connections", v.connectionLists, true, true).
		AddPage("processes", v.processes.table, true, false).
		AddPage("history", v.history.table, true, false)
	mainFlex := tview.NewFlex().
		AddItem(v.listPages, 0, 1, true).
		AddItem(v.detailsView, 0, 1, false)
	v.mainLayout = &connectionLayout{
		Flex:     mainFlex,
		listPane: v.listPages,
		tables:   [2]*tview.Table{v.table, v.vanishedTable},
	}

	traffic := &trafficView{Box: tview.NewBox(), traffic: &v.app.traffic}
	header := tview.NewBox().SetDrawFunc(func(screen tcell.Screen, x, y, width, height int) (int, int, int, int) {
		if height > 0 {
			tview.Print(screen, v.title, x, y, width, tview.AlignLeft, tview.Styles.TitleColor)
		}
		if height > 1 {
			tview.Print(screen, "Created by MrBrooks", x, y+1, width, tview.AlignLeft, tview.Styles.SecondaryTextColor)
		}
		return x, y, width, height
	}).SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		return action, nil
	})
	layout := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(header, 2, 0, false).
		AddItem(v.mainLayout, 0, 1, true).
		AddItem(traffic, 2, 0, false).
		AddItem(v.baselineView, 1, 0, false).
		AddItem(v.filterInput, 1, 0, false).
		AddItem(v.hintView, 1, 0, false)

	v.dashboard = &dashboardLayout{
		Flex: layout, header: header, main: v.mainLayout, traffic: traffic, status: v.baselineView,
	}
	v.pages.AddPage("main", v.dashboard, true, true)
	v.app.tviewApp.SetRoot(v.pages, true).EnableMouse(true)
	v.Refresh()
}

func (v *View) Refresh() {
	rows := v.app.state.comparisonRows(v.changesOnly && !v.showProcesses && !v.showHistory)
	v.comparison = rows
	label := "Filter"
	if rows.listeningOnly {
		label = "Listening only | " + label
	}
	v.filterInput.SetLabel(label + ": ")
	v.dashboard.minPaneHeight = 3 // A bordered details pane and one content row.
	if v.showHistory {
		v.populateHistory(rows.filterProblem)
		v.updateDetailsView()
		return
	}
	if v.showProcesses {
		v.populateProcesses(rows.live, rows.filterProblem)
		v.updateDetailsView()
		return
	}
	v.populateLiveTable(rows.live, rows.pinned)
	v.populateVanishedTable(rows)
	switch {
	case v.vanishedVisible && len(rows.live) > 0:
		// The 2:1 split needs six rows for four live rows and two vanished rows.
		v.dashboard.minPaneHeight = 6
	case v.vanishedVisible || len(rows.live) > 0:
		// The bordered live list needs two screen rows each for its header and
		// data row. A vanished-only list needs two rows within its share.
		v.dashboard.minPaneHeight = 4
	}
	v.mainLayout.tableWidth = max(
		connectionTableWidth(v.table, liveTableBorders),
		connectionTableWidth(v.vanishedTable, vanishedTableBorders),
	)
	v.updateDetailsView()
}

func (v *View) GetSelectedConnection() *models.Connection {
	if v.showHistory {
		return nil
	}
	if v.showProcesses {
		return v.processes.selectedRow().connection
	}
	if v.vanishedTable.HasFocus() {
		return nil
	}
	row, _ := v.table.GetSelection()
	if row < 1 || row > len(v.liveRows) {
		return nil
	}
	return &v.liveRows[row-1].connection
}

func (v *View) toggleProcessView() {
	v.showProcesses = !v.showProcesses
	if v.showProcesses {
		v.wasVanishedFocused = v.vanishedTable.HasFocus()
	}
	v.switchListPage(!v.showProcesses && v.wasVanishedFocused)
}

func (v *View) toggleHistoryView() {
	v.showHistory = !v.showHistory
	if v.showHistory {
		v.historyFromVanished = v.vanishedTable.HasFocus()
	} else {
		v.history.releaseRows()
		v.detailsView.ScrollToBeginning()
	}
	v.switchListPage(!v.showHistory && v.historyFromVanished)
}

func (v *View) activeList() (page string, tables [2]*tview.Table) {
	switch {
	case v.showHistory:
		return "history", [2]*tview.Table{v.history.table}
	case v.showProcesses:
		return "processes", [2]*tview.Table{v.processes.table}
	default:
		return "connections", [2]*tview.Table{v.table, v.vanishedTable}
	}
}

func (v *View) switchListPage(preferVanished bool) {
	page, tables := v.activeList()
	v.mainLayout.tables = tables
	v.listPages.SwitchToPage(page)
	v.Refresh()
	focus := tables[0]
	if preferVanished && tables[1] == v.vanishedTable && v.vanishedVisible {
		focus = v.vanishedTable
	}
	v.app.tviewApp.SetFocus(focus)
}

func (v *View) focusActiveTable() {
	_, tables := v.activeList()
	v.app.tviewApp.SetFocus(tables[0])
}

func (v *View) setListStatus(status, filterProblem string, comparisonCounts ...string) {
	if filterProblem != "" {
		status = "Filter error: " + filterProblem + statusSeparator + status
	}
	v.dashboard.statusParts = append([]string{status}, comparisonCounts...)
	v.baselineView.SetText(strings.Join(v.dashboard.statusParts, statusSeparator))
}

func (v *View) selectedVanishedConnection() *models.Connection {
	row, _ := v.vanishedTable.GetSelection()
	if row < 1 || row > len(v.vanishedRows) {
		return nil
	}
	return &v.vanishedRows[row-1]
}

func (v *View) ShowInfoModal(message string, duration int) {
	modal := tview.NewModal().
		SetText(message).
		AddButtons([]string{"OK"})

	go func() {
		<-time.After(time.Duration(duration) * time.Second)
		v.app.tviewApp.QueueUpdateDraw(func() {
			v.pages.RemovePage("info_modal")
		})
	}()

	modal.SetDoneFunc(func(buttonIndex int, buttonLabel string) {
		v.pages.RemovePage("info_modal")
	})

	v.pages.AddPage("info_modal", modal, true, true)
}

func (v *View) SetStatusMessage(message string) {
	v.statusMessageID++
	id := v.statusMessageID
	v.hintView.showingStatus = true
	v.hintView.SetText(fmt.Sprintf("[yellow]Status: [white]%s", message))

	time.AfterFunc(3*time.Second, func() {
		v.app.tviewApp.QueueUpdateDraw(func() {
			if id == v.statusMessageID {
				v.hintView.showingStatus = false
			}
		})
	})
}

func (v *View) showInputModal(title, label string, callback func(string)) {
	inputField := tview.NewInputField().
		SetLabel(label).
		SetFieldWidth(40)

	form := tview.NewForm().
		AddFormItem(inputField).
		AddButton("Save", func() {
			callback(inputField.GetText())
			v.pages.RemovePage("input_modal")
			v.focusActiveTable()
		}).
		AddButton("Cancel", func() {
			v.pages.RemovePage("input_modal")
			v.focusActiveTable()
		})

	form.SetBorder(true).SetTitle(title)

	grid := tview.NewGrid().
		SetColumns(0, 50, 0).
		SetRows(0, 0, 0).
		AddItem(form, 1, 1, 1, 1, 0, 0, true)

	grid.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			v.pages.RemovePage("input_modal")
			v.focusActiveTable()
			return nil
		}
		return event
	})

	v.pages.AddPage("input_modal", grid, true, true)

	v.app.tviewApp.SetFocus(form)
}
