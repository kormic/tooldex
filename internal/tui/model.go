package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"time"

	"tooldex/internal/model"
)

// ScanFunc performs one scan. The TUI owns no discovery logic and can be
// tested with a fake ScanFunc.
type ScanFunc func() (model.Snapshot, error)

type viewKind int

const (
	viewOverview viewKind = iota
	viewTools
	viewIssues
)

type scanDoneMsg struct {
	snapshot model.Snapshot
	err      error
}

type spinnerTickMsg time.Time

// Model is the Bubble Tea model for ToolDex.
type Model struct {
	scan ScanFunc

	snapshot    model.Snapshot
	hasSnapshot bool
	loading     bool
	scanErr     string
	spinner     int

	width  int
	height int
	view   viewKind

	// Tools list state.
	filteredIndices []int // indices into snapshot.Tools
	cursor          int
	listOffset      int
	query           string
	searchMode      bool
	category        string
	showAll         bool

	// Detail state.
	showDetail   bool
	detailToolID string
	detailOffset int

	// Issues state (scroll position).
	issueOffset int

	// Overview scroll position for short terminals.
	overviewOffset int
}

// New creates the TUI model and starts in the loading state. Call Init to kick
// off the first scan.
func New(scan ScanFunc) *Model {
	return &Model{
		scan:    scan,
		width:   100,
		height:  30,
		view:    viewOverview,
		loading: true,
	}
}

// Init starts the first scan and the spinner ticker.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.startScan(), spinnerTick())
}

func (m *Model) startScan() tea.Cmd {
	fn := m.scan
	return func() tea.Msg {
		if fn == nil {
			return scanDoneMsg{err: errNoScanner}
		}
		snap, err := fn()
		return scanDoneMsg{snapshot: snap, err: err}
	}
}

type staticError string

func (e staticError) Error() string { return string(e) }

const errNoScanner = staticError("no scan function configured")

func spinnerTick() tea.Cmd {
	return tea.Tick(110*time.Millisecond, func(t time.Time) tea.Msg { return spinnerTickMsg(t) })
}

// Update handles Bubble Tea messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.width < 20 {
			m.width = 20
		}
		if m.height < 10 {
			m.height = 10
		}
		m.ensureListVisible()
		m.clampOffsets()
		return m, nil

	case spinnerTickMsg:
		if !m.loading {
			return m, nil
		}
		m.spinner++
		return m, spinnerTick()

	case scanDoneMsg:
		return m, m.applyScan(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) applyScan(msg scanDoneMsg) tea.Cmd {
	hadSnap := m.hasSnapshot
	prevID := ""
	if hadSnap {
		prevID = m.selectedToolID()
	}
	m.loading = false
	if msg.err != nil {
		m.scanErr = msg.err.Error()
		// Keep the previous snapshot visible if there is one; a failed rescan
		// must not look like an empty machine.
		return nil
	}
	m.scanErr = ""
	m.snapshot = msg.snapshot
	m.hasSnapshot = true
	m.validateCategory()
	m.rebuildFilteredPreserve(prevID)
	m.ensureListVisible()
	m.clampOffsets()
	return nil
}
