# GoRAW Studio 2.0 implementation plan

Follow the [redesign concept](GoRAW-Studio-Redesign-Concept.md) for design, rendering, persistence and keyboard contracts. The remaining implementation work starts with **phase 4**. Phase numbers match the concept.

## Architecture

- Build the desktop UI in Go with GoYUI. Keep the existing Go build and VS Code F5 workflow.
- **Obtain explicit approval before adding direct GoGPU usage**, including native widget implementations that require it. Identify the missing capability and explain why the public GoYUI API is insufficient.
- Reuse the RAW decoder, filters, calibration and export engine in `internal/studio`. Preserve the CLI and existing processing APIs.
- The single-image editor is the only desktop. Follow §12 for moving or retiring batch controls in the new single-image workflow.
- Keep document state, parameter definitions, edit history, presets and export orchestration in GoRAW Studio. Use existing GoYUI APIs and implement all additional features, including reusable widgets, in GoRAW Studio.
- Obtain approval before substantial architectural or breaking changes. Do not create or modify tests without an explicit request.

## Already implemented

### Phase 0 — GoYUI baseline

The project pins the updated GoYUI in [go.mod](../go.mod). Launch with **GoRAW Studio (debug)** in VS Code or run `rawstudio.exe`.

### Phase 1 — Shell and dark theme

The [shell](../cmd/rawstudio/shell.go) uses [shared dark theme tokens](../internal/ui/theme/theme.go). Develop and Export are separate routes. The action bar, empty canvas, status bar and all 12 filter choices are present. Selecting a filter changes the active panel.

The Windows shell was checked at 1600 × 1000 and 1180 × 760. The 380 px sidebar contains a 76 px rail and a 304 px parameter panel. The empty history section expands to 160 px and collapses to 24 px without changing the canvas size. History entries and commands remain in phase 5. Export currently shows a preview and placeholder settings.

### Phase 2 — Loading and comparison

- Open one image from the command line, file picker or drag and drop. Reload and replacement prompt before discarding exposure edits. The patched Windows build also supports a close veto. The F5 build lacks that patch.
- JPEG, PNG and supported Panasonic RAW captures use the existing Studio processing path. RAW development requires matching calibration. An available embedded JPEG can provide a view-only fallback, verified with a Panasonic RW2 fixture.
- The [viewer](../cmd/rawstudio/shell_view.go) uses GoYUI’s `media.ImageViewport` for single and split views, divider dragging and recentering, synchronized zoom and pan. Divider movement changes clipping without scheduling a filter render. At 100%, the image has native dimensions but detail is limited to the display proxy.

### Phase 3 — Rendering and buffering

[DevelopBase](../internal/studio/processing.go) supplies developed sRGB pixels. [GoRAW’s preview code](../internal/preview/image.go) converts them to linear floating-point RGB and prepares the display proxies. The [render worker](../cmd/rawstudio/shell_render.go) keeps immutable original proxies and publishes completed output frames. It cancels superseded work and checks the generation before publishing through `App.Post`.

Exposure is the first live control. Drag updates coalesce over 16 ms with a 1024 px draft limit. Release or 120 ms of inactivity requests a 2560 px view. The current frame stays visible during rendering. GoRAW replaces the viewport region on frame swaps to prevent stale textures at unchanged bounds.

**Earlier exposure-only Windows verification** used a synthetic 3600 × 2400 PNG. The timing run measured 51.5 draft publications per second and 19 ms from release to full-quality publication. A separate 1,000-update run found no blank or inconsistent sampled pixels. Sampled original pixels remained unchanged and reset restored the checked image regions. These measurements cover UI publication and sampled output, not physical display frame rate or every pixel.

## Outstanding verification from phases 1–3

- The decoder does not support Sony ARW. The §8 target of 700 ms to first fit frame for a 24 MP ARW remains unverified. A supported RAW benchmark would need a separate reference capture and matching calibration.
- Check continuous resize for flicker, divider responsiveness and full-frame identity at default settings. Verify the §8 interaction targets on the reference hardware.

## Remaining implementation

Use the concept’s detailed acceptance checks. Record unmet checks, missing fixtures and approvals before advancing to the next phase.

### Phase 4 — Remaining filter controls

The [filter registry](../filter/registry.go) supplies parameter defaults, validation and processing. The [desktop registry](../cmd/rawstudio/filters.go) connects the sidebar to individual panels. Geometry supports interactive cropping, black border detection, rotation and Autoscale. Side-by-side comparison shares pan and zoom and fits each image independently.

Remaining work includes graded tracks, curves, white balance sampling and the unfinished Clarity, HSL, Noise Reduction and Calibration panels. Recheck preview timing with combined filters.

**Acceptance** — Exactly one filter panel is active. Each parameter updates the preview within the specified frame budget. Verify formatting, double-click reset and Alt-reset.

### Phase 5 — Collapsible undo history

Populate the existing history section with a count, selectable entries and a highlighted cursor. Coalesce each gesture into one entry. Share commands between the history list, action bar and shortcuts. Support direct jumps, truncate redo entries after a new edit and cap history at 500 entries.

**Acceptance** — Undoing 100 gestures restores the initial frame pixel for pixel. Jumping to entry 3 of 50 renders once. Collapsing and reopening preserves the cursor and selection.

### Phase 6 — Presets

Implement validated `.gorawpreset` persistence, parameter and history restoration, recent presets and dirty-state handling per §10.

**Acceptance** — Save, reset and reload restore the preview and history position exactly. Invalid files leave the current document unchanged.

### Phase 7 — Export

Complete the existing Export route with destination validation, JPEG and 16-bit PNG options, background encoding, progress, cancellation, error handling and an open-folder action.

**Acceptance** — Verify JPEG quality 90 and 16-bit PNG output in the chosen directory. Invalid destinations disable export. Cancellation stops work within 200 ms.

### Phase 8 — Polish and final verification

Complete the §15 keyboard map, focus traversal, tooltips, control states, English string extraction, reduced motion, window and panel state persistence, and unsaved-changes protection for all edit types. Resolve the solid rail selection fill and comparison labels above the image against §6. Update the README for the implemented workflow.

**Acceptance** — Complete the §14 checklist, including keyboard-only open, adjust, undo and export. Verify empty, loading, failure and cancellation states. Recheck F5 startup, the Windows build and existing CLI behavior.
