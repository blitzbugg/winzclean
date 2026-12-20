package analyzer

import (
	"path/filepath"
	"strings"

	"github.com/blitzbugg/winzclean/internal/scanner"
)

type ProtectionLevel string

const (
	ProtectionNone     ProtectionLevel = "none"
	ProtectionCritical ProtectionLevel = "critical"
	ProtectionManaged  ProtectionLevel = "managed"
	ProtectionPersonal ProtectionLevel = "personal"
	ProtectionInvalid  ProtectionLevel = "invalid"
)

type ProtectionResult struct {
	Blocked bool
	Level   ProtectionLevel
	RuleID  string
	Reason  string
	Advice  string
}

type ProtectionRule struct {
	ID     string
	Level  ProtectionLevel
	Reason string
	Advice string
	Match  func(path string, isDir bool) bool
}

type ProtectionPolicy struct {
	rules []ProtectionRule
}

func NewProtectionPolicy() *ProtectionPolicy {
	return &ProtectionPolicy{
		rules: defaultProtectionRules(),
	}
}

func (p *ProtectionPolicy) Check(
	entry scanner.Entry,
) ProtectionResult {

	path := entry.Path

	if !validProtectionPath(path) {
		return ProtectionResult{
			Blocked: true,
			Level:   ProtectionInvalid,
			RuleID:  "path.invalid",
			Reason:  "Unsupported or ambiguous filesystem path.",
			Advice:  "Do not perform direct cleanup.",
		}
	}

	path = normalizePath(path)

	for _, rule := range p.rules {
		if rule.Match == nil {
			continue
		}

		if rule.Match(path, entry.IsDir) {
			return ProtectionResult{
				Blocked: true,
				Level:   rule.Level,
				RuleID:  rule.ID,
				Reason:  rule.Reason,
				Advice:  rule.Advice,
			}
		}
	}

	return ProtectionResult{
		Blocked: false,
		Level:   ProtectionNone,
		Reason:  "No matching protection rule.",
		Advice:  "Further validation is required before cleanup.",
	}
}

func (p *ProtectionPolicy) RuleCount() int {
	return len(p.rules)
}

func validProtectionPath(path string) bool {
	if path == "" {
		return false
	}

	path = strings.ReplaceAll(path, "/", "\\")

	// Reject UNC, device and extended namespace paths.
	if strings.HasPrefix(path, `\\`) {
		return false
	}

	if !filepath.IsAbs(path) {
		return false
	}

	volume := filepath.VolumeName(path)

	if len(volume) != 2 || volume[1] != ':' {
		return false
	}

	letter := strings.ToLower(volume[:1])

	if letter < "a" || letter > "z" {
		return false
	}

	// Reject invalid characters and alternate data streams.
	if strings.ContainsAny(path[2:], `:*?"<>|`) {
		return false
	}

	for _, r := range path {
		if r < 32 || r == 127 {
			return false
		}
	}

	parts := strings.Split(path[2:], `\`)

	for _, part := range parts {
		if part == "" {
			continue
		}

		if part == "." || part == ".." {
			return false
		}

		if strings.HasSuffix(part, ".") ||
			strings.HasSuffix(part, " ") {

			return false
		}

		if isReservedWindowsName(part) {
			return false
		}
	}

	return true
}

func isReservedWindowsName(name string) bool {
	// Reserved names remain reserved when followed
	// by an extension, such as NUL.txt.
	base, _, _ := strings.Cut(name, ".")

	base = strings.ToUpper(
		strings.TrimRight(base, " "),
	)

	switch base {
	case "CON",
		"PRN",
		"AUX",
		"NUL",
		"CONIN$",
		"CONOUT$":

		return true
	}

	if strings.HasPrefix(base, "COM") ||
		strings.HasPrefix(base, "LPT") {

		suffix := base[3:]

		switch suffix {
		case "1", "2", "3", "4", "5",
			"6", "7", "8", "9",
			"¹", "²", "³":

			return true
		}
	}

	return false
}
