package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/1vk3y/term-pet/pkg/adapter"
	"github.com/1vk3y/term-pet/pkg/buddy"
)

// Version is overridden at build time via -ldflags "-X main.Version=v0.2.1".
var Version = "v0.2.1"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]

	switch sub {
	case "watch":
		return runWatchCmd(rest, stdout, stderr)
	case "emit":
		return runEmitCmd(rest, stdin, stdout, stderr)
	case "init":
		return runInitCmd(rest, stdout, stderr)
	case "tmux":
		return runTmuxCmd(rest, stdout, stderr)
	case "preview":
		return runPreviewCmd(rest, stdout, stderr)
	case "list", "ls":
		return runListCmd(rest, stdout, stderr)
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "term-pet %s\n", Version)
		return 0
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "error: unknown subcommand %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `term-pet %s — Cross-CLI TrueColor pixel companion for AI terminals

Usage:
  term-pet <command> [flags]

Commands:
  watch     Run a borderless floating companion pane driven by live AI CLI events
  emit      Normalize a hook / state JSON payload from agy, Claude, Gemini, Codex, or OpenCode
  init      Print copy-paste setup snippets for agy, claude, gemini, codex, or opencode
  tmux      Open a narrow right-hand tmux companion split without stealing focus
  preview   Print TrueColor half-block theme previews to stdout (non-interactive)
  list      List bundled and locally discovered custom JSON themes
  version   Print version information

Examples:
  term-pet watch --buddy monster
  term-pet tmux --buddy fire --width 28
  term-pet init claude
  term-pet emit --state working --label "running tests"
  echo '{"hook_event_name":"PermissionRequest"}' | term-pet emit --from claude
  term-pet preview all --color-scheme light

Interactive full-viewport simulation demo:
  go run ./cmd/buddy-demo --demo --min-width 80

Run "term-pet <command> --help" for command-specific flags.
`, Version)
}

func loadRegistry(customDir string) (*buddy.Registry, buddy.LoadResult) {
	reg := buddy.NewRegistry()
	dirs := buddy.DefaultCustomDirs()
	if strings.TrimSpace(customDir) != "" {
		dirs = append([]string{strings.TrimSpace(customDir)}, dirs...)
	}
	res := buddy.LoadCustomThemesIntoRegistry(reg, dirs)
	return reg, res
}

func resolveColorSchemeFlag(raw string) (buddy.ColorScheme, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" || trimmed == "auto" {
		if lipgloss.HasDarkBackground() {
			return buddy.ColorSchemeDark, nil
		}
		return buddy.ColorSchemeLight, nil
	}
	return buddy.ParseColorScheme(trimmed)
}

func runWatchCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("watch", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		buddyName   string
		schemeFlag  string
		speedFlag   string
		stateFile   string
		customDir   string
		idleAfter   time.Duration
		demoMode    bool
		minimalMode bool
	)
	fs.StringVar(&buddyName, "buddy", buddy.DefaultThemeName, "Theme name (monster, fire, or local custom JSON)")
	fs.StringVar(&schemeFlag, "color-scheme", "auto", "Terminal background adaptation: auto, dark, or light")
	fs.StringVar(&speedFlag, "speed", string(buddy.SpeedMedium), "Animation speed: fast, medium, slow, or off")
	fs.StringVar(&stateFile, "state-file", adapter.DefaultStatePath(), "Shared state JSON path populated by `term-pet emit`")
	fs.StringVar(&customDir, "custom-dir", "", "Optional extra directory for custom *.json themes")
	fs.DurationVar(&idleAfter, "idle-after", adapter.DefaultIdleAfter, "Decay stale active states back to idle after duration (0 disables)")
	fs.BoolVar(&demoMode, "demo", false, "Start in auto-cycling demo carousel mode")
	fs.BoolVar(&minimalMode, "minimal", false, "Hide dim source/activity sub-label (pure sprite + state caption only)")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	speed, err := buddy.ParseSpeedMode(speedFlag)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	scheme, err := resolveColorSchemeFlag(schemeFlag)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	reg, _ := loadRegistry(customDir)
	eng := buddy.NewEngine(reg)
	_ = eng.SetSpeed(speed)
	_ = eng.SetColorScheme(scheme)
	eng.SetEnabled(true)

	if _, err := eng.SelectTheme(buddyName); err != nil {
		suggestions := reg.Suggest(buddyName, 3)
		fmt.Fprintf(stderr, "error: %s\n", buddy.FormatUnknownThemeMessage(buddyName, suggestions))
		return 1
	}
	if demoMode {
		eng.SetDemoMode(true)
	}

	m := newWatchModel(eng, stateFile, idleAfter, minimalMode)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithOutput(stdout))
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(stderr, "tui error: %v\n", err)
		return 1
	}
	return 0
}

func runEmitCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("emit", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		fromFlag         string
		stateFlag        string
		labelFlag        string
		subagentsFlag    int
		stateFile        string
		passthroughTitle bool
		jsonOK           bool
		quiet            bool
	)
	fs.StringVar(&fromFlag, "from", string(adapter.SourceAuto), "Source CLI schema: auto, agy, claude, gemini, codex, opencode, or generic")
	fs.StringVar(&stateFlag, "state", "", "Explicit state override: idle, working, subagents, approval, or error")
	fs.StringVar(&labelFlag, "label", "", "Optional short activity label (sanitized)")
	fs.IntVar(&subagentsFlag, "subagents", -1, "Optional running subagent count override")
	fs.StringVar(&stateFile, "state-file", adapter.DefaultStatePath(), "Shared state JSON path read by `term-pet watch`")
	fs.BoolVar(&passthroughTitle, "passthrough-title", false, "Print a clean single-line window title to stdout (for agy `title` integration)")
	fs.BoolVar(&jsonOK, "json-ok", false, "Print \"{}\" to stdout on exit 0 (for strict JSON hook hosts such as Gemini CLI)")
	fs.BoolVar(&quiet, "quiet", false, "Suppress non-fatal parse errors and exit 0 so upstream CLI hooks never fail")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	fail := func(err error) int {
		if passthroughTitle {
			fmt.Fprintln(stdout, "agy")
		} else if jsonOK && quiet {
			fmt.Fprintln(stdout, "{}")
		}
		if quiet {
			return 0
		}
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	src, err := adapter.ParseSource(fromFlag)
	if err != nil {
		return fail(err)
	}

	now := time.Now().UTC()
	var (
		raw []byte
		ev  adapter.Event
	)

	if fs.NArg() > 0 {
		raw = []byte(strings.Join(fs.Args(), " "))
	} else if strings.TrimSpace(stateFlag) == "" {
		raw, err = readBoundedStdin(stdin, adapter.MaxStateFileBytes)
		if err != nil {
			return fail(err)
		}
	}

	if len(bytes.TrimSpace(raw)) > 0 {
		ev, err = adapter.Normalize(src, raw, now)
		if err != nil {
			if strings.TrimSpace(stateFlag) == "" {
				return fail(err)
			}
			ev = adapter.Event{Version: adapter.SchemaVersion, Source: src, UpdatedAt: now}
		}
	} else if strings.TrimSpace(stateFlag) != "" {
		if src == adapter.SourceAuto {
			src = adapter.SourceGeneric
		}
		ev = adapter.Event{
			Version:   adapter.SchemaVersion,
			Source:    src,
			UpdatedAt: now,
		}
	} else {
		return fail(fmt.Errorf("provide a JSON payload on stdin/argument or specify --state"))
	}

	if strings.TrimSpace(stateFlag) != "" {
		st, err := buddy.ParseBuddyState(stateFlag)
		if err != nil {
			return fail(err)
		}
		ev.State = st
	}
	if strings.TrimSpace(labelFlag) != "" {
		ev.Label = labelFlag
	}
	if subagentsFlag >= 0 {
		ev.SubagentCount = subagentsFlag
		if subagentsFlag > 0 && ev.State == buddy.StateWorking {
			ev.State = buddy.StateSubagentsRunning
		}
	}
	ev.Sanitize()

	if err := adapter.WriteEventAtomic(stateFile, ev); err != nil {
		return fail(err)
	}
	if passthroughTitle {
		fmt.Fprintln(stdout, adapter.FormatAgyTitle(raw))
	} else if jsonOK {
		fmt.Fprintln(stdout, "{}")
	}
	return 0
}

func readBoundedStdin(r io.Reader, limit int64) ([]byte, error) {
	if r == nil {
		return nil, nil
	}
	if f, ok := r.(*os.File); ok {
		if info, err := f.Stat(); err == nil && (info.Mode()&os.ModeCharDevice) != 0 {
			// Interactive terminal with no piped data: return empty instead of blocking forever.
			return nil, nil
		}
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read stdin: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("stdin payload exceeds %d bytes", limit)
	}
	return data, nil
}

func runInitCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var stateFile string
	fs.StringVar(&stateFile, "state-file", adapter.DefaultStatePath(), "Shared state JSON path to reference in instructions")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	target := "all"
	if fs.NArg() > 0 {
		target = strings.ToLower(strings.TrimSpace(fs.Arg(0)))
	}

	if target == "all" {
		for i, src := range adapter.AllSources() {
			if i > 0 {
				fmt.Fprintln(stdout, strings.Repeat("─", 72))
			}
			snip, _ := adapter.InitSnippet(src, stateFile)
			fmt.Fprint(stdout, snip)
		}
		return 0
	}

	src, err := adapter.ParseSource(target)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	snip, err := adapter.InitSnippet(src, stateFile)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	fmt.Fprint(stdout, snip)
	return 0
}

func buildTmuxSplitArgs(binPath string, width int, buddyName, scheme, speed, stateFile, customDir string, demo, minimal bool) []string {
	if width < 24 {
		width = 24
	}
	watchArgs := []string{
		binPath,
		"watch",
		"--buddy", buddyName,
		"--color-scheme", scheme,
		"--speed", speed,
		"--state-file", stateFile,
	}
	if strings.TrimSpace(customDir) != "" {
		watchArgs = append(watchArgs, "--custom-dir", strings.TrimSpace(customDir))
	}
	if demo {
		watchArgs = append(watchArgs, "--demo")
	}
	if minimal {
		watchArgs = append(watchArgs, "--minimal")
	}
	args := []string{
		"split-window",
		"-h",
		"-d", // keep keyboard focus in the user's AI CLI pane
		"-l", strconv.Itoa(width),
	}
	args = append(args, watchArgs...)
	return args
}

func runTmuxCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tmux", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		buddyName  string
		schemeFlag string
		speedFlag  string
		stateFile  string
		customDir  string
		width      int
		demoMode   bool
		minimal    bool
		dryRun     bool
	)
	fs.StringVar(&buddyName, "buddy", buddy.DefaultThemeName, "Theme name (monster, fire, or local custom JSON)")
	fs.StringVar(&schemeFlag, "color-scheme", "auto", "Terminal background adaptation: auto, dark, or light")
	fs.StringVar(&speedFlag, "speed", string(buddy.SpeedMedium), "Animation speed: fast, medium, slow, or off")
	fs.StringVar(&stateFile, "state-file", adapter.DefaultStatePath(), "Shared state JSON path")
	fs.StringVar(&customDir, "custom-dir", "", "Optional extra directory for custom *.json themes")
	fs.IntVar(&width, "width", 28, "Right-hand companion tmux pane width in columns (min 24)")
	fs.BoolVar(&demoMode, "demo", false, "Start companion pane in demo carousel mode")
	fs.BoolVar(&minimal, "minimal", false, "Hide dim source/activity sub-label")
	fs.BoolVar(&dryRun, "dry-run", false, "Print the tmux command without executing it")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if _, err := buddy.ParseSpeedMode(speedFlag); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	if schemeFlag != "auto" {
		if _, err := buddy.ParseColorScheme(schemeFlag); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
	}

	binPath, err := os.Executable()
	if err != nil || strings.TrimSpace(binPath) == "" {
		binPath = "term-pet"
	}
	tmuxArgs := buildTmuxSplitArgs(binPath, width, buddyName, schemeFlag, speedFlag, stateFile, customDir, demoMode, minimal)

	if dryRun {
		fmt.Fprintf(stdout, "tmux %s\n", strings.Join(tmuxArgs, " "))
		return 0
	}
	if strings.TrimSpace(os.Getenv("TMUX")) == "" {
		fmt.Fprintf(stderr, "error: not inside a tmux session ($TMUX is empty).\nRun `term-pet watch --buddy %s` directly in any split terminal pane instead.\n", buddyName)
		return 1
	}

	cmd := exec.Command("tmux", tmuxArgs...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(stderr, "error launching tmux companion pane: %v\n", err)
		return 1
	}
	return 0
}

func runPreviewCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("preview", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		schemeFlag string
		customDir  string
	)
	fs.StringVar(&schemeFlag, "color-scheme", "dark", "Terminal color scheme adaptation: auto, dark, or light")
	fs.StringVar(&customDir, "custom-dir", "", "Optional extra directory for custom *.json themes")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	scheme, err := resolveColorSchemeFlag(schemeFlag)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	target := "all"
	if fs.NArg() > 0 {
		target = strings.TrimSpace(fs.Arg(0))
	}

	reg, _ := loadRegistry(customDir)
	var themes []*buddy.Theme
	if strings.EqualFold(target, "all") {
		themes = reg.List()
	} else {
		t, ok := reg.Get(target)
		if !ok {
			fmt.Fprintf(stderr, "error: %s\n", buddy.FormatUnknownThemeMessage(target, reg.Suggest(target, 3)))
			return 1
		}
		themes = []*buddy.Theme{t}
	}

	useColor := os.Getenv("NO_COLOR") == ""
	fmt.Fprintf(stdout, "term-pet %s — Theme Preview (%d theme(s), scheme=%s)\n", Version, len(themes), scheme)
	fmt.Fprintln(stdout, strings.Repeat("─", 78))

	states := buddy.AllStates()
	for _, t := range themes {
		modeTag := fmt.Sprintf("text %dx%d", t.Width, t.Height)
		if t.IsPixel() {
			modeTag = fmt.Sprintf("pixel %dx%dpx -> %dx%d cells", t.Width, t.Height*2, t.Width, t.Height)
		}
		fmt.Fprintf(stdout, "\n  %s  (%s)  [%s, source=%s]\n", t.Name, t.DisplayName, modeTag, t.Source)
		if t.Description != "" {
			if useColor {
				fmt.Fprintf(stdout, "  \x1b[38;2;130;144;170m%s\x1b[0m\n", t.Description)
			} else {
				fmt.Fprintf(stdout, "  %s\n", t.Description)
			}
		}
		fmt.Fprintln(stdout)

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
				col := buddy.ColorDefault
				if len(anim.Frames) > 0 {
					lines = anim.Frames[0].Lines
					col = anim.Frames[0].Color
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
					Color:          col,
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
				fmt.Fprintln(stdout, "  "+strings.Join(parts, "   "))
			}
			fmt.Fprintln(stdout)
		}
		fmt.Fprintln(stdout, strings.Repeat("─", 78))
	}
	return 0
}

func runListCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var customDir string
	fs.StringVar(&customDir, "custom-dir", "", "Optional extra directory for custom *.json themes")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	reg, loadRes := loadRegistry(customDir)
	for _, t := range reg.List() {
		kind := fmt.Sprintf("text %dx%d", t.Width, t.Height)
		if t.IsPixel() {
			kind = fmt.Sprintf("pixel %dx%dpx", t.Width, t.Height*2)
		}
		fmt.Fprintf(stdout, "  %-12s %-18s [%s, %s]\n", t.Name, t.DisplayName, kind, t.Source)
	}
	for _, w := range loadRes.Warnings {
		fmt.Fprintf(stderr, "warning: %s\n", w.String())
	}
	return 0
}
