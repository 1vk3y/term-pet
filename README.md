<div align="center">

# Terminal Buddy (`term-pet`)

**An opt-in, state-aware TrueColor Half-Block pixel companion floating cleanly in the right blank margin of CLI conversation viewports — zero status-bar clutter.**

[![CI](https://github.com/1vk3y/term-pet/actions/workflows/ci.yml/badge.svg)](https://github.com/1vk3y/term-pet/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/Go-1.18%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License](https://img.shields.io/badge/License-Apache--2.0-blue.svg)](./LICENSE)

<br/>

![Dark vs Light Terminal Viewport Mockup](./docs/assets/dark-vs-light-mockup.png)

</div>

---

## Overview

`term-pet` is a standalone Go reference implementation and interactive Bubble Tea prototype for the **Terminal Buddy (`/buddy`)** RFC targeting **Antigravity CLI (`agy`)** (see [`FEATURE_REQUEST_DRAFT.md`](./FEATURE_REQUEST_DRAFT.md)).

While waiting on long-running AI reasoning, parallel subagent runs, or blocked tool-approval prompts, wide terminal windows routinely leave open whitespace along the right side of the conversation viewport. Terminal Buddy turns that idle margin into an opt-in, borderless ambient companion—**never touching or obscuring the bottom `statusLine` or prompt box**, and automatically collapsing whenever the terminal narrows or full-screen views (`/diff`, `/artifact`, `/help`, `/swarm board`) open.

> **v0.1.0 Minimal Public Release**: This initial public release ships the complete decoupled Go core engine, security sandbox, Dark/Light perceptual color adapter, custom JSON theme loader, interactive Bubble Tea demo, and **2 bundled flagship pixel themes (`monster` & `fire`)** plus a custom JSON example (`mug.json`). Additional first-party themes are tracked on the roadmap below.

## Engineering Highlights

- **Decoupled Core Architecture (`pkg/buddy`)**: Pure Go core library independent of Bubble Tea v1/v2 so host CLIs can embed the engine with a thin rendering adapter, paired with an interactive Bubble Tea TUI demo (`cmd/buddy-demo`).
- **24-Bit TrueColor Half-Block (`▀ ▄ █`) Pixel Renderer**: Compiles declarative `22×16` square-pixel canvases into `22×8` terminal cells with true per-pixel alpha transparency, run-length SGR minimization, guaranteed `\x1b[0m` termination, and automatic `NO_COLOR` monochrome fallback.
- **Dark & Light Perceptual Color Adaptation**: Chroma-aware HSL adaptation (`ColorSchemeDark` / `ColorSchemeLight`) reins in harsh neon saturation on dark themes while deepening bright yellows, cyans, sparks, and captions on light backgrounds—without tinting white interiors or soft pastel surfaces.
- **Defense-in-Depth Rendering Sandbox**: Structurally prevents terminal escape injection—JSON pixel themes accept only single printable ASCII keys mapped to `"transparent"` or strict `#RRGGBB` hex codes; text-mode themes reject 7-bit/8-bit ANSI CSI/OSC/DCS/APC sequences, C0/DEL/C1 controls, and Unicode Bidi/zero-width overrides; grapheme/East Asian wide-character cell widths are strictly clamped to declared bounds (`<= 24×10` cells, `<= 64 KiB` files).
- **Responsive Zero-Collision Layout Engine**: Strict boundary checks (`MinTerminalWidth`, `MinConversationWidth`, viewport height, active overlays, and inline scrollback protection) guarantee zero bleed into conversation lines or the bottom status bar.
- **Thoroughly Tested**: Comprehensive unit tests covering state priority resolution, security sandbox attack vectors, Dark/Light perceptual adaptation, Damerau-Levenshtein typo suggestions, custom JSON fault isolation, boundary auto-hide, and race-detector safety (`go test -race ./...`).

---

## Bundled Flagship Themes (`v0.1.0`)

Each bundled theme is handcrafted on a **`22×16` TrueColor pixel canvas** (`22 cols × 8 rows`) with 4 animated frames across all 5 session states (`idle`, `working`, `subagents_running`, `waiting_approval`, `error`):

| Theme | Display Name | Visual Concept & State Animations |
|---|---|---|
| `monster` | Pixel Monster | PICO-8 inspired cosmic pixel critter with glowing mint antennae, catchlight eyes, and blush cheeks; breathing/blinking (`idle`), bouncy sparkle hops (`working`), ecstatic star-jump dance (`subagents_running`), floating golden `[?]` speech bubble (`waiting_approval`), dizzy `X X` + coral `[!]` (`error`) |
| `fire` | Cozy Campfire | Fire-lit crossed logs with breathing ember coals and multi-stop incandescent flames; cozy hearth (`idle`), lively dancing embers (`working`), roaring bonfire with overdrive sparks (`subagents_running`), floating golden `[?]` beacon (`waiting_approval`), curling blue-gray smoke (`error`) |

### Dark Terminal Showcase (`#12141E`)

![Flagship Themes Dark](./docs/assets/flagship-themes-dark.png)

### Light Terminal Showcase (`#F7F8FC`)

![Flagship Themes Light](./docs/assets/flagship-themes-light.png)

---

## Quick Start

Requires Go `1.18+` and a TrueColor terminal (Ghostty, iTerm2, Warp, WezTerm, Kitty, Alacritty, etc.).

### 1. Preview Themes (Dark & Light)

```bash
# Dark terminal adaptation (default)
go run ./cmd/buddy-demo --preview all

# Light terminal adaptation
go run ./cmd/buddy-demo --preview all --color-scheme light

# Preview a single theme or load the custom TrueColor JSON example
go run ./cmd/buddy-demo --preview monster
go run ./cmd/buddy-demo --custom-dir examples/buddies --preview mug
```

### 2. Run the Interactive TUI Demo

```bash
# Opt-in default (Buddy starts disabled; type /buddy inside the TUI to enable)
go run ./cmd/buddy-demo

# Start immediately with a flagship theme (use --min-width 80 on compact windows)
go run ./cmd/buddy-demo --buddy monster --min-width 80
go run ./cmd/buddy-demo --buddy fire --color-scheme light --min-width 80

# Start directly in the /buddy demo carousel cycling states & themes
go run ./cmd/buddy-demo --demo --min-width 80

# Test reduced-motion accessibility (freezes animations on frame 0)
go run ./cmd/buddy-demo --buddy fire --speed off --min-width 80
```

### Interactive Commands

| Command | Action |
|---|---|
| `/buddy` | Enable Terminal Buddy (default `monster` or last-selected theme) |
| `/buddy <theme>` | Switch theme (`monster`, `fire`, or local custom JSON); typos show Damerau-Levenshtein suggestions |
| `/buddy list` | List built-in and locally discovered custom themes |
| `/buddy demo` | Toggle preview carousel cycling through themes and states |
| `/buddy off` | Disable Terminal Buddy |
| `/state <idle\|working\|subagents\|approval\|error>` | Simulate `agy` session state transitions |
| `/scheme <dark\|light>` | Toggle Dark/Light perceptual saturation & contrast adaptation live |
| `/speed <fast\|medium\|slow\|off>` | Simulate `agy`'s `runningLightSpeed` preference (`off` freezes on frame 0) |
| `/overlay` | Toggle mock `/diff` full-width overlay to verify auto-hide |
| `/quit` (or `Esc` / `Ctrl+C`) | Exit the demo |

---

## Architecture

```text
term-pet/
├── FEATURE_REQUEST_DRAFT.md          # Complete RFC / GitHub Issue draft for agy
├── docs/assets/                      # Dark & Light showcase visuals
├── pkg/buddy/
│   ├── state.go                      # BuddyState enum, agy SessionSnapshot JSON adapter, SpeedMode
│   ├── sandbox.go                    # Escape-sequence & control-char defense, display-width clamping
│   ├── pixel.go                      # 24-bit TrueColor Half-Block (▀▄█) compiler & Dark/Light adaptation
│   ├── theme.go                      # Theme schema (pixel & text), strict validator, Registry, fuzzy matcher
│   ├── builtin_themes.go             # Registry entry returning bundled flagship pixel themes
│   ├── pixel_themes.go               # Flagship 22x16 TrueColor pixel themes: monster, fire
│   ├── loader.go                     # Local *.json theme loader (~/.gemini/antigravity-cli/buddies, ~/.config/agy/buddies)
│   ├── command.go                    # /buddy slash commands, typo suggestions, --buddy CLI flag parser
│   ├── engine.go                     # Opt-in playback engine, ColorScheme adaptation, reduced-motion, /buddy demo
│   └── layout.go                     # Borderless floating right-margin viewport composer & responsive auto-hide
├── cmd/buddy-demo/
│   └── main.go                       # Interactive alt-screen TUI demo + TrueColor --preview showcase
└── examples/
    └── buddies/mug.json              # Sample local custom TrueColor pixel theme (Steaming Mug)
```

### State Priority Mapping

`buddy.ResolveState(snapshot)` maps `agy`'s `SessionSnapshot` JSON payload using strict priority so actionable interruptions always surface immediately:

1. `tool_confirmation_pending == true` → `waiting_approval`
2. `agent_state == "error"` → `error`
3. Any `subagents` entry with `status == "running"` → `subagents_running`
4. `agent_state` in `{"thinking", "working", "tool_use", "reviewing"}` → `working`
5. Default → `idle`

---

## Local Custom Themes & Security Sandbox

Drop custom `*.json` theme files into either search directory (first has higher precedence):

1. `~/.gemini/antigravity-cli/buddies/`
2. `~/.config/agy/buddies/`

See [`examples/buddies/mug.json`](./examples/buddies/mug.json) for a ready-to-use TrueColor pixel template.

Every custom theme is strictly enforced by [`pkg/buddy/sandbox.go`](./pkg/buddy/sandbox.go) and [`pkg/buddy/pixel.go`](./pkg/buddy/pixel.go):

- **Hard bounds**: max `24 cols × 10 rows` (`24×20` pixels), max `32` palette colors, max `24` frames per state, max `12` states, max `64 KiB` file size.
- **Zero escape-sequence injection**: rejects raw `ESC`, 7-bit & 8-bit ANSI CSI/OSC/DCS/APC sequences, C0/DEL/C1 controls, and bidi/zero-width override runes (`U+202A–U+202E`, `U+2066–U+2069`, `U+200E`, `U+200F`, `U+061C`, `U+200B`, `U+FEFF`). Pixel themes accept only single printable ASCII keys mapped to `"transparent"` or strict `#RRGGBB` hex colors.
- **Fault isolation**: a malformed JSON file emits a structured warning without affecting other valid local or built-in themes.

---

## Roadmap

- **Theme Pack Expansion (`v0.2.0`)**: Additional first-party pixel themes (`arm`, `plant`, `mouse`, `crew`, `drive`) following the same `22×16` Dark/Light adaptive specification.
- **Multi-CLI State Adapters**: Pluggable session-state bridges for `agy` and other agentic CLI harnesses.
- **Phase 2 (`/buddy create`)**: Opt-in AI-generated custom themes validated through the identical rendering sandbox and cached locally.

## Verification & Tests

```bash
gofmt -l .
go vet ./...
go test -v -race -cover ./...
go build ./...
```

## License

Licensed under the [Apache License, Version 2.0](./LICENSE). See [`NOTICE`](./NOTICE) for attribution details.
