### Is your feature request related to a specific problem?

*(Scope: **Antigravity CLI (`agy`)**, not the Desktop App.)*

During long-running `agy` sessions—such as extended thinking, parallel multi-subagent runs, or waiting on tool confirmations—users frequently keep the terminal visible in their peripheral vision while working in an editor or browser. Relying solely on static log output or small inline spinners makes important state transitions easy to miss at a glance, especially:

- When `agy` pauses for user input (`tool_confirmation_pending: true`), leaving a session silently blocked until noticed.
- When multiple subagents spin up concurrently (`subagents` with `status: "running"`), making overall activity bursts harder to gauge visually.
- When an error occurs mid-run and needs attention.

Existing `statusLine` and `title` integrations work well for concise telemetry and terminal window titles, but they cannot provide richer ambient visual companionship without crowding or wrapping the bottom status bar. Meanwhile, wide terminal windows routinely leave substantial empty horizontal space on the right side of the conversation viewport.

### Describe the solution you'd like

Add **Terminal Buddy (`/buddy`)**: an opt-in, state-aware ambient animation dock rendered in the blank space along the right side of the `agy` conversation viewport.

#### 1. Placement & Zero-Interference Layout

- **Never in the status bar**: Terminal Buddy must never alter, crowd, or occlude `statusLine` or the sticky bottom prompt box.
- **Borderless floating right-margin dock**: Renders cleanly as a transparent-background TrueColor Half-Block (`▀ ▄ █`) pixel sprite floating directly in the unused right-hand blank space of the conversation viewport—no heavy box borders, accompanied only by a subtle single-line state micro-caption underneath.
- **Opt-in by default**: Disabled out of the box (`enabled: false`) so default `agy` layouts and minimalist workflows remain completely untouched.
- **Responsive auto-hide**: Automatically hides without layout jitter whenever:
  - `terminal_width` drops below a safe threshold (e.g., `< 115` columns, configurable),
  - Conversation content requires full terminal width, or
  - Full-screen overlays and alternate views are open (`/diff`, `/artifact`, `/help`, `/swarm board`).
- **`altScreenMode` awareness & scrollback safety**:
  - In `altScreenMode: "always"`, renders cleanly as a right-hand gutter alongside the conversation viewport via Bubble Tea v2 horizontal layout composition.
  - In inline mode (`altScreenMode: "default"` or `"never"`), degrades safely so native terminal scrollback and mouse text selection are never corrupted—either gating the dock to alt-screen mode (with a brief notice when toggled in inline mode) or confining rendering strictly to the live Bubble Tea active view above the prompt border without writing into committed scrollback history.

![Dark vs Light Terminal Viewport Mockup — Borderless Floating Right-Margin Buddy](https://raw.githubusercontent.com/1vk3y/term-pet/main/docs/assets/dark-vs-light-mockup.png)

```text
+----------------------------------------------------+----------------------+
| Conversation Viewport                              |  Terminal Buddy Dock |
|                                                    | (right-margin blank) |
|  > Refactor auth middleware and run tests          |   (borderless 22x16  |
|                                                    |   TrueColor pixel    |
|  * Reading pkg/auth/middleware.go                  |   sprite floating    |
|  * Spawning 2 subagents (tests, lint)...           |   over blank margin) |
|                                                    |      ⚡ sub · 2      |
|  (Auto-hides when width < 115 cols or during       |                      |
|   /diff, /artifact, /help, /swarm board)           |                      |
+----------------------------------------------------+----------------------+
| > Ask Antigravity anything...                                             |
+---------------------------------------------------------------------------+
| statusLine (untouched: model | context% | git branch | active tasks)      |
+---------------------------------------------------------------------------+
```

#### 2. Commands, CLI Flags & Configuration

**Slash commands** (under `Configurations`, alongside `/statusline` and `/title`):

| Command | Behavior |
|---|---|
| `/buddy` | Enable Terminal Buddy using the default or last-selected theme |
| `/buddy <theme>` | Switch the active theme. On an unknown name, show a friendly fuzzy suggestion (e.g., `Unknown theme "frie". Did you mean "fire"? Or place custom JSON themes in ~/.gemini/antigravity-cli/buddies/.`)—never silently trigger AI generation on typos |
| `/buddy list` | List available built-in and local custom themes |
| `/buddy demo` | Open a preview carousel cycling through themes and animation states |
| `/buddy off` | Disable Terminal Buddy |

**CLI flag & settings**:

- Startup flag: `agy --buddy <theme>` (and composable with `--settings '{"buddy":...}'`).
- Persistent configuration in `~/.gemini/antigravity-cli/settings.json` (plus a toggle in `/config`):

```json
{
  "buddy": {
    "enabled": false,
    "theme": "monster",
    "minTerminalWidth": 115
  }
}
```

- **Respects existing `agy` preferences**:
  - Honors `runningLightSpeed` (`fast` / `medium` / `slow` / `off`) to scale animation cadence or freeze to a single static frame for reduced motion.
  - Honors `colorScheme` (`dark` / `light`) with perceptual saturation & contrast adaptation so sprites, sparks, and micro-captions stay crisp and legible on both Dark and Light terminals without neon glare or washed-out highlights.

#### 3. State-Aware Event Mapping

Terminal Buddy binds directly to `agy`'s existing session state signals (already exposed to `statusLine` and `title`), prioritized so actionable states take precedence:

| Priority | `agy` State Signal | Buddy State | Visual Behavior |
|---|---|---|---|
| 1 | `tool_confirmation_pending == true` | `waiting_approval` | High-visibility attention cue (e.g., raised sign or alert badge) so blocked prompts stand out immediately |
| 2 | `agent_state == "error"` | `error` | Brief error/alert reaction before settling |
| 3 | `subagents` has any entry with `status == "running"` | `subagents_running` | High-energy parallel activity boost |
| 4 | `agent_state` in `["thinking", "working", "tool_use"]` | `working` | Active work animation synced to reasoning and tool calls |
| 5 | `agent_state == "idle"` | `idle` | Calm, low-FPS ambient idle loop |

#### 4. Built-In Launch Themes

Seven launch themes crafted as **`22x16` TrueColor Half-Block (`▀ ▄ █`) pixel-art sprites** (occupying just `22 cols x 8 rows` in the right margin with true per-pixel transparency, Dark/Light adaptive contrast, and automatic `NO_COLOR` fallback):

| Theme | Name | Visual Concept & State Animations |
|---|---|---|
| `arm` | Robotic Arm | Articulated industrial orange-and-steel mechanical arm; subtle idle servo calibration; arc-welding sparks when working; dual-arm parallel assembly during subagent runs |
| `plant` | Zen Potted Plant | Terracotta potted greenery gently swaying in idle; blooming sakura flower when working; flourishing 3-blossom canopy for subagents; falling water drop for approval |
| `fire` | Cozy Campfire | Fire-lit crossed logs with breathing ember coals and multi-stop incandescent flames; roars taller with overdrive sparks during multi-subagent parallel runs; curling blue-gray smoke on error |
| `monster` | Pixel Monster | PICO-8 inspired cosmic pixel critter with glowing mint antennae, catchlight eyes, and blush cheeks; bouncy hops when working; happy star-jump dance for subagents; floating golden `[?]` speech bubble on approval |
| `mouse` | Retro Bio-Mouse | Classic retro beige scroll-wheel computer mouse fused with round rosy mouse ears, twitching whiskers, and a curling pink tail; left/right buttons and scroll wheel illuminate with state transitions |
| `crew` | 4-Person Dance Crew | Four colorful male and female chibi pixel dancers grooving in sync on a stage floor; synchronized choreography when working; jumping wave routine with sparkles during subagent runs |
| `drive` | Endless Road Cruiser | Rear-elevated perspective over a retro coupe roof and reflective cyan windshield cruising down a twilight highway with scrolling lane dashes; twin cyan nitro flames on subagent runs and alternating hazard blinkers on approval |

#### 5. Local Custom Theme Extensibility & Security Sandbox

Users can add custom themes as declarative local JSON files under `~/.gemini/antigravity-cli/buddies/*.json` (matching `agy`'s existing `~/.gemini/antigravity-cli/` layout; optionally also checking `$XDG_CONFIG_HOME/agy/buddies/*.json`). Pixel themes declare a validated `#RRGGBB` palette and a `W x (H*2)` pixel grid (plain text-mode themes remain supported as well):

```json
{
  "name": "mug",
  "displayName": "Steaming Mug",
  "renderMode": "pixel",
  "width": 16,
  "height": 7,
  "palette": {
    ".": "transparent",
    "o": "#2A2B3D",
    "c": "#E4DDD2",
    "h": "#F5F0E6",
    "d": "#B2A99C",
    "k": "#6F432B",
    "l": "#9B6242",
    "s": "#94A3B8"
  },
  "states": {
    "idle": {
      "fps": 3,
      "frames": [
        {
          "color": "muted",
          "pixels": [
            "................",
            ".....s...s......",
            "......s...s.....",
            ".....s...s......",
            "...ooooooooo....",
            "..okllllllkko...",
            "..ohccccccdcoo..",
            "..ohccccccdco.o.",
            "..ohccccccdco.o.",
            "..ohccccccdcoo..",
            "..odccccccddo...",
            "...odddddddo....",
            "....ooooooo.....",
            "................"
          ]
        }
      ]
    }
  }
}
```

**Render Sandbox & Accessibility Requirements**:

- **Zero raw escape-sequence injection**: Strip or reject all ANSI/CSI/OSC escape sequences, C0/DEL/C1 controls, and bidi/zero-width overrides in JSON themes. Pixel themes accept **only** single printable ASCII keys mapped to `"transparent"` or strict `#RRGGBB` hex colors—all terminal SGR half-block output is synthesized exclusively by the trusted renderer with guaranteed `\x1b[0m` resets, making escape injection structurally impossible.
- **Strict bounding-box & cell-width clamping**: Enforce hard limits on dimensions (e.g., `<= 24 cols x 10 rows` / `24x20` pixels), maximum palette entries (`<= 32`), maximum frames per state, and maximum file size (`64 KiB`). Validate grapheme cluster display widths (including East Asian wide characters and emoji) so frames can never overflow or misalign adjacent conversation lines.
- **Accessibility, `NO_COLOR`, and Dark/Light clarity**: Excluded from transcripts and copy-paste buffers; respects `runningLightSpeed: "off"` (static frame 0), `NO_COLOR` (clean unstyled half-block fallback), and `colorScheme` (`dark`/`light` perceptual contrast adaptation).

#### 6. Future Work (Phase 2 Roadmap)

- **Explicit AI theme generation (`/buddy create <description>`)**: A future opt-in subcommand allowing `agy` to synthesize custom theme JSON on demand, validated through the same bounding-box and control-character sandbox and cached locally under `~/.gemini/antigravity-cli/buddies/`. Keeping generation behind an explicit `create` subcommand prevents accidental token spend or UI glitches from typos in `/buddy <theme>`.
- **Sandboxed right-margin widget slot API**: Longer term, the right-side gutter could be generalized into a lightweight widget slot alongside `statusLine` and `title`.

### Describe alternatives you've considered

1. **Rendering inside `statusLine`**: Rejected because the bottom status bar already carries high-density operational telemetry (model, context window, git branch, background tasks), and a single line cannot express clear multi-state animations without crowding or truncation.
2. **External `tmux` / side-pane wrapper**: Workable today by piping `statusLine` or `title` JSON payloads into a separate pane process, but requires a terminal multiplexer, breaks single-pane terminal workflows, and cannot integrate natively with `/buddy`, `/config`, `colorScheme`, or Bubble Tea v2 viewport resizing.
3. **Additional inline spinner styles only (e.g., `#2061`)**: Custom spinners are a great fit for minimalists and complementary to this feature, but single-character inline spinners cannot offer distinct peripheral cues for states like `waiting_approval` vs. concurrent subagent runs or personalizable ambient themes. Keeping `/buddy` strictly opt-in serves both audiences without trade-offs.

### Additional context

- **Consistency with existing `agy` design**: `agy` already supports opt-in TUI visual personality via **Seasonal Themes** and `runningLightSpeed`, and community demand for visual customization is also reflected in `#2061`. Architecturally, `agy` is built with Go and Charm Bubble Tea v2 (which already powers multi-pane views such as `/swarm board`) and exposes a structured session state model (`agent_state`, `subagents`, `tool_confirmation_pending`) shared by `statusLine` and `title`, making Terminal Buddy a natural, low-dependency fit.
- **Reference prototype available**: A standalone Go (Bubble Tea-compatible) reference implementation is published at **https://github.com/1vk3y/term-pet** (Apache-2.0), demonstrating the `22x16` TrueColor Half-Block pixel renderer, Dark/Light perceptual color adaptation, borderless floating right-margin & responsive auto-hide layout engine, flagship themes (`monster`, `fire`), custom JSON theme loader, security sandbox, and unit tests (with the full 7-theme set ready to contribute if maintainers are interested).

![Flagship Pixel Themes — Dark Terminal](https://raw.githubusercontent.com/1vk3y/term-pet/main/docs/assets/flagship-themes-dark.png)

![Flagship Pixel Themes — Light Terminal](https://raw.githubusercontent.com/1vk3y/term-pet/main/docs/assets/flagship-themes-light.png)
