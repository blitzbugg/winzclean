package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blitzbugg/winzclean/internal/scanner"
	"github.com/blitzbugg/winzclean/internal/windows"
	"github.com/spf13/cobra"
)

func runReleaseCLI(cmd *cobra.Command, args ...string) (string, error) {
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(append([]string{}, args...))
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	err := cmd.Execute()
	return out.String(), err
}

func TestCLIReleaseScanValidation(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"missing path", nil, ""},
		{"extra argument", []string{".", "extra"}, ""},
		{"blank path", []string{" "}, "path cannot be empty"},
		{"negative limit", []string{".", "--limit", "-1"}, "limit cannot be negative"},
		{"zero workers", []string{".", "--workers", "0"}, "workers must be between 1 and 128"},
		{"excess workers", []string{".", "--workers", "129"}, "workers must be between 1 and 128"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runReleaseCLI(newScanCommand(), tt.args...)
			if err == nil || (tt.want != "" && !strings.Contains(err.Error(), tt.want)) {
				t.Fatalf("unexpected validation result: %v", err)
			}
			if strings.Contains(out, "Scanning ") {
				t.Fatal("invalid request was announced as a scan")
			}
		})
	}
}

func TestCLIReleaseScanReadOnlyAndLimits(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "alpha.bin")
	second := filepath.Join(root, "beta.bin")

	for _, f := range []struct {
		path string
		size int
	}{{first, 1024}, {second, 2048}} {
		if err := os.WriteFile(f.path, make([]byte, f.size), 0600); err != nil {
			t.Fatal(err)
		}
	}

	for _, tt := range []struct {
		limit     string
		showAlpha bool
		shown     string
	}{{"1", false, "Showing 1 of 2 entries"}, {"0", true, "Showing 2 of 2 entries"}} {
		out, err := runReleaseCLI(newScanCommand(), root, "--workers", "1", "--limit", tt.limit)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, tt.shown) ||
			!strings.Contains(out, "3.00 KiB (logical)") ||
			!strings.Contains(out, "beta.bin") ||
			strings.Contains(out, "alpha.bin") != tt.showAlpha ||
			!strings.Contains(out, "No files modified.") {
			t.Fatalf("unexpected scan output:\n%s", out)
		}
	}

	for _, f := range []struct {
		path string
		size int
	}{{first, 1024}, {second, 2048}} {
		data, err := os.ReadFile(f.path)
		if err != nil || !bytes.Equal(data, make([]byte, f.size)) {
			t.Fatalf("fixture changed: %s: %v", f.path, err)
		}
	}
}

func TestCLIReleaseMissingScanPath(t *testing.T) {
	out, err := runReleaseCLI(newScanCommand(), filepath.Join(t.TempDir(), "missing"))
	if err == nil {
		t.Fatal("missing scan path returned success")
	}
	if strings.Contains(out, "Scan completed successfully.") {
		t.Fatal("failed scan was reported as successful")
	}
}

func TestCLIReleaseScanOutcomeMessages(t *testing.T) {
	tests := []struct {
		name     string
		complete bool
		err      error
		message  string
	}{
		{"complete", true, nil, "Scan completed successfully."},
		{"partial", false, nil, "Partial scan:"},
		{"cancelled", false, context.Canceled, "Scan cancelled; results are incomplete."},
		{"timeout", false, context.DeadlineExceeded, "Scan timed out; results are incomplete."},
		{"error", false, errors.New("scan interrupted"), "Scan stopped with an error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			renderScanResult(&out, &scanner.Result{Complete: tt.complete}, 0, tt.err)
			got := out.String()
			if !strings.Contains(got, tt.message) {
				t.Fatalf("unexpected scan status: %s", got)
			}
			if (!tt.complete || tt.err != nil) && strings.Contains(got, "Scan completed successfully.") {
				t.Fatal("incomplete scan reported success")
			}
		})
	}
}

func TestCLIReleaseScanDiagnosticsBounded(t *testing.T) {
	result := &scanner.Result{Complete: false, Skipped: 20}

	for i := 0; i < 8; i++ {
		result.Errors = append(result.Errors, scanner.ScanError{
			Path:    `D:\fixture`,
			Message: "test-error",
		})
	}
	var out bytes.Buffer
	renderScanResult(&out, result, 0, nil)

	if !strings.Contains(out.String(), "Recorded errors (5 of 8 shown)") ||
		strings.Count(out.String(), "test-error") != 5 {
		t.Fatalf("unexpected diagnostics: %s", out.String())
	}
}

func TestCLIReleaseDrivesRejectArguments(t *testing.T) {
	_, err := runReleaseCLI(newDrivesCommand(), "unexpected")
	if err == nil {
		t.Fatal("drives accepted an unexpected argument")
	}
}

func TestCLIReleaseUnavailableDrives(t *testing.T) {
	var out bytes.Buffer
	renderDrives(&out, []windows.Drive{
		{Path: `X:\`, Error: "device not ready"},
		{Path: `Y:\`},
		{Path: `Z:\`, TotalBytes: 1024, FreeBytes: 512, UsedBytes: 512},
	})
	got := out.String()
	for _, want := range []string{
		"Unavailable: device not ready",
		"Capacity unavailable",
		"Unknown filesystem",
		"3 drives detected",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
}

func TestCLIReleaseTerminalText(t *testing.T) {
	if got := terminalText(`D:\café\日本語`); got != `D:\café\日本語` {
		t.Fatal("ordinary Unicode path was altered")
	}
	got := terminalText("bad\x1b[2J\n\u202ename")
	for _, unsafe := range []string{"\x1b", "\n", "\u202e"} {
		if strings.Contains(got, unsafe) {
			t.Fatalf("unsafe terminal character survived: %q", got)
		}
	}
}
