package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1vk3y/term-pet/pkg/adapter"
	"github.com/1vk3y/term-pet/pkg/buddy"
)

func TestEmitAndInitAndListAndPreviewAndTmuxDryRun(t *testing.T) {
	dir := t.TempDir()
	stateFile := filepath.Join(dir, "state.json")

	// 1. Emit Claude Code PermissionRequest via stdin.
	var out, errBuf bytes.Buffer
	code := run(
		[]string{"emit", "--from", "claude", "--state-file", stateFile},
		strings.NewReader(`{"hook_event_name":"PermissionRequest","tool_name":"Bash"}`),
		&out, &errBuf,
	)
	if code != 0 {
		t.Fatalf("emit claude failed (code=%d): %s", code, errBuf.String())
	}
	ev, err := adapter.ReadEvent(stateFile)
	if err != nil {
		t.Fatalf("ReadEvent: %v", err)
	}
	if ev.Source != adapter.SourceClaude || ev.State != buddy.StateWaitingApproval || ev.Label != "Bash" {
		t.Fatalf("unexpected emitted event: %+v", ev)
	}

	// 2. Emit agy snapshot with --passthrough-title (official nested model/workspace/vcs schema).
	out.Reset()
	errBuf.Reset()
	code = run(
		[]string{"emit", "--from", "agy", "--passthrough-title", "--state-file", stateFile},
		strings.NewReader(`{"conversation_id":"conv-1","agent_state":"working","subagents":[{"status":"running"},{"status":"running"}],"model":{"id":"gemini-4","display_name":"Gemini 4"},"workspace":{"current_dir":"/workspace/term-pet"},"vcs":{"branch":"main","dirty":true},"context_window":{"used_percentage":42.6}}`),
		&out, &errBuf,
	)
	if code != 0 {
		t.Fatalf("emit agy failed: %s", errBuf.String())
	}
	if !strings.Contains(out.String(), "⚡ agy · term-pet") {
		t.Fatalf("expected passthrough title, got %q", out.String())
	}
	ev, _ = adapter.ReadEvent(stateFile)
	if ev.State != buddy.StateSubagentsRunning || ev.SubagentCount != 2 || ev.Model != "Gemini 4" || ev.Branch != "main" || ev.ContextPct != 43 {
		t.Fatalf("unexpected agy event: %+v", ev)
	}

	// 2b. Emit Gemini CLI hook with --json-ok (strict JSON stdout rule).
	out.Reset()
	errBuf.Reset()
	code = run(
		[]string{"emit", "--from", "gemini", "--json-ok", "--state-file", stateFile},
		strings.NewReader(`{"hook_event_name":"BeforeTool","tool_name":"run_shell_command"}`),
		&out, &errBuf,
	)
	if code != 0 || out.String() != "{}\n" {
		t.Fatalf("emit gemini --json-ok = (code=%d, out=%q, err=%q), want (0, \"{}\\\\n\")", code, out.String(), errBuf.String())
	}

	// 2c. Emit Gemini CLI hook with --json-ok --quiet on invalid JSON still prints "{}\n" and exits 0.
	out.Reset()
	errBuf.Reset()
	code = run(
		[]string{"emit", "--from", "gemini", "--json-ok", "--quiet", "--state-file", stateFile},
		strings.NewReader(`{bad-json`),
		&out, &errBuf,
	)
	if code != 0 || out.String() != "{}\n" {
		t.Fatalf("emit --json-ok --quiet invalid = (code=%d, out=%q), want (0, \"{}\\\\n\")", code, out.String())
	}

	// 2d. Emit OpenCode plugin event via positional JSON argument.
	out.Reset()
	errBuf.Reset()
	code = run(
		[]string{"emit", "--from", "opencode", "--state-file", stateFile, `{"type":"permission.asked","properties":{"sessionID":"oc-1","tool":"bash"}}`},
		nil,
		&out, &errBuf,
	)
	if code != 0 {
		t.Fatalf("emit opencode failed (code=%d): %s", code, errBuf.String())
	}
	ev, _ = adapter.ReadEvent(stateFile)
	if ev.Source != adapter.SourceOpenCode || ev.State != buddy.StateWaitingApproval || ev.Label != "bash" {
		t.Fatalf("unexpected opencode event: %+v", ev)
	}

	// 3. Emit explicit manual override without stdin JSON.
	out.Reset()
	errBuf.Reset()
	code = run(
		[]string{"emit", "--state", "error", "--label", "build failed", "--state-file", stateFile},
		strings.NewReader(""),
		&out, &errBuf,
	)
	if code != 0 {
		t.Fatalf("emit manual failed: %s", errBuf.String())
	}
	ev, _ = adapter.ReadEvent(stateFile)
	if ev.State != buddy.StateError || ev.Label != "build failed" {
		t.Fatalf("unexpected manual event: %+v", ev)
	}

	// 4. Quiet mode never breaks upstream CLI hooks on malformed JSON.
	out.Reset()
	errBuf.Reset()
	code = run(
		[]string{"emit", "--quiet", "--state-file", stateFile},
		strings.NewReader("{bad-json"),
		&out, &errBuf,
	)
	if code != 0 {
		t.Fatalf("expected exit 0 with --quiet, got %d", code)
	}

	// 5. Strict (non-quiet) mode returns non-zero on malformed JSON.
	out.Reset()
	errBuf.Reset()
	code = run(
		[]string{"emit", "--state-file", stateFile},
		strings.NewReader("{bad-json"),
		&out, &errBuf,
	)
	if code == 0 {
		t.Fatalf("expected non-zero exit without --quiet on malformed JSON")
	}

	// 6. init prints copy-paste setup snippets for all 5 supported CLIs.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"init", "all", "--state-file", stateFile}, nil, &out, &errBuf); code != 0 {
		t.Fatalf("init all failed: %s", errBuf.String())
	}
	for _, needle := range []string{"--from agy", "--from claude", "StopFailure", "--from gemini", "--json-ok", "--from codex", "--from opencode"} {
		if !strings.Contains(out.String(), needle) {
			t.Fatalf("init all output missing %q", needle)
		}
	}

	// 7. tmux --dry-run produces non-focus-stealing horizontal split args.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"tmux", "--dry-run", "--buddy", "fire", "--width", "26", "--color-scheme", "light"}, nil, &out, &errBuf); code != 0 {
		t.Fatalf("tmux --dry-run failed: %s", errBuf.String())
	}
	cmdLine := out.String()
	for _, want := range []string{"tmux split-window -h -d -l 26", "watch", "--buddy fire", "--color-scheme light"} {
		if !strings.Contains(cmdLine, want) {
			t.Fatalf("tmux dry-run missing %q: %s", want, cmdLine)
		}
	}

	// 8. list & preview & version.
	out.Reset()
	if code := run([]string{"list"}, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "monster") || !strings.Contains(out.String(), "fire") {
		t.Fatalf("list failed (code=%d): %s", code, out.String())
	}
	out.Reset()
	if code := run([]string{"preview", "monster", "--color-scheme", "dark"}, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "▀") {
		t.Fatalf("preview failed (code=%d): %s", code, errBuf.String())
	}
	out.Reset()
	if code := run([]string{"version"}, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), Version) {
		t.Fatalf("version failed: %s", out.String())
	}
}

func TestWatchModelRenderingHotkeysAndStaleness(t *testing.T) {
	reg := buddy.NewRegistry()
	eng := buddy.NewEngine(reg)
	eng.SetEnabled(true)

	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	m := newWatchModel(eng, "", 30*time.Second, false)
	m.nowFn = func() time.Time { return now }
	m.width = 28
	m.height = 14

	// Initial borderless floating render contains half-block pixel sprite & caption.
	v := m.View()
	if !strings.Contains(v, "▀") || !strings.Contains(v, "· idle") {
		t.Fatalf("expected floating sprite and idle caption in watch view:\n%s", v)
	}
	if strings.Contains(v, ".---") {
		t.Fatalf("watch view must remain borderless")
	}

	// Simulate incoming live event via watchPollMsg.
	ev := adapter.Event{
		Version:   adapter.SchemaVersion,
		Source:    adapter.SourceClaude,
		State:     buddy.StateWorking,
		Label:     "go test",
		UpdatedAt: now,
	}
	updated, _ := m.Update(watchPollMsg{modTime: now, ev: &ev, changed: true})
	m = updated.(watchModel)
	if eng.State() != buddy.StateWorking {
		t.Fatalf("expected working state after poll, got %q", eng.State())
	}
	vWork := buddy.StripEscapeSequences(m.View())
	if !strings.Contains(vWork, "claude · go test") {
		t.Fatalf("expected sub-label 'claude · go test', got:\n%s", vWork)
	}

	// Advance clock past idleAfter (30s) -> decays cleanly back to idle!
	now = now.Add(40 * time.Second)
	updated, _ = m.Update(watchTickMsg(now))
	m = updated.(watchModel)
	if eng.State() != buddy.StateIdle {
		t.Fatalf("expected stale working state to decay to idle, got %q", eng.State())
	}

	// Hotkeys: t cycles theme (monster -> fire), c toggles color scheme (dark -> light), 4 previews approval.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	m = updated.(watchModel)
	if eng.ActiveThemeName() != "fire" {
		t.Fatalf("expected 't' to switch to fire, got %q", eng.ActiveThemeName())
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	m = updated.(watchModel)
	if eng.ColorScheme() != buddy.ColorSchemeLight {
		t.Fatalf("expected 'c' to toggle light scheme, got %q", eng.ColorScheme())
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'4'}})
	m = updated.(watchModel)
	if eng.State() != buddy.StateWaitingApproval {
		t.Fatalf("expected '4' to trigger waiting_approval, got %q", eng.State())
	}

	// Compact pane resize fallback: never panics or corrupts layout.
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 14, Height: 4})
	m = updated.(watchModel)
	smallView := m.View()
	if !strings.Contains(smallView, "approve?") {
		t.Fatalf("expected compact fallback caption when pane is tiny, got %q", smallView)
	}
}
