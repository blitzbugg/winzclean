package analyzer

import (
	"fmt"
	"github.com/blitzbugg/winzclean/internal/scanner"
	"math"
	"path/filepath"
	"slices"
	"time"
)

type DiscoveryEngine struct {
	analyzer *Analyzer
}

func NewDiscoveryEngine() *DiscoveryEngine {
	return &DiscoveryEngine{
		analyzer: NewAnalyzer(),
	}
}

func (d *DiscoveryEngine) Discover(
	result *scanner.Result,
) (*DiscoveryReport, error) {

	if result == nil {
		return nil, fmt.Errorf("scan result is nil")
	}

	if !validProtectionPath(result.Path) {
		return nil, fmt.Errorf("invalid scan root")
	}

	report := &DiscoveryReport{
		Path:          result.Path,
		GeneratedAt:   time.Now(),
		ScanComplete:  result.Complete,
		Skipped:       result.Skipped,
		Opportunities: make([]Opportunity, 0),
	}

	seen := make(map[string]struct{}, len(result.Entries))

	for _, entry := range result.Entries {
		if !validProtectionPath(entry.Path) {
			return nil, fmt.Errorf(
				"invalid entry path: %q",
				entry.Path,
			)
		}

		path := normalizePath(entry.Path)

		// The scanner returns immediate children.
		// Reject nested or unrelated entries to avoid
		// counting parent and child sizes together.
		if pathEquals(path, result.Path) ||
			!pathEquals(filepath.Dir(path), result.Path) {

			return nil, fmt.Errorf(
				"entry is not an immediate child: %q",
				entry.Path,
			)
		}

		if _, exists := seen[path]; exists {
			return nil, fmt.Errorf(
				"duplicate scan entry: %q",
				entry.Path,
			)
		}

		seen[path] = struct{}{}

		assessment := d.analyzer.Assess(entry)

		if entry.Size > math.MaxUint64-report.TotalBytes {
			return nil, fmt.Errorf(
				"logical storage size overflow: %q",
				entry.Path,
			)
		}

		report.TotalEntries++
		report.TotalBytes += entry.Size

		switch {
		case assessment.Protection.Blocked ||
			assessment.EffectiveRisk == RiskProtected:

			report.ProtectedEntries++
			report.ProtectedBytes += entry.Size

		case isCleanupOpportunity(assessment):

			opportunity := buildOpportunity(assessment)

			report.Opportunities = append(
				report.Opportunities,
				opportunity,
			)

			report.OpportunityBytes += entry.Size

		case assessment.Classification.Recognized:

			report.RecognizedEntries++
			report.RecognizedBytes += entry.Size

		default:

			report.UnknownEntries++
			report.UnknownBytes += entry.Size
		}
	}

	if report.TotalBytes != result.TotalBytes {
		return nil, fmt.Errorf(
			"scan size mismatch: entries=%d, total=%d",
			report.TotalBytes,
			result.TotalBytes,
		)
	}

	sortOpportunities(report.Opportunities)

	return report, nil
}

func isCleanupOpportunity(a Assessment) bool {
	if a.Protection.Blocked {
		return false
	}

	if !a.Classification.Recognized {
		return false
	}

	if !a.Entry.IsDir || a.Entry.Size == 0 {
		return false
	}

	if a.EffectiveRisk != RiskModerate &&
		a.EffectiveRisk != RiskLow {

		return false
	}

	switch a.Classification.Category {
	case CategoryCache,
		CategoryTemporary,
		CategoryDependency,
		CategoryBuild:

		// Only explicitly supported rules can become
		// cleanup review candidates.
		_, supported := cleanupMethod(
			a.Classification.RuleID,
		)

		return supported

	default:
		return false
	}
}

func cleanupMethod(ruleID string) (CleanupMethod, bool) {
	switch ruleID {

	case "cache.npm",
		"cache.pnpm",
		"cache.pnpm-default",
		"cache.yarn",
		"cache.pip",
		"cache.go-build",
		"cache.go-modules",
		"cache.gradle":

		return MethodToolManaged, true

	case "cache.browser.chrome",
		"cache.browser.edge",
		"cache.browser.brave",
		"cache.vscode":

		return MethodAppManaged, true

	case "temporary.user":

		return MethodWindows, true

	case "developer.node-modules",
		"cache.python-bytecode",
		"cache.maven",
		"cache.cargo-registry",
		"cache.cargo-git":

		return MethodManualReview, true

	default:
		return MethodManualReview, false
	}
}

func buildOpportunity(a Assessment) Opportunity {
	method, _ := cleanupMethod(
		a.Classification.RuleID,
	)

	return Opportunity{
		Path:           a.Entry.Path,
		Name:           a.Classification.Name,
		RuleID:         a.Classification.RuleID,
		Category:       a.Classification.Category,
		Risk:           a.EffectiveRisk,
		LogicalBytes:   a.Entry.Size,
		Files:          a.Entry.Files,
		Dirs:           a.Entry.Dirs,
		Method:         method,
		Description:    a.Classification.Description,
		Recommendation: a.Classification.Advice,
	}
}

func sortOpportunities(entries []Opportunity) {
	slices.SortStableFunc(
		entries,
		func(a, b Opportunity) int {
			switch {
			case a.LogicalBytes > b.LogicalBytes:
				return -1

			case a.LogicalBytes < b.LogicalBytes:
				return 1

			case a.Path < b.Path:
				return -1

			case a.Path > b.Path:
				return 1

			default:
				return 0
			}
		},
	)
}
