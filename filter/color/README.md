# Color

- `saturation` Saturation from -1 to 1, default 0.
- `vibrance` Vibrance from -1 to 1, default 0 (disabled).
- `color_cast` Correct color cast (off by default). The optional `cast` array records red, green and blue offsets in thousandths of linear intensity, from −100 to +100. Omit it for legacy automatic processing.

The panel in `gui/` edits the parameters declared in `logic/`. Processing follows sidecar order after cropping.
