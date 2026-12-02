// Package config loads Relay's boot configuration from the environment.
// Every variable also accepts a *_FILE variant holding a path (Docker
// secrets). Boot configuration is never shown in the web app.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// DevOwnerID is the owner Discord ID used in dev mode when OWNER_DISCORD_ID is unset.
const DevOwnerID = "100000000000000001"

type Config struct {
	// Dev is RELAY_DEV=1: Discord is optional, cookies are not Secure, and
	// POST /api/auth/dev-login exists.
	Dev bool

	DiscordBotToken     string
	DiscordAppID        string
	DiscordClientSecret string
	OwnerDiscordID      string
	// PublicURL has no trailing slash. Used for the OAuth redirect and DM links.
	PublicURL string
	DataDir   string
	Port      int

	// DiscordAPIBase is the REST/OAuth origin ("https://discord.com/api/v10").
	// Not an env var: tests point it at a fake Discord OAuth server.
	DiscordAPIBase string
}

// Load reads the configuration through getenv (os.Getenv in production).
func Load(getenv func(string) string) (Config, error) {
	var errs []error
	read := func(name string) string {
		if path := getenv(name + "_FILE"); path != "" {
			b, err := os.ReadFile(path)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s_FILE: %w", name, err))
				return ""
			}
			return strings.TrimSpace(string(b))
		}
		return strings.TrimSpace(getenv(name))
	}

	c := Config{
		Dev:                 read("RELAY_DEV") == "1",
		DiscordBotToken:     read("DISCORD_BOT_TOKEN"),
		DiscordAppID:        read("DISCORD_APP_ID"),
		DiscordClientSecret: read("DISCORD_CLIENT_SECRET"),
		OwnerDiscordID:      read("OWNER_DISCORD_ID"),
		PublicURL:           strings.TrimRight(read("PUBLIC_URL"), "/"),
		DataDir:             read("DATA_DIR"),
		Port:                8080,
		DiscordAPIBase:      "https://discord.com/api/v10",
	}
	if c.DataDir == "" {
		c.DataDir = "/data"
	}
	if v := read("PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			errs = append(errs, fmt.Errorf("PORT %q is not a valid port", v))
		} else {
			c.Port = p
		}
	}

	if c.Dev {
		if c.OwnerDiscordID == "" {
			c.OwnerDiscordID = DevOwnerID
		}
		if c.PublicURL == "" {
			c.PublicURL = "http://localhost:" + strconv.Itoa(c.Port)
		}
	} else {
		required := []struct{ name, val string }{
			{"DISCORD_BOT_TOKEN", c.DiscordBotToken},
			{"DISCORD_APP_ID", c.DiscordAppID},
			{"DISCORD_CLIENT_SECRET", c.DiscordClientSecret},
			{"OWNER_DISCORD_ID", c.OwnerDiscordID},
			{"PUBLIC_URL", c.PublicURL},
		}
		for _, r := range required {
			if r.val == "" {
				errs = append(errs, fmt.Errorf("%s is required", r.name))
			}
		}
	}
	return c, errors.Join(errs...)
}

// DiscordEnabled reports whether the Discord side should start.
func (c Config) DiscordEnabled() bool { return c.DiscordBotToken != "" }

// CookieSecure is false only in dev mode (plain http on localhost).
func (c Config) CookieSecure() bool { return !c.Dev }

func (c Config) Addr() string { return ":" + strconv.Itoa(c.Port) }

// JobURL is the link DMs carry to a job page in the web app.
func (c Config) JobURL(id int64) string {
	return fmt.Sprintf("%s/jobs/%d", c.PublicURL, id)
}
