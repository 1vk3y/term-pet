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
		"opencode":        SourceOpenCode,
		"open-code":       SourceOpenCode,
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
			name:      "agy startup snapshot detected via conversation_id",
			raw:       `{"conversation_id":"conv-boot","model":{"id":"gemini-4","display_name":"Gemini 4"},"workspace":{"current_dir":"/workspace/term-pet"}}`,
			wantSrc:   SourceAgy,
			wantState: buddy.StateIdle,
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
			name:      "claude StopFailure",
			raw:       `{"hook_event_name":"StopFailure","session_id":"s1","error":{"message":"rate limit"}}`,
			wantSrc:   SourceClaude,
			wantState: buddy.StateError,
			wantLabel: "error",
		},
		{
			name:      "claude SubagentStart official agent_type",
			raw:       `{"hook_event_name":"SubagentStart","session_id":"s1","agent_type":"Explore"}`,
			wantSrc:   SourceClaude,
			wantState: buddy.StateSubagentsRunning,
			wantSub:   1,
			wantLabel: "Explore",
		},
		{
			name:      "claude PostToolUse object error",
			raw:       `{"hook_event_name":"PostToolUse","tool_name":"Bash","error":{"message":"boom"}}`,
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
			name:      "gemini AfterTool object error",
			raw:       `{"hook_event_name":"AfterTool","tool_name":"write_file","error":{"code":500,"message":"disk full"}}`,
			wantSrc:   SourceGemini,
			wantState: buddy.StateError,
			wantLabel: "write_file",
		},
		{
			name:      "gemini AfterAgent error",
			raw:       `{"hook_event_name":"AfterAgent","status":"error"}`,
			wantSrc:   SourceGemini,
			wantState: buddy.StateError,
		},
		{
			name:      "codex modern hooks PermissionRequest not misclassified as claude",
			raw:       `{"hook_event_name":"PermissionRequest","thread_id":"thr-1","turn_id":"turn-2","tool_name":"shell"}`,
			wantSrc:   SourceCodex,
			wantState: buddy.StateWaitingApproval,
			wantLabel: "shell",
		},
		{
			name:      "codex modern hooks PreToolUse with tool_input command fallback",
			raw:       `{"hook_event_name":"PreToolUse","thread_id":"thr-1","tool_input":{"command":"go test ./..."}}`,
			wantSrc:   SourceCodex,
			wantState: buddy.StateWorking,
			wantLabel: "go",
		},
		{
			name:      "codex modern hooks PostToolUseFailure",
			raw:       `{"hook_event_name":"PostToolUseFailure","thread_id":"thr-1"}`,
			wantSrc:   SourceCodex,
			wantState: buddy.StateError,
			wantLabel: "error",
		},
		{
			name:      "codex modern hooks Stop",
			raw:       `{"hook_event_name":"Stop","thread_id":"thr-1","turn_id":"turn-2"}`,
			wantSrc:   SourceCodex,
			wantState: buddy.StateIdle,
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
			name:      "opencode session.status busy object",
			raw:       `{"type":"session.status","properties":{"sessionID":"oc-1","status":{"type":"busy"}}}`,
			wantSrc:   SourceOpenCode,
			wantState: buddy.StateWorking,
			wantLabel: "busy",
		},
		{
			name:      "opencode session.status idle object",
			raw:       `{"type":"session.status","properties":{"sessionID":"oc-1","status":{"type":"idle"}}}`,
			wantSrc:   SourceOpenCode,
			wantState: buddy.StateIdle,
		},
		{
			name:      "opencode session.status error",
			raw:       `{"type":"session.status","properties":{"sessionID":"oc-1","status":{"type":"error"}}}`,
			wantSrc:   SourceOpenCode,
			wantState: buddy.StateError,
		},
		{
			name:      "opencode session.idle",
			raw:       `{"type":"session.idle","properties":{"sessionID":"oc-1"}}`,
			wantSrc:   SourceOpenCode,
			wantState: buddy.StateIdle,
		},
		{
			name:      "opencode session.error",
			raw:       `{"type":"session.error","properties":{"sessionID":"oc-1","error":{"name":"APIError"}}}`,
			wantSrc:   SourceOpenCode,
			wantState: buddy.StateError,
			wantLabel: "error",
		},
		{
			name:      "opencode permission.asked with tool",
			raw:       `{"type":"permission.asked","properties":{"sessionID":"oc-1","tool":"bash"}}`,
			wantSrc:   SourceOpenCode,
			wantState: buddy.StateWaitingApproval,
			wantLabel: "bash",
		},
		{
			name:      "opencode permission.updated with permission field",
			raw:       `{"type":"permission.updated","properties":{"sessionID":"oc-1","permission":"edit"}}`,
			wantSrc:   SourceOpenCode,
			wantState: buddy.StateWaitingApproval,
			wantLabel: "edit",
		},
		{
			name:      "opencode permission.replied",
			raw:       `{"type":"permission.replied","properties":{"sessionID":"oc-1"}}`,
			wantSrc:   SourceOpenCode,
			wantState: buddy.StateWorking,
		},
		{
			name:      "opencode tool.execute.before",
			raw:       `{"type":"tool.execute.before","properties":{"sessionID":"oc-1","tool":"grep"}}`,
			wantSrc:   SourceOpenCode,
			wantState: buddy.StateWorking,
			wantLabel: "grep",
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

func TestNormalizeNestedAgyOfficialSnapshot(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	raw := []byte(`{
		"conversation_id": "conv-1",
		"agent_state": "working",
		"tool_confirmation_pending": false,
		"subagents": [{"name": "research", "status": "running"}],
		"model": {"id": "gemini-4", "display_name": "Gemini 4"},
		"workspace": {"current_dir": "/workspace/term-pet", "project_dir": "/workspace/term-pet"},
		"vcs": {"branch": "main", "dirty": true},
		"context_window": {"used_percentage": 42.6},
		"cwd": "/workspace/term-pet"
	}`)

	ev, err := Normalize(SourceAuto, raw, now)
	if err != nil {
		t.Fatalf("Normalize nested agy failed: %v", err)
	}
	if ev.Source != SourceAgy || ev.State != buddy.StateSubagentsRunning || ev.SubagentCount != 1 {
		t.Fatalf("unexpected source/state: %+v", ev)
	}
	if ev.Model != "Gemini 4" || ev.Branch != "main" || ev.ContextPct != 43 || ev.SessionID != "conv-1" {
		t.Fatalf("unexpected metadata: model=%q branch=%q ctx=%d sid=%q", ev.Model, ev.Branch, ev.ContextPct, ev.SessionID)
	}
	if title := FormatAgyTitle(raw); title != "⚡ agy · term-pet" {
		t.Fatalf("FormatAgyTitle nested = %q, want %q", title, "⚡ agy · term-pet")
	}
}

func TestNormalizeGeminiNotificationPermissionMessage(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	ev, err := Normalize(SourceGemini, []byte(`{"hook_event_name":"Notification","message":"Awaiting user approval for tool call"}`), now)
	if err != nil {
		t.Fatalf("Normalize gemini Notification failed: %v", err)
	}
	if ev.State != buddy.StateWaitingApproval || ev.Label != "approve?" {
		t.Fatalf("got (%q, %q), want (waiting_approval, approve?)", ev.State, ev.Label)
	}
}

func TestFormatAgyTitle(t *testing.T) {
	title := FormatAgyTitle([]byte(`{"agent_state":"working","tool_confirmation_pending":true,"conversation_title":"Refactor auth"}`))
	if title != "◈ agy · Refactor auth" {
		t.Fatalf("FormatAgyTitle = %q, want %q", title, "◈ agy · Refactor auth")
	}
	cwdTitle := FormatAgyTitle([]byte(`{"agent_state":"thinking","cwd":"/workspace/demo-app"}`))
	if cwdTitle != "✦ agy · demo-app" {
		t.Fatalf("FormatAgyTitle cwd = %q, want %q", cwdTitle, "✦ agy · demo-app")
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
