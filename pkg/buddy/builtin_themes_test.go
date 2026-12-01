package buddy

import (
	"path/filepath"
	"testing"
)

func TestAllBuiltinThemesStrictGridAndStates(t *testing.T) {
	expectedNames := []string{"monster", "fire"}
	themes := BuiltinThemes()

	if len(themes) != len(expectedNames) {
		t.Fatalf("BuiltinThemes() returned %d themes, want %d", len(themes), len(expectedNames))
	}

	byName := make(map[string]*Theme, len(themes))
	for i, theme := range themes {
		if theme.Name != expectedNames[i] {
			t.Errorf("builtin theme[%d].Name = %q, want %q", i, theme.Name, expectedNames[i])
		}
		byName[theme.Name] = theme
	}

	allStates := AllStates()

	for _, name := range expectedNames {
		theme, ok := byName[name]
		if !ok {
			t.Fatalf("missing built-in theme %q", name)
		}
		t.Run(name, func(t *testing.T) {
			if err := ValidateTheme(theme); err != nil {
				t.Fatalf("ValidateTheme(%q) failed: %v", name, err)
			}
			norm, err := NormalizeTheme(theme)
			if err != nil {
				t.Fatalf("NormalizeTheme(%q) failed: %v", name, err)
			}
			if !theme.IsPixel() {
				t.Fatalf("built-in theme %q must use pixel renderMode, got %q", name, theme.EffectiveRenderMode())
			}
			if theme.Width != BuiltinWidth || theme.Height != BuiltinHeight {
				t.Fatalf("pixel theme %q dimensions = %dx%d, want %dx%d",
					name, theme.Width, theme.Height, BuiltinWidth, BuiltinHeight)
			}
			if theme.Source != SourceBuiltin {
				t.Fatalf("theme %q source = %q, want %q", name, theme.Source, SourceBuiltin)
			}
			if theme.DisplayName == "" || theme.Description == "" {
				t.Fatalf("theme %q missing displayName or description", name)
			}

			for _, state := range allStates {
				anim, exists := norm.States[state]
				if !exists {
					t.Fatalf("theme %q missing state %q", name, state)
				}
				if len(anim.Frames) < 3 {
					t.Fatalf("theme %q state %q has %d frames, want >= 3 for lively multi-frame animation",
						name, state, len(anim.Frames))
				}
				if anim.FPS < MinFPS || anim.FPS > MaxFPS {
					t.Fatalf("theme %q state %q fps %d out of [%d, %d]",
						name, state, anim.FPS, MinFPS, MaxFPS)
				}

				for fi, frame := range anim.Frames {
					if !IsAllowedColor(frame.Color) {
						t.Fatalf("theme %q state %q frame %d color %q not allowed",
							name, state, fi, frame.Color)
					}
					if len(frame.Lines) != norm.Height {
						t.Fatalf("theme %q state %q frame %d has %d lines, want %d",
							name, state, fi, len(frame.Lines), norm.Height)
					}
					for li, line := range frame.Lines {
						if err := ValidateRawLine(line); err != nil {
							t.Fatalf("theme %q state %q frame %d line %d raw validation failed: %v",
								name, state, fi, li, err)
						}
						if dw := DisplayWidth(line); dw != norm.Width {
							t.Fatalf("theme %q state %q frame %d line %d DisplayWidth = %d, want %d: %q",
								name, state, fi, li, dw, norm.Width, line)
						}
					}
					if norm.IsPixel() {
						if len(frame.Pixels) != norm.Height*2 {
							t.Fatalf("pixel theme %q state %q frame %d has %d pixel rows, want %d",
								name, state, fi, len(frame.Pixels), norm.Height*2)
						}
						if len(frame.ANSILines) != norm.Height {
							t.Fatalf("pixel theme %q state %q frame %d has %d ANSI lines, want %d",
								name, state, fi, len(frame.ANSILines), norm.Height)
						}
						for li, al := range frame.ANSILines {
							vis := StripEscapeSequences(al)
							if dw := DisplayWidth(vis); dw != norm.Width {
								t.Fatalf("pixel theme %q state %q frame %d ANSI line %d visible width = %d, want %d",
									name, state, fi, li, dw, norm.Width)
							}
						}
					}
				}
			}
		})
	}
}

func TestExampleMugJSONLoadsCleanly(t *testing.T) {
	path := filepath.Join("..", "..", "examples", "buddies", "mug.json")
	theme, err := LoadThemeFile(path)
	if err != nil {
		t.Fatalf("LoadThemeFile(%s) failed: %v", path, err)
	}
	if theme.Name != "mug" || theme.DisplayName != "Steaming Mug" {
		t.Fatalf("unexpected mug metadata: %+v", theme.Metadata())
	}
	if !theme.IsPixel() || theme.Width != 16 || theme.Height != 7 {
		t.Fatalf("unexpected mug metadata/dimensions: mode=%s %dx%d", theme.EffectiveRenderMode(), theme.Width, theme.Height)
	}
}
