# go-rawstudio

GoRAW Studio is a Windows-first RAW developer and photo restoration application. The command-line exporter reads existing edit settings beside the source or in a project folder. It targets Panasonic DMC-LX10 and DMC-LX15 RW2 captures and supports Kodak Photo CD, sRGB JPEG and PNG editing.

## Install on Windows

Download `rawstudio_<tag>_windows_amd64.zip` and `checksums.txt` from the same [GitHub release](https://github.com/archeopternix/rawstudio/releases). In PowerShell, run `Get-FileHash .\rawstudio_v2.0.0_windows_amd64.zip -Algorithm SHA256` with the downloaded filename. Compare the hash with the matching line in `checksums.txt` before extracting the ZIP. Open the extracted folder and launch `rawstudio.exe`.

## Build and run

Install Go 1.27.3 or later and Git. This development version uses the matching `go-photofilters` checkout at `../go-photofilters` until the new filters are released.

From the repository root in PowerShell, build with the GoYUI close-veto patch so the window can warn before discarding unsaved edits.

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\build-windows.ps1
.\rawstudio.exe
```

In VS Code, select **GoRAW Studio (debug)** and press **F5** to build and start the application. This debug build skips the GoYUI close-veto patch, so closing the window may discard unsaved edits without warning. See the [desktop GoDoc](cmd/rawstudio/doc.go) and [processing GoDoc](internal/studio/doc.go) for implementation details.

### Publish a release

From the commit to release, push a new version tag. For example, to publish version 2.0.0, run `git tag v2.0.0` followed by `git push origin v2.0.0`. Use a prerelease tag such as `v2.0.0-rc.1` for a release candidate.

The [release workflow](.github/workflows/release.yml) runs vet and tests, then builds the Windows AMD64 GUI with CGO disabled and the GoYUI close-veto patch applied. It publishes a ZIP containing `rawstudio.exe`, `README.md` and `LICENSE`, plus a separate SHA-256 checksum file.

### Single-image editor

Run `.\rawstudio.exe` with an optional image path. Use Ctrl+O or drop a file to open it. Supported LX10/LX15 captures open directly from the sensor data. Use `-calibration` to supply a matching custom calibration. If no profile matches, the desktop prompts for a calibration file before opening the editor.

**Side by side** and **Split** compare the last applied image (**BEFORE**) with the active adjustment (**ENHANCED**). Use **Show original image** to switch the reference to the source. Split keeps applied geometry aligned. Outside a filter the reference defaults to the original. Hold backslash for the original alone. Drag the divider or double-click to center it. Scroll to zoom, drag to pan, use Ctrl+0 to fit or Ctrl+1 for a native-resolution inspection.

The desktop sidebar contains Crop, Rotation, White Balance, Tone, Tone Curve, Color and Sharpen.

Adjustments use a cached image sized to the canvas. Slider values update during a drag and the preview recalculates on release. The status bar shows each calculation. After 150 ms a spinner appears and input pauses until the calculation finishes. Choose **Apply** to commit the current filter and start the next edit. **Reset** clears the current adjustment. Switching panels or entering Export discards uncommitted changes.

In **Crop**, choose **Detect black borders** or drag the frame. Corners keep proportions, edge handles change one dimension, and dragging inside moves the frame. In **Rotation**, use the curved arrows for quarter turns or enter an angle from −180° to +180° and press Enter. The fine slider adjusts the angle by up to 5° in either direction. **Auto Straighten** estimates tilt from the last applied image. Review or refine the correction before choosing **Apply**. Autoscale trims empty corners for fine rotations.

For the sharpest result, fine-tune rotation immediately after opening a calibrated photo. Studio combines the calibration rotation, crop and subsequent compatible rotations into one Lanczos 3 resampling pass. A color or detail edit between rotations starts a separate pass. Dragging uses a faster bilinear preview.

### White balance, tone and color

- **White Balance** estimates temperature and tint from neutral midtones when you click **Auto White Balance**. Choose a lighting preset or adjust the sliders. The 2500–8500 K scale approximates a correction on developed RGB, with 5500 K and zero tint as the unchanged starting point.
- **Tone** groups Exposure (−5 to +5 EV), Contrast, Shadows and Highlights. **Auto Tune** analyzes the last applied preview and sets these sliders. The status bar explains when no adjustment is needed or the photo has too little tonal detail. Refine the result and choose **Apply** to commit one history step.
- **Color** includes **Correct Color Cast**. It sets the Cyan–Red, Magenta–Green and Yellow–Blue sliders independently of Saturation and Vibrance.

Both automatic color tools use the last applied preview. If there are too few reliable neutral samples, the status bar reports this and preserves the controls. Refine the proposed values before applying. Export uses the same values.

### Sharpen

Sharpen starts off. Move a slider or choose a [sharpening preset](filter/sharpening/README.md). **Auto** checks noise and detail and reports skipped previews in the status bar. Moving any slider selects **Custom** and keeps the other values. Set Amount to zero to disable sharpening. Sharpen previews update during a drag whenever the worker finishes a frame. Use **Bypass** to compare, **Apply** to commit or **Cancel** to leave without changing the image.

For output sharpening, apply Sharpen last. Both desktop and CLI exports then resize before sharpening. Earlier sharpening stays in its recorded position. Radius is measured in pixels of the image being processed, so preview and export can differ in apparent detail and Auto decisions. Check the exported image at 1:1 when evaluating film grain and fine edges.

### Auto restoration and adaptive presets

Choose **Default** beside **Auto**, then click **Auto**. Studio checks the last applied image for scan borders and estimates corrections using Natural restoration. The Auto panel shows the first estimate and your current values side by side. Switch between control groups to adjust tone, detail, white balance, film fade, color cast, levels and residual LAB.

Choose **Save as preset…** to name your adjustments. If Auto suggested +0.50 EV and you changed it to +0.60 EV, the preset increases future Auto exposure corrections by 20%. A new estimate of +0.80 EV becomes +0.96 EV. For gamma and RGB gains, the percentage applies to the change from 1. Near neutral, Studio stores the difference as a fraction of the available range to avoid unstable ratios. Crop detection runs separately for each image.

Selecting another preset during preview starts from the same first estimate and replaces the current adjustments. **Reset** reloads the selected preset. Choose **Default** to return to the original estimate. Use **Update preset…** to replace a saved profile or **Manage presets…** to rename or delete one. Studio remembers the selection in `%APPDATA%\GoRAW Studio\auto-presets.json`.

Choose **Apply** to commit each active correction to history or **Cancel** to leave the image unchanged. Press **Esc** during Auto analysis to cancel processing. Reopening a project or exporting uses the committed values even if the preset changes.

### History

Applying an individual filter adds one step. Press **Ctrl+Z** to undo and **Ctrl+Shift+Z** or **Ctrl+Y** to redo. Click a history entry to restore that state directly. The newest entries appear first. The highlighted entry is current and dimmed entries are available to redo. Collapse the panel by clicking its header.

History details show up to 30 characters. Hover for the complete text. **Back to original** restores the loaded image. You can still redo edits until you apply a new filter. Applying a filter from an earlier position replaces the redo branch. The panel retains the latest 500 steps individually and groups older edits into **Earlier edits**. Save editable project metadata during export to reopen this history later.

### White reference for a projection series

1. Photograph a white projection with the camera and projector fixed. Keep exposure and white balance constant throughout the series. Avoid clipped whites.
2. Open that photograph, apply any rotation or straightening, then apply a crop inside the projected area.
3. Choose **Export → Use for Calibration**. Studio uses the applied geometry in history order, ignores color and creative edits, then returns to **New** without writing an image. Calibration automatically corrects illumination, partially neutralizes the projector color cast and lifts midtones. Adjust individual photos in the editor.

Subsequent images must have the same original dimensions and alignment. Studio replays the geometry and corrects illumination and color before editing. Auto skips border detection. **Back to original** returns to the calibrated image.

The status bar shows the active calibration. **Clear** returns to New and removes it. To change the original framing, clear calibration before opening a new reference. Replacing a reference while calibration is active retains the existing geometry and rebuilds the map from the uncorrected source.

Closing Studio clears the map. Editable projects store only a calibration identifier. To reopen one, recreate the same calibration first. Clear calibration to open a project saved without it.

### Desktop export

Open **Export** with **Ctrl+E**. The preview and output include applied edits through the current history position. Opening Export discards temporary filter adjustments. **Back** returns to the editor and keeps export settings for this image.

- New exports default to **JPEG** at quality **93** with **Limit long edge** off. You can also choose **16-bit PNG**. Both use sRGB.
- Leave **Limit long edge** off for full resolution. Enabling it reduces larger images without enlarging smaller ones.
- During the session, new images reuse your format, filename suffix, long-edge setting and pixel value, and metadata choice. Reopened projects start with their saved settings.
- **New** immediately clears the canvas and discards unsaved edits without asking for confirmation. Active and queued exports continue.
- The first desktop export starts in the source folder. The folder picker remembers your last selection across images until the application exits. Choose an existing writable directory. The default `_edited` suffix keeps the original filename distinct. Review the resolved filename and dimensions before exporting.
- **Save editable project metadata** defaults to off. Enable it to save a `.metadata.json` companion with local paths, source identity, camera details and edit history. With it off, export writes only the image with its sRGB color information.
- Choose **Export image** to begin. **Cancel** or **Esc** requests cancellation. After success, choose **Open folder** or **Export again**. Existing images and metadata files are protected from replacement.

### Reopen an editing project

Open the exported `.metadata.json` file with **Ctrl+O**, drag it into GoRAW Studio, or pass its path at startup.

```powershell
.\rawstudio.exe .\IMG0001_edited.jpg.metadata.json
```

The original image must still be available. The rendered export is optional. GoRAW Studio checks the relative source path first, then the absolute path. If the file moved, select it when prompted. A changed checksum requires confirmation. RAW projects also require the matching calibration and matrix profile.

The project restores the history cursor, undo and redo entries, format, quality, resize and suffix. The output folder follows the current session. Older metadata with a source filename and checksum can reopen the original, but cannot recover edits that were never recorded.

## Command-line export

The same executable can export several files without opening a window. With no sidecar it uses neutral settings.

```powershell
.\rawstudio.exe -export -calibration .\lx15-calibration.json -out .\Export .\P1000124.RW2
.\rawstudio.exe -export -jpeg=false -max-edge 2000 -private .\scan.png
.\rawstudio.exe -export -project .\Edits -export-preset .\web.yaml .\scan.png
```

A development preset uses schema version 1 and complete settings. Crop coordinates refer to the oriented image at full resolution.

```yaml
schema_version: 1
settings:
  raw_exposure_ev: 0.25
  highlight_recovery: true
  filters:
    - type: auto_levels
      enabled: true
    - type: saturation
      enabled: true
      amount: 0.1
```

An export preset uses the same schema version. Relative output directories resolve beside the preset. The CLI flags override corresponding preset fields.

```yaml
schema_version: 1
export:
  directory: Export
  suffix: -web
  jpeg: true
  quality: 90
  max_edge: 2000
  private: true
```

The CLI defaults to native-resolution JPEG at quality 93 without a metadata companion. Use `-jpeg=false` for 16-bit PNG and `-private=false` to include source metadata.

## RAW calibration and input support

The desktop and CLI use the [RawTherapee 5.9 LX matrix and ISO saturation codes](https://github.com/RawTherapee/RawTherapee/blob/5.9/rtengine/camconst.json#L2528-L2538) for the listed ISO settings on 5488 × 3664 LX10/LX15 sensors. The decoder supplies black levels, as-shot white balance and the active crop. Projects record a calibration digest so they can reload the same profile.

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
| Kodak Photo CD (.pcd) | [go-pcddecode](https://github.com/archeopternix/go-pcddecode) selects the highest available native level and applies orientation in 16-bit sRGB. Keep Pro 64Base companion files with the source. Projects require the original decoded dimensions. |
| Other RAW files | Content recognition and metadata where supported by the decoder |
| JPEG, PNG | Direct editing for standard sRGB inputs. Untagged RGB is assumed to be sRGB. Convert ICC-tagged images and apply any RGB EXIF rotation before opening. |

One worker runs previews and exports. The app accepts up to 25 megapixels for RAW, JPEG and PNG, or 6144 × 4096 for Photo CD. The source file limit is 128 MiB. The desktop reserves up to 64 MiB for cached history frames in addition to the current image and display proxies. See the [desktop architecture](cmd/rawstudio/doc.go) for rendering and history details. `-raw-memory-mib` sets the RAW developer's working allocation limit (512 MiB by default). Decoder buffers, RGB filters and the desktop have additional memory costs. The desktop never substitutes an embedded JPEG for RAW sensor data. TIFF export and slide-session calibration remain in the [concept backlog](docs/GoRAW-Studio-Redesign-Concept.md).

### Photo CD colour validation

Click **Image Info** in the status bar after opening a PCD. In Develop, finish the active preview before changing the source profile, experimental highlight compression or levels. Apply reprocesses the original and replays the applied edits. Save editable project metadata on export to preserve these choices. Older projects retain standard 16-bit sRGB D65 rendering.

The default is standard conversion with no extra compression or levels. Auto uses the decoder's film recommendation. This build has no ICC provider or Kodak files, so profile requests fall back to standard conversion with a warning. Image Info distinguishes the selected profile from the effective one. Experimental compression is the decoder's peak-based curve.

Run the same import settings in the editor, with `-export`, or in a JSON comparison.

```powershell
.\rawstudio.exe -pcd-profile auto -pcd-highlights -pcd-levels limited IMG0001.PCD
.\rawstudio.exe -pcd-reference IMG0001.jpg -pcd-highlights -pcd-levels limited IMG0001.PCD
.\rawstudio.exe -pcd-reference reference.png finished.png
```

Levels use gamma 1. On a 0–255 scale, `limited` maps 11 and 159 to 1 and 207, extrapolating before clipping. `full` maps them to 0 and 255. Both operate on 16-bit channels before regular edits. These anchors are specific to the example scan.

Comparison selects a native PCD level matching the reference dimensions. It measures the import directly, without sidecar edits. To validate final edits, supply the exported JPEG or PNG as input. Use opaque sRGB images with matching dimensions, orientation and framing. The report includes rounded brightness percentiles (0.299 R + 0.587 G + 0.114 B), mean channels, red/blue ratio, pixel counts with any channel at either endpoint, and half the sum of absolute differences between normalized brightness histograms. Zero distance means identical histograms. Endpoint counts cannot establish raw clipping.

## Dependencies and validation

The pinned revisions are recorded in `go.mod` and `go.sum`. GoYUI supplies desktop widgets, rawdecode supplies RAW identification and sensor decode, rawdevelop supplies calibrated development, and photofilters supplies typed RGB adjustments and analysis. Rawdevelop and go-pcddecode declare GPL-2.0-only, rawdecode ships the GPL version 2 license text, and GoYUI and photofilters use MIT. Settings use the [MIT-licensed go-yaml parser](https://pkg.go.dev/github.com/goccy/go-yaml@v1.19.2). Custom camera profiles and RAW fixtures are supplied locally because redistribution rights vary by file.

Both reference captures exported as 5472 × 3648, 16-bit sRGB PNG. The LX10 sample has SHA-256 `7c63ca645b22ce5914b3c223e44c6b18e293e0c3d052a1206636dfbfb6c9a65e`. Its RCD export peaked at about 650 MiB of process working set on Windows. The LX15 sample hash is `f4b82be409dda0112f650a9a880859f564d01cacba6a0a8ce0fc68cd5733fefa`. [Input fixtures and upstream validation](https://github.com/archeopternix/go-rawdecode/blob/3ead195df611ba34fcbf4131070c8401e2fa0888/docs/rw2-format.md)

Headless checks covered missing calibration, LX10 manual and neutral-region white balance, mixed batches, output collisions, JPEG export and import, YAML sidecar round trips, crop and rotation, source replacement, and cancellation at encoding. A Nikon D90 NEF was identified by content and reported as unsupported. [Nikon D90 fixture](https://raw.pixls.us/getfile.php/1325/nice/Nikon%20-%20D90%20-%2012bit%2012bit%20compressed%20%28Lossy%20%28type%202%29%29%20%283%3A2%29.NEF)

The LX10 and LX15 reference files each supplied a 1920 × 1280 embedded JPEG without calibration. The same LX10 preview opened from a copy with a truncated sensor payload, while sensor decoding failed. [Panasonic JpgFromRaw tag reference](https://www.chiark.greenend.org.uk/doc/libimage-exiftool-perl/html/TagNames/PanasonicRaw.html)
