package handlers

import (
	"testing"

	"github.com/1buran/ghost-messenger/ghost/protocol"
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

func TestHandlersRegexMatchesCommands(t *testing.T) {
	t.Parallel()

	h := NewHandlers()
	h.Set("/help", "list of commands", "", nil)
	h.Set("/subscribe", "subscribe to topics", "topics", nil)

	for _, text := range []string{"/help", "/help now", "/subscribe topic1 topic2"} {
		if got := h.Regex().FindString(text); got == "" {
			t.Fatalf("❌ Regex().FindString(%q) = %q, want a matched command", text, got)
		}
	}
	if got := h.Regex().FindString("hello"); got != "" {
		t.Fatalf("❌ Regex().FindString(hello) = %q, want empty", got)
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
