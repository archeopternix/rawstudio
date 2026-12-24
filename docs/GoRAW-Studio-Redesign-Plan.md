# GoRAW Studio 2.0 implementation plan

Phase and section numbers refer to the [redesign concept](GoRAW-Studio-Redesign-Concept.md). See the [README](../README.md) for the current workflow and the [desktop documentation](../gui/doc.go) for rendering and history.

## Implementation constraints

- Keep the single-image desktop in GoRAW Studio using GoYUI. Preserve the existing CLI, processing APIs, Go build and VS Code F5 workflow.
- Obtain explicit approval before adding direct GoGPU usage, including native widgets that require it. Explain which capability GoYUI lacks.
- Obtain approval before substantial architectural or breaking changes. Do not create or modify tests without an explicit request.

## First priority — standalone build

The local Go workspace uses the sibling go-photofilters checkout. With `GOWORK=off`, [go.mod](../go.mod) selects v0.0.1 and the build fails in [filter/api](../filter/api/logic.go). That version lacks `HSL`, `ToneCurve`, `NoiseReduction` and `CreativeVignette`.

1. Identify a published go-photofilters revision containing the APIs used by the desktop and CLI. If necessary, coordinate an upstream release first.
2. Pin that revision in go.mod and update go.sum. Keep local checkout paths out of go.mod.
3. Run `go vet ./...` and `go build ./...` both in the workspace and with `GOWORK=off`. Both configurations must pass before release.

## Phase 4 — Filter processing and desktop controls

The [desktop rail](../gui/filters.go) exposes eleven panels. The [registry](../filter/registry.go) also handles operations used by saved edits. This inventory describes the workspace implementation. Verify behavior separately against §7.

| Panels | Implemented capabilities to preserve |
| --- | --- |
| Crop, Rotation | Crop, rotate, flip and straighten |
| White Balance | Temperature, tint, presets, Auto and [neutral-point sampling](../gui/color_analysis.go) |
| Tone | Exposure, contrast, shadows, highlights, whites, blacks and Auto Tune |
| Tone Curve | [Six selectable points](../filter/tonecurve/gui/panel.go), output slider, RGB and individual channels, legacy gamma |
| Color | Saturation, vibrance and color cast correction |
| Clarity | Clarity, texture and dehaze |
| HSL | Hue, saturation and luminance across eight bands |
| Noise Reduction | Luminance, color and detail |
| Effects | Film fade, optical vignette correction, creative vignette and grain |
| Sharpen | Automatic and manual unsharp masking and presets |

### Remaining checks

- Confirm that opening or resetting a neutral panel leaves the image unchanged. Apply each adjustment and compare the preview with full-resolution export at matching scale.
- Reopen older edits with gamma, Auto Levels and black frame detection. Verify that Auto Tune replays explicit Tone values and that optical correction and creative vignetting can be enabled independently.

## Remaining desktop milestones

Use the [desktop workflow](../gui/doc.go) as the compatibility baseline. These are acceptance checks and outstanding decisions, not claims that the checks have passed.

| Phase | Next action and acceptance criteria |
| --- | --- |
| 5 · History | Reconcile §9’s per-gesture log with the current Apply workflow before changing it. Verify one entry per Apply, undo/redo, jumping and branching. Reopen editable metadata and confirm the same cursor and preview. |

## RAW development and calibration

Keep camera calibration in RAW import and development. Remove the standalone Calibration panel from the 2.0 filter backlog.

- go-rawdecode reads sensor data and metadata. [RawStudio](../internal/studio/processing.go) validates the capture profile and supplies the matrix profile and sensor levels to go-rawdevelop.
- Preserve [supported camera defaults](../internal/studio/lx.go), custom profiles via `-calibration` and [profile matching when reopening projects](../internal/studio/desktop_project.go). RGB inputs bypass RAW calibration.

## Deferred functionality

- Creative RGB primary adjustments remain separate from RAW camera calibration.
- TIFF, WebP, additional color profiles, subsampling, compression controls and filename templates remain in the §11 export backlog.
