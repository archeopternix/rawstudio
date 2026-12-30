# Restoration

**Fade correction** restores compressed color channels in faded scans. It starts off with a suggested strength of 40% (range 0–100%). The automatic estimate can skip images without reliable evidence of fading.

## Auto Restore

For a faded scan, crop any black borders first. Apply the crop, choose **Auto**
and step back through history to compare the corrections. Export replays the
recorded settings without estimating a new plan.

The [desktop](../../gui/auto_restore.go) estimates a global plan with
`go-photofilters.Restoration`. It applies white balance, fade and color
cast corrections before the first two optional steps below. Levels, exposure,
gamma, contrast, shadows and highlights precede local contrast. Saturation,
vibrance and clarity follow it. Inactive adjustments are skipped.

| History step | Stored adjustment | Replay settings |
| --- | --- | --- |
| Residual LAB | `residual_lab` | Amount 0–1 and three pairs of chroma offsets |
| Chroma Denoise | `chroma_denoise` | Amount 0–1, radius and range sigma |
| Local Contrast | `clahe` | Amount 0–0.25 |

## Related library operations

The sibling Go module also provides two operations independent of Studio's
[two-branch sky editor](../../internal/studio/doc.go).

- `MaskedBlend` accepts supported pixel filters and one source-sized Gray16
  mask per layer. Confidence gates layers. Coverage times opacity sets each
  weight in linear RGB. The global result fills the remainder, and overlapping
  weights above a total of one are normalized. Feather width describes the
  full transition relative to the shorter image side. Geometry is rejected.
- `SemanticRestoration` takes caller-supplied region evidence, limits each
  class's influence on the global estimate (25% by default) and bounds local
  departures from the global plan. Studio's Auto command uses the global
  estimator directly.
