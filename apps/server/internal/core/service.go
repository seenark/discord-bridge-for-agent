// Package core is Relay's Core: jobs, leases, settings, categories,
// approvals, notifications and retention. Service is its only entry point;
// HTTP handlers, MCP tools and the Discord side call Service methods and
// never touch the store directly.
//
// File ownership (see docs/architecture.md):
//
//	service.go, errors.go, discord_port.go, settings.go, audit.go, seed.go  foundation
//	jobs.go    Core agent (jobs, leases, approval, notifications, retention)
//	intake.go  Discord agent (bundles, follow-ups, dedupe)
//	owner.go   Owner API agent (sessions, mappings, categories, keys, import/export)
package core

import (
	"log/slog"
	"sync/atomic"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/clock"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/config"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
)

type Deps struct {
	Store   *store.Store
	Discord Discord
	Clock   clock.Clock
	Config  config.Config
	Log     *slog.Logger
}

type Service struct {
	store   *store.Store
	discord Discord
	clock   clock.Clock
	cfg     config.Config
	log     *slog.Logger

	// settings is the cached settings row; nil means "load on next read".
	settings atomic.Pointer[domain.Settings]

	// owner holds the in-memory API key failure limiter (owner.go).
	owner ownerMem
}

func New(d Deps) *Service {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	return &Service{store: d.Store, discord: d.Discord, clock: d.Clock, cfg: d.Config, log: log}
}

func (s *Service) Config() config.Config { return s.cfg }
func (s *Service) Clock() clock.Clock    { return s.clock }
