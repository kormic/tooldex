package tui

func (m *Model) setView(v viewKind) {
	m.view = v
	m.showDetail = false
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

func (m *Model) moveCursor(delta int) {
	if len(m.filteredIndices) == 0 {
		m.cursor = 0
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.filteredIndices) {
		m.cursor = len(m.filteredIndices) - 1
	}
	m.ensureListVisible()
}

func (m *Model) ensureListVisible() {
	avail := max(1, m.contentHeight()-2)
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.filteredIndices) && len(m.filteredIndices) > 0 {
		m.cursor = len(m.filteredIndices) - 1
	}
	if m.cursor < m.listOffset {
		m.listOffset = m.cursor
	}
	if m.cursor >= m.listOffset+avail {
		m.listOffset = m.cursor - avail + 1
	}
	maxOff := max(0, len(m.filteredIndices)-avail)
	if m.listOffset < 0 {
		m.listOffset = 0
	}
	if m.listOffset > maxOff {
		m.listOffset = maxOff
	}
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
	if !m.hasSnapshot {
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
	tool := m.toolByID(m.detailToolID)
	if tool == nil || !m.hasSnapshot {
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
	if !m.hasSnapshot {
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
