package analyzer

import (
	"testing"

	"github.com/blitzbugg/winzclean/internal/scanner"
)

func setupProtectionEnvironment(t *testing.T) {
	t.Helper()

	t.Setenv("SystemRoot", `C:\Windows`)
	t.Setenv("USERPROFILE", `C:\Users\Test`)
	t.Setenv("ProgramFiles", `C:\Program Files`)
	t.Setenv("ProgramFiles(x86)", `C:\Program Files (x86)`)
	t.Setenv("ProgramW6432", `C:\Program Files`)
	t.Setenv("ProgramData", `C:\ProgramData`)
	t.Setenv("LOCALAPPDATA", `C:\Users\Test\AppData\Local`)
	t.Setenv("APPDATA", `C:\Users\Test\AppData\Roaming`)
}

func TestProtectionPolicy(t *testing.T) {
	setupProtectionEnvironment(t)

	policy := NewProtectionPolicy()

	tests := []struct {
		name  string
		path  string
		isDir bool
		want  ProtectionLevel
	}{
		{"C drive root", `C:\`, true, ProtectionCritical},
		{"D drive root", `D:\`, true, ProtectionCritical},
		{"Windows", `C:\Windows`, true, ProtectionCritical},
		{"System32", `C:\Windows\System32`, true, ProtectionCritical},
		{"SysWOW64", `C:\Windows\SysWOW64`, true, ProtectionCritical},
		{"WinSxS", `C:\Windows\WinSxS`, true, ProtectionCritical},
		{"Installer", `C:\Windows\Installer`, true, ProtectionCritical},
		{"Windows Temp", `C:\Windows\Temp`, true, ProtectionCritical},
		{"Other Windows installation", `D:\Windows`, true, ProtectionCritical},
		{"Registry", `C:\Windows\System32\config\SYSTEM`, false, ProtectionCritical},
		{"Boot", `C:\Boot`, true, ProtectionCritical},
		{"Boot config", `C:\Boot\BCD`, false, ProtectionCritical},
		{"EFI", `D:\EFI`, true, ProtectionCritical},
		{"Boot manager", `C:\bootmgr`, false, ProtectionCritical},
		{"Recovery", `D:\Recovery`, true, ProtectionCritical},
		{"System volume", `D:\System Volume Information`, true, ProtectionCritical},
		{"Pagefile", `C:\pagefile.sys`, false, ProtectionCritical},
		{"Hibernation", `C:\hiberfil.sys`, false, ProtectionCritical},
		{"Swapfile", `C:\swapfile.sys`, false, ProtectionCritical},
		{"User registry", `C:\Users\Test\NTUSER.DAT`, false, ProtectionCritical},
		{"Registry log", `C:\Users\Test\NTUSER.DAT.LOG1`, false, ProtectionCritical},
		{"User class hive", `C:\Users\Test\AppData\Local\Microsoft\Windows\UsrClass.dat`, false, ProtectionCritical},
		{"Previous Windows", `C:\Windows.old`, true, ProtectionManaged},
		{"Previous Windows child", `C:\Windows.old\Users`, true, ProtectionManaged},
		{"Upgrade storage", `C:\$WINDOWS.~BT`, true, ProtectionManaged},
		{"WindowsApps", `C:\Program Files\WindowsApps`, true, ProtectionManaged},
		{"Secondary WindowsApps", `D:\WindowsApps`, true, ProtectionManaged},
		{"WpSystem", `D:\WpSystem`, true, ProtectionManaged},
		{"Program Files", `C:\Program Files`, true, ProtectionManaged},
		{"Program Files x86", `C:\Program Files (x86)`, true, ProtectionManaged},
		{"ProgramData", `C:\ProgramData`, true, ProtectionManaged},
		{"Recycle Bin", `D:\$RECYCLE.BIN`, true, ProtectionManaged},
		{"Recycle Bin child", `D:\$RECYCLE.BIN\S-1-5-21`, true, ProtectionManaged},
		{"Users root", `C:\Users`, true, ProtectionPersonal},
		{"Current profile", `C:\Users\Test`, true, ProtectionPersonal},
		{"Other profile", `C:\Users\Other`, true, ProtectionPersonal},
		{"AppData", `C:\Users\Test\AppData`, true, ProtectionPersonal},
		{"Local AppData", `C:\Users\Test\AppData\Local`, true, ProtectionPersonal},
		{"Roaming AppData", `C:\Users\Test\AppData\Roaming`, true, ProtectionPersonal},
		{"Documents", `C:\Users\Test\Documents`, true, ProtectionPersonal},
		{"Downloads", `C:\Users\Test\Downloads`, true, ProtectionPersonal},
		{"Case insensitive", `c:\WINDOWS\system32`, true, ProtectionCritical},
		{"WindowsBackup", `C:\WindowsBackup`, true, ProtectionNone},
		{"ProgramFilesBackup", `C:\Program Files Backup`, true, ProtectionNone},
		{"RecoveryBackup", `D:\RecoveryBackup`, true, ProtectionNone},
		{"Nested Windows folder", `D:\projects\Windows`, true, ProtectionNone},
		{"Developer dependencies", `D:\projects\app\node_modules`, true, ProtectionNone},
		{"User temp", `C:\Users\Test\AppData\Local\Temp`, true, ProtectionNone},
		{"User cache", `C:\Users\Test\AppData\Local\npm-cache`, true, ProtectionNone},
		{"Regular document", `C:\Users\Test\Documents\report.pdf`, false, ProtectionNone},
		{"Unknown storage", `D:\custom-storage`, true, ProtectionNone},
		{"Empty path", "", false, ProtectionInvalid},
		{"Relative path", `projects\app`, true, ProtectionInvalid},
		{"Drive relative", `C:Windows`, true, ProtectionInvalid},
		{"UNC path", `\\server\share`, true, ProtectionInvalid},
		{"Device path", `\\.\C:`, false, ProtectionInvalid},
		{"Extended path", `\\?\C:\Windows`, true, ProtectionInvalid},
		{"Alternate data stream", `C:\test.txt:stream`, false, ProtectionInvalid},
		{"Parent traversal", `C:\Windows\..\test`, true, ProtectionInvalid},
		{"Trailing dot", `C:\Windows.`, true, ProtectionInvalid},
		{"Trailing space", `C:\Windows `, true, ProtectionInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := policy.Check(
				scanner.Entry{
					Path:  tt.path,
					IsDir: tt.isDir,
				},
			)

			if result.Level != tt.want {
				t.Errorf(
					"level = %q, want %q",
					result.Level,
					tt.want,
				)
			}

			wantBlocked := tt.want != ProtectionNone

			if result.Blocked != wantBlocked {
				t.Errorf(
					"blocked = %v, want %v",
					result.Blocked,
					wantBlocked,
				)
			}
		})
	}
}

func TestAssessmentProtectionPrecedence(t *testing.T) {
	setupProtectionEnvironment(t)

	engine := NewAnalyzer()

	result := engine.Assess(
		scanner.Entry{
			Path:  `D:\Windows\node_modules`,
			IsDir: true,
		},
	)

	if result.Classification.Risk != RiskModerate {
		t.Fatal("expected dependency classification")
	}

	if !result.Protection.Blocked {
		t.Fatal("Windows storage must be blocked")
	}

	if result.EffectiveRisk != RiskProtected {
		t.Fatal("protection must override classification")
	}
}

func TestAssessmentUnknownStorage(t *testing.T) {
	setupProtectionEnvironment(t)

	engine := NewAnalyzer()

	result := engine.Assess(
		scanner.Entry{
			Path:  `D:\unknown-storage`,
			IsDir: true,
		},
	)

	if result.Protection.Blocked {
		t.Fatal("unexpected protection rule")
	}

	if result.EffectiveRisk != RiskUnknown {
		t.Fatal("unknown storage must remain unknown")
	}
}

func TestAssessmentPreservesEntries(t *testing.T) {
	setupProtectionEnvironment(t)

	engine := NewAnalyzer()

	entries := []scanner.Entry{
		{
			Name:  "Windows",
			Path:  `C:\Windows`,
			Size:  1000,
			IsDir: true,
		},
		{
			Name:  "node_modules",
			Path:  `D:\app\node_modules`,
			Size:  500,
			IsDir: true,
		},
	}

	results := engine.AssessEntries(entries)

	if len(results) != len(entries) {
		t.Fatal("incorrect assessment count")
	}

	for i, result := range results {
		if result.Entry != entries[i] {
			t.Fatal("original entry was modified")
		}
	}
}

func TestProtectionWithMissingEnvironment(t *testing.T) {
	setupProtectionEnvironment(t)

	for _, name := range []string{
		"SystemRoot",
		"USERPROFILE",
		"ProgramFiles",
		"ProgramFiles(x86)",
		"ProgramW6432",
		"ProgramData",
		"LOCALAPPDATA",
		"APPDATA",
	} {
		t.Setenv(name, "")
	}

	policy := NewProtectionPolicy()

	result := policy.Check(
		scanner.Entry{
			Path:  `C:\Windows\System32`,
			IsDir: true,
		},
	)

	if !result.Blocked {
		t.Fatal("Windows fallback protection failed")
	}
}
