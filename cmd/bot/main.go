package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	sdk "github.com/1buran/ghost-messenger-sdk"
	"github.com/1buran/ghost-messenger-sdk/bot"
)

type EchoBot struct {
	*bot.Bot
}

// Echo sends the same text back; the bot acknowledges the incoming message.
func (e *EchoBot) Echo(msg *bot.GhostMessage) {
	_, _ = e.SendMessage(msg.GetText(), msg.SenderID())
}

func (e *EchoBot) Pong(msg *bot.GhostMessage) {
	_, _ = e.SendMessage("pong", msg.SenderID())
}

func (e *EchoBot) TestHtml(msg *bot.GhostMessage) {
	_, _ = e.SendHTML(`<div class="flex flex-col gap-2 border-l border-ghost-rust/50 pl-3 my-2">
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
</div>`, msg.SenderID())
}

// logger reports the start-up failures of the example bot.
var logger = sdk.NewLogger("bot")

func NewEchoBot(ctx context.Context) (*EchoBot, error) {
	home, _ := os.UserHomeDir()
	storagePath := filepath.Join(home, ".ghost-echo-bot")

	b, err := bot.NewBot(ctx, "Echo", storagePath)
	if err != nil {
		return nil, fmt.Errorf("failed to create bot: %w", err)
	}

	// accept a message per second per user at most and track a hundred users at
	// once; without the option the bot throttles nothing.
	if b, err = b.WithThrottle(100, time.Second); err != nil {
		return nil, fmt.Errorf("failed to enable the throttle: %w", err)
	}

	echo := &EchoBot{b}
	echo.SetCommand("/ping", "ping bot", "", echo.Pong)
	echo.SetCommand("/html", "test html message", "", echo.TestHtml)
	echo.SetReply(bot.GhostMessageText, echo.Echo)
	return echo, nil
}

// setupLogger sets the log level for the bot. GHOST_LOG_LEVEL controls it
// ("debug" enables the trace logs); an empty or invalid value means Info.
// The bot process has no UI sink, so records go to the console only.
func setupLogger() {
	sdk.SetLogLevel(os.Getenv("GHOST_LOG_LEVEL"))
}

func main() {
	setupLogger()

	if err := run(); err != nil {
		logger.Fail("failed to start the bot", "error", err)
		os.Exit(1)
	}
}

// run creates the bot and serves it until the context is cancelled.
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	echo, err := NewEchoBot(ctx)
	if err != nil {
		return err
	}

	echo.RunForever(ctx)
	return nil
}
