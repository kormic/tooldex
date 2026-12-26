package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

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
	if !m.hasSnapshot {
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

	if m.showDetail {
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
		m.moveCursor(-len(m.filteredIndices))
	case "end", "G":
		m.moveCursor(len(m.filteredIndices))
	case "enter":
		if id := m.selectedToolID(); id != "" {
			m.showDetail = true
			m.detailToolID = id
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
		m.showDetail = false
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
