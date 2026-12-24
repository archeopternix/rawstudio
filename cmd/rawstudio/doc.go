// Command rawstudio runs the Windows-first GoRAW Studio desktop and its
// headless exporter.
//
// # Headless workflow
//
// Use -export with one or more source paths. Use -calibration for custom RAW profiles,
// -project for project sidecars, and -export-preset for saved output settings.
// Explicit export flags override fields from the preset. The remaining
// options are listed by rawstudio -help.
package main
