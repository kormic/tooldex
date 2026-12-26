package probe

import (
	"fmt"
	"path/filepath"
	"testing"

	"tooldex/internal/model"
)

func writeJetBrainsProductInfo(t *testing.T, installDir, version, code, launcherRel string) {
	t.Helper()
	launch := ""
	if launcherRel != "" {
		launch = fmt.Sprintf(`, "launch": [{"os": "Linux", "launcherPath": %q}]`, launcherRel)
	}
	content := fmt.Sprintf(`{"name":"Test IDE","version":%q,"productCode":%q%s}`, version, code, launch)
	writeTestFile(t, filepath.Join(installDir, "product-info.json"), content, 0o644)
}

func TestRunJetBrainsToolboxProductInfo(t *testing.T) {
	home := t.TempDir()
	channelDir := filepath.Join(home, ".local", "share", "JetBrains", "Toolbox", "apps", "IDEA-U", "ch-0")
	installDir := filepath.Join(channelDir, "2025.2")
	launcher := filepath.Join(installDir, "bin", "idea.sh")
	writeTestFile(t, launcher, "#!/bin/sh\n", 0o755)
	writeJetBrainsProductInfo(t, installDir, "2025.2", "IU", "bin/idea.sh")

	// Unknown products and malformed metadata must be ignored without making
	// the probe fail.
	writeJetBrainsProductInfo(t, filepath.Join(home, ".local", "share", "JetBrains", "Toolbox", "apps", "UNKNOWN", "ch-0", "1.0"), "1.0", "ZZ", "")
	writeTestFile(t, filepath.Join(home, ".local", "share", "JetBrains", "Toolbox", "apps", "BROKEN", "ch-0", "1.0", "product-info.json"), "{not json", 0o644)

	env := testEnv(home, newFakeRunner(), nil, nil)
	res := RunJetBrains(env)
	if res.Status != model.StatusComplete {
		t.Fatalf("status=%q error=%q notes=%v", res.Status, res.Error, res.Notes)
	}
	installs := installsFor(res.Installations, "intellij-idea")
	if len(installs) != 1 {
		t.Fatalf("intellij installs = %+v, want 1", installs)
	}
	in := installs[0]
	wantKey := "jetbrains-toolbox:intellij-idea:" + canonicalPath(channelDir)
	if in.Key != wantKey || in.Version != "2025.2" || in.Manager != "jetbrains-toolbox" || in.Method != model.MethodVersionMgr || in.Package != "IU" || in.Path != launcher || in.Scope != model.ScopeUser {
		t.Errorf("intellij install = %+v, want key %q", in, wantKey)
	}
	if len(res.Installations) != 1 {
		t.Errorf("unexpected installations: %+v", res.Installations)
	}
}
