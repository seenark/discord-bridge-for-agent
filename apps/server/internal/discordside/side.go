// Package discordside is the Discord side: gateway connection, mention
// detection, debounce and follow-up timers, timeline assembly, attachment
// download, interaction handling, posting and DMs.
//
// OWNER: Discord agent. Everything in this package (side.go, adapter.go,
// events.go and new files) is yours, plus core/intake.go and its store file,
// and migrations 0300-0399. It talks to Core only through *core.Service and
// to Discord only through core.Discord (the same port the tests fake).
package discordside

import (
	"context"
	"log/slog"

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

// Side holds the debounce windows and routes events to Core.
type Side struct {
	d Deps
}

func New(d Deps) *Side {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Side{d: d}
}

// Start connects the gateway (when Adapter is the real one), registers the
// Send to Agent message command and the /pause and /status guild commands,
// and blocks until ctx is cancelled. Not called in dev mode without a token.
func (s *Side) Start(ctx context.Context) error {
	return core.ErrNotImplemented
}

// HandleEvent is the single entry point for inbound gateway events. It must
// be safe for concurrent use and must not block on timers: debounce fires
// through Clock.AfterFunc.
func (s *Side) HandleEvent(ctx context.Context, ev Event) error {
	return core.ErrNotImplemented
}
