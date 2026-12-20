package cleaner

import (
	"context"
	"fmt"
	"math"
	"time"
)

type DryRunStatus string

const (
	DryRunVerified DryRunStatus = "verified"
	DryRunRejected DryRunStatus = "rejected"
)

type DryRunTarget struct {
	Path         string
	Status       DryRunStatus
	Reason       string
	LogicalBytes uint64
	Files        uint64
	Dirs         uint64
	Operations   int
}

type DryRunReport struct {
	StartedAt time.Time
	Duration  time.Duration

	Targets []DryRunTarget

	TotalTargets    int
	VerifiedTargets int
	RejectedTargets int

	PlannedFiles      uint64
	PlannedDirs       uint64
	PlannedOperations int
	PlannedBytes      uint64

	DeletedFiles   uint64
	DeletedDirs    uint64
	ReclaimedBytes uint64
}

func (r DryRunReport) AllVerified() bool {
	return r.TotalTargets > 0 &&
		r.VerifiedTargets == r.TotalTargets &&
		r.RejectedTargets == 0
}

type DryRunner struct {
	builder *ManifestBuilder
}

func NewDryRunner() *DryRunner {
	return &DryRunner{
		builder: NewManifestBuilder(),
	}
}

func (r *DryRunner) Run(
	ctx context.Context,
	manifest *Manifest,
) (*DryRunReport, error) {

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if manifest == nil {
		return nil, fmt.Errorf(
			"cleanup manifest is nil",
		)
	}

	if len(manifest.targets) == 0 {
		return nil, fmt.Errorf(
			"cleanup manifest is empty",
		)
	}

	started := time.Now()

	report := &DryRunReport{
		StartedAt: started,
		Targets: make(
			[]DryRunTarget,
			0,
			len(manifest.targets),
		),
		TotalTargets: len(manifest.targets),
	}

	for _, expected := range manifest.targets {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		target := DryRunTarget{
			Path:   expected.Path,
			Status: DryRunRejected,
		}

		current, err := r.builder.capture(
			ctx,
			expected.Path,
			expected.RuleID,
		)

		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		if err != nil {
			target.Reason = err.Error()
		} else if err := compareTargets(
			expected,
			current,
		); err != nil {

			target.Reason = err.Error()
		} else {
			target.Status = DryRunVerified
			target.Reason =
				"No filesystem changes detected"

			target.LogicalBytes = current.LogicalBytes
			target.Files = current.Files
			target.Dirs = current.Dirs
			target.Operations = len(current.operations)
		}

		switch target.Status {
		case DryRunVerified:
			if target.LogicalBytes >
				math.MaxUint64-report.PlannedBytes {

				return nil, fmt.Errorf(
					"dry-run logical size overflow",
				)
			}

			report.VerifiedTargets++
			report.PlannedBytes += target.LogicalBytes
			report.PlannedFiles += target.Files
			report.PlannedDirs += target.Dirs
			report.PlannedOperations += target.Operations

		default:
			report.RejectedTargets++
		}

		report.Targets = append(
			report.Targets,
			target,
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	report.Duration = time.Since(started)

	return report, nil
}

func compareTargets(
	expected ManifestTarget,
	current ManifestTarget,
) error {

	if expected.Path != current.Path {
		return fmt.Errorf("target path changed")
	}

	if expected.RuleID != current.RuleID {
		return fmt.Errorf("target classification changed")
	}

	if expected.Identity != current.Identity {
		return fmt.Errorf("target identity changed")
	}

	if len(expected.operations) != len(current.operations) {
		return fmt.Errorf("filesystem object count changed")
	}

	if expected.LogicalBytes != current.LogicalBytes {
		return fmt.Errorf("target logical size changed")
	}

	if expected.Files != current.Files ||
		expected.Dirs != current.Dirs {

		return fmt.Errorf("target object counts changed")
	}

	for i, previous := range expected.operations {
		now := current.operations[i]

		switch {
		case previous.Path != now.Path:
			return fmt.Errorf(
				"filesystem path changed: %q",
				previous.Path,
			)

		case previous.Kind != now.Kind:
			return fmt.Errorf(
				"filesystem object type changed: %q",
				previous.Path,
			)

		case previous.Identity != now.Identity:
			return fmt.Errorf(
				"filesystem identity changed: %q",
				previous.Path,
			)

		case previous.Attributes != now.Attributes:
			return fmt.Errorf(
				"filesystem attributes changed: %q",
				previous.Path,
			)

		case previous.LinkCount != now.LinkCount:
			return fmt.Errorf(
				"filesystem link count changed: %q",
				previous.Path,
			)

		case previous.LogicalBytes != now.LogicalBytes:
			return fmt.Errorf(
				"file size changed: %q",
				previous.Path,
			)

		case previous.CreationTime != now.CreationTime:
			return fmt.Errorf(
				"creation timestamp changed: %q",
				previous.Path,
			)

		case previous.LastWriteTime != now.LastWriteTime:
			return fmt.Errorf(
				"last-write timestamp changed: %q",
				previous.Path,
			)
		}
	}

	return nil
}
