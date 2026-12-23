package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"hyla/internal/feishu"
	"hyla/internal/proto"
	"hyla/internal/settings"
)

// bot is hylad's connection to its Feishu app, while feishu-app names
// one and its secret is kept (hyla feishu setup): from then on its turns
// keep hylad running, as a server's do.
type bot struct {
	d         *Daemon
	cancel    context.CancelFunc
	app       string
	cfgDigest string
	err       error // why the last connection ended, if it did
	// backoff is the wait before the connection comes back, which grows
	// as the tries fail, and resets as one holds.
	backoff time.Duration
}

// feishuConfig is what the bot connects with: the configuration's Feishu
// keys, its yolo switch for them, and the app's secret, with a digest of
// the three, so that a restart knows whether anything changed.
type feishuConfig struct {
	settings  settings.Feishu
	yolo      bool
	secret    settings.FeishuSecret
	hasSecret bool
	digest    string
}

// loadFeishuConfig reads the configuration as the bot takes it. The
// settings it reads are the configuration's own, normalized as every
// read of them is: the times, the agent and the way a prompt runs have
// their defaults there.
func loadFeishuConfig() feishuConfig {
	s := settings.Load()
	cfg := feishuConfig{yolo: s.FeishuYolo}
	if s.Feishu != nil {
		cfg.settings = *s.Feishu
	}
	if sec, err := settings.LoadFeishuSecret(); err == nil && sec.AppSecret != "" {
		cfg.secret, cfg.hasSecret = sec, true
	}
	if cfg.secret.AppID == "" {
		cfg.secret.AppID = cfg.settings.App
	}
	h := sha256.New()
	enc, _ := json.Marshal(struct {
		Settings  settings.Feishu       `json:"settings"`
		Yolo      bool                  `json:"yolo"`
		Secret    settings.FeishuSecret `json:"secret"`
		HasSecret bool                  `json:"hasSecret"`
	}{cfg.settings, cfg.yolo, cfg.secret, cfg.hasSecret})
	_, _ = h.Write(enc)
	cfg.digest = hex.EncodeToString(h.Sum(nil))
	return cfg
}

func (d *Daemon) stopFeishu() {
	d.mu.Lock()
	old := d.bot
	d.bot, d.feishu = nil, nil
	d.mu.Unlock()
	if old != nil {
		old.cancel()
	}
}

// feishuBot is the bot, and nil while it connects.
func (d *Daemon) feishuBot() *feishu.Bot {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.feishu
}

// startFeishu connects the bot, or stops the last one.
func (d *Daemon) startFeishu() {
	d.restartFeishu(true)
}

func (d *Daemon) restartFeishu(force bool) {
	cfg := loadFeishuConfig()
	if !settings.FeishuSet(&cfg.settings) {
		d.stopFeishu()
		return
	}
	if !cfg.hasSecret || cfg.secret.AppSecret == "" {
		d.stopFeishu()
		if d.log != nil {
			d.log.Printf("feishu: %v", settings.ErrFeishuNotConfigured)
		}
		return
	}
	if !force {
		d.mu.Lock()
		same := d.bot != nil && d.bot.cfgDigest == cfg.digest
		d.mu.Unlock()
		if same {
			return
		}
	}
	d.mu.Lock()
	old := d.bot
	d.bot, d.feishu = nil, nil
	d.mu.Unlock()
	if old != nil {
		old.cancel()
	}
	b := &bot{d: d, app: cfg.secret.AppID, cfgDigest: cfg.digest}
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	conn := feishu.New(feishu.Config{
		Settings: cfg.settings,
		Yolo:     cfg.yolo,
		Secret:   cfg.secret,
		Luna:     &botLuna{d: d},
		Log:      func(f string, a ...any) { d.log.Printf(f, a...) },
		Env:      d.botEnv(),
		OnBot:    settings.SaveFeishuBot,
	})
	d.mu.Lock()
	d.bot, d.feishu = b, conn
	d.mu.Unlock()
	conn.Chats = func(ctx context.Context) ([]proto.FeishuChat, error) {
		all, err := conn.ChatsList(ctx)
		return all.Chats, err
	}
	go func() {
		d.log.Printf("feishu: connecting app %s", cfg.secret.AppID)
		err := conn.Run(ctx)
		d.mu.Lock()
		if d.feishu == conn {
			b.err = err
			d.feishu = nil
		}
		d.mu.Unlock()
		d.log.Printf("feishu: connection to %s ended: %v", cfg.secret.AppID, err)
		// The SDK's client is terminal once its run ends: no Start of the
		// same one connects again. The connection the settings name, and
		// whose secret stays, comes back on its own, whatever ended it,
		// with a wait that grows to five minutes, so that a hylad whose
		// app is set up answers Feishu again by itself.
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(feishuRetryWait(&b.backoff)):
			}
			cfg = loadFeishuConfig()
			if !settings.FeishuSet(&cfg.settings) || !cfg.hasSecret || cfg.secret.AppSecret == "" {
				return // stopped, or unconfigured: restartFeishu answers for it
			}
			d.mu.Lock()
			same := d.feishu == nil && d.bot == b
			d.mu.Unlock()
			if !same {
				return // another bot took the app's connection
			}
			if err := feishuProbe(cfg.secret.AppID, cfg.secret.AppSecret); err != nil {
				d.log.Printf("feishu: not connecting yet: %v", err)
				continue
			}
			d.log.Printf("feishu: connecting app %s again", cfg.secret.AppID)
			next := feishu.New(feishu.Config{
				Settings: cfg.settings,
				Yolo:     cfg.yolo,
				Secret:   cfg.secret,
				Luna:     &botLuna{d: d},
				Log:      func(f string, a ...any) { d.log.Printf(f, a...) },
				Env:      d.botEnv(),
				OnBot:    settings.SaveFeishuBot,
			})
			next.Chats = func(ctx context.Context) ([]proto.FeishuChat, error) {
				all, err := next.ChatsList(ctx)
				return all.Chats, err
			}
			d.mu.Lock()
			if d.feishu != nil || d.bot != b {
				d.mu.Unlock()
				return
			}
			d.feishu = next
			b.err = nil
			b.backoff = 0
			d.mu.Unlock()
			err = next.Run(ctx)
			d.mu.Lock()
			if d.feishu == next {
				b.err = err
				d.feishu = nil
			}
			d.mu.Unlock()
			d.log.Printf("feishu: connection to %s ended: %v", cfg.secret.AppID, err)
		}
	}()
}

// feishuRetryWait is the wait before the connection comes back, which
// doubles from a minute to five: long enough not to churn against
// Feishu's limits, short enough that a chat's message waits minutes,
// not a dead bot.
func feishuRetryWait(backoff *time.Duration) time.Duration {
	if *backoff == 0 {
		*backoff = time.Minute
		return *backoff
	}
	*backoff *= 2
	if *backoff > 5*time.Minute {
		*backoff = 5 * time.Minute
	}
	return *backoff
}

// feishuProbe takes a tenant access token, which tells a wrong app ID or
// secret from a network's moment: a refused app does not come back until
// the settings change, which restartFeishu answers for.
func feishuProbe(appID, appSecret string) error {
	return feishu.Probe(appID, appSecret)
}

// FeishuStatus tells the bot's app and whether it connects.
func (d *Daemon) feishuStatus() proto.FeishuState {
	cfg := loadFeishuConfig()
	st := proto.FeishuState{
		Configured: settings.FeishuSet(&cfg.settings),
		Secret:     cfg.hasSecret,
	}
	if cfg.settings.App != "" {
		st.App = cfg.settings.App
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.bot != nil {
		st.App = d.bot.app
		st.Connected = true
	} else if st.Configured {
		st.Error = "not connected"
	}
	return st
}

// feishuWindow runs the methods of a chat window (feishu.chats,
// feishu.feed, feishu.send).
func (d *Daemon) feishuWindow(method string, raw json.RawMessage) (any, error) {
	decode := func(v any) error {
		if len(raw) == 0 {
			return nil
		}
		return json.Unmarshal(raw, v)
	}
	var out any
	switch method {
	case "feishu.chats":
		var p proto.FeishuChats
		if err := decode(&p); err != nil {
			return nil, err
		}
		b, err := d.chatBot()
		if err != nil {
			return nil, err
		}
		out, _ = b.ChatsList(context.Background())
	case "feishu.feed":
		var p proto.FeishuFeedParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		b := d.feishuBot()
		if b == nil {
			return nil, errors.New("the Feishu bot is not connected")
		}
		return b.Feed(p)
	case "feishu.send":
		var p proto.FeishuSend
		if err := decode(&p); err != nil {
			return nil, err
		}
		b := d.feishuBot()
		if b == nil {
			return nil, errors.New("the Feishu bot is not connected")
		}
		return b.Sends(p.Chat, p.Text)
	}
	return out, nil
}

// chatBot is the bot a chat window shows, which answers the chat.
func (d *Daemon) chatBot() (*feishu.Bot, error) {
	b := d.feishuBot()
	if b == nil {
		return nil, errors.New("the Feishu bot is not connected")
	}
	return b, nil
}

// botLuna is hylad's API to the bot: what a client's connection gives it.
type botLuna struct{ d *Daemon }

// Kept is a message as Feishu has it: an error for a message Feishu
// has none of.
func (l *botLuna) Kept(id string) (proto.FeishuMessage, error) {
	var m proto.FeishuMessage
	err := l.Call("feishu.message", proto.IDParams{ID: id}, &m)
	return m, err
}

func (l *botLuna) State() (proto.State, error) {
	var st proto.State
	return st, l.Call("state", nil, &st)
}

// Call runs a method as a client's call does: in a connection of its
// own, which hears no events.
func (l *botLuna) Call(method string, params, out any) error {
	// Not a subscriber, and no client of d.clients: only the answer goes
	// to it.
	c := &controlConn{out: make(chan proto.Message, 1), done: make(chan struct{})}
	defer close(c.done)
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	res, err := l.d.call(c, method, raw)

	// A result comes with an error, as a wait that times out brings the
	// pane: it says what the pane is, which no poll after it would.
	if out != nil && res != nil {
		b, merr := json.Marshal(res)
		if merr != nil {
			return merr
		}
		if uerr := json.Unmarshal(b, out); uerr != nil && err == nil {
			return uerr
		}
	}
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	return nil
}

// feishuShared runs the methods a bot of several hosts shares with the
// other hosts of its app: the messages Feishu has, the answers a host
// keeps of the events it answers, and the hosts that took the events.
func (d *Daemon) feishuShared(method string, raw json.RawMessage) (any, error) {
	decode := func(v any) error {
		if len(raw) == 0 {
			return nil
		}
		return json.Unmarshal(raw, v)
	}
	var out any
	switch method {
	case "feishu.message":
		var p proto.IDParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		m, ok := d.feishuApp.get(p.ID)
		if !ok {
			return nil, fmt.Errorf("no message %s", p.ID)
		}
		out = m
	case "feishu.keep":
		var p proto.FeishuKeep
		if err := decode(&p); err != nil {
			return nil, err
		}
		d.feishuApp.add(p)
		out = true
	case "feishu.kept":
		out = proto.FeishuKept{Turns: d.feishuApp.turns()}
	case "feishu.take":
		var p proto.FeishuTake
		if err := decode(&p); err != nil {
			return nil, err
		}
		out = proto.FeishuTaken{Host: d.feishuApp.take(p.Event, p.Host)}
	}
	return out, nil
}

// sharedFeishu is what a bot keeps of its app for the other hosts:
// the messages it sends, the answers it keeps, and the hosts that took
// the events (multi.go of internal/feishu).
type sharedFeishu struct {
	mu   sync.Mutex
	sent []proto.FeishuMessage // the last messages this daemon sent, by ID
	kept []proto.FeishuKeep    // the last answers, by event
	took map[string]string     // each event's host
}

// sharedCap is how many messages and answers sharedFeishu keeps.
const sharedCap = 64

func (s *sharedFeishu) get(id string) (proto.FeishuMessage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.sent) - 1; i >= 0; i-- {
		if derefStr(s.sent[i].MessageId) == id {
			return s.sent[i], true
		}
	}
	return proto.FeishuMessage{}, false
}

// add keeps an answer a host gives: Feishu gives the other hosts its ID
// and chat alone, and hylad gives its lines.
func (s *sharedFeishu) add(k proto.FeishuKeep) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kept = append(s.kept, k)
	if len(s.kept) > sharedCap {
		s.kept = s.kept[len(s.kept)-sharedCap:]
	}
	s.sent = append(s.sent, proto.FeishuMessage{MessageId: strPtr(k.Event), ChatId: strPtr(k.Chat), MessageType: strPtr("text"), Content: strPtr(k.Text)})
	if len(s.sent) > sharedCap {
		s.sent = s.sent[len(s.sent)-sharedCap:]
	}
}

// turns is the answers a host keeps, the last first.
func (s *sharedFeishu) turns() []proto.FeishuTurn {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]proto.FeishuTurn, 0, len(s.kept))
	for i := len(s.kept) - 1; i >= 0; i-- {
		k := s.kept[i]
		out = append(out, proto.FeishuTurn{Event: k.Event, Chat: k.Chat, Text: k.Text})
	}
	return out
}

// take is an event's host: the host that took it first, or the host
// that asks, which takes it then; "" for no host.
func (s *sharedFeishu) take(event, host string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.took == nil {
		s.took = map[string]string{}
	}
	if h, ok := s.took[event]; ok {
		return h
	}
	if host == "" {
		return ""
	}
	s.took[event] = host
	return host
}

func strPtr(s string) *string { return &s }

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// conversationOf returns the conversation an agent's command runs, as
// the command names it: Claude Code's --session-id, or --resume.
func conversationOf(cmd []string) (proto.AgentSession, bool) {
	if len(cmd) == 0 {
		return proto.AgentSession{}, false
	}
	name := filepath.Base(cmd[0])
	for i, w := range cmd {
		if i+1 >= len(cmd) || cmd[i+1] == "" {
			continue
		}
		switch {
		case strings.HasPrefix(name, "claude") && (w == "--session-id" || w == "--resume" || w == "--session_id" || w == "-r"):
			return proto.AgentSession{Agent: "claude", ID: cmd[i+1]}, true
		case strings.HasPrefix(name, "opencode") && (w == "--session" || w == "-s"):
			return proto.AgentSession{Agent: "opencode", ID: cmd[i+1]}, true
		case strings.HasPrefix(name, "pigo") && (w == "--resume" || w == "-r" || w == "--session-id"):
			return proto.AgentSession{Agent: "pigo", ID: cmd[i+1]}, true
		case strings.HasPrefix(name, "pi") && w == "--session-id":
			return proto.AgentSession{Agent: "pi", ID: cmd[i+1]}, true
		case strings.HasPrefix(name, "gemini") && w == "--resume":
			return proto.AgentSession{Agent: "gemini", ID: cmd[i+1]}, true
		case strings.HasPrefix(name, "codex") && w == "resume":
			return proto.AgentSession{Agent: "codex", ID: cmd[i+1]}, true
		}
	}
	return proto.AgentSession{}, false
}

// botEnv is the bot's environment, which its commands take: the app's,
// which its settings keep, as the window read it, with the account's
// places on its path; else the app's that connected; else hylad's own.
func (d *Daemon) botEnv() []string {
	var app []string
	host, _ := os.Hostname()
	app, at := settings.AppEnv(host)
	if time.Since(at) > 24*time.Hour {
		// A window of a week ago may run with a token that ended.
		app = nil
	}
	if len(app) == 0 {
		d.mu.Lock()
		app = d.appEnv
		d.mu.Unlock()
	}
	if len(app) > 0 {
		return withoutPath(app)
	}
	var env []string
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); k != "PATH" {
			env = append(env, kv)
		}
	}
	return withoutPath(env)
}

// withoutPath is an environment with the account's places after its own
// on the PATH, as a launchd job's has none of them.
func withoutPath(env []string) []string {
	var out []string
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); k != "PATH" {
			out = append(out, kv)
		}
	}
	return append(out, "PATH="+withHomePaths(pathIn(env)))
}

// pathIn is an environment's PATH.
func pathIn(env []string) string {
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); k == "PATH" {
			return v
		}
	}
	return ""
}
