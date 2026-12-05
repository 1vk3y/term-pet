package adapter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/1vk3y/term-pet/pkg/buddy"
)

// Normalize parses a raw JSON payload emitted by an AI CLI hook, notify command,
// or session-state pipe and converts it into a sanitized canonical Event.
// When source is SourceAuto (or empty), the payload schema is auto-detected.
func Normalize(source Source, raw []byte, now time.Time) (Event, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return Event{}, fmt.Errorf("empty payload")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	if source == "" || source == SourceAuto {
		source = DetectSource(trimmed)
	}

	var (
		ev  Event
		err error
	)
	switch source {
	case SourceAgy:
		ev, err = parseAgy(trimmed, now)
	case SourceClaude:
		ev, err = parseClaude(trimmed, now)
	case SourceGemini:
		ev, err = parseGemini(trimmed, now)
	case SourceCodex:
		ev, err = parseCodex(trimmed, now)
	case SourceGeneric:
		ev, err = parseGeneric(trimmed, now)
	default:
		return Event{}, fmt.Errorf("unsupported source %q", source)
	}
	if err != nil {
		return Event{}, err
	}
	ev.Sanitize()
	return ev, nil
}

// DetectSource inspects distinct JSON field names and event names to identify
// which AI CLI produced raw. Falls back to SourceGeneric when ambiguous.
func DetectSource(raw []byte) Source {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return SourceGeneric
	}
	if _, ok := probe["agent_state"]; ok {
		return SourceAgy
	}
	if _, ok := probe["tool_confirmation_pending"]; ok {
		return SourceAgy
	}
	if _, ok := probe["terminationReason"]; ok {
		return SourceAgy
	}
	if _, ok := probe["fullyIdle"]; ok {
		return SourceAgy
	}
	if _, ok := probe["thread-id"]; ok {
		return SourceCodex
	}
	if _, ok := probe["turn-id"]; ok {
		return SourceCodex
	}
	if rawType, ok := probe["type"]; ok {
		var typ string
		if json.Unmarshal(rawType, &typ) == nil {
			lt := strings.ToLower(strings.TrimSpace(typ))
			if strings.HasPrefix(lt, "agent-turn-") || lt == "approval-requested" || lt == "exec-approval-request" || lt == "turn_failed" {
				return SourceCodex
			}
		}
	}
	if rawHook, ok := probe["hook_event_name"]; ok {
		var name string
		if json.Unmarshal(rawHook, &name) == nil {
			switch name {
			case "BeforeAgent", "AfterAgent", "BeforeModel", "AfterModel", "BeforeTool", "AfterTool", "BeforeToolSelection":
				return SourceGemini
			case "PreInvocation", "PostInvocation":
				return SourceAgy
			default:
				return SourceClaude
			}
		}
		return SourceClaude
	}
	if rawSrc, ok := probe["source"]; ok {
		var s string
		if json.Unmarshal(rawSrc, &s) == nil {
			if parsed, err := ParseSource(s); err == nil && parsed != SourceAuto {
				return parsed
			}
		}
	}
	return SourceGeneric
}

// agyPayload supports both agy's real-time title/statusLine JSON snapshot and
// agy hooks.json lifecycle payloads.
type agyPayload struct {
	AgentState              string               `json:"agent_state"`
	ToolConfirmationPending bool                 `json:"tool_confirmation_pending"`
	Subagents               []buddy.SubagentInfo `json:"subagents"`
	TaskCount               int                  `json:"task_count"`
	Model                   string               `json:"model"`
	ContextPercent          int                  `json:"context_percent"`
	ContextWindow           *struct {
		UsedPercentage float64 `json:"used_percentage"`
	} `json:"context_window"`
	Branch            string `json:"branch"`
	SessionID         string `json:"session_id"`
	ConversationTitle string `json:"conversation_title"`
	Workspace         string `json:"workspace"`

	// hooks.json fields
	HookEventName     string `json:"hook_event_name"`
	ToolName          string `json:"tool_name"`
	TerminationReason string `json:"terminationReason"`
	FullyIdle         *bool  `json:"fullyIdle"`
}

func parseAgy(raw []byte, now time.Time) (Event, error) {
	var p agyPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Event{}, fmt.Errorf("parse agy payload: %w", err)
	}

	ctxPct := p.ContextPercent
	if ctxPct == 0 && p.ContextWindow != nil && p.ContextWindow.UsedPercentage > 0 {
		ctxPct = int(math.Round(p.ContextWindow.UsedPercentage))
	}

	ev := Event{
		Version:    SchemaVersion,
		Source:     SourceAgy,
		Model:      p.Model,
		Branch:     p.Branch,
		ContextPct: ctxPct,
		SessionID:  p.SessionID,
		UpdatedAt:  now.UTC(),
	}

	// Prefer live snapshot schema when agent_state, tool_confirmation_pending, or subagents are present.
	if p.AgentState != "" || p.ToolConfirmationPending || len(p.Subagents) > 0 {
		snap := buddy.SessionSnapshot{
			AgentState:              p.AgentState,
			ToolConfirmationPending: p.ToolConfirmationPending,
			Subagents:               p.Subagents,
			TaskCount:               p.TaskCount,
			Model:                   p.Model,
			ContextPercent:          ctxPct,
			Branch:                  p.Branch,
			SessionID:               p.SessionID,
		}
		ev.State = buddy.ResolveState(snap)
		ev.SubagentCount = buddy.RunningSubagentCount(snap)
		ev.RawEvent = p.AgentState
		if p.ToolName != "" {
			ev.Label = p.ToolName
		} else if p.AgentState != "" && ev.State == buddy.StateWorking {
			ev.Label = strings.ToLower(strings.TrimSpace(p.AgentState))
		}
		return ev, nil
	}

	// Hook event mode (hooks.json)
	ev.RawEvent = p.HookEventName
	switch strings.TrimSpace(p.HookEventName) {
	case "PreToolUse":
		ev.State = buddy.StateWorking
		ev.Label = shortToolLabel(p.ToolName)
	case "PostToolUse", "PreInvocation":
		ev.State = buddy.StateWorking
		ev.Label = shortToolLabel(p.ToolName)
	case "PostInvocation":
		ev.State = buddy.StateWorking
	case "Stop":
		reason := strings.ToUpper(strings.TrimSpace(p.TerminationReason))
		if reason == "ERROR" {
			ev.State = buddy.StateError
			ev.Label = "error"
		} else {
			ev.State = buddy.StateIdle
		}
	case "SessionStart":
		ev.State = buddy.StateIdle
	default:
		if strings.EqualFold(p.TerminationReason, "ERROR") {
			ev.State = buddy.StateError
		} else if p.FullyIdle != nil && !*p.FullyIdle {
			ev.State = buddy.StateWorking
		} else {
			ev.State = buddy.StateIdle
		}
	}
	return ev, nil
}

// FormatAgyTitle renders a clean single-line window title from an agy `title`
// JSON payload so `term-pet emit --from agy --passthrough-title` can act as a
// drop-in `title` script without touching `statusLine`.
func FormatAgyTitle(raw []byte) string {
	var p agyPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return "agy"
	}
	snap := buddy.SessionSnapshot{
		AgentState:              p.AgentState,
		ToolConfirmationPending: p.ToolConfirmationPending,
		Subagents:               p.Subagents,
	}
	st := buddy.ResolveState(snap)
	icon := "·"
	switch st {
	case buddy.StateWaitingApproval:
		icon = "◈"
	case buddy.StateError:
		icon = "✕"
	case buddy.StateSubagentsRunning:
		icon = "⚡"
	case buddy.StateWorking:
		icon = "✦"
	}
	title := cleanField(p.ConversationTitle, 40)
	if title == "" {
		title = cleanField(p.Workspace, 32)
	}
	if title == "" {
		return icon + " agy"
	}
	return fmt.Sprintf("%s agy · %s", icon, title)
}

type claudePayload struct {
	HookEventName    string `json:"hook_event_name"`
	SessionID        string `json:"session_id"`
	ToolName         string `json:"tool_name"`
	NotificationType string `json:"notification_type"`
	Message          string `json:"message"`
	SubagentType     string `json:"subagent_type"`
	Error            string `json:"error"`
}

func parseClaude(raw []byte, now time.Time) (Event, error) {
	var p claudePayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Event{}, fmt.Errorf("parse claude payload: %w", err)
	}
	ev := Event{
		Version:   SchemaVersion,
		Source:    SourceClaude,
		SessionID: p.SessionID,
		RawEvent:  p.HookEventName,
		UpdatedAt: now.UTC(),
	}

	switch strings.TrimSpace(p.HookEventName) {
	case "PermissionRequest":
		ev.State = buddy.StateWaitingApproval
		ev.Label = shortToolLabel(p.ToolName)
	case "Notification":
		nt := strings.ToLower(strings.TrimSpace(p.NotificationType))
		msg := strings.ToLower(p.Message)
		switch {
		case nt == "permission_prompt" || nt == "elicitation_dialog" || strings.Contains(msg, "permission") || strings.Contains(msg, "approval"):
			ev.State = buddy.StateWaitingApproval
			ev.Label = "approve?"
		case nt == "idle_prompt" || strings.Contains(msg, "waiting for input"):
			ev.State = buddy.StateIdle
		default:
			ev.State = buddy.StateWorking
		}
	case "PostToolUseFailure":
		ev.State = buddy.StateError
		ev.Label = shortToolLabel(p.ToolName)
	case "SubagentStart":
		ev.State = buddy.StateSubagentsRunning
		ev.SubagentCount = 1
		ev.subagentDelta = 1
		ev.Label = shortToolLabel(p.SubagentType)
	case "SubagentStop":
		ev.State = buddy.StateWorking
		ev.subagentDelta = -1
	case "PreToolUse":
		tn := strings.ToLower(strings.TrimSpace(p.ToolName))
		if tn == "task" || tn == "agent" {
			ev.State = buddy.StateSubagentsRunning
			ev.SubagentCount = 1
			ev.Label = "subagent"
		} else {
			ev.State = buddy.StateWorking
			ev.Label = shortToolLabel(p.ToolName)
		}
	case "PostToolUse":
		if strings.TrimSpace(p.Error) != "" {
			ev.State = buddy.StateError
		} else {
			ev.State = buddy.StateWorking
		}
		ev.Label = shortToolLabel(p.ToolName)
	case "UserPromptSubmit":
		ev.State = buddy.StateWorking
		ev.Label = "thinking"
	case "Stop", "SessionStart", "SessionEnd":
		ev.State = buddy.StateIdle
	default:
		ev.State = buddy.StateIdle
	}
	return ev, nil
}

type geminiPayload struct {
	HookEventName    string `json:"hook_event_name"`
	SessionID        string `json:"session_id"`
	ToolName         string `json:"tool_name"`
	NotificationType string `json:"notification_type"`
	Status           string `json:"status"`
	Error            string `json:"error"`
}

func parseGemini(raw []byte, now time.Time) (Event, error) {
	var p geminiPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Event{}, fmt.Errorf("parse gemini payload: %w", err)
	}
	ev := Event{
		Version:   SchemaVersion,
		Source:    SourceGemini,
		SessionID: p.SessionID,
		RawEvent:  p.HookEventName,
		UpdatedAt: now.UTC(),
	}

	switch strings.TrimSpace(p.HookEventName) {
	case "Notification":
		nt := strings.ToLower(strings.TrimSpace(p.NotificationType))
		if strings.Contains(nt, "permission") || strings.Contains(nt, "confirm") || strings.Contains(nt, "approval") {
			ev.State = buddy.StateWaitingApproval
			ev.Label = "approve?"
		} else {
			ev.State = buddy.StateWorking
		}
	case "BeforeTool":
		ev.State = buddy.StateWorking
		ev.Label = shortToolLabel(p.ToolName)
	case "AfterTool", "AfterModel":
		if strings.EqualFold(p.Status, "error") || strings.TrimSpace(p.Error) != "" {
			ev.State = buddy.StateError
		} else {
			ev.State = buddy.StateWorking
		}
		ev.Label = shortToolLabel(p.ToolName)
	case "BeforeAgent", "BeforeModel", "BeforeToolSelection":
		ev.State = buddy.StateWorking
		ev.Label = "thinking"
	case "AfterAgent", "SessionStart", "SessionEnd":
		if strings.EqualFold(p.Status, "error") || strings.TrimSpace(p.Error) != "" {
			ev.State = buddy.StateError
		} else {
			ev.State = buddy.StateIdle
		}
	default:
		ev.State = buddy.StateIdle
	}
	return ev, nil
}

type codexPayload struct {
	Type     string `json:"type"`
	ThreadID string `json:"thread-id"`
	TurnID   string `json:"turn-id"`
	Command  string `json:"command"`
	Error    string `json:"error"`
}

func parseCodex(raw []byte, now time.Time) (Event, error) {
	var p codexPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Event{}, fmt.Errorf("parse codex payload: %w", err)
	}
	ev := Event{
		Version:   SchemaVersion,
		Source:    SourceCodex,
		SessionID: p.ThreadID,
		RawEvent:  p.Type,
		UpdatedAt: now.UTC(),
	}
	switch strings.ToLower(strings.TrimSpace(p.Type)) {
	case "approval-requested", "exec-approval-request", "apply-patch-approval-request":
		ev.State = buddy.StateWaitingApproval
		ev.Label = "approve?"
	case "error", "turn_failed", "task_failed":
		ev.State = buddy.StateError
	case "agent-turn-start", "task_started", "exec_command_begin", "patch_apply_begin":
		ev.State = buddy.StateWorking
		ev.Label = shortToolLabel(p.Command)
	case "subagent-start", "subagents_running":
		ev.State = buddy.StateSubagentsRunning
		ev.SubagentCount = 1
	case "agent-turn-complete", "task_complete", "idle":
		ev.State = buddy.StateIdle
	default:
		if strings.TrimSpace(p.Error) != "" {
			ev.State = buddy.StateError
		} else {
			ev.State = buddy.StateIdle
		}
	}
	return ev, nil
}

type genericPayload struct {
	Source        string `json:"source"`
	State         string `json:"state"`
	SubagentCount int    `json:"subagent_count"`
	Label         string `json:"label"`
	Model         string `json:"model"`
	Branch        string `json:"branch"`
	ContextPct    int    `json:"context_percent"`
	SessionID     string `json:"session_id"`
}

func parseGeneric(raw []byte, now time.Time) (Event, error) {
	var p genericPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Event{}, fmt.Errorf("parse generic payload: %w", err)
	}
	st := buddy.StateIdle
	if strings.TrimSpace(p.State) != "" {
		parsed, err := buddy.ParseBuddyState(p.State)
		if err != nil {
			return Event{}, err
		}
		st = parsed
	}
	src := SourceGeneric
	if strings.TrimSpace(p.Source) != "" {
		if ps, err := ParseSource(p.Source); err == nil && ps != SourceAuto {
			src = ps
		}
	}
	return Event{
		Version:       SchemaVersion,
		Source:        src,
		State:         st,
		SubagentCount: p.SubagentCount,
		Label:         p.Label,
		Model:         p.Model,
		Branch:        p.Branch,
		ContextPct:    p.ContextPct,
		SessionID:     p.SessionID,
		UpdatedAt:     now.UTC(),
	}, nil
}

func shortToolLabel(tool string) string {
	t := strings.TrimSpace(buddy.SanitizeLine(tool))
	if t == "" {
		return ""
	}
	// Trim long MCP namespaces like "mcp__github__create_issue" -> "create_issue".
	if idx := strings.LastIndex(t, "__"); idx >= 0 && idx+2 < len(t) {
		t = t[idx+2:]
	}
	if fields := strings.Fields(t); len(fields) > 0 {
		t = fields[0]
	}
	return buddy.TruncateToWidth(t, 18)
}
