package cleaner

import (
	"context"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"strings"

	"github.com/blitzbugg/winzclean/internal/analyzer"
	"github.com/blitzbugg/winzclean/internal/scanner"
	"github.com/blitzbugg/winzclean/internal/windows"
)

type objectVisitor func(
	path string,
	metadata windows.FileMetadata,
) error

type Validator struct {
	protection *analyzer.ProtectionPolicy
}

type ValidationResult struct {
	Identity windows.FileIdentity
	Bytes    uint64
	Files    uint64
	Dirs     uint64
}

func NewValidator() *Validator {
	return &Validator{
		protection: analyzer.NewProtectionPolicy(),
	}
}

func (v *Validator) Validate(
	ctx context.Context,
	path string,
) (ValidationResult, error) {
	return v.validate(ctx, path, nil)
}

func (v *Validator) validate(
	ctx context.Context,
	path string,
	visit objectVisitor,
) (ValidationResult, error) {

	var result ValidationResult

	if err := ctx.Err(); err != nil {
		return result, err
	}

	// Validate the original path before cleaning it.
	// Otherwise ".." and similar components could
	// disappear during normalization.
	if err := v.checkProtection(path, true); err != nil {
		return result, err
	}

	path = filepath.Clean(path)

	root, err := inspectAncestors(ctx, path)
	if err != nil {
		return result, err
	}

	if !root.IsDirectory() {
		return result, fmt.Errorf(
			"cleanup target is not a directory",
		)
	}

	result.Identity = root.Identity

	err = filepath.WalkDir(
		path,
		func(
			current string,
			entry fs.DirEntry,
			walkErr error,
		) error {

			if err := ctx.Err(); err != nil {
				return err
			}

			if walkErr != nil {
				return fmt.Errorf(
					"cannot inspect %q: %w",
					current,
					walkErr,
				)
			}

			if entry == nil {
				return fmt.Errorf(
					"missing directory entry: %q",
					current,
				)
			}

			metadata, err := inspectObject(current)
			if err != nil {
				return err
			}

			if metadata.Identity.VolumeSerial !=
				root.Identity.VolumeSerial {

				return fmt.Errorf(
					"filesystem volume changed: %q",
					current,
				)
			}

			if metadata.IsDirectory() != entry.IsDir() {
				return fmt.Errorf(
					"filesystem object type changed: %q",
					current,
				)
			}

			if err := v.checkProtection(
				current,
				metadata.IsDirectory(),
			); err != nil {
				return err
			}

			if metadata.IsSystem() {
				return fmt.Errorf(
					"system attribute detected: %q",
					current,
				)
			}

			if current == path &&
				metadata.Identity != root.Identity {

				return fmt.Errorf(
					"root identity changed during traversal",
				)
			}

			if visit != nil {
				if err := visit(current, metadata); err != nil {
					return err
				}
			}

			if metadata.IsDirectory() {
				result.Dirs++
				return nil
			}

			// Conservatively reject files with
			// multiple hard links.
			if metadata.LinkCount > 1 {
				return fmt.Errorf(
					"multiple hard links detected: %q",
					current,
				)
			}

			if metadata.Size >
				math.MaxUint64-result.Bytes {

				return fmt.Errorf(
					"logical size overflow",
				)
			}

			result.Bytes += metadata.Size
			result.Files++

			return nil
		},
	)

	if err != nil {
		return ValidationResult{}, err
	}

	// Verify that the selected directory still has
	// the same identity after traversal.
	final, err := inspectAncestors(ctx, path)
	if err != nil {
		return ValidationResult{}, err
	}

	if final.Identity != root.Identity {
		return ValidationResult{}, fmt.Errorf(
			"target identity changed during validation",
		)
	}

	return result, nil
}

func (v *Validator) checkProtection(
	path string,
	isDir bool,
) error {

	protection := v.protection.Check(scanner.Entry{
		Path:  path,
		IsDir: isDir,
	})

	if protection.Blocked {
		return fmt.Errorf(
			"protected path %q: %s",
			path,
			protection.Reason,
		)
	}

	return nil
}

func inspectObject(
	path string,
) (windows.FileMetadata, error) {

	metadata, err := windows.InspectPath(path)
	if err != nil {
		return metadata, fmt.Errorf(
			"inspect %q: %w",
			path,
			err,
		)
	}

	if metadata.IsReparsePoint() {
		return metadata, fmt.Errorf(
			"reparse point detected: %q",
			path,
		)
	}

	if !strings.EqualFold(
		filepath.Clean(path),
		filepath.Clean(metadata.CanonicalPath),
	) {
		return metadata, fmt.Errorf(
			"canonical path mismatch: %q",
			path,
		)
	}

	if metadata.Identity.FileIndex == 0 {
		return metadata, fmt.Errorf(
			"filesystem identity unavailable: %q",
			path,
		)
	}

	return metadata, nil
}

func inspectAncestors(
	ctx context.Context,
	path string,
) (windows.FileMetadata, error) {

	var result windows.FileMetadata

	path = filepath.Clean(path)

	volume := filepath.VolumeName(path)
	root := volume + `\`

	relative, err := filepath.Rel(root, path)
	if err != nil {
		return result, err
	}

	if relative == "." {
		return result, fmt.Errorf(
			"drive root is not a cleanup target",
		)
	}

	// Inspect the drive root itself.
	result, err = inspectObject(root)
	if err != nil {
		return result, err
	}

	volumeSerial := result.Identity.VolumeSerial
	current := root

	for _, part := range strings.Split(relative, `\`) {
		if err := ctx.Err(); err != nil {
			return result, err
		}

		if part == "" || part == "." || part == ".." {
			return result, fmt.Errorf(
				"invalid path component",
			)
		}

		current = filepath.Join(current, part)

		result, err = inspectObject(current)
		if err != nil {
			return result, err
		}

		if !result.IsDirectory() {
			return result, fmt.Errorf(
				"non-directory path component: %q",
				current,
			)
		}

		if result.Identity.VolumeSerial != volumeSerial {
			return result, fmt.Errorf(
				"volume boundary detected: %q",
				current,
			)
		}
	}

	return result, nil
}
