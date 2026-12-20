package analyzer

import (
	"testing"

	"github.com/blitzbugg/winzclean/internal/scanner"
)

func testClassifier(t *testing.T) *Classifier {
	t.Helper()

	t.Setenv("SystemRoot", `C:\Windows`)
	t.Setenv("USERPROFILE", `C:\Users\Test`)
	t.Setenv("ProgramFiles", `C:\Program Files`)
	t.Setenv("ProgramFiles(x86)", `C:\Program Files (x86)`)
	t.Setenv("ProgramW6432", `C:\Program Files`)

	return NewClassifier()
}

func TestClassifier(t *testing.T) {
	classifier := testClassifier(t)

	tests := []struct {
		name     string
		path     string
		isDir    bool
		category Category
		risk     Risk
	}{
		{
			name:     "Windows directory",
			path:     `C:\Windows`,
			isDir:    true,
			category: CategorySystem,
			risk:     RiskProtected,
		},
		{
			name:     "Windows descendant",
			path:     `C:\Windows\System32`,
			isDir:    true,
			category: CategorySystem,
			risk:     RiskProtected,
		},
		{
			name:     "case insensitive path",
			path:     `c:\WINDOWS\system32`,
			isDir:    true,
			category: CategorySystem,
			risk:     RiskProtected,
		},
		{
			name:     "similar directory name",
			path:     `C:\WindowsBackup`,
			isDir:    true,
			category: CategoryUnknown,
			risk:     RiskUnknown,
		},
		{
			name:     "pagefile",
			path:     `C:\pagefile.sys`,
			category: CategorySystem,
			risk:     RiskProtected,
		},
		{
			name:     "pagefile on another drive",
			path:     `D:\pagefile.sys`,
			category: CategorySystem,
			risk:     RiskProtected,
		},
		{
			name:     "hibernation file",
			path:     `C:\hiberfil.sys`,
			category: CategorySystem,
			risk:     RiskProtected,
		},
		{
			name:     "swap file",
			path:     `C:\swapfile.sys`,
			category: CategorySystem,
			risk:     RiskProtected,
		},
		{
			name:     "system volume",
			path:     `D:\System Volume Information`,
			isDir:    true,
			category: CategorySystem,
			risk:     RiskProtected,
		},
		{
			name:     "recycle bin",
			path:     `D:\$RECYCLE.BIN`,
			isDir:    true,
			category: CategoryRecycleBin,
			risk:     RiskModerate,
		},
		{
			name:     "installed applications",
			path:     `C:\Program Files`,
			isDir:    true,
			category: CategoryApplication,
			risk:     RiskHigh,
		},
		{
			name:     "personal downloads",
			path:     `C:\Users\Test\Downloads`,
			isDir:    true,
			category: CategoryUserData,
			risk:     RiskHigh,
		},
		{
			name:     "personal document",
			path:     `C:\Users\Test\Documents\report.pdf`,
			category: CategoryUserData,
			risk:     RiskHigh,
		},
		{
			name:     "node dependencies",
			path:     `D:\projects\app\node_modules`,
			isDir:    true,
			category: CategoryDependency,
			risk:     RiskModerate,
		},
		{
			name:     "dependency named regular file",
			path:     `D:\projects\app\node_modules`,
			category: CategoryUnknown,
			risk:     RiskUnknown,
		},
		{
			name:     "protected rule precedence",
			path:     `C:\Windows\node_modules`,
			isDir:    true,
			category: CategorySystem,
			risk:     RiskProtected,
		},
		{
			name:     "unknown directory",
			path:     `D:\custom-storage`,
			isDir:    true,
			category: CategoryUnknown,
			risk:     RiskUnknown,
		},
		{
			name:     "empty path",
			category: CategoryUnknown,
			risk:     RiskUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifier.Classify(
				scanner.Entry{
					Path:  tt.path,
					IsDir: tt.isDir,
				},
			)

			if got.Category != tt.category {
				t.Errorf(
					"category = %q, want %q",
					got.Category,
					tt.category,
				)
			}

			if got.Risk != tt.risk {
				t.Errorf(
					"risk = %q, want %q",
					got.Risk,
					tt.risk,
				)
			}
		})
	}
}

func TestPathWithin(t *testing.T) {
	tests := []struct {
		path   string
		parent string
		want   bool
	}{
		{`C:\Windows`, `C:\Windows`, true},
		{`C:\Windows\Temp`, `C:\Windows`, true},
		{`c:\WINDOWS\Temp`, `C:\Windows`, true},
		{`C:\WindowsBackup`, `C:\Windows`, false},
		{`D:\Windows`, `C:\Windows`, false},
		{`C:/Windows/Temp`, `C:\Windows`, true},
		{`C:\Windows\..\Users`, `C:\Windows`, false},
		{`C:\Windows`, "", false},
		{"", `C:\Windows`, false},
	}

	for _, tt := range tests {
		if got := pathWithin(tt.path, tt.parent); got != tt.want {
			t.Errorf(
				"pathWithin(%q, %q) = %v, want %v",
				tt.path,
				tt.parent,
				got,
				tt.want,
			)
		}
	}
}

func TestClassifyEntries(t *testing.T) {
	classifier := testClassifier(t)

	entries := []scanner.Entry{
		{
			Name:  "Windows",
			Path:  `C:\Windows`,
			IsDir: true,
			Size:  1000,
		},
		{
			Name:  "unknown",
			Path:  `D:\unknown`,
			IsDir: true,
			Size:  500,
		},
	}

	result := classifier.ClassifyEntries(entries)

	if len(result) != len(entries) {
		t.Fatal("incorrect classification count")
	}

	for i, item := range result {
		if item.Entry != entries[i] {
			t.Fatal("original entry was modified")
		}
	}

	if result[0].Classification.Risk != RiskProtected {
		t.Fatal("Windows directory was not protected")
	}

	if result[1].Classification.Recognized {
		t.Fatal("unknown entry incorrectly recognized")
	}
}

func TestRulePriority(t *testing.T) {
	match := func(path string, isDir bool) bool {
		return true
	}

	classifier := NewClassifierWithRules([]Rule{
		{
			ID:       "low-priority",
			Priority: 10,
			Risk:     RiskLow,
			Match:    match,
		},
		{
			ID:       "high-priority",
			Priority: 100,
			Risk:     RiskProtected,
			Match:    match,
		},
	})

	result := classifier.Classify(
		scanner.Entry{
			Path: `C:\test`,
		},
	)

	if result.RuleID != "high-priority" {
		t.Fatal("higher priority rule did not win")
	}
}

func TestEmptyClassifier(t *testing.T) {
	classifier := NewClassifierWithRules(nil)

	result := classifier.Classify(
		scanner.Entry{
			Path: `D:\test`,
		},
	)

	if result.Recognized || result.Risk != RiskUnknown {
		t.Fatal("expected unknown classification")
	}
}
