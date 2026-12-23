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
// DevelopBase supplies the oriented image. Preview processing uses linear
// RGB proxies with long edges up to 1024 px for drafts and 2560 px for
// the detailed view. The worker coalesces drag updates and cancels superseded
// work. Only the current generation can publish frames on the UI thread.
// Split comparison aligns spatial edits. Side-by-side keeps an independent
// original. Moving the divider changes clipping without rerunning filters.
//
// Each Apply appends an ordered settings snapshot. Navigation replays edits
// from the closest available preceding frame, rebuilding the draft and
// publishing only the requested position. The 64 MiB history cache stores
// display frames. The original source and ordered edit descriptions remain
// available for full-resolution export even when a frame is evicted.
// Export uses an independent cancellation context inside the worker so
// cancellation can still deliver its cleanup callback.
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
