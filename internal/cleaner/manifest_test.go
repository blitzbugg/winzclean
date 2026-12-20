package cleaner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/blitzbugg/winzclean/internal/analyzer"
)

func buildTestPlan(t *testing.T, root string) *Plan {
	t.Helper()

	plan, err := NewPlanner().Build(
		context.Background(),
		[]analyzer.Opportunity{
			testOpportunity(root),
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if plan.ValidatedCount != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}

	return plan
}

func createTestManifest(
	t *testing.T,
) (string, *Manifest) {

	t.Helper()

	root := createTestDirectory(t)

	writeTestFile(
		t,
		filepath.Join(root, "index.js"),
		1024,
	)

	plan := buildTestPlan(t, root)

	manifest, err := NewManifestBuilder().Build(
		context.Background(),
		plan,
	)

	if err != nil {
		t.Fatal(err)
	}

	return root, manifest
}

func TestManifestBuild(t *testing.T) {
	root := createTestDirectory(t)

	child := filepath.Join(root, "package")

	if err := os.Mkdir(child, 0755); err != nil {
		t.Fatal(err)
	}

	writeTestFile(
		t,
		filepath.Join(root, "index.js"),
		1024,
	)

	writeTestFile(
		t,
		filepath.Join(child, "index.js"),
		2048,
	)

	plan := buildTestPlan(t, root)

	manifest, err := NewManifestBuilder().Build(
		context.Background(),
		plan,
	)

	if err != nil {
		t.Fatal(err)
	}

	if manifest.TargetCount() != 1 {
		t.Fatal("unexpected target count")
	}

	if manifest.OperationCount() != 4 {
		t.Fatal("unexpected operation count")
	}

	target := manifest.Targets()[0]

	if target.LogicalBytes != 3072 {
		t.Fatal("unexpected logical size")
	}

	if target.Files != 2 || target.Dirs != 2 {
		t.Fatal("unexpected filesystem counts")
	}

	operations := target.Operations()

	if operations[len(operations)-1].Path != root {
		t.Fatal("root directory must be last")
	}

	for _, operation := range operations {
		if operation.Identity.FileIndex == 0 {
			t.Fatal("missing filesystem identity")
		}

		if _, err := os.Stat(operation.Path); err != nil {
			t.Fatal("manifest creation modified filesystem")
		}
	}
}

func TestManifestEncapsulation(t *testing.T) {
	root, manifest := createTestManifest(t)

	targets := manifest.Targets()
	targets[0].Path = `C:\Windows`

	operations := targets[0].Operations()
	operations[0].Path = `C:\Windows\System32`

	fresh := manifest.Targets()

	if fresh[0].Path != root {
		t.Fatal("manifest target was mutated")
	}

	if fresh[0].Operations()[0].Path ==
		`C:\Windows\System32` {

		t.Fatal("manifest operation was mutated")
	}

	// Also verify that Operations returns an
	// independent copy for the same target.
	target := fresh[0]
	copyOps := target.Operations()
	originalPath := copyOps[0].Path

	copyOps[0].Path = "modified"

	if target.Operations()[0].Path != originalPath {
		t.Fatal("operation accessor exposed backing slice")
	}
}

func TestManifestRejectsChangedSize(t *testing.T) {
	root := createTestDirectory(t)
	file := filepath.Join(root, "index.js")

	writeTestFile(t, file, 1024)

	plan := buildTestPlan(t, root)

	writeTestFile(t, file, 2048)

	_, err := NewManifestBuilder().Build(
		context.Background(),
		plan,
	)

	requireValidationError(
		t,
		err,
		"contents changed since planning",
	)
}

func TestManifestRejectsChangedIdentity(t *testing.T) {
	root := createTestDirectory(t)

	writeTestFile(
		t,
		filepath.Join(root, "index.js"),
		1024,
	)

	plan := buildTestPlan(t, root)

	// Keep the original object alive so its
	// filesystem identity cannot be reused.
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

	_, err := NewManifestBuilder().Build(
		context.Background(),
		plan,
	)

	requireValidationError(
		t,
		err,
		"target identity changed",
	)
}

func TestManifestRejectsNilPlan(t *testing.T) {
	_, err := NewManifestBuilder().Build(
		context.Background(),
		nil,
	)

	requireValidationError(t, err, "plan is nil")
}

func TestManifestRejectsEmptyPlan(t *testing.T) {
	_, err := NewManifestBuilder().Build(
		context.Background(),
		&Plan{},
	)

	requireValidationError(
		t,
		err,
		"no validated cleanup targets",
	)
}

func TestManifestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	_, err := NewManifestBuilder().Build(
		ctx,
		&Plan{},
	)

	requireValidationError(
		t,
		err,
		"context canceled",
	)
}

func TestManifestRejectsDuplicateTargets(t *testing.T) {
	root := createTestDirectory(t)

	writeTestFile(
		t,
		filepath.Join(root, "index.js"),
		1024,
	)

	plan := buildTestPlan(t, root)

	plan.Targets = append(
		plan.Targets,
		plan.Targets[0],
	)

	_, err := NewManifestBuilder().Build(
		context.Background(),
		plan,
	)

	requireValidationError(
		t,
		err,
		"overlapping manifest targets",
	)
}

func TestManifestRejectsForgedClassification(t *testing.T) {
	root := createTestDirectory(t)

	writeTestFile(
		t,
		filepath.Join(root, "index.js"),
		1024,
	)

	plan := buildTestPlan(t, root)

	plan.Targets[0].RuleID = "cache.python-bytecode"

	_, err := NewManifestBuilder().Build(
		context.Background(),
		plan,
	)

	requireValidationError(
		t,
		err,
		"classification is ineligible",
	)
}

func TestManifestIgnoresRejectedTargets(t *testing.T) {
	root := createTestDirectory(t)

	writeTestFile(
		t,
		filepath.Join(root, "index.js"),
		1024,
	)

	plan := buildTestPlan(t, root)

	plan.Targets = append(
		plan.Targets,
		Target{
			Path:   `C:\Windows`,
			Status: StatusRejected,
		},
		Target{
			Path:   `C:\cache`,
			Status: StatusRecommendation,
		},
	)

	manifest, err := NewManifestBuilder().Build(
		context.Background(),
		plan,
	)

	if err != nil {
		t.Fatal(err)
	}

	if manifest.TargetCount() != 1 {
		t.Fatal("ineligible target entered manifest")
	}
}
