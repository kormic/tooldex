package probe

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tooldex/internal/model"
)

const dpkgPath = "/usr/bin/dpkg-query"

func TestRunDPKGInstalledPackages(t *testing.T) {
	r := newFakeRunner()
	r.setPath("dpkg-query", dpkgPath)
	r.on(dpkgPath, []string{"-W", "-f", dpkgQueryFormat}, okResult(strings.Join([]string{
		"git\t1:2.43.0-1ubuntu7.2\tinstalled",
		"nodejs:arm64\t18.20.4+dfsg-1~deb12u1\tinstalled",
		"python3-pip\t24.0+dfsg-1\tconfig-files",
		"docker.io\t26.1.3-1\tunpacked",
		"code\t1.96.0-1\thalf-configured",
		"podman\t\tnot-installed",
		"git-man\t1:2.43.0-1ubuntu7.2\tinstalled",
	}, "\n")))
	res := RunDPKG(context.Background(), testEnv(t.TempDir(), r, nil, nil), hostWith("dpkg"))
	if res.Status != model.StatusComplete || len(res.Installations) != 2 {
		t.Fatalf("dpkg result = %+v", res)
	}
	for i, want := range []struct{ tool, pkg, version string }{
		{"git", "git", "1:2.43.0-1ubuntu7.2"},
		{"node", "nodejs:arm64", "18.20.4+dfsg-1~deb12u1"},
	} {
		in := res.Installations[i]
		if in.ToolID != want.tool || in.Package != want.pkg || in.Version != want.version ||
			in.Key != "dpkg:"+want.tool+":"+want.pkg || in.Manager != "dpkg" ||
			in.Scope != model.ScopeSystem || in.Method != model.MethodDPKGPackage || in.Evidence == "" {
			t.Errorf("installation = %+v", in)
		}
	}
}

func TestRunDPKGIncompleteEvidence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result CmdResult
		status string
	}{
		{"malformed", okResult("bad row\ngit\t2.47.0-1\tinstalled\nnpm\t\tinstalled\n"), model.StatusPartial},
		{"timeout", CmdResult{TimedOut: true, Err: context.DeadlineExceeded}, model.StatusFailed},
		{"start", CmdResult{Err: os.ErrPermission}, model.StatusFailed},
		{"exit", CmdResult{ExitCode: 2, Stderr: "private diagnostic"}, model.StatusFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newFakeRunner()
			r.setPath("dpkg-query", dpkgPath)
			r.on(dpkgPath, []string{"-W", "-f", dpkgQueryFormat}, tc.result)
			res := RunDPKG(context.Background(), testEnv(t.TempDir(), r, nil, nil), hostWith("dpkg"))
			if res.Status != tc.status || strings.Contains(res.Error, "private") {
				t.Fatalf("result = %+v", res)
			}
			if res.Status == model.StatusPartial && (len(res.Notes) == 0 || len(res.Installations) != 1 || res.Installations[0].ToolID != "git") {
				t.Errorf("missing valid record or warning: %+v", res)
			}
			if res.Status == model.StatusFailed && res.Error == "" {
				t.Error("missing failure diagnostic")
			}
		})
	}
}

func TestRunDPKGUnavailable(t *testing.T) {
	r := newFakeRunner()
	env := testEnv(t.TempDir(), r, nil, nil)
	for _, host := range []model.Host{hostWith(), hostWith("apt"), hostWith("dpkg")} {
		if res := RunDPKG(context.Background(), env, host); res.Status != model.StatusSkipped || len(r.calls) != 0 {
			t.Errorf("missing dpkg-query: %+v, calls=%v", res, r.calls)
		}
	}
}

func TestDPKGBatchedOwnership(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "bin")
	for _, name := range []string{"node", "pnpm", "yarn", "git"} {
		writeTestFile(t, filepath.Join(dir, name), "", 0755)
	}
	r := newFakeRunner()
	r.setPath("dpkg-query", dpkgPath)
	r.on(dpkgPath, []string{"-S", dir + "/node", dir + "/pnpm", dir + "/yarn", dir + "/git"}, CmdResult{
		ExitCode: 1, // git is unowned
		Stdout:   "nodejs:arm64: " + dir + "/node\nnode-corepack: " + dir + "/pnpm\ncmdtest: " + dir + "/yarn\n",
	})
	res := RunPathBinaries(context.Background(), testEnv(home, r, []string{dir}, nil), hostWith("dpkg"))
	if res.Status != model.StatusComplete || len(res.Installations) != 3 {
		t.Fatalf("results = %+v, calls=%+v", res, r.calls)
	}
	node := installsFor(res.Installations, "node")
	if len(node) != 1 || node[0].Key != "dpkg:node:nodejs:arm64" || node[0].Path != dir+"/node" {
		t.Errorf("node = %+v", node)
	}
	pnpm := installsFor(res.Installations, "pnpm")
	if len(pnpm) != 1 || pnpm[0].Manager != "corepack" || pnpm[0].Method != model.MethodShim {
		t.Errorf("pnpm = %+v", pnpm)
	}
	git := installsFor(res.Installations, "git")
	if len(git) != 1 || git[0].Manager != "standalone" {
		t.Errorf("git = %+v", git)
	}
	if r.called(dir+"/node") || r.called(dir+"/pnpm") || r.called(dir+"/yarn") {
		t.Errorf("ran a package-owned binary: %+v", r.calls)
	}
}

func TestDPKGOwnershipFailureKeepsBinary(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "bin")
	writeTestFile(t, dir+"/git", "", 0755)
	r := newFakeRunner()
	r.setPath("dpkg-query", dpkgPath)
	r.on(dpkgPath, []string{"-S", dir + "/git"}, CmdResult{ExitCode: 2, Stderr: "private diagnostic"})
	res := RunPathBinaries(context.Background(), testEnv(home, r, []string{dir}, nil), hostWith("dpkg"))
	if res.Status != model.StatusPartial || len(res.Notes) == 0 || strings.Contains(strings.Join(res.Notes, ""), "private") ||
		len(res.Installations) != 1 || res.Installations[0].Manager != "standalone" {
		t.Fatalf("result = %+v", res)
	}
}
