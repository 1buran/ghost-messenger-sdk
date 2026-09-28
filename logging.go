package sdk

import "github.com/1buran/ghost-messenger/logging"

// Logger is the application logger of the messenger. The SDK, its bots and the
// node they run record through it, so a bot does not have to reach into the
// core for one: records go to the console and, inside an app, to the UI.
type Logger = logging.Logger

// NewLogger returns a logger scoped with a component name. The component is
// printed on the console in brackets: NewLogger("rutor-bot") renders the
// "[rutor-bot]" column. Build it once and keep it, rather than on every call.
func NewLogger(component string) *Logger {
	return logging.New(component)
}

// SetLogLevel applies the level named by name to every logger of the process,
// the bot's and the SDK's alike, because they share one level. An empty or
// unknown name means Info, so the usual call is
// SetLogLevel(os.Getenv("GHOST_LOG_LEVEL")).
func SetLogLevel(name string) {
	logging.SetLevel(logging.ParseLevel(name))
}
