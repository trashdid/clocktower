package catalog

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	// MaxActionIDLen bounds safe action IDs and trigger filenames.
	MaxActionIDLen = 128
	// MaxActionLabelLen bounds action labels.
	MaxActionLabelLen = 128
	// MaxActionDescriptionLen bounds action descriptions.
	MaxActionDescriptionLen = 512
	// DefaultActionCooldown is applied when an action omits cooldown.
	DefaultActionCooldown = 60 * time.Second
)

var safeNamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

// RawAction represents a top-level admin trigger action in services.yaml.
type RawAction struct {
	ID          string `yaml:"id"`
	Label       string `yaml:"label"`
	Description string `yaml:"description"`
	TriggerFile string `yaml:"trigger_file"`
	Cooldown    string `yaml:"cooldown"`
	Confirm     bool   `yaml:"confirm"`
	AdminOnly   *bool  `yaml:"admin_only"`
}

// Action is a validated, normalized admin trigger action. Actions are always admin-only.
type Action struct {
	ID          string
	Label       string
	Description *string
	TriggerFile string
	Cooldown    time.Duration
	Confirm     bool
	AdminOnly   bool
}

// IsSafeTriggerName reports whether name is a single safe path segment matching
// ^[a-zA-Z0-9._-]+$ with no traversal, separators, or NUL bytes.
func IsSafeTriggerName(name string) bool {
	if len(name) < 1 || len(name) > MaxActionIDLen {
		return false
	}
	if name == "." || name == ".." || strings.Contains(name, "..") {
		return false
	}
	if strings.ContainsAny(name, "/\\\x00") {
		return false
	}
	return safeNamePattern.MatchString(name)
}

func hasControlRune(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func validateActions(raw []RawAction) ([]Action, map[string]Action, error) {
	actions := make([]Action, 0, len(raw))
	byID := make(map[string]Action, len(raw))

	for i, ra := range raw {
		id := strings.TrimSpace(ra.ID)
		if id == "" {
			return nil, nil, fmt.Errorf("actions[%d]: id is required", i)
		}
		if !IsSafeTriggerName(id) {
			return nil, nil, fmt.Errorf("actions[%d]: invalid action id %q", i, id)
		}
		if _, dup := byID[id]; dup {
			return nil, nil, fmt.Errorf("actions[%d]: duplicate action id %q", i, id)
		}

		label := strings.TrimSpace(ra.Label)
		if label == "" {
			return nil, nil, fmt.Errorf("action %q: label is required", id)
		}
		if len(label) > MaxActionLabelLen || hasControlRune(label) {
			return nil, nil, fmt.Errorf("action %q: invalid label", id)
		}

		var descPtr *string
		if desc := strings.TrimSpace(ra.Description); desc != "" {
			if len(desc) > MaxActionDescriptionLen || hasControlRune(desc) {
				return nil, nil, fmt.Errorf("action %q: invalid description", id)
			}
			descPtr = &desc
		}

		triggerFile := strings.TrimSpace(ra.TriggerFile)
		if triggerFile == "" {
			return nil, nil, fmt.Errorf("action %q: trigger_file is required", id)
		}
		if !IsSafeTriggerName(triggerFile) {
			return nil, nil, fmt.Errorf("action %q: invalid trigger_file %q (must be a single safe filename)", id, triggerFile)
		}

		cooldown := DefaultActionCooldown
		if cd := strings.TrimSpace(ra.Cooldown); cd != "" {
			parsed, err := time.ParseDuration(cd)
			if err != nil || parsed <= 0 {
				return nil, nil, fmt.Errorf("action %q: invalid cooldown %q", id, cd)
			}
			cooldown = parsed
		}

		if ra.AdminOnly != nil && !*ra.AdminOnly {
			return nil, nil, fmt.Errorf("action %q: admin_only must be true", id)
		}

		a := Action{
			ID:          id,
			Label:       label,
			Description: descPtr,
			TriggerFile: triggerFile,
			Cooldown:    cooldown,
			Confirm:     ra.Confirm,
			AdminOnly:   true,
		}
		actions = append(actions, a)
		byID[id] = a
	}

	return actions, byID, nil
}
