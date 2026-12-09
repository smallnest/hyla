package feishu

import (
	"os"
	"strings"
	"testing"

	"hyla/internal/proto"
	"hyla/internal/settings"
)

// A chat's session, made for a command turn, goes in the Feishu project,
// which the bot makes with the flag the sidebar names it by.
func TestBackgroundSessionJoinsFeishuProject(t *testing.T) {
	b, luna, _ := newBot(t)
	if _, _, err := b.backgroundSession("c1", "", "claude", "/tmp/api"); err != nil {
		t.Fatal(err)
	}
	if len(luna.made) != 1 || luna.made[0].Name != proto.FeishuProjectName || !luna.made[0].Feishu {
		t.Fatalf("made %+v, want one project named %s, marked for Feishu", luna.made, proto.FeishuProjectName)
	}
	if len(luna.created) != 1 || luna.created[0].Project != "pj1" {
		t.Fatalf("created %+v, want project pj1", luna.created)
	}
}

// The project the daemon already marks is the chats' one, and the bot
// makes none beside it.
func TestFeishuProjectFound(t *testing.T) {
	b, luna, _ := newBot(t)
	luna.projects = []proto.Project{{ID: "p1", Name: "api"}, {ID: "p2", Name: "Chats", Feishu: true}}
	if _, _, err := b.backgroundSession("c1", "", "claude", "/tmp/api"); err != nil {
		t.Fatal(err)
	}
	if len(luna.made) != 0 {
		t.Errorf("made %+v, want no project", luna.made)
	}
	if len(luna.created) != 1 || luna.created[0].Project != "p2" {
		t.Errorf("created %+v, want project p2", luna.created)
	}
}

// /new, with no project named, or with the chats' project named, starts
// the chat's session in the Feishu project too: by the name the sidebar
// shows it in any language.
func TestNewSessionJoinsFeishuProject(t *testing.T) {
	for _, arg := range []string{"", "Feishu", "飞书会话"} {
		b, luna, _ := newBot(t)
		b.newSession("c1", arg)
		if len(luna.created) != 1 || luna.created[0].Project != "pj1" {
			t.Errorf("/new %q created %+v, want project pj1", arg, luna.created)
			continue
		}
		if got := b.bindingOf("c1"); got.Session != "s-new" {
			t.Errorf("/new %q bound the chat to %q, want s-new", arg, got.Session)
		}
	}
}

// A chat with no session makes no project: one appears as its first
// session does.
func TestAdoptProjectWithoutBindings(t *testing.T) {
	b, luna, _ := newBot(t)
	b.adoptProject()
	if len(luna.made) != 0 {
		t.Errorf("made %+v, want no project", luna.made)
	}
}

// The sessions the chats were bound to move into the Feishu project once,
// and the bindings' file keeps that it was done, so that a session the
// user moves elsewhere later stays there.
func TestAdoptProjectOnce(t *testing.T) {
	b, luna, _ := newBot(t)
	luna.projects = []proto.Project{{ID: "p1", Name: "api"}, {ID: "p2", Name: "Chats", Feishu: true}}
	// The test's session s1 has no project of its own, and s2 is in the
	// API project: both are the chats'.
	s2 := session()
	s2.ID, s2.Name, s2.Project = "s2", "review", "p1"
	luna.sessions = append(luna.sessions, s2)
	bindChat(b, "c1", binding{Session: "s1"})
	bindChat(b, "c2", binding{Session: "s2"})

	b.adoptProject()

	if len(luna.moved) != 2 {
		t.Fatalf("moved %+v, want the two sessions", luna.moved)
	}
	for _, m := range luna.moved {
		if m.Project != "p2" || m.Index != -1 {
			t.Errorf("moved %+v, want it last in p2", m)
		}
	}
	if !b.adopted {
		t.Fatal("the bot does not keep that the move was done")
	}
	data, err := os.ReadFile(bindFile())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"projectAdopted":true`) {
		t.Errorf("saved %s, want projectAdopted", data)
	}

	// A session the user moves elsewhere after that stays there.
	luna.sessions[0].Project = "p1"
	luna.moved = nil
	again := New(Config{Settings: b.cfg, Secret: settings.FeishuSecret{AppID: "cli_a", AppSecret: "x", Me: "ou_me"}, Luna: luna, Log: t.Logf})
	again.load()
	if !again.adopted {
		t.Fatal("the file does not load that the move was done")
	}
	again.adoptProject()
	if len(luna.moved) != 0 {
		t.Errorf("moved %+v again, want none", luna.moved)
	}
}
