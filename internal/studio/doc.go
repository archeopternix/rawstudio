// Package studio opens photographs, develops RAW sensor data and applies
// full-resolution edits for the desktop editor.
//
// DevelopBase supplies the native image for canvas previews. ExportHistory
// develops the original at final quality and replays the queued edits.
// It publishes a single sRGB JPEG or 16-bit PNG without overwriting an
// existing file. External camera calibrations are read only on request.
// For RAW input, CalibrationFor retains a matching profile or selects a
// supported LX default. Development uses the capture's sensor levels and
// matrix profile. Developed RGB inputs bypass camera calibration.
//
// # Sky detection and replay
//
// SkyMask.DetectEdits replays applied edits at native resolution before
// sampling a normalized rectangle. Detect compares relative luminance and
// CIE 1976 u′, v′ chromaticity with the sample. A noise floor and an upper
// bound on sample spread limit the effect of flat or mixed samples.
// Deep shadows are rejected even when their chromaticity matches.
//
// HorizonAuto tracks a dark ridge and can discard an unreliable line or
// a foliage boundary. HorizonManual uses a normalized height. HorizonOff
// removes the boundary. By default only matching pixels connected to the
// sample survive. Enclosed admits disconnected matches too. Reasons records
// the classification before feathering so Refeather can reuse it.
//
// Parts keeps separate Image and Sky results. A Gray16 value of zero selects
// Image, 65535 selects Sky and intermediate values interpolate RGBA channels.
// Scale uses nearest-neighbor sampling for hard masks and approximate bilinear
// interpolation for feathered masks. Geometry transforms both branches and
// the mask together. Removing the mask keeps the Image branch.
package studio
