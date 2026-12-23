# GoRAW Studio 2.0 implementation plan

This backlog tracks outstanding work and verification. Phase numbers refer to the [redesign concept](GoRAW-Studio-Redesign-Concept.md). The [README](../README.md) describes the current workflow and the [desktop documentation](../cmd/rawstudio/doc.go) describes rendering and history.

## Implementation constraints

- Keep the single-image desktop in GoRAW Studio using GoYUI. Preserve the existing CLI, processing APIs, Go build and VS Code F5 workflow.
- Obtain explicit approval before adding direct GoGPU usage, including native widgets that require it. Explain which capability GoYUI lacks.
- Obtain approval before substantial architectural or breaking changes. Do not create or modify tests without an explicit request.

## Remaining implementation

### Phase 4 — Filter controls

- Finish remaining graded tracks, curve editing and white balance sampling.
- Verify formatting, double-click reset, Alt-reset and the interaction budget with combined filters.

### Phase 6 — Presets

- Implement validated `.gorawpreset` persistence, recent presets and dirty-state handling per §10. Preserve applied edit order, earlier edits and the selected history position.
- Verify save, reset and reload restore the same preview and history position. Reject invalid files without changing the open document.

### Phase 8 — Polish and final verification

- Complete the remaining §15 shortcuts, focus traversal, tooltips, control states, English string extraction, reduced motion and window and panel state persistence.
- Review rail selection fill and comparison labels against §6. Check unsaved-change protection across edit types and routes.
- Finish the §14 checklist, including keyboard-only open, adjust, undo and export. Recheck F5 startup, the patched Windows build and CLI compatibility.

## Outstanding verification

- **Phases 1–3** — Check continuous resize, divider responsiveness, flicker and default-frame identity on reference hardware. Measure §8 latency. The Sony ARW target requires decoder support or a separately documented supported RAW fixture with calibration.
- **Phase 5** — Verify 100 Apply operations followed by 100 undos restore the original pixels. Jump from step 50 to 3 with one publication. Check branch truncation, rollover at 500, collapse and reopen, geometry restoration and export after undo.
- **Phase 7** — Exercise the desktop folder picker, invalid destinations, JPEG quality 90, 16-bit PNG, retry and Open folder. Measure cancellation through actual worker completion against the 200 ms target during development, filtering, resizing and encoding. Check cleanup of incomplete images and metadata.

## Phase v2.0 — Advanced Filters

- Complete the Clarity, HSL, Noise Reduction and Calibration panels.
- Reintroduce Sharpening and Effects in the desktop sidebar after reviewing their controls and preview performance.
- Verify Apply, Reset, history, project restoration and full-resolution export across all six panels. Maintain compatibility with the existing processing operations and RAW calibration workflow.

## Deferred export options

TIFF, WebP, additional color profiles, subsampling, compression controls and filename templates remain in the §11 concept backlog.
