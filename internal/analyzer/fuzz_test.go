package analyzer

import (
	"testing"

	"github.com/blitzbugg/winzclean/internal/scanner"
)

func FuzzProtectionPolicy(f *testing.F) {
	seeds := []string{
		"",
		`C:\`,
		`C:\Windows`,
		`D:\Windows\System32`,
		`D:\node_modules`,
		`D:\.pnpm-store`,
		`D:\NUL.txt`,
		`D:\COM1`,
		`D:\cache:stream`,
		`D:\projects\..\Windows`,
		`\\?\C:\Windows`,
		`\\server\share`,
		"D:\\cache\x00",
		`D:\മലയാളം`,
	}

	for _, seed := range seeds {
		f.Add(seed, true)
		f.Add(seed, false)
	}

	policy := NewProtectionPolicy()

	f.Fuzz(func(t *testing.T, path string, isDir bool) {
		got := policy.Check(scanner.Entry{
			Path:  path,
			IsDir: isDir,
		})

		if !validProtectionPath(path) {
			if !got.Blocked {
				t.Fatal("invalid path was not blocked")
			}

			if got.Level != ProtectionInvalid {
				t.Fatal("invalid path has incorrect level")
			}
		}

		if got.Blocked && got.Level == ProtectionNone {
			t.Fatal("blocked path has no protection level")
		}

		if !got.Blocked && got.Level != ProtectionNone {
			t.Fatal("inconsistent protection result")
		}
	})
}

func FuzzAnalyzerAssessment(f *testing.F) {
	seeds := []string{
		`C:\Windows`,
		`D:\Windows\node_modules`,
		`D:\projects\node_modules`,
		`D:\.pnpm-store`,
		`D:\custom`,
		"",
		`D:\NUL`,
		`D:\cache:stream`,
	}

	for _, seed := range seeds {
		f.Add(seed, true, uint64(1024))
	}

	engine := NewAnalyzer()

	f.Fuzz(func(
		t *testing.T,
		path string,
		isDir bool,
		size uint64,
	) {
		entry := scanner.Entry{
			Path:  path,
			IsDir: isDir,
			Size:  size,
		}

		got := engine.Assess(entry)

		if got.Entry != entry {
			t.Fatal("assessment modified original entry")
		}

		if got.Protection.Blocked {
			if got.EffectiveRisk != RiskProtected {
				t.Fatal("protection precedence violated")
			}

			if isCleanupOpportunity(got) {
				t.Fatal("protected entry became opportunity")
			}
		}

		if isCleanupOpportunity(got) {
			if !got.Classification.Recognized {
				t.Fatal("unknown entry became opportunity")
			}

			if !isDir || size == 0 {
				t.Fatal("invalid opportunity")
			}

			if got.EffectiveRisk != RiskLow &&
				got.EffectiveRisk != RiskModerate {

				t.Fatal("ineligible risk level")
			}
		}
	})
}
