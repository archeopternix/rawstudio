// Package gui implements the GoRAW Studio desktop.
//
// # Desktop workflow
//
// Open an image with Ctrl+O, drag and drop, or a startup path.
// Apply commits the active filter to in-memory history. Desktop export replays
// that history on the full-resolution image.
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
// # Auto Restore
//
// Auto measures noise at native resolution and estimates global corrections
// on the applied preview. An active sky mask excludes sky from analysis.
// The desktop disables automatic frame exclusion and limits the estimator
// to one EV. Local corrections use the intermediate preview and noise
// measurements. Saved preferences can change which steps run and their values.
// The worker prepares the whole sequence before publishing it. Cancellation
// discards the sequence. Each committed correction has its own history entry.
//
// Saving edits writes the source dimensions, selected branch and applied
// steps through the history cursor to a .rawstudio.json sidecar. Pending
// adjustments and the redo branch are omitted.
package gui
