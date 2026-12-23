# Sharpening

The `sharpen` adjustment uses the Gaussian unsharp mask in go-photofilters. It starts disabled. Older enabled adjustments without a nested configuration use the library's Auto defaults.

**Auto** starts with the values below and can reduce the amount, raise the threshold or skip an image with weak detail relative to noise. It uses 80% minimum confidence. The other presets use their values directly.

| Preset | Amount | Radius (px) | Threshold | Halo limit |
|---|---:|---:|---:|---:|
| Auto | 40% | 0.80 | 1% | 3% |
| Subtle | 25% | 0.60 | 2% | 2% |
| Fine detail | 60% | 0.50 | 1% | 3% |
| Photo CD restoration | 45% | 1.20 | 3% | 3% |
| Strong | 80% | 1.50 | 2% | 5% |

Moving a slider selects **Custom** and preserves the other slider values. Zero amount disables sharpening. Increase threshold to avoid emphasizing grain. Lower halo limit to constrain light and dark fringes. For output sharpening, apply this filter last so the radius refers to final output pixels.

The following YAML entry goes in the settings filter list. Percentage controls use fractions in saved files. Radius must exceed 0.1 and be at most 10 pixels. Amount accepts 0 through 2. Threshold, halo limit and minimum confidence accept 0 through 1.

```yaml
- type: sharpen
  enabled: true
  sharpen:
    manual: true
    amount: 0.45
    radius: 1.2
    threshold: 0.03
    halo_limit: 0.03
    min_confidence: 0.8
```
