# Codex Implementation Concept — Adaptive Restoration, Masked Blend, Semantic Restoration

**Version:** 1.0 | **Repository:** `github.com/archeopternix/go-photofilters` | **Package:** `filters` | **Go:** 1.24 minimum (verify `go.mod`)
**Baseline:** `main` as inspected for this concept (the spec's earlier commit `b8e41b9` is outdated; see §1.2)
**Parts:** 1 Restoration Phase A · 2 Restoration Phase B · 3 MaskedBlend · 4 SemanticRestoration
**Mode:** implement in order 1 → 4. No new automated test suite. Existing tests stay green.

---

## 0. How Codex must use this document

- Implement only the part being worked on. Do not start the next part without finishing the acceptance gates of the current one.
- Do not modify existing exported APIs or the behavior of existing filters. Part 1 composes existing public `Apply` methods; it does not extract shared math (§1.4).
- Verify every existing signature listed here against the working tree before writing code. If a signature differs, the working tree wins; record the difference in the final report.
- Do not add a dependency. Use only the standard library and the Gonum/GIFT packages already in `go.mod`.
- Do not write placeholder or stub filters. A part is either complete or not merged.
- Validation (all parts): `gofmt -w <changed files>`, `go build ./...`, `CGO_ENABLED=0 go build ./...`, `go vet ./...`, `go test ./...` (existing tests only). Report actual outcomes.

---

## 1. Repository baseline (verified on `main`)

### 1.1 Facts that affect the design

| Fact | Source | Consequence |
|---|---|---|
| Root `AGENTS.md` returns 404 | `raw.githubusercontent.com/.../main/AGENTS.md` | No extra repo rules; follow this concept and the existing code style |
| `Mode`: `Manual = 0`, `Auto = 1` | `filter.go` | Zero-value configs are **Manual**. Always set `Mode` explicitly |
| `Protection`: `ProtectGamut = 0`, `ClipGamut = 1` | `filter.go` | Zero value is gamut-protected |
| `Result{Image *image.NRGBA64, Diagnostics}`; `Diagnostics{Filter, Applied, Confidence *float64, Warnings, Crop, AngleDegrees}` | `filter.go` | Unchanged contract |
| Helpers: `configValue`, `field`, `inRange`, `clamp`, `unit`, `validateFinite`, `validateMode`, `validateProtection`, `bounds`, `regionWithin`, `finish`, `skip`, `copyRegion`, `mapPixels`, `tone`, `stretched`, `endpoints`, `weakEstimate`, `softRamp` | `filter.go`, `tone.go`, `color.go` | Reuse; do not duplicate |
| `sampleImage(ctx, src, region, edge)`, `sampledLuminance`, `quantile`, `median`, `Analyze` | `analysis.go` | Reuse for all statistics |
| `rgb` methods: `luminance`, `high`, `low`, `withGains`, `withLuminance`, `adjustChroma`; `linear`, `straightAt`, `encoded`, `encodedExact` | `color.go` | Reuse |
| `LinearSRGBToSRGB(ctx, src) (*image.NRGBA64, error)` | `color.go` | Use for linear input only |
| Public estimators: `EstimateTone`, `EstimateNeutral(ctx, src, NeutralForBalance|NeutralForCast)`, `EstimateWhiteBalance`, `WhiteBalanceGains`, `EstimateColorCast`, `NeutralKelvin` | `estimates.go` | **Reuse** for neutral and cast evidence instead of inventing new neutral detection |
| `NewPipeline(...Filter)`, `Pipeline.Apply → PipelineResult{Image, Steps}` | `pipeline.go` | Unchanged. `Restoration` must satisfy `Filter` with no pipeline change |
| `DetectBlackFrame`, `DetectScanFrame`, `ScanCrop`, `Crop`, `Rotate`, `Flip`, `Straighten`, `FittedRotation` | README; `frame.go`, `scan.go`, `geometry.go`, `fitted_rotation.go` (not re-read) | Geometry is out of scope for restoration; read these files before wiring any frame-related path |
| `Sharpen` exists; `sharpen.go` | README | Not part of restoration |
| Existing tests: `copy_region_test.go`, `encode_test.go`, `estimates_test.go`, `rotation_encode_test.go`, `srgb_test.go`; benchmark `profile_bench_test.go` | repo listing | Keep passing. Do not add a new suite |
| `docs/gophotofilters_concept_v1.0.md` exists; README links it | README | Update README, not this file. Keep docs consistent with README |

### 1.2 Divergence from the earlier restoration spec

The earlier spec assumed a baseline without `estimates.go`. On `main`:

- `EstimateNeutral` and `EstimateColorCast` already implement neutral and cast evidence. Restoration **reuses them** as candidate evidence sources instead of re-deriving neutral detection.
- `EstimateTone` already returns continuous exposure, contrast, shadow and highlight estimates from opaque sRGB pixels. Restoration uses it as a cross-check for tone recovery, not as its only estimator.
- Mode and Protection zero values are Manual and ProtectGamut, as above.

### 1.3 Filter signatures to reuse (verified)

```go
// whitebalance.go
type WhiteBalanceConfig struct { Mode Mode; Gains [3]float64; Blend, MaxGain, MinConfidence float64; Protection Protection }
// Manual: Gains in [.25,4]; Blend in [0,1]. MinConfidence is validated only in Auto.
// Auto: MaxGain in [1,4]; MinConfidence in [0,1].

// colorcast.go
type ColorCastConfig struct { Mode Mode; Gains, Offsets [3]float64; Blend, MaxGain, MinConfidence float64; Protection Protection }
// Manual: target = v*gain + offset (no tonal weighting), then blend, then adjustChroma when ProtectGamut.
// Offsets in [-.25,.25].

// filmfade.go
type FilmFadeConfig struct { Mode Mode; Black, White [3]float64; LowQuantile, HighQuantile, Blend, MaxGain, MinConfidence float64; Protection Protection }
// Manual: endpoints per channel via endpoints(black, white); MaxGain is NOT enforced in Manual.
// Restoration must bound the slope itself (see §2.6).

// tone.go
type AutoLevelsConfig struct { Mode Mode; BlackQuantile, WhiteQuantile, Blend, MinSpan float64; Black, White float64; Protection Protection }
type ExposureConfig struct { Mode Mode; EV, TargetMidtone, MaxAutoEV, MinConfidence float64; Protection Protection }
type GammaConfig struct { Gamma float64; Protection Protection }          // no Mode field
type ContrastConfig struct { Mode Mode; Amount, Pivot, MinConfidence float64; Protection Protection }
type ShadowsConfig struct { Mode Mode; Amount, Threshold, MaxAutoAmount, MinConfidence float64; Protection Protection }
type HighlightsConfig struct { Mode Mode; Amount, Threshold, MaxAutoAmount, MinConfidence float64; Protection Protection }

// saturation.go
type SaturationConfig struct { Amount float64; Protection Protection }   // [-1,1]
type VibranceConfig struct { Amount float64; Protection Protection }     // [-1,1], weighted toward low-saturation pixels
```

Constructors follow one convention: `NewX(values ...XConfig) (X, error)`, `DefaultXConfig() XConfig`, `(X).Config() XConfig`, `(X).Apply`. Keep this convention in all new code.

### 1.4 Extraction decision (binding)

**Phase A and Phase B do not refactor existing filter files.** They compose existing public filters through `Apply`. The cost is one full-resolution intermediate per stage. This is accepted for now and measured (§4.6). Extracting shared point functions is a later, separately approved step.

---

## 2. Part 1 — Restoration Phase A (global filter)

### 2.1 Purpose

A single `Restoration` filter that estimates or applies a bounded plan of existing corrections (white balance, film fade, residual cast, levels, exposure, gamma, shadows, highlights, vibrance), with a confidence report and a replayable manual plan.

### 2.2 Public API (new symbols only)

```go
type RestorationPreset uint8
const (
    RestorationNatural RestorationPreset = iota // default
    RestorationConservative
    RestorationStrong
)

type RestorationConfig struct {
    Mode           Mode
    Preset         RestorationPreset
    Strength       float64          // [0,1], default 1
    MinConfidence  float64          // [0,1], default .65
    MaxColorGain   float64          // [1,4], default 2
    MaxExposureEV  float64          // [0,5], default 2
    MaxSampleEdge  int              // [1,1024], default 512 (defaultSampleEdge = 512)
    AnalysisRegion image.Rectangle  // empty = full image; nonempty must intersect bounds
    ExcludeFrame   bool             // default true; uses DetectBlackFrame only when confident
    Protection     Protection       // default ProtectGamut
    Manual         RestorationParameters
}

type RestorationParameters struct {
    WhiteBalance WhiteBalanceConfig
    FilmFade     FilmFadeConfig
    ColorCast    ColorCastConfig
    Levels       AutoLevelsConfig
    Exposure     ExposureConfig
    Gamma        GammaConfig
    Shadows      ShadowsConfig
    Highlights   HighlightsConfig
    Vibrance     VibranceConfig
}

type RestorationReport struct {
    Parameters      RestorationParameters
    Region          image.Rectangle
    Confidence      float64 // heuristic aggregate
    ColorConfidence float64
    ToneConfidence  float64
    Before, After   Analysis // sampled; After = preview measurement
    Warnings        []string
}

type Restoration struct{ config RestorationConfig }

func DefaultRestorationConfig() RestorationConfig
func DefaultRestorationParameters() RestorationParameters
func NewRestoration(values ...RestorationConfig) (Restoration, error)
func (f Restoration) Config() RestorationConfig
func (f Restoration) Estimate(ctx context.Context, src image.Image) (RestorationReport, error)
func (f Restoration) Apply(ctx context.Context, src image.Image) (Result, error)

var _ Filter = Restoration{}
```

Rules:
- Zero args = defaults; one = complete config; more = error (`configValue`).
- `Estimate` is a method on the concrete type only, not on `Filter`.
- No mutable last-result state. `Config()` returns the input configuration, not estimated values.

### 2.3 Identity plan (`DefaultRestorationParameters`)

Built from existing `Default…Config()` constructors, with explicit Manual modes and identity values:

| Stage | Mode | Identity values |
|---|---|---|
| WhiteBalance | Manual | Gains `{1,1,1}`, Blend 1 |
| FilmFade | Manual | Black `{0,0,0}`, White `{1,1,1}`, Blend 1 |
| ColorCast | Manual | Gains `{1,1,1}`, Offsets `{0,0,0}`, Blend 1 |
| Levels | Manual | Black 0, White 1, Blend 1 |
| Exposure | Manual | EV 0 |
| Gamma | — | Gamma 1 |
| Shadows | Manual | Amount 0, Threshold from `DefaultShadowsConfig()` |
| Highlights | Manual | Amount 0, Threshold from `DefaultHighlightsConfig()` |
| Vibrance | — | Amount 0 |

Propagate top-level `Protection` into every stage in both modes.

### 2.4 Semantics

- **Manual:** evaluate the configured plan. No estimation, no alternative candidates. `Diagnostics.Confidence = nil`. Report confidence fields are 0 and documented as "not assessed".
- **Auto:** estimate a plan, gate each stage separately, and return the plan plus a report.
- **Strength:** final linear-light interpolation between source and full plan output: `out = src + Strength·(planned − src)`. It is not a multiplier on each stage. Report parameters are unscaled; replay needs the same Strength and Protection.
- **Strength = 0:** return an owned exact copy without estimation.
- **Geometry:** never changed. Bounds preserved. `Diagnostics.Crop = nil`, `AngleDegrees = nil`.
- **Applied:** true only if at least one quantized output pixel differs from source.
- **Diagnostics.Filter** = `"Restoration"`.

### 2.5 Presets and effective limits

| Setting | Conservative | Natural (default) | Strong |
|---|---:|---:|---:|
| Color gain cap (preset) | 1.4 | 2.0 | 3.0 |
| Positive EV cap (preset) | 1.0 | 2.0 | 3.0 |
| Color blend upper bound | .50 | .80 | 1.0 |
| Tone gamma upper bound | 1.20 | 1.35 | 1.60 |
| Vibrance maximum | .08 | .15 | .25 |
| Evidence floor | .75 | .65 | .65 |

- Effective color cap = `min(MaxColorGain, preset cap)`. Effective EV cap = `min(MaxExposureEV, preset cap)`.
- Effective confidence threshold = `max(MinConfidence, preset evidence floor)`.
- Strong never disables ambiguity, clipping or noise guards.
- Manual mode bypasses auto presets and caps, but still obeys top-level Strength, Protection and the nested constructors' ranges.

### 2.6 Estimation pipeline (Auto)

1. **Validate** config. Reject invalid enums, non-finite values, invalid manual nested configs (validate even inactive ones), and nonzero `AnalysisRegion` that does not intersect bounds (`regionWithin`).
2. **Region:** if `AnalysisRegion` is set, use it. Else if `ExcludeFrame`, call `DetectBlackFrame`; use its interior only when its confidence passes; otherwise full bounds plus a warning. Frame detection never crops.
3. **Sample:** `sampleImage(ctx, src, region, MaxSampleEdge)` once. Reuse for all metrics. Do not sample again per candidate.
4. **Evidence:**
   - `EstimateNeutral(ctx, preview, NeutralForBalance)` → gain candidate.
   - `EstimateNeutral(ctx, preview, NeutralForCast)` → offset candidate.
   - `EstimateTone(ctx, preview)` → tone cross-check.
   - Per-channel quantiles from the same sample (.005, .01, .05, .5, .95, .99, .995).
5. **Candidate white balance:** identity, neutral-derived gains (via `WhiteBalanceGains` / `EstimateWhiteBalance` as needed), robust gray world (trimmed mean), and a warm-cluster hypothesis only when evidence gates pass. Every gain vector is clamped to `[1/cap, cap]` and blended toward identity. Never boost a channel with no usable signal.
6. **Film fade:** only with credible per-channel endpoints. Require minimum span .04 and consistent evidence. **Bound the slope yourself** in Manual form: `blend ≤ (cap−1)/(slope−1)` where `slope = (max(white,.985) − min(black,.015)) / (white − black)`. Account for `stretched` and `ClipGamut` behavior.
7. **Residual cast:** Manual `ColorCast` with gains fixed at 1 and offsets from `EstimateColorCast` on credible neutral samples. Offset cap .025 linear. Skip if shadow or highlight safety fails.
8. **Tone:** levels endpoints from robust luminance quantiles (Manual `AutoLevels`, slope limited by Blend). Exposure EV = `clamp(log2(target/median), 0, effectiveEVCap)` with target interval .12–.22; sample fractions 0, .5, 1 of the proposed EV. No automatic darkening. Gamma 1–upper bound only when highlights are already bright. Shadows and highlights only as small residual adjustments. Use one primary tone correction, not EV + gamma + levels at full strength.
9. **Vibrance:** 0 to preset max, applied last. Skip on monochrome-like or low-confidence color.
10. **Search:** deterministic coordinate passes over candidates, at most 48 preview renders per Estimate (including baselines). Stop when improvement < .005 or after two passes. Tie-break: simpler plan, smaller magnitude, fixed order. Prefer no change when improvement over identity < .03.
11. **Render:** apply the selected plan to the full-resolution source in stage order (WB → film fade → cast → levels → exposure → gamma → shadows → highlights → vibrance), each stage through its existing `Apply`. Then the Strength blend. Then gamut protection through existing config fields.
12. **Report:** `Before` from the sample, `After` from the preview measurement after blend. Same region and sample definition for both.

### 2.7 Safety gates (fixed)

Reject a candidate if any holds:
- newly clipped samples above 0.5 percentage points,
- edge contrast loss above 15% on supported edges,
- chroma noise amplification above 2× (no denoise in Phase A),
- inversion of tonal ordering.

Severe underexposure may receive tone-only improvement despite low color confidence. Never weaken gates to force a visible change.

### 2.8 Confidence and warnings

- `ColorConfidence`, `ToneConfidence` computed from support, diversity, estimator agreement, signal quality and candidate improvement. Heuristic, not probabilistic.
- `Confidence` = minimum of active stage confidences; 0 if no evidence.
- Warnings in stable order, one per condition, never per pixel. Include: low color confidence, insufficient signal, clipped channels, frame ambiguity, rejected candidates, bounded slope, lost detail that cannot be recovered.
- Auto ambiguous photo: return owned identity or conservative partial correction, never an error.

### 2.9 Implementation files

```text
restoration.go           types, defaults, constructor, Config, Apply, Estimate
restoration_analysis.go  sampled evidence, candidate estimators, confidence
restoration_optimize.go  bounded coordinate search, scoring, plan rendering
```

No changes to existing files in Part 1.

### 2.10 Acceptance gates (Part 1)

Build and vet pass. Then verify by reading code and by running the packages' own examples (no new test files). Checklist:

- Identity manual plan: output equals source within NRGBA64 quantization; `Applied=false`; independent ownership.
- Strength 0: exact copy, no estimation call (verify by code path).
- Nonzero bounds and alpha preserved; hidden RGB of fully transparent pixels retained where representable.
- Invalid enum, NaN/Inf, invalid nested config, non-intersecting region → clear error, no output.
- Cancellation during estimation and rendering → context error, zero Result.
- Same input and config → identical output and diagnostics (determinism).
- Manual replay of an estimated plan with same Strength and Protection → same output.
- `Restoration` compiles as `Filter` and works in `NewPipeline` unchanged.
- Auto dark, warm, low-key and monochrome-like inputs: conservative or no-op with warnings; no invented color.

---

## 3. Part 2 — Restoration Phase B (optional local stages)

Start only after Part 1 gates pass and a quality review is recorded. All Phase B stages are **off by default**.

### 3.1 Scope

- `ChromaDenoise` (edge-guided chroma smoothing).
- Optional luminance-only CLAHE.
- Residual LAB correction with tonal weighting.

### 3.2 Config additions (only for implemented stages)

Add to `RestorationParameters` as validated optional blocks, with identity defaults:

```go
type ChromaDenoiseConfig struct { Mode Mode; Amount float64; Radius int; RangeSigma float64 } // Amount [0,1], Radius [1,5], RangeSigma > 0
type CLAHEConfig struct { Mode Mode; Blend float64; ClipLimit float64; TilesX, TilesY int }   // Blend [0,.25] initial, ClipLimit ≥ 1
type ResidualLABConfig struct { Mode Mode; MaxA, MaxB float64; Blend float64 }                // MaxA ≤ 8, MaxB ≤ 12 initial
```

Add the corresponding fields to `RestorationParameters`. Do not expose a standalone public filter unless a concrete second use case exists.

### 3.3 Order (fixed)

WB → film fade → residual cast/LAB → **chroma denoise** → exposure/shadows → highlights/tone → CLAHE → vibrance → Strength blend → gamut.

### 3.4 Algorithms

- **Chroma denoise:** operate on opponent chroma (RGB minus Y, or LAB a*/b*), luminance as edge guide. Joint bilateral window radius 2 (≤ 5 configurable), Gaussian spatial weights, range weights from luminance difference and a robust noise estimate. Alpha-weighted neighbors, renormalized; preserve source if no support. Keep luminance; blend only chroma. Bounded row window, no per-pixel allocation.
- **CLAHE:** luminance only. 8×8 tiles, 256 bins, clip limit as multiple of mean bin count (start 2), deterministic redistribution, CDF per tile, bilinear interpolation between tile maps at pixel centers. Identity for sparse or constant tiles. Blend .10–.25. Restore hue with `withLuminance`. Disable for noisy or already high-contrast images.
- **Residual LAB:** linear sRGB → XYZ (D65) → CIELAB with reference white `(0.95047, 1, 1.08883)`, standard sRGB matrices, CIE piecewise transform (δ = 6/29). Estimate a*/b* offsets per tonal band from credible neutral clusters; interpolate by L*; reduce near black and white. Preserve L*. Out-of-gamut: reduce chroma at constant L* and hue by bounded binary search before encode. Disable if no credible evidence.

### 3.5 Noise estimate

Measure on near-flat native-resolution patches: median absolute high-pass residual with edge rejection. Do not infer grain from downsampled previews. Treat weak blue signal as uncertain, not as permission for arbitrary blue gain.

### 3.6 Acceptance gates (Part 2)

- Denoise reduces chroma speckle without removing luminance grain or fine luminance detail (check on a patch with known noise).
- No seams, halos or tile-boundary artifacts in CLAHE (visual review of a generated gradient plus a real scan).
- LAB stage preserves L* in chroma-only mode; no out-of-gamut output.
- Each Phase B stage off → output identical to Part 1.
- Manual replay deterministic.
- Memory and runtime measured and reported.

---

## 4. Part 3 — MaskedBlend (generic compositor)

### 4.1 Purpose

A reusable `Filter` that combines a global filter and masked layer filters into one output. It works with any allowlisted color or tone filter, not only restoration.

### 4.2 Public API

```go
type MaskedLayer struct {
    Name       string
    Mask       *image.Gray16 // bounds must equal the source bounds; 0 = off, 65535 = full
    Filter     Filter
    Confidence float64       // [0,1]; gates the layer (MinConfidence) and feeds estimation, does NOT scale weight
    Opacity    float64       // [0,1]; maximum share of this layer in the output pixel
}

type FeatherMethod uint8
const (
    FeatherNone FeatherMethod = iota
    FeatherGaussian
    FeatherDistance
    FeatherGuided
)

type FeatherConfig struct {
    Method        FeatherMethod
    WidthFraction float64 // transition width, fraction of shorter image side; default .35 (see open question)
    Radius        int     // guided filter radius [1,64], default 8
    Epsilon       float64 // guided regularization (0,1], default 1e-3
    ErodePixels   int     // analysis-only erosion [0,32]
    ClosePixels   int     // closing radius [0,16]
}

type MaskedBlendConfig struct {
    Global        Filter
    Layers        []MaskedLayer
    Feather       FeatherConfig
    Protection    Protection
    MinConfidence float64 // default .5; layers below are skipped with a warning
}

type MaskedBlend struct{ config MaskedBlendConfig }

func NewMaskedBlend(values ...MaskedBlendConfig) (MaskedBlend, error) // Global required
func (f MaskedBlend) Config() MaskedBlendConfig
func (f MaskedBlend) Apply(ctx context.Context, src image.Image) (Result, error)

var _ Filter = MaskedBlend{}
```

Constructor: zero args invalid (Global required); one = complete config; more = error. Copy `Layers` and masks at construction and on `Config()` return.

### 4.3 Formula (per pixel, linear RGB)

```text
w_i = clamp(M_i · Opacity_i, 0, 1)                     for layers passing MinConfidence and support
S   = Σ w_i
if S > 1:  w_i ← w_i / S,  w_0 = 0
else:      w_0 = 1 − S
C_out = w_0·T_0(C) + Σ w_i·T_i(C)
```

Transform the pixel values, not the parameters. Weights always sum to 1.

### 4.4 Mask validation (in order)

1. Bounds equal source bounds, else error.
2. Layer support ≥ 0.1% of pixels, else skip with warning.
3. Fragmentation above threshold → keep with warning and reduced confidence.
4. Optional expected-area range → warning if outside.
5. Confidence < `MinConfidence` → skip with warning.

Masks are untrusted. Validation never invents masks.

### 4.5 Refinement order (fixed)

Close → erode (analysis only) → feather → guide.

| Step | Implementation note |
|---|---|
| Closing | Binary threshold, close with radius ≤ ClosePixels, restore soft values only at new pixels |
| Erosion | Analysis-only; never shrinks the render mask |
| Distance feathering | Signed distance to boundary mapped to a ramp of width `WidthFraction` |
| Gaussian | Sigma from transition width, boundary-reflected |
| Guided filter | He et al. 2010 formulation, box-sum, O(N). Guide = source luminance, log-encoded. Reject result if it moves the mask beyond a set fraction of its area; fall back to distance feathering with warning |
| Joint bilateral upsampling | Only when mask resolution < source; range term from full-resolution luminance |

### 4.6 Rendering and memory

- One `float32` linear-RGB accumulator plus one `float32` weight sum for the **active tile** (bands of 256 rows by default). Tile memory ≈ rows × width × 16 B.
- Render each layer only inside the bounding box of its support.
- Filters that expose a private point transform are evaluated per pixel in the tile. Others run through public `Apply` on a tile-sized view or copy.
- Final pass: normalize, linear → sRGB encode, gamut protection, write owned `*image.NRGBA64`. Copy alpha from the source; retain hidden RGB where representable.
- **Measured target** (must be reported, not assumed): ~1 NRGBA64 output (8 B/px) plus tile accumulator. Example for 24 MP: output ≈ 192 MB; full-frame float32 accumulator would add ≈ 384 MB, so tiling is required.

### 4.7 Geometry rejection (allowlist)

- Allowed: pixel-value filters from an internal registry: `WhiteBalance`, `ColorCast`, `FilmFade`, `AutoLevels`, `Exposure`, `Gamma`, `Contrast`, `Shadows`, `Highlights`, `Saturation`, `Vibrance`, `Restoration`.
- Rejected with configuration error: `Crop`, `Rotate`, `Flip`, `Straighten`, `DetectBlackFrame`, `ScanCrop`, `FittedRotation`, `Vignette`, `Sharpen` (neighborhood, excluded in M1).
- Also reject any `Result` whose `Diagnostics.Crop` or `AngleDegrees` is non-nil, or whose output bounds differ from input bounds.
- Unknown filter types: error. A per-layer `AllowUnverified bool` (default false) may admit them; decide with the maintainer (§6).

### 4.8 Diagnostics

- `Filter = "MaskedBlend"`, `Crop = nil`, `AngleDegrees = nil`, `Confidence = nil` (unless a restoration report is attached).
- `Applied` = at least one quantized pixel differs from the global-only result.
- Warnings in stable order: skipped layers, overlap above threshold, guided filter rejected, width clamped, unverified filter rejected.

### 4.9 Acceptance gates (Part 3)

- Global-only blend equals the global filter output (quantization noted).
- One layer with Opacity 0 equals global output.
- Two overlapping masks: weights sum to 1 everywhere; no overshoot.
- Geometry filter in a layer → configuration error before rendering.
- Mask with wrong bounds → error.
- Guided feathering on hair or foliage edges: no color bleed across the boundary (visual check on a synthetic two-color edge).
- Tiled render equals full-frame reference within quantization (compare on a small image).
- Peak memory measured and reported.

---

## 5. Part 4 — SemanticRestoration (region-based plans)

### 5.1 Scope

Consumes externally supplied masks, classes and color expectations. Builds a global plan and per-region plans, then renders through `MaskedBlend`. **No AI or model code in the repository.**

### 5.2 Input contract (typed, in core)

```go
type ColorExpectation struct {
    Space  string     // "linear_rgb" or "lab"
    Mean   [3]float64
    Spread [3]float64 // zero = unknown
}

type SemanticRegion struct {
    ClassName     string
    Mask          *image.Gray16
    Confidence    float64 // [0,1]
    ExpectedColor *ColorExpectation
    InstanceID    int     // components sharing a class and InstanceID may share a profile
}

type SceneHints struct {
    IntentionalWarmLight bool
    Monochrome           bool
    LowKey               bool
}

type SemanticInput struct {
    Regions []SemanticRegion
    Scene   SceneHints
}

type SemanticRestorationConfig struct {
    Global         RestorationConfig
    Region         SemanticInput // validated against bounds; not stored by reference after construction
    MaxClassShare  float64       // [0,1], default .25 (per-class weight cap)
    MaxLocalDeviation float64    // log-gain bound, default .25; EV bound .6
    Protection     Protection
}

type SemanticRestoration struct{ config SemanticRestorationConfig }

func NewSemanticRestoration(values ...SemanticRestorationConfig) (SemanticRestoration, error)
func (f SemanticRestoration) Estimate(ctx context.Context, src image.Image) (SemanticReport, error)
func (f SemanticRestoration) Apply(ctx context.Context, src image.Image) (Result, error)

var _ Filter = SemanticRestoration{}
```

Exact type names may change to fit Part 1 names; keep the contract shape.

### 5.3 Global plan from region evidence

Region weight:

```text
W_r = conf_r · min(1, sqrt(N_r / N_ref)) · reliability_r · cap_r
```

- `N_r` = usable pixels after erosion.
- `reliability_r` = 1 without expectation; reduced when measured color is far outside `Spread`.
- `cap_r` limits any class to `MaxClassShare` of total weight. Prevents a 60%-coverage sky dominating global white balance.

Robust center: weighted median (or Huber M-estimate, ≤ 20 iterations) in log-gain space. Classical Part 1 evidence enters as an additional weighted estimate. Scene hints reduce the relevant color weights; they never force identity alone. If region estimates disagree beyond a spread threshold, global confidence is reduced and the plan moves toward identity.

### 5.4 Local plans regularized toward global

```text
x_r = (W_r · e_r + λ_r · g) / (W_r + λ_r)
```

- `e_r` raw regional estimate; `g` global; `λ_r` larger for low confidence or low support.
- Hard deviation bounds from global: ±0.25 in log gain, ±0.6 EV (configurable).
- Clamped values produce a warning naming the region.

### 5.5 Layer construction

Each region with confidence ≥ effective threshold and sufficient support becomes a `MaskedLayer` whose `Filter` is a `Restoration` in Manual mode built from `x_r`. Opacity 1 by default; transitions come from feathering. Regions below threshold are absorbed by the global plan. Same-class components with similar measured color share one profile; otherwise they are split or dropped.

### 5.6 Processing order

```text
src
 → Restoration.Estimate (global, Auto)                     provisional plan
 → regional statistics (eroded masks, LAB, luminance, noise, clipping)
 → validate SemanticInput (bounds, support, fragmentation)
 → robust global estimate → regularized local estimates
 → MaskedBlend(Global = Restoration(global plan), Layers = region plans)
 → Result
```

### 5.7 Report

`Estimate` returns: global plan and confidence; per-region parameters, weights, support, reliability, rejection reasons; overlap and clamp warnings; the complete `MaskedBlendConfig` as an explicit, replayable plan.

### 5.8 Failure handling

| Situation | Behavior |
|---|---|
| No regions | Global `Restoration` only, warning |
| All regions below threshold | Global only, warning |
| Large overlap | Normalized weights, overlap warning |
| Fragmented mask | Reduced confidence; small components dropped |
| Local estimate at bound | Clamped, warning |
| Sunset or tungsten scene | Hint reduces weight; identity preferred |
| Clipped region | No color correction on clipped channels |

### 5.9 Acceptance gates (Part 4)

- No regions → output equals Part 1 global output.
- Small reliable white object plus large sky: global WB dominated by the object when its confidence is high; sky weight ≤ cap.
- Sunset or tungsten hint: warm light not neutralized.
- Warm skin region: no gray or cyan faces; local skin correction within bounds.
- Replay of estimated plan in Manual → same output within quantization.
- Deterministic output for identical input.
- No AI, network or UI import anywhere in the package.

---

## 6. Open decisions for the maintainer (block Part 3/4 only where noted)

1. `FeatherConfig.WidthFraction`: applied to the full feather band (spec) or each side of the boundary? **Blocks Part 3.**
2. Is `AllowUnverified` for custom filters wanted, or only the built-in allowlist? **Blocks Part 3 §4.7.**
3. Multiple masks per layer (instances) or one mask per layer? **Blocks Part 3 API.**
4. Is the 25% per-class cap fixed or configurable in Manual/assisted mode? **Blocks Part 4 config.**
5. Should Part 1 reuse `DetectBlackFrame` automatically when `ExcludeFrame` is true? The spec says yes, but `frame.go` was not re-read; confirm its current behavior before wiring.

Parts 1 and 2 do not depend on these answers.

---

## 7. Build validation and reporting (all parts)

Run in the repository root with the declared Go toolchain:

```sh
gofmt -w <changed-go-files>
go build ./...
CGO_ENABLED=0 go build ./...     # PowerShell: $env:CGO_ENABLED='0'; go build ./...
go vet ./...
go test ./...                    # existing tests only; no new test files
```

Report: actual commands, exit codes, changed files, decisions, and any signature divergence from §1.3. Mark photographic quality as unvalidated unless checked on real scans. Do not claim accuracy, runtime or memory targets without measurement.

## 8. Definition of done

- Part 1: `Restoration` implemented with the §2.10 gates passing; no existing file changed.
- Part 2 (if approved): optional stages off by default, gates in §3.6 passing.
- Part 3: `MaskedBlend` with allowlist, validation, tiled float32 rendering, measured memory.
- Part 4: `SemanticRestoration` consuming typed input only; no AI dependencies.
- README updated for each implemented filter with one usage example; `docs/` kept consistent.
- No new dependency, no `go.mod` change unless justified and reported.
