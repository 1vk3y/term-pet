<div align="center">

# Terminal Buddy (`term-pet`)

**A lightweight, cross-CLI TrueColor pixel companion for your AI coding terminal — works today with Antigravity CLI (`agy`), Claude Code, Gemini CLI, OpenAI Codex CLI, and OpenCode.**

[![CI](https://github.com/1vk3y/term-pet/actions/workflows/ci.yml/badge.svg)](https://github.com/1vk3y/term-pet/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/Go-1.18%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License](https://img.shields.io/badge/License-Apache--2.0-blue.svg)](./LICENSE)
[![Upstream RFC](https://img.shields.io/badge/agy%20RFC-%232101-8B5CF6)](https://github.com/google-antigravity/antigravity-cli/issues/2101)

<br/>

![term-pet live animated demo across Dark & Light terminals](./docs/assets/hero-demo.gif)

</div>

---

## Why `term-pet`?

During long-running AI agent sessions—extended thinking, parallel subagent runs, or blocked tool-approval prompts—you often glance at your terminal from peripheral vision while reading code or docs. Inline spinners blur into log output, and cramming animations into the bottom `statusLine` crowds critical telemetry.

`term-pet` floats a **borderless, transparent-background 24-bit TrueColor pixel sprite** cleanly in a narrow companion split pane (tmux, Zellij, Ghostty, iTerm2, WezTerm, Kitty, or VS Code)—**never touching or obscuring your CLI's `statusLine` or prompt box**.

- **Usable today** across **5 major AI CLIs** via a tiny, crash-safe hook bus (`term-pet emit` → atomic `state.json` → `term-pet watch`).
- **Auto-adapts to Dark & Light terminals** (`--color-scheme auto` via background detection + chroma-aware perceptual HSL adaptation).
- **Zero-risk security sandbox** for local custom JSON pixel themes (no raw ANSI escape sequences allowed).
- Also serves as the Apache-2.0 reference implementation for [`google-antigravity/antigravity-cli#2101`](https://github.com/google-antigravity/antigravity-cli/issues/2101).

---

## Install (10 seconds)

Requires Go `1.18+` and a TrueColor terminal (Ghostty, iTerm2, Warp, WezTerm, Kitty, Alacritty, etc.).

```bash
go install github.com/1vk3y/term-pet/cmd/term-pet@latest
```

Or run straight from a clone without installing:

```bash
git clone https://github.com/1vk3y/term-pet.git
cd term-pet
go build -o term-pet ./cmd/term-pet
```

---

## Quick Start (30 seconds)

### 1. Launch the Companion Pane

```bash
# Inside tmux: opens a sleek 28-col right-hand split without stealing focus!
term-pet tmux --buddy monster

# Outside tmux (Ghostty / iTerm2 / WezTerm / Zellij / VS Code split pane):
term-pet watch --buddy monster

# Want to preview all states looping immediately?
term-pet watch --buddy fire --demo
```

### 2. Wire Up Your AI CLI

Print a ready-to-paste hook config snippet with `term-pet init`:

```bash
term-pet init agy       # Antigravity CLI (via `title` — zero statusLine impact!)
term-pet init claude    # Claude Code (~/.claude/settings.json hooks)
term-pet init gemini    # Gemini CLI (~/.gemini/settings.json hooks with --json-ok)
term-pet init codex     # OpenAI Codex CLI (~/.codex/hooks.json + legacy notify fallback)
term-pet init opencode  # OpenCode (~/.config/opencode/plugins/term-pet.ts)
```

| AI CLI | Integration Point | Normalized Signals |
|---|---|---|
| **Antigravity CLI (`agy`)** | `settings.json` `title` command (`--passthrough-title`) or `hooks.json` | Nested `model`/`workspace`/`vcs`/`context_window`, `conversation_id`, `agent_state`, `tool_confirmation_pending`, live `subagents[]`, `Stop` `terminationReason` |
| **Claude Code** | `~/.claude/settings.json` hooks (`"matcher": ""`) | `UserPromptSubmit`, `PreToolUse` (`Task`/`Agent` → subagents), `PostToolUseFailure`, `StopFailure`, `PermissionRequest`, `Notification`, `SubagentStart` (`agent_type`) / `SubagentStop` counter merging, `Stop` |
| **Gemini CLI** | `~/.gemini/settings.json` hooks (`--json-ok` prints `{}`) | `BeforeAgent`/`BeforeModel`/`BeforeTool`, `AfterTool` status & object errors, `Notification` permissions, `AfterAgent` |
| **OpenAI Codex CLI** | `~/.codex/hooks.json` (recommended) or legacy `config.toml` `notify` | `hook_event_name` + `thread_id`/`turn_id` (`PermissionRequest`, `PreToolUse`/`PostToolUse`, `PostToolUseFailure`, `Stop`) & legacy `notify` (`agent-turn-*`, `approval-requested`, `turn_failed`) |
| **OpenCode** | `@opencode-ai/plugin` event bus (`term-pet.ts`) | `session.status` (`busy`/`idle`/`retry`/`error`), `session.idle`, `session.error`, `permission.asked`/`updated`/`replied`, `tool.execute.before`/`after` |
| **Any Script / CI Job** | `term-pet emit --state <...>` | `idle`, `working`, `subagents`, `approval`, `error` + optional `--label` |

### 3. Test Live State Transitions Manually

```bash
term-pet emit --state working --label "go test"
term-pet emit --state subagents --subagents 3
term-pet emit --state approval --label "migrate up"
term-pet emit --state error --label "build failed"
term-pet emit --state idle
```

*(Non-approval active states automatically decay back to `idle` after `--idle-after 45s` if an upstream CLI exits without firing a `Stop` hook. `waiting_approval` stays visible for at least `5m` so you never miss a blocked prompt.)*

### Companion Pane Hotkeys (`term-pet watch`)

| Key | Action |
|---|---|
| `t` / `n` | Cycle theme (`monster`, `fire`, and local custom JSON themes) |
| `c` | Toggle Dark / Light perceptual color scheme live |
| `d` | Toggle demo carousel mode |
| `s` | Cycle animation speed (`fast` / `medium` / `slow` / `off` reduced motion) |
| `1` – `5` | Preview states (`idle`, `working`, `subagents`, `approval`, `error`) |
| `?` | Toggle compact hotkey hint |
| `q` / `Esc` / `Ctrl+C` | Quit |

---

## Bundled Flagship Themes (`v0.2.1`)

Each bundled theme is handcrafted on a **`22×16` TrueColor Half-Block (`▀ ▄ █`) pixel canvas** (`22 cols × 8 rows`) with 4 animated frames across all 5 states:

| Theme | Display Name | Visual Concept & State Animations |
|---|---|---|
| `monster` | Pixel Monster | PICO-8 inspired cosmic pixel critter with glowing mint antennae, catchlight eyes, and blush cheeks; breathing/blinking (`idle`), bouncy sparkle hops (`working`), ecstatic star-jump dance (`subagents_running`), floating golden `[?]` speech bubble (`waiting_approval`), dizzy `X X` + coral `[!]` (`error`) |
| `fire` | Cozy Campfire | Fire-lit crossed logs with breathing ember coals and multi-stop incandescent flames; cozy hearth (`idle`), lively dancing embers (`working`), roaring bonfire with overdrive sparks (`subagents_running`), floating golden `[?]` beacon (`waiting_approval`), curling blue-gray smoke (`error`) |

<details>
<summary><strong>Preview Dark & Light static sprite sheets</strong></summary>

#### Dark Terminal (`#12141E`)
![Flagship Themes Dark](./docs/assets/flagship-themes-dark.png)

#### Light Terminal (`#F7F8FC`)
![Flagship Themes Light](./docs/assets/flagship-themes-light.png)

</details>

```bash
# Non-interactive TrueColor terminal preview
term-pet preview all
term-pet preview all --color-scheme light
term-pet preview --custom-dir examples/buddies mug
```

---

## Architecture & Engineering Highlights

```text
  ┌───────┐  ┌─────────────┐  ┌────────────┐  ┌───────────┐  ┌──────────┐
  │  agy  │  │ Claude Code │  │ Gemini CLI │  │ Codex CLI │  │ OpenCode │
  └───┬───┘  └──────┬──────┘  └─────┬──────┘  └─────┬─────┘  └────┬─────┘
      └─────────────┴───────────────┼───────────────┴─────────────┘
                                    │ JSON hook / title / plugin payload
                                    ▼
                   term-pet emit --from <cli|auto>
                       (pkg/adapter: defensive decode +
                        sanitize + atomic rename)
                                    │
                                    ▼
                      ~/.cache/term-pet/state.json
                                    │ os.Stat mtime poll + auto-idle decay
                                    ▼
                     term-pet watch --buddy monster
                     (pkg/buddy: TrueColor half-block
                      compiler + Dark/Light HSL adapter)
```

```text
term-pet/
├── cmd/
│   ├── term-pet/                     # Installable unified CLI (watch, emit, init, tmux, preview, list)
│   └── buddy-demo/                   # Full-viewport mock conversation TUI proving right-margin auto-hide
├── pkg/
│   ├── adapter/                      # Multi-CLI state normalizers (agy, claude, gemini, codex, opencode, auto), atomic store, init snippets
│   └── buddy/                        # Zero-TUI-dependency core engine: state priority, half-block pixel compiler, Dark/Light adaptation, security sandbox, custom JSON loader, layout composer
├── examples/buddies/mug.json         # Sample custom TrueColor pixel JSON theme (Steaming Mug)
├── docs/assets/                      # Lossless animated hero-demo.gif & Dark/Light showcase PNGs
└── FEATURE_REQUEST_DRAFT.md          # Official RFC submitted as google-antigravity/antigravity-cli#2101
```

- **Decoupled Core (`pkg/buddy`)**: Pure Go with zero Bubble Tea dependency so host CLIs can embed the engine in Bubble Tea v1 or v2 with a thin adapter.
- **Per-Pixel Alpha Half-Block Renderer**: Maps `(top, bottom)` pixel pairs to `' '`, `'▀'`, `'▄'`, or `'█'` (avoiding subpixel seams on same-color pairs) with run-length SGR diffing, guaranteed `\x1b[0m` reset, and automatic `NO_COLOR` fallback.
- **Chroma-Aware Dark/Light Adaptation**: Separates true RGB chroma (`max - min`) from degenerate HSL saturation so warm-white speech bubble interiors (`#FFFDF8`) stay crisp white on Light terminals while high-chroma bright yellows/cyans deepen for WCAG-friendly contrast.
- **Defense-in-Depth Rendering Sandbox**: JSON pixel themes allow **only** single printable ASCII keys mapped to `"transparent"` or strict `#RRGGBB` hex colors (`<= 24×10` cells, `<= 32` palette entries, `<= 64 KiB` files). All untrusted hook strings (`label`, `tool_name`, `branch`) and text-mode themes strip/reject 7-bit/8-bit ANSI CSI/OSC/DCS/APC escapes, C0/DEL/C1 controls, and Unicode Bidi/zero-width overrides.
- **Crash-Safe Atomic Persistence**: `WriteEventAtomic` writes to a `0600` temp file and calls `os.Rename` so concurrent `watch` readers never see truncated JSON; `watch` gates reads behind `os.Stat` `ModTime` checks for minimal idle CPU usage.

---

## Custom Local Themes

Drop custom `*.json` themes into either directory (first has higher precedence):

1. `~/.gemini/antigravity-cli/buddies/`
2. `~/.config/agy/buddies/`

Start from [`examples/buddies/mug.json`](./examples/buddies/mug.json). Invalid files emit isolated warnings without breaking built-in or sibling custom themes.

---

## Roadmap & Community Theme Unlocks

`v0.2.1` ships the full cross-CLI engine with **2 flagship pixel themes (`monster`, `fire`)** plus unlimited local custom JSON themes. Five additional handcrafted `22×16` Dark/Light adaptive themes (`arm`, `plant`, `mouse`, `crew`, `drive`) are already designed and scheduled to unlock incrementally in upcoming releases:

- [x] **`v0.1.0`** — Core Go engine, TrueColor Half-Block compiler, Dark/Light adaptation, security sandbox, `monster` & `fire`
- [x] **`v0.2.0`** — Cross-CLI adapters (`agy`, Claude Code, Gemini CLI, Codex CLI), `term-pet watch` / `emit` / `init` / `tmux`, staleness auto-idle, auto background detection, animated showcase GIF
- [x] **`v0.2.1`** — Real-world schema fixes (nested `agy` objects, Claude `agent_type`/`StopFailure`, Gemini `--json-ok`, modern Codex `hooks.json` + legacy `notify`), OpenCode plugin adapter, defensive `json.RawMessage` decoding
- [ ] **`v0.3.0`** — Community theme pack expansion (`arm` Robotic Arm, `plant` Zen Potted Plant, `mouse` Retro Bio-Mouse, `crew` 4-Person Dance Crew, `drive` Endless Road Cruiser)
- [ ] **Future** — Optional single-pane PTY wrapper (`term-pet wrap -- <cli>`), Homebrew formula, and `/buddy create` sandboxed theme generator

---

## Verification & Tests

```bash
gofmt -l .
go vet ./...
go test -v -race -cover ./...
go build ./...
```

*(You can also still launch the full-viewport right-margin simulation demo via `go run ./cmd/buddy-demo --demo --min-width 80`.)*

## License

Licensed under the [Apache License, Version 2.0](./LICENSE). See [`NOTICE`](./NOTICE) for attribution details.
