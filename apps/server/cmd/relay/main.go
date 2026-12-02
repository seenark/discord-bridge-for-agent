// Command relay runs the Relay server: Core, Agent API (MCP), Owner API, the
// embedded web app and, when a bot token is configured, the Discord side.
//
//	relay        serve (default)
//	relay seed   insert demo data for dev mode (implemented by the Core agent)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/clock"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/config"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/core"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/discordside"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/httpapi"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/webui"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "relay:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	logger := newLogger(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	var port core.Discord = &core.DevDiscord{Log: logger}
	var adapter *discordside.Adapter
	if cfg.DiscordEnabled() {
		if adapter, err = discordside.NewAdapter(cfg); err != nil {
			return err
		}
		port = adapter
	}

	svc := core.New(core.Deps{Store: st, Discord: port, Clock: clock.Real{}, Config: cfg, Log: logger})
	if err := svc.SeedCategories(ctx); err != nil {
		return fmt.Errorf("seed categories: %w", err)
	}

	if len(args) > 0 {
		switch args[0] {
		case "seed":
			return svc.SeedDemo(ctx)
		default:
			return fmt.Errorf("unknown command %q (usage: relay [seed])", args[0])
		}
	}
	return serve(ctx, cfg, logger, svc, port)
}

func serve(ctx context.Context, cfg config.Config, logger *slog.Logger, svc *core.Service, port core.Discord) error {
	if !cfg.Dev {
		gin.SetMode(gin.ReleaseMode)
	}
	handler := httpapi.NewRouter(httpapi.Deps{Svc: svc, Log: logger, Web: webui.FS()})
	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	svc.StartBackground(ctx)

	failed := make(chan error, 2)
	if cfg.DiscordEnabled() {
		side := discordside.New(discordside.Deps{Svc: svc, Discord: port, Clock: clock.Real{}, Config: cfg, Log: logger})
		go func() {
			if err := side.Start(ctx); err != nil && ctx.Err() == nil {
				failed <- fmt.Errorf("discord side: %w", err)
			}
		}()
	} else {
		logger.Warn("DISCORD_BOT_TOKEN is empty: Discord side not started (dev mode)")
	}

	go func() {
		logger.Info("listening", "addr", cfg.Addr(), "dev", cfg.Dev, "data_dir", cfg.DataDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			failed <- err
		}
	}()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func newLogger(cfg config.Config) *slog.Logger {
	if cfg.Dev {
		return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, nil))
}
