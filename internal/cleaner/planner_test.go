package cleaner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/blitzbugg/winzclean/internal/analyzer"
)

func testOpportunity(path string) analyzer.Opportunity {
	return analyzer.Opportunity{
		Path:         path,
		Name:         "Node.js dependencies",
		RuleID:       "developer.node-modules",
		Category:     analyzer.CategoryDependency,
		Risk:         analyzer.RiskModerate,
		LogicalBytes: 999999,
		Method:       analyzer.MethodManualReview,
	}
}

func TestPlannerValidTarget(t *testing.T) {
	root := createTestDirectory(t)

	file := filepath.Join(root, "index.js")

	writeTestFile(t, file, 4096)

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

	if plan.ValidatedBytes != 4096 {
		t.Fatal("planner trusted stale scan size")
	}

	if !plan.HasValidatedTargets() {
		t.Fatal("missing validated target")
	}

	if _, err := os.Stat(file); err != nil {
		t.Fatal("planning modified filesystem")
	}
}

func TestPlannerProtectedTarget(t *testing.T) {
	plan, err := NewPlanner().Build(
		context.Background(),
		[]analyzer.Opportunity{
			testOpportunity(
				`D:\Windows\node_modules`,
			),
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if plan.RejectedCount != 1 {
		t.Fatal("protected target accepted")
	}

	if plan.ValidatedBytes != 0 {
		t.Fatal("protected bytes counted")
	}
}

func TestPlannerUnknownTarget(t *testing.T) {
	root := filepath.Join(
		canonicalTempDir(t),
		"unknown",
	)

	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}

	plan, err := NewPlanner().Build(
		context.Background(),
		[]analyzer.Opportunity{
			testOpportunity(root),
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if plan.RejectedCount != 1 {
		t.Fatal("unknown storage accepted")
	}
}

func TestPlannerDuplicateTargets(t *testing.T) {
	root := createTestDirectory(t)

	plan, err := NewPlanner().Build(
		context.Background(),
		[]analyzer.Opportunity{
			testOpportunity(root),
			testOpportunity(root),
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if plan.RejectedCount != 2 {
		t.Fatal("duplicate targets accepted")
	}
}

func TestPlannerOverlappingTargets(t *testing.T) {
	root := createTestDirectory(t)

	child := filepath.Join(
		root,
		"package",
		"node_modules",
	)

	plan, err := NewPlanner().Build(
		context.Background(),
		[]analyzer.Opportunity{
			testOpportunity(root),
			testOpportunity(child),
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if plan.RejectedCount != 2 {
		t.Fatal("overlapping targets accepted")
	}
}

func TestPlannerRecommendationOnly(t *testing.T) {
	path := filepath.Join(
		canonicalTempDir(t),
		".pnpm-store",
	)

	opportunity := analyzer.Opportunity{
		Path:         path,
		Name:         "pnpm package store",
		RuleID:       "cache.pnpm",
		Category:     analyzer.CategoryCache,
		Risk:         analyzer.RiskModerate,
		LogicalBytes: 4096,
		Method:       analyzer.MethodToolManaged,
	}

	plan, err := NewPlanner().Build(
		context.Background(),
		[]analyzer.Opportunity{opportunity},
	)

	if err != nil {
		t.Fatal(err)
	}

	if plan.RecommendationCount != 1 {
		t.Fatal("expected recommendation-only target")
	}

	if plan.HasValidatedTargets() {
		t.Fatal("tool-managed cache became direct target")
	}
}

func TestPlannerEmptyDirectory(t *testing.T) {
	root := createTestDirectory(t)

	plan, err := NewPlanner().Build(
		context.Background(),
		[]analyzer.Opportunity{
			testOpportunity(root),
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if plan.RejectedCount != 1 {
		t.Fatal("empty target accepted")
	}
}

func TestPlannerClassificationChanged(t *testing.T) {
	root := createTestDirectory(t)

	opportunity := testOpportunity(root)
	opportunity.RuleID = "cache.python-bytecode"

	plan, err := NewPlanner().Build(
		context.Background(),
		[]analyzer.Opportunity{opportunity},
	)

	if err != nil {
		t.Fatal(err)
	}

	if plan.RejectedCount != 1 {
		t.Fatal("classification mismatch accepted")
	}
}

func TestPlannerUnexpectedMethod(t *testing.T) {
	root := createTestDirectory(t)

	opportunity := testOpportunity(root)
	opportunity.Method = analyzer.MethodToolManaged

	plan, err := NewPlanner().Build(
		context.Background(),
		[]analyzer.Opportunity{opportunity},
	)

	if err != nil {
		t.Fatal(err)
	}

	if plan.RejectedCount != 1 {
		t.Fatal("unexpected method accepted")
	}
}

func TestPlannerCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	_, err := NewPlanner().Build(ctx, nil)

	if err == nil {
		t.Fatal("cancelled planning succeeded")
	}
}

func TestPlannerEmptyPlan(t *testing.T) {
	plan, err := NewPlanner().Build(
		context.Background(),
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	if plan.TotalTargets != 0 ||
		plan.HasValidatedTargets() {

		t.Fatal("unexpected non-empty plan")
	}
}

func TestPathsOverlap(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{`D:\cache`, `D:\cache`, true},
		{`D:\CACHE`, `d:\cache`, true},
		{`D:\cache`, `D:\cache\child`, true},
		{`D:\cache\child`, `D:\cache`, true},
		{`D:\cache`, `D:\cache-backup`, false},
		{`D:\cache`, `C:\cache`, false},
		{`D:\cache`, `D:\other`, false},
	}

	for _, tt := range tests {
		if got := pathsOverlap(tt.a, tt.b); got != tt.want {
			t.Errorf(
				"pathsOverlap(%q, %q) = %v; want %v",
				tt.a,
				tt.b,
				got,
				tt.want,
			)
		}
	}
}
