# Open requirements

These are pending decisions and verification tasks. See the [README](../README.md)
for current behavior and the [redesign concept](GoRAW-Studio-Redesign-Concept.md)
for the numbered desktop requirements.

## Standalone release

- Publish or identify a go-photofilters revision with all APIs used by Studio.
  Replace the sibling checkout directive in go.mod with a released dependency
  and update go.sum. Disabling the workspace alone still honors the replacement.
- Run vet and build for all packages with and without the workspace, then
  build with CGO disabled. Check the CLI and VS Code F5 workflow.
- Preserve the single-image GoYUI desktop and existing processing APIs.
  Obtain approval for breaking or substantial architecture changes and for
  direct GoGPU use, documenting any missing GoYUI capability.

## Desktop compatibility

- Check §7 controls for unchanged output on opening and resetting neutral
  panels. Compare preview and full-resolution export at matching scale.
  Check independent optical and creative vignetting, explicit Auto Tune
  values and older gamma, Auto Levels and black-frame edits.
- Resolve §9's per-gesture history proposal against one step per Apply.
  Verify undo, redo, jumps and branching. Reopen saved edits and compare
  the applied position, preview, sky selection and calibration match.
  Decide whether to retain redo history across sessions.
- Keep creative RGB primary adjustments separate from RAW calibration.
  Deferred §11 export work covers TIFF, WebP, additional profiles,
  subsampling, compression controls and filename templates.

## Sky mask decisions

- Decide whether to extract a reusable standard-library sky package from
  [studio](../internal/studio/doc.go), where color conversion belongs and
  whether to support multiple sample rectangles, points or distinct classes.
- Compare the current luminance and chromaticity detector with weighted
  CIELAB on real slides. Evaluate starting L*, a*, b* weights of 0.6, 0.3,
  1.0, noise multiplier 2 and MAD scale 1.4826. Assess a logarithmic
  tolerance control, sampling radius and reduced-resolution analysis.
- Decide on user-drawn exclusions and a separate option for connected
  growth across a visible horizon. Exclusions must stay clear after
  refinement. Verify the hard boundary when crossing is disabled.
- Compare small-hole closing and distance or guided feathering at branches
  and roofs. Check gradients, sunsets, haze, foliage and similar foregrounds.
- Evaluate component counts and warnings for coverage below 3% or above
  60%, more than 20% of selected sky below a crossed horizon, and empty
  or disconnected results. Treat empty selections as warnings.
- Verify repeatability, flat/noisy sample warnings, input bounds, source
  immutability, invalid settings and cancellation without partial output.

## Restoration and blending verification

The [restoration guide](../filter/restoration/README.md) distinguishes
Studio's processing from operations supplied by go-photofilters. Check the
library contracts against the release selected above.

- Verify manual identity and zero strength, independent output ownership,
  nonzero bounds, alpha and hidden RGB. Reject invalid configurations and
  regions. Check cancellation, deterministic diagnostics and manual replay.
- Compare disabled local stages with global output. Inspect real scans and
  gradients for chroma noise, lost luminance detail, LAB gamut or lightness
  shifts, halos and CLAHE seams. Measure runtime and peak memory.
- Check global-only and zero-opacity blends, normalized overlap, rejection
  of geometry and mismatched masks, guided edges and tiled versus full-frame
  output within quantization. Record peak memory.
- Verify semantic fallback without regions, class caps with a small reliable
  neutral object against a large sky, protection of warm lighting, skin and
  clipped channels, and deterministic replay of the reported manual plan.
  Keep region inference and network or UI dependencies outside the core.
