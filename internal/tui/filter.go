package tui

import (
	"strings"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
)

func (m *Model) selectedToolID() string {
	if len(m.filteredIndices) == 0 || m.cursor < 0 || m.cursor >= len(m.filteredIndices) {
		return ""
	}
	idx := m.filteredIndices[m.cursor]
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
	m.filteredIndices = m.filteredIndices[:0]
	if m.hasSnapshot {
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
			m.filteredIndices = append(m.filteredIndices, i)
		}
	}
	if len(m.filteredIndices) == 0 {
		m.cursor = 0
		m.listOffset = 0
		return
	}
	if prevID != "" {
		for i, idx := range m.filteredIndices {
			if m.snapshot.Tools[idx].ID == prevID {
				m.cursor = i
				m.ensureListVisible()
				return
			}
		}
	}
	if m.cursor >= len(m.filteredIndices) {
		m.cursor = len(m.filteredIndices) - 1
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
