package handlers

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/1buran/ghost-messenger/ghost/protocol"
)

type Action func(msg *protocol.GhostMessage)

type Handlers struct {
	arg map[string]string // cmd args
	cmd map[string]Action
	des map[string]string // cmd description
	msg map[protocol.GhostMessage_Type]Action
	mu  sync.RWMutex
}

func NewHandlers() *Handlers {
	return &Handlers{
		arg: make(map[string]string),
		cmd: make(map[string]Action),
		des: make(map[string]string),
		msg: make(map[protocol.GhostMessage_Type]Action),
	}
}

func (h *Handlers) SetReplyOn(typ protocol.GhostMessage_Type, action Action) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.msg[typ] = action
}

func (h *Handlers) Set(cmd, desc, arg string, action Action) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.arg[cmd] = arg
	h.cmd[cmd] = action
	h.des[cmd] = desc
}

func (h *Handlers) Regex() *regexp.Regexp {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return regexp.MustCompile(`^(` + strings.Join(slices.Sorted(maps.Keys(h.cmd)), "|") + `)`) // todo: "/subscribe" matches "/subscriptions" too, so the shorter command wins; sort by length desc or add a word boundary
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
