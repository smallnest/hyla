package settings

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The feishu-* keys read and write the configuration, with defaults
// filled in, and the App Secret stays out of it.
func TestFeishuKeys(t *testing.T) {
	file := `# mine
feishu-app = cli_a1b2c3d4
feishu-allow = alice@example.com
feishu-allow = *
feishu-timeout = 1h30m
feishu-run = command
feishu-agent = pi
feishu-agent-command = claude=claude --permission-mode acceptEdits
feishu-agent-command = pi=~/bin/pi --model fast
`
	s, probs := parse(file)
	if len(probs) != 0 {
		t.Fatalf("problems %q", probs)
	}
	if !FeishuSet(s.Feishu) || s.Feishu.App != "cli_a1b2c3d4" {
		t.Fatalf("app %+v", s.Feishu)
	}
	if s.Feishu.Run != FeishuRunCommand {
		t.Errorf("run %q", s.Feishu.Run)
	}
	if s.Feishu.Timeout != int64(90*time.Minute) || s.Feishu.Stream != int64(FeishuDefaultStream) {
		t.Errorf("timeouts %v %v", time.Duration(s.Feishu.Timeout), time.Duration(s.Feishu.Stream))
	}
	if got := s.Feishu.AgentCommand("pi"); len(got) != 3 || got[1] != "--model" || !strings.HasSuffix(got[0], "/bin/pi") {
		t.Errorf("pi runs %q", got)
	}
	if !s.Feishu.Allowed("ou_1", "", "") {
		t.Error("* doesn't allow everyone")
	}
	out := format(s, file)
	for _, want := range []string{"# mine", "feishu-app = cli_a1b2c3d4", "feishu-timeout = 1h30m",
		"feishu-agent-command = claude=claude --permission-mode acceptEdits", "feishu-allow = *"} {
		if !strings.Contains(out, want) {
			t.Errorf("the file lacks %q:\n%s", want, out)
		}
	}

	// Nobody allowed but who set it up.
	s.Feishu.Allow = []string{"ou_me"}
	if s.Feishu.Allowed("ou_other", "on_1", "bob@example.com") {
		t.Error("an open_id allows another person")
	}
	if !s.Feishu.Allowed("", "ou_me", "") {
		t.Error("an allowed open_id isn't allowed")
	}

	// Undoing it leaves the rest.
	s.Feishu.App = ""
	s.normalize()
	if FeishuSet(s.Feishu) {
		t.Error("no app is on")
	}
}

// feishu-dir is where a chat's commands work, and a ~ there is the
// account's home: a command takes no ~ for a place, and would fail its
// fork's chdir, whose error names the program it never ran.
func TestFeishuDirPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got, want := (&Feishu{Dir: "~/.presence"}).DirPath(), filepath.Join(home, ".presence"); got != want {
		t.Errorf("dir %q, not %q", got, want)
	}
	if got := (&Feishu{Dir: "/tmp/x"}).DirPath(); got != "/tmp/x" {
		t.Errorf("an absolute dir is %q", got)
	}
	if got := (&Feishu{}).DirPath(); got != "" {
		t.Errorf("no dir is %q", got)
	}
}

// Pigo is an agent Hyla knows, and its yolo option is --approve.
func TestFeishuPigo(t *testing.T) {
	if _, probs := parse("feishu-agent = pigo\n"); len(probs) != 0 {
		t.Errorf("feishu-agent = pigo: problems %q", probs)
	}
	if got := YoloFlag("pigo"); len(got) != 1 || got[0] != "--approve" {
		t.Errorf("pigo yolo flag = %v", got)
	}
}

// A bad agent, duration or app is a problem in the file.
func TestFeishuKeysRejectBadValues(t *testing.T) {
	for _, line := range []string{"feishu-agent = nosuchagent", "feishu-timeout = soon", "feishu-app = two words",
		"feishu-agent-command = nosuchagent=x", "feishu-stream = 0s", "feishu-run = pane"} {
		if _, probs := parse(line + "\n"); len(probs) != 1 {
			t.Errorf("%q: problems %q", line, probs)
		}
	}
}

// The App Secret goes in hyla's directory, readable by this account only,
// and the configuration never holds it.
func TestFeishuSecret(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HYLA_HOME", dir)
	t.Setenv("HYLA_CONFIG", filepath.Join(dir, "config"))
	if _, err := LoadFeishuSecret(); err != ErrFeishuNotConfigured {
		t.Fatalf("no secret reads %v", err)
	}
	want := FeishuSecret{AppID: "cli_a", AppSecret: "s3cret", Me: "ou_me"}
	if err := SaveFeishuSecret(want); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(FeishuSecretPath())
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("the secret is %v", st.Mode().Perm())
	}
	got, err := LoadFeishuSecret()
	if err != nil || got != want {
		t.Fatalf("read %+v, %v", got, err)
	}
	if err := SetFeishu(Feishu{App: "cli_a"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(Path())
	if strings.Contains(string(b), "s3cret") {
		t.Error("the configuration holds the secret")
	}
	if !slices.ContainsFunc(strings.Split(string(b), "\n"), func(l string) bool { return l == "feishu-app = cli_a" }) {
		t.Errorf("the configuration lacks feishu-app:\n%s", b)
	}
}

// The bot's own identity is kept beside the App Secret, which a
// connection that cannot read it again goes on with.
func TestSaveFeishuBot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HYLA_HOME", dir)
	t.Setenv("HYLA_CONFIG", filepath.Join(dir, "config"))
	if err := SaveFeishuSecret(FeishuSecret{AppID: "cli_a", AppSecret: "s3cret", Me: "ou_me"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveFeishuBot("ou_bot", "hyla"); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFeishuSecret()
	if err != nil {
		t.Fatal(err)
	}
	if got.BotID != "ou_bot" || got.BotName != "hyla" {
		t.Errorf("the bot kept is %+v", got)
	}
	if got.AppSecret != "s3cret" || got.Me != "ou_me" {
		t.Errorf("the secret lost what it had: %+v", got)
	}
}

// feishu-yolo runs every agent without its permission prompts, by the
// agent's own option, unless an agent's setting turns it off: the
// sessions take it before their arguments.
func TestFeishuYolo(t *testing.T) {
	// Nobody says no: every agent's is on, and the key left out reads as
	// true.
	f := &Feishu{Yolo: map[string]bool{"claude": true}}
	s, probs := parse("feishu-yolo = claude=true\n")
	if len(probs) != 0 || s.Feishu == nil || !s.Feishu.Yolo["claude"] || !s.FeishuYolo {
		t.Fatalf("problems %q, feishu %+v", probs, s.Feishu)
	}
	if !IsYolo(f, true, "claude") || !IsYolo(f, true, "gemini") || IsYolo(f, false, "gemini") {
		t.Error("every agent's yolo mode is not on by default")
	}
	if !Default().FeishuYolo {
		t.Error("feishu-yolo is off by default")
	}
	s, probs = parse("feishu-yolo = claude=false\nfeishu-yolo = gemini=true\n")
	if len(probs) != 0 || !s.FeishuYolo || IsYolo(s.Feishu, s.FeishuYolo, "claude") || !IsYolo(s.Feishu, s.FeishuYolo, "gemini") {
		t.Fatalf("problems %q, yolo %v", probs, s.Feishu.Yolo)
	}
	if got := s.Feishu.AgentArgs(s.FeishuYolo, "claude"); strings.Join(got, " ") != "claude" {
		t.Errorf("claude runs %q", got)
	}
	s.Feishu.Agents = map[string]string{"claude": "claude --permission-mode acceptEdits"}
	if got := (&Feishu{Agents: s.Feishu.Agents}).AgentArgs(true, "claude"); strings.Join(got, " ") != "claude --dangerously-skip-permissions --permission-mode acceptEdits" {
		t.Errorf("claude runs %q", got)
	}
	// A command that names the option already says whether it is on.
	if on, named := AgentYolo(&Feishu{Agents: map[string]string{"claude": "claude --dangerously-skip-permissions"}}, "claude"); !on || !named {
		t.Errorf("claude's command: %v %v", on, named)
	}
	if got := format(s, "feishu-yolo = claude=false\nfeishu-yolo = gemini=true\n"); !strings.Contains(got, "feishu-yolo = true\n") ||
		!strings.Contains(got, "feishu-yolo = claude=false\n") || !strings.Contains(got, "feishu-yolo = gemini=true\n") {
		t.Errorf("the file lacks the yolo settings:\n%s", got)
	}
	if _, probs := parse("feishu-yolo = nosuch\n"); len(probs) != 1 {
		t.Errorf("a bad agent: problems %q", probs)
	}
	// An agent's switch sets its own, against every agent's.
	all := map[string]bool{"*": true}
	if y := SetYolo(all, "codex", false); y != nil {
		t.Errorf("yolo %v", y)
	}
}
