# go-rawstudio

GoRAW Studio helps you develop RAW photographs and restore scans. Open a Panasonic DMC-LX10 or DMC-LX15 RW2 file, a Kodak Photo CD image, or an sRGB JPEG or PNG.

![RAW Studio](img/RAW%20Studio.png)

Crop and straighten the image, then use Auto Restore for a starting point or adjust white balance, tone and color manually. You can mask the sky for separate adjustments, reduce noise and sharpen fine details. Preview each change before applying it and revisit earlier edits in the history panel. Save your edits alongside the original to resume later, or export the finished image as an sRGB JPEG or 16-bit PNG.

### Single-image editor

Run `.\rawstudio.exe` with an optional image path. Use Ctrl+O or drop a file to open it. Supported LX10/LX15 captures open directly from the sensor data. If no profile matches, the desktop prompts for a calibration file before opening the editor.

**Side by side** and **Split** compare the last applied image (**BEFORE**) with the active adjustment (**ENHANCED**). Use **Show original image** to switch the reference to the source. Split keeps applied geometry aligned. Outside a filter the reference defaults to the original. Hold backslash for the original alone. Drag the divider or double-click to center it. Scroll to zoom, drag to pan, use Ctrl+0 to fit or Ctrl+1 for a native-resolution inspection.

The desktop sidebar contains Crop, Rotation, Sky, White Balance, Tone, Tone Curve, Color, Clarity, HSL, Noise Reduction, Restoration, Effects and Sharpen.

Adjustments use a cached image sized to the canvas. Slider values update during a drag and the preview recalculates on release. The status bar shows each calculation. After 150 ms a spinner appears and input pauses until the calculation finishes. Choose **Apply** to commit the current filter and start the next edit. **Reset** clears the current adjustment. Switching panels or entering Export discards uncommitted changes.

In **Crop**, choose **Detect black borders** or drag the frame. Corners keep proportions, edge handles change one dimension, and dragging inside moves the frame. In **Rotation**, use the curved arrows for quarter turns or enter an angle from −180° to +180° and press Enter. The fine slider adjusts the angle by up to 5° in either direction. **Auto Straighten** estimates tilt from the last applied image. Review or refine the correction before choosing **Apply**. Autoscale trims empty corners for fine rotations.

For the sharpest result, fine-tune rotation immediately after opening a calibrated photo. Studio combines the calibration rotation, crop and subsequent compatible rotations into one Lanczos 3 resampling pass. A color or detail edit between rotations starts a separate pass. Dragging uses a faster bilinear preview.

### White balance, tone and color

- **White Balance** estimates temperature and tint from neutral midtones when you click **Auto White Balance**. Use the sliders or pick a neutral point. The 2500–8500 K scale approximates a correction on developed RGB, with 5500 K and zero tint as the unchanged starting point.
- **Tone** groups Exposure (−5 to +5 EV), Contrast, Shadows and Highlights. **Auto Tune** analyzes the last applied preview and sets these sliders. The status bar explains when no adjustment is needed or the photo has too little tonal detail. Refine the result and choose **Apply** to commit one history step.
- **Color** includes **Correct Color Cast**. It sets the Cyan–Red, Magenta–Green and Yellow–Blue sliders independently of Saturation and Vibrance.

Both automatic color tools use the last applied preview. If there are too few reliable neutral samples, the status bar reports this and preserves the controls. Refine the proposed values before applying. Export uses the same values.

### Sharpen

Sharpen starts off. Move a slider or enable [Auto sharpening](filter/sharpening/README.md). **Auto** checks noise and detail and reports skipped previews in the status bar. Moving any slider switches to manual mode and keeps the other values. Set Amount to zero to disable sharpening. Sharpen previews update during a drag whenever the worker finishes a frame. Use **Bypass** to compare, **Apply** to commit or **Cancel** to leave without changing the image.

For output sharpening, apply Sharpen last. Studio then resizes before sharpening. Earlier sharpening stays in its recorded position. Radius is measured in pixels of the image being processed, so preview and export can differ in apparent detail and Auto decisions. Check the exported image at 1:1 when evaluating film grain and fine edges.

### Sky mask

In **Sky**, choose **Select sky sample**, drag over a representative patch and choose **Calculate mask**. Check **Show mask overlay**. Raise **Sky threshold** to include more of a gradient or lower it if similar foreground colors appear. If the automatic horizon misses the skyline, choose a manual horizon and click its height in the preview.

**Include enclosed sky areas** also accepts disconnected matches, such as gaps between branches. Check for unwanted matches before feathering the edge and choosing **Apply mask**. Select **Sky** or **Image** for subsequent adjustments. **Remove mask** keeps the Image branch and drops the sky edits from the result.

### Auto Restore

Crop scan borders first if needed. Apply or discard pending adjustments, then choose **Auto** beside **Reload**. Studio estimates [restoration corrections](filter/restoration/README.md) from the applied preview and measures noise at native resolution. Each correction adds its own history step. Press **Esc** during processing to cancel the whole operation. Export reuses the applied values.

### History

Each successful **Apply** adds one step. Press **Ctrl+Z** to undo and **Ctrl+Shift+Z** or **Ctrl+Y** to redo. Click a history entry to restore that state directly. The newest entries appear first. The highlighted entry is current and dimmed entries are available to redo. Collapse the panel by clicking its header.

History details show up to 30 characters. Hover for the complete text. **Back to original** restores the loaded image. You can still redo edits until you apply a new filter. Applying a filter from an earlier position replaces the redo branch. The panel retains the latest 500 steps individually and groups older edits into **Earlier edits**. Press **Ctrl+S** to save applied edits through the current position beside the source as `<filename>.rawstudio.json`. Export to keep a rendered image.

### White reference for a projection series

1. Photograph a white projection with the camera and projector fixed. Keep exposure and white balance constant throughout the series. Avoid clipped whites.
2. Open that photograph, apply any rotation or straightening, then apply a crop inside the projected area.
3. Choose **Export → Use for Calibration**. Studio uses the applied geometry in history order, ignores color and creative edits, then returns to **New** without writing an image. Calibration automatically corrects illumination, partially neutralizes the projector color cast and lifts midtones. Adjust individual photos in the editor.

Subsequent images must have the same original dimensions and alignment. Studio replays the geometry and corrects illumination and color before editing. Auto skips border detection. **Back to original** returns to the calibrated image.

The status bar shows the active calibration. **Clear** returns to New and removes it. To change the original framing, clear calibration before opening a new reference. Replacing a reference while calibration is active retains the existing geometry and rebuilds the map from the uncorrected source.

Closing Studio clears the map.

### Desktop export

Open **Export** with **Ctrl+E**. The preview and output include applied edits through the current history position. Opening Export discards temporary filter adjustments. **Back** returns to the editor and keeps export settings for this image.

- New exports default to **JPEG** at quality **93** with **Limit long edge** off. You can also choose **16-bit PNG**. Both use sRGB.
- Leave **Limit long edge** off for full resolution. Enabling it reduces larger images without enlarging smaller ones.
- During the session, new images reuse your format, filename suffix, long-edge setting and pixel value. Export writes only the image.
- **New** immediately clears the canvas and discards unsaved edits without asking for confirmation. Active and queued exports continue.
- The first desktop export starts in the source folder. The folder picker remembers your last selection across images until the application exits. Choose an existing writable directory. The default `_edited` suffix keeps the original filename distinct. Review the resolved filename and dimensions before exporting.
- Choose **Export image** to begin. **Cancel** or **Esc** requests cancellation. After success, choose **Open folder** or **Export again**. Existing images are protected from replacement.

## RAW calibration and input support

Studio uses the [RawTherapee 5.9 LX matrix and ISO saturation codes](https://github.com/RawTherapee/RawTherapee/blob/5.9/rtengine/camconst.json#L2528-L2538) for the listed ISO settings on 5488 × 3664 LX10/LX15 sensors. The decoder supplies black levels, as-shot white balance and the active crop.

For custom calibration, supply a verified local [rawdevelop matrix profile](https://github.com/archeopternix/go-rawdevelop/blob/ab341d1905f9c57e433fe83caf4dbcd5a74c516f/docs/camera-profiles.md) and a calibration JSON file. The calibration must match the camera, ISO, sensor geometry, bit depth, RAW version and compression. White codes are listed in CFA site order. Relative profile paths resolve beside the calibration file.

This example describes the pinned decoder's LX15 reference capture. Use the values verified for your own capture mode when opening other files.

```json
{
  "id": "lx15-reference",
  "provenance": "go-rawdevelop reference capture, RawTherapee 5.9-1",
  "profile": "panasonic-lx10-d65.local.json",
  "make": "Panasonic",
  "model": "DMC-LX15",
  "width": 5488,
  "height": 3664,
  "bits": 12,
  "iso": 125,
  "raw_version": "0360",
  "compression": 34316,
  "white": [4060, 4060, 4060, 4060]
}
```

| Input | Capability |
| --- | --- |
| Panasonic LX10/LX15 RW2, version 0360, RawFormat 4, compression 34316, 12-bit | Full sensor development with automatic or custom calibration |
| Kodak Photo CD (.pcd) | [go-pcddecode](https://github.com/archeopternix/go-pcddecode) selects the highest available native level and applies orientation in 16-bit sRGB. Keep Pro 64Base companion files with the source. |
| Other RAW files | Content recognition and metadata where supported by the decoder |
| JPEG, PNG | Direct editing for standard sRGB inputs. Untagged RGB is assumed to be sRGB. Convert ICC-tagged images and apply any RGB EXIF rotation before opening. |

One worker runs previews and exports. The app accepts up to 25 megapixels for RAW, JPEG and PNG, or 6144 × 4096 for Photo CD. The source file limit is 128 MiB. The desktop reserves up to 64 MiB for cached history frames in addition to the current image and display proxies. See the [desktop architecture](gui/doc.go) for rendering and history details. The RAW developer has a 512 MiB working allocation limit. Decoder buffers, RGB filters and the desktop have additional memory costs. The desktop never substitutes an embedded JPEG for RAW sensor data. TIFF export and slide-session calibration remain in the [concept backlog](docs/GoRAW-Studio-Redesign-Concept.md).

### Photo CD colour

Click **Image Info** in the status bar after opening a PCD. In Develop, finish the active preview before changing the source profile, experimental highlight compression or levels. Apply reprocesses the original and replays the applied edits.

The default is standard conversion with no extra compression or levels. Auto uses the decoder's film recommendation. This build has no ICC provider or Kodak files, so profile requests fall back to standard conversion with a warning. Image Info distinguishes the selected profile from the effective one. Experimental compression is the decoder's peak-based curve.

## Dependencies and validation

See the [desktop workflow](gui/doc.go), [development and sky processing](internal/studio/doc.go) and [open requirements](docs/open_concepts.md).

The pinned revisions are recorded in `go.mod` and `go.sum`. GoYUI supplies desktop widgets, rawdecode supplies RAW identification and sensor decode, rawdevelop supplies calibrated development, and photofilters supplies typed RGB adjustments and analysis. Rawdevelop and go-pcddecode declare GPL-2.0-only, rawdecode ships the GPL version 2 license text, and GoYUI and photofilters use MIT. Custom camera profiles and RAW fixtures are supplied locally because redistribution rights vary by file.

Both reference captures exported as 5472 × 3648, 16-bit sRGB PNG. The LX10 sample has SHA-256 `7c63ca645b22ce5914b3c223e44c6b18e293e0c3d052a1206636dfbfb6c9a65e`. Its RCD export peaked at about 650 MiB of process working set on Windows. The LX15 sample hash is `f4b82be409dda0112f650a9a880859f564d01cacba6a0a8ce0fc68cd5733fefa`. [Input fixtures and upstream validation](https://github.com/archeopternix/go-rawdecode/blob/3ead195df611ba34fcbf4131070c8401e2fa0888/docs/rw2-format.md)


## Publish a release

From the commit to release, push a new version tag. For example, to publish version 2.0.0, run `git tag v2.0.0` followed by `git push origin v2.0.0`. Use a prerelease tag such as `v2.0.0-rc.1` for a release candidate.

The [release workflow](.github/workflows/release.yml) runs vet and tests, then builds the Windows AMD64 GUI with CGO disabled and the GoYUI close-veto patch applied. It publishes a ZIP containing `rawstudio.exe`, `README.md` and `LICENSE`, plus a separate SHA-256 checksum file.
