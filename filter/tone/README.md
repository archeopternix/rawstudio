# Tone

The desktop places [Exposure](../exposure/) above the other Tone controls. Reset and Apply cover the entire group.

- `contrast` Contrast from -1 to 1, default 0.
- `shadows` Shadows from 0 to 1, default 0 (disabled).
- `highlights` Highlights from 0 to 1, default 0 (disabled).
- `auto_levels` remains available for existing sidecars.

**Auto Tune** estimates Exposure, Contrast, Shadows and Highlights from the luminance histogram. The desktop stores the four explicit control values and reports when no changes are needed. Processing follows sidecar order after cropping.
