# GoRAW Studio 2.0 implementation plan

Phase and section numbers refer to the [redesign concept](GoRAW-Studio-Redesign-Concept.md). See the [README](../README.md) for the current workflow and the [desktop documentation](../gui/doc.go) for rendering and history.

## Implementation constraints

- Keep the single-image desktop in GoRAW Studio using GoYUI. Preserve the existing CLI, processing APIs, Go build and VS Code F5 workflow.
- Obtain explicit approval before adding direct GoGPU usage, including native widgets that require it. Explain which capability GoYUI lacks.
- Obtain approval before substantial architectural or breaking changes. Do not create or modify tests without an explicit request.

## Filter implementation status

The [desktop rail](../gui/filters.go) exposes seven panels. The [processing registry](../filter/registry.go) also supports operations used by saved edits. The tables compare §7 with the [go-photofilters v0.0.1 catalog](https://github.com/archeopternix/go-photofilters/blob/v0.0.1/README.md#filters) pinned in [go.mod](../go.mod).

### Missing filters and processing operations

| Filter | Current support | Remaining work |
| --- | --- | --- |
| Clarity | Empty module | Implement clarity, texture and dehaze. |
| HSL | Empty module | Add hue, saturation and luminance adjustments for each of eight color bands. |
| Noise Reduction | Empty module | Add luminance, color and detail controls. |
| Tone | Exposure, contrast, shadows, highlights and Auto Tune | Add whites and blacks. Keep exposure in Tone. |
| Tone Curve | Gamma adjustment | Add a six-point curve and channel selector. Preserve existing gamma edits. |
| Effects | Film fade and optical vignette correction exist. The panel is absent from the rail. | Integrate the existing panel. Add grain and creative vignette amount and midpoint controls. |

### Existing desktop filters

| Panel | Processing to reuse |
| --- | --- |
| Crop and Rotation | Crop, rotate, flip and straighten |
| White Balance | White balance with temperature and tint |
| Color | Saturation, vibrance and color cast correction |
| Sharpen | Unsharp masking with automatic and manual settings |

## Remaining implementation

### Phase 4 — Filter processing and desktop controls

- Add missing image operations in go-photofilters first. Connect them through the filter modules, then expose their controls in the desktop rail. Effects integration can proceed with the existing corrections.
- Keep optical vignette correction independent of creative vignetting. Reuse black frame detection for scan processing and preserve Auto Levels for saved edits. Auto Tune already writes explicit Tone values.
- Finish graded slider tracks, interactive curve editing and white balance sampling.


## RAW development and calibration

Keep camera calibration in RAW import and development. Remove the standalone Calibration panel from the 2.0 filter backlog.

- go-rawdecode reads sensor data and metadata. [RawStudio](../internal/studio/processing.go) validates the capture profile and supplies the matrix profile and sensor levels to go-rawdevelop.
- Preserve [supported camera defaults](../internal/studio/lx.go), custom profiles via `-calibration` and [profile matching when reopening projects](../internal/studio/desktop_project.go). RGB inputs bypass RAW calibration.



## Deferred functionality

- Creative RGB primary adjustments remain separate from RAW camera calibration.
- TIFF, WebP, additional color profiles, subsampling, compression controls and filename templates remain in the §11 export backlog.
