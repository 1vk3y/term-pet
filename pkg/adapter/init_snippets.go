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

# Then open a narrow companion pane (or run inside tmux):
term-pet tmux --buddy monster
# Or in any split terminal (Ghostty / iTerm2 / WezTerm / Zellij):
term-pet watch --buddy monster
# State file: %s
`, statePath), nil

	case SourceClaude:
		return fmt.Sprintf(`# Claude Code — Add hooks to ~/.claude/settings.json:
{
  "hooks": {
    "UserPromptSubmit":   [{ "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "PreToolUse":         [{ "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "PostToolUse":        [{ "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "PostToolUseFailure": [{ "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "PermissionRequest":  [{ "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "Notification":       [{ "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "SubagentStart":      [{ "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "SubagentStop":       [{ "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }],
    "Stop":               [{ "hooks": [{ "type": "command", "command": "term-pet emit --from claude --quiet" }] }]
  }
}

# Launch the companion pane:
term-pet watch --buddy monster
# State file: %s
`, statePath), nil

	case SourceGemini:
		return fmt.Sprintf(`# Gemini CLI — Add hooks to ~/.gemini/settings.json:
{
  "hooks": {
    "BeforeAgent":  [{ "hooks": [{ "type": "command", "command": "term-pet emit --from gemini --quiet" }] }],
    "BeforeTool":   [{ "hooks": [{ "type": "command", "command": "term-pet emit --from gemini --quiet" }] }],
    "AfterTool":    [{ "hooks": [{ "type": "command", "command": "term-pet emit --from gemini --quiet" }] }],
    "Notification": [{ "hooks": [{ "type": "command", "command": "term-pet emit --from gemini --quiet" }] }],
    "AfterAgent":   [{ "hooks": [{ "type": "command", "command": "term-pet emit --from gemini --quiet" }] }]
  }
}

# Launch the companion pane:
term-pet watch --buddy fire
# State file: %s
`, statePath), nil

	case SourceCodex:
		return fmt.Sprintf(`# OpenAI Codex CLI — Add notify hook to ~/.codex/config.toml:
notify = ["term-pet", "emit", "--from", "codex", "--quiet"]

# Launch the companion pane:
term-pet watch --buddy monster
# State file: %s
`, statePath), nil

	default:
		return "", fmt.Errorf("no init snippet for source %q (supported: agy, claude, gemini, codex)", source)
	}
}
