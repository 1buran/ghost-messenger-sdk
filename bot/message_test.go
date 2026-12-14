package bot

import (
	"slices"
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
)

func TestCommandArgs(t *testing.T) {
	t.Parallel()

	text := protocol.NewTextMessage("user", protocol.GhostMessage_TEXT, "/subscribe one  two")
	if got := CommandArgs(text); !slices.Equal(got, []string{"one", "two"}) {
		t.Fatalf("❌ text CommandArgs = %v, want [one two]", got)
	}

	plain := protocol.NewTextMessage("user", protocol.GhostMessage_TEXT, "hello world")
	if got := CommandArgs(plain); got != nil {
		t.Fatalf("❌ plain text CommandArgs = %v, want nil", got)
	}

	subscribe, err := protocol.NewBotMessage("user", &protocol.GhostBot{
		Type:   protocol.GhostBot_SUBSCRIBE,
		Topics: []string{"a", "b"},
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if got := CommandArgs(subscribe); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("❌ SUBSCRIBE CommandArgs = %v, want [a b]", got)
	}

	custom, err := protocol.NewBotMessage("user", &protocol.GhostBot{
		Type:    protocol.GhostBot_CUSTOM,
		Command: &protocol.GhostBotCommand{Name: "/ping", Args: []string{"x", "y"}},
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if got := CommandArgs(custom); !slices.Equal(got, []string{"x", "y"}) {
		t.Fatalf("❌ CUSTOM CommandArgs = %v, want [x y]", got)
	}

	start, err := protocol.NewBotMessage("user", &protocol.GhostBot{
		Type: protocol.GhostBot_START,
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if got := CommandArgs(start); got != nil {
		t.Fatalf("❌ START CommandArgs = %v, want nil", got)
	}
}

func TestBotFrameRejectsMalformedBlob(t *testing.T) {
	t.Parallel()

	if frame := BotFrame(nil); frame != nil {
		t.Fatalf("❌ BotFrame(nil) = %+v, want nil", frame)
	}
	if frame := BotFrame(&protocol.GhostMessage{Type: protocol.GhostMessage_TEXT}); frame != nil {
		t.Fatalf("❌ BotFrame(TEXT) = %+v, want nil", frame)
	}
	if frame := BotFrame(&protocol.GhostMessage{
		Type: protocol.GhostMessage_BOT,
		Blob: []byte("not a frame"),
	}); frame != nil {
		t.Fatalf("❌ BotFrame(malformed) = %+v, want nil", frame)
	}
}
