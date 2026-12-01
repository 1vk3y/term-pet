package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1vk3y/term-pet/pkg/buddy"
)

func TestDemoModelRightMarginAndUntouchedStatusLine(t *testing.T) {
	reg := buddy.NewRegistry()
	eng := buddy.NewEngine(reg)
	cfg := buddy.DefaultLayoutConfig()

	m := newDemoModel(eng, cfg, "", nil)
	m.width = 125
	m.height = 28

	// Opt-in default: Buddy disabled, statusLine intact at bottom.
	viewDisabled := m.View()
	linesDisabled := strings.Split(viewDisabled, "\n")
	lastLine := buddy.SanitizeLine(linesDisabled[len(linesDisabled)-1])
	if !strings.Contains(lastLine, "agy v1.5.20") || !strings.Contains(lastLine, "buddy: dock-right") {
		t.Fatalf("statusLine corrupted when disabled: %q", lastLine)
	}
	if strings.Contains(viewDisabled, ".----- monster") {
		t.Fatalf("buddy dock should not render when disabled")
	}

	// Enable via `/buddy monster` command (borderless TrueColor half-block pixel sprite).
	m.handleInput("/buddy monster")
	viewEnabled := m.View()
	if !strings.Contains(viewEnabled, "monster") || !strings.Contains(viewEnabled, "▀") || !strings.Contains(viewEnabled, "· idle") {
		t.Fatalf("expected floating pixel monster dock in viewport when enabled at 125 cols")
	}
	linesEnabled := strings.Split(viewEnabled, "\n")
	statusAfterEnable := buddy.SanitizeLine(linesEnabled[len(linesEnabled)-1])
	if !strings.Contains(statusAfterEnable, "agy v1.5.20") || strings.Contains(statusAfterEnable, "▀") {
		t.Fatalf("statusLine must never contain buddy art: %q", statusAfterEnable)
	}

	// Resize below minWidth (115 -> 100): dock must auto-hide while statusLine remains intact.
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(demoModel)
	viewNarrow := m.View()
	if strings.Contains(viewNarrow, "▀") {
		t.Fatalf("buddy dock must auto-hide when width=100 < 115")
	}
	if !strings.Contains(viewNarrow, "auto-hidden") {
		t.Fatalf("header should report auto-hidden state on narrow window")
	}

	// Restore wide window and toggle `/overlay`: dock must auto-hide.
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 130, Height: 28})
	m = updated.(demoModel)
	m.handleInput("/overlay")
	viewOverlay := m.View()
	if strings.Contains(viewOverlay, "▀") {
		t.Fatalf("buddy dock must auto-hide when /overlay is active")
	}
	if !strings.Contains(viewOverlay, "Mock /diff Overlay") {
		t.Fatalf("expected mock /diff overlay content")
	}

	// Exercise simulation commands, speed changes, ticks, and /quit.
	m.handleInput("/overlay") // close overlay
	m.handleInput("/state working")
	if eng.State() != buddy.StateWorking {
		t.Fatalf("expected working state, got %q", eng.State())
	}
	m.handleInput("/state subagents")
	if eng.State() != buddy.StateSubagentsRunning {
		t.Fatalf("expected subagents_running state, got %q", eng.State())
	}
	m.handleInput("/state approval")
	if eng.State() != buddy.StateWaitingApproval {
		t.Fatalf("expected waiting_approval state, got %q", eng.State())
	}
	m.handleInput("/state error")
	if eng.State() != buddy.StateError {
		t.Fatalf("expected error state, got %q", eng.State())
	}
	m.handleInput("/scheme light")
	if eng.ColorScheme() != buddy.ColorSchemeLight {
		t.Fatalf("expected light colorScheme, got %q", eng.ColorScheme())
	}
	m.handleInput("/speed off")
	if eng.Speed() != buddy.SpeedOff {
		t.Fatalf("expected SpeedOff, got %q", eng.Speed())
	}
	m.handleInput("/help")
	m.handleInput("normal chat message to test wrapping in the left column")
	if !m.handleInput("/quit") {
		t.Fatalf("expected /quit to request termination")
	}

	// Verify runPreview accepts both single theme and all on Dark/Light, and rejects unknown theme.
	if err := runPreview(reg, "monster", buddy.ColorSchemeDark); err != nil {
		t.Fatalf("runPreview(monster, dark) failed: %v", err)
	}
	if err := runPreview(reg, "fire", buddy.ColorSchemeLight); err != nil {
		t.Fatalf("runPreview(fire, light) failed: %v", err)
	}
	if err := runPreview(reg, "frie", buddy.ColorSchemeDark); err == nil {
		t.Fatalf("runPreview(frie) should fail with suggestion")
	}
}
