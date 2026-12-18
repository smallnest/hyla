// Package prefs holds what the app remembers between runs: its preferences,
// their JSON file and their validation. The sessions themselves are hylad's.
package prefs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"hyla/internal/appdir"
)

const (
	defaultSidebar = 268
	minSidebar     = 200
	maxSidebar     = 440
	defaultFont    = 13
)

// Remote is another machine the app reaches over its tcp:// or Tailcat
// listener.
type Remote struct {
	Name         string `json:"name"`
	Addr         string `json:"addr"`            // host:port, or tailcat://tc…
	Token        string `json:"token,omitempty"` // a tcp listener's password
	Port         string `json:"port,omitempty"`  // a tailcat listener's
	Disconnected bool   `json:"disconnected,omitempty"`
}

// Tailcat reports whether the machine is reached by a pair code.
func (r Remote) Tailcat() bool { return strings.HasPrefix(r.Addr, "tailcat://") }

// BeaconTower reports whether the machine is reached through a BeaconTower
// encrypted relay pair code.
func (r Remote) BeaconTower() bool { return strings.HasPrefix(r.Addr, "beacontower://") }

// SSHHost is a machine the sidebar's SSH project lists.
type SSHHost struct {
	Name    string `json:"name"`
	Addr    string `json:"addr"`
	Session string `json:"session,omitempty"`
}

// K8sPod is a pod the sidebar's K8s project lists.
type K8sPod struct {
	Name    string `json:"name"`
	Command string `json:"command"`
	Session string `json:"session,omitempty"`
}

// Prefs are what the app remembers between runs.
type Prefs struct {
	Selected       string            `json:"selected,omitempty"`
	SidebarWidth   float32           `json:"sidebarWidth,omitempty"`
	SidebarHidden  bool              `json:"sidebarHidden,omitempty"`
	Collapsed      map[string]bool   `json:"collapsed,omitempty"`
	HiddenProjects map[string]bool   `json:"hiddenProjects,omitempty"`
	HiddenOpen     bool              `json:"hiddenOpen,omitempty"`
	ProjectOrder   []string          `json:"projectOrder,omitempty"`
	SessionOrder   []string          `json:"sessionOrder,omitempty"`
	SidebarGroup   string            `json:"sidebarGroup,omitempty"`
	SidebarOrder   string            `json:"sidebarOrder,omitempty"`
	FontSize       float32           `json:"fontSize,omitempty"`
	Side           string            `json:"side,omitempty"`
	SideTab        string            `json:"sideTab,omitempty"`
	RightWidth     float32           `json:"rightWidth,omitempty"`
	SideWidth      float32           `json:"sideWidth,omitempty"`
	FileOpen       string            `json:"fileOpen,omitempty"`
	InfoFolded     map[string]bool   `json:"infoFolded,omitempty"`
	QuickSession   string            `json:"quickSession,omitempty"`
	QuickWidth     int               `json:"quickWidth,omitempty"`
	QuickHeight    int               `json:"quickHeight,omitempty"`
	RemoteHosts    []Remote          `json:"remoteHosts,omitempty"`
	SSHProject     string            `json:"sshProject,omitempty"`
	SSHHosts       []SSHHost         `json:"sshHostList,omitempty"`
	MovedSessions  map[string]string `json:"movedSessions,omitempty"`
	K8sProject     string            `json:"k8sProject,omitempty"`
	K8sPods        []K8sPod          `json:"k8sPodList,omitempty"`
}

// Path returns where the preferences file lives.
func Path() string { return filepath.Join(appdir.Dir(), "app.json") }

// Load reads the preferences file, returning normalized defaults when it is
// absent or unreadable.
func Load() Prefs {
	var p Prefs
	if b, err := os.ReadFile(Path()); err == nil {
		_ = json.Unmarshal(b, &p)
	}
	p.Normalize()
	return p
}

// Normalize fills defaults and clamps values to their valid ranges.
func (p *Prefs) Normalize() {
	if p.SidebarWidth == 0 {
		p.SidebarWidth = defaultSidebar
	}
	p.SidebarWidth = min(max(p.SidebarWidth, minSidebar), maxSidebar)
	if p.FontSize == 0 {
		p.FontSize = defaultFont
	}
	if p.Collapsed == nil {
		p.Collapsed = map[string]bool{}
	}
	if p.HiddenProjects == nil {
		p.HiddenProjects = map[string]bool{}
	}
}

// Save writes the preferences atomically to Path.
func (p *Prefs) Save() error {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(Path()), 0o700); err != nil {
		return err
	}
	tmp := Path() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, Path())
}

// Validate reports values of p outside the ranges and shapes Hyla keeps.
func Validate(p Prefs) []string {
	var out []string
	if p.SidebarWidth != 0 && (p.SidebarWidth < minSidebar || p.SidebarWidth > maxSidebar) {
		out = append(out, "sidebarWidth out of range")
	}
	if p.FontSize < 0 || p.FontSize > 72 {
		out = append(out, "fontSize out of range")
	}
	if p.RightWidth < 0 || p.SideWidth < 0 || p.QuickWidth < 0 || p.QuickHeight < 0 {
		out = append(out, "panel size out of range")
	}
	return out
}
