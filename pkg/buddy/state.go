package buddy

import (
	"encoding/json"
	"fmt"
	"strings"
)

// BuddyState represents the visual animation state of Terminal Buddy.
type BuddyState string

const (
	StateIdle             BuddyState = "idle"
	StateWorking          BuddyState = "working"
	StateSubagentsRunning BuddyState = "subagents_running"
	StateWaitingApproval  BuddyState = "waiting_approval"
	StateError            BuddyState = "error"
)

// AllStates returns all supported Terminal Buddy states in canonical order.
func AllStates() []BuddyState {
	return []BuddyState{
		StateIdle,
		StateWorking,
		StateSubagentsRunning,
		StateWaitingApproval,
		StateError,
	}
}

// IsValid reports whether s is one of the recognized BuddyState values.
func (s BuddyState) IsValid() bool {
	switch s {
	case StateIdle, StateWorking, StateSubagentsRunning, StateWaitingApproval, StateError:
		return true
	default:
		return false
	}
}

// Label returns a short human-readable status label suitable for the dock footer.
func (s BuddyState) Label() string {
	switch s {
	case StateIdle:
		return "idle"
	case StateWorking:
		return "working"
	case StateSubagentsRunning:
		return "subagents"
	case StateWaitingApproval:
		return "approval?"
	case StateError:
		return "error!"
	default:
		return string(s)
	}
}

// ParseBuddyState parses a state string (case-insensitive) including convenient aliases.
func ParseBuddyState(raw string) (BuddyState, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "idle":
		return StateIdle, nil
	case "working", "work", "thinking", "tool_use", "reviewing":
		return StateWorking, nil
	case "subagents_running", "subagents", "subagent":
		return StateSubagentsRunning, nil
	case "waiting_approval", "approval", "waiting", "confirm":
		return StateWaitingApproval, nil
	case "error", "err", "fail", "failed":
		return StateError, nil
	default:
		return "", fmt.Errorf("unknown buddy state %q", raw)
	}
}

// SubagentInfo describes an active or historical subagent reported by agy.
type SubagentInfo struct {
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Role   string `json:"role,omitempty"`
	Status string `json:"status"`
}

// SessionSnapshot models the JSON session state payload emitted by agy
// (shared with statusLine and title integrations).
type SessionSnapshot struct {
	AgentState              string         `json:"agent_state"`
	ToolConfirmationPending bool           `json:"tool_confirmation_pending"`
	Subagents               []SubagentInfo `json:"subagents,omitempty"`
	TaskCount               int            `json:"task_count,omitempty"`
	TerminalWidth           int            `json:"terminal_width,omitempty"`
	TerminalHeight          int            `json:"terminal_height,omitempty"`
	Model                   string         `json:"model,omitempty"`
	ContextPercent          int            `json:"context_percent,omitempty"`
	Branch                  string         `json:"branch,omitempty"`
	SessionID               string         `json:"session_id,omitempty"`
}

// RunningSubagentCount returns the number of subagents whose status is "running".
func RunningSubagentCount(snapshot SessionSnapshot) int {
	count := 0
	for _, sa := range snapshot.Subagents {
		if strings.ToLower(strings.TrimSpace(sa.Status)) == "running" {
			count++
		}
	}
	return count
}

// ResolveState maps an agy SessionSnapshot to a BuddyState using strict priority:
//  1. tool_confirmation_pending == true -> StateWaitingApproval
//  2. agent_state == "error" -> StateError
//  3. any subagent entry has status == "running" -> StateSubagentsRunning
//  4. agent_state in {"thinking", "working", "tool_use", "reviewing"} -> StateWorking
//  5. default -> StateIdle
func ResolveState(snapshot SessionSnapshot) BuddyState {
	if snapshot.ToolConfirmationPending {
		return StateWaitingApproval
	}

	agentState := strings.ToLower(strings.TrimSpace(snapshot.AgentState))
	if agentState == "error" {
		return StateError
	}

	if RunningSubagentCount(snapshot) > 0 {
		return StateSubagentsRunning
	}

	switch agentState {
	case "thinking", "working", "tool_use", "reviewing":
		return StateWorking
	default:
		return StateIdle
	}
}

// ParseSessionSnapshot decodes a JSON payload from agy into a SessionSnapshot.
func ParseSessionSnapshot(data []byte) (SessionSnapshot, error) {
	var snap SessionSnapshot
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return snap, fmt.Errorf("empty session snapshot payload")
	}
	if err := json.Unmarshal([]byte(trimmed), &snap); err != nil {
		return SessionSnapshot{}, fmt.Errorf("parse session snapshot: %w", err)
	}
	return snap, nil
}

// SpeedMode controls animation playback cadence and aligns with agy's
// runningLightSpeed setting ("fast", "medium", "slow", "off").
type SpeedMode string

const (
	SpeedFast   SpeedMode = "fast"
	SpeedMedium SpeedMode = "medium"
	SpeedSlow   SpeedMode = "slow"
	SpeedOff    SpeedMode = "off"
)

// IsValid reports whether m is a supported SpeedMode.
func (m SpeedMode) IsValid() bool {
	switch m {
	case SpeedFast, SpeedMedium, SpeedSlow, SpeedOff:
		return true
	default:
		return false
	}
}

// Multiplier returns the FPS scale factor for the speed mode.
// SpeedOff returns 0, freezing animations on frame 0 for reduced motion.
func (m SpeedMode) Multiplier() float64 {
	switch m {
	case SpeedFast:
		return 1.6
	case SpeedMedium:
		return 1.0
	case SpeedSlow:
		return 0.5
	case SpeedOff:
		return 0.0
	default:
		return 1.0
	}
}

// ParseSpeedMode parses a runningLightSpeed string into a SpeedMode.
func ParseSpeedMode(raw string) (SpeedMode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "fast":
		return SpeedFast, nil
	case "medium", "normal", "":
		return SpeedMedium, nil
	case "slow":
		return SpeedSlow, nil
	case "off", "none", "reduced":
		return SpeedOff, nil
	default:
		return "", fmt.Errorf("invalid speed mode %q (expected fast, medium, slow, or off)", raw)
	}
}
