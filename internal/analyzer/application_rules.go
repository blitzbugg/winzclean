package analyzer

func installedApplicationRules() []Rule {
	return []Rule{
		{
			ID:       "application.android-sdk",
			Name:     "Android SDK",
			Priority: 600,
			Category: CategoryApplication,
			Risk:     RiskHigh,
			Description: "Android development tools, platforms " +
				"and installed SDK components.",
			Advice: "Use Android Studio SDK Manager to remove " +
				"unused SDK versions and components.",
			Match: directoryAt(
				envPath("LOCALAPPDATA", "Android", "Sdk"),
			),
		},
		{
			ID:       "application.android-avd",
			Name:     "Android virtual devices",
			Priority: 600,
			Category: CategoryApplication,
			Risk:     RiskHigh,
			Description: "Android emulator virtual devices " +
				"and associated device data.",
			Advice: "Remove unused virtual devices through " +
				"Android Studio Device Manager.",
			Match: directoryAt(
				envPath("USERPROFILE", ".android", "avd"),
			),
		},
		{
			ID:       "application.steam-library",
			Name:     "Potential Steam game library",
			Priority: 600,
			Category: CategoryApplication,
			Risk:     RiskHigh,
			Description: "A directory conventionally used " +
				"for installed Steam games.",
			Advice: "Verify through Steam Storage settings. " +
				"Uninstall games through Steam.",
			Match: directoryNamed("SteamLibrary"),
		},
		{
			ID:       "application.steam-games",
			Name:     "Potential Steam application storage",
			Priority: 600,
			Category: CategoryApplication,
			Risk:     RiskHigh,
			Description: "Potential Steam game installations " +
				"and application metadata.",
			Advice: "Manage installed games through Steam.",
			Match:  directoryNamed("steamapps"),
		},
		{
			ID:          "application.vscode-extensions",
			Name:        "Visual Studio Code extensions",
			Priority:    600,
			Category:    CategoryApplication,
			Risk:        RiskHigh,
			Description: "Installed Visual Studio Code extensions.",
			Advice:      "Uninstall unused extensions through VS Code.",
			Match: directoryAt(
				envPath("USERPROFILE", ".vscode", "extensions"),
			),
		},
	}
}
