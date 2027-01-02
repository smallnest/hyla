// Package arch holds the dependency rules that keep Hyla's internal
// packages acyclic across layers. Each package belongs to exactly one layer
// (layerNames), and a package may import only packages of its own layer or
// lower layers. The guard test checks this for every supported GOOS.
package arch

import (
	"slices"
	"strings"
)

// Layer is one rank of packages, from the lowest (base) to the top (cli).
type Layer struct {
	Name string
}

// Layers are Hyla's layers in dependency order, bottom to top. The root
// package main is above every internal layer.
var Layers = []Layer{
	{Name: "base"},
	{Name: "wire"},
	{Name: "engine"},
	{Name: "daemon"},
	{Name: "ui"},
	{Name: "cli"},
}

// Module is the import path of Hyla's own code.
const Module = "hyla"

// Imported reports whether an import path is of this module.
func Imported(path string) bool {
	return path == Module || strings.HasPrefix(path, Module+"/")
}

// layerNames are the packages of internal/ and the layer each is of.
var layerNames = map[string]string{
	"hyla/internal/actions":            "base",
	"hyla/internal/agents":             "base",
	"hyla/internal/labels":             "base",
	"hyla/internal/appdir":             "base",
	"hyla/internal/paths":              "base",
	"hyla/internal/agenthooks":         "daemon",
	"hyla/internal/adblock":            "base",
	"hyla/internal/beacontower":        "base",
	"hyla/internal/app/filepane":       "daemon",
	"hyla/internal/app/gitinfo":        "engine",
	"hyla/internal/app/browse":         "daemon",
	"hyla/internal/app/favicon":        "engine",
	"hyla/internal/ui/settings":        "cli",
	"hyla/internal/app/host":           "daemon",
	"hyla/internal/app/link":           "ui",
	"hyla/internal/app/paneinfo":       "daemon",
	"hyla/internal/app/hosts":          "daemon",
	"hyla/internal/app/terms":          "ui",
	"hyla/internal/app/paste":          "daemon",
	"hyla/internal/app/petspot":        "engine",
	"hyla/internal/app/prompt":         "ui",
	"hyla/internal/app/quit":           "cli",
	"hyla/internal/app/sync":           "engine",
	"hyla/internal/app/window":         "cli",
	"hyla/internal/app/shell":          "ui",
	"hyla/internal/app/sound":          "ui",
	"hyla/internal/arch":               "base",
	"hyla/internal/build":              "base",
	"hyla/internal/buildinfo":          "base",
	"hyla/internal/claude":             "base",
	"hyla/internal/cli":                "cli",
	"hyla/internal/client":             "daemon",
	"hyla/internal/clilink":            "base",
	"hyla/internal/daemon":             "daemon",
	"hyla/internal/detach":             "base",
	"hyla/internal/detect":             "base",
	"hyla/internal/feishu":             "engine",
	"hyla/internal/fileicons":          "base",
	"hyla/internal/git":                "base",
	"hyla/internal/processgroup":       "base",
	"hyla/internal/pets":               "engine",
	"hyla/internal/platform":           "base",
	"hyla/internal/plugins/daemonhost": "engine",
	"hyla/internal/plugins/manifest":   "base",
	"hyla/internal/plugins/market":     "base",
	"hyla/internal/plugins/rpc":        "wire",
	"hyla/internal/plugins/runtime":    "ui",
	"hyla/internal/profile":            "wire",
	"hyla/internal/plugins/uihost":     "ui",
	"hyla/internal/pocket":             "daemon",
	"hyla/internal/profiling":          "base",
	"hyla/internal/netproxy":           "base",
	"hyla/internal/proto":              "base",
	"hyla/internal/remote":             "wire",
	"hyla/internal/remotedesktop":      "base",
	"hyla/internal/sck":                "base",
	"hyla/internal/service":            "wire",
	"hyla/internal/settings":           "wire",
	"hyla/internal/shell":              "base",
	"hyla/internal/suggest":            "base",
	"hyla/internal/sync":               "engine",
	"hyla/internal/timeline":           "base",
	"hyla/internal/ui/arenadialog":     "ui",
	"hyla/internal/ui/changesview":     "ui",
	"hyla/internal/ui/chat":            "ui",
	"hyla/internal/ui/aiworkspace":     "ui",
	"hyla/internal/ui/boardsdialog":    "ui",
	"hyla/internal/ui/handoffdialog":   "ui",
	"hyla/internal/ui/confirm":         "ui",
	"hyla/internal/ui/controls":        "ui",
	"hyla/internal/ui/fuzzy":           "ui",
	"hyla/internal/ui/mqdialog":        "ui",
	"hyla/internal/ui/paints":          "ui",
	"hyla/internal/ui/promptbox":       "ui",
	"hyla/internal/ui/art":             "ui",
	"hyla/internal/ui/layout":          "ui",
	"hyla/internal/ui/panes":           "ui",
	"hyla/internal/ui/syncedit":        "ui",
	"hyla/internal/ui/petme":           "ui",
	"hyla/internal/ui/quick":           "ui",
	"hyla/internal/ui/root":            "ui",
	"hyla/internal/ui/webpane":         "ui",
	"hyla/internal/ui/findbar":         "ui",
	"hyla/internal/ui/hosts":           "ui",
	"hyla/internal/ui/settings/draft":  "ui",
	"hyla/internal/ui/picker":          "ui",
	"hyla/internal/ui/info":            "ui",
	"hyla/internal/ui/k8sdialog":       "ui",
	"hyla/internal/ui/files":           "ui",
	"hyla/internal/ui/mdeditor":        "ui",
	"hyla/internal/ui/palette":         "ui",
	"hyla/internal/ui/settings/search": "ui",
	"hyla/internal/ui/settings/kit":    "ui",
	"hyla/internal/ui/glyph":           "ui",
	"hyla/internal/ui/hostlink":        "ui",
	"hyla/internal/ui/marks":           "ui",
	"hyla/internal/ui/menus":           "cli",
	"hyla/internal/ui/side":            "ui",
	"hyla/internal/ui/sidebar":         "ui",
	"hyla/internal/ui/sidebarview":     "ui",
	"hyla/internal/ui/sessionsview":    "ui",
	"hyla/internal/ui/sshdialog":       "ui",
	"hyla/internal/ui/style":           "ui",
	"hyla/internal/ui/subagentsview":   "ui",
	"hyla/internal/ui/theme":           "ui",
	"hyla/internal/ui/tray":            "cli",
	"hyla/internal/ui/wash":            "ui",
	"hyla/internal/ui/webicon":         "ui",
	"hyla/internal/ui/worktree":        "ui",
	"hyla/internal/update":             "base",
	"hyla/internal/winrec":             "base",
	"hyla/internal/app/prefs":          "wire",
	"hyla/internal/ui/modals":          "ui",
	"hyla/internal/ui/pluginview":      "ui",
	"hyla/internal/ui/pluginsettings":  "cli"}

// rank returns a layer's position in Layers; the root is above all internal
// layers.
func rank(name string) int {
	if name == "root" {
		return len(Layers)
	}
	for i, l := range Layers {
		if l.Name == name {
			return i
		}
	}
	return -1
}

// LayerOf finds the layer of a package of this module.
func LayerOf(pkg string) (Layer, bool) {
	if !Imported(pkg) {
		return Layer{}, false
	}
	if pkg == Module || !strings.HasPrefix(pkg, Module+"/internal/") {
		return Layer{Name: "root"}, true
	}
	name := ""
	for p := range layerNames {
		if (pkg == p || strings.HasPrefix(pkg, p+"/")) && len(p) > len(name) {
			name = p
		}
	}
	if l, ok := layerNames[name]; ok {
		return Layer{Name: l}, true
	}
	return Layer{}, false
}

// Allows reports whether a package of layer l may import path.
func (l Layer) Allows(path string) bool {
	if l.Name == "root" {
		return true
	}
	to, ok := LayerOf(path)
	if !ok {
		return true
	}
	if to.Name == "root" {
		return false
	}
	return rank(to.Name) <= rank(l.Name)
}

// Check reports the imports of a package of this module that its layer
// does not allow, sorted. Imports outside the module are not Hyla's rules.
func Check(pkg string, imports []string) []string {
	from, ok := LayerOf(pkg)
	if !ok {
		return nil
	}
	var bad []string
	for _, imp := range imports {
		if !Imported(imp) || imp == pkg {
			continue
		}
		if imp == Module {
			bad = append(bad, imp)
			continue
		}
		if !strings.HasPrefix(imp, Module+"/internal/") {
			continue // locales and other module-root packages are shared
		}
		to, ok := LayerOf(imp)
		if !ok {
			continue
		}
		if from.Name == to.Name {
			continue
		}
		if !from.Allows(imp) {
			bad = append(bad, imp)
		}
	}
	slices.Sort(bad)
	return bad
}
