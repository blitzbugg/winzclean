package cleaner

import (
	"time"

	"github.com/blitzbugg/winzclean/internal/windows"
)

type TargetStatus string

const (
	StatusValidated      TargetStatus = "validated"
	StatusRejected       TargetStatus = "rejected"
	StatusRecommendation TargetStatus = "recommendation-only"
)

type Target struct {
	Path         string
	Name         string
	RuleID       string
	Status       TargetStatus
	Reason       string
	LogicalBytes uint64

	Identity windows.FileIdentity

	Files uint64
	Dirs  uint64
}

type Plan struct {
	CreatedAt time.Time

	Targets []Target

	TotalTargets        int
	ValidatedCount      int
	RejectedCount       int
	RecommendationCount int

	ValidatedBytes uint64
}

func (p Plan) HasValidatedTargets() bool {
	return p.ValidatedCount > 0
}
