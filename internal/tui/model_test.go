package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
)

func testSnapshot() model.Snapshot {
	tools := make([]model.Tool, 0)
	for _, d := range catalog.All() {
		tools = append(tools, model.Tool{
			ID:            d.ID,
			Name:          d.Name,
			Category:      d.Category,
			Description:   d.Description,
			Aliases:       append([]string(nil), d.Aliases...),
			Installations: []model.Installation{},
		})
	}
	set := func(id string, installations ...model.Installation) {
		for i := range tools {
			if tools[i].ID == id {
				tools[i].Installations = installations
				return
			}
		}
	}
	set("node",
		model.Installation{ToolID: "node", Key: "rpm:node:nodejs", Version: "22.14.0-1.fc45", Manager: "rpm", Method: model.MethodRPMPackage, Package: "nodejs", Path: "/usr/bin/node", Scope: model.ScopeSystem, Evidence: "RPM package nodejs"},
		model.Installation{ToolID: "node", Key: "node-runtime:nvm:v20", Version: "20.19.0", Manager: "nvm", Method: model.MethodVersionMgr, Path: "/home/dev/.nvm/versions/node/v20.19.0/bin/node", Scope: model.ScopeUser, Evidence: "nvm runtime"},
	)
	set("npm",
		model.Installation{ToolID: "npm", Key: "node-global:/usr/lib/node_modules/npm", Version: "10.8.2", Manager: "npm", Method: model.MethodGlobalPkg, Package: "npm", Path: "/usr/bin/npm", Scope: model.ScopeSystem},
	)
	set("docker",
		model.Installation{ToolID: "docker", Key: "rpm:docker:docker-ce", Version: "28.1.1-1.fc45", Manager: "rpm", Method: model.MethodRPMPackage, Package: "docker-ce", Path: "/usr/bin/docker", Scope: model.ScopeSystem, ServiceState: model.ServiceStopped},
	)
	set("go",
		model.Installation{ToolID: "go", Key: "binary:/home/dev/go/bin/go", Version: "1.27.5", Manager: "standalone", Method: model.MethodStandalone, Path: "/home/dev/go/bin/go", Scope: model.ScopeUser},
	)
	return model.Snapshot{
		SchemaVersion: model.SchemaVersion,
		SnapshotID:    "snap_test",
		ScannedAt:     mustTime("2026-12-24T12:00:00Z"),
		DurationMS:    42,
		Host: model.Host{
			Distro:       "Fedora Linux 45 (Workstation Edition)",
			DistroID:     "fedora",
			VersionID:    "45",
			Architecture: "amd64",
			Kernel:       "7.3.10-300.fc45.x86_64",
			PackageManagers: []model.PackageManager{
				{ID: "rpm", Name: "RPM", Available: true, Native: true},
				{ID: "dnf", Name: "DNF", Available: true, Native: true},
				{ID: "flatpak", Name: "Flatpak", Available: true, Native: false},
			},
		},
		Tools: tools,
		ProbeRuns: []model.ProbeRun{
			{ID: "rpm-packages", Name: "RPM package database", Status: model.StatusComplete, DurationMS: 10},
			{ID: "flatpak-apps", Name: "Flatpak applications", Status: model.StatusPartial, DurationMS: 5, Notes: []string{"user installation could not be read"}},
			{ID: "path-binaries", Name: "Global binaries and PATH", Status: model.StatusComplete, DurationMS: 8},
			{ID: "node-ecosystem", Name: "Node runtimes", Status: model.StatusComplete, DurationMS: 2},
			{ID: "services", Name: "Service state", Status: model.StatusSkipped, DurationMS: 0},
		},
	}
}

func mustTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func sendKey(m *Model, msg tea.KeyMsg) tea.Cmd {
	_, cmd := m.Update(msg)
	return cmd
}

func keyRune(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func keyNamed(t tea.KeyType) tea.KeyMsg {
	return tea.KeyMsg{Type: t}
}

func loadedModel(t *testing.T, snap model.Snapshot) *Model {
	t.Helper()
	m := New(func() (model.Snapshot, error) { return snap, nil })
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 34})
	m.Update(scanDoneMsg{snapshot: snap})
	if !m.hasSnapshot {
		t.Fatal("model should have snapshot after scanDoneMsg")
	}
	return m
}

func TestSplashAndOverview(t *testing.T) {
	m := New(func() (model.Snapshot, error) { return testSnapshot(), nil })
	if !m.loading {
		t.Fatal("new model should be loading")
	}
	v := m.View()
	for _, want := range []string{"ToolDex", "Scanning installed dev tools", "dpkg"} {
		if !strings.Contains(v, want) {
			t.Errorf("splash missing %q:\n%s", want, v)
		}
	}
	// Spinner tick advances only while loading.
	m.Update(spinnerTickMsg{})
	if m.spinner == 0 {
		t.Error("spinner did not advance")
	}

	m = loadedModel(t, testSnapshot())
	if m.loading {
		t.Error("model still loading after scanDoneMsg")
	}
	v = m.View()
	for _, want := range []string{
		"1 Overview", "2 Tools 4", "3 Issues 1",
		"Fedora Linux 45 (Workstation Edition)", "amd64", "RPM", "DNF", "Flatpak",
		"TOOLS PRESENT", "INSTALLATIONS", "SCAN ISSUES",
		"Multiple installations (1): Node.js ×2",
		"Service stopped: Docker",
		"1 probe warning(s)",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("overview missing %q:\n%s", want, v)
		}
	}
}

func TestDebianPackageDetail(t *testing.T) {
	tool := model.Tool{ID: "git", Name: "Git", Installations: []model.Installation{{
		Manager: "dpkg", Method: model.MethodDPKGPackage, Package: "git", Version: "1:2.47.0-1", Scope: model.ScopeSystem,
	}}}
	m := loadedModel(t, testSnapshot())
	view := strings.Join(m.buildDetailLines(tool), "\n")
	if !toolMatches(tool, "dpkg") || !strings.Contains(view, "Debian package") || !strings.Contains(view, "1:2.47.0-1") {
		t.Fatalf("Debian package detail:\n%s", view)
	}
}

func TestToolsListSearchFilterAndShowAll(t *testing.T) {
	m := loadedModel(t, testSnapshot())
	sendKey(m, keyNamed(tea.KeyTab))
	if m.view != viewTools {
		t.Fatalf("tab view = %v, want tools", m.view)
	}
	v := m.View()
	for _, want := range []string{"Node.js", "22.14.0-1.fc45, 20.19", "Docker", "Go", "Search: —", "Showing: installed", "4 visible"} {
		if !strings.Contains(v, want) {
			t.Errorf("tools view missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "Rust") {
		t.Errorf("uninstalled catalog tools should be hidden by default:\n%s", v)
	}

	// Show all catalog tools.
	sendKey(m, keyRune('a'))
	if len(m.filteredIndices) != len(catalog.All()) {
		t.Fatalf("show all filteredIndices = %d, want %d", len(m.filteredIndices), len(catalog.All()))
	}
	if !strings.Contains(m.View(), "Showing: all catalog") {
		t.Errorf("view did not show all catalog marker:\n%s", m.View())
	}
	sendKey(m, keyRune('a'))

	// Search for docker.
	sendKey(m, keyRune('/'))
	if !m.searchMode {
		t.Fatal("/ did not enter search mode")
	}
	for _, r := range "dock" {
		sendKey(m, keyRune(r))
	}
	if m.query != "dock" {
		t.Fatalf("query = %q", m.query)
	}
	// q in search mode must type, not quit.
	sendKey(m, keyRune('q'))
	if m.query != "dockq" {
		t.Fatalf("q in search mode: query = %q", m.query)
	}
	sendKey(m, keyNamed(tea.KeyBackspace))
	sendKey(m, keyNamed(tea.KeyEnter))
	if m.searchMode {
		t.Fatal("enter should exit search mode")
	}
	if len(m.filteredIndices) != 1 || m.selectedToolID() != "docker" {
		t.Fatalf("filteredIndices = %v, selected = %q", m.filteredIndices, m.selectedToolID())
	}
	if !strings.Contains(m.View(), "Docker") || strings.Contains(m.View(), "Node") {
		t.Errorf("search results wrong:\n%s", m.View())
	}

	// Esc clears the query and stores.
	sendKey(m, keyNamed(tea.KeyEsc))
	if m.query != "" || len(m.filteredIndices) != 4 {
		t.Errorf("esc did not clear search: query=%q filteredIndices=%d", m.query, len(m.filteredIndices))
	}

	// Category cycling: f once selects the first category, F goes back to all.
	sendKey(m, keyRune('f'))
	if m.category == "" {
		t.Fatal("f did not set a category")
	}
	for i := 0; i < len(catalog.Categories())-1; i++ {
		sendKey(m, keyRune('f'))
	}
	if m.category != catalog.Categories()[len(catalog.Categories())-1] {
		t.Errorf("category cycle = %q", m.category)
	}
	sendKey(m, keyRune('F'))
	if m.category != catalog.Categories()[len(catalog.Categories())-2] {
		t.Errorf("reverse category cycle = %q", m.category)
	}
	sendKey(m, keyNamed(tea.KeyEsc))
	if m.category != "" {
		t.Errorf("esc did not reset category: %q", m.category)
	}
}

func TestCursorAndScrolling(t *testing.T) {
	snap := testSnapshot()
	m := loadedModel(t, snap)
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 13})
	sendKey(m, keyRune('2'))
	sendKey(m, keyRune('a'))
	if len(m.filteredIndices) != len(catalog.All()) {
		t.Fatalf("filteredIndices = %d", len(m.filteredIndices))
	}
	// Move down past one page; selection must remain visible.
	for i := 0; i < 10; i++ {
		sendKey(m, keyRune('j'))
	}
	if m.cursor != 10 {
		t.Fatalf("cursor = %d, want 10", m.cursor)
	}
	if m.listOffset == 0 {
		t.Error("listOffset should scroll once cursor passes the page")
	}
	sel := m.snapshot.Tools[m.filteredIndices[m.cursor]]
	if !strings.Contains(m.View(), sel.Name) {
		t.Errorf("selected tool %q should be visible:\n%s", sel.Name, m.View())
	}
	sendKey(m, keyRune('g'))
	if m.cursor != 0 || m.listOffset != 0 {
		t.Errorf("g: cursor=%d offset=%d", m.cursor, m.listOffset)
	}
	sendKey(m, keyRune('G'))
	if m.cursor != len(m.filteredIndices)-1 {
		t.Errorf("G: cursor=%d", m.cursor)
	}
	sendKey(m, keyNamed(tea.KeyUp))
	if m.cursor != len(m.filteredIndices)-2 {
		t.Errorf("up: cursor=%d", m.cursor)
	}
	sendKey(m, keyRune('k'))
	if m.cursor != len(m.filteredIndices)-3 {
		t.Errorf("k: cursor=%d", m.cursor)
	}

	// Overview scrolls instead of silently clipping on a short terminal.
	sendKey(m, keyRune('1'))
	if m.overviewMaxOffset() == 0 {
		t.Fatal("overview should overflow at height 13")
	}
	sendKey(m, keyRune('G'))
	if m.overviewOffset != m.overviewMaxOffset() {
		t.Errorf("overview G: offset=%d, want %d", m.overviewOffset, m.overviewMaxOffset())
	}
	if !strings.Contains(m.View(), "NEEDS A LOOK") {
		t.Errorf("scrolled overview should reach NEEDS A LOOK:\n%s", m.View())
	}
	sendKey(m, keyRune('g'))
	if m.overviewOffset != 0 {
		t.Errorf("overview g: offset=%d", m.overviewOffset)
	}
}

func TestDetailViewAndScroll(t *testing.T) {
	m := loadedModel(t, testSnapshot())
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 15})
	sendKey(m, keyRune('2'))
	// Select Node (first installed tool in catalog order).
	if m.selectedToolID() != "node" {
		t.Fatalf("initial selection = %q, want node", m.selectedToolID())
	}
	sendKey(m, keyNamed(tea.KeyEnter))
	if !m.showDetail {
		t.Fatal("enter did not open detail")
	}
	v := m.View()
	for _, want := range []string{"◆ Node.js", "Installation 1 of 2", "22.14.0-1.fc45", "RPM package nodejs", "Key"} {
		if !strings.Contains(v, want) {
			t.Errorf("detail missing %q:\n%s", want, v)
		}
	}
	if m.detailMaxOffset() == 0 {
		t.Fatal("detail should overflow at height 15 for scroll test")
	}
	sendKey(m, keyRune('G'))
	if m.detailOffset != m.detailMaxOffset() {
		t.Errorf("G: offset=%d, want %d", m.detailOffset, m.detailMaxOffset())
	}
	// The bottom of the detail shows the second installation.
	tail := m.View()
	for _, want := range []string{"Installation 2 of 2", "nvm runtime", "20.19.0"} {
		if !strings.Contains(tail, want) {
			t.Errorf("scrolled detail missing %q:\n%s", want, tail)
		}
	}
	sendKey(m, keyRune('k'))
	if m.detailOffset != m.detailMaxOffset()-1 {
		t.Errorf("k: offset=%d", m.detailOffset)
	}
	sendKey(m, keyRune('g'))
	if m.detailOffset != 0 {
		t.Errorf("g: offset=%d", m.detailOffset)
	}
	sendKey(m, keyNamed(tea.KeyEsc))
	if m.showDetail {
		t.Fatal("esc did not close detail")
	}
	if !strings.Contains(m.View(), "Search:") {
		t.Errorf("did not return to tools list:\n%s", m.View())
	}
}

func TestIssuesViewAndTabNavigation(t *testing.T) {
	m := loadedModel(t, testSnapshot())
	sendKey(m, keyRune('3'))
	if m.view != viewIssues {
		t.Fatalf("view = %v, want issues", m.view)
	}
	v := m.View()
	for _, want := range []string{
		"5 probes", "3 complete", "1 partial", "0 failed", "1 skipped",
		"partial  Flatpak applications", "user installation could not be read", "path-binaries", "services",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("issues view missing %q:\n%s", want, v)
		}
	}
	// Tab wraps back to overview; shift+tab wraps to issues.
	sendKey(m, keyNamed(tea.KeyTab))
	if m.view != viewOverview {
		t.Errorf("tab from issues = %v, want overview", m.view)
	}
	sendKey(m, tea.KeyMsg{Type: tea.KeyShiftTab})
	if m.view != viewIssues {
		t.Errorf("shift+tab from overview = %v, want issues", m.view)
	}
	sendKey(m, keyRune('1'))
	if m.view != viewOverview {
		t.Errorf("1 = %v, want overview", m.view)
	}
}

func TestRescanAndFailureKeepsSnapshot(t *testing.T) {
	snap := testSnapshot()
	calls := 0
	m := New(func() (model.Snapshot, error) {
		calls++
		if calls == 1 {
			return snap, nil
		}
		return model.Snapshot{}, fmt.Errorf("rpm exploded")
	})
	m.Update(scanDoneMsg{snapshot: snap})
	if m.loading {
		t.Fatal("still loading")
	}
	cmd := sendKey(m, keyRune('r'))
	if !m.loading || cmd == nil {
		t.Fatalf("r did not start rescan: loading=%v cmd=%v", m.loading, cmd)
	}
	// Starting a rescan clears stale errors but keeps the snapshot visible.
	if m.scanErr != "" {
		t.Errorf("stale scanErr = %q", m.scanErr)
	}
	if !strings.Contains(m.View(), "rescanning") {
		t.Errorf("loading status missing:\n%s", m.View())
	}
	m.Update(scanDoneMsg{err: fmt.Errorf("rpm exploded")})
	if m.loading || !m.hasSnapshot || m.scanErr != "rpm exploded" {
		t.Fatalf("after failed rescan: loading=%v hasSnapshot=%v err=%q", m.loading, m.hasSnapshot, m.scanErr)
	}
	v := m.View()
	if !strings.Contains(v, "rescan failed · showing previous snapshot") || !strings.Contains(v, "Node") {
		t.Errorf("failed rescan should preserve previous snapshot with notice:\n%s", v)
	}
	if m.selectedToolID() != "node" {
		t.Errorf("selection changed after failed rescan: %q", m.selectedToolID())
	}
}

func TestInitialScanFailureAllowsRetry(t *testing.T) {
	calls := 0
	m := New(func() (model.Snapshot, error) {
		calls++
		if calls == 1 {
			return model.Snapshot{}, fmt.Errorf("permission denied")
		}
		return testSnapshot(), nil
	})
	m.Update(scanDoneMsg{err: fmt.Errorf("permission denied")})
	if m.hasSnapshot || m.loading || m.scanErr == "" {
		t.Fatalf("initial failure state: hasSnapshot=%v loading=%v err=%q", m.hasSnapshot, m.loading, m.scanErr)
	}
	v := m.View()
	if !strings.Contains(v, "Scan failed") || !strings.Contains(v, "permission denied") || !strings.Contains(v, "Press r to retry") {
		t.Errorf("initial failure splash missing text:\n%s", v)
	}
	sendKey(m, keyRune('r'))
	if !m.loading || m.scanErr != "" {
		t.Fatalf("retry state: loading=%v err=%q", m.loading, m.scanErr)
	}
	m.Update(scanDoneMsg{snapshot: testSnapshot()})
	if !m.hasSnapshot || m.scanErr != "" {
		t.Fatalf("after retry: hasSnapshot=%v err=%q", m.hasSnapshot, m.scanErr)
	}
}

func TestEmptyInventoryAndEmptyCatalogMessages(t *testing.T) {
	snap := testSnapshot()
	for i := range snap.Tools {
		snap.Tools[i].Installations = []model.Installation{}
	}
	snap.ProbeRuns = []model.ProbeRun{}
	m := loadedModel(t, snap)
	v := m.View()
	if !strings.Contains(v, "No multiple installations, stopped services, or probe problems detected.") {
		t.Errorf("empty overview message missing:\n%s", v)
	}
	sendKey(m, keyRune('2'))
	if !strings.Contains(m.View(), "No catalog tools detected") || !strings.Contains(m.View(), "Press a to show the whole catalog") {
		t.Errorf("empty tools message missing:\n%s", m.View())
	}
	sendKey(m, keyRune('3'))
	if !strings.Contains(m.View(), "No probe runs were recorded.") {
		t.Errorf("empty issues message missing:\n%s", m.View())
	}
}

func TestQuitKeys(t *testing.T) {
	m := loadedModel(t, testSnapshot())
	cmd := sendKey(m, keyRune('q'))
	if cmd == nil {
		t.Fatal("q returned nil cmd")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Errorf("q cmd returned %T, want tea.QuitMsg", cmd())
	}
	cmd = sendKey(m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c returned nil cmd")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Errorf("ctrl+c cmd returned %T, want tea.QuitMsg", cmd())
	}
}
