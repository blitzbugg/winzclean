package cleaner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/blitzbugg/winzclean/internal/analyzer"
)

func TestDryRunUnchangedFilesystem(t *testing.T) {
	root, manifest := createTestManifest(t)

	report, err := NewDryRunner().Run(
		context.Background(),
		manifest,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !report.AllVerified() {
		t.Fatalf("unexpected report: %+v", report)
	}

	if report.PlannedBytes != 1024 {
		t.Fatal("incorrect planned logical size")
	}

	if report.PlannedFiles != 1 ||
		report.PlannedDirs != 1 ||
		report.PlannedOperations != 2 {

		t.Fatal("incorrect planned operation counts")
	}

	if report.DeletedFiles != 0 ||
		report.DeletedDirs != 0 ||
		report.ReclaimedBytes != 0 {

		t.Fatal("dry run reported actual modifications")
	}

	data, err := os.ReadFile(
		filepath.Join(root, "index.js"),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(data) != 1024 {
		t.Fatal("dry run modified file size")
	}

	for _, value := range data {
		if value != 0 {
			t.Fatal("dry run modified file content")
		}
	}
}

func requireRejectedReport(
	t *testing.T,
	manifest *Manifest,
	reason string,
) {

	t.Helper()

	report, err := NewDryRunner().Run(
		context.Background(),
		manifest,
	)

	if err != nil {
		t.Fatal(err)
	}

	if report.RejectedTargets != 1 ||
		report.VerifiedTargets != 0 ||
		report.AllVerified() {

		t.Fatalf("unsafe report: %+v", report)
	}

	if report.PlannedBytes != 0 ||
		report.PlannedOperations != 0 ||
		report.DeletedFiles != 0 ||
		report.DeletedDirs != 0 ||
		report.ReclaimedBytes != 0 {

		t.Fatal("rejected target contributed operations")
	}

	requireValidationError(
		t,
		fmt.Errorf("%s", report.Targets[0].Reason),
		reason,
	)
}

func TestDryRunFileAdded(t *testing.T) {
	root, manifest := createTestManifest(t)

	writeTestFile(
		t,
		filepath.Join(root, "new.js"),
		512,
	)

	requireRejectedReport(
		t,
		manifest,
		"object count changed",
	)
}

func TestDryRunFileRemoved(t *testing.T) {
	root, manifest := createTestManifest(t)

	if err := os.Remove(
		filepath.Join(root, "index.js"),
	); err != nil {
		t.Fatal(err)
	}

	requireRejectedReport(
		t,
		manifest,
		"no non-empty file content",
	)
}

func TestDryRunFileRenamed(t *testing.T) {
	root, manifest := createTestManifest(t)

	if err := os.Rename(
		filepath.Join(root, "index.js"),
		filepath.Join(root, "renamed.js"),
	); err != nil {
		t.Fatal(err)
	}

	requireRejectedReport(
		t,
		manifest,
		"filesystem path changed",
	)
}

func TestDryRunFileSizeChanged(t *testing.T) {
	root, manifest := createTestManifest(t)

	writeTestFile(
		t,
		filepath.Join(root, "index.js"),
		2048,
	)

	requireRejectedReport(
		t,
		manifest,
		"logical size changed",
	)
}

func TestDryRunSameSizeModification(t *testing.T) {
	root, manifest := createTestManifest(t)

	file := filepath.Join(root, "index.js")

	data := make([]byte, 1024)
	data[0] = 42

	if err := os.WriteFile(
		file,
		data,
		0600,
	); err != nil {
		t.Fatal(err)
	}

	// Explicit timestamp change avoids dependence
	// on filesystem timestamp resolution.
	modified := time.Now().Add(-time.Hour)

	if err := os.Chtimes(
		file,
		modified,
		modified,
	); err != nil {
		t.Fatal(err)
	}

	requireRejectedReport(
		t,
		manifest,
		"last-write timestamp changed",
	)
}

func TestDryRunFileIdentityChanged(t *testing.T) {
	root, manifest := createTestManifest(t)

	file := filepath.Join(root, "index.js")

	// Preserve the old file outside the target.
	original := filepath.Join(
		filepath.Dir(root),
		"original.js",
	)

	if err := os.Rename(file, original); err != nil {
		t.Fatal(err)
	}

	writeTestFile(t, file, 1024)

	requireRejectedReport(
		t,
		manifest,
		"filesystem identity changed",
	)
}

func TestDryRunTargetIdentityChanged(t *testing.T) {
	root, manifest := createTestManifest(t)

	if err := os.Rename(
		root,
		root+"-original",
	); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}

	writeTestFile(
		t,
		filepath.Join(root, "index.js"),
		1024,
	)

	requireRejectedReport(
		t,
		manifest,
		"target identity changed",
	)
}

func TestDryRunJunctionIntroduced(t *testing.T) {
	root, manifest := createTestManifest(t)

	external := canonicalTempDir(t)

	sentinel := filepath.Join(external, "keep.txt")

	writeTestFile(t, sentinel, 2048)

	createTestJunction(
		t,
		filepath.Join(root, "redirected"),
		external,
	)

	requireRejectedReport(
		t,
		manifest,
		"reparse point detected",
	)

	data, err := os.ReadFile(sentinel)

	if err != nil || len(data) != 2048 {
		t.Fatal("external sentinel was modified")
	}
}

func TestDryRunHardLinkIntroduced(t *testing.T) {
	root, manifest := createTestManifest(t)

	if err := os.Link(
		filepath.Join(root, "index.js"),
		filepath.Join(root, "linked.js"),
	); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}

	requireRejectedReport(
		t,
		manifest,
		"multiple hard links detected",
	)
}

func TestDryRunNilManifest(t *testing.T) {
	_, err := NewDryRunner().Run(
		context.Background(),
		nil,
	)

	requireValidationError(
		t,
		err,
		"manifest is nil",
	)
}

func TestDryRunEmptyManifest(t *testing.T) {
	_, err := NewDryRunner().Run(
		context.Background(),
		&Manifest{},
	)

	requireValidationError(
		t,
		err,
		"manifest is empty",
	)
}

func TestDryRunCancelled(t *testing.T) {
	_, manifest := createTestManifest(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	_, err := NewDryRunner().Run(ctx, manifest)

	requireValidationError(
		t,
		err,
		"context canceled",
	)
}

func TestDryRunMixedTargets(t *testing.T) {
	first := createTestDirectory(t)
	second := createTestDirectory(t)

	writeTestFile(
		t,
		filepath.Join(first, "index.js"),
		1024,
	)

	writeTestFile(
		t,
		filepath.Join(second, "index.js"),
		2048,
	)

	plan, err := NewPlanner().Build(
		context.Background(),
		[]analyzer.Opportunity{
			testOpportunity(first),
			testOpportunity(second),
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	manifest, err := NewManifestBuilder().Build(
		context.Background(),
		plan,
	)

	if err != nil {
		t.Fatal(err)
	}

	writeTestFile(
		t,
		filepath.Join(second, "new.js"),
		512,
	)

	report, err := NewDryRunner().Run(
		context.Background(),
		manifest,
	)

	if err != nil {
		t.Fatal(err)
	}

	if report.VerifiedTargets != 1 ||
		report.RejectedTargets != 1 {

		t.Fatalf("unexpected report: %+v", report)
	}

	if report.AllVerified() {
		t.Fatal("mixed report marked fully verified")
	}

	if report.PlannedBytes != 1024 {
		t.Fatal("rejected target contributed bytes")
	}
}
