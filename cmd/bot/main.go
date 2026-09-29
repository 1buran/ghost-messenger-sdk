package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	sdk "github.com/1buran/ghost-messenger-sdk"
	"github.com/1buran/ghost-messenger-sdk/bot"
)

type EchoBot struct {
	bot.Bot
}

func (e *EchoBot) Echo(msg *bot.GhostMessage) {
	_ = e.SendAck(msg.GetId(), msg.SenderID())
	_, _ = e.SendMessage(msg.GetText(), msg.SenderID())
}

func (e *EchoBot) Pong(msg *bot.GhostMessage) {
	_, _ = e.SendMessage("pong", msg.SenderID())
}

func (e *EchoBot) TestHtml(msg *bot.GhostMessage) {
	// todo: SendHTML args are swapped: the first arg is the HTML content and
	// the second is the recipient GhostID; here msg.GetSenderId() is sent as
	// the HTML text and the HTML literal is used as the peer ID. Should be
	// e.SendHTML(`<div ...>`, msg.SenderID()).
	_, _ = e.SendHTML(msg.GetSenderId(),
		`<div class="flex flex-col gap-2 border-l border-ghost-rust/50 pl-3 my-2">
  <div class="flex items-center gap-2 text-ghost-rust font-bold">
    <i data-lucide="terminal" class="w-4 h-4"></i>
    <span>GHOST_SDK_VER_1.0</span>
  </div>
  <div class="text-[0.7rem] opacity-80 leading-relaxed">
    <p>⚡ <span class="text-ghost-neon">STATUS:</span> <span class="bg-green-900/30 px-1 text-green-400">ACTIVE</span></p>
    <p>🔗 <span class="text-ghost-neon">PEERS:</span> 12_CONNECTED</p>
  </div>
  <div class="mt-1 flex gap-2">
    <button class="text-[0.6rem] border border-ghost-rust/40 px-2 py-0.5 hover:bg-ghost-rust/20 transition-all">/SYNC</button>
    <button class="text-[0.6rem] border border-ghost-rust/40 px-2 py-0.5 hover:bg-ghost-rust/20 transition-all">/LOGS</button>
  </div>
</div>`)
}

func NewEchoBot(ctx context.Context) *EchoBot {
	home, _ := os.UserHomeDir()
	storagePath := filepath.Join(home, ".ghost-echo-bot")

	b, err := bot.NewBot(ctx, "Echo", storagePath)
	if err != nil {
		log.Fatalf("failed to create bot: %v", err)
	}

	if b, err = b.WithThrottle(2, time.Second); err != nil {
		log.Fatalf("failed to enable throttle: %v", err)
	}

	echo := &EchoBot{*b}
	echo.SetCommand("/ping", "ping bot", "", echo.Pong)
	echo.SetCommand("/html", "test html message", "", echo.TestHtml)
	echo.SetReply(bot.GhostMessageText, echo.Echo)
	return echo
}

// setupLogger sets the log level for the bot. GHOST_LOG_LEVEL controls it
// ("debug" enables the trace logs); an empty or invalid value means Info.
// The bot process has no UI sink, so records go to the console only.
func setupLogger() {
	sdk.SetLogLevel(os.Getenv("GHOST_LOG_LEVEL"))
}

func main() {
	setupLogger()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	echo := NewEchoBot(ctx)
	echo.RunForever(ctx)
}
