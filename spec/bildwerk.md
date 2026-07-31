# Spec: bildwerk — Go terminal-I/O library (tcell alternative)

## Context

A new Go terminal layer with tcell-style ergonomics (screen buffer +
diff refresh) but first-class support for modern terminal features:
Kitty graphics, Kitty keyboard protocol, Kitty text-sizing, OSC 8
hyperlinks, and grapheme-cluster widths. The motivation is that tcell
pre-dates these protocols and treats them as out-of-scope, while
zeichenwerk's target terminals (Kitty, Ghostty, WezTerm, iTerm2, modern
xterm) all speak them now.

The library is **standalone** (separate module) and will eventually slot
under zeichenwerk's existing `renderer.Screen` interface (8 methods),
but that integration is a follow-on step — this spec covers shipping the
library itself.

User-confirmed constraints:

- Linux + macOS only (no Windows console).
- Hobby-grade quality on the listed modern terminals + tmux passthrough.
- Phased delivery (v0.1 → v0.2 → v0.3). Tag v0.1 ASAP so zeichenwerk
  can dogfood it via a parallel `BildwerkScreen` backend alongside the
  existing `TcellScreen`.

## Module & repo

- **Name**: `bildwerk` ("Bild" = image/picture). Pairs with zeichenwerk
  semantically — drawing happens *on* a bildwerk.
- **Location**: `/home/thomas/Projects/werke/bildwerk/`, module
  `github.com/tekugo/bildwerk`, public repo `tekugo/bildwerk`.
- **License**: MIT, matching the sibling projects.

## Package layout

Public API at the module root; internals hidden. All filenames are
final (not placeholders).

**`bildwerk/` (public)**

- `bildwerk.go` — package doc, version constant.
- `screen.go` — `Screen` struct + lifecycle (`NewScreen`, `Init`,
  `Fini`, `Show`, `Sync`, `Clear`, `Size`, `Fill`, `Put`, `Get`,
  `ShowCursor`, `HideCursor`, `SetCursorStyle`, `SetCursorColor`,
  `EnableMouse`, `DisableMouse`, `SetMouseShape`, `SetTitle`,
  `CellPixelSize`, `WindowPixelSize`, `BackgroundColor`, `IsDark`,
  `Events`).
- `cell.go` — `Cell`, `Style`, `Color`, `Attr`, `UnderlineStyle`.
- `event.go` — `Event` interface; `EventKey`, `EventMouse`,
  `EventResize`, `EventPaste`, `EventFocus`, `EventError`,
  `EventThemeChange` (light/dark or palette change). Extended
  `EventKey` carries Kitty-protocol modifier set + release flag.
- `keys.go` — `Key` enum + named constants (F1-F12, navigation, Ctrl+A
  through Ctrl+Z, Tab, Esc, Backspace, Delete, Enter, Rune).
- `mouse.go` — `MouseButton`, `MouseMod`, `MouseShape` (text, pointer,
  grab, not-allowed, …).
- `image.go` — `LoadImage`, `DrawImage`, `DrawImagePlaceholder`,
  `ClearImage`, `ClearAllImages`, `PlacementID`. The placeholder
  variant emits Kitty unicode-placeholder cells (`U+10EEEE`) instead
  of direct positioning so the image can be re-flowed by callers that
  manage their own grid.
- `clipboard.go` — `SetClipboard(text)`, `GetClipboard(callback)`
  via OSC 52. `GetClipboard` is async (terminal reply comes back as a
  one-shot callback) because not all terminals respond and a sync API
  would deadlock.
- `hyperlink.go` — cell-range hyperlink API.
- `textsize.go` — Kitty text-sizing (scale, super/subscript, overlap).
- `notify.go` — `Notify(NotifyOpts)` via OSC 99 (Kitty-style rich
  notifications) with a graceful fallback to OSC 9 (ConEmu/iTerm
  simple) when the terminal doesn't advertise OSC 99.
- `progress.go` — `SetProgress(ProgressState)` via OSC 9 ; 4
  (taskbar/dock progress; supported by ConEmu, Windows Terminal,
  WezTerm, Kitty, Ghostty).

**`internal/term/`** — termios + tty fd lifecycle (`golang.org/x/term`
to save/restore termios; SIGWINCH via `signal.Notify` + self-pipe;
`unix.IoctlGetWinsize` for size).

**`internal/caps/`** — capability detection. Env-var prior plus a
non-blocking probe (see "API decisions" below).

**`internal/input/`** — byte→event decoder. Files: `reader.go`,
`csi.go`, `kitty_u.go`, `osc.go` (OSC 52 paste replies, OSC 10/11/12
color query replies, OSC 21 theme reports), `resize.go` (Kitty in-band
resize `CSI ? 2048`), `utf8.go`.

**`internal/output/`** — encoder. Files: `writer.go`, `sgr.go`,
`cursor.go`, `kitty_graphics.go`, `hyperlink.go`, `textsize.go`,
`clipboard.go` (OSC 52 set/get), `title.go` (OSC 0/1/2),
`color.go` (OSC 10/11/12 fg/bg/cursor color set + query),
`mouse_shape.go` (OSC 22), `notify.go` (OSC 99 + OSC 9 fallback),
`progress.go` (OSC 9 ; 4),
`mode.go` (DECSET/DECRST for mouse 1006+1003, paste 2004, focus 1004,
alt-screen 1049, Kitty kbd push/pop, sync output 2026, in-band
resize 2048).

**`internal/diff/`** — `buffer.go` (front/back `[]Cell` + per-row dirty
bitmap), `diff.go` (per-row span emission).

**`testdata/`** — recorded terminal-reply fixtures so unit tests run
without a tty.

## Key API decisions

### Cell layout — 16 bytes, two `uint64` words

A `Cell` is two `uint64`s, packed so the hot path (rune + fg + attrs)
lives in the first word and the cold path (bg + underline color +
sidecar index) lives in the second. Diff is two 64-bit compares per
cell.

```go
type Cell struct {
    Hi uint64   // hot — read on every render pass
    Lo uint64   // cold — read when style changes or extras present
}
```

**`Hi` (64 bits)**
```
bit  0..20  rune          (21)   primary codepoint, U+0..U+10FFFF
bit 21..22  width          (2)   0=trailing-half-of-wide, 1=normal, 2=wide
bit 23..25  ulStyle        (3)   none / solid / double / curly / dotted / dashed
bit 26..33  attrs          (8)   bold | italic | ul | strike | blink | reverse | dim | faint
bit 34..37  flags          (4)   has-link | has-image | has-combine | has-textsize
bit 38..61  fg RGB        (24)   foreground, full 24-bit color inline
bit 62..63  reserved       (2)
```

**`Lo` (64 bits)**
```
bit  0..23  bg RGB        (24)   background
bit 24..47  ul RGB        (24)   underline color (ignored when ulStyle=none)
bit 48..63  extrasIdx    (16)   sidecar index; valid iff any of `flags` is set
```

**Width encoding.** Two bits, explicit. A wide glyph (e.g. CJK,
emoji) is recorded as one cell with `width=2` followed by one cell
with `width=0` and `rune=0`. The trailing cell still carries its own
attributes/fg/bg so an emoji can have a background fill that extends
across both columns; the encoder skips emitting its rune.

**Diff.** Per-row dirty bit decides *which rows to scan*; inside a
dirty row, the per-cell compare is `front.Hi != back.Hi || front.Lo
!= back.Lo`. Adjacent cells with identical `Lo` and matching style
bits coalesce into a single SGR + run emission.

**Sidecar — `Screen.extras`.** Holds the rarely-used per-cell data.
Indexed by the 16-bit `extrasIdx` (so up to 64K simultaneously
decorated cells; more than any reasonable terminal grid).

```go
type Extras struct {
    Combine  []rune    // nil when has-combine flag clear
    Link     uint32    // 0 = none; index into linkTable
    Image    uint32    // 0 = none; hi 12 bits placement ID, lo 20 bits offset
    TextSize uint16    // Kitty packed: 3 bit scale | 1 super | 1 sub | 1 overlap | 10 reserved
}
```

A free-list ring hands out indices on `Put`. Clearing a cell releases
its index back to the free-list. Combining-rune slices and the
`Image` placement table are owned by `Screen`, not by the buffer
cells, so cells are pure value-types and the buffer can be copied or
diffed with zero allocation.

**Memory.** 16 bytes × cells. A 200×60 buffer = 192 KB per side;
front + back = 384 KB. An array of `Cell` is 16-byte aligned, four
per 64-byte cache line.

**Alternative considered, rejected: 8-byte cell** with palette
indices plus a sidecar-escape sentinel. Halves memory but forces
every true-color themed cell (the common case for zeichenwerk) into
a sidecar hash lookup on every render. Net loss for our workload.
Documented here so it doesn't get re-litigated later.

### Diff strategy

Per-row dirty bit, not per-cell. `Show()` walks dirty rows only,
emits one `CUP` per dirty run, coalesces adjacent cells with matching
style bits into a single SGR + text run. `Sync()` ignores dirty bits
and reissues everything.

**Event delivery** — single buffered channel `Events() <-chan Event`
(cap 64). One input goroutine spawned by `Init`, joined on `Fini` via
context. Matches zeichenwerk's existing tcell consumption pattern so
the integration adapter is a one-line swap.

**Capability probe — non-blocking, bounded**
1. Read env vars first (`TERM`, `TERM_PROGRAM`, `KITTY_WINDOW_ID`,
   `GHOSTTY_RESOURCES_DIR`, `WEZTERM_PANE`, `COLORTERM`, `TMUX`) and
   form an optimistic capability prior.
2. Send all probes in one burst, ending with **DA1** (`CSI c`) as the
   sentinel: kitty-kbd query (`CSI ? u`), XTVERSION (`CSI > q`),
   kitty-graphics query, background color (`OSC 11 ; ?`), cell pixel
   size (`CSI 16 t`), window pixel size (`CSI 14 t`), theme query
   (`OSC 21 ; ?`), DA1.
3. Wait ≤200 ms for the DA1 reply. Any earlier reply is parsed and
   recorded. If DA1 doesn't arrive, fall back to env prior — bg/theme
   stay unknown, graphics stays gated on the runtime round-trip test.
4. While probing, the reader is already running but routes events to a
   probe queue; user events buffered there get re-emitted on the
   public channel once probe completes.

This avoids the classic "send query, block on read, never get a reply"
hang on terminals (or multiplexers) that don't answer.

**Concurrency** — single writer goroutine for all output (mutex on
encoder), single reader goroutine for all input. `Show()` is
synchronous; it does its own write under the writer lock. No
goroutine-per-event.

## Phased delivery

**v0.1.0 — "Drop-in tcell parity"** (zeichenwerk-dogfood target)
- termios raw mode, alt screen, SIGWINCH via self-pipe + poll.
- UTF-8 decode + `uniseg.StringWidth`.
- Front/back buffer with per-row dirty diff.
- 24-bit RGB + 16 named colors; bold/italic/underline (solid only)/
  strike/blink/reverse/dim.
- Mouse SGR (1006 + 1003), bracketed paste (2004), focus events (1004).
- Legacy CSI/SS3 key decoder: arrows, F1-F12, Home/End/PgUp/PgDn,
  Ctrl+letter, Esc, Tab, Backspace, Delete, Enter, Rune.
- DECSCUSR cursor styles (6 variants).
- Events channel.
- Env-var-only capability detection (no terminal probe yet).

**v0.2.0 — "Quality + Kitty input"**
- Capability probe (DA1 sentinel + 200 ms timeout).
- Kitty keyboard protocol (CSI u): push on Init, pop on Fini.
  Disambiguates Ctrl+Tab, modifier-only events, key release.
- Extended underlines (double, curly, dotted, dashed) + underline color.
- OSC 8 hyperlinks.
- Synchronized output (DECSET 2026) bracketing each flush.

**v0.3.0 — "Pictures + polish"**
- Kitty graphics protocol (load, place by ID, clear by ID,
  clear-all). Chunked APC payloads, base64-encoded PNG.
- tmux passthrough wrapper (`ESC Ptmux;ESC <payload, ESCs doubled> ESC \`),
  gated on a live round-trip test of a 1×1 probe image — fall back to
  "no images" if the round-trip fails.
- Kitty text-sizing protocol (per-cell scale, super/subscript, overlap).
- Image-occupied cells tracked in the buffer so diff doesn't redraw
  cells obscured by graphics.
- **OSC 52 clipboard** — `SetClipboard(text)` and async
  `GetClipboard(cb)`. Works through SSH and tmux when
  `set-clipboard on`.
- **In-band cell/window pixel size** — `CSI 14 t` (window pixels),
  `CSI 16 t` (cell pixels), `CSI 18 t` (cell size). Needed for sizing
  graphics correctly; ride the same probe machinery as DA1.
- **Window title** — `OSC 0/1/2` via `Screen.SetTitle(s)`.
- **Cursor color** — `OSC 12` via `Screen.SetCursorColor(c)`.

**v0.4.0 — "Quality of life"**
- **Background-color + theme query** — `OSC 11` to read terminal bg
  color, `OSC 21` for Kitty/Ghostty color-scheme reports. Drives
  `Screen.BackgroundColor()` and `Screen.IsDark()`; emits
  `EventThemeChange` when the terminal pushes a scheme update.
- **Kitty in-band resize events** — `CSI ? 2048 h`. Terminals push
  resize events through the input stream; resize signal becomes
  multiplexer-resilient. Coexists with SIGWINCH for terminals that
  don't advertise the mode.
- **Mouse cursor shape** — `OSC 22 ; <name>` (text, pointer, grab,
  not-allowed, …) via `Screen.SetMouseShape(MouseShape)`.
- **Kitty unicode placeholders for graphics** —
  `DrawImagePlaceholder()` emits cells bearing `U+10EEEE` so callers
  that manage their own grid (e.g. editors with inline image cells)
  can place images without absolute coordinates.
- **OSC 99 notifications** — `Screen.Notify(NotifyOpts{Title,Body,
  Urgency,IconName,…})`. Fall back to OSC 9 simple notifications when
  the terminal doesn't advertise OSC 99.
- **OSC 9 ; 4 progress** — `Screen.SetProgress(ProgressState)` for
  taskbar/dock indicators.

After v0.4, zeichenwerk can drop `gdamore/tcell` from its `go.mod`.

## Dependencies

- `golang.org/x/term` — termios save/restore, raw mode.
- `golang.org/x/sys/unix` — `IoctlGetWinsize`, signal constants,
  `Poll`.
- `github.com/rivo/uniseg` — grapheme cluster iteration + width.

Standard library only beyond those three. Explicitly **not** pulling
`mattn/go-runewidth` (uniseg supersedes it), no pty libs, no color-name
DB (theme layer above us already resolves names).

## Top risks for v1

1. **SIGWINCH during `read(tty)`.** On Linux signals interrupt with
   `EINTR`; macOS depends on `SA_RESTART`. **Mitigation**: don't read
   the tty raw — `unix.Poll` on the tty fd plus a self-pipe woken by
   the SIGWINCH handler. Resize becomes a poll branch, not a
   signal-in-syscall race.

2. **OSC/DA replies mixed with user keystrokes during startup.**
   **Mitigation**: full-parse first, classify after. Probe-shaped
   events (CSI with `?`/`>` intermediate, or OSC) → probe queue;
   everything else → buffered for re-emit on the public channel after
   probe finishes.

3. **tmux Kitty-graphics passthrough.** Requires `allow-passthrough on`
   plus correct ESC doubling in the wrapper. **Mitigation**: dedicated
   `passthrough_test.go` with golden byte sequences, and a runtime
   round-trip probe of a 1×1 image before enabling Kitty graphics under
   tmux — fall back to "no images" if it fails.

4. **uniseg width vs actual terminal rendering.** ZWJ emoji, regional
   indicators, and ambiguous-width East Asian chars are
   terminal-dependent. **Mitigation**: trust `uniseg.StringWidth` as
   the contract; document it. Single escape hatch:
   `Screen.SetAmbiguousWide(bool)` for CJK locales. No
   per-terminal width quirks tables.

## Existing code to reference (not modified by this spec)

These zeichenwerk files define the contract `bildwerk` must eventually
satisfy. None of them are touched as part of this spec; they're cited
so the bildwerk API stays compatible.

- `/home/thomas/Projects/werke/zeichenwerk/renderer/screen.go` —
  8-method `Screen` interface (Clear, Clip, Flush, Get, Put, Set,
  SetUnderline, Translate).
- `/home/thomas/Projects/werke/zeichenwerk/renderer/tcell-screen.go` —
  current tcell adapter; the future `bildwerk-screen.go` mirrors it
  one-for-one.
- `/home/thomas/Projects/werke/zeichenwerk/ui.go` — direct tcell
  callers outside the Screen interface (cursor style, mouse enable,
  event channel). These are the app-level hooks the bildwerk adapter
  also has to expose.

## Verification

**Per-package tests** (no live tty needed thanks to `testdata/` and
`internal/term` injection points):

- `internal/input`: golden CSI/OSC fixture parsing (arrows, F-keys,
  mouse SGR, bracketed paste, Kitty CSI u, OSC 8 replies).
- `internal/output`: byte-level golden tests for SGR builder, Kitty
  graphics payload chunking, OSC 8 emission, tmux passthrough wrapping.
- `internal/diff`: feed a sequence of `Put` calls into two buffers and
  assert the emitted byte stream is minimal (count CUP + SGR bytes).
- `internal/caps`: replay recorded DA1/DA2/XTVERSION reply streams,
  assert resulting `Caps` struct.

**Manual smoke tests** per phase, run in real Kitty + Ghostty +
tmux+kitty + iTerm2 + plain Linux console (where applicable):

- v0.1: cmd/ examples — `cmd/keys/` (echo every event with raw bytes),
  `cmd/paint/` (cell colors + cursor styles), `cmd/mouse/` (drag,
  wheel, paste, focus).
- v0.2: extend `cmd/keys/` with Kitty-protocol output (release events,
  Ctrl+Tab); `cmd/links/` (OSC 8 hyperlinks at known coordinates).
- v0.3: `cmd/images/` (load a PNG, draw at a known position, clear by
  ID); rerun under tmux to verify passthrough. `cmd/clipboard/`
  (set + read-back round trip via OSC 52). `cmd/title/` (verify
  window title + cursor color stick after redraw).
- v0.4: `cmd/theme/` (print detected bg color + dark/light state;
  hot-swap terminal theme and confirm `EventThemeChange` fires).
  `cmd/resize/` (toggle in-band mode and confirm resize events arrive
  through the stream even when SIGWINCH is masked).
  `cmd/cursor-shape/` (cycle through mouse shapes over different
  regions). `cmd/notify/` (fire a notification, confirm OSC 99 →
  OSC 9 fallback path).

**zeichenwerk integration smoke** — once v0.1 is tagged:
- Add `renderer/bildwerk-screen.go` in zeichenwerk implementing the
  same 8-method interface against `bildwerk.Screen`.
- Toggle via `BILDWERK=1` env var.
- Run `cmd/showcase/`, `cmd/editor/`, `cmd/demo/` under both backends
  and confirm identical visuals + key handling.

## Deferred / future considerations

Documented so they're on the radar but explicitly NOT scheduled for
v0.1–v0.4. Add a milestone when a real use case lands.

- **OSC 133 FinalTerm semantic prompts** — shell-integration only;
  not relevant for a TUI library. Could be useful if bildwerk later
  ships a shell-host widget.
- **Kitty animation protocol** — graphics-protocol extension for
  inline animated images. Heavy lift, narrow audience.
- **Kitty remote control** — full RPC over a Unix socket
  (`kitty @ …`). Way out of scope.
- **Sixel / iTerm2 inline images** — Kitty graphics covers our
  targets (Ghostty, Kitty, WezTerm, modern iTerm2 all support it).
  Sixel would be a fallback for terminals that ship sixel but not
  Kitty graphics — currently none on our supported list.
- **OSC 4 palette set/query** — runtime modification of the 16/256
  palette indices. Niche; theme work is done by the layer above us.
- **OSC 7 working directory reporting** — shell-side concern, not
  TUI-app concern.
- **modifyOtherKeys (`CSI > 4 ; n m`)** — superseded by Kitty kbd on
  every terminal we target. Skip.

## What is NOT in this spec

- Windows console support.
- A pluggable backend abstraction *inside* bildwerk (single Unix
  backend only).
- Sixel or iTerm2-inline-image protocols (Kitty graphics only;
  iTerm2 supports Kitty graphics in recent versions).
- Reimplementing tcell's terminfo database — we target a known short
  list of modern terminals and use env-prior + DA probes.
- Migration of zeichenwerk off tcell. That's a follow-on PR after v0.4.
