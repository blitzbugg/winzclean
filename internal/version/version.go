// Package version provides the shared WinzClean build version.
package version

// Current contains the version without a leading v.
// Release builds override it using the Go linker's -X flag.
var Current = "0.1.0-dev"
