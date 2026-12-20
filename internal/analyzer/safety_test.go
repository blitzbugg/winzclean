package analyzer

import (
	"math"
	"strings"
	"testing"

	"github.com/blitzbugg/winzclean/internal/scanner"
)

func TestSafetyReservedWindowsNames(t *testing.T) {
	setupCacheEnvironment(t)

	policy := NewProtectionPolicy()

	names := []string{
		"CON",
		"con",
		"CON.txt",
		"PRN",
		"AUX",
		"NUL",
		"NUL.txt",
		"COM1",
		"COM9",
		"LPT1",
		"LPT9.log",
		"COM¹",
		"LPT²",
		"CONIN$",
		"CONOUT$",
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			got := policy.Check(scanner.Entry{
				Path: `D:\projects\` + name,
			})

			if !got.Blocked {
				t.Fatal("reserved name was not blocked")
			}

			if got.Level != ProtectionInvalid {
				t.Fatal("expected invalid protection level")
			}
		})
	}
}

func TestSafetyValidWindowsNames(t *testing.T) {
	paths := []string{
		`D:\projects\console`,
		`D:\projects\auxiliary`,
		`D:\projects\nullable`,
		`D:\projects\COM10`,
		`D:\projects\LPT10`,
		`D:\projects\node_modules`,
		`D:\projects\my project`,
		`D:\projects\മലയാളം`,
		`D:\projects\日本語`,
		`D:\`,
		`D:/projects/cache`,
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			if !validProtectionPath(path) {
				t.Fatal("valid path rejected")
			}
		})
	}
}

func TestSafetyAmbiguousPaths(t *testing.T) {
	setupCacheEnvironment(t)

	policy := NewProtectionPolicy()

	paths := []string{
		"",
		".",
		"..",
		`relative\cache`,
		`C:cache`,
		`\Windows`,
		`\\server\share\cache`,
		`\\?\C:\Windows`,
		`\\.\PhysicalDrive0`,
		`D:\projects\..\Windows`,
		`D:\projects\.\cache`,
		`D:\projects\cache.`,
		`D:\projects\cache `,
		`D:\projects\cache:stream`,
		`D:\projects\*`,
		`D:\projects\?`,
		`D:\projects\bad|name`,
		"D:\\projects\\bad\x00name",
		"D:\\projects\\bad\nname",
		"D:\\projects\\bad\x1bname",
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			got := policy.Check(scanner.Entry{
				Path:  path,
				IsDir: true,
			})

			if !got.Blocked {
				t.Fatal("ambiguous path was not blocked")
			}

			if got.Level != ProtectionInvalid {
				t.Fatal("expected invalid path")
			}
		})
	}
}

func TestSafetyProtectionOverridesCaches(t *testing.T) {
	setupCacheEnvironment(t)

	engine := NewAnalyzer()

	roots := []string{
		`C:\Windows`,
		`D:\Windows`,
		`D:\Recovery`,
		`D:\Boot`,
		`D:\EFI`,
		`D:\System Volume Information`,
		`C:\Program Files`,
		`C:\Program Files (x86)`,
		`C:\ProgramData`,
		`D:\WindowsApps`,
		`D:\WpSystem`,
		`D:\$RECYCLE.BIN`,
	}

	names := []string{
		"node_modules",
		".pnpm-store",
		"__pycache__",
	}

	for _, root := range roots {
		for _, name := range names {
			path := root + `\` + name

			t.Run(path, func(t *testing.T) {
				got := engine.Assess(scanner.Entry{
					Path:  path,
					Size:  1024,
					IsDir: true,
				})

				if !got.Protection.Blocked {
					t.Fatal("protection was bypassed")
				}

				if got.EffectiveRisk != RiskProtected {
					t.Fatal("incorrect effective risk")
				}

				if isCleanupOpportunity(got) {
					t.Fatal("protected entry became opportunity")
				}
			})
		}
	}
}

func TestSafetyInvalidCacheConfiguration(t *testing.T) {
	setupCacheEnvironment(t)

	paths := []string{
		"",
		"off",
		`relative\cache`,
		`D:cache`,
		`\\server\share`,
		`\\?\D:\cache`,
		`D:\cache\..\data`,
		`D:\cache.`,
		`D:\NUL`,
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			t.Setenv("GOCACHE", path)

			classifier := NewClassifier()

			got := classifier.Classify(scanner.Entry{
				Path:  path,
				IsDir: true,
			})

			if got.RuleID == "cache.go-build" {
				t.Fatal("invalid configured cache recognized")
			}
		})
	}
}

func TestSafetyConfiguredCacheInWindows(t *testing.T) {
	setupCacheEnvironment(t)

	t.Setenv("GOCACHE", `D:\Windows\CustomCache`)

	engine := NewAnalyzer()

	got := engine.Assess(scanner.Entry{
		Path:  `D:\Windows\CustomCache`,
		Size:  4096,
		IsDir: true,
	})

	if !got.Protection.Blocked {
		t.Fatal("configured cache bypassed protection")
	}

	if isCleanupOpportunity(got) {
		t.Fatal("protected cache became opportunity")
	}
}

func TestSafetyDiscoveryOverflow(t *testing.T) {
	setupCacheEnvironment(t)

	engine := NewDiscoveryEngine()

	result := &scanner.Result{
		Path:       `D:\projects`,
		TotalBytes: 0,
		Complete:   true,

		Entries: []scanner.Entry{
			{
				Path:  `D:\projects\first`,
				Size:  math.MaxUint64,
				IsDir: true,
			},
			{
				Path:  `D:\projects\second`,
				Size:  1,
				IsDir: true,
			},
		},
	}

	_, err := engine.Discover(result)

	if err == nil {
		t.Fatal("expected overflow error")
	}

	if !strings.Contains(err.Error(), "overflow") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSafetyDiscoveryMaximumSize(t *testing.T) {
	setupCacheEnvironment(t)

	engine := NewDiscoveryEngine()

	result := &scanner.Result{
		Path:       `D:\projects`,
		TotalBytes: math.MaxUint64,
		Complete:   true,

		Entries: []scanner.Entry{
			{
				Path:  `D:\projects\custom`,
				Size:  math.MaxUint64,
				IsDir: true,
			},
		},
	}

	report, err := engine.Discover(result)

	if err != nil {
		t.Fatal(err)
	}

	if report.TotalBytes != math.MaxUint64 {
		t.Fatal("maximum valid size was not preserved")
	}

	if report.UnknownBytes != math.MaxUint64 {
		t.Fatal("incorrect accounting")
	}
}

func TestSafetyRuleCounts(t *testing.T) {
	setupCacheEnvironment(t)

	classifier := NewClassifier()
	protection := NewProtectionPolicy()

	if classifier.RuleCount() != len(defaultRules()) {
		t.Fatal("incorrect classification rule count")
	}

	if protection.RuleCount() != len(defaultProtectionRules()) {
		t.Fatal("incorrect protection rule count")
	}

	if classifier.RuleCount() == 0 {
		t.Fatal("classifier has no rules")
	}

	if protection.RuleCount() == 0 {
		t.Fatal("protection policy has no rules")
	}
}

func TestSafetyNilClassificationRule(t *testing.T) {
	classifier := NewClassifierWithRules([]Rule{
		{
			ID:       "invalid.rule",
			Priority: 1000,
			Match:    nil,
		},
	})

	got := classifier.Classify(scanner.Entry{
		Path:  `D:\projects\custom`,
		IsDir: true,
	})

	if got.Recognized {
		t.Fatal("nil rule incorrectly recognized entry")
	}
}

func TestSafetyUnknownClassification(t *testing.T) {
	got := UnknownClassification()

	if got.Recognized {
		t.Fatal("unknown classification marked recognized")
	}

	if got.Risk != RiskUnknown {
		t.Fatal("unknown classification has incorrect risk")
	}

	if got.Category != CategoryUnknown {
		t.Fatal("incorrect unknown category")
	}
}
