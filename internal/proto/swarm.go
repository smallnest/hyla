package proto

// Swarm status, workspace, and reserved member constants.
const (
	SwarmStatusActive = "active"
	SwarmStatusDone   = "done"
	SwarmStatusClosed = "closed"

	SwarmWorkspaceInherit  = "inherit"
	SwarmWorkspaceWorktree = "worktree"

	SwarmMemberCoordinator = "coordinator"
)

// Swarm represents a multi-agent, multi-pane orchestration group led by a
// coordinator agent pane over a shared #seq message board.
type Swarm struct {
	ID               string         `json:"id"`
	Title            string         `json:"title,omitempty"`
	Goal             string         `json:"goal,omitempty"`
	Status           string         `json:"status"`
	SessionID        string         `json:"sessionId"`
	CoordinatorPane  string         `json:"coordinatorPane"`
	CoordinatorAgent string         `json:"coordinatorAgent,omitempty"`
	WorkDir          string         `json:"workDir,omitempty"`
	OverviewPane     string         `json:"overviewPane,omitempty"`
	OverviewFile     string         `json:"overviewFile,omitempty"`
	CreatedAt        int64          `json:"createdAt"`
	UpdatedAt        int64          `json:"updatedAt"`
	EndedAt          int64          `json:"endedAt,omitempty"`
	Seq              int64          `json:"seq"`
	Members          []SwarmMember  `json:"members"`
	Messages         []SwarmMessage `json:"messages,omitempty"`
	Stall            *SwarmStall    `json:"stall,omitempty"`
}

// SwarmMember describes one participant (coordinator or worker) in a swarm.
type SwarmMember struct {
	Name         string   `json:"name"`
	Role         string   `json:"role,omitempty"`
	Agent        string   `json:"agent,omitempty"`
	Model        string   `json:"model,omitempty"`
	PaneID       string   `json:"paneId,omitempty"`
	SessionID    string   `json:"sessionId,omitempty"`
	Workspace    string   `json:"workspace,omitempty"`
	WorkDir      string   `json:"workDir,omitempty"`
	Branch       string   `json:"branch,omitempty"`
	Worktree     string   `json:"worktree,omitempty"`
	WorktreeMain string   `json:"worktreeMain,omitempty"`
	WorktreeBase string   `json:"worktreeBase,omitempty"`
	Brief        string   `json:"brief,omitempty"`
	BriefFile    string   `json:"briefFile,omitempty"`
	Files        []string `json:"files,omitempty"`
	ClaimIDs     []string `json:"claimIds,omitempty"`
	Channels     []string `json:"channels,omitempty"`
	AddedBy      string   `json:"addedBy,omitempty"`
	ForkedFrom   string   `json:"forkedFrom,omitempty"`
	State        string   `json:"state"`
	ReadSeq      int64    `json:"readSeq,omitempty"`
	LastPostSeq  int64    `json:"lastPostSeq,omitempty"`
	LastPostAt   int64    `json:"lastPostAt,omitempty"`
	StartedAt    int64    `json:"startedAt,omitempty"`
	KilledAt     int64    `json:"killedAt,omitempty"`
}

// SwarmMessage is a single sequenced entry on a swarm's shared message board.
type SwarmMessage struct {
	Seq       int64    `json:"seq"`
	From      string   `json:"from"`
	FromRole  string   `json:"fromRole,omitempty"`
	FromAgent string   `json:"fromAgent,omitempty"`
	FromPane  string   `json:"fromPane,omitempty"`
	Channel   string   `json:"channel,omitempty"`
	Mentions  []string `json:"mentions,omitempty"`
	Body      string   `json:"body"`
	Kind      string   `json:"kind,omitempty"`
	At        int64    `json:"at"`
}

// SwarmStall diagnoses why an active swarm has stopped making progress.
type SwarmStall struct {
	Stalled     bool    `json:"stalled"`
	Kind        string  `json:"kind,omitempty"`
	Target      string  `json:"target,omitempty"`
	Reason      string  `json:"reason,omitempty"`
	PendingSeqs []int64 `json:"pendingSeqs,omitempty"`
}

// SwarmInitParams initializes a swarm anchored at the coordinator pane.
type SwarmInitParams struct {
	Session string `json:"session,omitempty"`
	Pane    string `json:"pane,omitempty"`
	Title   string `json:"title,omitempty"`
	Goal    string `json:"goal,omitempty"`
	Role    string `json:"role,omitempty"`
}

// SwarmAddParams spawns one or more worker agents in sibling panes.
type SwarmAddParams struct {
	Swarm     string   `json:"swarm,omitempty"`
	Session   string   `json:"session,omitempty"`
	Pane      string   `json:"pane,omitempty"`
	AddedBy   string   `json:"addedBy,omitempty"`
	Name      string   `json:"name"`
	Role      string   `json:"role,omitempty"`
	Agent     string   `json:"agent,omitempty"`
	Model     string   `json:"model,omitempty"`
	Brief     string   `json:"brief,omitempty"`
	Workspace string   `json:"workspace,omitempty"`
	Base      string   `json:"base,omitempty"`
	Fork      string   `json:"fork,omitempty"`
	Direction string   `json:"direction,omitempty"`
	Anchor    string   `json:"anchor,omitempty"`
	Files     []string `json:"files,omitempty"`
	Channels  []string `json:"channels,omitempty"`
	Count     int      `json:"count,omitempty"`
	Tasks     []string `json:"tasks,omitempty"`
	Command   []string `json:"command,omitempty"`
	Cols      int      `json:"cols,omitempty"`
	Rows      int      `json:"rows,omitempty"`
}

// SwarmAddResult returns the updated swarm and newly spawned workers/briefs.
type SwarmAddResult struct {
	Swarm    Swarm          `json:"swarm"`
	Added    []SwarmMember  `json:"added"`
	Messages []SwarmMessage `json:"messages,omitempty"`
}

// SwarmPostParams posts a message to a swarm's board.
type SwarmPostParams struct {
	Swarm   string `json:"swarm,omitempty"`
	Session string `json:"session,omitempty"`
	Pane    string `json:"pane,omitempty"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	Channel string `json:"channel,omitempty"`
	Body    string `json:"body"`
	Kind    string `json:"kind,omitempty"`
	Wake    bool   `json:"wake,omitempty"`
}

// SwarmPostResult returns the posted message and any woken worker names.
type SwarmPostResult struct {
	SwarmID string       `json:"swarmId"`
	Message SwarmMessage `json:"message"`
	Woken   []string     `json:"woken,omitempty"`
}

// SwarmBoardParams queries messages from a swarm's board.
type SwarmBoardParams struct {
	Swarm        string `json:"swarm,omitempty"`
	Session      string `json:"session,omitempty"`
	Pane         string `json:"pane,omitempty"`
	Member       string `json:"member,omitempty"`
	Since        int64  `json:"since,omitempty"`
	UnreadOnly   bool   `json:"unreadOnly,omitempty"`
	Channel      string `json:"channel,omitempty"`
	AllChannels  bool   `json:"allChannels,omitempty"`
	MentionsOnly bool   `json:"mentionsOnly,omitempty"`
	Peek         bool   `json:"peek,omitempty"`
	Limit        int    `json:"limit,omitempty"`
}

// SwarmBoardResult returns filtered board messages plus live roster and stall info.
type SwarmBoardResult struct {
	SwarmID  string         `json:"swarmId"`
	Title    string         `json:"title,omitempty"`
	Status   string         `json:"status"`
	HeadSeq  int64          `json:"headSeq"`
	Member   string         `json:"member,omitempty"`
	Messages []SwarmMessage `json:"messages,omitempty"`
	Members  []SwarmMember  `json:"members,omitempty"`
	Stall    *SwarmStall    `json:"stall,omitempty"`
}

// SwarmWaitParams blocks until matching board messages arrive or worker(s) leave working.
type SwarmWaitParams struct {
	Swarm        string `json:"swarm,omitempty"`
	Session      string `json:"session,omitempty"`
	Pane         string `json:"pane,omitempty"`
	Member       string `json:"member,omitempty"`
	Since        int64  `json:"since,omitempty"`
	Channel      string `json:"channel,omitempty"`
	MentionsOnly bool   `json:"mentionsOnly,omitempty"`
	Worker       string `json:"worker,omitempty"`
	WaitIdle     bool   `json:"waitIdle,omitempty"`
	TimeoutMs    int64  `json:"timeoutMs,omitempty"`
}

// SwarmWaitResult reports why swarm.wait returned and the latest board state.
type SwarmWaitResult struct {
	SwarmID  string         `json:"swarmId"`
	HeadSeq  int64          `json:"headSeq"`
	Reason   string         `json:"reason"`
	Messages []SwarmMessage `json:"messages,omitempty"`
	Members  []SwarmMember  `json:"members,omitempty"`
	Stall    *SwarmStall    `json:"stall,omitempty"`
	TimedOut bool           `json:"timedOut,omitempty"`
}

// SwarmStatusParams identifies a swarm for status queries.
type SwarmStatusParams struct {
	Swarm   string `json:"swarm,omitempty"`
	Session string `json:"session,omitempty"`
	Pane    string `json:"pane,omitempty"`
}

// SwarmListParams lists swarms for a session or across all sessions.
type SwarmListParams struct {
	All     bool   `json:"all,omitempty"`
	Session string `json:"session,omitempty"`
}

// SwarmTitleParams updates a swarm's title and/or goal.
type SwarmTitleParams struct {
	Swarm   string `json:"swarm,omitempty"`
	Session string `json:"session,omitempty"`
	Pane    string `json:"pane,omitempty"`
	Title   string `json:"title,omitempty"`
	Goal    string `json:"goal,omitempty"`
}

// SwarmKillParams kills one worker or all allowed workers in a swarm.
type SwarmKillParams struct {
	Swarm          string `json:"swarm,omitempty"`
	Session        string `json:"session,omitempty"`
	Pane           string `json:"pane,omitempty"`
	Caller         string `json:"caller,omitempty"`
	Target         string `json:"target"`
	RemoveWorktree bool   `json:"removeWorktree,omitempty"`
	Force          bool   `json:"force,omitempty"`
}

// SwarmKillResult returns the updated swarm and names of killed workers.
type SwarmKillResult struct {
	Swarm  Swarm    `json:"swarm"`
	Killed []string `json:"killed"`
}

// SwarmDoneParams marks a swarm complete and optionally closes worker panes.
type SwarmDoneParams struct {
	Swarm           string `json:"swarm,omitempty"`
	Session         string `json:"session,omitempty"`
	Pane            string `json:"pane,omitempty"`
	Summary         string `json:"summary,omitempty"`
	KeepPanes       bool   `json:"keepPanes,omitempty"`
	RemoveWorktrees bool   `json:"removeWorktrees,omitempty"`
	Force           bool   `json:"force,omitempty"`
}

// SwarmCloseParams closes a swarm and its worker/overview panes.
type SwarmCloseParams struct {
	Swarm           string `json:"swarm,omitempty"`
	Session         string `json:"session,omitempty"`
	Pane            string `json:"pane,omitempty"`
	RemoveWorktrees bool   `json:"removeWorktrees,omitempty"`
	Force           bool   `json:"force,omitempty"`
}

// SwarmOverviewParams renders a swarm's Markdown overview and optionally opens it in a pane.
type SwarmOverviewParams struct {
	Swarm    string `json:"swarm,omitempty"`
	Session  string `json:"session,omitempty"`
	Pane     string `json:"pane,omitempty"`
	OpenPane bool   `json:"openPane,omitempty"`
}

// SwarmOverviewResult returns the rendered overview Markdown, file path, and optional pane ID.
type SwarmOverviewResult struct {
	SwarmID   string `json:"swarmId"`
	Markdown  string `json:"markdown"`
	File      string `json:"file"`
	PaneID    string `json:"paneId,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
}
