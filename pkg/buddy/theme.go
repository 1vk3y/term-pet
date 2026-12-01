package buddy

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// DefaultThemeName is the default theme activated when running `/buddy` with no argument.
const DefaultThemeName = "monster"

// BuiltinWidth and BuiltinHeight define the canonical default terminal cell grid
// for built-in themes. Pixel themes at 22x8 terminal cells carry a 22x16 square-pixel
// sprite canvas rendered via TrueColor half-blocks.
const (
	BuiltinWidth  = 22
	BuiltinHeight = 8
)

var themeNameRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// ThemeSource indicates whether a theme is bundled or loaded from a local JSON file.
type ThemeSource string

const (
	SourceBuiltin ThemeSource = "builtin"
	SourceCustom  ThemeSource = "custom"
)

// Frame represents a single animation frame.
//   - In "text" mode: Lines holds fixed-width text rows styled by Color.
//   - In "pixel" mode: Pixels holds a (Width x Height*2) declarative palette-indexed
//     pixel grid; NormalizeTheme pre-compiles Lines (plain) and ANSILines (24-bit half-blocks).
type Frame struct {
	Color     string   `json:"color,omitempty"`
	Lines     []string `json:"lines,omitempty"`
	Pixels    []string `json:"pixels,omitempty"`
	ANSILines []string `json:"-"`
}

// StateAnimation defines the playback rate and frames for a single BuddyState.
type StateAnimation struct {
	FPS    int     `json:"fps"`
	Frames []Frame `json:"frames"`
}

// ThemeMetadata describes the identity, dimensions, and provenance of a theme.
type ThemeMetadata struct {
	Name        string      `json:"name"`
	DisplayName string      `json:"displayName"`
	Description string      `json:"description,omitempty"`
	Author      string      `json:"author,omitempty"`
	RenderMode  string      `json:"renderMode,omitempty"`
	Width       int         `json:"width"`
	Height      int         `json:"height"`
	Source      ThemeSource `json:"-"`
	SourcePath  string      `json:"-"`
}

// Theme is a complete Terminal Buddy theme specification.
type Theme struct {
	ThemeMetadata
	Palette         map[string]string             `json:"palette,omitempty"`
	States          map[BuddyState]StateAnimation `json:"states"`
	compiledPalette map[rune]RGB
}

// EffectiveRenderMode resolves a theme's render mode ("pixel" when renderMode is
// "pixel" or a palette is present, otherwise "text").
func (t *Theme) EffectiveRenderMode() string {
	if t == nil {
		return RenderModeText
	}
	mode := strings.ToLower(strings.TrimSpace(t.RenderMode))
	if mode != "" {
		return mode
	}
	if len(t.Palette) > 0 {
		return RenderModePixel
	}
	return RenderModeText
}

// IsPixel reports whether t uses TrueColor half-block pixel-art rendering.
func (t *Theme) IsPixel() bool {
	return t.EffectiveRenderMode() == RenderModePixel
}

// CompiledPalette returns a copy of the validated rune -> RGB color map for pixel themes.
func (t *Theme) CompiledPalette() map[rune]RGB {
	if t == nil || len(t.compiledPalette) == 0 {
		return nil
	}
	cp := make(map[rune]RGB, len(t.compiledPalette))
	for k, v := range t.compiledPalette {
		cp[k] = v
	}
	return cp
}

// Metadata returns a copy of the theme's metadata.
func (t *Theme) Metadata() ThemeMetadata {
	if t == nil {
		return ThemeMetadata{}
	}
	return t.ThemeMetadata
}

// ResolveAnimation returns the StateAnimation to play for the requested state,
// falling back gracefully if a custom theme only defines a subset of states:
//   - subagents_running -> working -> idle
//   - working -> idle
//   - waiting_approval -> idle
//   - error -> idle
func (t *Theme) ResolveAnimation(state BuddyState) (StateAnimation, BuddyState) {
	if t == nil || len(t.States) == 0 {
		return StateAnimation{}, StateIdle
	}
	if anim, ok := t.States[state]; ok && len(anim.Frames) > 0 {
		return anim, state
	}
	if state == StateSubagentsRunning {
		if anim, ok := t.States[StateWorking]; ok && len(anim.Frames) > 0 {
			return anim, StateWorking
		}
	}
	if anim, ok := t.States[StateIdle]; ok && len(anim.Frames) > 0 {
		return anim, StateIdle
	}
	// Defensive fallback if an unvalidated theme somehow lacked idle.
	for _, s := range AllStates() {
		if anim, ok := t.States[s]; ok && len(anim.Frames) > 0 {
			return anim, s
		}
	}
	return StateAnimation{}, StateIdle
}

// ValidateThemeName verifies that name matches ^[a-z0-9][a-z0-9_-]{0,31}$.
func ValidateThemeName(name string) error {
	if !themeNameRegex.MatchString(name) {
		return fmt.Errorf("invalid theme name %q: must match ^[a-z0-9][a-z0-9_-]{0,31}$", name)
	}
	return nil
}

// DefaultFPSForState returns a sensible default FPS when a custom theme omits fps.
func DefaultFPSForState(state BuddyState) int {
	switch state {
	case StateIdle:
		return 2
	case StateSubagentsRunning:
		return 6
	case StateWaitingApproval, StateError:
		return 4
	default:
		return 4
	}
}

// ValidateTheme performs strict sandbox validation on t without mutating it.
func ValidateTheme(t *Theme) error {
	if t == nil {
		return fmt.Errorf("theme is nil")
	}
	if err := ValidateThemeName(t.Name); err != nil {
		return err
	}
	if t.DisplayName != "" {
		if err := ValidateRawLine(t.DisplayName); err != nil {
			return fmt.Errorf("invalid displayName: %w", err)
		}
	}
	if t.Description != "" {
		if err := ValidateRawLine(t.Description); err != nil {
			return fmt.Errorf("invalid description: %w", err)
		}
	}
	if t.Width < 1 || t.Width > MaxBoxWidth {
		return fmt.Errorf("theme %q width %d out of bounds [1, %d]", t.Name, t.Width, MaxBoxWidth)
	}
	if t.Height < 1 || t.Height > MaxBoxHeight {
		return fmt.Errorf("theme %q height %d out of bounds [1, %d]", t.Name, t.Height, MaxBoxHeight)
	}
	if len(t.States) == 0 {
		return fmt.Errorf("theme %q defines no states", t.Name)
	}
	if len(t.States) > MaxStatesPerTheme {
		return fmt.Errorf("theme %q defines %d states (max %d)", t.Name, len(t.States), MaxStatesPerTheme)
	}
	idleAnim, hasIdle := t.States[StateIdle]
	if !hasIdle || len(idleAnim.Frames) == 0 {
		return fmt.Errorf("theme %q must define non-empty %q state", t.Name, StateIdle)
	}

	mode := t.EffectiveRenderMode()
	if mode != RenderModeText && mode != RenderModePixel {
		return fmt.Errorf("theme %q has unsupported renderMode %q (expected %q or %q)", t.Name, t.RenderMode, RenderModeText, RenderModePixel)
	}

	var palette map[rune]RGB
	if mode == RenderModePixel {
		var err error
		palette, err = ValidatePalette(t.Palette)
		if err != nil {
			return fmt.Errorf("theme %q: %w", t.Name, err)
		}
	}

	// Deterministic validation order across map keys.
	stateKeys := make([]string, 0, len(t.States))
	for k := range t.States {
		stateKeys = append(stateKeys, string(k))
	}
	sort.Strings(stateKeys)

	for _, rawKey := range stateKeys {
		state := BuddyState(rawKey)
		if !state.IsValid() {
			return fmt.Errorf("theme %q contains unsupported state %q", t.Name, rawKey)
		}
		anim := t.States[state]
		if anim.FPS < 0 || anim.FPS > MaxFPS {
			return fmt.Errorf("theme %q state %q fps %d out of bounds [0, %d]", t.Name, state, anim.FPS, MaxFPS)
		}
		if len(anim.Frames) == 0 {
			return fmt.Errorf("theme %q state %q has no frames", t.Name, state)
		}
		if len(anim.Frames) > MaxFramesPerState {
			return fmt.Errorf("theme %q state %q has %d frames (max %d)", t.Name, state, len(anim.Frames), MaxFramesPerState)
		}
		for fi, frame := range anim.Frames {
			if _, err := NormalizeColor(frame.Color); err != nil {
				return fmt.Errorf("theme %q state %q frame %d: %w", t.Name, state, fi, err)
			}
			if mode == RenderModePixel {
				if err := ValidatePixelGrid(frame.Pixels, palette, t.Width, t.Height*2); err != nil {
					return fmt.Errorf("theme %q state %q frame %d: %w", t.Name, state, fi, err)
				}
				continue
			}
			if len(frame.Lines) == 0 {
				return fmt.Errorf("theme %q state %q frame %d has no lines", t.Name, state, fi)
			}
			if len(frame.Lines) > t.Height {
				return fmt.Errorf("theme %q state %q frame %d has %d lines (max height %d)", t.Name, state, fi, len(frame.Lines), t.Height)
			}
			for li, line := range frame.Lines {
				if err := ValidateFrameLine(line, t.Width); err != nil {
					return fmt.Errorf("theme %q state %q frame %d line %d: %w", t.Name, state, fi, li, err)
				}
			}
		}
	}
	return nil
}

// NormalizeTheme validates t and returns a deep-cloned copy with all defaults
// applied and every frame normalized (and pre-compiled to TrueColor half-blocks
// when renderMode == "pixel").
func NormalizeTheme(t *Theme) (*Theme, error) {
	if err := ValidateTheme(t); err != nil {
		return nil, err
	}
	mode := t.EffectiveRenderMode()
	out := &Theme{
		ThemeMetadata: t.ThemeMetadata,
		States:        make(map[BuddyState]StateAnimation, len(t.States)),
	}
	out.RenderMode = mode
	if strings.TrimSpace(out.DisplayName) == "" {
		out.DisplayName = out.Name
	}
	if out.Source == "" {
		out.Source = SourceCustom
	}

	var palette map[rune]RGB
	if mode == RenderModePixel {
		palette, _ = ValidatePalette(t.Palette)
		out.compiledPalette = palette
		out.Palette = make(map[string]string, len(t.Palette))
		for k, v := range t.Palette {
			out.Palette[k] = v
		}
	}

	blankRow := strings.Repeat(" ", out.Width)
	for state, anim := range t.States {
		fps := anim.FPS
		if fps == 0 {
			fps = DefaultFPSForState(state)
		}
		frames := make([]Frame, len(anim.Frames))
		for fi, fr := range anim.Frames {
			color, _ := NormalizeColor(fr.Color)
			if mode == RenderModePixel {
				px := make([]string, len(fr.Pixels))
				copy(px, fr.Pixels)
				frames[fi] = Frame{
					Color:     color,
					Pixels:    px,
					Lines:     CompileHalfBlockPlain(px, palette, out.Width, out.Height*2),
					ANSILines: CompileHalfBlockANSI(px, palette, out.Width, out.Height*2),
				}
				continue
			}
			lines := make([]string, out.Height)
			for li := 0; li < out.Height; li++ {
				if li < len(fr.Lines) {
					lines[li] = ClampAndPadLine(fr.Lines[li], out.Width)
				} else {
					lines[li] = blankRow
				}
			}
			frames[fi] = Frame{
				Color: color,
				Lines: lines,
			}
		}
		out.States[state] = StateAnimation{
			FPS:    fps,
			Frames: frames,
		}
	}
	return out, nil
}

// Registry manages built-in and locally loaded custom Terminal Buddy themes.
type Registry struct {
	themes       map[string]*Theme
	builtinOrder []string
}

// NewEmptyRegistry returns a Registry containing no themes.
func NewEmptyRegistry() *Registry {
	return &Registry{
		themes: make(map[string]*Theme),
	}
}

// NewRegistry returns a Registry pre-populated with all 7 built-in themes.
func NewRegistry() *Registry {
	r := NewEmptyRegistry()
	for _, t := range BuiltinThemes() {
		if err := r.Register(t); err != nil {
			panic(fmt.Sprintf("invalid built-in theme %q: %v", t.Name, err))
		}
		r.builtinOrder = append(r.builtinOrder, t.Name)
	}
	return r
}

// Register validates, normalizes, and stores a theme in the registry.
// Registering an existing name replaces the previous entry (e.g. local override).
func (r *Registry) Register(t *Theme) error {
	norm, err := NormalizeTheme(t)
	if err != nil {
		return err
	}
	r.themes[norm.Name] = norm
	return nil
}

// Get returns the theme matching name (case-insensitive, trimmed).
func (r *Registry) Get(name string) (*Theme, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	t, ok := r.themes[key]
	return t, ok
}

// Has reports whether a theme with name is registered.
func (r *Registry) Has(name string) bool {
	_, ok := r.Get(name)
	return ok
}

// List returns all registered themes in deterministic order:
// built-in slots in canonical order first, followed by custom themes sorted by name.
func (r *Registry) List() []*Theme {
	seen := make(map[string]bool, len(r.themes))
	result := make([]*Theme, 0, len(r.themes))

	for _, name := range r.builtinOrder {
		if t, ok := r.themes[name]; ok {
			result = append(result, t)
			seen[name] = true
		}
	}

	customNames := make([]string, 0)
	for name := range r.themes {
		if !seen[name] {
			customNames = append(customNames, name)
		}
	}
	sort.Strings(customNames)
	for _, name := range customNames {
		result = append(result, r.themes[name])
	}
	return result
}

// Names returns all registered theme names in List() order.
func (r *Registry) Names() []string {
	list := r.List()
	names := make([]string, len(list))
	for i, t := range list {
		names[i] = t.Name
	}
	return names
}

// Suggest returns up to maxSuggestions close theme name matches for an unknown
// query using Damerau-Levenshtein edit distance (so adjacent transpositions like
// "frie" -> "fire" have distance 1). Returns nil if no candidate is close enough.
func (r *Registry) Suggest(query string, maxSuggestions int) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" || maxSuggestions <= 0 {
		return nil
	}

	type scored struct {
		name   string
		dist   int
		prefix bool
	}

	var candidates []scored
	for _, name := range r.Names() {
		dist := DamerauLevenshteinDistance(q, name)
		maxLen := len([]rune(q))
		if nLen := len([]rune(name)); nLen > maxLen {
			maxLen = nLen
		}
		threshold := 2
		if maxLen <= 3 {
			threshold = 1
		} else if maxLen >= 7 {
			threshold = 3
		}
		isPrefix := len(q) >= 2 && strings.HasPrefix(name, q)
		if isPrefix || (dist <= threshold && dist < maxLen) {
			candidates = append(candidates, scored{
				name:   name,
				dist:   dist,
				prefix: isPrefix,
			})
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].dist != candidates[j].dist {
			return candidates[i].dist < candidates[j].dist
		}
		if candidates[i].prefix != candidates[j].prefix {
			return candidates[i].prefix
		}
		return candidates[i].name < candidates[j].name
	})

	if len(candidates) > maxSuggestions {
		candidates = candidates[:maxSuggestions]
	}
	out := make([]string, len(candidates))
	for i, c := range candidates {
		out[i] = c.name
	}
	return out
}

// LevenshteinDistance computes the classic rune-level Levenshtein edit distance.
func LevenshteinDistance(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	la, lb := len(ra), len(rb)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}

	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			curr[j] = minInt3(del, ins, sub)
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}

// DamerauLevenshteinDistance computes Optimal String Alignment distance,
// counting insertions, deletions, substitutions, and adjacent transpositions as 1 edit.
func DamerauLevenshteinDistance(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	la, lb := len(ra), len(rb)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}

	d := make([][]int, la+1)
	for i := 0; i <= la; i++ {
		d[i] = make([]int, lb+1)
		d[i][0] = i
	}
	for j := 0; j <= lb; j++ {
		d[0][j] = j
	}

	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			val := minInt3(
				d[i-1][j]+1,      // deletion
				d[i][j-1]+1,      // insertion
				d[i-1][j-1]+cost, // substitution
			)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				if trans := d[i-2][j-2] + 1; trans < val {
					val = trans
				}
			}
			d[i][j] = val
		}
	}
	return d[la][lb]
}

func minInt3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}
