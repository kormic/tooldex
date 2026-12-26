package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"tooldex/internal/catalog"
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

	snapshot model.Snapshot
	hasSnap  bool
	loading  bool
	scanErr  string
	spinner  int

	width  int
	height int
	view   viewKind

	// Tools list state.
	filtered   []int // indices into snapshot.Tools
	cursor     int
	listOffset int
	query      string
	searchMode bool
	category   string
	showAll    bool

	// Detail state.
	detail       bool
	detailID     string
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
	hadSnap := m.hasSnap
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
	m.hasSnap = true
	m.validateCategory()
	m.rebuildFilteredPreserve(prevID)
	m.ensureListVisible()
	m.clampOffsets()
	return nil
}

// handleKey processes a key press.
func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.searchMode {
		return m.handleSearchKey(msg)
	}
	if key == "q" {
		return m, tea.Quit
	}
	if key == "r" {
		if m.loading {
			return m, nil
		}
		m.loading = true
		m.spinner = 0
		m.scanErr = ""
		return m, tea.Batch(m.startScan(), spinnerTick())
	}
	if !m.hasSnap {
		return m, nil
	}

	switch key {
	case "tab":
		m.nextView(1)
		return m, nil
	case "shift+tab":
		m.nextView(-1)
		return m, nil
	case "1":
		m.setView(viewOverview)
		return m, nil
	case "2":
		m.setView(viewTools)
		return m, nil
	case "3":
		m.setView(viewIssues)
		return m, nil
	}

	if m.detail {
		m.handleDetailKey(key)
		return m, nil
	}
	switch m.view {
	case viewOverview:
		if key == "enter" || key == "t" {
			m.setView(viewTools)
			return m, nil
		}
		m.handleOverviewKey(key)
	case viewTools:
		m.handleToolsKey(msg)
	case viewIssues:
		m.handleIssuesKey(key)
	}
	return m, nil
}

func (m *Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.searchMode = false
		m.query = ""
		m.rebuildFilteredReset()
		return m, nil
	case "enter":
		m.searchMode = false
		m.rebuildFilteredPreserve(m.selectedToolID())
		return m, nil
	case "backspace", "ctrl+h":
		r := []rune(m.query)
		if len(r) > 0 {
			m.query = string(r[:len(r)-1])
			m.rebuildFilteredReset()
		}
		return m, nil
	case "ctrl+u":
		m.query = ""
		m.rebuildFilteredReset()
		return m, nil
	}
	if msg.Type == tea.KeyRunes || msg.String() == " " {
		m.query += string(msg.Runes)
		if msg.String() == " " && len(msg.Runes) == 0 {
			m.query += " "
		}
		m.rebuildFilteredReset()
	}
	return m, nil
}

func (m *Model) handleOverviewKey(key string) {
	page := max(1, m.contentHeight()-1)
	switch key {
	case "up", "k":
		m.overviewOffset--
		m.clampOverviewOffset()
	case "down", "j":
		m.overviewOffset++
		m.clampOverviewOffset()
	case "pgup":
		m.overviewOffset -= page
		m.clampOverviewOffset()
	case "pgdown":
		m.overviewOffset += page
		m.clampOverviewOffset()
	case "home", "g":
		m.overviewOffset = 0
	case "end", "G":
		m.overviewOffset = m.overviewMaxOffset()
	}
}

func (m *Model) handleToolsKey(msg tea.KeyMsg) {
	key := msg.String()
	page := max(1, m.contentHeight()-3)
	switch key {
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "pgup":
		m.moveCursor(-page)
	case "pgdown":
		m.moveCursor(page)
	case "home", "g":
		m.moveCursor(-len(m.filtered))
	case "end", "G":
		m.moveCursor(len(m.filtered))
	case "enter":
		if id := m.selectedToolID(); id != "" {
			m.detail = true
			m.detailID = id
			m.detailOffset = 0
		}
	case "/":
		m.searchMode = true
		m.query = ""
		m.rebuildFilteredReset()
	case "f":
		m.cycleCategory(1)
	case "F":
		m.cycleCategory(-1)
	case "a":
		prevID := m.selectedToolID()
		m.showAll = !m.showAll
		m.rebuildFilteredPreserve(prevID)
	case "esc":
		prevID := m.selectedToolID()
		m.query = ""
		m.category = ""
		m.rebuildFilteredPreserve(prevID)
	}
	_ = msg
}

func (m *Model) handleDetailKey(key string) {
	page := max(1, m.contentHeight()-2)
	switch key {
	case "esc", "backspace":
		m.detail = false
		m.detailOffset = 0
		m.ensureListVisible()
	case "up", "k":
		m.detailOffset--
		m.clampDetailOffset()
	case "down", "j":
		m.detailOffset++
		m.clampDetailOffset()
	case "pgup":
		m.detailOffset -= page
		m.clampDetailOffset()
	case "pgdown":
		m.detailOffset += page
		m.clampDetailOffset()
	case "home", "g":
		m.detailOffset = 0
	case "end", "G":
		m.detailOffset = m.detailMaxOffset()
	}
}

func (m *Model) handleIssuesKey(key string) {
	page := max(1, m.contentHeight()-3)
	switch key {
	case "up", "k":
		m.issueOffset--
		m.clampIssueOffset()
	case "down", "j":
		m.issueOffset++
		m.clampIssueOffset()
	case "pgup":
		m.issueOffset -= page
		m.clampIssueOffset()
	case "pgdown":
		m.issueOffset += page
		m.clampIssueOffset()
	case "home", "g":
		m.issueOffset = 0
	case "end", "G":
		m.issueOffset = m.issueMaxOffset()
	}
}

func (m *Model) setView(v viewKind) {
	m.view = v
	m.detail = false
	m.searchMode = false
	m.detailOffset = 0
	switch v {
	case viewTools:
		m.ensureListVisible()
	case viewIssues:
		m.clampIssueOffset()
	}
}

func (m *Model) nextView(delta int) {
	views := []viewKind{viewOverview, viewTools, viewIssues}
	idx := 0
	for i, v := range views {
		if v == m.view {
			idx = i
			break
		}
	}
	idx = (idx + delta + len(views)) % len(views)
	m.setView(views[idx])
}

// contentHeight is the number of lines available between the header and help.
func (m *Model) contentHeight() int {
	return max(1, m.height-5)
}

func (m *Model) selectedToolID() string {
	if len(m.filtered) == 0 || m.cursor < 0 || m.cursor >= len(m.filtered) {
		return ""
	}
	idx := m.filtered[m.cursor]
	if idx < 0 || idx >= len(m.snapshot.Tools) {
		return ""
	}
	return m.snapshot.Tools[idx].ID
}

func (m *Model) toolByID(id string) *model.Tool {
	for i := range m.snapshot.Tools {
		if m.snapshot.Tools[i].ID == id {
			return &m.snapshot.Tools[i]
		}
	}
	return nil
}

func (m *Model) rebuildFilteredReset() {
	m.rebuildFilteredPreserve("")
	m.cursor = 0
	m.listOffset = 0
}

// rebuildFilteredPreserve applies the active filters. If prevID is still
// visible it becomes selected again; otherwise the cursor stays in range.
func (m *Model) rebuildFilteredPreserve(prevID string) {
	m.filtered = m.filtered[:0]
	if m.hasSnap {
		q := strings.ToLower(strings.TrimSpace(m.query))
		for i, t := range m.snapshot.Tools {
			if !m.showAll && len(t.Installations) == 0 {
				continue
			}
			if m.category != "" && t.Category != m.category {
				continue
			}
			if q != "" && !toolMatches(t, q) {
				continue
			}
			m.filtered = append(m.filtered, i)
		}
	}
	if len(m.filtered) == 0 {
		m.cursor = 0
		m.listOffset = 0
		return
	}
	if prevID != "" {
		for i, idx := range m.filtered {
			if m.snapshot.Tools[idx].ID == prevID {
				m.cursor = i
				m.ensureListVisible()
				return
			}
		}
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.ensureListVisible()
}

func toolMatches(t model.Tool, q string) bool {
	fields := []string{t.ID, t.Name, t.Category, t.Description}
	fields = append(fields, t.Aliases...)
	for _, in := range t.Installations {
		fields = append(fields, in.Version, in.Manager, in.Method, in.Package, in.Path, in.ServiceState)
	}
	for _, f := range fields {
		if f != "" && strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

func (m *Model) moveCursor(delta int) {
	if len(m.filtered) == 0 {
		m.cursor = 0
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	m.ensureListVisible()
}

func (m *Model) ensureListVisible() {
	avail := max(1, m.contentHeight()-2)
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.filtered) && len(m.filtered) > 0 {
		m.cursor = len(m.filtered) - 1
	}
	if m.cursor < m.listOffset {
		m.listOffset = m.cursor
	}
	if m.cursor >= m.listOffset+avail {
		m.listOffset = m.cursor - avail + 1
	}
	maxOff := max(0, len(m.filtered)-avail)
	if m.listOffset < 0 {
		m.listOffset = 0
	}
	if m.listOffset > maxOff {
		m.listOffset = maxOff
	}
}

func (m *Model) validateCategory() {
	if m.category == "" {
		return
	}
	for _, c := range catalog.Categories() {
		if c == m.category {
			return
		}
	}
	m.category = ""
}

func (m *Model) cycleCategory(delta int) {
	opts := append([]string{""}, catalog.Categories()...)
	idx := 0
	for i, c := range opts {
		if c == m.category {
			idx = i
			break
		}
	}
	idx = (idx + delta + len(opts)) % len(opts)
	m.category = opts[idx]
	m.rebuildFilteredReset()
}

func (m *Model) clampOffsets() {
	m.clampDetailOffset()
	m.clampIssueOffset()
	m.clampOverviewOffset()
	m.ensureListVisible()
}

func (m *Model) clampOverviewOffset() {
	maxOff := m.overviewMaxOffset()
	if m.overviewOffset < 0 {
		m.overviewOffset = 0
	}
	if m.overviewOffset > maxOff {
		m.overviewOffset = maxOff
	}
}

func (m *Model) overviewMaxOffset() int {
	if !m.hasSnap {
		return 0
	}
	lines := m.buildOverviewLines(max(20, m.width))
	return max(0, len(lines)-m.contentHeight())
}

func (m *Model) clampDetailOffset() {
	maxOff := m.detailMaxOffset()
	if m.detailOffset < 0 {
		m.detailOffset = 0
	}
	if m.detailOffset > maxOff {
		m.detailOffset = maxOff
	}
}

func (m *Model) detailMaxOffset() int {
	tool := m.toolByID(m.detailID)
	if tool == nil || !m.hasSnap {
		return 0
	}
	lines := m.buildDetailLines(*tool)
	return max(0, len(lines)-m.contentHeight())
}

func (m *Model) clampIssueOffset() {
	maxOff := m.issueMaxOffset()
	if m.issueOffset < 0 {
		m.issueOffset = 0
	}
	if m.issueOffset > maxOff {
		m.issueOffset = maxOff
	}
}

func (m *Model) issueMaxOffset() int {
	if !m.hasSnap {
		return 0
	}
	lines := m.buildIssueLines()
	return max(0, len(lines)-m.contentHeight())
}

func intMin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func intMax(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
