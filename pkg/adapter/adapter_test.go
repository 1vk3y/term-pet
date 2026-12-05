package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/1vk3y/term-pet/pkg/buddy"
)

func TestParseSourceAndAliases(t *testing.T) {
	cases := map[string]Source{
		"":                SourceAuto,
		"auto":            SourceAuto,
		"agy":             SourceAgy,
		"antigravity-cli": SourceAgy,
		"claude":          SourceClaude,
		"claude-code":     SourceClaude,
		"gemini":          SourceGemini,
		"gemini-cli":      SourceGemini,
		"codex":           SourceCodex,
		"openai-codex":    SourceCodex,
		"generic":         SourceGeneric,
		"manual":          SourceGeneric,
	}
	for in, want := range cases {
		got, err := ParseSource(in)
		if err != nil || got != want {
			t.Fatalf("ParseSource(%q) = (%q, %v), want %q", in, got, err, want)
		}
	}
	if _, err := ParseSource("unknown-cli"); err == nil {
		t.Fatalf("expected error for unknown source")
	}
}

func TestNormalizeAutoDetectionAcrossCLIs(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		raw       string
		wantSrc   Source
		wantState buddy.BuddyState
		wantSub   int
		wantLabel string
	}{
		{
			name:      "agy snapshot waiting approval overrides subagents",
			raw:       `{"agent_state":"working","tool_confirmation_pending":true,"subagents":[{"status":"running"}],"context_window":{"used_percentage":42.6}}`,
			wantSrc:   SourceAgy,
			wantState: buddy.StateWaitingApproval,
			wantSub:   1,
		},
		{
			name:      "agy snapshot subagents running",
			raw:       `{"agent_state":"working","subagents":[{"name":"a","status":"running"},{"name":"b","status":"running"},{"name":"c","status":"completed"}]}`,
			wantSrc:   SourceAgy,
			wantState: buddy.StateSubagentsRunning,
			wantSub:   2,
		},
		{
			name:      "agy hook Stop with ERROR",
			raw:       `{"hook_event_name":"Stop","terminationReason":"ERROR"}`,
			wantSrc:   SourceAgy,
			wantState: buddy.StateError,
			wantLabel: "error",
		},
		{
			name:      "claude PreToolUse MCP tool name shortened",
			raw:       `{"hook_event_name":"PreToolUse","session_id":"s1","tool_name":"mcp__github__create_issue"}`,
			wantSrc:   SourceClaude,
			wantState: buddy.StateWorking,
			wantLabel: "create_issue",
		},
		{
			name:      "claude PreToolUse Task treated as subagent",
			raw:       `{"hook_event_name":"PreToolUse","session_id":"s1","tool_name":"Task"}`,
			wantSrc:   SourceClaude,
			wantState: buddy.StateSubagentsRunning,
			wantSub:   1,
			wantLabel: "subagent",
		},
		{
			name:      "claude PermissionRequest",
			raw:       `{"hook_event_name":"PermissionRequest","tool_name":"Bash"}`,
			wantSrc:   SourceClaude,
			wantState: buddy.StateWaitingApproval,
			wantLabel: "Bash",
		},
		{
			name:      "claude Notification permission_prompt",
			raw:       `{"hook_event_name":"Notification","notification_type":"permission_prompt"}`,
			wantSrc:   SourceClaude,
			wantState: buddy.StateWaitingApproval,
		},
		{
			name:      "claude PostToolUseFailure",
			raw:       `{"hook_event_name":"PostToolUseFailure","tool_name":"Bash"}`,
			wantSrc:   SourceClaude,
			wantState: buddy.StateError,
			wantLabel: "Bash",
		},
		{
			name:      "gemini BeforeTool",
			raw:       `{"hook_event_name":"BeforeTool","tool_name":"run_shell_command"}`,
			wantSrc:   SourceGemini,
			wantState: buddy.StateWorking,
			wantLabel: "run_shell_command",
		},
		{
			name:      "gemini AfterAgent error",
			raw:       `{"hook_event_name":"AfterAgent","status":"error"}`,
			wantSrc:   SourceGemini,
			wantState: buddy.StateError,
		},
		{
			name:      "codex agent-turn-complete",
			raw:       `{"type":"agent-turn-complete","thread-id":"t-123","turn-id":"1"}`,
			wantSrc:   SourceCodex,
			wantState: buddy.StateIdle,
		},
		{
			name:      "codex approval-requested",
			raw:       `{"type":"approval-requested","thread-id":"t-123"}`,
			wantSrc:   SourceCodex,
			wantState: buddy.StateWaitingApproval,
		},
		{
			name:      "generic sanitized ANSI injection in label",
			raw:       `{"state":"working","label":"\u001b[31mrunning tests\u001b[0m","subagent_count":0}`,
			wantSrc:   SourceGeneric,
			wantState: buddy.StateWorking,
			wantLabel: "running tests",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ev, err := Normalize(SourceAuto, []byte(tc.raw), now)
			if err != nil {
				t.Fatalf("Normalize failed: %v", err)
			}
			if ev.Source != tc.wantSrc {
				t.Errorf("Source = %q, want %q", ev.Source, tc.wantSrc)
			}
			if ev.State != tc.wantState {
				t.Errorf("State = %q, want %q", ev.State, tc.wantState)
			}
			if ev.SubagentCount != tc.wantSub {
				t.Errorf("SubagentCount = %d, want %d", ev.SubagentCount, tc.wantSub)
			}
			if tc.wantLabel != "" && ev.Label != tc.wantLabel {
				t.Errorf("Label = %q, want %q", ev.Label, tc.wantLabel)
			}
			if err := buddy.ValidateRawLine(ev.Label); err != nil {
				t.Errorf("Label not sanitized: %v", err)
			}
		})
	}
}

func TestFormatAgyTitle(t *testing.T) {
	title := FormatAgyTitle([]byte(`{"agent_state":"working","tool_confirmation_pending":true,"conversation_title":"Refactor auth"}`))
	if title != "◈ agy · Refactor auth" {
		t.Fatalf("FormatAgyTitle = %q, want %q", title, "◈ agy · Refactor auth")
	}
	fallback := FormatAgyTitle([]byte(`not-json`))
	if fallback != "agy" {
		t.Fatalf("FormatAgyTitle invalid = %q, want agy", fallback)
	}
}

func TestEffectiveStateStalenessDecay(t *testing.T) {
	t0 := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	working := Event{State: buddy.StateWorking, UpdatedAt: t0}
	if st, stale := working.EffectiveState(t0.Add(30*time.Second), 45*time.Second); st != buddy.StateWorking || stale {
		t.Fatalf("expected active working at 30s, got (%q, stale=%v)", st, stale)
	}
	if st, stale := working.EffectiveState(t0.Add(50*time.Second), 45*time.Second); st != buddy.StateIdle || !stale {
		t.Fatalf("expected decayed idle at 50s, got (%q, stale=%v)", st, stale)
	}
	// Disabled timeout when idleAfter <= 0
	if st, stale := working.EffectiveState(t0.Add(time.Hour), 0); st != buddy.StateWorking || stale {
		t.Fatalf("idleAfter=0 must disable decay, got (%q, stale=%v)", st, stale)
	}

	// waiting_approval is held for at least MinApprovalHold (5m)
	approval := Event{State: buddy.StateWaitingApproval, UpdatedAt: t0}
	if st, stale := approval.EffectiveState(t0.Add(2*time.Minute), 45*time.Second); st != buddy.StateWaitingApproval || stale {
		t.Fatalf("approval should still be active at 2m, got (%q, stale=%v)", st, stale)
	}
	if st, stale := approval.EffectiveState(t0.Add(6*time.Minute), 45*time.Second); st != buddy.StateIdle || !stale {
		t.Fatalf("approval should decay after MinApprovalHold, got (%q, stale=%v)", st, stale)
	}
}

func TestAtomicStoreAndSubagentDeltaMerging(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "state.json")
	now := time.Now().UTC()

	start1, err := Normalize(SourceClaude, []byte(`{"hook_event_name":"SubagentStart","session_id":"abc","subagent_type":"research"}`), now)
	if err != nil {
		t.Fatalf("start1: %v", err)
	}
	if err := WriteEventAtomic(path, start1); err != nil {
		t.Fatalf("WriteEventAtomic start1: %v", err)
	}

	start2, err := Normalize(SourceClaude, []byte(`{"hook_event_name":"SubagentStart","session_id":"abc","subagent_type":"tests"}`), now)
	if err != nil {
		t.Fatalf("start2: %v", err)
	}
	if err := WriteEventAtomic(path, start2); err != nil {
		t.Fatalf("WriteEventAtomic start2: %v", err)
	}

	got, err := ReadEvent(path)
	if err != nil {
		t.Fatalf("ReadEvent: %v", err)
	}
	if got.State != buddy.StateSubagentsRunning || got.SubagentCount != 2 {
		t.Fatalf("after 2 starts got (%q, count=%d), want (subagents_running, 2)", got.State, got.SubagentCount)
	}

	stop1, _ := Normalize(SourceClaude, []byte(`{"hook_event_name":"SubagentStop","session_id":"abc"}`), now)
	if err := WriteEventAtomic(path, stop1); err != nil {
		t.Fatalf("WriteEventAtomic stop1: %v", err)
	}
	got, _ = ReadEvent(path)
	if got.State != buddy.StateSubagentsRunning || got.SubagentCount != 1 {
		t.Fatalf("after 1 stop got (%q, count=%d), want (subagents_running, 1)", got.State, got.SubagentCount)
	}

	stop2, _ := Normalize(SourceClaude, []byte(`{"hook_event_name":"SubagentStop","session_id":"abc"}`), now)
	_ = WriteEventAtomic(path, stop2)
	got, _ = ReadEvent(path)
	if got.State != buddy.StateWorking || got.SubagentCount != 0 {
		t.Fatalf("after 2nd stop got (%q, count=%d), want (working, 0)", got.State, got.SubagentCount)
	}

	// Verify oversized file is rejected cleanly.
	huge := filepath.Join(dir, "huge.json")
	if err := os.WriteFile(huge, []byte(strings.Repeat(" ", MaxStateFileBytes+16)), 0600); err != nil {
		t.Fatalf("write huge: %v", err)
	}
	if _, err := ReadEvent(huge); err == nil {
		t.Fatalf("expected error reading oversized state file")
	}
}

func TestInitSnippetsAllSources(t *testing.T) {
	for _, src := range AllSources() {
		snippet, err := InitSnippet(src, "/tmp/test-state.json")
		if err != nil {
			t.Fatalf("InitSnippet(%q) failed: %v", src, err)
		}
		if !strings.Contains(snippet, "term-pet") || !strings.Contains(snippet, "emit") {
			t.Fatalf("InitSnippet(%q) missing term-pet emit command:\n%s", src, snippet)
		}
	}
	if _, err := InitSnippet(SourceGeneric, ""); err == nil {
		t.Fatalf("expected error for unsupported init snippet source")
	}
}
