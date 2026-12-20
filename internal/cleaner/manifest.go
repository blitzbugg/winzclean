package cleaner

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/blitzbugg/winzclean/internal/analyzer"
	"github.com/blitzbugg/winzclean/internal/scanner"
	"github.com/blitzbugg/winzclean/internal/windows"
)

type OperationKind string

const (
	OperationRemoveFile      OperationKind = "remove-file"
	OperationRemoveDirectory OperationKind = "remove-directory"
)

type Operation struct {
	Path          string
	Kind          OperationKind
	Identity      windows.FileIdentity
	Attributes    uint32
	LinkCount     uint32
	LogicalBytes  uint64
	CreationTime  int64
	LastWriteTime int64
}

type ManifestTarget struct {
	Path         string
	RuleID       string
	Identity     windows.FileIdentity
	LogicalBytes uint64
	Files        uint64
	Dirs         uint64

	operations []Operation
}

func (t ManifestTarget) Operations() []Operation {
	return slices.Clone(t.operations)
}

type Manifest struct {
	createdAt time.Time
	targets   []ManifestTarget
}

func (m *Manifest) CreatedAt() time.Time {
	return m.createdAt
}

func (m *Manifest) TargetCount() int {
	return len(m.targets)
}

func (m *Manifest) Targets() []ManifestTarget {
	targets := slices.Clone(m.targets)

	for i := range targets {
		targets[i].operations = slices.Clone(
			targets[i].operations,
		)
	}

	return targets
}

func (m *Manifest) OperationCount() int {
	count := 0

	for _, target := range m.targets {
		count += len(target.operations)
	}

	return count
}

type ManifestBuilder struct {
	analyzer  *analyzer.Analyzer
	validator *Validator
}

func NewManifestBuilder() *ManifestBuilder {
	return &ManifestBuilder{
		analyzer:  analyzer.NewAnalyzer(),
		validator: NewValidator(),
	}
}

func (b *ManifestBuilder) Build(
	ctx context.Context,
	plan *Plan,
) (*Manifest, error) {

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if plan == nil {
		return nil, fmt.Errorf("cleanup plan is nil")
	}

	manifest := &Manifest{
		createdAt: time.Now(),
		targets:   make([]ManifestTarget, 0),
	}

	seen := make(map[windows.FileIdentity]struct{})

	var totalBytes uint64

	for _, target := range plan.Targets {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		if target.Status != StatusValidated {
			continue
		}

		for _, previous := range manifest.targets {
			if pathsOverlap(previous.Path, target.Path) {
				return nil, fmt.Errorf(
					"overlapping manifest targets: %q",
					target.Path,
				)
			}
		}

		snapshot, err := b.capture(
			ctx,
			target.Path,
			target.RuleID,
		)

		if err != nil {
			return nil, fmt.Errorf(
				"capture %q: %w",
				target.Path,
				err,
			)
		}

		if snapshot.Identity != target.Identity {
			return nil, fmt.Errorf(
				"target identity changed: %q",
				target.Path,
			)
		}

		if snapshot.LogicalBytes != target.LogicalBytes ||
			snapshot.Files != target.Files ||
			snapshot.Dirs != target.Dirs {

			return nil, fmt.Errorf(
				"target contents changed since planning: %q",
				target.Path,
			)
		}

		for _, operation := range snapshot.operations {
			if _, exists := seen[operation.Identity]; exists {
				return nil, fmt.Errorf(
					"duplicate filesystem identity: %q",
					operation.Path,
				)
			}

			seen[operation.Identity] = struct{}{}
		}

		if snapshot.LogicalBytes >
			math.MaxUint64-totalBytes {

			return nil, fmt.Errorf(
				"manifest logical size overflow",
			)
		}

		totalBytes += snapshot.LogicalBytes

		manifest.targets = append(
			manifest.targets,
			snapshot,
		)
	}

	if len(manifest.targets) == 0 {
		return nil, fmt.Errorf(
			"no validated cleanup targets",
		)
	}

	return manifest, nil
}

func (b *ManifestBuilder) capture(
	ctx context.Context,
	path string,
	ruleID string,
) (ManifestTarget, error) {

	var target ManifestTarget

	if err := ctx.Err(); err != nil {
		return target, err
	}

	assessment := b.analyzer.Assess(scanner.Entry{
		Path:  path,
		IsDir: true,
	})

	if assessment.Protection.Blocked {
		return target, fmt.Errorf(
			"protected target: %s",
			assessment.Protection.Reason,
		)
	}

	if !assessment.Classification.Recognized ||
		assessment.Classification.RuleID != ruleID ||
		!supportsDirectPlanning(ruleID) {

		return target, fmt.Errorf(
			"target classification is ineligible",
		)
	}

	if assessment.EffectiveRisk != analyzer.RiskLow &&
		assessment.EffectiveRisk != analyzer.RiskModerate {

		return target, fmt.Errorf(
			"target risk is ineligible",
		)
	}

	operations := make([]Operation, 0)

	result, err := b.validator.validate(
		ctx,
		path,
		func(
			current string,
			metadata windows.FileMetadata,
		) error {

			if err := ctx.Err(); err != nil {
				return err
			}

			kind := OperationRemoveFile
			size := metadata.Size

			if metadata.IsDirectory() {
				kind = OperationRemoveDirectory
				size = 0
			}

			operations = append(
				operations,
				Operation{
					Path:          current,
					Kind:          kind,
					Identity:      metadata.Identity,
					Attributes:    metadata.Attributes,
					LinkCount:     metadata.LinkCount,
					LogicalBytes:  size,
					CreationTime:  metadata.CreationTime,
					LastWriteTime: metadata.LastWriteTime,
				},
			)

			return nil
		},
	)

	if err != nil {
		return target, err
	}

	if result.Bytes == 0 {
		return target, fmt.Errorf(
			"target contains no non-empty file content",
		)
	}

	// Descendants must precede their parent directories.
	sort.Slice(operations, func(i, j int) bool {
		a := operations[i]
		b := operations[j]

		depthA := pathDepth(a.Path)
		depthB := pathDepth(b.Path)

		if depthA != depthB {
			return depthA > depthB
		}

		if a.Kind != b.Kind {
			return a.Kind == OperationRemoveFile
		}

		return a.Path < b.Path
	})

	target = ManifestTarget{
		Path:         filepath.Clean(path),
		RuleID:       ruleID,
		Identity:     result.Identity,
		LogicalBytes: result.Bytes,
		Files:        result.Files,
		Dirs:         result.Dirs,
		operations:   operations,
	}

	return target, nil
}

func pathDepth(path string) int {
	return strings.Count(filepath.Clean(path), `\`)
}
