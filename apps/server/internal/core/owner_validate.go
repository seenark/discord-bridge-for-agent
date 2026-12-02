package core

import (
	"regexp"
	"strings"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

var (
	repoPattern     = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	categoryPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
)

const (
	maxSettingSeconds = 7 * 24 * 60 * 60
	maxRetentionDays  = 3650
	maxPlaybookLen    = 20000
	maxDescriptionLen = 500
)

// ValidRepo reports whether s has the form "owner/repo".
func ValidRepo(s string) bool { return repoPattern.MatchString(s) }

// CheckSettingsBounds is the owner-facing upper bound check that complements
// domain.Settings.Validate (which only enforces lower bounds). It returns a
// human-readable problem or "".
func CheckSettingsBounds(s domain.Settings) string {
	for _, f := range []struct {
		name string
		v    int
	}{
		{"debounce", s.DebounceSeconds},
		{"typing extension", s.TypingExtensionSeconds},
		{"debounce hard cap", s.DebounceHardCapSeconds},
		{"follow-up window", s.FollowUpWindowSeconds},
		{"lease", s.LeaseSeconds},
	} {
		if f.v > maxSettingSeconds {
			return f.name + " cannot exceed 7 days"
		}
	}
	if s.RetentionDays > maxRetentionDays {
		return "retention cannot exceed 3650 days"
	}
	return ""
}

func validateSettings(s domain.Settings) error {
	if p := s.Validate(); p != "" {
		return Invalid("%s", p)
	}
	if p := CheckSettingsBounds(s); p != "" {
		return Invalid("%s", p)
	}
	return nil
}

func ownCleanID(what, v string, required bool) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		if required {
			return "", Invalid("%s is required", what)
		}
		return "", nil
	}
	if len(v) > 64 || strings.ContainsAny(v, " \t\r\n/") {
		return "", Invalid("%s is not a valid Discord id", what)
	}
	return v, nil
}

// cleanMapping trims and validates a mapping request.
func cleanMapping(req api.MappingRequest) (api.MappingRequest, error) {
	var err error
	if req.ChannelID, err = ownCleanID("channel_id", req.ChannelID, true); err != nil {
		return req, err
	}
	if req.GuildID, err = ownCleanID("guild_id", req.GuildID, false); err != nil {
		return req, err
	}
	req.ChannelName = strings.TrimSpace(req.ChannelName)
	if len(req.ChannelName) > 100 {
		return req, Invalid("channel_name is longer than 100 characters")
	}
	req.Repo = strings.TrimSpace(req.Repo)
	if !ValidRepo(req.Repo) {
		return req, Invalid("repo must look like owner/repo")
	}
	return req, nil
}

// cleanCategory trims and validates a category request.
func cleanCategory(req api.CategoryRequest) (api.CategoryRequest, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	req.Playbook = strings.TrimSpace(req.Playbook)
	switch {
	case !categoryPattern.MatchString(req.Name):
		return req, Invalid("category name must be a slug: lowercase letters, digits and underscores, starting with a letter, at most 40 characters")
	case req.Description == "":
		return req, Invalid("category description is required")
	case len(req.Description) > maxDescriptionLen:
		return req, Invalid("category description is longer than %d characters", maxDescriptionLen)
	case req.Playbook == "":
		return req, Invalid("category playbook is required")
	case len(req.Playbook) > maxPlaybookLen:
		return req, Invalid("category playbook is longer than %d characters", maxPlaybookLen)
	}
	return req, nil
}
