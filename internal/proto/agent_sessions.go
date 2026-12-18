package proto

// The sessions pane: the sessions of the coding agent running in a pane,
// as the agent keeps them (sessions.get), and the switch of that pane's
// agent to one of them (sessions.switch).

// AgentSessionsParams asks for a pane's coding agent's sessions
// (sessions.get). Pane names the pane running the agent; Session is its
// Hyla session, which gives the pane again when that one closed.
type AgentSessionsParams struct {
	Session string `json:"session,omitempty"`
	Pane    string `json:"pane,omitempty"`
}

// AgentSessionInfo is one session of a coding agent: its ID, title, the
// directory it ran in and when it last changed (unix ms).
type AgentSessionInfo struct {
	ID      string `json:"id"`
	Title   string `json:"title,omitempty"`
	Dir     string `json:"dir,omitempty"`
	Updated int64  `json:"updated"`
}

// AgentSessions is a pane's coding agent's sessions, newest first. Current
// is the session the agent runs now; Note says why there are none to show.
type AgentSessions struct {
	Session  string             `json:"session,omitempty"`
	Pane     string             `json:"pane,omitempty"`
	Agent    string             `json:"agent,omitempty"`
	Current  string             `json:"current,omitempty"`
	Sessions []AgentSessionInfo `json:"sessions,omitempty"`
	Note     string             `json:"note,omitempty"`
	Read     int64              `json:"read"`
}

// SwitchAgentSessionParams asks a pane's coding agent to switch to the
// session ID names (sessions.switch). Pane names the pane running the
// agent; Session is its Hyla session, which gives the pane again when
// that one closed.
type SwitchAgentSessionParams struct {
	Session string `json:"session,omitempty"`
	Pane    string `json:"pane,omitempty"`
	ID      string `json:"id"`
}
