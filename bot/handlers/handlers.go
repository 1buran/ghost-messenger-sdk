package handlers

import (
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/1buran/ghost-messenger/protocol"
)

// Access is the visibility level of a bot command in the manifest.
type Access = protocol.GhostBotManifest_Access

// The command access levels: public commands are available to every saved
// user, admin commands only to the bot admins.
const (
	Public = protocol.GhostBotManifest_PUBLIC
	Admin  = protocol.GhostBotManifest_ADMIN
)

type Action func(msg *protocol.GhostMessage)

type Handlers struct {
	acl map[string]Access // cmd access
	arg map[string]string // cmd args
	cmd map[string]Action
	des map[string]string // cmd description
	typ map[string]protocol.GhostBot_Type
	msg map[protocol.GhostMessage_Type]Action
	mu  sync.RWMutex
}

func NewHandlers() *Handlers {
	return &Handlers{
		acl: make(map[string]Access),
		arg: make(map[string]string),
		cmd: make(map[string]Action),
		des: make(map[string]string),
		typ: make(map[string]protocol.GhostBot_Type),
		msg: make(map[protocol.GhostMessage_Type]Action),
	}
}

func (h *Handlers) SetReplyOn(typ protocol.GhostMessage_Type, action Action) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.msg[typ] = action
}

// Set registers a bot-specific command. The client sends it in a CUSTOM frame;
// built-in mechanics use SetType with their frame type.
func (h *Handlers) Set(cmd, desc, arg string, access Access, action Action) {
	h.set(cmd, protocol.GhostBot_CUSTOM, desc, arg, access, action)
}

// SetType registers a command together with the frame a client must send for
// it. START, STOP, SUBSCRIBE, UNSUBSCRIBE, SUBSCRIPTIONS, HELP and UPDATE are
// the base mechanics; every other command is CUSTOM.
func (h *Handlers) SetType(
	cmd string,
	typ protocol.GhostBot_Type,
	desc, arg string,
	access Access,
	action Action,
) {
	h.set(cmd, typ, desc, arg, access, action)
}

func (h *Handlers) set(
	cmd string,
	typ protocol.GhostBot_Type,
	desc, arg string,
	access Access,
	action Action,
) {
	// A type a client does not know would make it reject the whole manifest.
	// Fall back to CUSTOM so a typo in a bot only weakens one command. MANIFEST
	// is a frame-only value and is above UPDATE.
	if typ < protocol.GhostBot_CUSTOM || typ > protocol.GhostBot_UPDATE {
		typ = protocol.GhostBot_CUSTOM
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	h.acl[cmd] = access
	h.arg[cmd] = arg
	h.cmd[cmd] = action
	h.des[cmd] = desc
	h.typ[cmd] = typ
}

// Match splits a legacy text command into its exact name and arguments. The
// name is matched as a whole token, so "/subscriptions" never matches
// "/subscribe".
func (h *Handlers) Match(text string) (name string, args []string, ok bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return "", nil, false
	}

	cmd := fields[0]
	h.mu.RLock()
	_, ok = h.cmd[cmd]
	h.mu.RUnlock()
	return cmd, fields[1:], ok
}

func (h *Handlers) Get(cmd string) Action {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return h.cmd[cmd]
}

func (h *Handlers) Desc(cmd string) string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return h.des[cmd]
}

func (h *Handlers) Arg(cmd string) string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return h.arg[cmd]
}

// IsAdmin reports whether the command is available to the bot admins only.
func (h *Handlers) IsAdmin(cmd string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return h.acl[cmd] == Admin
}

func (h *Handlers) GetReplyFor(typ protocol.GhostMessage_Type) Action {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return h.msg[typ]
}

func (h *Handlers) AllCommands() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return slices.Sorted(maps.Keys(h.cmd))
}

// Manifest returns the typed command menu for the viewer: admin commands are
// omitted unless admin is true. The commands are sorted by name so the bot
// sends the same menu on every update.
func (h *Handlers) Manifest(room string, admin bool) *protocol.GhostBotManifest {
	h.mu.RLock()
	defer h.mu.RUnlock()

	names := make([]string, 0, len(h.cmd))
	for name := range h.cmd {
		names = append(names, name)
	}
	slices.Sort(names)

	commands := make([]*protocol.GhostBotManifest_Command, 0, len(names))
	for _, name := range names {
		if !admin && h.acl[name] == Admin {
			continue
		}
		commands = append(commands, &protocol.GhostBotManifest_Command{
			Name:   name,
			Arg:    h.arg[name],
			Desc:   h.des[name],
			Type:   h.typ[name],
			Access: h.acl[name],
		})
	}
	return &protocol.GhostBotManifest{Commands: commands, Room: room}
}
