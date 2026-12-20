package analyzer

import (
	"os"
	"path/filepath"
)

func defaultRules() []Rule {
	systemRoot := os.Getenv("SystemRoot")
	userProfile := os.Getenv("USERPROFILE")

	rules := []Rule{
		{
			ID:       "windows.system-directory",
			Name:     "Windows system storage",
			Priority: 1000,
			Category: CategorySystem,
			Risk:     RiskProtected,
			Description: "Files belonging to the " +
				"Windows operating system.",
			Advice: "Do not remove manually. " +
				"Use supported Windows maintenance tools.",
			Match: func(path string, isDir bool) bool {
				return pathWithin(path, systemRoot)
			},
		},
		{
			ID:       "windows.system-managed-file",
			Name:     "System-managed file",
			Priority: 1000,
			Category: CategorySystem,
			Risk:     RiskProtected,
			Description: "A file managed by Windows " +
				"for memory or power management.",
			Advice: "Do not delete directly.",
			Match: func(path string, isDir bool) bool {
				if isDir {
					return false
				}

				for _, name := range []string{
					"pagefile.sys",
					"hiberfil.sys",
					"swapfile.sys",
				} {
					if isDriveRootEntry(path, name) {
						return true
					}
				}

				return false
			},
		},
		{
			ID:       "windows.system-volume",
			Name:     "System Volume Information",
			Priority: 1000,
			Category: CategorySystem,
			Risk:     RiskProtected,
			Description: "Windows volume metadata " +
				"and system-managed storage.",
			Advice: "Do not remove manually.",
			Match: func(path string, isDir bool) bool {
				volume := filepath.VolumeName(path)

				if len(volume) != 2 ||
					volume[1] != ':' {
					return false
				}

				return pathWithin(
					path,
					filepath.Join(
						volume+"\\",
						"System Volume Information",
					),
				)
			},
		},
		{
			ID:       "windows.recycle-bin",
			Name:     "Recycle Bin",
			Priority: 800,
			Category: CategoryRecycleBin,
			Risk:     RiskModerate,
			Description: "Deleted files retained " +
				"for possible recovery.",
			Advice: "Empty using Windows Recycle Bin " +
				"functionality after reviewing its contents.",
			Match: func(path string, isDir bool) bool {
				return isDir &&
					isDriveRootEntry(path, "$RECYCLE.BIN")
			},
		},
		{
			ID:       "windows.program-files",
			Name:     "Installed applications",
			Priority: 800,
			Category: CategoryApplication,
			Risk:     RiskHigh,
			Description: "Storage used by installed " +
				"Windows applications.",
			Advice: "Uninstall applications using " +
				"their supported uninstall mechanism.",
			Match: func(path string, isDir bool) bool {
				for _, env := range []string{
					"ProgramFiles",
					"ProgramFiles(x86)",
					"ProgramW6432",
				} {
					if pathWithin(path, os.Getenv(env)) {
						return true
					}
				}

				return false
			},
		},
		{
			ID:       "windows.user-data",
			Name:     "Personal files",
			Priority: 700,
			Category: CategoryUserData,
			Risk:     RiskHigh,
			Description: "A conventional personal " +
				"storage directory.",
			Advice: "Review individual files before removal.",
			Match: func(path string, isDir bool) bool {
				if userProfile == "" {
					return false
				}

				for _, name := range []string{
					"Desktop",
					"Documents",
					"Downloads",
					"Pictures",
					"Videos",
					"Music",
				} {
					if pathWithin(
						path,
						filepath.Join(userProfile, name),
					) {
						return true
					}
				}

				return false
			},
		},
		{
			ID:       "developer.node-modules",
			Name:     "Node.js dependencies",
			Priority: 100,
			Category: CategoryDependency,
			Risk:     RiskModerate,
			Description: "A directory conventionally " +
				"used for Node.js project dependencies.",
			Advice: "Dependencies may be reinstallable. " +
				"Verify the project and package manifests first.",
			Match: func(path string, isDir bool) bool {
				return isDir &&
					pathBase(path) == "node_modules"
			},
		},
	}
	rules = append(rules, developerCacheRules()...)
	rules = append(rules, browserCacheRules()...)
	rules = append(rules, applicationCacheRules()...)
	rules = append(rules, installedApplicationRules()...)

	return rules
}
