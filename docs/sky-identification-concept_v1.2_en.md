# Concept: Sky Mask Package `sky` (v1.2)

**Status:** Concept, not implemented
**Package:** `github.com/archeopternix/go-photofilters/sky`
**Goal:** A soft sky mask as `*image.Gray16`, configured manually through the user interface, usable as a layer in `MaskedBlend`.

## 0. Changes from v1.1

- **Channel-weighted color distance in CIELAB.** The variance check uses weighted CIELAB channels: b\* (blue–yellow) carries the most weight, L\* medium, a\* least. The blue channel alone in RGB is rejected (see section 1.1).
- **Noise-based variance floor.** The fixed floor of 4 per channel from v1.1 is replaced by a floor derived from the noise measured in the sample region.
- **English version.** The document is now in English.

Unchanged from v1.1: no automatic border detection, no reference masks, manual exclusion areas, the optional horizon line with `IncludeAcrossHorizon`, and the output as `Gray16`.

## 1. Goal and guiding rule

The mask states where the sky is. A value of 65535 means fully sky, 0 means no sky.

**Guiding rule:** prefer a smaller mask over a larger one. Dune pixels that receive the sky correction are visibly wrong.

### 1.1 Why not the blue channel alone

- In aged slides and scans the blue layer usually has the weakest signal and the highest noise. Its variance would mostly measure noise, not the sky.
- A single RGB channel ignores brightness. A bright wall and a bright sky could not be separated.
- The restoration concept already states that weak blue signal is uncertain and must not justify arbitrary blue gain.

The useful part of the idea is that blue carries the separation between sky and sand. In CIELAB this is the **b\*** axis (blue–yellow), so the distance is weighted toward b\* while keeping the other channels.

## 2. Configuration

```go
type Config struct {
    // Sample region marked by the user as sky. Required.
    SampleRegion image.Rectangle

    // Scale of the variance measured in the sample region.
    // 1 = measured value, larger = more tolerant. Range [0.1, 10].
    VarianceScale float64

    // Maximum weighted normalized distance for inclusion. Default 3.
    Radius float64

    // Per-channel weights for L*, a*, b*. Default {0.6, 0.3, 1.0}.
    // Range [0, 2] each; at least one must be above 0.
    ChannelWeights [3]float64

    // Noise floor factor. The variance is at least (NoiseFactor × noise sigma)².
    // Default 2. Range [0, 6].
    NoiseFactor float64

    // Horizon: Off (no boundary) or Detect (search for a dark line).
    Horizon HorizonMode

    // If true, growth may cross the horizon line into similar areas.
    // If false, the horizon line is a boundary.
    IncludeAcrossHorizon bool

    // Upper search area as a fraction of image height. Default 0.40.
    SearchFraction float64

    // Radius multiplier outside SearchFraction. Default 0.7, range (0, 1].
    OutsideFactor float64

    // Manual exclusion areas (for example a frame). Never sky. Default empty.
    Exclude []image.Rectangle

    // Refinement
    ClosingRadius int // default 3, range [0, 16]
    FeatherWidth  int // preview pixels, default 3, range [1, 16]
    SampleEdge    int // default 512, range [1, 1024]
}
```

`DefaultConfig()` sets: `VarianceScale = 1`, `Radius = 3`, `ChannelWeights = {0.6, 0.3, 1.0}`, `NoiseFactor = 2`, `Horizon = Detect`, `IncludeAcrossHorizon = false`, `SearchFraction = 0.40`, `OutsideFactor = 0.7`, `ClosingRadius = 3`, `FeatherWidth = 3`, `SampleEdge = 512`. `SampleRegion` is always required.

The default weights are starting values, not measured results.

## 3. Output

```go
type Result struct {
    Mask     *image.Gray16 // same bounds as the input, values 0..65535
    Horizon  []float64     // y per column in preview coordinates, nil if Off or not found
    Stats    Stats
    Warnings []string      // stable order
}

type Stats struct {
    SeedMean     [3]float64 // CIELAB mean of the sample
    SeedVariance [3]float64 // measured variance per channel, before scaling
    NoiseSigma   [3]float64 // estimated noise per channel
    EffVariance  [3]float64 // variance actually used
    Coverage     float64    // sky fraction of the image, 0..1
    Components   int        // connected parts before exclusion
}

func DefaultConfig() Config
func Detect(ctx context.Context, src image.Image, cfg Config) (Result, error)
```

`Detect` does not modify the input. It returns no probability-like confidence. Checkable conditions are reported as `Warnings`.

## 4. Processing

### 4.1 Preparation

1. **Preview:** reduce the image so its longest edge equals `SampleEdge`, using area averaging in linear light. All computation runs on the preview. The mask is scaled back to full resolution at the end.
2. **Color conversion:** sRGB → linear → CIE XYZ (D65) → CIELAB. The package implements this itself (about 40 lines), because the helpers in the main package are not exported. See decision E2.
3. **Exclusions:** pixels inside `Exclude` are removed from all calculations and are never sky.

### 4.2 Measure the sample

From `SampleRegion`, without excluded pixels:

- `μ_c`: mean per CIELAB channel (L\*, a\*, b\*).
- `s²_c`: measured variance per channel.
- **Noise estimate** `σ_noise,c`: on flat pixels only (local gradient in the lower half of the sample), compute the high-pass residual `r = x − median₃ₓ₃(x)` per channel. Then `σ_noise,c = 1.4826 · median(|r_c|)`. The constant is a starting value and should be checked against synthetic noise.
- **Effective variance:**

  ```
  V_c = max( VarianceScale · s²_c , (NoiseFactor · σ_noise,c)² , ε )
  ```

  `ε = 10⁻⁴` prevents division by zero for perfectly flat samples.

- If the sample has fewer than 50 preview pixels, warn: `sample small`.
- If the noise floor dominates the measured variance in any channel, warn: `sample flat or noisy`.

### 4.3 Weighted similarity per pixel

For each pixel `p` in CIELAB:

```
z_c(p)  = (p_c − μ_c) / sqrt(V_c)
d²(p)   = Σ_c w_c · z_c(p)²        with w = ChannelWeights
```

A pixel is similar when `d²(p) ≤ Radius²`. Above `SearchFraction` of the image height, the limit becomes `(Radius · OutsideFactor)²`.

The b\* weight is the largest because the sky–sand separation is mostly on that axis. L\* adds brightness, a\* adds little and is weighted lowest, since it mainly reflects color cast and noise.

### 4.4 Horizon line (optional)

Computed only when `Horizon = Detect`.

1. Search rows from 0 to `SearchFraction` of the height, skipping excluded areas.
2. Contrast of a narrow dark line per pixel:
   `V(x,y) = mean(L[y−k … y−1]) + mean(L[y+1 … y+k]) − 2·L(y)`, with `k` about 3 to 6 preview pixels. Large positive values mark a narrow dark line.
3. Median over 5 columns to suppress outliers.
4. Dynamic programming over columns for a path `y(x)`. Cost per column: `−V(x, y(x)) + λ·|y(x) − y(x−1)|`. Maximum step: 3 preview pixels per column. Gaps up to 10 % of the width are bridged; longer gaps drop the line.
5. Strength: mean `V` along the path. If it is too weak, drop the line and warn `horizon not clear`.

Without a line, processing continues without a boundary. That is the only warning of this type.

### 4.5 Growth from the sample

Flood fill (8-connectivity) starts from all similar pixels inside the sample region.

- **Horizon on, `IncludeAcrossHorizon = false`:** growth may not cross the line.
- **Horizon on, `IncludeAcrossHorizon = true`:** growth may cross the line, but only through similar pixels. Similarity is then the only condition.
- **Horizon off:** no boundary. Only similarity and connectivity decide.

Connected similar regions that do not touch the sample are discarded. Their count is `Stats.Components`.

### 4.6 Gaps and mask shape

1. **Closing** with `ClosingRadius`. It fills small holes, for example from branches or people, that are completely surrounded by sky.
2. **Hard mask** from the result.
3. **Soft edge:** distance transform with transition width `FeatherWidth`, followed by smoothing.
4. **Scale-up** to input resolution. Radius and feather width scale with it.
5. **Output** as `Gray16`, values 0 to 65535.

A guided filter on the original image is not part of this version. It is an option if edges at branches or roofs suffer (decision E4).

## 5. Diagnostics without a reference

There are no reference masks, so plausibility is checked through measurements. These are warnings, not errors.

| Warning | Condition |
|---|---|
| `sample small` | fewer than 50 preview pixels |
| `sample flat or noisy` | noise floor exceeds measured variance in any channel |
| `sky large` | `Coverage` above 0.6 |
| `sky small` | `Coverage` below 0.03 |
| `horizon not clear` | line strength below threshold |
| `sky below horizon` | only with `IncludeAcrossHorizon = true`, and more than 20 % of the sky lies below the line |
| `no connection to sample` | nothing connected to the sample after exclusion |

An empty mask is not an error. It is a valid answer when the sample has no connected similar area. The interface shows the warning.

## 6. User interface and preview

The interface is responsible for:

- marking the sample rectangle,
- a logarithmic slider for `VarianceScale` (about 0.1 to 10),
- the `Radius` value, with a fixed default,
- switches for the horizon line and `IncludeAcrossHorizon`,
- drawing exclusion areas,
- an overlay of the mask on the image, so the user judges the result.

The preview is computed at preview resolution and recalculated on each change. The full-resolution mask is computed only when saving. The configuration is saved with the image so results are reproducible.

## 7. Known limits

- A sky with a gradient (brighter near the horizon) is only partly captured if the variance is too narrow. Raise `VarianceScale`.
- A sample that resembles part of a dune produces false matches. Lower `VarianceScale`, or choose a different sample.
- Sunsets have several colors. One sample cannot cover them, and multiple samples are not part of this version.
- A frame of similar color is included unless it is excluded manually.
- Haze can remove the horizon line. Then only similarity decides.
- The b\* weighting depends on white balance. Compute the mask on the color-corrected preview.

## 8. Implementation

**Files**

```text
sky/
  sky.go        Config, Result, DefaultConfig, Detect
  color.go      sRGB → linear → XYZ → CIELAB
  seed.go       sample statistics, noise estimate, effective variance
  horizon.go    dark line detection with dynamic programming
  region.go     weighted similarity, exclusion, growth
  mask.go       closing, distance feather, scale-up
  sky_test.go   only when explicitly requested
```

**Dependencies:** standard library only. No dependency on the main package, so `sky` can be used without `Restoration` or `MaskedBlend`.

**Behavior**

- `Detect` is deterministic for the same image and configuration.
- Context cancellation is checked inside loops and returned as an error wrapping `ctx.Err()`, with no partial result.
- Invalid values (`Radius`, weights outside their ranges, all weights zero, sample outside the image) return a descriptive error.
- `Mask` always has the input bounds and format `Gray16`.
- The input image is not modified.

## 9. Open decisions

- **E1:** Should `SampleRegion` accept several rectangles or points? Currently one rectangle.
- **E2:** Own color conversion in `sky` (recommended, no change to the main package) or export a helper from the main package?
- **E3:** Are exclusion areas part of this version (recommended) or later?
- **E4:** Guided filter for edges, or distance feather only?
- **E5:** Should `sky` support several classes (for example sky and shadow), or does each class get its own call?
- **E6:** Confirm the starting weights `{0.6, 0.3, 1.0}`, `NoiseFactor = 2`, and the noise constant 1.4826. These are starting values and must be checked on a few real slides.

## 10. Acceptance

- The same image and configuration produce identical masks.
- With horizon detection on and `IncludeAcrossHorizon = false`, the mask contains no pixels below the line.
- With `IncludeAcrossHorizon = true`, similar pixels below the line that connect to the sample are included.
- A sample with a fixed b\* value and noise only in L\* produces a noise-driven variance floor and a `sample flat or noisy` warning.
- Excluded areas never appear in the mask.
- An empty result is reported as a warning, not an error.
- Build, `go vet`, and `CGO_ENABLED=0 go build ./...` pass. No new dependencies.
