// Command rawstudio runs the Windows-first GoRAW Studio desktop and its
// headless exporter.
//
// # Desktop workflow
//
// Open one image with Ctrl+O, drag and drop, or a command-line path.
// Exposure edits stay in memory and are unavailable to headless export.
//
// # Headless workflow
//
// Use -export with one or more source paths. Use -calibration for RAW,
// -project for project sidecars, and -export-preset for saved output settings.
// Explicit export flags override fields from the preset. The remaining
// options are listed by rawstudio -help.
package main
