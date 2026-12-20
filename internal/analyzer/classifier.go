package analyzer

import (
	"slices"

	"github.com/blitzbugg/winzclean/internal/scanner"
)

type Classifier struct {
	rules []Rule
}

type ClassifiedEntry struct {
	Entry          scanner.Entry
	Classification Classification
}

func NewClassifier() *Classifier {
	return NewClassifierWithRules(
		defaultRules(),
	)
}

func NewClassifierWithRules(
	rules []Rule,
) *Classifier {

	copied := append([]Rule(nil), rules...)

	slices.SortStableFunc(
		copied,
		func(a, b Rule) int {
			switch {
			case a.Priority > b.Priority:
				return -1
			case a.Priority < b.Priority:
				return 1
			default:
				return 0
			}
		},
	)

	return &Classifier{
		rules: copied,
	}
}

func (c *Classifier) Classify(
	entry scanner.Entry,
) Classification {

	if entry.Path == "" {
		return UnknownClassification()
	}

	for _, rule := range c.rules {
		if rule.Match == nil {
			continue
		}

		if !rule.Match(entry.Path, entry.IsDir) {
			continue
		}

		return Classification{
			RuleID:      rule.ID,
			Name:        rule.Name,
			Category:    rule.Category,
			Risk:        rule.Risk,
			Description: rule.Description,
			Advice:      rule.Advice,
			Recognized:  true,
		}
	}

	return UnknownClassification()
}

func (c *Classifier) ClassifyEntries(
	entries []scanner.Entry,
) []ClassifiedEntry {

	result := make(
		[]ClassifiedEntry,
		0,
		len(entries),
	)

	for _, entry := range entries {
		result = append(
			result,
			ClassifiedEntry{
				Entry:          entry,
				Classification: c.Classify(entry),
			},
		)
	}

	return result
}

func (c *Classifier) RuleCount() int {
	return len(c.rules)
}
