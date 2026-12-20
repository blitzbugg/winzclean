package analyzer

import (
	"github.com/blitzbugg/winzclean/internal/scanner"
)

type Assessment struct {
	Entry          scanner.Entry
	Classification Classification
	Protection     ProtectionResult
	EffectiveRisk  Risk
}

type Analyzer struct {
	classifier *Classifier
	protection *ProtectionPolicy
}

func NewAnalyzer() *Analyzer {
	return &Analyzer{
		classifier: NewClassifier(),
		protection: NewProtectionPolicy(),
	}
}

func (a *Analyzer) Assess(
	entry scanner.Entry,
) Assessment {

	classification := a.classifier.Classify(entry)
	protection := a.protection.Check(entry)

	effectiveRisk := classification.Risk

	if protection.Blocked {
		effectiveRisk = RiskProtected
	}

	return Assessment{
		Entry:          entry,
		Classification: classification,
		Protection:     protection,
		EffectiveRisk:  effectiveRisk,
	}
}

func (a *Analyzer) AssessEntries(
	entries []scanner.Entry,
) []Assessment {

	results := make(
		[]Assessment,
		0,
		len(entries),
	)

	for _, entry := range entries {
		results = append(
			results,
			a.Assess(entry),
		)
	}

	return results
}
