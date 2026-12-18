package profile

// Source names a profile: a managed name, or a local file path.
type Source struct {
	Name string `json:"name,omitempty"`
	Path string `json:"path,omitempty"`
}

// SaveParams asks the daemon to capture the current state and save it as
// a managed profile (Name) or to a local file (Path).
type SaveParams struct {
	Source
	Overwrite bool `json:"overwrite,omitempty"`
}

// LoadParams asks the daemon to load and apply a profile.
type LoadParams struct {
	Source
}

// LoadResult is what a load applied.
type LoadResult struct {
	Name     string   `json:"name,omitempty"`
	Path     string   `json:"path,omitempty"`
	Projects int      `json:"projects"`
	Sessions int      `json:"sessions"`
	Panes    int      `json:"panes"`
	Warnings []string `json:"warnings,omitempty"`
	Previous bool     `json:"previous,omitempty"`
}

// ListResult is the managed profiles.
type ListResult struct {
	Profiles []Meta `json:"profiles"`
}

// ImportParams copies a local profile file into the managed directory.
type ImportParams struct {
	Path      string `json:"path"`
	Name      string `json:"name,omitempty"`
	Overwrite bool   `json:"overwrite,omitempty"`
}

// ExportParams writes a managed profile to a local file.
type ExportParams struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Overwrite bool   `json:"overwrite,omitempty"`
}

// RenameParams renames a managed profile.
type RenameParams struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// DeleteParams removes a managed profile.
type DeleteParams struct {
	Name string `json:"name"`
}

// InspectResult is the summary of a profile and whether a previous state
// restore point exists.
type InspectResult struct {
	Summary
	Running           int  `json:"running,omitempty"`
	PreviousAvailable bool `json:"previousAvailable,omitempty"`
}
