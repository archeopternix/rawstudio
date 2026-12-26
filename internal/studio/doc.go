// Package studio opens photographs, develops RAW sensor data and applies
// full-resolution edits for the desktop editor.
//
// DevelopBase supplies the native image for canvas previews. ExportHistory
// develops the original at final quality and replays the queued edits.
// It publishes a single sRGB JPEG or 16-bit PNG without overwriting an
// existing file. External camera calibrations are read only on request.
package studio
