package analyzer

import (
	"os"
	"path/filepath"
	"strings"
)

// envPath prevents missing environment variables
// from producing unintended relative paths.

func envPath(env string, parts ...string) string {
	root := os.Getenv(env)

	if !validProtectionPath(root) {
		return ""
	}

	path := filepath.Join(
		append([]string{root}, parts...)...,
	)

	if !validProtectionPath(path) {
		return ""
	}

	return path
}

func directoryAt(paths ...string) func(string, bool) bool {
	validPaths := make([]string, 0, len(paths))

	for _, candidate := range paths {
		if !validProtectionPath(candidate) {
			continue
		}

		validPaths = append(
			validPaths,
			normalizePath(candidate),
		)
	}

	return func(path string, isDir bool) bool {
		if !isDir || !validProtectionPath(path) {
			return false
		}

		path = normalizePath(path)

		for _, candidate := range validPaths {
			if path == candidate {
				return true
			}
		}

		return false
	}
}

func directoryNamed(name string) func(string, bool) bool {
	return func(path string, isDir bool) bool {
		return isDir &&
			pathBase(path) == strings.ToLower(name)
	}
}

func cacheRule(
	id string,
	name string,
	description string,
	advice string,
	match func(string, bool) bool,
) Rule {
	return Rule{
		ID:          id,
		Name:        name,
		Priority:    500,
		Category:    CategoryCache,
		Risk:        RiskModerate,
		Description: description,
		Advice:      advice,
		Match:       match,
	}
}

func developerCacheRules() []Rule {
	return []Rule{
		cacheRule(
			"cache.npm",
			"npm package cache",
			"Cached npm packages and package metadata.",
			"Inspect using npm cache verify. "+
				"Removal may require downloading packages again.",
			directoryAt(
				envPath("LOCALAPPDATA", "npm-cache"),
				envPath("APPDATA", "npm-cache"),
			),
		),

		cacheRule(
			"cache.pnpm",
			"pnpm package store",
			"Potential content-addressable pnpm package storage.",
			"Verify with pnpm store path. "+
				"Prefer pnpm store prune.",
			directoryNamed(".pnpm-store"),
		),

		cacheRule(
			"cache.pnpm-default",
			"pnpm package store",
			"Default pnpm package storage on Windows.",
			"Verify the configured store and use pnpm store prune.",
			directoryAt(
				envPath("LOCALAPPDATA", "pnpm", "store"),
			),
		),

		cacheRule(
			"cache.yarn",
			"Yarn package cache",
			"Locally cached Yarn package downloads.",
			"Verify the configured cache. "+
				"Packages may need to be downloaded again.",
			directoryAt(
				envPath("LOCALAPPDATA", "Yarn", "Cache"),
				envPath("USERPROFILE", ".yarn", "berry", "cache"),
			),
		),

		cacheRule(
			"cache.pip",
			"Python pip cache",
			"Cached Python package downloads and wheels.",
			"Inspect with pip cache info. "+
				"Prefer pip cache purge when appropriate.",
			directoryAt(
				envPath("LOCALAPPDATA", "pip", "Cache"),
				os.Getenv("PIP_CACHE_DIR"),
			),
		),

		cacheRule(
			"cache.python-bytecode",
			"Python bytecode cache",
			"Potential cached Python bytecode files.",
			"Verify the contents before removal. "+
				"Bytecode may be regenerated when source is available.",
			directoryNamed("__pycache__"),
		),

		cacheRule(
			"cache.go-build",
			"Go build cache",
			"Cached Go compilation and build results.",
			"Prefer go clean -cache. "+
				"Future builds may take longer.",
			directoryAt(
				envPath("LOCALAPPDATA", "go-build"),
				os.Getenv("GOCACHE"),
			),
		),

		cacheRule(
			"cache.go-modules",
			"Go module cache",
			"Downloaded Go module source and metadata.",
			"Prefer go clean -modcache if appropriate. "+
				"Dependencies may need to be downloaded again.",
			directoryAt(
				envPath("USERPROFILE", "go", "pkg", "mod"),
				os.Getenv("GOMODCACHE"),
			),
		),

		cacheRule(
			"cache.gradle",
			"Gradle build cache",
			"Cached Gradle dependencies and build data.",
			"Stop active builds and prefer Gradle's "+
				"supported cache maintenance mechanisms.",
			directoryAt(
				envPath("USERPROFILE", ".gradle", "caches"),
				envPath("GRADLE_USER_HOME", "caches"),
			),
		),

		cacheRule(
			"cache.maven",
			"Maven local repository",
			"Downloaded dependencies and locally installed artifacts.",
			"Review carefully. Locally installed artifacts "+
				"may not be available for download.",
			directoryAt(
				envPath("USERPROFILE", ".m2", "repository"),
			),
		),

		cacheRule(
			"cache.cargo-registry",
			"Cargo registry cache",
			"Downloaded Rust package registry data.",
			"Verify dependency availability before removal.",
			directoryAt(
				envPath("USERPROFILE", ".cargo", "registry"),
				envPath("CARGO_HOME", "registry"),
			),
		),

		cacheRule(
			"cache.cargo-git",
			"Cargo Git cache",
			"Cached Git repositories used by Rust dependencies.",
			"Review before removal. Future builds "+
				"may require downloading dependencies again.",
			directoryAt(
				envPath("USERPROFILE", ".cargo", "git"),
				envPath("CARGO_HOME", "git"),
			),
		),
	}
}

func browserCacheRules() []Rule {
	browsers := []struct {
		id   string
		name string
		root string
	}{
		{
			"chrome",
			"Google Chrome",
			envPath(
				"LOCALAPPDATA",
				"Google", "Chrome", "User Data",
			),
		},
		{
			"edge",
			"Microsoft Edge",
			envPath(
				"LOCALAPPDATA",
				"Microsoft", "Edge", "User Data",
			),
		},
		{
			"brave",
			"Brave",
			envPath(
				"LOCALAPPDATA",
				"BraveSoftware", "Brave-Browser", "User Data",
			),
		},
	}

	rules := make([]Rule, 0, len(browsers))

	for _, browser := range browsers {
		root := browser.root

		rules = append(rules, cacheRule(
			"cache.browser."+browser.id,
			browser.name+" cache",
			"Cached browser resources and rendering data.",
			"Prefer the browser's clear-cache settings. "+
				"Preserve profile data, cookies and passwords.",
			func(path string, isDir bool) bool {
				return isDir &&
					isBrowserCache(path, root)
			},
		))
	}

	return rules
}

func isBrowserCache(path, root string) bool {
	if root == "" || !pathWithin(path, root) {
		return false
	}

	path = normalizePath(path)
	root = normalizePath(root)

	relative, err := filepath.Rel(root, path)

	if err != nil {
		return false
	}

	parts := strings.Split(relative, `\`)

	// Recognize only:
	// User Data\<profile>\<cache>
	if len(parts) != 2 {
		return false
	}

	profile := parts[0]
	cache := parts[1]

	validProfile := profile == "default" ||
		profile == "guest profile" ||
		strings.HasPrefix(profile, "profile ")

	if !validProfile {
		return false
	}

	switch cache {
	case "cache", "code cache", "gpucache":
		return true
	default:
		return false
	}
}

func applicationCacheRules() []Rule {
	return []Rule{
		cacheRule(
			"cache.vscode",
			"Visual Studio Code cache",
			"Cached VS Code application and rendering data.",
			"Close VS Code and inspect before removal.",
			directoryAt(
				envPath("APPDATA", "Code", "Cache"),
				envPath("APPDATA", "Code", "CachedData"),
				envPath("APPDATA", "Code", "GPUCache"),
				envPath("APPDATA", "Code", "Code Cache"),
			),
		),
		{
			ID:          "temporary.user",
			Name:        "User temporary files",
			Priority:    500,
			Category:    CategoryTemporary,
			Risk:        RiskModerate,
			Description: "Temporary storage used by applications.",
			Advice: "Some files may belong to active applications. " +
				"Prefer Windows temporary-file cleanup.",
			Match: directoryAt(
				envPath("LOCALAPPDATA", "Temp"),
			),
		},
	}
}
