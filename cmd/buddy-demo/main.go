package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/1vk3y/term-pet/pkg/buddy"
)

const (
	tickInterval      = 80 * time.Millisecond
	statePollInterval = 400 * time.Millisecond
)

func main() {
	var (
		buddyFlag  string
		demoFlag   bool
		minWidth   int
		speedFlag  string
		schemeFlag string
		stateFile  string
		customDir  string
		previewArg string
	)

	flag.StringVar(&buddyFlag, "buddy", "", "Enable Terminal Buddy immediately with the given theme (e.g. monster, fire, or a local custom JSON theme)")
	flag.BoolVar(&demoFlag, "demo", false, "Start interactive TUI in /buddy demo carousel mode")
	flag.IntVar(&minWidth, "min-width", buddy.DefaultMinTerminalWidth, "Minimum terminal width in columns before auto-hiding the right-margin dock")
	flag.StringVar(&speedFlag, "speed", string(buddy.SpeedMedium), "Animation speed mode: fast, medium, slow, or off (reduced motion)")
	flag.StringVar(&schemeFlag, "color-scheme", string(buddy.ColorSchemeDark), "Terminal color scheme adaptation: dark or light")
	flag.StringVar(&stateFile, "state-file", "", "Optional path to a JSON file containing agy SessionSnapshot payloads to mirror live session state")
	flag.StringVar(&customDir, "custom-dir", "", "Optional additional directory to load custom *.json themes from")
	flag.StringVar(&previewArg, "preview", "", "Non-interactive TrueColor preview: pass a theme name or 'all' to print frames and dimensions to stdout")
	flag.Parse()

	speedMode, err := buddy.ParseSpeedMode(speedFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}
	colorScheme, err := buddy.ParseColorScheme(schemeFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	reg := buddy.NewRegistry()
	dirs := buddy.DefaultCustomDirs()
	if strings.TrimSpace(customDir) != "" {
		dirs = append([]string{customDir}, dirs...)
	}
	loadRes := buddy.LoadCustomThemesIntoRegistry(reg, dirs)

	engine := buddy.NewEngine(reg)
	_ = engine.SetSpeed(speedMode)
	_ = engine.SetColorScheme(colorScheme)

	// Non-interactive preview mode for quick visual inspection and testing.
	if strings.TrimSpace(previewArg) != "" {
		if err := runPreview(reg, strings.TrimSpace(previewArg), colorScheme); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// Apply startup flags (--buddy / --demo).
	var startupMsgs []string
	for _, w := range loadRes.Warnings {
		startupMsgs = append(startupMsgs, "[theme warning] "+w.String())
	}
	if len(loadRes.Loaded) > 0 {
		names := make([]string, len(loadRes.Loaded))
		for i, t := range loadRes.Loaded {
			names[i] = t.Name
		}
		startupMsgs = append(startupMsgs, fmt.Sprintf("Loaded %d local custom theme(s): %s", len(loadRes.Loaded), strings.Join(names, ", ")))
	}

	if demoFlag {
		res := buddy.ExecuteCommand(engine, "/buddy demo on")
		startupMsgs = append(startupMsgs, res.Message)
	} else if strings.TrimSpace(buddyFlag) != "" {
		res := buddy.ApplyStartupFlag(engine, buddyFlag)
		startupMsgs = append(startupMsgs, res.Message)
	}

	cfg := buddy.DefaultLayoutConfig()
	if minWidth > 0 {
		cfg.MinTerminalWidth = minWidth
		if minWidth < buddy.DefaultMinTerminalWidth {
			convW := minWidth - (buddy.BuiltinWidth + buddy.FloatingMarginExtraWidth + cfg.DockPadding)
			if convW < 36 {
				convW = 36
			}
			if convW < cfg.MinConversationWidth {
				cfg.MinConversationWidth = convW
			}
		}
	}

	m := newDemoModel(engine, cfg, stateFile, startupMsgs)
	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "tui error: %v\n", err)
		os.Exit(1)
	}
}

func runPreview(reg *buddy.Registry, target string, scheme buddy.ColorScheme) error {
	if !scheme.IsValid() {
		scheme = buddy.ColorSchemeDark
	}
	var themes []*buddy.Theme
	if strings.EqualFold(target, "all") {
		themes = reg.List()
	} else {
		t, ok := reg.Get(target)
		if !ok {
			suggestions := reg.Suggest(target, 3)
			return fmt.Errorf("%s", buddy.FormatUnknownThemeMessage(target, suggestions))
		}
		themes = []*buddy.Theme{t}
	}

	useColor := os.Getenv("NO_COLOR") == ""
	fmt.Printf("Terminal Buddy Preview (%d theme(s), scheme=%s)\n", len(themes), scheme)
	fmt.Println(strings.Repeat("─", 78))

	states := buddy.AllStates()
	for _, t := range themes {
		modeTag := t.EffectiveRenderMode()
		if t.IsPixel() {
			modeTag = fmt.Sprintf("pixel %dx%dpx -> %dx%d cells", t.Width, t.Height*2, t.Width, t.Height)
		} else {
			modeTag = fmt.Sprintf("text %dx%d", t.Width, t.Height)
		}
		fmt.Printf("\n  %s  (%s)  [%s, source=%s]\n", t.Name, t.DisplayName, modeTag, t.Source)
		if t.Description != "" {
			fmt.Printf("  \x1b[38;2;130;144;170m%s\x1b[0m\n", t.Description)
		}
		fmt.Println()

		// Render frame 0 of all 5 states cleanly side by side (3 + 2) as borderless
		// floating sprites (with TrueColor half-blocks adapted for scheme).
		rowGroups := [][]buddy.BuddyState{
			{states[0], states[1], states[2]},
			{states[3], states[4]},
		}
		for _, grp := range rowGroups {
			docks := make([][]string, len(grp))
			maxH := 0
			for i, st := range grp {
				anim, eff := t.ResolveAnimation(st)
				var lines, ansiLines []string
				color := buddy.ColorDefault
				if len(anim.Frames) > 0 {
					lines = anim.Frames[0].Lines
					color = anim.Frames[0].Color
					if t.IsPixel() && len(anim.Frames[0].Pixels) > 0 {
						ansiLines = buddy.CompileHalfBlockANSIForScheme(anim.Frames[0].Pixels, t.CompiledPalette(), t.Width, t.Height*2, scheme)
					} else {
						ansiLines = anim.Frames[0].ANSILines
					}
				}
				rf := buddy.RenderedFrame{
					ThemeName:      t.Name,
					DisplayName:    t.DisplayName,
					RenderMode:     t.EffectiveRenderMode(),
					ColorScheme:    scheme,
					State:          st,
					EffectiveState: eff,
					FrameIndex:     0,
					FrameCount:     len(anim.Frames),
					Width:          t.Width,
					Height:         t.Height,
					Color:          color,
					Lines:          lines,
					ANSILines:      ansiLines,
				}
				dock := buddy.RenderFloatingDock(rf, useColor)
				docks[i] = dock
				if len(dock) > maxH {
					maxH = len(dock)
				}
			}

			padW := t.Width + buddy.FloatingMarginExtraWidth
			for row := 0; row < maxH; row++ {
				parts := make([]string, len(docks))
				for i, dock := range docks {
					if row < len(dock) {
						parts[i] = dock[row]
					} else {
						parts[i] = strings.Repeat(" ", padW)
					}
				}
				fmt.Println("  " + strings.Join(parts, "   "))
			}
			fmt.Println()
		}

		var stats []string
		for _, st := range states {
			anim, _ := t.ResolveAnimation(st)
			stats = append(stats, fmt.Sprintf("%s:%df@%dfps", st, len(anim.Frames), anim.FPS))
		}
		if useColor {
			fmt.Printf("  \x1b[38;2;100;116;139mAnimations: %s\x1b[0m\n", strings.Join(stats, " | "))
		} else {
			fmt.Printf("  Animations: %s\n", strings.Join(stats, " | "))
		}
		fmt.Println(strings.Repeat("─", 78))
	}
	return nil
}

// --- Bubble Tea Interactive Demo Model ---

type tickMsg time.Time
type statePollMsg struct {
	snap *buddy.SessionSnapshot
	err  error
}

type chatEntry struct {
	role string // "user", "assistant", "system"
	text string
}

type demoModel struct {
	engine      *buddy.Engine
	cfg         buddy.LayoutConfig
	stateFile   string
	lastStateTs time.Time

	width  int
	height int

	input   string
	history []string
	histIdx int
	entries []chatEntry

	// Mock agy statusLine metadata (kept completely separate from Terminal Buddy).
	statusModel  string
	statusCtxPct int
	statusBranch string
}

func newDemoModel(engine *buddy.Engine, cfg buddy.LayoutConfig, stateFile string, startupMsgs []string) demoModel {
	entries := []chatEntry{
		{role: "system", text: "Welcome to Antigravity CLI (agy) — Terminal Buddy Reference Prototype"},
		{role: "user", text: "Refactor auth middleware and verify concurrent subagent tests"},
		{role: "assistant", text: "* Reading pkg/auth/middleware.go and checking token expiry paths..."},
		{role: "assistant", text: "* Terminal Buddy renders ONLY in the right-hand blank space of this viewport."},
		{role: "assistant", text: "* Bottom prompt box and statusLine stay 100% untouched at every terminal size."},
		{role: "system", text: "Try: /buddy, /buddy monster, /buddy fire, /buddy list, /buddy demo, /buddy frie, /buddy off"},
		{role: "system", text: "Sim: /state idle|working|subagents|approval|error, /scheme dark|light, /speed fast|medium|slow|off, /overlay, /quit"},
	}
	for _, msg := range startupMsgs {
		entries = append(entries, chatEntry{role: "system", text: msg})
	}
	return demoModel{
		engine:       engine,
		cfg:          cfg,
		stateFile:    stateFile,
		width:        120,
		height:       30,
		histIdx:      -1,
		entries:      entries,
		statusModel:  "gemini",
		statusCtxPct: 24,
		statusBranch: "feat/terminal-buddy",
	}
}

func (m demoModel) Init() tea.Cmd {
	cmds := []tea.Cmd{scheduleTick()}
	if m.stateFile != "" {
		cmds = append(cmds, pollStateFileCmd(m.stateFile))
	}
	return tea.Batch(cmds...)
}

func scheduleTick() tea.Cmd {
	return tea.Tick(tickInterval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func pollStateFileCmd(path string) tea.Cmd {
	return tea.Tick(statePollInterval, func(time.Time) tea.Msg {
		data, err := os.ReadFile(path)
		if err != nil {
			return statePollMsg{err: err}
		}
		snap, err := buddy.ParseSessionSnapshot(data)
		if err != nil {
			return statePollMsg{err: err}
		}
		return statePollMsg{snap: &snap}
	})
}

func (m demoModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		m.engine.Tick(tickInterval)
		return m, scheduleTick()

	case statePollMsg:
		if msg.snap != nil {
			m.engine.ApplySnapshot(*msg.snap)
			if msg.snap.Model != "" {
				m.statusModel = msg.snap.Model
			}
			if msg.snap.ContextPercent > 0 {
				m.statusCtxPct = msg.snap.ContextPercent
			}
			if msg.snap.Branch != "" {
				m.statusBranch = msg.snap.Branch
			}
			m.lastStateTs = time.Now()
		}
		if m.stateFile != "" {
			return m, pollStateFileCmd(m.stateFile)
		}
		return m, nil

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEsc:
			return m, tea.Quit

		case tea.KeyEnter:
			cmdText := strings.TrimSpace(m.input)
			m.input = ""
			m.histIdx = -1
			if cmdText == "" {
				return m, nil
			}
			m.history = append(m.history, cmdText)
			if m.handleInput(cmdText) {
				return m, tea.Quit
			}
			return m, nil

		case tea.KeyBackspace:
			if len(m.input) > 0 {
				runes := []rune(m.input)
				m.input = string(runes[:len(runes)-1])
			}
			return m, nil

		case tea.KeyUp:
			if len(m.history) > 0 {
				if m.histIdx < 0 {
					m.histIdx = len(m.history) - 1
				} else if m.histIdx > 0 {
					m.histIdx--
				}
				m.input = m.history[m.histIdx]
			}
			return m, nil

		case tea.KeyDown:
			if m.histIdx >= 0 {
				if m.histIdx < len(m.history)-1 {
					m.histIdx++
					m.input = m.history[m.histIdx]
				} else {
					m.histIdx = -1
					m.input = ""
				}
			}
			return m, nil

		case tea.KeySpace:
			m.input += " "
			return m, nil

		case tea.KeyRunes:
			m.input += string(msg.Runes)
			return m, nil
		}
	}
	return m, nil
}

func (m *demoModel) handleInput(line string) (quit bool) {
	if buddy.IsBuddyCommand(line) {
		res := buddy.ExecuteCommand(m.engine, line)
		for _, outLine := range strings.Split(res.Message, "\n") {
			m.appendEntry("system", outLine)
		}
		return false
	}

	fields := strings.Fields(line)
	if len(fields) == 0 {
		return false
	}

	switch strings.ToLower(fields[0]) {
	case "/quit", "/exit", "quit", "exit":
		return true

	case "/state":
		if len(fields) < 2 {
			m.appendEntry("system", "Usage: /state <idle | working | subagents | approval | error>")
			return false
		}
		st, err := buddy.ParseBuddyState(fields[1])
		if err != nil {
			m.appendEntry("system", err.Error())
			return false
		}
		if m.engine.DemoMode() {
			m.engine.SetDemoMode(false)
		}
		if st == buddy.StateSubagentsRunning {
			m.engine.ApplySnapshot(buddy.SessionSnapshot{
				AgentState: "working",
				Subagents: []buddy.SubagentInfo{
					{Name: "tests", Status: "running"},
					{Name: "lint", Status: "running"},
				},
			})
		} else if st == buddy.StateWaitingApproval {
			m.engine.ApplySnapshot(buddy.SessionSnapshot{
				AgentState:              "tool_use",
				ToolConfirmationPending: true,
			})
		} else {
			m.engine.ApplySnapshot(buddy.SessionSnapshot{
				AgentState: string(st),
			})
		}
		m.appendEntry("system", fmt.Sprintf("Simulated agy session state -> %s", st))
		return false

	case "/speed":
		if len(fields) < 2 {
			m.appendEntry("system", fmt.Sprintf("Current speed: %s. Usage: /speed <fast|medium|slow|off>", m.engine.Speed()))
			return false
		}
		mode, err := buddy.ParseSpeedMode(fields[1])
		if err != nil {
			m.appendEntry("system", err.Error())
			return false
		}
		_ = m.engine.SetSpeed(mode)
		extra := ""
		if mode == buddy.SpeedOff {
			extra = " (reduced motion: frozen on frame 0)"
		}
		m.appendEntry("system", fmt.Sprintf("Set runningLightSpeed -> %s%s", mode, extra))
		return false

	case "/scheme":
		if len(fields) < 2 {
			m.appendEntry("system", fmt.Sprintf("Current colorScheme: %s. Usage: /scheme <dark|light>", m.engine.ColorScheme()))
			return false
		}
		scheme, err := buddy.ParseColorScheme(fields[1])
		if err != nil {
			m.appendEntry("system", err.Error())
			return false
		}
		_ = m.engine.SetColorScheme(scheme)
		m.appendEntry("system", fmt.Sprintf("Set colorScheme -> %s (adaptive saturation & contrast active)", scheme))
		return false

	case "/overlay":
		m.cfg.OverlayActive = !m.cfg.OverlayActive
		if m.cfg.OverlayActive {
			m.appendEntry("system", "Opened mock /diff overlay — Terminal Buddy auto-hidden.")
		} else {
			m.appendEntry("system", "Closed mock /diff overlay — Terminal Buddy restored.")
		}
		return false

	case "/help":
		m.appendEntry("system", "Commands: /buddy | /buddy <theme> | /buddy list | /buddy demo | /buddy off")
		m.appendEntry("system", "Controls: /state <idle|working|subagents|approval|error> | /speed <fast|medium|slow|off> | /overlay | /quit")
		return false

	default:
		m.appendEntry("user", line)
		m.appendEntry("assistant", fmt.Sprintf("Acknowledged (%d chars). Buddy state=%s, enabled=%v.", len(line), m.engine.State(), m.engine.Enabled()))
		return false
	}
}

func (m *demoModel) appendEntry(role, text string) {
	m.entries = append(m.entries, chatEntry{role: role, text: text})
	if len(m.entries) > 80 {
		m.entries = m.entries[len(m.entries)-80:]
	}
}

// --- Lip Gloss Modern Minimalist Styles ---

var (
	headerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#94A3B8"))

	promptBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("#334155")).
				Padding(0, 1)

	statusBarStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#1E2233")).
			Foreground(lipgloss.Color("#94A3B8")).
			Padding(0, 1)

	overlayBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("#475569")).
				Padding(0, 1)

	userMsgStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC")).Bold(true)
	assistMsgStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#E2E8F0"))
	sysMsgStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#64748B"))
)

func semanticStyle(token string) lipgloss.Style {
	switch token {
	case buddy.ColorMuted:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#64748B"))
	case buddy.ColorAccent:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#67E8F9"))
	case buddy.ColorSuccess:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#4ADE80"))
	case buddy.ColorWarning:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#FBBF24"))
	case buddy.ColorError:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#FB7185"))
	default:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#CBD5E1"))
	}
}

func (m demoModel) View() string {
	w := m.width
	h := m.height
	if w < 40 {
		w = 40
	}
	if h < 12 {
		h = 12
	}

	// Reserve fixed vertical chrome:
	//   1 line: top header
	//   3 lines: sticky prompt box (rounded border + 1 input row)
	//   1 line: untouched bottom statusLine bar
	const chromeHeight = 5
	viewportH := h - chromeHeight
	if viewportH < 4 {
		viewportH = 4
	}

	frame := m.engine.CurrentFrame()
	metrics := buddy.ComputeViewportMetrics(w, h, frame.Width, frame.Height, m.cfg, m.engine.Enabled())

	// 1. Top header bar
	dockBadge := "buddy: off"
	if m.engine.Enabled() {
		if metrics.Visible {
			dockBadge = fmt.Sprintf("buddy: %s [%s] (right-margin)", frame.ThemeName, frame.State.Label())
		} else {
			dockBadge = fmt.Sprintf("buddy: auto-hidden (%s)", metrics.HideReason)
		}
	}
	topHeader := headerStyle.Render(buddy.ClampAndPadLine(
		fmt.Sprintf(" Antigravity CLI (agy) Prototype  |  %dx%d  |  %s", w, h, dockBadge),
		w,
	))

	// 2. Conversation Viewport (with right-margin Terminal Buddy dock when visible)
	var viewportBlock string
	if m.cfg.OverlayActive {
		overlayBody := strings.Join([]string{
			"Mock /diff Overlay (Full-Width Alternate View)",
			"",
			"  diff --git a/pkg/buddy/layout.go b/pkg/buddy/layout.go",
			"  + Terminal Buddy automatically hides while /diff, /artifact, /help, or /swarm board is open.",
			"  + Zero layout jitter, zero residue, and zero interference with bottom statusLine.",
			"",
			"Type /overlay to close this overlay and restore the right-margin Terminal Buddy dock.",
		}, "\n")
		innerW := w - 4
		if innerW < 20 {
			innerW = 20
		}
		box := overlayBorderStyle.Width(innerW).Height(viewportH - 2).Render(overlayBody)
		viewportBlock = padLinesToHeight(box, viewportH)
	} else {
		viewportBlock = m.renderConversationViewport(w, viewportH, frame, metrics)
	}

	// 3. Sticky bottom prompt box (100% untouched by Terminal Buddy)
	promptInnerW := w - 4
	if promptInnerW < 10 {
		promptInnerW = 10
	}
	promptLine := "> " + m.input + "_"
	promptLine = buddy.ClampAndPadLine(promptLine, promptInnerW)
	promptBox := promptBorderStyle.Width(promptInnerW).Render(promptLine)

	// 4. Untouched bottom statusLine bar (NEVER contains Terminal Buddy)
	statusText := fmt.Sprintf(
		"agy v1.5.20 | model: %s | ctx: %d%% | branch: %s | state: %s | speed: %s | buddy: dock-right",
		m.statusModel, m.statusCtxPct, m.statusBranch, m.engine.State(), m.engine.Speed(),
	)
	statusInnerW := w - 2
	if statusInnerW < 10 {
		statusInnerW = 10
	}
	statusBar := statusBarStyle.Render(buddy.ClampAndPadLine(statusText, statusInnerW))

	return strings.Join([]string{
		topHeader,
		viewportBlock,
		promptBox,
		statusBar,
	}, "\n")
}

func (m demoModel) renderConversationViewport(termW, viewportH int, frame buddy.RenderedFrame, metrics buddy.ViewportMetrics) string {
	// Prepare left-column conversation lines scrolled to the bottom of the viewport.
	leftW := termW
	if metrics.Visible {
		leftW = metrics.LeftWidth
	}
	rawConvLines := m.buildWrappedConversationLines(leftW)
	if len(rawConvLines) > viewportH {
		rawConvLines = rawConvLines[len(rawConvLines)-viewportH:]
	}

	// If dock is hidden (disabled, narrow terminal, short height), render clean full-width conversation.
	if !metrics.Visible || viewportH < metrics.DockOuterH {
		rows := make([]string, viewportH)
		for i := 0; i < viewportH; i++ {
			if i < len(rawConvLines) {
				rows[i] = renderStyledChatLine(rawConvLines[i], termW)
			} else {
				rows[i] = ""
			}
		}
		return strings.Join(rows, "\n")
	}

	// Dock is visible as a clean borderless floating sprite in the upper-right
	// blank margin of the conversation viewport (zero box borders, zero status-bar impact).
	useANSI := os.Getenv("NO_COLOR") == ""
	dockLines := buddy.RenderFloatingDock(frame, useANSI)
	textDockStyle := semanticStyle(frame.Color)
	padStr := strings.Repeat(" ", metrics.Padding)
	blankGutter := strings.Repeat(" ", metrics.GutterWidth)

	// Give the floating sprite 1 quiet row of top breathing room when viewport allows.
	topOffset := 0
	if viewportH >= len(dockLines)+2 {
		topOffset = 1
	}

	rows := make([]string, viewportH)
	for i := 0; i < viewportH; i++ {
		var leftRendered string
		if i < len(rawConvLines) {
			leftRendered = renderStyledChatLine(rawConvLines[i], leftW)
		} else {
			leftRendered = strings.Repeat(" ", leftW)
		}

		dockIdx := i - topOffset
		if dockIdx >= 0 && dockIdx < len(dockLines) {
			if frame.RenderMode == buddy.RenderModePixel && useANSI {
				rows[i] = leftRendered + padStr + dockLines[dockIdx]
			} else if dockIdx == len(dockLines)-1 && useANSI {
				rows[i] = leftRendered + padStr + dockLines[dockIdx]
			} else {
				rows[i] = leftRendered + padStr + textDockStyle.Render(dockLines[dockIdx])
			}
		} else {
			rows[i] = leftRendered + padStr + blankGutter
		}
	}
	return strings.Join(rows, "\n")
}

type renderedChatLine struct {
	role string
	text string
}

func (m demoModel) buildWrappedConversationLines(maxW int) []renderedChatLine {
	if maxW < 10 {
		maxW = 10
	}
	var out []renderedChatLine
	for _, e := range m.entries {
		prefix := "  "
		switch e.role {
		case "user":
			prefix = " > "
		case "assistant":
			prefix = "   "
		case "system":
			prefix = " * "
		}
		full := prefix + e.text
		for _, part := range wrapByDisplayWidth(full, maxW) {
			out = append(out, renderedChatLine{role: e.role, text: part})
		}
	}
	return out
}

func renderStyledChatLine(line renderedChatLine, width int) string {
	padded := buddy.ClampAndPadLine(line.text, width)
	switch line.role {
	case "user":
		return userMsgStyle.Render(padded)
	case "system":
		return sysMsgStyle.Render(padded)
	default:
		return assistMsgStyle.Render(padded)
	}
}

func wrapByDisplayWidth(s string, maxW int) []string {
	clean := buddy.SanitizeLine(s)
	if maxW <= 0 || buddy.DisplayWidth(clean) <= maxW {
		return []string{clean}
	}
	var lines []string
	rem := clean
	for buddy.DisplayWidth(rem) > maxW {
		chunk := buddy.TruncateToWidth(rem, maxW)
		if chunk == "" {
			break
		}
		lines = append(lines, chunk)
		rem = "   " + strings.TrimLeft(rem[len(chunk):], " ")
	}
	if rem != "" {
		lines = append(lines, rem)
	}
	return lines
}

func padLinesToHeight(block string, height int) string {
	lines := strings.Split(block, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}
