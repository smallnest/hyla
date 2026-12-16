// Package proto is the wire protocol between hylad, the daemon that owns
// every session's pseudo-terminal, and its clients: the app and the hyla
// CLI.
//
// A client connects to the daemon's Unix socket and sends one JSON line,
// a Hello. A control connection then exchanges JSON lines: requests,
// their responses, and, once subscribed, events. An attach connection
// streams one session's terminal as binary frames (see frame.go).
package proto

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Version changes whenever the protocol changes in a way the other side
// can't ignore: a client refuses a daemon of another version, which it
// offers to restart. A new optional field, which the other side leaves
// out or skips, doesn't change it.
const Version = 4

// Hello opens a connection.
type Hello struct {
	Kind    string `json:"kind"` // "control" or "attach"
	Version int    `json:"version"`
	// Env is the environment of the app that connects, which its hylad
	// runs the agents it starts without a terminal in: the app starts
	// from launchd, as on macOS, with the system's PATH and none of the
	// account's variables, as its login shell's profile sets them.
	Env []string `json:"env,omitempty"`
	// Attach only.
	Session string `json:"session,omitempty"`
	Cols    int    `json:"cols,omitempty"`
	Rows    int    `json:"rows,omitempty"`
	// Who connects, which `hyla __bridge` adds to the Hello of a remote
	// client's stream, for `hyla clients`: the SSH client's address, how it
	// came (ssh, wsl), and what the client said it is (MuxHello.Client).
	Peer   string `json:"peer,omitempty"`
	Via    string `json:"via,omitempty"`
	Client string `json:"client,omitempty"`
}

// Welcome answers a Hello.
type Welcome struct {
	Version int   `json:"version"`
	PID     int   `json:"pid"`
	Started int64 `json:"started"` // unix ms
	// App is the version of Hyla that hylad runs (App.Version): after an
	// update it is the version before, until hylad restarts.
	App string `json:"app,omitempty"`
	// Build fingerprints the code hylad runs (build.Daemon): an update
	// that leaves it as it was needs no restart. An earlier hylad, or the
	// server build's, tells none.
	Build string `json:"build,omitempty"`
	Error string `json:"error,omitempty"`
	// Attach only: the size of the snapshot that follows.
	Cols int `json:"cols,omitempty"`
	Rows int `json:"rows,omitempty"`
	// Capabilities lists optional extensions supported by hylad while keeping
	// Version at 4 (e.g. CapPluginsV1).
	Capabilities []string `json:"capabilities,omitempty"`
}

// CapPluginsV1 advertises plugin host RPCs (plugin.list, plugin.call, etc.)
// and custom plugin panes in Welcome.Capabilities.
const CapPluginsV1 = "plugins.v1"

// Request is a call on a control connection.
type Request struct {
	ID     int64  `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params,omitempty"`
}

// Message is what the daemon writes on a control connection: a response
// (ID set) or an event (Event set).
type Message struct {
	ID     int64  `json:"id,omitempty"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`

	Event string `json:"event,omitempty"` // "state", "select", "action", "notice", "browser"
	State *State `json:"state,omitempty"`
	// Select asks the app to show a session ("hyla focus").
	Select string `json:"select,omitempty"`
	// Action asks the app to run one of its actions ("hyla do"), with
	// Args, when the user allows Remote Control.
	Action string            `json:"action,omitempty"`
	Args   map[string]string `json:"args,omitempty"`
	// Notice is a program's desktop notification, to show as it is.
	Notice *Notice `json:"notice,omitempty"`
	// Browser asks the app to do something on a browser pane's page
	// ("hyla browser"), which it answers with browser.answer.
	Browser *BrowserRequest `json:"browser,omitempty"`
	// Plugin carries daemon-to-app plugin events ("plugin.ui.invalidate",
	// "plugin.webview.emit", "plugin.event") while preserving proto.Version 4.
	Plugin     string            `json:"plugin,omitempty"`
	Topic      string            `json:"topic,omitempty"`
	PluginArgs map[string]string `json:"pluginArgs,omitempty"`
	PluginData json.RawMessage   `json:"pluginData,omitempty"`
}

// Notice is a desktop notification a program in a session sent.
type Notice struct {
	Session string `json:"session"`
	// Pane is the pane whose program sent it.
	Pane  string `json:"pane,omitempty"`
	Title string `json:"title,omitempty"`
	Body  string `json:"body"`
}

// Status is what a session is doing, as the sidebar shows it.
type Status string

const (
	// Idle: at a prompt, or a program waiting quietly.
	Idle Status = "idle"
	// Working: a program is busy, as an agent thinking or a build.
	Working Status = "working"
	// Waiting: a program needs the user: it asked a question, rang the
	// bell or posted a notification.
	Waiting Status = "waiting"
	// Failed: a program reported it failed and stopped (OSC 7501 error),
	// until the user looks or types.
	Failed Status = "error"
	// Exited: the session's shell ended.
	Exited Status = "exited"
)

// TurnEdges tells the turn an agent's status crossed between prev and
// next: it starts as the agent goes to working from rest, and ends as it
// stops working. A turn that waits for the user, and goes on as they
// answer, is one turn.
func TurnEdges(prev, next Status) (started, ended bool) {
	switch {
	case next == Working && (prev == Idle || prev == Failed):
		return true, false
	case prev == Working && (next == Idle || next == Failed):
		return false, true
	}
	return false, false
}

// Record is a program's report of its status, as OSC 7501 (program
// status) sends it: one per id, the root's id "".
type Record struct {
	ID    string `json:"id,omitempty"`
	State string `json:"state"`          // idle, working, done, blocked, error
	Kind  string `json:"kind,omitempty"` // blocked: permission, question, auth
	// Progress is 0–100, or -1 when unknown.
	Progress int    `json:"progress"`
	App      string `json:"app,omitempty"`
	Title    string `json:"title,omitempty"`
	Msg      string `json:"msg,omitempty"`
	Updated  int64  `json:"updated"`
}

// State is everything the daemon knows, which it sends whole on every
// change: there are tens of sessions, not thousands.
type State struct {
	Projects []Project `json:"projects"`
	Sessions []Session `json:"sessions"`
	// Viewed is the session a client shows in a focused window.
	Viewed  string `json:"viewed,omitempty"`
	Started int64  `json:"started"` // unix ms, the daemon's start
	// Conversations counts the changes to the conversations hylad
	// remembers that show in the sidebar, for the app to ask for them
	// anew (the conversations method) rather than have them in every
	// state.
	Conversations uint64 `json:"conversations,omitempty"`
	// Ended are the agent sessions that ended, for the sidebar to offer
	// to resume (hyla fork).
	Ended []EndedSession `json:"ended,omitempty"`
}

// FeishuProjectName names the project a Feishu chat's sessions go in, while
// no one has renamed it: the sidebar says it in the reader's language.
const FeishuProjectName = "Feishu"

// Project groups sessions, usually those of one repository.
type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Dir  string `json:"dir,omitempty"`
	// Default marks the project Hyla opens on: the home folder's, always
	// first in the sidebar.
	Default bool `json:"default,omitempty"`
	// Feishu marks the project a Feishu chat's sessions go in, which the
	// sidebar names in the reader's language, as it names the default one.
	Feishu bool `json:"feishu,omitempty"`
}

// Pane is a terminal the daemon keeps running: a shell in a
// pseudo-terminal, one of a session's; or, with a URL, a browser, which
// the app shows and the daemon only keeps the place and page of; or, with
// a File, a file, which the app shows and the daemon only keeps the path
// of; or, with a Timeline, the timeline of another pane's coding agent,
// which the app shows.
type Pane struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"` // set by the program (OSC 0/2), or the page
	// URL is the page a browser pane shows, as the app last told: set,
	// the pane runs no shell.
	URL string `json:"url,omitempty"`
	// File is the path a file pane shows: set, the pane runs no shell.
	File string `json:"file,omitempty"`
	// Timeline is the pane a timeline pane shows the agent's turns of:
	// set, the pane runs no shell. Subagents shows the session's
	// subagents, which runs no shell either.
	Timeline  string `json:"timeline,omitempty"`
	Subagents bool   `json:"subagents,omitempty"`
	Hongguo   bool   `json:"hongguo,omitempty"`
	// Plugin names the plugin that owns a custom plugin pane, with
	// PluginView naming its slot/view and PluginArgs its open parameters.
	Plugin      string            `json:"plugin,omitempty"`
	PluginView  string            `json:"pluginView,omitempty"`
	PluginArgs  map[string]string `json:"pluginArgs,omitempty"`
	PluginTitle string            `json:"pluginTitle,omitempty"`
	Dir         string            `json:"dir,omitempty"` // the shell's working directory
	Command     []string          `json:"command,omitempty"`
	// Process is the foreground program, "" while the shell is.
	Process string `json:"process,omitempty"`
	// ProcessDir is the foreground program's working directory, as a
	// worktree a coding agent went into, while it is not the shell's.
	ProcessDir string `json:"processDir,omitempty"`
	// Agent names the coding agent running in the foreground, when known.
	Agent string `json:"agent,omitempty"`
	// AgentSessionID is the conversation that the agent runs in the pane,
	// as its hook told hylad: "" when it has none.
	AgentSessionID string `json:"agentSessionId,omitempty"`
	// Runtime names the interpreter of a foreground script, as "node",
	// when Process is the script's name.
	Runtime string `json:"runtime,omitempty"`
	// Shell is the name of the pane's shell, as "fish".
	Shell string `json:"shell,omitempty"`
	// Background is a pane that runs a session's commands instead of a
	// terminal, as the one a chat drives does: it draws its conversation
	// where a terminal would be.
	Background bool `json:"background,omitempty"`

	Status Status `json:"status"`
	// Unread: something happened that the user has not seen: the work
	// ended, the program asked something, or the shell exited.
	Unread bool `json:"unread,omitempty"`
	// Message is the last notification's text, while Waiting, or what a
	// program reported with its status.
	Message string `json:"message,omitempty"`
	// Kind is what a program waits for (OSC 7501): permission, question
	// or auth.
	Kind string `json:"kind,omitempty"`
	// Progress is a program's progress, 0–100, or -1 when unknown.
	Progress int `json:"progress"`
	// Records are the status reports of the programs (OSC 7501), when
	// they sent some, by id.
	Records []Record `json:"records,omitempty"`
	// Since is when the status last changed (unix ms).
	Since int64 `json:"since"`
	// Activity is when the program last wrote (unix ms).
	Activity int64 `json:"activity"`
	Created  int64 `json:"created"`
	ExitCode int   `json:"exitCode,omitempty"`
	// CommandExit is the exit status of the command the pane started
	// with, once it ended and the pane went on with its shell.
	CommandExit *int `json:"commandExit,omitempty"`
	// AgentSession is the coding agent's own session, as its hook told
	// (hyla hook), while the agent runs: what a restore resumes.
	AgentSession *AgentSession `json:"agentSession,omitempty"`
	// FeishuAnswer is the legacy JSON field for AnswerDir; new channels also
	// populate AnswerDir and ChannelAnswerDir prefers AnswerDir when set.
	FeishuAnswer string `json:"feishuAnswer,omitempty"`
	AnswerDir    string `json:"answerDir,omitempty"`
	// Restored: the daemon restarted (as after a reboot) and this pane's
	// shell was started again in its directory, under its old scrollback.
	Restored bool `json:"restored,omitempty"`
	Cols     int  `json:"cols"`
	Rows     int  `json:"rows"`
	PID      int  `json:"pid,omitempty"`
	// Git is the git worktree the pane works in (WorkDir), nil for none,
	// or while the configuration's git-status is off.
	Git *GitInfo `json:"git,omitempty"`
	// Turn is where the pane's agent last started working: a snapshot of
	// its worktree, which its changes since are of.
	Turn *Turn `json:"turn,omitempty"`
}

// GitInfo is a git worktree's branch and changes, as hylad last found
// them. hylad replaces it whole, never changing one it sent.
type GitInfo struct {
	Root     string `json:"root"`             // the worktree's top level
	Branch   string `json:"branch,omitempty"` // "" when detached
	Head     string `json:"head,omitempty"`   // the commit, "" before the first
	Upstream string `json:"upstream,omitempty"`
	Ahead    int    `json:"ahead,omitempty"`
	Behind   int    `json:"behind,omitempty"`
	// Default is the repository's default branch: origin's HEAD, else
	// main or master.
	Default string `json:"default,omitempty"`
	// Files changed since HEAD, untracked ones too, and the lines they
	// add and remove.
	Files   int `json:"files,omitempty"`
	Added   int `json:"added,omitempty"`
	Removed int `json:"removed,omitempty"`
	// State is an operation in progress: merge, rebase, cherry-pick or
	// revert.
	State string `json:"state,omitempty"`
}

// Turn is a snapshot of a worktree, as an agent's turn started from it.
type Turn struct {
	Tree string `json:"tree"` // the tree's id
	Root string `json:"root"` // the worktree's
	At   int64  `json:"at"`   // unix ms
}

// AgentSession is a coding agent's session: Claude Code's, Codex's, or
// Antigravity's (`agy`), by its id.
type AgentSession struct {
	Agent string `json:"agent"` // "claude", "codex", "pi", "opencode" or "agy"
	ID    string `json:"id"`
}

var agentSessionIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// ValidAgentSessionID reports whether id is safe and well-formed for an agent
// session CLI argument.
func ValidAgentSessionID(id string) bool {
	return agentSessionIDRe.MatchString(id)
}

// CanForkAgent reports whether agent supports forking an active session into a
// new split pane.
func CanForkAgent(agent string) bool {
	switch agent {
	case "claude", "codex", "pi", "opencode", "agy", "antigravity":
		return true
	}
	if meta, ok := AgentProvider(agent); ok && len(meta.ForkArgv) > 0 {
		return true
	}
	// procAgent recognizes any installed agent, but only these branch a
	// session without the agent's own hook telling its ID.
	switch agent {
	case "gemini", "qwen":
		return true
	}
	return false
}

// CanForkSession reports whether the pane is running a live coding agent
// session that supports forking.
func (p *Pane) CanForkSession() bool {
	if p == nil || p.Shown() || p.Status == Exited || p.AgentSession == nil {
		return false
	}
	return CanForkAgent(p.AgentSession.Agent) && ValidAgentSessionID(p.AgentSession.ID)
}

// Conversation is a coding agent's conversation that ran in one of
// hylad's panes, as hylad remembers it after the pane is gone, to resume
// (hyla history, hyla resume).
type Conversation struct {
	Agent string `json:"agent"` // as AgentSession's
	ID    string `json:"id"`
	Dir   string `json:"dir,omitempty"` // where the agent worked
	// Project is the project of the session it ran in, Name that
	// session's name, the user's or an agent's, and Title what the
	// agent titled the conversation.
	Project string `json:"project,omitempty"`
	Name    string `json:"name,omitempty"`
	Title   string `json:"title,omitempty"`
	Started int64  `json:"started"` // unix ms
	Updated int64  `json:"updated"` // when it last ran
	// Session and Pane run it now; "" when none does.
	Session string `json:"session,omitempty"`
	Pane    string `json:"pane,omitempty"`
	// Archived: the user moved it to the sidebar's Archived, until it
	// runs again.
	Archived bool `json:"archived,omitempty"`
}

// Label is what to call a conversation: its session's name, else its
// title, else its directory's name.
func (c *Conversation) Label() string {
	switch {
	case c.Name != "":
		return c.Name
	case c.Title != "":
		return c.Title
	case c.Dir != "":
		return DirName(c.Dir)
	}
	return c.Agent
}

// EndedSession is a coding agent's session that ran in one of hylad's
// panes, as hylad remembers it after the pane is gone.
type EndedSession struct {
	AgentSession
	Dir      string `json:"dir"`
	Name     string `json:"name,omitempty"`
	Titled   bool   `json:"titled,omitempty"`
	EndedAt  int64  `json:"endedAt"`
	Archived bool   `json:"archived,omitempty"`
}

// AgentNames are the coding agents' names as they show them.
var AgentNames = map[string]string{"claude": "Claude Code", "codex": "Codex", "pi": "Pi", "opencode": "OpenCode", "agy": "Antigravity", "antigravity": "Antigravity"}

// AgentMeta describes a plugin-contributed coding agent.
type AgentMeta struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	PluginID   string   `json:"pluginId,omitempty"`
	Timeline   bool     `json:"timeline,omitempty"`
	Subagents  bool     `json:"subagents,omitempty"`
	Chat       bool     `json:"chat,omitempty"`
	ResumeArgv []string `json:"resumeArgv,omitempty"`
	ForkArgv   []string `json:"forkArgv,omitempty"`
	Processes  []string `json:"processes,omitempty"`
}

var (
	agentRegMu       sync.RWMutex
	pluginAgentsByID = make(map[string]AgentMeta)
)

// SetPluginAgents replaces all agent definitions registered by pluginID.
func SetPluginAgents(pluginID string, metas []AgentMeta) {
	if pluginID == "" {
		return
	}
	agentRegMu.Lock()
	defer agentRegMu.Unlock()
	for id, m := range pluginAgentsByID {
		if m.PluginID == pluginID {
			delete(pluginAgentsByID, id)
		}
	}
	for _, m := range metas {
		if m.ID == "" {
			continue
		}
		m.PluginID = pluginID
		if m.Name == "" {
			m.Name = m.ID
		}
		pluginAgentsByID[m.ID] = m
	}
}

// RemovePluginAgents unregisters all agent definitions owned by pluginID.
func RemovePluginAgents(pluginID string) {
	agentRegMu.Lock()
	defer agentRegMu.Unlock()
	for id, m := range pluginAgentsByID {
		if m.PluginID == pluginID {
			delete(pluginAgentsByID, id)
		}
	}
}

// ClearPluginAgents removes all plugin-contributed agent definitions.
func ClearPluginAgents() {
	agentRegMu.Lock()
	clear(pluginAgentsByID)
	agentRegMu.Unlock()
}

// AgentDisplayName returns the human-readable name for a built-in or plugin agent.
func AgentDisplayName(agent string) string {
	if agent == "" {
		return ""
	}
	agentRegMu.RLock()
	if m, ok := pluginAgentsByID[agent]; ok && m.Name != "" {
		agentRegMu.RUnlock()
		return m.Name
	}
	agentRegMu.RUnlock()
	if n, ok := AgentNames[agent]; ok {
		return n
	}
	return agent
}

// AgentProvider returns the plugin metadata for agent if registered by a plugin.
func AgentProvider(agent string) (AgentMeta, bool) {
	if agent == "" {
		return AgentMeta{}, false
	}
	agentRegMu.RLock()
	m, ok := pluginAgentsByID[agent]
	agentRegMu.RUnlock()
	return m, ok
}

// AllAgentNames returns a snapshot map of built-in and plugin agent display names.
func AllAgentNames() map[string]string {
	out := make(map[string]string, len(AgentNames))
	for k, v := range AgentNames {
		out[k] = v
	}
	agentRegMu.RLock()
	for k, m := range pluginAgentsByID {
		if _, builtin := out[k]; !builtin || m.Name != "" {
			out[k] = m.Name
		}
	}
	agentRegMu.RUnlock()
	return out
}

// MatchPluginAgentProcess checks whether process/arg basename proc matches any
// plugin-registered agent ID or Processes list.
func MatchPluginAgentProcess(proc string) string {
	if proc == "" {
		return ""
	}
	low := strings.ToLower(proc)
	agentRegMu.RLock()
	defer agentRegMu.RUnlock()
	if _, ok := pluginAgentsByID[low]; ok {
		return low
	}
	for id, m := range pluginAgentsByID {
		for _, p := range m.Processes {
			pl := strings.ToLower(p)
			if pl == "" {
				continue
			}
			if low == pl || strings.HasPrefix(low, pl+"-") {
				return id
			}
		}
	}
	return ""
}

// Session is a row of the sidebar: one task, with its terminals, its
// panes, side by side. Its Pane fields are those of its lead pane, the
// one that most needs the user (see Lead), so that a session reads as one.
type Session struct {
	Pane
	ID      string `json:"id"` // the session's, not the lead pane's
	Project string `json:"project"`
	Name    string `json:"name,omitempty"` // set by the user, or an agent
	// AgentNamed tells a Name an agent gave, for its conversation: the
	// next conversation in the session's first pane names it anew.
	AgentNamed bool `json:"agentNamed,omitempty"`
	// Panes are the session's terminals; Layout arranges them, nil for
	// the first alone.
	Panes  []Pane  `json:"panes"`
	Layout *Layout `json:"layout,omitempty"`
	// Lead is the pane the session's status comes from; Focus the pane
	// the user was in last; Zoomed the pane that fills the session, or "".
	Lead   string `json:"lead,omitempty"`
	Focus  string `json:"focus,omitempty"`
	Zoomed string `json:"zoomed,omitempty"`
	// Worktree is the linked git worktree hyla made for the session to
	// work in, nil for none.
	Worktree *Worktree `json:"worktree,omitempty"`
}

// FeishuMessage is a message as Feishu has it (feishu.message): a bot's
// answer after a response, or a prompt, as an event's message is.
type FeishuMessage struct {
	MessageId   *string `json:"message_id,omitempty"`
	RootId      *string `json:"root_id,omitempty"`
	ParentId    *string `json:"parent_id,omitempty"`
	CreateTime  *string `json:"create_time,omitempty"`
	UpdateTime  *string `json:"update_time,omitempty"`
	ChatId      *string `json:"chat_id,omitempty"`
	ThreadId    *string `json:"thread_id,omitempty"`
	ChatType    *string `json:"chat_type,omitempty"`
	MessageType *string `json:"message_type,omitempty"`
	Content     *string `json:"content,omitempty"`
	UserAgent   *string `json:"user_agent,omitempty"`
}

// FeishuKeep is a turn's response for a host of a shared app to answer
// (feishu.keep): the event it answers, the chat it came to, and the
// response.
type FeishuKeep struct {
	Event string `json:"event"`
	Chat  string `json:"chat,omitempty"`
	Text  string `json:"text"`
}

// FeishuKept is what a chat's host asked hylad to keep (feishu.kept).
type FeishuKept struct {
	Turns []FeishuTurn `json:"turns"`
}

// FeishuTurn is a turn's response: the event it answers, in the chat it
// came to.
type FeishuTurn struct {
	Event string `json:"event"`
	Chat  string `json:"chat,omitempty"`
	Text  string `json:"text"`
}

// FeishuTake is an event a host of a shared app asks for (feishu.take):
// the event, and the host, "" for the hosts' answer.
type FeishuTake struct {
	Event string `json:"event"`
	Host  string `json:"host,omitempty"`
}

// FeishuTaken is the host that took an event (feishu.take).
type FeishuTaken struct {
	Host string `json:"host"`
}

// FeishuFeed is a chat's conversation with a session, as that session's
// pane's agent keeps it, for a chat window (feishu.feed).
type FeishuFeed struct {
	ID           string       `json:"id"` // the session's
	Chat         string       `json:"chat,omitempty"`
	Name         string       `json:"name,omitempty"`
	Pane         string       `json:"pane,omitempty"`
	Agent        string       `json:"agent,omitempty"`
	Conversation string       `json:"conversation,omitempty"`
	Status       string       `json:"status,omitempty"`
	Message      string       `json:"message,omitempty"`
	Host         string       `json:"host,omitempty"`
	Lines        []FeishuLine `json:"lines"`
	// Evidence is the pane's answer file, which a chat's driver gives
	// the pane: its answer is the last turn's, which the conversation
	// may not hold yet.
	Evidence string `json:"evidence,omitempty"`
}

// FeishuEnv is a host's environment, which the app sends its hylad as
// the bot connects: the agents the bot runs without a terminal need the
// app's variables, as a launchd job starts it without the account's.
type FeishuEnv struct {
	Host string   `json:"host"`
	Env  []string `json:"env"`
}

// FeishuLine is a line of a chat window's conversation.
type FeishuLine struct {
	At     string `json:"at,omitempty"` // RFC 3339
	Kind   string `json:"kind"`         // "user", "agent", "tool", "think" or "note"
	Text   string `json:"text"`
	Answer bool   `json:"answer,omitempty"` // the turn's answer, which the chat got
	// Title is a tool's name, or what it ran; Detail its arguments or
	// its output, which a chat window shows on a line of its own.
	Title  string `json:"title,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// FeishuChat is a chat the bot is in, and the session it turns go to
// (feishu.chats).
type FeishuChat struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Type    string `json:"type,omitempty"` // "p2p" or "group"
	Session string `json:"session,omitempty"`
	Turns   int    `json:"turns,omitempty"`
	Last    string `json:"last,omitempty"` // RFC 3339
}

// FeishuChats are the chats the bot is in (feishu.chats), and the host
// that answers them.
type FeishuChats struct {
	Host  string       `json:"host,omitempty"`
	Chats []FeishuChat `json:"chats"`
}

// FeishuFeedParams asks a chat window for the conversation of a session's
// pane (feishu.feed), and of a chat, "" for none.
type FeishuFeedParams struct {
	Session string `json:"session"`
	Chat    string `json:"chat,omitempty"`
}

// FeishuSend is a chat window's prompt (feishu.send): the chat it goes
// to, as the user's message, and its text.
type FeishuSend struct {
	Chat string `json:"chat"`
	Text string `json:"text"`
}

// FeishuSent is the message a chat window's prompt became (feishu.send).
type FeishuSent struct {
	Message string `json:"message"`
}

// FeishuState is hylad's connection to its Feishu app (feishu.status).
type FeishuState struct {
	Configured bool   `json:"configured"` // feishu-app names an app
	Secret     bool   `json:"secret"`     // the App Secret is kept
	Connected  bool   `json:"connected"`  // the bot's connection runs
	App        string `json:"app,omitempty"`
	Error      string `json:"error,omitempty"`
}

// Worktree is a linked git worktree hyla made for a session: Path checks
// out Branch, which started from Base, in the repository whose main
// checkout is Main.
type Worktree struct {
	Path   string `json:"path"`
	Branch string `json:"branch"`
	Base   string `json:"base,omitempty"`
	Main   string `json:"main"`
}

// Losses writes what removing the worktree would lose, in English, as
// "3 files changed"; "" for nothing. Its branch stays unless merged, and
// keeps its commits.
func (wc *WorktreeCheck) Losses() string {
	switch {
	case wc.Files == 1:
		return "1 file changed"
	case wc.Files > 1:
		return fmt.Sprintf("%d files changed", wc.Files)
	}
	return ""
}

// PaneByID returns a pane of the session, or nil.
func (s *Session) PaneByID(id string) *Pane {
	for i := range s.Panes {
		if s.Panes[i].ID == id {
			return &s.Panes[i]
		}
	}
	return nil
}

// TimelineShown is the pane a timeline pane shows: the pane it names, or,
// once that one closed, the session's own pane; nil when it has none.
func (s *Session) TimelineShown(p *Pane) *Pane {
	if q := s.PaneByID(p.Timeline); q != nil && !q.TimelinePane() && !q.SubagentsPane() && !q.HongguoPane() {
		return q
	}
	for i := range s.Panes {
		if q := &s.Panes[i]; !q.TimelinePane() && !q.SubagentsPane() && !q.HongguoPane() {
			return q
		}
	}
	return nil
}

// FocusPane returns the pane the user was in last, else the first.
func (s *Session) FocusPane() *Pane {
	if p := s.PaneByID(s.Focus); p != nil {
		return p
	}
	if len(s.Panes) > 0 {
		return &s.Panes[0]
	}
	return nil
}

// urgency orders statuses by how much they need the user.
func urgency(p *Pane) int {
	switch {
	case p.Status == Waiting:
		return 5
	case p.Status == Failed:
		return 4
	case p.Status == Exited && p.Unread:
		return 3
	case p.Unread:
		return 2
	case p.Status == Working:
		return 1
	}
	return 0
}

// Lead returns the pane a session's status comes from: the one that most
// needs the user, the focused one among equals.
func Lead(panes []Pane, focus string) int {
	best := -1
	for i := range panes {
		if best < 0 || urgency(&panes[i]) > urgency(&panes[best]) ||
			urgency(&panes[i]) == urgency(&panes[best]) && panes[i].ID == focus {
			best = i
		}
	}
	return best
}

// PaneName is the name to show for a pane: the title a program in the
// foreground set, else the program, else the shell, else its directory's
// name.
func (p *Pane) PaneName() string {
	if p.FilePane() {
		return DirName(p.File)
	}
	if p.TimelinePane() {
		// The agent's name, where the pane it shows runs one, is the app's
		// to say; this is the name of a timeline of a shell's.
		return "timeline"
	}
	if p.SubagentsPane() {
		return "subagents"
	}
	if p.HongguoPane() {
		return "hongguo"
	}
	if p.PluginPane() {
		if t := strings.TrimSpace(p.PluginTitle); t != "" {
			return t
		}
		if t := strings.TrimSpace(p.Title); t != "" {
			return t
		}
		if p.PluginView != "" {
			return p.PluginView
		}
		return p.Plugin
	}
	if p.Browser() {
		if t := strings.TrimSpace(p.Title); t != "" {
			return t
		}
		if p.URL == BlankURL {
			return "browser"
		}
		return URLHost(p.URL)
	}
	if p.Process != "" {
		if t := CleanTitle(p.Title); t != "" && !looksLikePath(t) {
			return t
		}
		return p.Process
	}
	if p.Shell != "" {
		return p.Shell
	}
	if p.Dir != "" {
		if p.Dir == Home() {
			return "~"
		}
		return DirName(p.Dir)
	}
	return "shell"
}

// Browser reports whether the pane is a browser's, not a terminal's.
func (p *Pane) Browser() bool { return p.URL != "" }

// FilePane reports whether the pane shows a file, not a terminal.
func (p *Pane) FilePane() bool { return p.File != "" }

// TimelinePane reports whether the pane shows a timeline, not a terminal.
func (p *Pane) TimelinePane() bool { return p.Timeline != "" }

// SubagentsPane reports whether the pane shows the session's subagents, not
// a terminal.
func (p *Pane) SubagentsPane() bool { return p.Subagents }

// HongguoPane reports whether the pane shows Hongguo short dramas, not a
// terminal.
func (p *Pane) HongguoPane() bool { return p.Hongguo }

// PluginPane reports whether the pane shows a custom plugin view, not a terminal.
func (p *Pane) PluginPane() bool { return p.Plugin != "" }

// ChannelAnswerDir returns the active answer handoff directory for the pane.
func (p *Pane) ChannelAnswerDir() string {
	if p.AnswerDir != "" {
		return p.AnswerDir
	}
	return p.FeishuAnswer
}

// Shown reports whether the pane shows what the app draws rather than a
// program's cells: a browser's page, a file, a timeline, the subagents, Hongguo dramas, or a plugin view.
func (p *Pane) Shown() bool {
	return p.Browser() || p.FilePane() || p.TimelinePane() || p.SubagentsPane() || p.HongguoPane() || p.PluginPane()
}

// WorkDir is where the pane works: the foreground program's directory,
// else the shell's.
func (p *Pane) WorkDir() string {
	if p.ProcessDir != "" {
		return p.ProcessDir
	}
	return p.Dir
}

// StartsTimeline tells whether the agent's name is one the timeline reads
// the records of: Claude Code's, Codex's, DeepSeek Harness's, OpenCode's,
// Antigravity's (`agy`), or a registered plugin agent with timeline capability.
func StartsTimeline(agent string) bool {
	switch agent {
	case "claude", "codex", "dsh", "opencode", "agy", "antigravity":
		return true
	}
	agentRegMu.RLock()
	m, ok := pluginAgentsByID[agent]
	agentRegMu.RUnlock()
	return ok && m.Timeline
}

// What names a session the user or an agent didn't (settings'
// session-name).
const (
	// NameFocused: the program in the pane the user is in, else the
	// lead's: a shell alone names nothing its directory doesn't.
	NameFocused = "focused"
	NameLead    = "lead"   // the program in the pane that most needs the user
	NameFolder  = "folder" // the first pane's directory, whatever runs
)

// DisplayName is the name to show for a session: the user's or an agent's,
// else the title a program in the foreground set, else its directory's
// name; from, one of the Name constants, picks the pane it comes from.
func (s *Session) DisplayName(from string) string {
	if s.Name != "" {
		return s.Name
	}
	p := &s.Pane
	switch from {
	case NameFolder:
		if len(s.Panes) > 0 {
			p = &s.Panes[0]
		}
		p = &Pane{Dir: p.Dir}
	case NameLead:
	default:
		if f := s.FocusPane(); f != nil && f.Process != "" {
			p = f
		}
	}
	if p.Process != "" {
		if t := CleanTitle(p.Title); t != "" && !looksLikePath(t) {
			return t
		}
		if p.Agent != "" {
			return p.Agent
		}
	}
	// A session of browsers alone goes by its page: beside a terminal,
	// a browser names it no more than a shell does.
	if p.Shown() && !s.hasTerminal() {
		return p.PaneName()
	}
	if p.Dir != "" {
		if p.Dir == Home() {
			return "~"
		}
		return DirName(p.Dir)
	}
	return "shell"
}

func (s *Session) hasTerminal() bool {
	for i := range s.Panes {
		if !s.Panes[i].Shown() {
			return true
		}
	}
	return false
}

// CleanTitle strips the status glyphs agents put before their titles:
// spinners (braille, stars) and bullets.
func CleanTitle(t string) string {
	t = strings.TrimSpace(t)
	for {
		r, size := firstRune(t)
		if size == 0 || !isTitleGlyph(r) {
			break
		}
		t = strings.TrimSpace(t[size:])
	}
	return t
}

// TitleBusy reports whether a title shows a spinner, as agents' titles do
// while they work: a braille pattern, or a spinner's star.
func TitleBusy(t string) bool {
	r, _ := firstRune(strings.TrimSpace(t))
	return r > 0x2800 && r <= 0x28FF || strings.ContainsRune("◐◓◑◒", r)
}

func firstRune(s string) (rune, int) {
	return utf8.DecodeRuneInString(s)
}

func isTitleGlyph(r rune) bool {
	switch {
	case r >= 0x2800 && r <= 0x28FF: // braille spinners
		return true
	case r >= 0x2700 && r <= 0x27BF: // dingbats: ✳ ✶ ✻ ✽ ✓ ✗
		return true
	case r >= 0x25A0 && r <= 0x25FF: // geometric shapes: ◇ ◆ ● ◐
		return true
	case r >= 0x2600 && r <= 0x26FF: // misc symbols: ⚡ ☐
		return true
	case strings.ContainsRune("·•*✦✧⏺⏵>»", r):
		return true
	}
	return false
}

// DirName is a directory's last element, whichever system's it is: the
// app shows a Windows host's C:\src\hyla as hyla on a Mac, where
// filepath.Base doesn't split at a backslash.
func DirName(dir string) string {
	t := strings.TrimRight(dir, `/\`)
	if i := strings.LastIndexAny(t, `/\`); i >= 0 && i < len(t)-1 && !strings.HasSuffix(t, ":") {
		return t[i+1:]
	}
	if t != "" && !strings.HasSuffix(t, ":") {
		return t
	}
	return dir
}

// ProgramTitle is a pane title a program set, or "" for one that is
// only a path.
func ProgramTitle(t string) string {
	if t = CleanTitle(t); !looksLikePath(t) {
		return t
	}
	return ""
}

func looksLikePath(t string) bool {
	return strings.HasPrefix(t, "/") || strings.HasPrefix(t, "~") || strings.Contains(t, "@") && strings.Contains(t, ":") ||
		windowsPath(t) || consoleTitle(t)
}

// windowsPath tells a path of a drive: C:\Users.
func windowsPath(t string) bool {
	return len(t) > 2 && t[1] == ':' && (t[2] == '\\' || t[2] == '/')
}

// consoleTitle tells the title Windows gives a console, its program's
// path, after "Administrator: " in the user's language when it is
// elevated, and before " - ping" while cmd.exe runs a command:
// "管理员: C:\Program Files\PowerShell\7\pwsh.exe".
func consoleTitle(t string) bool {
	i := strings.Index(t, `:\`)
	if i < 1 || !windowsPath(t[i-1:]) {
		return false
	}
	if prefix := strings.TrimSpace(t[:i-1]); prefix != "" && !strings.HasSuffix(prefix, ":") {
		return false
	}
	exe, _, _ := strings.Cut(t[i-1:], " - ")
	return strings.HasSuffix(strings.ToLower(exe), ".exe")
}

// ShortDir writes a directory with ~ for the home directory.
func ShortDir(dir string) string {
	home := Home()
	if home != "" && Within(dir, home) {
		return "~" + dir[len(home):]
	}
	return dir
}

// Within reports whether path is dir or in it. Windows' paths are of any
// case.
func Within(path, dir string) bool {
	if len(path) < len(dir) || dir == "" {
		return false
	}
	head := path[:len(dir)]
	if runtime.GOOS == "windows" {
		if !strings.EqualFold(head, dir) {
			return false
		}
	} else if head != dir {
		return false
	}
	rest := path[len(dir):]
	return rest == "" || os.IsPathSeparator(rest[0]) || os.IsPathSeparator(dir[len(dir)-1])
}

// Home returns the user's home directory.
func Home() string {
	h, _ := os.UserHomeDir()
	return h
}

var isDevFn func() bool

// SetDevFunc configures how IsDev and Name detect development builds.
// Entrypoints built with mygo register mygo.IsDev so internal/proto
// stays free of GUI framework dependencies.
func SetDevFunc(fn func() bool) { isDevFn = fn }

// IsDev reports whether the process runs as a development build.
func IsDev() bool {
	if isDevFn != nil {
		return isDevFn()
	}
	return os.Getenv("MYGO_ENV") != "production"
}

// Name names hyla's directories: "hyla", or "hyla-dev" for a development
// build, so that it runs a daemon, sessions and settings of its own beside
// the installed Hyla.
func Name() string {
	if IsDev() {
		return "hyla-dev"
	}
	return "hyla"
}

// Dir returns hyla's directory: $HYLA_HOME, else
// ~/Library/Application Support/hyla (~/.config/hyla on Linux,
// %AppData%\hyla on Windows), of Name. The app, the daemon and the CLI of
// a build share it, and nothing else of a machine it runs on.
func Dir() string {
	if d := os.Getenv("HYLA_HOME"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = filepath.Join(Home(), ".config")
	}
	return filepath.Join(base, Name())
}

// SocketPath returns the daemon's socket: $HYLA_SOCKET, else hylad.sock in
// Dir.
func SocketPath() string {
	if s := os.Getenv("HYLA_SOCKET"); s != "" {
		return s
	}
	p := filepath.Join(Dir(), "hylad.sock")
	if len(p) > 100 {
		// Past what a Unix socket's address holds (104 bytes on macOS):
		// a short path of the user's, named after the directory.
		h := fnv.New32a()
		h.Write([]byte(Dir()))
		if runtime.GOOS == "windows" {
			// Its temporary directory is the user's.
			return filepath.Join(os.TempDir(), fmt.Sprintf("hyla-%08x.sock", h.Sum32()))
		}
		p = fmt.Sprintf("/tmp/hyla-%d-%08x.sock", os.Getuid(), h.Sum32())
	}
	return p
}

// Ago writes how long ago a time was, as the sidebar shows it: "now",
// "4m", "2h", "3d".
func Ago(ms int64, now time.Time) string {
	if ms == 0 {
		return ""
	}
	d := now.Sub(time.UnixMilli(ms))
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return itoa(int(d/time.Minute)) + "m"
	case d < 24*time.Hour:
		return itoa(int(d/time.Hour)) + "h"
	case d < 7*24*time.Hour:
		return itoa(int(d/(24*time.Hour))) + "d"
	}
	return itoa(int(d/(7*24*time.Hour))) + "w"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// Params of the control methods.
// MaxOutput is the largest output a background command's call gives.
const MaxOutput = 256 << 10

type (
	CreateParams struct {
		// Split, a session or a pane, makes a pane beside that pane (the
		// session's focused one) instead of a session; Direction is
		// where: right (the default), down, left or up, and Ratio the
		// share of the new pane, 0.5 when zero.
		Split     string  `json:"split,omitempty"`
		Direction string  `json:"direction,omitempty"`
		Ratio     float64 `json:"ratio,omitempty"`

		Project string   `json:"project,omitempty"` // id or name; "" the first
		Name    string   `json:"name,omitempty"`
		Dir     string   `json:"dir,omitempty"` // "" the project's, else home
		Command []string `json:"command,omitempty"`
		Env     []string `json:"env,omitempty"`
		// URL makes a browser pane showing it, instead of a shell; File
		// a file pane, showing the path; Timeline a timeline pane,
		// showing the agent's turns of the pane it names; Subagents a
		// pane showing the session's subagents.
		URL         string            `json:"url,omitempty"`
		File        string            `json:"file,omitempty"`
		Timeline    string            `json:"timeline,omitempty"`
		Subagents   bool              `json:"subagents,omitempty"`
		Hongguo     bool              `json:"hongguo,omitempty"`
		Plugin      string            `json:"plugin,omitempty"`
		PluginView  string            `json:"pluginView,omitempty"`
		PluginArgs  map[string]string `json:"pluginArgs,omitempty"`
		PluginTitle string            `json:"pluginTitle,omitempty"`
		After       string            `json:"after,omitempty"` // put it after this session
		Cols        int               `json:"cols,omitempty"`
		Rows        int               `json:"rows,omitempty"`
		Worktree    string            `json:"worktree,omitempty"`
		Base        string            `json:"base,omitempty"`
	}
	// BackgroundParams are a background command's: the id it is known by,
	// as a chat's, and Out, the file its output goes to; the session is
	// the ID.
	BackgroundParams struct {
		ID      string   `json:"id"`
		Out     string   `json:"out"`
		Command []string `json:"command"`
		Dir     string   `json:"dir,omitempty"`
		// Env is "KEY=value", added to the daemon's for the command: a
		// client's, which a launchd job's may not have.
		Env []string `json:"env,omitempty"`
	}
	// AnswerParams give a pane the directory of its agent's answer files,
	// which the agent's Stop hook writes each turn's answer to, while a
	// Feishu chat drives it; its ID is the pane.
	AnswerParams struct {
		Pane string `json:"pane"`
		Dir  string `json:"dir"`
	}
	// OutputParams are a background command's output since From bytes.
	OutputParams struct {
		ID   string `json:"id"`
		From int64  `json:"from,omitempty"`
	}
	// Output is the output from From, which grew by more than it holds,
	// and whether the command ended, and with what.
	Output struct {
		Text   string `json:"text"`
		From   int64  `json:"from"`
		Ended  bool   `json:"ended,omitempty"`
		Error  string `json:"error,omitempty"`
		Exited int    `json:"exited,omitempty"`
	}
	// SessionParams are a session's ID.
	SessionParams struct {
		ID string `json:"id"`
	}
	IDParams struct {
		ID string `json:"id"`
	}
	// CloseParams closes a session; RemoveWorktree removes the worktree
	// hyla made for it too, unless another session works in it, and
	// unless changes it would lose (WorktreeCheck.Files) need Force.
	CloseParams struct {
		ID             string `json:"id"`
		RemoveWorktree bool   `json:"removeWorktree,omitempty"`
		Force          bool   `json:"force,omitempty"`
	}
	// WorktreeCheck is what removing a session's worktree would lose:
	// Files changed, untracked ones too, and Unpushed commits on neither
	// its base nor a remote. Merged: its base has its branch, which goes
	// with it. Shared: another session works in it, which keeps it.
	WorktreeCheck struct {
		Worktree
		Files    int  `json:"files"`
		Unpushed int  `json:"unpushed"`
		Merged   bool `json:"merged"`
		Shared   bool `json:"shared"`
	}
	RenameParams struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		// By is the pane the rename comes from, when one does: a name
		// from a pane running an agent is the agent's.
		By string `json:"by,omitempty"`
	}
	MoveParams struct {
		ID      string `json:"id"`
		Project string `json:"project,omitempty"`
		Index   int    `json:"index"` // within the project; -1 last
	}
	SendParams struct {
		ID   string `json:"id"`
		Data string `json:"data"`
	}
	ReadParams struct {
		ID         string `json:"id"`
		Scrollback bool   `json:"scrollback,omitempty"`
		Lines      int    `json:"lines,omitempty"`
	}
	ViewParams struct {
		ID string `json:"id"` // "" when no window shows a session
	}
	DoParams struct {
		Action string            `json:"action"`
		Args   map[string]string `json:"args,omitempty"`
	}
	FocusParams struct {
		Session string `json:"session"`
		Pane    string `json:"pane"`
	}
	// ForkParams forks a pane's coding agent session into a new split pane (pane.fork).
	ForkParams struct {
		Pane      string `json:"pane"`
		Direction string `json:"direction,omitempty"` // right (default), down, left, up
		Cols      int    `json:"cols,omitempty"`
		Rows      int    `json:"rows,omitempty"`
	}
	LayoutParams struct {
		Session string  `json:"session"`
		Layout  *Layout `json:"layout"`
	}
	// PageParams tell the page a browser pane shows, as the app's user
	// went to it (pane.page).
	PageParams struct {
		ID    string `json:"id"`
		URL   string `json:"url"`
		Title string `json:"title,omitempty"`
	}
	// BrowserParams ask a browser pane's page to do something (browser),
	// which the app showing it does.
	BrowserParams struct {
		ID string `json:"id"`
		// Op is what to do: open, back, forward, reload, text, html,
		// snapshot, click, type, wait, eval, screenshot or cookies.
		Op       string `json:"op"`
		Selector string `json:"selector,omitempty"`
		// Ref names the element a snapshot gave a ref, in place of a
		// selector.
		Ref string `json:"ref,omitempty"`
		// Text is the URL to open, the text to type or wait for, the
		// script to evaluate, or what to do with cookies: save or load.
		Text  string `json:"text,omitempty"`
		Enter bool   `json:"enter,omitempty"` // press Enter after typing
		// Domain keeps the cookies saved to those of a domain and its
		// subdomains.
		Domain string `json:"domain,omitempty"`
		// Cookies are the cookies to load.
		Cookies []Cookie `json:"cookies,omitempty"`
		// Timeout is how long to wait for the element, or the page to
		// load, in ms: 0 for the app's default.
		Timeout int64 `json:"timeout,omitempty"`
	}
	// BrowserRequest is a browser call as hylad hands it to the app: Req
	// is what the app answers it by, and Pane the browser pane's id.
	BrowserRequest struct {
		Req  int64  `json:"req"`
		Pane string `json:"pane"`
		BrowserParams
	}
	// BrowserResult is what the page answered: text for text, html,
	// snapshot and eval, an image for screenshot, the cookies saved.
	BrowserResult struct {
		Text    string   `json:"text,omitempty"`
		PNG     []byte   `json:"png,omitempty"`
		Cookies []Cookie `json:"cookies,omitempty"`
	}
	// Cookie is a cookie of the browser panes' pages, in the shape of
	// Playwright's storage state.
	Cookie struct {
		Name  string `json:"name"`
		Value string `json:"value"`
		// Domain is the host the cookie goes to, or with a leading dot,
		// the domain whose subdomains get it too.
		Domain string `json:"domain"`
		Path   string `json:"path"`
		// Expires is when the cookie expires, in Unix seconds: -1 for one
		// that lasts until the app quits.
		Expires  float64 `json:"expires"`
		HTTPOnly bool    `json:"httpOnly"`
		Secure   bool    `json:"secure"`
		SameSite string  `json:"sameSite"` // Strict, Lax or None
	}
	// BrowserAnswer answers a BrowserRequest (browser.answer): a result,
	// or why there is none.
	BrowserAnswer struct {
		Req    int64          `json:"req"`
		Result *BrowserResult `json:"result,omitempty"`
		Error  string         `json:"error,omitempty"`
	}
	NotifyParams struct {
		ID    string `json:"id"`
		Title string `json:"title,omitempty"`
		Body  string `json:"body,omitempty"`
	}
	WaitParams struct {
		ID string `json:"id"`
		// Status waits for one of these; empty waits for the session to
		// stop working: idle, waiting or exited.
		Status []Status `json:"status,omitempty"`
		// Exit waits instead for the command the pane started with to
		// end (CommandExit), or for its shell to.
		Exit    bool  `json:"exit,omitempty"`
		Timeout int64 `json:"timeout,omitempty"` // ms; 0 waits as long as it takes
	}
	// ReportParams carry a program's status report to pane ID, as the
	// body of an OSC 7501 after "7501;": hyla report sends it so when it
	// has no terminal to write it to, as under an agent's shell tool.
	ReportParams struct {
		ID     string `json:"id"`
		Report string `json:"report"`
	}
	// AgentSessionParams tell a pane's agent's session (hyla hook).
	// The pane is the one whose shell runs PID, the hook's process, else
	// the one that can only be the agent's: an agent's service that panes
	// share, as Codex's app server, runs hooks under none. An empty
	// Session asks which session the pane is told of.
	AgentSessionParams struct {
		PID     int    `json:"pid"`
		Agent   string `json:"agent"`
		Session string `json:"session"`
		Dir     string `json:"dir,omitempty"` // the agent's, to tell its pane by
	}
	// ConversationParams names a conversation (Conversation), to resume
	// in a session after After, of Cols and Rows, to forget, or to
	// archive or not, as Archived.
	ConversationParams struct {
		Agent    string `json:"agent"`
		ID       string `json:"id"`
		After    string `json:"after,omitempty"`
		Cols     int    `json:"cols,omitempty"`
		Rows     int    `json:"rows,omitempty"`
		Archived bool   `json:"archived,omitempty"`
	}
	// FSHomeResult is a host's home directory.
	FSHomeResult struct {
		Path string `json:"path"`
	}
	// ProcessesParams asks for the processes in a pane's terminal, under
	// the shell of PID.
	ProcessesParams struct {
		PID int `json:"pid"`
	}
	// PaneDirParams asks where a pane's program runs, for files that the
	// user drops on it: the shell's directory, and that of the program in
	// the foreground, as an agent that went into a worktree.
	PaneDirParams struct {
		Pane string `json:"pane"`
	}
	PaneDir struct {
		Dir   string `json:"dir"`
		Shell string `json:"shell,omitempty"` // Dir, the shell's
	}
	// PasteTextParams writes text into a pane's program, as a paste does:
	// the paths of the files that the user dropped on the pane, from dir,
	// the directory they go in.
	PasteTextParams struct {
		Pane string `json:"pane"`
		Text string `json:"text"`
		Dir  string `json:"dir,omitempty"`
	}
	// AgentSessionResult is the pane told of, and its session; Away: the
	// agent runs under none of hyla's shells, and so do its commands.
	AgentSessionResult struct {
		Pane    string `json:"pane"`
		Session string `json:"session"`
		Away    bool   `json:"away,omitempty"`
	}
	ProjectParams struct {
		ID   string `json:"id,omitempty"`
		Name string `json:"name,omitempty"`
		Dir  string `json:"dir,omitempty"`
		// Feishu makes the project the one a Feishu chat's sessions go in,
		// which the sidebar names in the reader's language.
		Feishu bool `json:"feishu,omitempty"`
	}
	MoveProjectParams struct {
		ID    string `json:"id"`
		Index int    `json:"index"`
	}
	ReadResult struct {
		Text string `json:"text"`
	}

	// GitParams ask about a pane's worktree, since a base: "turn" (its
	// Turn), "head" or "branch" (where HEAD left the default branch).
	// Path and OldPath name a file, slash-separated from the worktree's
	// root, the file of a rename was OldPath in the base.
	GitParams struct {
		Pane    string `json:"pane"`
		Base    string `json:"base"`
		Path    string `json:"path,omitempty"`
		OldPath string `json:"oldPath,omitempty"`
		// Known is the hash of the file's text the client has (GitText),
		// which git.file then sends again only when it changed.
		Known string `json:"known,omitempty"`
	}
	// GitChanges are the files changed since a base.
	GitChanges struct {
		Root string `json:"root"`
		// BaseName is what the base is to show: "HEAD", or the default
		// branch's name for "branch"; "" for a turn.
		BaseName string    `json:"baseName,omitempty"`
		Files    []GitFile `json:"files"`
	}
	GitFile struct {
		Path    string `json:"path"`
		OldPath string `json:"oldPath,omitempty"`
		// Status is added, modified, deleted, renamed, or type (a file
		// that became a link, or one that stopped being one).
		Status  string `json:"status"`
		Added   int    `json:"added,omitempty"`
		Removed int    `json:"removed,omitempty"`
		Binary  bool   `json:"binary,omitempty"`
	}
	// GitText is a file's text in the base and now. Same: as Known, so
	// nothing else is sent.
	GitText struct {
		Old    string `json:"old,omitempty"`
		New    string `json:"new,omitempty"`
		Hash   string `json:"hash"`
		Same   bool   `json:"same,omitempty"`
		Binary bool   `json:"binary,omitempty"`
		Large  bool   `json:"large,omitempty"`
		Patch  string `json:"patch,omitempty"`
	}
	// GitWriteParams write a file of a pane's worktree back as it was in
	// part (git.revert): Text, when its content still hashes to Hash.
	GitWriteParams struct {
		Pane string `json:"pane"`
		Base string `json:"base"`
		Path string `json:"path"`
		Hash string `json:"hash"`
		Text string `json:"text"`
	}
)

// Process is a program in a pane's terminal, as hylad lists it.
type Process struct {
	PID  int `json:"pid"`
	PPID int `json:"ppid,omitempty"`
	// Name is the program's, as ps names it, or the coding agent it runs.
	Name string `json:"name"`
	// CPU is its share of a core just now, in percent.
	CPU float64 `json:"cpu,omitempty"`
	// Age is how long it ran, as ps tells it: "62h17m", or "51s".
	Age string `json:"age,omitempty"`
	// Ports are the ports it listens on.
	Ports []int `json:"ports,omitempty"`
}

// AnswerPair is a command's output file, and the file beside it for what
// the command asks its runner: a permission of Claude Code's, a line of
// its own stream, which leaves the output file's text the turn's.
func AnswerPair(out string) (main, asks string, err error) {
	if out == "" {
		return "", "", errors.New("no output file")
	}
	return out, out + ".asks", nil
}

// InputParams write Text to a command's input, which a session runs in
// the background: its permission's answer, as JSON.
type InputParams struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// ArenaContestant tracks one coding agent participating in an Arena race.
type ArenaContestant struct {
	Agent           string `json:"agent"`
	SessionID       string `json:"sessionId"`
	PaneID          string `json:"paneId,omitempty"`
	Branch          string `json:"branch"`
	Worktree        string `json:"worktree"`
	Status          Status `json:"status,omitempty"`
	Files           int    `json:"files,omitempty"`
	Added           int    `json:"added,omitempty"`
	Removed         int    `json:"removed,omitempty"`
	Commits         int    `json:"commits,omitempty"`
	CheckStatus     string `json:"checkStatus,omitempty"` // "", "passed", "failed"
	CheckExitCode   int    `json:"checkExitCode,omitempty"`
	CheckDurationMs int64  `json:"checkDurationMs,omitempty"`
	CheckOutput     string `json:"checkOutput,omitempty"`
	StartedAt       int64  `json:"startedAt"`
}

// Arena is a multi-agent race comparing heterogeneous coding agents on the
// same prompt in isolated worktrees.
type Arena struct {
	ID          string            `json:"id"`
	Name        string            `json:"name,omitempty"`
	Prompt      string            `json:"prompt"`
	Repo        string            `json:"repo"`
	Base        string            `json:"base"`
	TestCmd     string            `json:"testCmd,omitempty"`
	Status      string            `json:"status"` // "running", "picked", "closed"
	Winner      string            `json:"winner,omitempty"`
	CreatedAt   int64             `json:"createdAt"`
	Contestants []ArenaContestant `json:"contestants"`
}

type (
	ArenaStartParams struct {
		Prompt  string   `json:"prompt"`
		Agents  []string `json:"agents,omitempty"`
		Dir     string   `json:"dir,omitempty"`
		Base    string   `json:"base,omitempty"`
		TestCmd string   `json:"testCmd,omitempty"`
		Name    string   `json:"name,omitempty"`
	}
	ArenaStatusParams struct {
		ID string `json:"id"`
	}
	ArenaTestParams struct {
		ID  string `json:"id"`
		Cmd string `json:"cmd,omitempty"`
	}
	ArenaPickParams struct {
		ID         string `json:"id"`
		Winner     string `json:"winner"`
		KeepOthers bool   `json:"keepOthers,omitempty"`
		NoMerge    bool   `json:"noMerge,omitempty"`
	}
	ArenaCloseParams struct {
		ID    string `json:"id"`
		Force bool   `json:"force,omitempty"`
	}

	CrossReviewParams struct {
		Pane      string `json:"pane"`
		Reviewer  string `json:"reviewer,omitempty"`
		Scope     string `json:"scope,omitempty"`     // "working" (default), "turn", "branch"
		Direction string `json:"direction,omitempty"` // "right" (default), "down"
		Cols      int    `json:"cols,omitempty"`
		Rows      int    `json:"rows,omitempty"`
	}
	CrossReviewResult struct {
		Session  Session `json:"session"`
		Reviewer string  `json:"reviewer"`
		PaneID   string  `json:"paneId"`
	}

	BrowserFlowStep struct {
		Op       string `json:"op"`
		Selector string `json:"selector,omitempty"`
		Text     string `json:"text,omitempty"`
		Enter    bool   `json:"enter,omitempty"`
		Timeout  int64  `json:"timeout,omitempty"`
	}
	BrowserFlow struct {
		Name      string            `json:"name"`
		URL       string            `json:"url,omitempty"`
		CreatedAt int64             `json:"createdAt"`
		Steps     []BrowserFlowStep `json:"steps"`
	}
	BrowserRecordParams struct {
		Pane string `json:"pane"`
		Name string `json:"name,omitempty"`
		Out  string `json:"out,omitempty"`
	}
	BrowserRecordStatus struct {
		Pane      string `json:"pane"`
		Recording bool   `json:"recording"`
		Name      string `json:"name,omitempty"`
		Steps     int    `json:"steps,omitempty"`
		SavedPath string `json:"savedPath,omitempty"`
	}
	BrowserReplayParams struct {
		Pane           string `json:"pane"`
		FlowPath       string `json:"flowPath"`
		OutDir         string `json:"outDir,omitempty"`
		UpdateBaseline bool   `json:"updateBaseline,omitempty"`
		FeishuChat     string `json:"feishuChat,omitempty"`
	}
	BrowserStepResult struct {
		Index             int     `json:"index"`
		Op                string  `json:"op"`
		OK                bool    `json:"ok"`
		DurationMs        int64   `json:"durationMs"`
		Error             string  `json:"error,omitempty"`
		Screenshot        string  `json:"screenshot,omitempty"`
		BaselineDiffRatio float64 `json:"baselineDiffRatio,omitempty"`
	}
	BrowserReplayResult struct {
		FlowName          string              `json:"flowName"`
		Passed            bool                `json:"passed"`
		DurationMs        int64               `json:"durationMs"`
		Steps             []BrowserStepResult `json:"steps"`
		Screenshot        string              `json:"screenshot,omitempty"`
		BaselineDiffRatio float64             `json:"baselineDiffRatio,omitempty"`
		FeishuNotified    bool                `json:"feishuNotified,omitempty"`
	}

	AntiCheatFinding struct {
		Kind    string `json:"kind"` // "deleted_test", "test_skip", "config_tamper"
		File    string `json:"file"`
		Line    int    `json:"line,omitempty"`
		Snippet string `json:"snippet,omitempty"`
		Reason  string `json:"reason"`
	}
	MergeLane struct {
		ID            string             `json:"id"`
		Repo          string             `json:"repo"`
		Branch        string             `json:"branch"`
		Base          string             `json:"base"`
		SessionID     string             `json:"sessionId,omitempty"`
		PaneID        string             `json:"paneId,omitempty"`
		Worktree      string             `json:"worktree,omitempty"`
		CheckCmd      string             `json:"checkCmd,omitempty"`
		FlowPath      string             `json:"flowPath,omitempty"`
		Status        string             `json:"status"` // "queued", "running", "landed", "bounced", "needs_review", "rejected"
		Bounces       int                `json:"bounces,omitempty"`
		GuardApproved bool               `json:"guardApproved,omitempty"`
		Findings      []AntiCheatFinding `json:"findings,omitempty"`
		LastError     string             `json:"lastError,omitempty"`
		Screenshot    string             `json:"screenshot,omitempty"`
		CreatedAt     int64              `json:"createdAt"`
		UpdatedAt     int64              `json:"updatedAt"`
	}
	MergeQueueAddParams struct {
		Target   string `json:"target,omitempty"` // session or pane ID/name
		Repo     string `json:"repo,omitempty"`
		Branch   string `json:"branch,omitempty"`
		Base     string `json:"base,omitempty"`
		CheckCmd string `json:"checkCmd,omitempty"`
		FlowPath string `json:"flowPath,omitempty"`
	}
	MergeQueueListParams struct {
		Repo string `json:"repo,omitempty"`
	}
	MergeQueueRunParams struct {
		Repo        string `json:"repo,omitempty"`
		Train       int    `json:"train,omitempty"`
		MaxBounces  int    `json:"maxBounces,omitempty"`
		CheckCmd    string `json:"checkCmd,omitempty"`
		Cleanup     bool   `json:"cleanup,omitempty"`
		FeishuChat  string `json:"feishuChat,omitempty"`
		BrowserPane string `json:"browserPane,omitempty"`
	}
	MergeQueueRunResult struct {
		Landed      []string    `json:"landed,omitempty"`
		Bounced     []string    `json:"bounced,omitempty"`
		NeedsReview []string    `json:"needsReview,omitempty"`
		Lanes       []MergeLane `json:"lanes"`
	}
	MergeQueueLaneParams struct {
		ID     string `json:"id"`
		Reason string `json:"reason,omitempty"`
	}

	// PathClaim reserves a file, directory prefix, or glob pattern for an agent pane.
	PathClaim struct {
		ID        string `json:"id"`
		Repo      string `json:"repo"`
		Pattern   string `json:"pattern"`
		Mode      string `json:"mode"` // "warn" or "block"
		SessionID string `json:"sessionId,omitempty"`
		PaneID    string `json:"paneId,omitempty"`
		Agent     string `json:"agent,omitempty"`
		Reason    string `json:"reason,omitempty"`
		CreatedAt int64  `json:"createdAt"`
		ExpiresAt int64  `json:"expiresAt,omitempty"`
	}
	PathClaimParams struct {
		Target     string `json:"target,omitempty"` // pane or session ref
		Repo       string `json:"repo,omitempty"`
		Pattern    string `json:"pattern"`
		Mode       string `json:"mode,omitempty"` // "warn" (default) or "block"
		Reason     string `json:"reason,omitempty"`
		TTLSeconds int64  `json:"ttlSeconds,omitempty"`
	}
	PathClaimReleaseParams struct {
		ID string `json:"id"`
	}
	PathClaimListParams struct {
		Repo string `json:"repo,omitempty"`
	}
	PathClaimCheckParams struct {
		Pane string `json:"pane,omitempty"`
		Repo string `json:"repo,omitempty"`
		Path string `json:"path"`
		Tool string `json:"tool,omitempty"`
	}
	PathClaimCheckResult struct {
		Allowed   bool        `json:"allowed"`
		Conflicts []PathClaim `json:"conflicts,omitempty"`
		Message   string      `json:"message,omitempty"`
	}
	ClashCheckParams struct {
		Repo     string   `json:"repo,omitempty"`
		Base     string   `json:"base,omitempty"`
		Branches []string `json:"branches,omitempty"`
		CheckCmd string   `json:"checkCmd,omitempty"`
	}
	ClashCheckResult struct {
		Passed        bool     `json:"passed"`
		Base          string   `json:"base"`
		Branches      []string `json:"branches"`
		ConflictFiles []string `json:"conflictFiles,omitempty"`
		CheckError    string   `json:"checkError,omitempty"`
		DurationMs    int64    `json:"durationMs"`
	}

	// Checkpoint records a recoverable turn/manual git tree snapshot for time-travel.
	Checkpoint struct {
		ID             string `json:"id"`
		SessionID      string `json:"sessionId,omitempty"`
		PaneID         string `json:"paneId,omitempty"`
		Agent          string `json:"agent,omitempty"`
		AgentSessionID string `json:"agentSessionId,omitempty"`
		Root           string `json:"root"`
		Tree           string `json:"tree"`
		Label          string `json:"label,omitempty"`
		Auto           bool   `json:"auto,omitempty"`
		At             int64  `json:"at"`
	}
	CheckpointListParams struct {
		Target string `json:"target,omitempty"` // pane, session, or repo root
		Limit  int    `json:"limit,omitempty"`
	}
	CheckpointCreateParams struct {
		Target string `json:"target,omitempty"`
		Label  string `json:"label,omitempty"`
	}
	CheckpointRestoreParams struct {
		ID    string `json:"id"`
		Force bool   `json:"force,omitempty"`
	}
	CheckpointRestoreResult struct {
		Restored       Checkpoint `json:"restored"`
		SafetyBackupID string     `json:"safetyBackupId,omitempty"`
	}
	CheckpointForkParams struct {
		ID     string `json:"id"`
		Branch string `json:"branch,omitempty"`
	}
	CheckpointForkResult struct {
		Session    Session    `json:"session"`
		Checkpoint Checkpoint `json:"checkpoint"`
		Branch     string     `json:"branch"`
	}
	RuleAddParams struct {
		Target  string `json:"target,omitempty"` // pane/session or dir
		Dir     string `json:"dir,omitempty"`
		File    string `json:"file,omitempty"`
		Reason  string `json:"reason"`
		Snippet string `json:"snippet,omitempty"`
		Dest    string `json:"dest,omitempty"` // "agents" (AGENTS.md) or "hyla" (.hyla/rules.md)
	}
	RuleAddResult struct {
		Path    string `json:"path"`
		Added   bool   `json:"added"`
		Content string `json:"content"`
	}

	// FactoryTask tracks a single overnight autonomous task/issue run.
	FactoryTask struct {
		ID         string `json:"id"`
		Issue      int    `json:"issue,omitempty"`
		Title      string `json:"title,omitempty"`
		Prompt     string `json:"prompt"`
		Branch     string `json:"branch,omitempty"`
		SessionID  string `json:"sessionId,omitempty"`
		PaneID     string `json:"paneId,omitempty"`
		Worktree   string `json:"worktree,omitempty"`
		LaneID     string `json:"laneId,omitempty"`
		Status     string `json:"status"` // "queued", "running", "verified", "failed", "tripped", "stopped"
		TripReason string `json:"tripReason,omitempty"`
		Error      string `json:"error,omitempty"`
		StartedAt  int64  `json:"startedAt,omitempty"`
		EndedAt    int64  `json:"endedAt,omitempty"`
	}
	FactoryRun struct {
		ID              string        `json:"id"`
		Repo            string        `json:"repo"`
		Base            string        `json:"base"`
		Agent           string        `json:"agent"`
		CheckCmd        string        `json:"checkCmd,omitempty"`
		FlowPath        string        `json:"flowPath,omitempty"`
		FeishuChat      string        `json:"feishuChat,omitempty"`
		BrowserPane     string        `json:"browserPane,omitempty"`
		MaxParallel     int           `json:"maxParallel"`
		MaxMinutes      int           `json:"maxMinutes"`
		MaxOutputKB     int           `json:"maxOutputKb"`
		MaxRepeatErrors int           `json:"maxRepeatErrors"`
		AutoEnqueue     bool          `json:"autoEnqueue,omitempty"`
		Status          string        `json:"status"` // "running", "done", "stopped"
		CreatedAt       int64         `json:"createdAt"`
		EndedAt         int64         `json:"endedAt,omitempty"`
		Tasks           []FactoryTask `json:"tasks"`
	}
	FactoryStartParams struct {
		Repo            string   `json:"repo,omitempty"`
		Base            string   `json:"base,omitempty"`
		Agent           string   `json:"agent,omitempty"`
		Issues          []int    `json:"issues,omitempty"`
		Tasks           []string `json:"tasks,omitempty"`
		CheckCmd        string   `json:"checkCmd,omitempty"`
		FlowPath        string   `json:"flowPath,omitempty"`
		FeishuChat      string   `json:"feishuChat,omitempty"`
		BrowserPane     string   `json:"browserPane,omitempty"`
		MaxParallel     int      `json:"maxParallel,omitempty"`
		MaxMinutes      int      `json:"maxMinutes,omitempty"`
		MaxDurationMs   int64    `json:"maxDurationMs,omitempty"`
		MaxOutputKB     int      `json:"maxOutputKb,omitempty"`
		MaxRepeatErrors int      `json:"maxRepeatErrors,omitempty"`
		AutoEnqueue     bool     `json:"autoEnqueue,omitempty"`
	}
	FactoryStatusParams struct {
		ID string `json:"id"`
	}
	FactoryStopParams struct {
		ID string `json:"id"`
	}
	FactoryDigestParams struct {
		ID         string `json:"id"`
		FeishuChat string `json:"feishuChat,omitempty"`
	}
	FactoryDigestResult struct {
		RunID    string `json:"runId"`
		Markdown string `json:"markdown"`
		Sent     bool   `json:"sent,omitempty"`
	}

	// HandoffParams triggers cross-agent context handoff from a source pane
	// to either a newly split agent pane or an existing target pane.
	HandoffParams struct {
		From      string `json:"from"`
		ToAgent   string `json:"toAgent,omitempty"`
		ToPane    string `json:"toPane,omitempty"`
		Prompt    string `json:"prompt,omitempty"`
		Direction string `json:"direction,omitempty"`
		Turns     int    `json:"turns,omitempty"`
		MaxChars  int    `json:"maxChars,omitempty"`
		NoGit     bool   `json:"noGit,omitempty"`
		Cols      int    `json:"cols,omitempty"`
		Rows      int    `json:"rows,omitempty"`
	}
	HandoffResult struct {
		File          string `json:"file"`
		TargetPane    string `json:"targetPane"`
		TargetSession string `json:"targetSession"`
		TargetAgent   string `json:"targetAgent,omitempty"`
		SourceAgent   string `json:"sourceAgent,omitempty"`
		Summary       string `json:"summary,omitempty"`
	}

	// ContextEntry is one shared context item posted to a Hyla session board.
	ContextEntry struct {
		Key         string   `json:"key"`
		Content     string   `json:"content"`
		Files       []string `json:"files,omitempty"`
		AuthorPane  string   `json:"authorPane,omitempty"`
		AuthorAgent string   `json:"authorAgent,omitempty"`
		Auto        bool     `json:"auto,omitempty"`
		Rev         int64    `json:"rev"`
		UpdatedAt   int64    `json:"updatedAt"`
	}
	ContextBoard struct {
		SessionID string         `json:"sessionId"`
		Rev       int64          `json:"rev"`
		AutoSync  bool           `json:"autoSync"`
		Entries   []ContextEntry `json:"entries"`
	}
	ContextSetParams struct {
		Session string   `json:"session,omitempty"`
		Pane    string   `json:"pane,omitempty"`
		Key     string   `json:"key,omitempty"`
		Content string   `json:"content"`
		Files   []string `json:"files,omitempty"`
		Auto    bool     `json:"auto,omitempty"`
	}
	ContextListParams struct {
		Session string `json:"session,omitempty"`
		Pane    string `json:"pane,omitempty"`
	}
	ContextRemoveParams struct {
		Session string `json:"session"`
		Key     string `json:"key"`
	}
	ContextClearParams struct {
		Session string `json:"session"`
	}
	ContextConfigParams struct {
		Session  string `json:"session"`
		AutoSync bool   `json:"autoSync"`
	}
	ContextDeltaParams struct {
		Session string `json:"session,omitempty"`
		Pane    string `json:"pane,omitempty"`
		Peek    bool   `json:"peek,omitempty"`
	}
	ContextDeltaResult struct {
		SessionID string         `json:"sessionId"`
		Rev       int64          `json:"rev"`
		AutoSync  bool           `json:"autoSync"`
		Entries   []ContextEntry `json:"entries"`
	}
)

// StopEvent names the event that asks the daemon of a pid to stop on
// Windows, where it has no signals.
func StopEvent(pid int) string { return fmt.Sprintf(`Local\hylad-stop-%d`, pid) }
