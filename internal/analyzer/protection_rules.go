package analyzer

import (
	"os"
	"path/filepath"
	"strings"
)

func defaultProtectionRules() []ProtectionRule {
	systemRoot := os.Getenv("SystemRoot")
	userProfile := os.Getenv("USERPROFILE")
	programData := os.Getenv("ProgramData")
	localAppData := os.Getenv("LOCALAPPDATA")
	appData := os.Getenv("APPDATA")

	applicationRoots := []string{
		os.Getenv("ProgramFiles"),
		os.Getenv("ProgramFiles(x86)"),
		os.Getenv("ProgramW6432"),
	}

	return []ProtectionRule{
		{
			ID:     "protect.drive-root",
			Level:  ProtectionCritical,
			Reason: "Root of a filesystem volume.",
			Advice: "Never remove a drive root.",
			Match: func(path string, isDir bool) bool {
				volume := filepath.VolumeName(path)

				return len(volume) == 2 &&
					pathEquals(path, volume+`\`)
			},
		},
		{
			ID:     "protect.windows",
			Level:  ProtectionCritical,
			Reason: "Windows operating system storage.",
			Advice: "Use supported Windows maintenance tools.",
			Match: func(path string, isDir bool) bool {
				return pathWithin(path, systemRoot) ||
					withinDriveRootDirectory(path, "Windows")
			},
		},
		{
			ID:     "protect.boot",
			Level:  ProtectionCritical,
			Reason: "Windows boot or EFI storage.",
			Advice: "Removal may prevent Windows from booting.",
			Match: func(path string, isDir bool) bool {
				return withinDriveRootDirectory(path, "Boot") ||
					withinDriveRootDirectory(path, "EFI") ||
					isDriveRootEntry(path, "bootmgr") ||
					isDriveRootEntry(path, "bootmgr.efi") ||
					isDriveRootEntry(path, "BOOTNXT")
			},
		},
		{
			ID:     "protect.recovery",
			Level:  ProtectionCritical,
			Reason: "Windows recovery environment storage.",
			Advice: "Preserve Windows recovery files.",
			Match: func(path string, isDir bool) bool {
				return withinDriveRootDirectory(
					path,
					"Recovery",
				)
			},
		},
		{
			ID:     "protect.system-volume",
			Level:  ProtectionCritical,
			Reason: "System-managed volume metadata.",
			Advice: "Manage through supported Windows settings.",
			Match: func(path string, isDir bool) bool {
				return withinDriveRootDirectory(
					path,
					"System Volume Information",
				)
			},
		},
		{
			ID:     "protect.system-managed-files",
			Level:  ProtectionCritical,
			Reason: "Windows memory or power management storage.",
			Advice: "Change Windows settings instead of deleting.",
			Match: func(path string, isDir bool) bool {
				return isDriveRootEntry(path, "pagefile.sys") ||
					isDriveRootEntry(path, "hiberfil.sys") ||
					isDriveRootEntry(path, "swapfile.sys")
			},
		},
		{
			ID:     "protect.registry",
			Level:  ProtectionCritical,
			Reason: "Potential Windows user registry hive.",
			Advice: "Do not remove registry hive files.",
			Match: func(path string, isDir bool) bool {
				if isDir {
					return false
				}

				name := pathBase(path)

				return name == "ntuser.dat" ||
					strings.HasPrefix(name, "ntuser.dat.") ||
					name == "usrclass.dat" ||
					strings.HasPrefix(name, "usrclass.dat.")
			},
		},
		{
			ID:     "protect.windows-old",
			Level:  ProtectionManaged,
			Reason: "Previous Windows installation and rollback data.",
			Advice: "Use Windows Storage settings to reclaim space.",
			Match: func(path string, isDir bool) bool {
				return withinDriveRootDirectory(
					path,
					"Windows.old",
				)
			},
		},
		{
			ID:     "protect.windows-upgrade",
			Level:  ProtectionManaged,
			Reason: "Windows installation or upgrade storage.",
			Advice: "Use supported Windows cleanup tools.",
			Match: func(path string, isDir bool) bool {
				return withinDriveRootDirectory(path, "$WINDOWS.~BT") ||
					withinDriveRootDirectory(path, "$WINDOWS.~WS") ||
					withinDriveRootDirectory(path, "$WinREAgent")
			},
		},
		{
			ID:     "protect.windows-apps",
			Level:  ProtectionManaged,
			Reason: "Microsoft Store application storage.",
			Advice: "Manage applications through Windows settings.",
			Match: func(path string, isDir bool) bool {
				if withinDriveRootDirectory(path, "WindowsApps") ||
					withinDriveRootDirectory(path, "WpSystem") ||
					withinDriveRootDirectory(path, "WUDownloadCache") {

					return true
				}

				for _, root := range applicationRoots {
					if root != "" && pathWithin(
						path,
						filepath.Join(root, "WindowsApps"),
					) {
						return true
					}
				}

				return false
			},
		},
		{
			ID:     "protect.program-files",
			Level:  ProtectionManaged,
			Reason: "Installed application files.",
			Advice: "Use the application's uninstall mechanism.",
			Match: func(path string, isDir bool) bool {
				for _, root := range applicationRoots {
					if pathWithin(path, root) {
						return true
					}
				}

				return withinDriveRootDirectory(path, "Program Files") ||
					withinDriveRootDirectory(path, "Program Files (x86)")
			},
		},
		{
			ID:     "protect.program-data",
			Level:  ProtectionManaged,
			Reason: "Shared application data and configuration.",
			Advice: "Use application-specific maintenance tools.",
			Match: func(path string, isDir bool) bool {
				return pathWithin(path, programData) ||
					withinDriveRootDirectory(path, "ProgramData")
			},
		},
		{
			ID:     "protect.recycle-bin",
			Level:  ProtectionManaged,
			Reason: "Windows-managed deleted file storage.",
			Advice: "Empty using supported Recycle Bin functionality.",
			Match: func(path string, isDir bool) bool {
				return withinDriveRootDirectory(
					path,
					"$RECYCLE.BIN",
				)
			},
		},
		{
			ID:     "protect.profile-root",
			Level:  ProtectionPersonal,
			Reason: "User profile or profile container.",
			Advice: "Never remove an entire user profile directly.",
			Match: func(path string, isDir bool) bool {
				if pathEquals(path, userProfile) ||
					isDriveRootEntry(path, "Users") {

					return true
				}

				parent := filepath.Dir(path)

				return isDriveRootEntry(parent, "Users")
			},
		},
		{
			ID:     "protect.appdata-root",
			Level:  ProtectionPersonal,
			Reason: "Application settings and user application data.",
			Advice: "Inspect individual application-specific locations.",
			Match: func(path string, isDir bool) bool {
				if pathEquals(path, localAppData) ||
					pathEquals(path, appData) {

					return true
				}

				if userProfile != "" {
					root := filepath.Join(
						userProfile,
						"AppData",
					)

					for _, candidate := range []string{
						root,
						filepath.Join(root, "Local"),
						filepath.Join(root, "LocalLow"),
						filepath.Join(root, "Roaming"),
					} {
						if pathEquals(path, candidate) {
							return true
						}
					}
				}

				return false
			},
		},
		{
			ID:     "protect.personal-folder",
			Level:  ProtectionPersonal,
			Reason: "Personal storage directory.",
			Advice: "Review individual files; do not remove the entire folder.",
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
					if pathEquals(
						path,
						filepath.Join(userProfile, name),
					) {
						return true
					}
				}

				return false
			},
		},
	}
}

func withinDriveRootDirectory(
	path string,
	name string,
) bool {

	volume := filepath.VolumeName(path)

	if len(volume) != 2 || volume[1] != ':' {
		return false
	}

	return pathWithin(
		path,
		filepath.Join(volume+`\`, name),
	)
}
