package analyzer

import (
	"testing"

	"github.com/blitzbugg/winzclean/internal/scanner"
)

func TestDiscoveryReport(t *testing.T) {
	setupCacheEnvironment(t)

	engine := NewDiscoveryEngine()

	result := &scanner.Result{
		Path:       `D:\`,
		TotalBytes: 10000,
		Complete:   true,

		Entries: []scanner.Entry{
			{
				Name:  ".pnpm-store",
				Path:  `D:\.pnpm-store`,
				Size:  3000,
				IsDir: true,
			},
			{
				Name:  "node_modules",
				Path:  `D:\node_modules`,
				Size:  2000,
				IsDir: true,
			},
			{
				Name:  "Windows",
				Path:  `D:\Windows`,
				Size:  1000,
				IsDir: true,
			},
			{
				Name:  "SteamLibrary",
				Path:  `D:\SteamLibrary`,
				Size:  2500,
				IsDir: true,
			},
			{
				Name:  "custom",
				Path:  `D:\custom`,
				Size:  1500,
				IsDir: true,
			},
		},
	}

	report, err := engine.Discover(result)

	if err != nil {
		t.Fatal(err)
	}

	if report.TotalBytes != 10000 {
		t.Fatal("incorrect total bytes")
	}

	if report.OpportunityBytes != 5000 {
		t.Fatal("incorrect opportunity bytes")
	}

	if report.ProtectedBytes != 1000 {
		t.Fatal("incorrect protected bytes")
	}

	if report.RecognizedBytes != 2500 {
		t.Fatal("incorrect recognized bytes")
	}

	if report.UnknownBytes != 1500 {
		t.Fatal("incorrect unknown bytes")
	}

	if report.OpportunityCount() != 2 {
		t.Fatal("expected two opportunities")
	}

	if report.OpportunityPercentage() != 50 {
		t.Fatal("expected 50 percent")
	}

	if report.TotalEntries != 5 {
		t.Fatal("incorrect entry count")
	}

	if report.ProtectedEntries != 1 ||
		report.RecognizedEntries != 1 ||
		report.UnknownEntries != 1 {

		t.Fatal("incorrect category counts")
	}

	total := report.OpportunityBytes +
		report.ProtectedBytes +
		report.RecognizedBytes +
		report.UnknownBytes

	if total != report.TotalBytes {
		t.Fatal("accounting invariant failed")
	}

	if report.Opportunities[0].LogicalBytes != 3000 {
		t.Fatal("opportunities are not sorted")
	}

	if !report.ScanComplete {
		t.Fatal("expected complete scan")
	}
}

func TestDiscoveryMethods(t *testing.T) {
	tests := []struct {
		rule string
		want CleanupMethod
	}{
		{"cache.npm", MethodToolManaged},
		{"cache.pnpm", MethodToolManaged},
		{"cache.go-build", MethodToolManaged},
		{"cache.browser.chrome", MethodAppManaged},
		{"cache.browser.brave", MethodAppManaged},
		{"cache.vscode", MethodAppManaged},
		{"temporary.user", MethodWindows},
		{"developer.node-modules", MethodManualReview},
		{"cache.maven", MethodManualReview},
		{"cache.cargo-git", MethodManualReview},
	}

	for _, tt := range tests {
		t.Run(tt.rule, func(t *testing.T) {
			method, supported := cleanupMethod(tt.rule)

			if !supported {
				t.Fatal("expected supported rule")
			}

			if method != tt.want {
				t.Errorf(
					"method = %q, want %q",
					method,
					tt.want,
				)
			}
		})
	}
}

func TestDiscoveryProtection(t *testing.T) {
	setupCacheEnvironment(t)

	engine := NewDiscoveryEngine()

	result := &scanner.Result{
		Path:       `D:\Windows`,
		TotalBytes: 5000,
		Complete:   true,

		Entries: []scanner.Entry{
			{
				Name:  ".pnpm-store",
				Path:  `D:\Windows\.pnpm-store`,
				Size:  5000,
				IsDir: true,
			},
		},
	}

	report, err := engine.Discover(result)

	if err != nil {
		t.Fatal(err)
	}

	if report.OpportunityCount() != 0 {
		t.Fatal("protected cache became opportunity")
	}

	if report.ProtectedBytes != 5000 {
		t.Fatal("protected bytes not recorded")
	}
}

func TestDiscoveryPartialScan(t *testing.T) {
	setupCacheEnvironment(t)

	engine := NewDiscoveryEngine()

	result := &scanner.Result{
		Path:       `D:\projects`,
		TotalBytes: 1000,
		Complete:   false,
		Skipped:    3,

		Entries: []scanner.Entry{
			{
				Name:  "node_modules",
				Path:  `D:\projects\node_modules`,
				Size:  1000,
				IsDir: true,
			},
		},
	}

	report, err := engine.Discover(result)

	if err != nil {
		t.Fatal(err)
	}

	if report.ScanComplete {
		t.Fatal("partial scan marked complete")
	}

	if report.Skipped != 3 {
		t.Fatal("skipped count not preserved")
	}

	if report.OpportunityBytes != 1000 {
		t.Fatal("observed size not preserved")
	}
}

func TestDiscoveryEmptyScan(t *testing.T) {
	setupCacheEnvironment(t)

	engine := NewDiscoveryEngine()

	report, err := engine.Discover(
		&scanner.Result{
			Path:     `D:\empty`,
			Complete: true,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if report.TotalBytes != 0 {
		t.Fatal("expected zero bytes")
	}

	if report.OpportunityCount() != 0 {
		t.Fatal("expected zero opportunities")
	}

	if report.OpportunityPercentage() != 0 {
		t.Fatal("expected zero percent")
	}
}

func TestDiscoveryExcludesEmptyCache(t *testing.T) {
	setupCacheEnvironment(t)

	engine := NewDiscoveryEngine()

	result := &scanner.Result{
		Path:     `D:\projects`,
		Complete: true,

		Entries: []scanner.Entry{
			{
				Name:  "node_modules",
				Path:  `D:\projects\node_modules`,
				Size:  0,
				IsDir: true,
			},
		},
	}

	report, err := engine.Discover(result)

	if err != nil {
		t.Fatal(err)
	}

	if report.OpportunityCount() != 0 {
		t.Fatal("empty cache became opportunity")
	}

	if report.RecognizedEntries != 1 {
		t.Fatal("empty cache classification was lost")
	}
}

func TestDiscoveryInvalidResults(t *testing.T) {
	setupCacheEnvironment(t)

	engine := NewDiscoveryEngine()

	tests := []struct {
		name   string
		result *scanner.Result
	}{
		{
			name:   "nil result",
			result: nil,
		},
		{
			name: "invalid root",
			result: &scanner.Result{
				Path: `relative\path`,
			},
		},
		{
			name: "duplicate entry",
			result: &scanner.Result{
				Path:       `D:\`,
				TotalBytes: 200,
				Entries: []scanner.Entry{
					{
						Path: `D:\node_modules`,
						Size: 100,
					},
					{
						Path: `d:\NODE_MODULES`,
						Size: 100,
					},
				},
			},
		},
		{
			name: "overlapping entries",
			result: &scanner.Result{
				Path:       `D:\`,
				TotalBytes: 150,
				Entries: []scanner.Entry{
					{
						Path:  `D:\project`,
						Size:  100,
						IsDir: true,
					},
					{
						Path:  `D:\project\node_modules`,
						Size:  50,
						IsDir: true,
					},
				},
			},
		},
		{
			name: "unrelated entry",
			result: &scanner.Result{
				Path:       `D:\projects`,
				TotalBytes: 100,
				Entries: []scanner.Entry{
					{
						Path: `C:\Windows`,
						Size: 100,
					},
				},
			},
		},
		{
			name: "root as entry",
			result: &scanner.Result{
				Path:       `D:\`,
				TotalBytes: 100,
				Entries: []scanner.Entry{
					{
						Path: `D:\`,
						Size: 100,
					},
				},
			},
		},
		{
			name: "invalid entry path",
			result: &scanner.Result{
				Path:       `D:\`,
				TotalBytes: 100,
				Entries: []scanner.Entry{
					{
						Path: `D:\test.`,
						Size: 100,
					},
				},
			},
		},
		{
			name: "incorrect total",
			result: &scanner.Result{
				Path:       `D:\`,
				TotalBytes: 500,
				Entries: []scanner.Entry{
					{
						Path: `D:\test`,
						Size: 100,
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := engine.Discover(tt.result)

			if err == nil {
				t.Fatal("expected discovery error")
			}
		})
	}
}

func TestOpportunityEligibility(t *testing.T) {
	base := Assessment{
		Entry: scanner.Entry{
			Path:  `D:\node_modules`,
			Size:  1000,
			IsDir: true,
		},
		Classification: Classification{
			RuleID:     "developer.node-modules",
			Category:   CategoryDependency,
			Risk:       RiskModerate,
			Recognized: true,
		},
		EffectiveRisk: RiskModerate,
	}

	tests := []struct {
		name   string
		change func(*Assessment)
		want   bool
	}{
		{
			"valid opportunity",
			func(a *Assessment) {},
			true,
		},
		{
			"protected",
			func(a *Assessment) {
				a.Protection.Blocked = true
			},
			false,
		},
		{
			"unknown",
			func(a *Assessment) {
				a.Classification.Recognized = false
			},
			false,
		},
		{
			"high risk",
			func(a *Assessment) {
				a.EffectiveRisk = RiskHigh
			},
			false,
		},
		{
			"unknown risk",
			func(a *Assessment) {
				a.EffectiveRisk = RiskUnknown
			},
			false,
		},
		{
			"regular file",
			func(a *Assessment) {
				a.Entry.IsDir = false
			},
			false,
		},
		{
			"empty directory",
			func(a *Assessment) {
				a.Entry.Size = 0
			},
			false,
		},
		{
			"unsupported rule",
			func(a *Assessment) {
				a.Classification.RuleID = "cache.future"
			},
			false,
		},
		{
			"application",
			func(a *Assessment) {
				a.Classification.Category = CategoryApplication
			},
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assessment := base

			tt.change(&assessment)

			got := isCleanupOpportunity(assessment)

			if got != tt.want {
				t.Errorf(
					"eligible = %v, want %v",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestOpportunitySorting(t *testing.T) {
	entries := []Opportunity{
		{Path: `D:\small`, LogicalBytes: 100},
		{Path: `D:\large`, LogicalBytes: 1000},
		{Path: `D:\medium-b`, LogicalBytes: 500},
		{Path: `D:\medium-a`, LogicalBytes: 500},
	}

	sortOpportunities(entries)

	expected := []string{
		`D:\large`,
		`D:\medium-a`,
		`D:\medium-b`,
		`D:\small`,
	}

	for i, path := range expected {
		if entries[i].Path != path {
			t.Errorf(
				"position %d: got %q, want %q",
				i,
				entries[i].Path,
				path,
			)
		}
	}
}
