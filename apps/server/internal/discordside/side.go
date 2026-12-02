// Package discordside is the Discord side: gateway connection, mention
// detection, debounce and follow-up timers, timeline assembly, attachment
// download, interaction handling, posting and DMs. It talks to Core only
// through *core.Service and to Discord only through core.Discord (the same
// port the tests fake).
package discordside

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/clock"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/config"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/core"
)

type Deps struct {
	Svc     *core.Service
	Discord core.Discord
	Clock   clock.Clock
	Config  config.Config
	Log     *slog.Logger
}

// ownerRolesTTL is how long the owner's roles in a guild are cached.
const ownerRolesTTL = 5 * time.Minute

// Side holds the debounce windows and routes events to Core.
type Side struct {
	d Deps

	mu       sync.Mutex // guards everything below; timers fire on other goroutines
	runCtx   context.Context
	windows  map[windowKey]*window
	roles    map[string]cachedRoles
	ownerID  string
	registry map[string]bool // guilds whose commands are registered (gateway only)
}

type cachedRoles struct {
	ids     []string
	expires time.Time
}

func New(d Deps) *Side {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Side{
		d:        d,
		runCtx:   context.Background(),
		windows:  map[windowKey]*window{},
		roles:    map[string]cachedRoles{},
		ownerID:  d.Config.OwnerDiscordID,
		registry: map[string]bool{},
	}
}

// Start connects the gateway (the real Adapter), registers the Send to Agent
// message command and the /pause and /status guild commands, and blocks until
// ctx is cancelled. Not called in dev mode without a token.
func (s *Side) Start(ctx context.Context) error {
	adapter, ok := s.d.Discord.(*Adapter)
	if !ok {
		return fmt.Errorf("discord side: Start needs the discordgo Adapter, got %T", s.d.Discord)
	}
	s.mu.Lock()
	s.runCtx = ctx
	s.mu.Unlock()
	return adapter.run(ctx, s)
}

func (s *Side) baseCtx() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runCtx
}

// HandleEvent is the single entry point for inbound gateway events. It is
// safe for concurrent use and never blocks on timers: debounce fires through
// Clock.AfterFunc.
func (s *Side) HandleEvent(ctx context.Context, ev Event) error {
	switch e := ev.(type) {
	case MessageCreate:
		return s.onMessage(ctx, e.Message)
	case TypingStart:
		s.onTyping(ctx, e)
		return nil
	case InteractionCreate:
		return s.onInteraction(ctx, e)
	default:
		return fmt.Errorf("discord side: unknown event %T", ev)
	}
}
