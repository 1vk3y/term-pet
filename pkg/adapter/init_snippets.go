package adapter

import (
	"fmt"
	"strings"
)

// InitSnippet returns a copy-paste integration snippet and setup guide for
// wiring the requested AI CLI into `term-pet emit` -> `term-pet watch`.
func InitSnippet(source Source, statePath string) (string, error) {
	if strings.TrimSpace(statePath) == "" {
		statePath = DefaultStatePath()
	}
	switch source {
	case SourceAgy:
		return fmt.Sprintf(`# Antigravity CLI (agy) — Zero statusLine impact!
# Add to ~/.gemini/antigravity-cli/settings.json under "title":
{
  "title": {
    "enabled": true,
    "type": "command",
    "command": "term-pet emit --from agy --passthrough-title --quiet"
  }
}

# Then open a narrow companion pane (inside tmux):
term-pet tmux --buddy monster
# Or in any split terminal (Ghostty / iTerm2 / WezTerm / Zellij):
term-pet watch --buddy monster
# State file: %s
`, statePath), nil

	case SourceClaude:
		return fmt.Sprintf(`# Claude Code — Merge into ~/.claude/settings.json under "hooks":
{
  "hooks": {
    "UserPromptSubmit":   [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "PreToolUse":         [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "PostToolUse":        [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "PostToolUseFailure": [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "PermissionRequest":  [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "Notification":       [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "SubagentStart":      [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "SubagentStop":       [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "StopFailure":        [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "Stop":               [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }]
  }
}

# Launch the companion pane:
term-pet watch --buddy monster
# State file: %s
`, statePath), nil

	case SourceGemini:
		return fmt.Sprintf(`# Gemini CLI — Merge into ~/.gemini/settings.json under "hooks":
# (--json-ok prints "{}" to stdout to satisfy Gemini CLI's strict JSON hook rule)
{
  "hooks": {
    "BeforeAgent":  [{ "hooks": [{ "type": "command", "command": "term-pet emit --from gemini --json-ok --quiet" }] }],
    "BeforeTool":   [{ "matcher": "*", "hooks": [{ "type": "command", "command": "term-pet emit --from gemini --json-ok --quiet" }] }],
    "AfterTool":    [{ "matcher": "*", "hooks": [{ "type": "command", "command": "term-pet emit --from gemini --json-ok --quiet" }] }],
    "Notification": [{ "hooks": [{ "type": "command", "command": "term-pet emit --from gemini --json-ok --quiet" }] }],
    "AfterAgent":   [{ "hooks": [{ "type": "command", "command": "term-pet emit --from gemini --json-ok --quiet" }] }]
  }
}

# Launch the companion pane:
term-pet watch --buddy fire
# State file: %s
`, statePath), nil

	case SourceCodex:
		return fmt.Sprintf(`# OpenAI Codex CLI — Recommended: modern lifecycle hooks (~/.codex/hooks.json)
# (After saving, open Codex and approve the hook in /hooks if prompted.)
{
  "hooks": {
    "UserPromptSubmit":  [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from codex --quiet" }] }],
    "PreToolUse":        [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from codex --quiet" }] }],
    "PostToolUse":       [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from codex --quiet" }] }],
    "PermissionRequest": [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from codex --quiet" }] }],
    "Stop":              [{ "matcher": "", "hooks": [{ "type": "command", "command": "term-pet emit --from codex --quiet" }] }]
  }
}

# Legacy fallback (turn-complete only, place near top of ~/.codex/config.toml):
# notify = ["term-pet", "emit", "--from", "codex", "--quiet"]

# Launch the companion pane:
term-pet watch --buddy monster
# State file: %s
`, statePath), nil

	case SourceOpenCode:
		return fmt.Sprintf(`# OpenCode — Save as ~/.config/opencode/plugins/term-pet.ts (or .opencode/plugins/term-pet.ts):
import type { Plugin } from "@opencode-ai/plugin";

const WATCHED = new Set([
  "session.status",
  "session.idle",
  "session.error",
  "permission.asked",
  "permission.updated",
  "permission.replied",
]);

export const TermPetPlugin: Plugin = async ({ $ }) => ({
  event: async ({ event }) => {
    if (!WATCHED.has(event.type)) return;
    await $`+"`term-pet emit --from opencode --quiet ${JSON.stringify(event)}`"+`.nothrow().quiet();
  },
});

# Launch the companion pane:
term-pet watch --buddy monster
# State file: %s
`, statePath), nil

	default:
		return "", fmt.Errorf("no init snippet for source %q (supported: agy, claude, gemini, codex, opencode)", source)
	}
}
