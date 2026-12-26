package probe

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
)

type jetBrainsProductInfo struct {
	Name          string `json:"name"`
	Version       string `json:"version"`
	VersionSuffix string `json:"versionSuffix"`
	ProductCode   string `json:"productCode"`
	Launch        []struct {
		OS           string `json:"os"`
		LauncherPath string `json:"launcherPath"`
	} `json:"launch"`
}

// RunJetBrains scans JetBrains product-info.json metadata from Toolbox-managed
// IDE directories and common manual install roots. It reads metadata only and
// never launches an IDE.
func RunJetBrains(env *Env) Result {
	var res Result
	if filepath.IsAbs(env.Home) && filepath.Clean(env.Home) != "/" {
		toolboxApps := filepath.Join(env.xdgDataHome(), "JetBrains", "Toolbox", "apps")
		scanJetBrainsProductInfoRoot(env, toolboxApps, "jetbrains-toolbox", true, &res)
		scanJetBrainsProductInfoRoot(env, filepath.Join(env.Home, "Applications"), "standalone", false, &res)
	} else {
		res.addNote("no absolute user home directory")
	}
	if env.IncludeSystem {
		scanJetBrainsProductInfoRoot(env, "/opt", "standalone", false, &res)
		scanJetBrainsProductInfoRoot(env, "/usr/local", "standalone", false, &res)
	}
	sort.SliceStable(res.Installations, func(i, j int) bool {
		if res.Installations[i].ToolID != res.Installations[j].ToolID {
			return res.Installations[i].ToolID < res.Installations[j].ToolID
		}
		if res.Installations[i].Key != res.Installations[j].Key {
			return res.Installations[i].Key < res.Installations[j].Key
		}
		return res.Installations[i].Path < res.Installations[j].Path
	})
	return res.finish()
}

func scanJetBrainsProductInfoRoot(env *Env, root, manager string, toolboxLayout bool, res *Result) {
	info, err := os.Stat(root)
	if err != nil {
		if !os.IsNotExist(err) {
			res.addNote(fmt.Sprintf("cannot read %s: %v", root, err))
		}
		return
	}
	if !info.IsDir() {
		return
	}

	var files []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == root {
				return walkErr
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		depth := relativePathDepth(rel)
		if d.IsDir() {
			// Toolbox layout is apps/<product>/<channel>/<version>/product-info.json.
			if depth >= 4 {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "product-info.json" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		res.addNote(fmt.Sprintf("cannot scan %s: %v", root, err))
	}

	sort.Strings(files)
	for _, file := range files {
		recordJetBrainsProductInfo(env, root, manager, toolboxLayout, file, res)
	}
}

func relativePathDepth(rel string) int {
	if rel == "" || rel == "." {
		return 0
	}
	return len(strings.Split(filepath.ToSlash(rel), "/"))
}

func recordJetBrainsProductInfo(env *Env, root, manager string, toolboxLayout bool, file string, res *Result) {
	data, err := os.ReadFile(file)
	if err != nil {
		res.addNote(fmt.Sprintf("cannot read %s: %v", file, err))
		return
	}
	var info jetBrainsProductInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return
	}
	toolIDs := catalog.ToolForJetBrainsProduct(info.ProductCode)
	if len(toolIDs) == 0 {
		return
	}

	installDir := filepath.Dir(file)
	version := strings.TrimSpace(info.Version)
	if suffix := strings.TrimSpace(info.VersionSuffix); suffix != "" {
		version = strings.TrimSpace(version + " " + suffix)
	}
	path := jetBrainsLinuxLauncher(installDir, info)
	if path == "" {
		path = file
	}

	keyPrefix := "jetbrains:"
	method := model.MethodStandalone
	keyBase := installDir
	if toolboxLayout {
		keyPrefix = "jetbrains-toolbox:"
		method = model.MethodVersionMgr
		manager = "jetbrains-toolbox"
		if stableRoot, ok := toolboxStableRoot(root, installDir); ok {
			keyBase = stableRoot
		}
	}

	for _, toolID := range toolIDs {
		res.Installations = append(res.Installations, model.Installation{
			ToolID:   toolID,
			Key:      keyPrefix + toolID + ":" + canonicalPath(keyBase),
			Version:  version,
			Manager:  manager,
			Method:   method,
			Package:  strings.ToUpper(strings.TrimSpace(info.ProductCode)),
			Path:     path,
			Scope:    scopeForPath(env.Home, installDir),
			Evidence: fmt.Sprintf("JetBrains product-info.json (product code %s) in %s", strings.ToUpper(strings.TrimSpace(info.ProductCode)), installDir),
		})
	}
}

func jetBrainsLinuxLauncher(installDir string, info jetBrainsProductInfo) string {
	for _, launch := range info.Launch {
		if !strings.EqualFold(launch.OS, "Linux") || launch.LauncherPath == "" {
			continue
		}
		candidate := filepath.Clean(filepath.Join(installDir, filepath.FromSlash(launch.LauncherPath)))
		if isExecutableFile(candidate) {
			return candidate
		}
	}
	return ""
}

func toolboxStableRoot(root, installDir string) (string, bool) {
	rel, err := filepath.Rel(root, installDir)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) >= 3 {
		return filepath.Join(root, parts[0], parts[1]), true
	}
	if len(parts) >= 1 {
		return filepath.Join(root, parts[0]), true
	}
	return "", false
}
