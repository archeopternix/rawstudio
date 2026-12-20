# GoRAW Studio 2.0 — Redesign Concept & Implementation Spec

**Purpose** — Guide the redesign of the existing GoRAW Studio desktop alongside the [implementation plan](GoRAW-Studio-Redesign-Plan.md).

**Design target:** the dark, quiet, single-image editing surface of the reference mock (vertical original/preview split, thin parameter sliders with graded tracks, collapsible history in the right panel, no card-heavy chrome).

**Status:** v1 concept — sections 4–8 are normative (build exactly this), section 13 is the phase plan Codex must follow.

---

## 0. How Codex should use this document

1. Read §2 (decisions) and §3 (screen map) first, then implement phases in the order of §13.
2. Sections 4–8 are contracts: pixel sizes, state shapes and persistence formats must not be "improved" while implementing them. If something is ambiguous, add a `TODO(spec)` comment and keep going.
3. The existing RAW decode / filter engine must be reused, not rewritten. Only the shell, the state layer and the widgets are new.
4. Every phase ends with the acceptance checks listed for it. Do not start phase *n+1* while a check of phase *n* fails.
5. Use GoYUI. Obtain explicit approval before adding any direct GoGPU usage, including inside reusable widgets.

---

## 1. Product goals

| # | Goal |
|---|------|
| G1 | One image at a time, large, unobstructed. The editor is a workspace, not a form. |
| G2 | Always visible: what the original looks like vs. what the edit does (vertical split). |
| G3 | Exactly one filter panel open at a time — no wall of sliders. |
| G4 | Every change is logged, visible and reversible (undo log as a first-class surface). |
| G5 | Never flicker. Original and preview are pre-rendered buffers that are swapped, never repainted from scratch. |
| G6 | Export is a separate page with codec and destination — the edit surface stays clean. |

**Non-goals (v1):** batch import, multi-selection, catalog/library management, printing, cloud sync, plugin API.

---

## 2. Decisions (assume these unless the repo proves otherwise)

### 2.1 Toolkit
- Use Go and GoYUI exclusively. Centralize dark design tokens in `internal/ui/theme`.
- Compose existing components first. Propose generic extensions in GoYUI and keep RAW-specific behavior in Studio. Follow the phase 0 inventory in the implementation plan.

### 2.2 Scope of the shell
- Current batch UI (file list, "Apply to selection", "Project folder", "Use source folders", "Export all", "Retry failed", "Batch log", "Copy/Paste edits") is **removed from the main surface**. Small remainders move to the Export page (§11) or are dropped. §12 maps every existing button to its destination — no button may disappear without a row there.
- Single image, single document. Loading another image replaces the document (with unsaved-changes guard).

### 2.3 Rendering
- Decode once into a **linear float32 base buffer**; all filters operate on that buffer copy-on-write.
- Two display proxies: `proxyDraft` (long edge ≤ 1024 px, used while dragging) and `proxyView` (fit to canvas, long edge ≤ 2560 px, used when idle ≥ 120 ms).
- The canvas never renders filters itself. It only blits the current front buffer (§8).

### 2.4 Language & numbers
- UI language English (as today). All strings go through `internal/ui/i18n` so a German catalog can be added later.
- Numbers are **tabular figures**, signed where meaningful: `+0.55`, `-97`, `5190`, `+3`, `1/400 s`, `ISO 160`.

---

## 3. Screen map

Two routes only. No modals except: file picker, preset-name prompt, calibration profile picker, and the unsaved-changes confirm.

```
Route "develop"  ──[Export ⌘E]──▶  Route "export"
       ▲                                 │
       └──────────[Back / ⌘E]────────────┘
```

- **develop** — 100 % of the editing work.
- **export** — codec, size, destination, write. Uses the current in-memory render result; no editing controls there.

---

## 4. Layout — Develop page (normative)

### 4.1 Frame

```text
┌──────────────────────────────────────────────────────────────────────────┐
│ GoRAW · DSC_0421.ARW   Open   Undo Redo   Fit  1:1  Split  Preset  Export│
├───────────────────────────────────────────────┬────────┬─────────────────┤
│                                               │ Rail   │ EXPOSURE        │
│                                               │        │                 │
│       ORIGINAL        │       PREVIEW         │ Exp.   │ Exposure  +0.55 │
│                       │                       │        │ ─────────●───── │
│                       │                       │ Tone   │ Contrast    +12 │
│                       │                       │        │ ────────●────── │
│                       │                       │ Color  │ Highlights  -23 │
│                       │                       │        │ ─────●───────── │
│                       │                       │ WB     │                 │
│                       │                       │ …      │                 │
│                                               ├────────┴─────────────────┤
│                                               │ ▾ Undo history       3   │
│                                               │   Exposure        +0.55  │
│                                               │   Contrast          +12  │
│                                               │ ● Highlights        -23  │
├───────────────────────────────────────────────┴──────────────────────────┤
│ 6000 × 4000 · ISO 160 · 1/400 s · f/4.0              Ready        42%    │
└──────────────────────────────────────────────────────────────────────────┘
```

| Region | Height | Content |
|---|---|---|
| A | 52 px | action bar (§6.1) |
| C | fill | canvas + palette column (380 px fixed) |
| D | 160 px, collapsible to 24 px | undo log across the bottom of the right panel only (§6.7) |
| E | 24 px | status bar |

- Window default 1600 × 1000, minimum 1180 × 760. Canvas area never below 560 × 420.
- Right column fixed **380 px** (not resizable in v1), canvas takes the rest.
- Split inside canvas: **1 px** divider, hairline `#4A4A4A`, drag handle 24 × 24 px centered on it, snap to 50 % on double-click, range 15–85 %.
- Region labels: 11 px uppercase, letter-spacing 0.06em, `labelORIGINAL` / `labelPREVIEW`, color `#9A9A9A`, offset 12 px from the top edge of the image, centered over each half, with a 60 % `#000` pill behind for legibility on bright photos.

### 4.2 Canvas behaviour
- Image is always **fit** on load, centered, with 24 px breathing room; no scrollbars in fit mode.
- Zoom: `⌘= / ⌘- / ⌘0 (fit) / ⌘1 (100 %)`, plus wheel with `⌘` held; drag with space held to pan. Zoom indicator lives in region E and is clickable (cycles Fit → 100 % → 200 %).
- Left half shows the **pristine** proxy (no filters), right half the **edited** proxy. Both halves share one proxy resolution and one geometry, so the divider never causes re-render of the original.

---

## 5. Visual design tokens

### 5.1 Color

| Token | Value | Use |
|---|---|---|
| `bg.canvas` | `#141414` | area around the image |
| `bg.panel` | `#232323` | right column, log, action bar |
| `bg.raised` | `#2A2A2A` | active param row hover |
| `bg.control` | `#333333` | track of sliders, dropdown fill |
| `line.hairline` | `#3A3A3A` | separators, 1 px |
| `line.strong` | `#4A4A4A` | split divider, focused control border |
| `text.primary` | `#E8E8E8` | values, headings |
| `text.secondary` | `#9A9A9A` | parameter labels, region labels |
| `text.muted` | `#6E6E6E` | disabled, placeholders |
| `accent` | `#E0A044` | active filter rail item, slider fill, focus ring, primary button |
| `accent.soft` | `rgba(224,160,68,0.16)` | active rail background |
| `state.positive` | `#7FB069` | negative→positive log deltas |
| `state.negative` | `#C25B5B` | warning, destructive, error |
| `mono.track` | `#4A4A4A` | neutral part of graded slider tracks |

Rules: no shadows, no gradients on surfaces, no rounded cards except the two blocks in the right column (radius 6 px). The only gradients in the UI are **slider tracks** (§6.6).

### 5.2 Type

| Role | Size / weight | Notes |
|---|---|---|
| Region label | 11 / 600, +0.06em tracking | uppercase |
| Parameter label | 12 / 500 | column width 104 px, truncate with tooltip |
| Parameter value | 12 / 500 tabular | right aligned, width 56 px |
| Panel title | 13 / 600 | e.g. "Exposure" |
| Log row | 12 / 400 tabular | 26 px row height |
| Status bar | 11 / 400 | `text.secondary` |

Use Inter if available, otherwise the GoYUI theme font. Use tabular or monospaced figures in value columns.

### 5.3 Metrics

Spacing scale 4 / 8 / 12 / 16 / 24. Radii: 4 px controls, 6 px blocks, 999 px pills.
Action button **32 × 32** (icon 18 px), horizontal gap 8 px, group gap 16 px separated by a 1 px `line.hairline` divider.
Parameter row **26 px**; label/value/control on one line: label 104 px · slider flexible ≥ 120 px · value 56 px.
Slider geometry: track **3 px** tall, full-bleed; handle **11 px** circle `#E8E8E8` with 2 px `#141414` ring, hidden until hover/drag; active track portion uses `accent` (or the graded track, §6.6).

---

## 6. Component contracts

### 6.1 Action bar (region A)
Left: app mark (16 px) + `GoRAW` + `·` + filename (truncated, tooltip shows full path) + dirty dot (4 px `accent`) when unsaved.
Middle: icon groups, single row, overflow `…` if the window is narrower than 1180 px:

| Group | Icons | Action |
|---|---|---|
| File | `open`, `reload` | open (⌘O), reload from disk |
| History | `undo`, `redo` | ⌘Z / ⇧⌘Z, disabled by log position |
| View | `fit`, `1:1`, `split`, `bypass` | fit, 100 %, toggle split ⇄ single, hold-to-bypass preview |
| Tools | `crop`, `rotate`, `eyedropper` | enters the matching filter page; eyedropper only visible for White Balance |
| Settings | `gear` | preferences (draft quality, proxies, cache) |

Right: **Preset ▾** (see §6.8) and **Export** (pill, `accent` fill, 32 px, opens route `export`, ⌘E).

Icon set: 1.5 px stroke line icons, 18 px box, `text.primary`, hover `accent`.

### 6.2 Canvas / SplitView (§4.2)
- Holds `front` buffer (§8), clips two source rects, paints labels, divider, optional zoom overlay.
- Divider drag must not trigger any render — it only changes the clip rects. This is the main anti-flicker rule for the split view.

### 6.3 Filter rail (left 76 px of region C)
- Vertical, scrollable list of **all filters** (12 in v1, §7). Item: 20 px icon + 9 px label, 56 px tall, 8 px radius on selection.
- Active item: `accent.soft` background, `accent` icon and label; inactive: `text.secondary`.
- Selection is exclusive — exactly one filter panel is shown at a time (product rule).
- Hovering shows a tooltip with the filter name and its changed-parameter count badge (e.g. "3 changed").

### 6.4 Right panel

The 76 px rail and 304 px parameter panel begin directly below the action bar. They share the space above the collapsible history. The canvas spans the entire height between the action and status bars regardless of history state.

### 6.5 Parameter panel (right 304 px)
- Header: filter title (13/600), `Reset` text button, `Bypass` eye toggle, `?` tooltip explaining scope.
- Body: one `ParamRow` per parameter, 26 px, no cards, no separators (group headers only for HSL).
- Changed values are `text.primary`; untouched values `text.secondary` — so a glance tells what has been altered.
- Rows that a filter cannot compute yet render disabled with `text.muted` and a tooltip ("available after calibration").

### 6.6 ParamRow variants
| Variant | Look / behaviour |
|---|---|
| `slider` | label · thin track · value. Drag = continuous; `shift` = 0.1× step; `alt`-click = reset to default; double-click on label = reset; wheel over row = ±1 step; arrow keys = ±1 step when focused |
| `slider-graded` | same, track filled with the semantic gradient (Saturation: `#4A4A4A→#E8E8E8→rainbow`; Vibrance: muted→vivid; Temperature: `#4A86C8→#E8E8E8→#E0A044`) |
| `select` | compact dropdown, 24 px, same metrics as sliders |
| `toggle` | 28 × 16 px pill switch, `accent` when on |
| `curve` | 200 × 140 px editor, 4 fixed + 8 addable points, channel selector (RGB/R/G/B) |
| `tool` | button row, e.g. "White balance picker", "Auto" |
| `readout` | non-interactive value (e.g. crop aspect) |

Value formatting per parameter is declared in the filter catalog (`§7`, `Format` column), never computed ad hoc in widgets.

### 6.7 Undo log (region D)
- Collapsible: header always visible (`⌄ History  Undo log · 14 steps`), body scrolls independently, newest **on top**.
- Columns: step number (32 px, `text.muted`), filter name (110 px), change (`+0.55`, 96 px, signed, tabular, green/red by direction), time `HH:MM:SS` (72 px, `text.muted`), `↩` revert (24 px, hover only).
- Current position marked with a 2 px `accent` bar on the left edge of that row; rows above (future) are 45 % opacity until a new edit truncates them.
- Clicking a row **jumps to that state** (not "revert one step") — implemented as snapshot apply (§9.3).
- `back to start` text button clears to the loaded state; `Compare` toggles hold-to-bypass of all edits.
- Maximum 500 entries, oldest rolled off (with a log notice once).

### 6.8 Preset menu (right of action bar)
- Pill button: current preset name or `Custom`, 6 px dirty dot when modified.
- Menu sections: *Recent* (last 5) · *Save preset as… (⌘S)* · *Update current* · *Load from file…* · *Save to file…* · *Reset to original*.
- Save prompt asks for a name (inline popover, not a modal).
- Loading a preset applies the full state **and** the undo log (§10), then re-renders once.

### 6.9 Export page (§11) and status bar
- Status bar: zoom %, megapixels, color space, and a right-aligned quality indicator (`Preview: draft | full`).

---

## 7. Filter catalog (v1)

One filter = one rail entry = one parameter panel. `id` is stable and used in presets and the log.

| id | Label | Parameters (`key`: range, default, step, format) | Control notes |
|---|---|---|---|
| `white_balance` | White Balance | `temperature`: 2000–12000 K, as-shot, 10, `0 K` · `tint`: −150…+150, 0, 1, `+0` | + eyedropper tool row, "Auto" button |
| `exposure` | Exposure | `exposure`: −5…+5 EV, 0, 0.01, `+0.00` | graded track |
| `tone` | Tone | `contrast` −100…100, 0 · `highlights` −100…100, 0 · `shadows` −100…100, 0 · `whites` −100…100, 0 · `blacks` −100…100, 0 | all `+0` format |
| `curve` | Tone Curve | 6-point LUT + channel selector | `curve` control, 140 px |
| `color` | Color | `vibrance` −100…100, 0 · `saturation` −100…100, 0 | both graded |
| `presence` | Clarity | `clarity` −100…100, 0 · `texture` −100…100, 0 · `dehaze` −100…100, 0 | |
| `hsl` | HSL | 8 bands (red…magenta) × `hue`/`sat`/`lum` −100…100 | 3 group headers |
| `sharpen` | Sharpening | `amount` 0…150, 40 · `radius` 0.5…3.0, 1.0, 0.1, `1.0` · `detail` 0…100, 25 · `masking` 0…100, 0 | |
| `noise` | Noise Reduction | `luminance` 0…100, 0 · `color` 0…100, 25 · `detail` 0…100, 50 | |
| `effects` | Effects | `vignette_amount` −100…100, 0 · `vignette_midpoint` 0…100, 50 · `grain` 0…100, 0 | |
| `geometry` | Geometry | `rotate` −45…45°, 0, 0.1, `+0.0°` · `crop` (rect) · `aspect` select | crop tool row |
| `calibration` | Calibration | `profile` select (from calibration store) · `red_primary`/`green_primary`/`blue_primary` (±100) | profile select disabled until a calibration was loaded |

Rules
- Every filter is a pure function `Apply(*LinearImage, ParamSet) *LinearImage`; no filter reads UI state.
- Parameter order above is the display order.
- Defaults must render bit-identical to the loaded image (identity check is part of CI, §14).

---

## 8. Rendering & buffering (anti-flicker contract)

### 8.1 Data flow

```mermaid
flowchart LR
  A[Decode once<br/>linear f32 base] --> B[proxyDraft ≤1024]
  A --> C[proxyView ≤2560]
  B --> D{render worker<br/>cancel on new gen}
  C --> D
  D --> E[back buffer]
  E -->|atomic swap<br/>gen guard| F[front buffer]
  F --> G[Canvas paints front only]
  H[pristineDraft<br/>frozen copy] --> G
```

### 8.2 Hard rules
1. **Never paint a buffer that is being written.** Renders go into `back`; on completion `front, back = back, front` under a mutex, then `canvas.Refresh()`.
2. Both proxies are **preallocated** at the same size as the canvas viewport; the canvas never resizes an image during a render, so no layout thrash and no blank frame.
3. Every render carries `gen uint64`. A finished render whose `gen != currentGen` is discarded — no stale frame ever reaches the screen.
4. Slider drag: schedule with 16 ms coalescing on `proxyDraft`; when the gesture ends, immediately schedule a `proxyView` render. Idle > 120 ms during a drag also promotes to `proxyView`.
5. The original half is `pristineDraft` — a frozen copy of the decoded proxy. It is **never** re-rendered, never filtered, never touched by undo (so the split is always instant and flicker-free).
6. Divider drag changes only clip rectangles (§6.2).
7. First paint after load: keep the previous document's front buffer on screen, dimmed 40 %, until the new document's first frame is swapped (no white flash).

### 8.3 Performance budget (reference: 24 MP ARW, 4-core laptop)
| Action | Budget |
|---|---|
| Load → first fit frame | ≤ 700 ms |
| Slider drag, single filter | ≥ 30 fps at ≤ 1024 px proxy |
| Commit (drag end) → full-quality frame | ≤ 250 ms |
| Split divider drag | no dropped frames (no render at all) |
| Undo jump | ≤ 300 ms |

---

## 9. State model

### 9.1 Document

```go
type Document struct {
    Path        string
    Base        *LinearImage            // decoded, linear f32, immutable
    ProxyDraft  *Image                  // ≤1024 px, immutable
    ProxyView   *Image                  // ≤2560 px, immutable
    Pristine    *Image                  // frozen draft copy for the original half
    Params      map[FilterID]ParamSet   // sparse: absent = defaults
    ActiveFilter FilterID
    PresetName  string                  // "" = Custom
    Dirty       bool
    Log         *UndoLog
}

type ParamSet map[string]float64        // scalars; structured values (curve, crop) in side structs
type ParamChange struct {
    ID     int       `json:"id"`
    TS     time.Time `json:"ts"`
    Filter FilterID  `json:"filter"`
    Param  string    `json:"param"`
    From   float64   `json:"from"`
    To     float64   `json:"to"`
    Gesture string   `json:"gesture"`   // groups changes of one drag
}
```

### 9.2 Undo log semantics
- One log entry **per gesture**, not per frame: on gesture start capture `from`, on release write `{from → to}` if they differ.
- Discrete actions (dropdown, reset, auto) write one entry immediately.
- `UndoLog` keeps `entries []ParamChange` + `cursor int` (index of the last applied entry). Undo = move cursor left and apply inverse; redo = move right. A new edit after undo truncates `entries[cursor+1:]`.
- Structured values (curve points, crop rect) store `from/to` as JSON in a parallel field `Blob string`, excluded from numeric formatting.

### 9.3 Jump-to-state
Because the parameter space is small, jumping renders from a **snapshot**: replay `entries[0..i]` onto a defaults map (≤ 500 × ~3 params — microseconds), then one render. Never step through N renders.

---

## 10. Presets (file format)

Save/load of "filter preset set incl. undo log", JSON, UTF-8, extension `.gorawpreset`:

```json
{
  "schema": "goraw.preset/1",
  "name": "Kontrast stark",
  "created": "2025-05-04T10:12:00Z",
  "app": "GoRAW Studio 2.0",
  "activeFilter": "tone",
  "params": {
    "white_balance": { "temperature": 5190, "tint": 3 },
    "exposure":      { "exposure": 0.55 },
    "tone":          { "contrast": -5, "highlights": -97, "shadows": 92, "whites": 48, "blacks": -52 },
    "color":         { "vibrance": 27 },
    "presence":      { "clarity": 13 }
  },
  "blobs": {},
  "log": [
    { "id": 1, "ts": "2025-05-04T10:11:52Z", "filter": "contrast", "param": "contrast", "from": 0, "to": -5, "gesture": "g1" },
    { "id": 2, "ts": "2025-05-04T10:11:58Z", "filter": "tone", "param": "highlights", "from": 0, "to": -97, "gesture": "g2" }
  ],
  "logCursor": 2
}
```

Rules
- Unknown `schema` or unknown filter ids → refuse to load, show inline error, keep current state.
- Missing parameters fall back to defaults; extra parameters are preserved on round-trip (forward compatibility).
- Loading sets `PresetName` and clears `Dirty`; changing any parameter sets `Dirty` and switches the label to `Custom`.
- `logCursor` restores the history position, so "load preset then undo" behaves like it did when saved.

---

## 11. Export page (route `export`)

Layout: two columns, 640 px form left, preview/summary right, both on `bg.panel`, page max width 1100 px centered.

| Field | Control | Notes |
|---|---|---|
| Codec | select: `JPEG`, `PNG`, `TIFF`, `WebP` | default `JPEG` |
| JPEG quality / WebP quality | slider 1–100, default 90 | hidden for PNG/TIFF |
| Chroma subsampling | select `4:4:4 / 4:2:2 / 4:2:0` | JPEG only, default 4:2:0 |
| Bit depth | select `8 bit / 16 bit` | PNG/TIFF only |
| Compression | select `None/Fast/Max` | PNG/TIFF only |
| Color space | select `sRGB / Display P3 / Adobe RGB` | |
| Resize | toggle + long-edge px | off by default |
| Output folder | path + `Choose…` | remembered per preset |
| Filename | pattern input with token hints `{name} {preset} {date} {counter}` | preview of the resolved name below |
| Metadata | toggle "keep EXIF" | default on |
| Actions | `Export` (primary pill), `Cancel` (only while running, becomes live) | |

- Right column: 320 px thumbnail of the current render, estimated file size (`~ 8.4 MB`), and a 3-row summary (dimensions, codec, destination).
- States: idle → validating (path writable, codec params sane) → exporting (3 px progress bar + `Cancel`) → done (`Open folder` + `Export again`) → error (inline `state.negative` message, retry).
- Cancel is a `context.CancelFunc` on the encode job, not a UI hide.
- Nothing on this page edits the image; `Back` (⌘E or `←`) returns to `develop` with state intact.

---

## 12. Migration map (existing buttons → new home)

| Current control | Destination |
|---|---|
| Open files / Open folder | Action bar `open` (folder = "open containing folder" in file menu) |
| Load calibration / Calibration details | `calibration` filter page + preferences |
| Load preset | Preset menu → *Load from file…* |
| Save edits | Preset menu → *Save preset as…* (§10) |
| Cancel job | Export page, live only while exporting |
| Undo / Redo | Action bar `undo`/`redo` + undo log |
| Copy edits / Paste edits | Dropped (single image, presets replace it) |
| Compare | Split view is always on; `bypass` icon = hold-to-compare |
| Crop | Tools `crop` → `geometry` filter |
| Embedded JPEG | View menu: source = `RAW` / `Embedded JPEG` (preferences) |
| Exact preview / Fast preview | Implicit (§8.2 rule 4); manual override in preferences |
| Fit / 100 % | Action bar `fit` / `1:1` + status bar zoom |
| Development preset ▾ | Preset pill (§6.8) |
| Apply to selection / Project folder / Use source folders | Dropped (no batch) |
| Export selection / Export all / Retry failed / Batch log | Export page (single image); batch export only if explicitly re-added later |
| Output folder / Filename suffix | Export page |
| Legacy RGB charts | Omit from the initial release. See phase 9. |
| Zoom / Horizontal pan sliders | Canvas zoom/pan gestures + status bar (§4.2) |
| "No photos" / "No items" empty lists | Empty state of the canvas (§6.2 / §14) |

---

## 13. Phases for Codex

Keep the redesign behind `ui.v2` through phase 6. Phases 0–8 cover the initial release.

### Phase 0 — GoYUI assessment

Review the pinned toolkit and sibling checkout. Map components to existing APIs, shared extensions or application code. Record compatibility checks and approval needs in the [plan](GoRAW-Studio-Redesign-Plan.md).

### Phase 1 — Shell & theme
- `internal/ui/theme`: dark tokens from §5, GoYUI colors, metrics and focus styling.
- `internal/app`: two routes (`develop`, `export`) with a `Router`, regions A, C, D and E with fixed metrics, responsive hide of the filter rail below 1180 px (rail collapses to a `▤` popover).
- Empty state on canvas: 1.5 px dashed border `line.hairline`, centered text "Open an image to start — ⌘O" + primary button.
- **Done when:** app opens in dark theme, GoYUI controls follow §5, regions match §4.1 to ±2 px, resize down to 1180 × 760 without overlap.

### Phase 2 — Canvas, split view, load
- Decode → `Base`, `ProxyDraft`, `ProxyView`, `Pristine`; fit/100 %/zoom/pan; split divider with clip rects; labels; status bar.
- **Done when:** a 24 MP ARW loads in ≤ 700 ms, divider drags at full frame rate, original half never changes, no flicker while resizing.

### Phase 3 — Render pipeline & buffers (§8)
- Worker with `gen` guard, cancel on supersede, double buffer, draft/full promotion, identity render (all defaults) is pixel-identical to `Pristine`.
- **Done when:** dragging any slider never shows a torn/blank frame and the default preview matches the pristine frame.

### Phase 4 — Filter rail & parameter widgets (§6.3, §6.5, §6.6, §7)
- Implement `slider`, `slider-graded`, `select`, `toggle`, `readout` first; `curve` and `tool` in the same phase for `curve`, `white_balance`, `geometry`.
- Ship filters in this order: `exposure`, `tone`, `color`, `presence`, `white_balance`, `hsl`, `sharpen`, `noise`, `effects`, `curve`, `geometry`, `calibration`.
- **Done when:** exactly one panel visible at all times; every parameter of every shipped filter changes the preview within one frame; double-click reset and `alt`-reset work; values format per catalog.

### Phase 5 — Undo log (§6.7, §9.2, §9.3)
- Gesture coalescing, revert/jump, truncation on new edit, 500 cap, keyboard ⌘Z/⇧⌘Z wired to the same code path as the log.
- **Done when:** 100 random slider gestures → undo 100× → preview matches the initial frame bit-for-bit; jumping to entry 3 of 50 renders once.

### Phase 6 — Presets (§10)
- Save/load with log, validation, recent list, dirty handling, `.gorawpreset` round-trip test with a fixture file.
- **Done when:** save → reset → load reproduces preview and log position exactly; a broken file never changes the current state.

### Phase 7 — Export page (§11)
- Form, validation, worker encode, progress/cancel, open-folder, error states.
- **Done when:** exporting the same render as JPEG q90 and PNG 16-bit produces correct files in the chosen folder; cancel stops within 200 ms.

### Phase 8 — Polish
- Keyboard map (§15), tooltips, focus traversal, hover/active/disabled states for every control, i18n extraction, reduced-motion (no animated transitions anyway), window state persistence, crash-safe unsaved-changes guard.

---

### Phase 9 — Future enhancements

Optional RGB histogram (region B). Phases 0–8 omit the chart, header, placeholder and computation. If implemented, place it above the rail and parameters in the right panel. Start collapsed and display only when selected. Keep history independent and preserve canvas dimensions.

- 140 px tall, `bg.raised`, radius 6 px, 12 px padding.
- Combined RGB histogram as three additive areas (R/G/B at 55 % alpha) plus a 1 px luminance outline; log scale toggle via right-click menu.
- Left/right clip triangles (6 px) light up `state.negative` when clipped pixels > 0.1 %.
- Bottom line: exposure metadata (`f/7.1 · 1/400 s · ISO 160 · 14 mm`), 10 px `text.muted`, ellipsized.
- While expanded, compute from the latest draft proxy on a worker after committed changes with a 100 ms debounce. Show a fixed-size empty grid while waiting. Stop work on collapse.
- **Done when** expanding shows the latest preview without rerunning filters, collapsing releases the chart space and no bins are computed while hidden.

---

## 14. Acceptance checklist (phases 0–8)

1. Dark surfaces only; use the GoYUI theme consistently (`grep` for hard-coded colors outside `theme` must be empty).
2. Exactly one filter panel open; the rail never shows two active items.
3. Split view: divider drag causes **zero** renders (assert on render counter).
4. No flicker: 1000 slider updates produce no frame where the canvas is blank, torn, or resized (record a frame-counter test).
5. Every parameter change appears in the log exactly once per gesture.
6. Undo/redo and log jumps are mutually consistent: log cursor always equals the number of applied entries.
7. Loading a preset restores parameters **and** log position; reloading shows the same preview (hash comparison).
8. Export page validates destination before enabling `Export`.
9. Empty, loading, error and cancelled states are implemented for: no image, decode failure, unwritable folder, interrupted export.
10. Keyboard-only operation possible for open → adjust → undo → export (no mouse trap).

---

## 15. Keyboard map

| Keys | Action |
|---|---|
| `⌘O` / `Ctrl+O` | Open image |
| `⌘S` | Save preset as… |
| `⌘Z` / `⇧⌘Z` | Undo / Redo |
| `⌘E` | Toggle develop ⇄ export |
| `⌘0` / `⌘1` | Fit / 100 % |
| `[` / `]` | Move split divider |
| `\` (hold) | Bypass all edits (compare) |
| `←` / `→` | Previous / next filter in rail |
| `↑` / `↓` | Move parameter focus, `±1` with `shift` |
| `Tab` / `⇧Tab` | Focus traversal through rail → params → log |
| `Esc` | Close popover / cancel export |

---

## 16. Risks & open questions

| # | Risk / question | Proposed handling |
|---|---|---|
| R1 | Pinned GoYUI lacks some appearance options | Check the candidate revision and request approval before direct GoGPU work |
| R2 | Slider lacks graded tracks and public gesture boundaries | Propose reusable GoYUI slider options before implementing §6.6 |
| R3 | 16-bit / float pipeline may not exist yet | Keep display pipeline 8-bit sRGB for v1, note `TODO(16bit)` in engine |
| R4 | Batch export silently disappears | Confirm with product owner whether a "batch" tab is needed later (§12) |
| R5 | Preset log semantics could confuse users | Show a one-line hint in the log header: "Preset includes history" |
| R6 | HSL needs 24 sliders — palette gets long | Group headers + collapse per band; keep 3 rows per band |
