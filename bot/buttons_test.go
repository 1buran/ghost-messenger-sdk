package bot

import (
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/protocol"

	"github.com/1buran/ghost-messenger-sdk/bot/handlers"
)

func newButtonsBot() *Bot {
	h := handlers.NewHandlers()
	h.Set("/search", "search links", "[--page N] query | --next | --prev", handlers.Public,
		func(*protocol.GhostMessage) {})
	return &Bot{handlers: h}
}

func TestButtonsHTMLRendersRow(t *testing.T) {
	t.Parallel()

	b := newButtonsBot()

	got, err := b.ButtonsHTML(Button{Label: "next", Command: "/search --next"})
	if err != nil {
		t.Fatalf("❌ ButtonsHTML() error = %v, want nil", err)
	}
	want := `<div class="bot-buttons"><button type="button" class="bot-button" value="/search --next">next</button></div>`
	if got != want {
		t.Fatalf("❌ ButtonsHTML() = %q, want %q", got, want)
	}

	got, err = b.ButtonsHTML(
		Button{Label: " prev ", Command: " /search --prev "},
		Button{Label: "next", Command: "/search --next"},
	)
	if err != nil {
		t.Fatalf("❌ ButtonsHTML() error = %v, want nil", err)
	}
	want = `<div class="bot-buttons">` +
		`<button type="button" class="bot-button" value="/search --prev">prev</button>` +
		`<button type="button" class="bot-button" value="/search --next">next</button>` +
		`</div>`
	if got != want {
		t.Fatalf("❌ ButtonsHTML() = %q, want %q", got, want)
	}
}

func TestButtonsHTMLVariants(t *testing.T) {
	t.Parallel()

	b := newButtonsBot()
	got, err := b.ButtonsHTML(
		Button{Label: "ok", Command: "/search --next", Variant: ButtonSuccess},
		Button{Label: "del", Command: "/search --prev", Variant: ButtonDanger},
		Button{Label: "neutral", Command: "/search", Variant: ButtonNeutral},
		Button{Label: "default", Command: "/search", Variant: ButtonDefault},
	)
	if err != nil {
		t.Fatalf("❌ ButtonsHTML() error = %v, want nil", err)
	}
	want := `<div class="bot-buttons">` +
		`<button type="button" class="bot-button success" value="/search --next">ok</button>` +
		`<button type="button" class="bot-button danger" value="/search --prev">del</button>` +
		`<button type="button" class="bot-button neutral" value="/search">neutral</button>` +
		`<button type="button" class="bot-button" value="/search">default</button>` +
		`</div>`
	if got != want {
		t.Fatalf("❌ ButtonsHTML() = %q, want %q", got, want)
	}
}

func TestButtonsHTMLEscapesContent(t *testing.T) {
	t.Parallel()

	b := newButtonsBot()
	got, err := b.ButtonsHTML(Button{
		Label:   `<next & "go">`,
		Command: `/search <a&b>"`,
	})
	if err != nil {
		t.Fatalf("❌ ButtonsHTML() error = %v, want nil", err)
	}
	want := `<div class="bot-buttons">` +
		`<button type="button" class="bot-button" value="/search &lt;a&amp;b&gt;&#34;">` +
		`&lt;next &amp; &#34;go&#34;&gt;</button></div>`
	if got != want {
		t.Fatalf("❌ ButtonsHTML() = %q, want %q", got, want)
	}
}

func TestButtonsHTMLValidation(t *testing.T) {
	t.Parallel()

	b := newButtonsBot()

	cases := []struct {
		name   string
		button Button
		want   string
	}{
		{
			name:   "empty label",
			button: Button{Command: "/search --next"},
			want:   "button label is empty",
		},
		{
			name:   "blank label",
			button: Button{Label: "  \t ", Command: "/search --next"},
			want:   "button label is empty",
		},
		{
			name:   "long label",
			button: Button{Label: strings.Repeat("x", maxButtonLabel+1), Command: "/search --next"},
			want:   "button label is too long",
		},
		{
			name:   "label newline",
			button: Button{Label: "next\nnow", Command: "/search --next"},
			want:   "button label contains a control character",
		},
		{
			name:   "empty command",
			button: Button{Label: "next"},
			want:   "button command is empty",
		},
		{
			name:   "no slash",
			button: Button{Label: "next", Command: "search --next"},
			want:   "must start with a slash",
		},
		{
			name:   "lone slash",
			button: Button{Label: "next", Command: "/"},
			want:   "button command has no name",
		},
		{
			name:   "command newline",
			button: Button{Label: "next", Command: "/search\n--next"},
			want:   "unsupported whitespace or control character",
		},
		{
			name:   "command tab",
			button: Button{Label: "next", Command: "/search\t--next"},
			want:   "unsupported whitespace or control character",
		},
		{
			name:   "command control character",
			button: Button{Label: "next", Command: "/search\x7f--next"},
			want:   "unsupported whitespace or control character",
		},
		{
			name:   "repeated space",
			button: Button{Label: "next", Command: "/search  --next"},
			want:   "contains repeated spaces",
		},
		{
			name:   "unicode space",
			button: Button{Label: "next", Command: "/search\u00a0--next"},
			want:   "unsupported whitespace or control character",
		},
		{
			name:   "long command",
			button: Button{Label: "next", Command: "/search " + strings.Repeat("x", maxButtonCommand)},
			want:   "button command is too long",
		},
		{
			name:   "long command name",
			button: Button{Label: "next", Command: "/" + strings.Repeat("x", 64)},
			want:   "has an invalid name",
		},
		{
			name:   "unregistered command",
			button: Button{Label: "next", Command: "/missing"},
			want:   `button command "/missing" is not registered`,
		},
		{
			name:   "unknown variant",
			button: Button{Label: "next", Command: "/search", Variant: "warning"},
			want:   `button variant "warning" is unknown`,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := b.ButtonsHTML(tt.button)
			if err == nil {
				t.Fatalf("❌ ButtonsHTML() = %q, want an error containing %q", got, tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("❌ ButtonsHTML() error = %q, want containing %q", err, tt.want)
			}
			if got != "" {
				t.Fatalf("❌ ButtonsHTML() returned %q on error, want empty", got)
			}
		})
	}
}

func TestButtonsHTMLReportsButtonIndex(t *testing.T) {
	t.Parallel()

	b := newButtonsBot()
	_, err := b.ButtonsHTML(
		Button{Label: "prev", Command: "/search --prev"},
		Button{Label: "next", Command: "/missing"},
	)
	if err == nil || !strings.Contains(err.Error(), "button 1") {
		t.Fatalf("❌ ButtonsHTML() error = %v, want it to name button 1", err)
	}

	if _, err := b.ButtonsHTML(); err == nil {
		t.Fatal("❌ ButtonsHTML() without buttons returned nil error, want an error")
	}
}
