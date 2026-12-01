package tui

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MrBrooks89/BatStat/internal/models"
)

type connectionRow struct {
	connection models.Connection
	isNew      bool
}

type connectionSnapshot struct {
	connections []models.Connection
	capturedAt  time.Time
}

type comparisonRows struct {
	live          []connectionRow
	vanished      []models.Connection
	pinned        bool
	pinTime       time.Time
	changesOnly   bool
	listeningOnly bool
	filterProblem string
}

func (rows comparisonRows) noMatchingChanges() bool {
	return rows.changesOnly && rows.filterProblem == "" && len(rows.live) == 0 && len(rows.vanished) == 0
}

type AppState struct {
	mu               sync.RWMutex
	current          *connectionSnapshot
	previousMatches  []bool
	recentlyVanished []recentlyVanished
	history          connectionHistory
	pinned           *connectionSnapshot
	showPinned       bool

	filteredLive     []connectionRow
	filteredVanished []models.Connection
	filter           connectionFilter
	listeningOnly    bool
	sortColumn       int
	sortAsc          bool
}

func NewAppState() *AppState {
	return &AppState{sortAsc: true}
}

func (s *AppState) SetConnections(conns []models.Connection, capturedAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var before []models.Connection
	if s.current != nil {
		before = s.current.connections
		beforeMatched, afterMatched := matchSnapshots(before, conns)
		s.previousMatches = afterMatched
		vanished := unmatchedConnections(before, beforeMatched)
		added := unmatchedConnections(conns, afterMatched)
		s.recentlyVanished = updateRecentlyVanished(s.recentlyVanished, vanished, added)
	}
	s.history.observe(before, conns, capturedAt)
	s.current = &connectionSnapshot{connections: slices.Clone(conns), capturedAt: capturedAt}
	s.updateDisplay()
}

func (s *AppState) pinSnapshot() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		return false
	}
	s.pinned = s.current
	s.showPinned = true
	s.updateDisplay()
	return true
}

func (s *AppState) togglePinned() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pinned == nil {
		return false
	}
	s.showPinned = !s.showPinned
	s.updateDisplay()
	return true
}

func (s *AppState) pinnedComparison() (hasPin, active bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pinned != nil, s.showPinned
}

func (s *AppState) comparisonRows(changesOnly bool) comparisonRows {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows := comparisonRows{
		live:          s.filteredLive,
		vanished:      s.filteredVanished,
		pinned:        s.showPinned,
		changesOnly:   s.showPinned && changesOnly,
		listeningOnly: s.listeningOnly,
		filterProblem: s.filter.problem,
	}
	if s.showPinned {
		rows.pinTime = s.pinned.capturedAt
	}
	if rows.changesOnly {
		rows.live = nil
		for _, row := range s.filteredLive {
			if row.isNew {
				rows.live = append(rows.live, row)
			}
		}
	}
	return rows
}

// GetFilteredConnections returns the filtered live rows in display order.
func (s *AppState) GetFilteredConnections() []models.Connection {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return liveConnections(s.filteredLive)
}

func liveConnections(rows []connectionRow) []models.Connection {
	conns := make([]models.Connection, len(rows))
	for i, row := range rows {
		conns[i] = row.connection
	}
	return conns
}

func (s *AppState) SetSort(column int, asc bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sortColumn = column
	s.sortAsc = asc
	s.updateDisplay()
}

func (s *AppState) ToggleSortOrder() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sortAsc = !s.sortAsc
	s.updateDisplay()
}

func (s *AppState) CycleSortColumn(firstColumn int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sortColumn = max(s.sortColumn+1, firstColumn)
	if s.sortColumn >= len(connectionHeaders) {
		s.sortColumn = firstColumn
	}
	s.sortAsc = true
	s.updateDisplay()
}

func (s *AppState) SetFilterText(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.filter = parseConnectionFilter(text)
	s.updateDisplay()
}

func (s *AppState) toggleListeningOnly() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listeningOnly = !s.listeningOnly
	s.updateDisplay()
}

func (s *AppState) updateDisplay() {
	if s.current == nil {
		return
	}

	current := s.current.connections
	var pinnedMatches []historyMatch
	var vanished []models.Connection
	if s.showPinned {
		before := s.pinned.connections
		beforeMatches, currentMatches := matchHistorySnapshots(before, current)
		pinnedMatches = currentMatches
		for i, c := range before {
			if beforeMatches[i].pairedIndexPlusOne == 0 && s.matchesFilter(c) {
				vanished = append(vanished, c)
			}
		}
	} else {
		for _, entry := range s.recentlyVanished {
			if s.matchesFilter(entry.connection) {
				vanished = append(vanished, entry.connection)
			}
		}
	}

	var live []connectionRow
	for i, c := range current {
		if s.matchesFilter(c) {
			var isNew bool
			if s.showPinned {
				isNew = pinnedMatches[i].pairedIndexPlusOne == 0
			} else {
				isNew = s.previousMatches != nil && !s.previousMatches[i]
			}
			live = append(live, connectionRow{c, isNew})
		}
	}
	slices.SortStableFunc(live, func(a, b connectionRow) int {
		order := compareConnections(a.connection, b.connection, s.sortColumn)
		if s.sortAsc {
			return order
		}
		return -order
	})
	s.filteredLive, s.filteredVanished = live, vanished
}

func (s *AppState) matchesFilter(c models.Connection) bool {
	return (!s.listeningOnly || isTCPListener(c)) && s.filter.matches(c)
}

func compareConnections(a, b models.Connection, column int) int {
	switch column {
	case 1:
		return strings.Compare(strings.ToLower(a.ProcessName), strings.ToLower(b.ProcessName))
	case 2:
		return cmp.Compare(a.Pid, b.Pid)
	case 3:
		return strings.Compare(a.Status, b.Status)
	case 4:
		return strings.Compare(a.Family, b.Family)
	case 5:
		return strings.Compare(a.Type, b.Type)
	case 6:
		return strings.Compare(a.Laddr, b.Laddr)
	case 7:
		return strings.Compare(a.Raddr, b.Raddr)
	default:
		return 0
	}
}
