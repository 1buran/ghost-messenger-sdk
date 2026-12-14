package handlers

import (
	"slices"
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
)

func TestHandlersSetAndGet(t *testing.T) {
	t.Parallel()

	h := NewHandlers()
	called := false
	h.Set("/help", "list of commands", "", func(*protocol.GhostMessage) { called = true })

	action := h.Get("/help")
	if action == nil {
		t.Fatal("❌ Get(/help) = nil, want an action")
	}
	action(nil)
	if !called {
		t.Fatal("❌ the registered action was not called")
	}

	if got := h.Desc("/help"); got != "list of commands" {
		t.Fatalf("❌ Desc(/help) = %q, want %q", got, "list of commands")
	}
	if got := h.Arg("/help"); got != "" {
		t.Fatalf("❌ Arg(/help) = %q, want empty", got)
	}
	if h.Get("/missing") != nil {
		t.Fatal("❌ Get(/missing) != nil, want nil")
	}
}

func TestHandlersAllCommandsSorted(t *testing.T) {
	t.Parallel()

	h := NewHandlers()
	h.Set("/stop", "stop the bot", "", nil)
	h.Set("/help", "list of commands", "", nil)
	h.Set("/subscribe", "subscribe to topics", "topics", nil)

	got := h.AllCommands()
	want := []string{"/help", "/stop", "/subscribe"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("❌ AllCommands() = %v, want %v", got, want)
		}
	}
}

func TestHandlersMatchIsExact(t *testing.T) {
	t.Parallel()

	h := NewHandlers()
	h.Set("/help", "list of commands", "", nil)
	h.Set("/subscribe", "subscribe to topics", "topics", nil)
	h.Set("/subscriptions", "list subscriptions", "", nil)

	name, args, ok := h.Match("/subscriptions")
	if !ok || name != "/subscriptions" || len(args) != 0 {
		t.Fatalf("❌ Match(/subscriptions) = (%q, %v, %v), want the exact command",
			name, args, ok)
	}

	name, args, ok = h.Match("/subscribe topic1  topic2")
	if !ok || name != "/subscribe" || !slices.Equal(args, []string{"topic1", "topic2"}) {
		t.Fatalf("❌ Match(/subscribe ...) = (%q, %v, %v)", name, args, ok)
	}

	if _, _, ok := h.Match("/sub"); ok {
		t.Fatal("❌ Match(/sub) matched a prefix, want an exact command")
	}
	if _, _, ok := h.Match("hello"); ok {
		t.Fatal("❌ Match(hello) matched, want no command")
	}
}

func TestHandlersManifestCarriesTypes(t *testing.T) {
	t.Parallel()

	h := NewHandlers()
	h.Set("/ping", "ping the bot", "", nil)
	h.SetType("/start", protocol.GhostBot_START, "start the bot", "", nil)

	manifest := h.Manifest("ghost-room-bot-test")
	if manifest.GetRoom() != "ghost-room-bot-test" {
		t.Fatalf("❌ manifest room = %q", manifest.GetRoom())
	}

	commands := manifest.GetCommands()
	if len(commands) != 2 {
		t.Fatalf("❌ len(commands) = %d, want 2", len(commands))
	}
	if commands[0].GetName() != "/ping" || commands[0].GetType() != protocol.GhostBot_CUSTOM {
		t.Fatalf("❌ first command = %+v, want /ping with CUSTOM", commands[0])
	}
	if commands[1].GetName() != "/start" || commands[1].GetType() != protocol.GhostBot_START {
		t.Fatalf("❌ second command = %+v, want /start with START", commands[1])
	}
}

func TestHandlersUnknownTypeFallsBackToCustom(t *testing.T) {
	t.Parallel()

	h := NewHandlers()
	h.SetType("/bad", protocol.GhostBot_Type(99), "bad", "", nil)

	commands := h.Manifest("").GetCommands()
	if len(commands) != 1 || commands[0].GetType() != protocol.GhostBot_CUSTOM {
		t.Fatalf("❌ command type = %+v, want CUSTOM", commands)
	}
}

func TestHandlersReplyOn(t *testing.T) {
	t.Parallel()

	h := NewHandlers()
	called := false
	h.SetReplyOn(protocol.GhostMessage_ACK, func(*protocol.GhostMessage) { called = true })

	if h.GetReplyFor(protocol.GhostMessage_TEXT) != nil {
		t.Fatal("❌ GetReplyFor(TEXT) != nil, want nil")
	}

	action := h.GetReplyFor(protocol.GhostMessage_ACK)
	if action == nil {
		t.Fatal("❌ GetReplyFor(ACK) = nil, want an action")
	}
	action(nil)
	if !called {
		t.Fatal("❌ the registered reply action was not called")
	}
}
