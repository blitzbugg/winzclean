package analyzer

import (
	"testing"

	"github.com/blitzbugg/winzclean/internal/scanner"
)

func setupCacheEnvironment(t *testing.T) {
	t.Helper()

	setupProtectionEnvironment(t)

	for _, name := range []string{
		"GOCACHE",
		"GOMODCACHE",
		"PIP_CACHE_DIR",
		"GRADLE_USER_HOME",
		"CARGO_HOME",
	} {
		t.Setenv(name, "")
	}
}

func TestCacheRecognition(t *testing.T) {
	setupCacheEnvironment(t)

	classifier := NewClassifier()

	tests := []struct {
		name string
		path string
		rule string
	}{
		{
			"npm",
			`C:\Users\Test\AppData\Local\npm-cache`,
			"cache.npm",
		},
		{
			"pnpm",
			`D:\.pnpm-store`,
			"cache.pnpm",
		},
		{
			"pnpm default",
			`C:\Users\Test\AppData\Local\pnpm\store`,
			"cache.pnpm-default",
		},
		{
			"yarn",
			`C:\Users\Test\AppData\Local\Yarn\Cache`,
			"cache.yarn",
		},
		{
			"pip",
			`C:\Users\Test\AppData\Local\pip\Cache`,
			"cache.pip",
		},
		{
			"python bytecode",
			`D:\projects\python\__pycache__`,
			"cache.python-bytecode",
		},
		{
			"go build",
			`C:\Users\Test\AppData\Local\go-build`,
			"cache.go-build",
		},
		{
			"go modules",
			`C:\Users\Test\go\pkg\mod`,
			"cache.go-modules",
		},
		{
			"gradle",
			`C:\Users\Test\.gradle\caches`,
			"cache.gradle",
		},
		{
			"maven",
			`C:\Users\Test\.m2\repository`,
			"cache.maven",
		},
		{
			"cargo registry",
			`C:\Users\Test\.cargo\registry`,
			"cache.cargo-registry",
		},
		{
			"cargo git",
			`C:\Users\Test\.cargo\git`,
			"cache.cargo-git",
		},
		{
			"chrome",
			`C:\Users\Test\AppData\Local\Google\Chrome\User Data\Default\Cache`,
			"cache.browser.chrome",
		},
		{
			"edge",
			`C:\Users\Test\AppData\Local\Microsoft\Edge\User Data\Profile 1\Code Cache`,
			"cache.browser.edge",
		},
		{
			"brave",
			`C:\Users\Test\AppData\Local\BraveSoftware\Brave-Browser\User Data\Default\GPUCache`,
			"cache.browser.brave",
		},
		{
			"vscode",
			`C:\Users\Test\AppData\Roaming\Code\Cache`,
			"cache.vscode",
		},
		{
			"user temp",
			`C:\Users\Test\AppData\Local\Temp`,
			"temporary.user",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifier.Classify(
				scanner.Entry{
					Path:  tt.path,
					IsDir: true,
				},
			)

			if got.RuleID != tt.rule {
				t.Errorf(
					"rule = %q, want %q",
					got.RuleID,
					tt.rule,
				)
			}

			if got.Risk != RiskModerate {
				t.Errorf(
					"risk = %q, want moderate",
					got.Risk,
				)
			}
		})
	}
}

func TestCacheFalsePositives(t *testing.T) {
	setupCacheEnvironment(t)

	classifier := NewClassifier()

	paths := []string{
		`D:\projects\Cache`,
		`D:\projects\Temp`,
		`D:\projects\build`,
		`D:\projects\dist`,
		`D:\projects\target`,
		`D:\projects\npm-cache`,
		`C:\Users\Test\AppData\Local\npm-cache-backup`,
		`C:\Users\Test\AppData\Local\Google\Chrome\User Data`,
		`C:\Users\Test\AppData\Local\Google\Chrome\User Data\Default`,
		`C:\Users\Test\AppData\Local\Google\Chrome\User Data\Default\Local Storage`,
		`C:\Users\Test\AppData\Local\Google\Chrome\User Data\Default\Extensions`,
		`C:\Users\Test\AppData\Roaming\Code\User`,
		`C:\Users\Test\AppData\Roaming\Code\User\workspaceStorage`,
		`C:\Users\Test\.android`,
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			got := classifier.Classify(
				scanner.Entry{
					Path:  path,
					IsDir: true,
				},
			)

			if got.Category == CategoryCache ||
				got.Category == CategoryTemporary {

				t.Fatalf(
					"incorrect cache recognition: %s",
					got.RuleID,
				)
			}
		})
	}
}

func TestInstalledApplicationRecognition(t *testing.T) {
	setupCacheEnvironment(t)

	classifier := NewClassifier()

	paths := []string{
		`D:\SteamLibrary`,
		`D:\SteamLibrary\steamapps`,
		`C:\Users\Test\AppData\Local\Android\Sdk`,
		`C:\Users\Test\.android\avd`,
		`C:\Users\Test\.vscode\extensions`,
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			got := classifier.Classify(
				scanner.Entry{
					Path:  path,
					IsDir: true,
				},
			)

			if got.Category != CategoryApplication {
				t.Fatal("expected application category")
			}

			if got.Risk != RiskHigh {
				t.Fatal("expected high risk")
			}
		})
	}
}

func TestCustomCacheLocations(t *testing.T) {
	setupCacheEnvironment(t)

	t.Setenv("GOCACHE", `D:\GoCache`)
	t.Setenv("GOMODCACHE", `D:\GoModules`)
	t.Setenv("PIP_CACHE_DIR", `D:\PythonCache`)
	t.Setenv("GRADLE_USER_HOME", `D:\Gradle`)
	t.Setenv("CARGO_HOME", `D:\Cargo`)

	classifier := NewClassifier()

	tests := map[string]string{
		`D:\GoCache`:        "cache.go-build",
		`D:\GoModules`:      "cache.go-modules",
		`D:\PythonCache`:    "cache.pip",
		`D:\Gradle\caches`:  "cache.gradle",
		`D:\Cargo\registry`: "cache.cargo-registry",
		`D:\Cargo\git`:      "cache.cargo-git",
	}

	for path, rule := range tests {
		got := classifier.Classify(
			scanner.Entry{
				Path:  path,
				IsDir: true,
			},
		)

		if got.RuleID != rule {
			t.Errorf(
				"%s: got %q, want %q",
				path,
				got.RuleID,
				rule,
			)
		}
	}
}

func TestCacheProtectionPrecedence(t *testing.T) {
	setupCacheEnvironment(t)

	engine := NewAnalyzer()

	paths := []string{
		`C:\Windows\__pycache__`,
		`D:\Windows\.pnpm-store`,
		`C:\ProgramData\.pnpm-store`,
		`D:\Recovery\__pycache__`,
	}

	for _, path := range paths {
		got := engine.Assess(
			scanner.Entry{
				Path:  path,
				IsDir: true,
			},
		)

		if !got.Protection.Blocked ||
			got.EffectiveRisk != RiskProtected {

			t.Fatalf(
				"protected path was not blocked: %s",
				path,
			)
		}
	}
}

func TestCacheRequiresDirectory(t *testing.T) {
	setupCacheEnvironment(t)

	classifier := NewClassifier()

	got := classifier.Classify(
		scanner.Entry{
			Path:  `D:\.pnpm-store`,
			IsDir: false,
		},
	)

	if got.Category == CategoryCache {
		t.Fatal("regular file classified as cache")
	}
}

func TestMissingCacheEnvironment(t *testing.T) {
	setupCacheEnvironment(t)

	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("APPDATA", "")
	t.Setenv("USERPROFILE", "")

	classifier := NewClassifier()

	got := classifier.Classify(
		scanner.Entry{
			Path:  `D:\npm-cache`,
			IsDir: true,
		},
	)

	if got.Category == CategoryCache {
		t.Fatal("unexpected cache recognition")
	}
}
