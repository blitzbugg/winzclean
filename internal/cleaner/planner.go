package cleaner

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/blitzbugg/winzclean/internal/analyzer"
	"github.com/blitzbugg/winzclean/internal/scanner"
	"github.com/blitzbugg/winzclean/internal/windows"
)

type Planner struct {
	analyzer  *analyzer.Analyzer
	validator *Validator
}

func NewPlanner() *Planner {
	return &Planner{
		analyzer:  analyzer.NewAnalyzer(),
		validator: NewValidator(),
	}
}

func (p *Planner) Build(
	ctx context.Context,
	opportunities []analyzer.Opportunity,
) (*Plan, error) {

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	plan := &Plan{
		CreatedAt: time.Now(),
		Targets: make(
			[]Target,
			0,
			len(opportunities),
		),
	}

	conflicts := conflictingTargets(opportunities)

	identities := make(
		map[windows.FileIdentity]struct{},
	)

	for i, opportunity := range opportunities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		target := Target{
			Path:   opportunity.Path,
			Name:   opportunity.Name,
			RuleID: opportunity.RuleID,
			Status: StatusRejected,
		}

		switch {
		case conflicts[i]:
			target.Reason =
				"Duplicate or overlapping cleanup target"

		default:
			target = p.validateTarget(
				ctx,
				opportunity,
			)
		}

		if err := ctx.Err(); err != nil {
			return nil, err
		}

		if target.Status == StatusValidated {
			if _, exists := identities[target.Identity]; exists {
				target.Status = StatusRejected
				target.Reason =
					"Duplicate filesystem identity"
			} else {
				identities[target.Identity] = struct{}{}
			}
		}

		switch target.Status {
		case StatusValidated:
			if target.LogicalBytes >
				math.MaxUint64-plan.ValidatedBytes {

				return nil, fmt.Errorf(
					"cleanup plan size overflow",
				)
			}

			plan.ValidatedCount++
			plan.ValidatedBytes += target.LogicalBytes

		case StatusRecommendation:
			plan.RecommendationCount++

		default:
			plan.RejectedCount++
		}

		plan.Targets = append(plan.Targets, target)
		plan.TotalTargets++
	}

	return plan, nil
}

func (p *Planner) validateTarget(
	ctx context.Context,
	opportunity analyzer.Opportunity,
) Target {

	target := Target{
		Path:   opportunity.Path,
		Name:   opportunity.Name,
		RuleID: opportunity.RuleID,
		Status: StatusRejected,
	}

	assessment := p.analyzer.Assess(scanner.Entry{
		Path:  opportunity.Path,
		IsDir: true,
		Size:  opportunity.LogicalBytes,
	})

	if assessment.Protection.Blocked {
		target.Reason = assessment.Protection.Reason
		return target
	}

	if !assessment.Classification.Recognized {
		target.Reason = "Unrecognized storage"
		return target
	}

	if assessment.Classification.RuleID !=
		opportunity.RuleID {

		target.Reason =
			"Storage classification has changed"
		return target
	}

	if assessment.EffectiveRisk != analyzer.RiskLow &&
		assessment.EffectiveRisk != analyzer.RiskModerate {

		target.Reason = "Ineligible risk level"
		return target
	}

	target.Name = assessment.Classification.Name

	if !supportsDirectPlanning(
		assessment.Classification.RuleID,
	) {
		target.Status = StatusRecommendation
		target.Reason = assessment.Classification.Advice
		return target
	}

	if opportunity.Method != analyzer.MethodManualReview {
		target.Reason = "Unexpected cleanup method"
		return target
	}

	result, err := p.validator.Validate(
		ctx,
		opportunity.Path,
	)

	if err != nil {
		target.Reason = err.Error()
		return target
	}

	if result.Bytes == 0 {
		target.Reason = "No non-empty file content found"
		return target
	}

	target.Identity = result.Identity
	target.LogicalBytes = result.Bytes
	target.Files = result.Files
	target.Dirs = result.Dirs

	target.Status = StatusValidated
	target.Reason =
		"Read-only validation passed; further checks required"

	return target
}

func supportsDirectPlanning(ruleID string) bool {
	switch ruleID {
	case "developer.node-modules",
		"cache.python-bytecode":

		return true

	default:
		return false
	}
}

func conflictingTargets(
	opportunities []analyzer.Opportunity,
) map[int]bool {

	conflicts := make(map[int]bool)

	for i := 0; i < len(opportunities); i++ {
		for j := i + 1; j < len(opportunities); j++ {
			a := opportunities[i].Path
			b := opportunities[j].Path

			if pathsOverlap(a, b) {
				conflicts[i] = true
				conflicts[j] = true
			}
		}
	}

	return conflicts
}

func pathsOverlap(a, b string) bool {
	if a == "" || b == "" {
		return false
	}

	a = strings.ToLower(filepath.Clean(a))
	b = strings.ToLower(filepath.Clean(b))

	if a == b {
		return true
	}

	return strings.HasPrefix(
		a,
		strings.TrimRight(b, `\`)+`\`,
	) || strings.HasPrefix(
		b,
		strings.TrimRight(a, `\`)+`\`,
	)
}
