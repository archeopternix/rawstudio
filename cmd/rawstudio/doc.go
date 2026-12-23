// Command rawstudio runs the Windows-first GoRAW Studio desktop and its
// headless exporter.
//
// # Desktop workflow
//
// Open one image or its editable .metadata.json with Ctrl+O, drag and drop,
// or a command-line path.
// Apply commits the active filter to in-memory history. Desktop export replays
// that history on the full-resolution image. Headless export uses saved settings.
//
// # Desktop architecture
//
// The GoYUI shell uses separate Develop and Export routes, a 76 px filter
// rail and a 304 px parameter panel. The history area collapses from 160
// to 24 px without changing the canvas. Filter modules separate the desktop
// panels from the processing registry through filter/api.
//
// DevelopBase supplies the oriented image. Preview processing reduces it
// in linear RGB to fit the canvas and reuses the result until the layout
// changes. Slider gestures update readouts immediately and render on release.
// The status bar reports work immediately. After 150 ms the spinner captures
// input until completion. Only the current generation can publish frames.
// Before shows the last applied frame. The original source is available
// separately. Explicit native inspection never replaces the editing buffers.
//
// Each Apply appends an ordered settings snapshot. Navigation replays edits
// from the closest available preceding frame, then
// publishes only the requested position. The 64 MiB history cache stores
// display frames. The original source and ordered edit descriptions remain
// available for full-resolution export even when a frame is evicted.
// Exports run one at a time on a separate queue. Each captures the applied
// history and output options at submission. Back resumes editing and New
// clears the canvas. Escape cancels only the active export on either page.
//
// Editable metadata retains the complete log and its cursor. Opening it
// validates the source and settings and replays the active prefix before
// replacing the current document. The original image remains external.
//
// # Headless workflow
//
// Use -export with one or more source paths. Use -calibration for custom RAW profiles,
// -project for project sidecars, and -export-preset for saved output settings.
// Explicit export flags override fields from the preset. The remaining
// options are listed by rawstudio -help.
package main
