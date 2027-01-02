package catalog

import (
	"strings"
	"testing"
	"time"
)

const actionsBaseYAML = "version: 1\ngroups: []\n"

func TestActionsValidAndDefaults(t *testing.T) {
	yamlDoc := actionsBaseYAML + `actions:
  - id: "verify-backups"
    label: "Verify Backups"
    description: "Run restic verify"
    trigger_file: "backup-verify.trigger"
    cooldown: "30s"
    confirm: true
    admin_only: true
  - id: "rescan"
    label: "Rescan"
    trigger_file: "rescan.trigger"
`
	snap, err := ParseAndValidate([]byte(yamlDoc), time.Now(), 10)
	if err != nil {
		t.Fatalf("ParseAndValidate: %v", err)
	}
	if len(snap.Actions) != 2 || len(snap.ActionsByID) != 2 {
		t.Fatalf("actions = %d/%d, want 2/2", len(snap.Actions), len(snap.ActionsByID))
	}
	a := snap.ActionsByID["verify-backups"]
	if a.Cooldown != 30*time.Second || !a.Confirm || !a.AdminOnly || a.Description == nil {
		t.Errorf("unexpected action: %+v", a)
	}
	b := snap.ActionsByID["rescan"]
	if b.Cooldown != DefaultActionCooldown || b.Confirm || !b.AdminOnly || b.Description != nil {
		t.Errorf("unexpected defaults: %+v", b)
	}
}

func TestActionsAbsentIsValid(t *testing.T) {
	snap, err := ParseAndValidate([]byte(actionsBaseYAML), time.Now(), 10)
	if err != nil {
		t.Fatalf("ParseAndValidate: %v", err)
	}
	if len(snap.Actions) != 0 {
		t.Errorf("expected no actions, got %d", len(snap.Actions))
	}
}

func TestActionsValidationErrors(t *testing.T) {
	cases := map[string]string{
		"missing id":            "  - label: \"L\"\n    trigger_file: \"a.trigger\"\n",
		"unsafe id":             "  - id: \"a/b\"\n    label: \"L\"\n    trigger_file: \"a.trigger\"\n",
		"missing label":         "  - id: \"a\"\n    trigger_file: \"a.trigger\"\n",
		"missing trigger_file":  "  - id: \"a\"\n    label: \"L\"\n",
		"traversal trigger":     "  - id: \"a\"\n    label: \"L\"\n    trigger_file: \"../x\"\n",
		"slash trigger":         "  - id: \"a\"\n    label: \"L\"\n    trigger_file: \"a/b\"\n",
		"backslash trigger":     "  - id: \"a\"\n    label: \"L\"\n    trigger_file: \"a\\\\b\"\n",
		"dotdot trigger":        "  - id: \"a\"\n    label: \"L\"\n    trigger_file: \"..\"\n",
		"admin_only false":      "  - id: \"a\"\n    label: \"L\"\n    trigger_file: \"a.t\"\n    admin_only: false\n",
		"bad cooldown":          "  - id: \"a\"\n    label: \"L\"\n    trigger_file: \"a.t\"\n    cooldown: \"soon\"\n",
		"non-positive cooldown": "  - id: \"a\"\n    label: \"L\"\n    trigger_file: \"a.t\"\n    cooldown: \"0s\"\n",
		"duplicate id": "  - id: \"a\"\n    label: \"L\"\n    trigger_file: \"a.t\"\n" +
			"  - id: \"a\"\n    label: \"L2\"\n    trigger_file: \"b.t\"\n",
		"long label": "  - id: \"a\"\n    label: \"" + strings.Repeat("x", 200) + "\"\n    trigger_file: \"a.t\"\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseAndValidate([]byte(actionsBaseYAML+"actions:\n"+body), time.Now(), 10); err == nil {
				t.Fatalf("expected validation error for %s", name)
			}
		})
	}
}

func TestIsSafeTriggerName(t *testing.T) {
	good := []string{"a", "updates-refresh.trigger", "A_b-1.x"}
	bad := []string{"", ".", "..", "a..b", "a/b", "a\\b", "a b", "a\x00b", strings.Repeat("x", 129)}
	for _, g := range good {
		if !IsSafeTriggerName(g) {
			t.Errorf("%q should be safe", g)
		}
	}
	for _, b := range bad {
		if IsSafeTriggerName(b) {
			t.Errorf("%q should be unsafe", b)
		}
	}
}
