// Package arch holds the rules that keep Hyla's packages in layers, so
// that its root, one package main, can move into internal/ a piece at a
// time without a piece taking another with it.
//
// Each layer names the packages it may import, and the rule is one
// direction: a package imports only from its own layer's list and
// below it. The layers begin with the packages that import nothing of
// Hyla's and rise with what runs on them, to hylad and the hyla CLI, and
// at the top the root package main, which imports every layer.
//
// A list names every package of its layer and below that the packages
// there import, so a package that moves down a layer leaves the list
// that names it stale, and one that imports above itself fails.
package arch

import (
	"slices"
	"strings"
)

// Layer is a rank of packages, from the bottom up.
type Layer struct {
	// Name names the layer in a failure.
	Name string
	// Package is what a package of the layer may import, as import
	// paths of this module, a path ending in a star matching its
	// prefix. The standard library and the modules others own are
	// outside these rules.
	Package []string
}

// Layers are the layers of Hyla's own packages, from the bottom up.
// They name the packages of internal/ as they stand; a package that
// moves into one goes into its layer's list, and its users keep the
// imports they had.
var Layers = []Layer{
	// The root, package main: it may import every layer, so its list
	// names them all.
	{
		Name: "root",
		Package: []string{
			"*",
		},
	},
	{
		// The bottom: what has no dependence on the others.
		Name: "base",
		Package: []string{
			"hyla/internal/actions",
			"hyla/internal/adblock",
			"hyla/internal/beacontower",
			"hyla/internal/build",
			"hyla/internal/buildinfo",
			"hyla/internal/claude",
			"hyla/internal/clilink",
			"hyla/internal/detach",
			"hyla/internal/detect",
			"hyla/internal/fileicons",
			"hyla/internal/git",
			"hyla/internal/platform",
			"hyla/internal/netproxy",
			"hyla/internal/plugins/manifest",
			"hyla/internal/plugins/market",
			"hyla/internal/profiling",
			"hyla/internal/netproxy",
			"hyla/internal/proto",
			"hyla/internal/shell",
			"hyla/internal/timeline",
			"hyla/internal/update",
			"hyla/internal/winrec",
		},
	},
	{
		// What the wire and the settings carry, on the base.
		Name: "wire",
		Package: []string{
			"hyla/internal/actions",
			"hyla/internal/adblock",
			"hyla/internal/beacontower",
			"hyla/internal/build",
			"hyla/internal/buildinfo",
			"hyla/internal/claude",
			"hyla/internal/clilink",
			"hyla/internal/detach",
			"hyla/internal/detect",
			"hyla/internal/fileicons",
			"hyla/internal/git",
			"hyla/internal/platform",
			"hyla/internal/plugins/manifest",
			"hyla/internal/plugins/market",
			"hyla/internal/plugins/rpc",
			"hyla/internal/profiling",
			"hyla/internal/netproxy",
			"hyla/internal/proto",
			"hyla/internal/remote",
			"hyla/internal/service",
			"hyla/internal/settings",
			"hyla/internal/shell",
			"hyla/internal/timeline",
			"hyla/internal/update",
			"hyla/internal/winrec",
		},
	},
	{
		// What hylad runs, and what groups its sessions.
		Name: "engine",
		Package: []string{
			"hyla/internal/actions",
			"hyla/internal/adblock",
			"hyla/internal/app/gitinfo",
			"hyla/internal/app/magpie",
			"hyla/internal/app/petspot",
			"hyla/internal/app/sync",
			"hyla/internal/beacontower",
			"hyla/internal/build",
			"hyla/internal/buildinfo",
			"hyla/internal/claude",
			"hyla/internal/clilink",
			"hyla/internal/detach",
			"hyla/internal/detect",
			"hyla/internal/feishu",
			"hyla/internal/fileicons",
			"hyla/internal/git",
			"hyla/internal/pets",
			"hyla/internal/platform",
			"hyla/internal/plugins/manifest",
			"hyla/internal/plugins/market",
			"hyla/internal/plugins/rpc",
			"hyla/internal/profiling",
			"hyla/internal/netproxy",
			"hyla/internal/proto",
			"hyla/internal/remote",
			"hyla/internal/service",
			"hyla/internal/settings",
			"hyla/internal/shell",
			"hyla/internal/sync",
			"hyla/internal/timeline",
			"hyla/internal/update",
			"hyla/internal/winrec",
		},
	},
	{
		// hylad, the daemon the sessions run in.
		Name: "daemon",
		Package: []string{
			"hyla/internal/actions",
			"hyla/internal/app/host",
			"hyla/internal/adblock",
			"hyla/internal/app/browse",
			"hyla/internal/app/filepane",
			"hyla/internal/app/magpie",
			"hyla/internal/app/paneinfo",
			"hyla/internal/app/paste",
			"hyla/internal/app/sync",
			"hyla/internal/beacontower",
			"hyla/internal/build",
			"hyla/internal/buildinfo",
			"hyla/internal/claude",
			"hyla/internal/agenthooks",
			"hyla/internal/client",
			"hyla/internal/clilink",
			"hyla/internal/detach",
			"hyla/internal/detect",
			"hyla/internal/feishu",
			"hyla/internal/fileicons",
			"hyla/internal/git",
			"hyla/internal/pets",
			"hyla/internal/platform",
			"hyla/internal/plugins/builtins/magpie",
			"hyla/internal/plugins/daemonhost",
			"hyla/internal/plugins/manifest",
			"hyla/internal/plugins/market",
			"hyla/internal/plugins/rpc",
			"hyla/internal/pocket",
			"hyla/internal/profiling",
			"hyla/internal/netproxy",
			"hyla/internal/proto",
			"hyla/internal/remote",
			"hyla/internal/service",
			"hyla/internal/settings",
			"hyla/internal/shell",
			"hyla/internal/sync",
			"hyla/internal/timeline",
			"hyla/internal/update",
			"hyla/internal/winrec",
		},
	},
	{
		// The views, which draw the app's windows.
		Name: "ui",
		Package: []string{
			"hyla/internal/actions",
			"hyla/internal/app/browse",
			"hyla/internal/app/favicon",
			"hyla/internal/app/gitinfo",
			"hyla/internal/app/link",
			"hyla/internal/app/shell",
			"hyla/internal/app/history",
			"hyla/internal/app/host",
			"hyla/internal/adblock",
			"hyla/internal/app/filepane",
			"hyla/internal/app/magpie",
			"hyla/internal/app/paneinfo",
			"hyla/internal/app/paste",
			"hyla/internal/app/petspot",
			"hyla/internal/app/sync",
			"hyla/internal/beacontower",
			"hyla/internal/build",
			"hyla/internal/buildinfo",
			"hyla/internal/claude",
			"hyla/internal/agenthooks",
			"hyla/internal/client",
			"hyla/internal/clilink",
			"hyla/internal/daemon",
			"hyla/internal/detach",
			"hyla/internal/detect",
			"hyla/internal/feishu",
			"hyla/internal/fileicons",
			"hyla/internal/git",
			"hyla/internal/pets",
			"hyla/internal/platform",
			"hyla/internal/plugins/builtins/magpie",
			"hyla/internal/plugins/daemonhost",
			"hyla/internal/plugins/manifest",
			"hyla/internal/plugins/market",
			"hyla/internal/plugins/rpc",
			"hyla/internal/pocket",
			"hyla/internal/profiling",
			"hyla/internal/netproxy",
			"hyla/internal/proto",
			"hyla/internal/remote",
			"hyla/internal/service",
			"hyla/internal/settings",
			"hyla/internal/shell",
			"hyla/internal/sync",
			"hyla/internal/ui/arenadialog",
			"hyla/internal/ui/changesview",
			"hyla/internal/ui/chat",
			"hyla/internal/ui/checkpointdialog",
			"hyla/internal/ui/handoffdialog",
			"hyla/internal/ui/confirm",
			"hyla/internal/ui/controls",
			"hyla/internal/ui/fuzzy",
			"hyla/internal/ui/k8sdialog",
			"hyla/internal/ui/info",
			"hyla/internal/ui/files",
			"hyla/internal/ui/mqdialog",
			"hyla/internal/ui/paints",
			"hyla/internal/ui/art",
			"hyla/internal/ui/layout",
			"hyla/internal/ui/panes",
			"hyla/internal/ui/petme",
			"hyla/internal/ui/quick",
			"hyla/internal/ui/root",
			"hyla/internal/ui/webpane",
			"hyla/internal/ui/findbar",
			"hyla/internal/ui/hosts",
			"hyla/internal/ui/picker",
			"hyla/internal/ui/palette",
			"hyla/internal/ui/glyph",
			"hyla/internal/ui/hostlink",
			"hyla/internal/ui/magpieview",
			"hyla/internal/ui/marks",
			"hyla/internal/ui/settings/draft",
			"hyla/internal/ui/settings/kit",
			"hyla/internal/ui/settings/search",
			"hyla/internal/ui/side",
			"hyla/internal/ui/sidebar",
			"hyla/internal/ui/sidebarview",
			"hyla/internal/ui/sshdialog",
			"hyla/internal/ui/style",
			"hyla/internal/ui/subagentsview",
			"hyla/internal/ui/syncedit",
			"hyla/internal/plugins/uihost",
			"hyla/internal/ui/theme",
			"hyla/internal/ui/worktree",
			"hyla/internal/ui/webicon",
			"hyla/internal/ui/wash",
			"hyla/internal/timeline",
			"hyla/internal/update",
			"hyla/internal/winrec",
		},
	},
	{
		// The hyla CLI, which drives hylad from a shell or an agent.
		Name: "cli",
		Package: []string{
			"hyla/internal/actions",
			"hyla/internal/adblock",
			"hyla/internal/app/browse",
			"hyla/internal/app/filepane",
			"hyla/internal/app/history",
			"hyla/internal/app/host",
			"hyla/internal/app/link",
			"hyla/internal/app/magpie",
			"hyla/internal/app/paste",
			"hyla/internal/app/quit",
			"hyla/internal/app/shell",
			"hyla/internal/app/sync",
			"hyla/internal/app/window",
			"hyla/internal/beacontower",
			"hyla/internal/build",
			"hyla/internal/buildinfo",
			"hyla/internal/claude",
			"hyla/internal/cli",
			"hyla/internal/agenthooks",
			"hyla/internal/client",
			"hyla/internal/clilink",
			"hyla/internal/daemon",
			"hyla/internal/detach",
			"hyla/internal/detect",
			"hyla/internal/feishu",
			"hyla/internal/fileicons",
			"hyla/internal/git",
			"hyla/internal/pets",
			"hyla/internal/platform",
			"hyla/internal/plugins/builtins/magpie",
			"hyla/internal/plugins/daemonhost",
			"hyla/internal/plugins/manifest",
			"hyla/internal/plugins/market",
			"hyla/internal/plugins/rpc",
			"hyla/internal/pocket",
			"hyla/internal/profiling",
			"hyla/internal/netproxy",
			"hyla/internal/proto",
			"hyla/internal/remote",
			"hyla/internal/service",
			"hyla/internal/settings",
			"hyla/internal/shell",
			"hyla/internal/sync",
			"hyla/internal/ui/arenadialog",
			"hyla/internal/ui/art",
			"hyla/internal/ui/changesview",
			"hyla/internal/ui/chat",
			"hyla/internal/ui/checkpointdialog",
			"hyla/internal/ui/handoffdialog",
			"hyla/internal/ui/confirm",
			"hyla/internal/ui/controls",
			"hyla/internal/ui/files",
			"hyla/internal/ui/findbar",
			"hyla/internal/ui/glyph",
			"hyla/internal/ui/hostlink",
			"hyla/internal/ui/hosts",
			"hyla/internal/ui/info",
			"hyla/internal/ui/k8sdialog",
			"hyla/internal/ui/layout",
			"hyla/internal/ui/magpieview",
			"hyla/internal/ui/marks",
			"hyla/internal/ui/menus",
			"hyla/internal/ui/mqdialog",
			"hyla/internal/ui/checkpointdialog",
			"hyla/internal/ui/handoffdialog",
			"hyla/internal/app/paneinfo",
			"hyla/internal/app/favicon",
			"hyla/internal/app/gitinfo",
			"hyla/internal/ui/paints",
			"hyla/internal/ui/palette",
			"hyla/internal/ui/panes",
			"hyla/internal/ui/petme",
			"hyla/internal/ui/picker",
			"hyla/internal/ui/quick",
			"hyla/internal/ui/root",
			"hyla/internal/ui/settings",
			"hyla/internal/ui/settings/draft",
			"hyla/internal/ui/settings/kit",
			"hyla/internal/ui/settings/search",
			"hyla/internal/ui/side",
			"hyla/internal/ui/sidebar",
			"hyla/internal/ui/sidebarview",
			"hyla/internal/ui/sshdialog",
			"hyla/internal/ui/style",
			"hyla/internal/ui/subagentsview",
			"hyla/internal/ui/syncedit",
			"hyla/internal/plugins/uihost",
			"hyla/internal/ui/theme",
			"hyla/internal/ui/tray",
			"hyla/internal/ui/wash",
			"hyla/internal/ui/webpane",
			"hyla/internal/ui/worktree",
			"hyla/internal/timeline",
			"hyla/internal/update",
			"hyla/internal/winrec",
		},
	},
}

// Module is the import path of Hyla's own code.
const Module = "hyla"

// Imported reports whether an import path is of this module.
func Imported(path string) bool {
	return path == Module || strings.HasPrefix(path, Module+"/")
}

// layerNames are the packages of internal/ and the layer each is of.
var layerNames = map[string]string{
	"hyla/internal/actions":                 "base",
	"hyla/internal/agenthooks":              "daemon",
	"hyla/internal/adblock":                 "base",
	"hyla/internal/beacontower":             "base",
	"hyla/internal/app/filepane":            "daemon",
	"hyla/internal/app/gitinfo":             "engine",
	"hyla/internal/app/browse":              "daemon",
	"hyla/internal/app/favicon":             "engine",
	"hyla/internal/app/history":             "ui",
	"hyla/internal/ui/settings":             "cli",
	"hyla/internal/app/host":                "daemon",
	"hyla/internal/app/link":                "ui",
	"hyla/internal/app/magpie":              "engine",
	"hyla/internal/app/paneinfo":            "daemon",
	"hyla/internal/app/paste":               "daemon",
	"hyla/internal/app/petspot":             "engine",
	"hyla/internal/app/quit":                "cli",
	"hyla/internal/app/sync":                "engine",
	"hyla/internal/app/window":              "cli",
	"hyla/internal/app/shell":               "ui",
	"hyla/internal/arch":                    "base",
	"hyla/internal/build":                   "base",
	"hyla/internal/buildinfo":               "base",
	"hyla/internal/claude":                  "base",
	"hyla/internal/cli":                     "cli",
	"hyla/internal/client":                  "daemon",
	"hyla/internal/clilink":                 "base",
	"hyla/internal/daemon":                  "daemon",
	"hyla/internal/detach":                  "base",
	"hyla/internal/detect":                  "base",
	"hyla/internal/feishu":                  "engine",
	"hyla/internal/fileicons":               "base",
	"hyla/internal/git":                     "base",
	"hyla/internal/pets":                    "engine",
	"hyla/internal/platform":                "base",
	"hyla/internal/plugins/builtins/magpie": "engine",
	"hyla/internal/plugins/daemonhost":      "engine",
	"hyla/internal/plugins/manifest":        "base",
	"hyla/internal/plugins/market":          "base",
	"hyla/internal/plugins/rpc":             "wire",
	"hyla/internal/plugins/uihost":          "ui",
	"hyla/internal/pocket":                  "daemon",
	"hyla/internal/profiling":               "base",
	"hyla/internal/netproxy":                "base",
	"hyla/internal/proto":                   "base",
	"hyla/internal/remote":                  "wire",
	"hyla/internal/service":                 "wire",
	"hyla/internal/settings":                "wire",
	"hyla/internal/shell":                   "base",
	"hyla/internal/sync":                    "engine",
	"hyla/internal/timeline":                "base",
	"hyla/internal/ui/arenadialog":          "ui",
	"hyla/internal/ui/changesview":          "ui",
	"hyla/internal/ui/chat":                 "ui",
	"hyla/internal/ui/checkpointdialog":     "ui",
	"hyla/internal/ui/handoffdialog":        "ui",
	"hyla/internal/ui/confirm":              "ui",
	"hyla/internal/ui/controls":             "ui",
	"hyla/internal/ui/fuzzy":                "ui",
	"hyla/internal/ui/mqdialog":             "ui",
	"hyla/internal/ui/paints":               "ui",
	"hyla/internal/ui/art":                  "ui",
	"hyla/internal/ui/layout":               "ui",
	"hyla/internal/ui/panes":                "ui",
	"hyla/internal/ui/syncedit":             "ui",
	"hyla/internal/ui/petme":                "ui",
	"hyla/internal/ui/quick":                "ui",
	"hyla/internal/ui/root":                 "ui",
	"hyla/internal/ui/webpane":              "ui",
	"hyla/internal/ui/findbar":              "ui",
	"hyla/internal/ui/hosts":                "ui",
	"hyla/internal/ui/settings/draft":       "ui",
	"hyla/internal/ui/picker":               "ui",
	"hyla/internal/ui/info":                 "ui",
	"hyla/internal/ui/k8sdialog":            "ui",
	"hyla/internal/ui/files":                "ui",
	"hyla/internal/ui/palette":              "ui",
	"hyla/internal/ui/settings/search":      "ui",
	"hyla/internal/ui/settings/kit":         "ui",
	"hyla/internal/ui/glyph":                "ui",
	"hyla/internal/ui/hostlink":             "ui",
	"hyla/internal/ui/magpieview":           "ui",
	"hyla/internal/ui/marks":                "ui",
	"hyla/internal/ui/menus":                "cli",
	"hyla/internal/ui/side":                 "ui",
	"hyla/internal/ui/sidebar":              "ui",
	"hyla/internal/ui/sidebarview":          "ui",
	"hyla/internal/ui/sshdialog":            "ui",
	"hyla/internal/ui/style":                "ui",
	"hyla/internal/ui/subagentsview":        "ui",
	"hyla/internal/ui/theme":                "ui",
	"hyla/internal/ui/tray":                 "cli",
	"hyla/internal/ui/wash":                 "ui",
	"hyla/internal/ui/webicon":              "ui",
	"hyla/internal/ui/worktree":             "ui",
	"hyla/internal/update":                  "base",
	"hyla/internal/winrec":                  "base",
}

// LayerOf finds the layer of a package of this module.
func LayerOf(pkg string) (Layer, bool) {
	if !Imported(pkg) {
		return Layer{}, false
	}
	// locales, and the like, are the root's: the app and the daemon
	// both read them, and neither is above the other for it.
	if pkg == Module || !strings.HasPrefix(pkg, Module+"/internal/") {
		return Layers[0], true
	}
	// The longest name that holds the package, as one may hold another:
	// "hyla/internal/cli" holds "hyla/internal/cli/agents".
	name := ""
	for p := range layerNames {
		if (pkg == p || strings.HasPrefix(pkg, p+"/")) && len(p) > len(name) {
			name = p
		}
	}
	for _, l := range Layers {
		if l.Name == layerNames[name] {
			return l, true
		}
	}
	// A package internal/ gains, before it is listed, is below every
	// layer, as locales is.
	return Layer{}, false
}

// Allows reports whether a package of layer may import path, which a
// star in its list matches as a prefix.
func (l Layer) Allows(path string) bool {
	for _, p := range l.Package {
		if p == "*" {
			return true
		}
		if strings.HasSuffix(p, "*") {
			if strings.HasPrefix(path, strings.TrimSuffix(p, "*")) {
				return true
			}
		} else if p == path {
			return true
		}
	}
	return false
}

// Check reports the imports of a package of this module that its layer
// does not allow, sorted. An import outside the module is never one: the
// rules are Hyla's own.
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
		// The root is a package of its own: an import of it is a cycle.
		if imp == Module {
			bad = append(bad, imp)
			continue
		}
		if !strings.HasPrefix(imp, Module+"/internal/") {
			continue // locales, and the like, which every layer reads
		}
		to, ok := LayerOf(imp)
		if !ok {
			continue // a package internal/ gains, before it is listed
		}
		if to.Name == from.Name {
			continue
		}
		if !from.Allows(imp) {
			bad = append(bad, imp)
		}
	}
	slices.Sort(bad)
	return bad
}
