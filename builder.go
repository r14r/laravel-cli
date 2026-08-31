package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func mergeEnvFiles(envSource, commonSource, targetEnv string) error {
	debugLog("Merging env files. Source: %s, Common: %s, Target: %s", envSource, commonSource, targetEnv)
	envKeys := make(map[string]bool)

	sourceData, err := os.ReadFile(envSource)
	if err != nil {
		return err
	}
	sourceLines := strings.Split(string(sourceData), "\n")
	for _, line := range sourceLines {
		stripped := strings.TrimSpace(line)
		if stripped == "" || strings.HasPrefix(stripped, "#") {
			continue
		}
		if idx := strings.Index(stripped, "="); idx != -1 {
			key := strings.TrimSpace(stripped[:idx])
			if strings.HasPrefix(key, "export ") {
				key = strings.TrimSpace(strings.TrimPrefix(key, "export "))
			}
			envKeys[key] = true
		}
	}

	commonData, err := os.ReadFile(commonSource)
	if err != nil {
		return err
	}
	commonLines := strings.Split(string(commonData), "\n")
	var filteredCommonLines []string
	for _, line := range commonLines {
		stripped := strings.TrimSpace(line)
		if stripped == "" || strings.HasPrefix(stripped, "#") {
			filteredCommonLines = append(filteredCommonLines, line)
			continue
		}
		if idx := strings.Index(stripped, "="); idx != -1 {
			key := strings.TrimSpace(stripped[:idx])
			if strings.HasPrefix(key, "export ") {
				key = strings.TrimSpace(strings.TrimPrefix(key, "export "))
			}
			if envKeys[key] {
				continue
			}
		}
		filteredCommonLines = append(filteredCommonLines, line)
	}

	mergedContent := strings.Join(sourceLines, "\n") + "\n" + strings.Join(filteredCommonLines, "\n") + "\n"
	err = os.WriteFile(targetEnv, []byte(mergedContent), 0644)
	if err != nil {
		return err
	}
	debugLog("Env files merged successfully.")
	return nil
}

func checkViteLeaks(buildDir string) ([]string, error) {
	var contaminated []string
	err := filepath.Walk(buildDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		content := string(data)
		if strings.Contains(content, "localhost") ||
			strings.Contains(content, "0.0.0.0") ||
			strings.Contains(content, "127.0.0.1") ||
			strings.Contains(content, "5173") {
			rel, _ := filepath.Rel(filepath.Dir(buildDir), path)
			contaminated = append(contaminated, rel)
		}
		return nil
	})
	return contaminated, err
}

func executeDistributionBuild(env string, skipFrontend bool, verbose bool, projectRoot string) {
	debugLog("Executing distribution build. Env: %s, skipFrontend: %t, verbose: %t, projectRoot: %s", env, skipFrontend, verbose, projectRoot)
	artisanPath := filepath.Join(projectRoot, "artisan")
	if _, err := os.Stat(artisanPath); os.IsNotExist(err) {
		printError("Aborted. No 'artisan' binary detected in the current working directory.")
		os.Exit(1)
	}

	printStep("⚙️", fmt.Sprintf("Setting up environment context rules for: %s", env))
	envSource := filepath.Join(projectRoot, fmt.Sprintf(".env.%s", env))
	envCommon := filepath.Join(projectRoot, ".env.common")
	envTarget := filepath.Join(projectRoot, ".env")

	if sourceStat, err := os.Stat(envSource); err == nil && !sourceStat.IsDir() {
		if commonStat, err2 := os.Stat(envCommon); err2 == nil && !commonStat.IsDir() {
			debugLog("Both config blueprints exist: %s, %s. Compiling config matrix...", envSource, envCommon)
			err = mergeEnvFiles(envSource, envCommon, envTarget)
			if err != nil {
				printError(fmt.Sprintf("Failed to merge env files: %s", err))
				os.Exit(1)
			}
			if verbose {
				printSuccess("Compiled configuration matrix rules dynamically.", true)
			}
		} else {
			printError(fmt.Sprintf("Missing required mapping blueprints (.env.%s or .env.common)", env))
			os.Exit(1)
		}
	} else {
		printError(fmt.Sprintf("Missing required mapping blueprints (.env.%s or .env.common)", env))
		os.Exit(1)
	}

	printStep("🧹", "Clearing active workspace framework cache fragments...")
	err := runCommand([]string{"php", "artisan", "optimize:clear"}, projectRoot, verbose, true, nil)
	if err != nil {
		os.Exit(1)
	}

	debugLog("Clearing storage logs...")
	logsDir := filepath.Join(projectRoot, "storage", "logs")
	entries, err := os.ReadDir(logsDir)
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				filePath := filepath.Join(logsDir, entry.Name())
				debugLog("Removing local log file: %s", filePath)
				os.Remove(filePath)
			}
		}
	}

	printStep("🔗", "Refreshing application symbolic assets...")
	err = runCommand([]string{"php", "artisan", "storage:link", "--force", "--relative"}, projectRoot, verbose, true, nil)
	if err != nil {
		os.Exit(1)
	}

	packageJsonPath := filepath.Join(projectRoot, "package.json")
	if !skipFrontend {
		if stat, err := os.Stat(packageJsonPath); err == nil && !stat.IsDir() {
			printStep("📦", fmt.Sprintf("Executing isolated %s frontend asset compilation...", env))

			hotFile := filepath.Join(projectRoot, "public", "hot")
			if _, err := os.Stat(hotFile); err == nil {
				debugLog("Removing existing local hot file...")
				os.Remove(hotFile)
			}

			buildDir := filepath.Join(projectRoot, "public", "build")
			if _, err := os.Stat(buildDir); err == nil {
				debugLog("Removing existing public/build folder...")
				os.RemoveAll(buildDir)
			}

			pkgManager := "npm"
			var installCmd []string
			var buildCmd []string

			if _, err := os.Stat(filepath.Join(projectRoot, "pnpm-lock.yaml")); err == nil {
				pkgManager = "pnpm"
				installCmd = []string{"pnpm", "install", "--frozen-lockfile"}
				buildCmd = []string{"pnpm", "run", "build"}
			} else if _, err := os.Stat(filepath.Join(projectRoot, "yarn.lock")); err == nil {
				pkgManager = "yarn"
				installCmd = []string{"yarn", "install", "--frozen-lockfile"}
				buildCmd = []string{"yarn", "run", "build"}
			} else if _, err := os.Stat(filepath.Join(projectRoot, "package-lock.json")); err == nil {
				pkgManager = "npm"
				installCmd = []string{"npm", "ci"}
				buildCmd = []string{"npm", "run", "build"}
			} else {
				pkgManager = "npm"
				installCmd = []string{"npm", "install"}
				buildCmd = []string{"npm", "run", "build"}
			}

			debugLog("Determined package manager: %s", pkgManager)
			printInfo(fmt.Sprintf("Running clean frontend dependency installation (%s)...", pkgManager), true)

			err = runCommand(installCmd, projectRoot, verbose, false, nil)
			if err != nil {
				printError(fmt.Sprintf("Frontend install failed: %s. Aborting deployment.", err))
				os.Exit(1)
			}

			printInfo(fmt.Sprintf("Streaming %s Vite build output...", env), true)
			err = runCommand(buildCmd, projectRoot, verbose, false, nil)
			if err != nil {
				printError(fmt.Sprintf("Frontend build failed: %s. Aborting deployment.", err))
				os.Exit(1)
			}

			if _, err := os.Stat(buildDir); err == nil {
				debugLog("Checking Vite assets for local host server leaks...")
				leaks, err := checkViteLeaks(buildDir)
				if err != nil {
					debugLog("Vite leak check error: %s", err)
				}
				if len(leaks) > 0 {
					printWarning("Dev server/Vite host leaks identified inside compiled assets folder!", true)
					for _, leakFile := range leaks {
						printInfo(fmt.Sprintf("  ↳ Contaminated file asset: %s", leakFile), true)
					}
				} else {
					if verbose {
						printSuccess("Asset integrity check passed.", true)
					}
				}
			} else {
				debugLog("Vite build directory public/build was not found after building.")
				printError("Vite build completed, but the 'public/build' folder was not created!")
				os.Exit(1)
			}
		}
	}

	printStep("🏗️", fmt.Sprintf("Staging deployment target payload collection into folder: /%s", FolderDist))
	distDir := filepath.Clean(filepath.Join(projectRoot, FolderDist))
	if _, err := os.Stat(distDir); err == nil {
		debugLog("Removing existing local dist directory: %s", distDir)
		os.RemoveAll(distDir)
	}
	err = os.MkdirAll(distDir, 0755)
	if err != nil {
		printError(fmt.Sprintf("Failed to create dist directory: %s", err))
		os.Exit(1)
	}

	syncFolders := []string{"app", "bootstrap", "config", "database", "public", "resources", "routes", "storage"}
	syncFiles := []string{"artisan", ".env", "composer.json", "composer.lock"}

	optionalTargets := []string{"composer", "composer.phar", "server.php"}
	for _, target := range optionalTargets {
		if _, err := os.Stat(filepath.Join(projectRoot, target)); err == nil {
			syncFiles = append(syncFiles, target)
		}
	}

	var existingFiles []string
	var existingFolders []string
	for _, f := range syncFiles {
		if _, err := os.Stat(filepath.Join(projectRoot, f)); err == nil {
			existingFiles = append(existingFiles, f)
		}
	}
	for _, f := range syncFolders {
		if _, err := os.Stat(filepath.Join(projectRoot, f)); err == nil {
			existingFolders = append(existingFolders, f)
		}
	}

	debugLog("Resolved existing sync files: %v", existingFiles)
	debugLog("Resolved existing sync folders: %v", existingFolders)

	excludePatterns := append([]string{}, DefaultExcludes...)
	excludePatterns = append(excludePatterns, ProjectExcludes["laravel"]...)

	rsyncCmd := []string{"rsync", "-a", "-L"}
	for _, pat := range excludePatterns {
		rsyncCmd = append(rsyncCmd, fmt.Sprintf("--exclude=%s", pat))
	}
	rsyncCmd = append(rsyncCmd, existingFiles...)
	rsyncCmd = append(rsyncCmd, existingFolders...)
	rsyncCmd = append(rsyncCmd, distDir+"/")

	err = runCommand(rsyncCmd, projectRoot, verbose, true, nil)
	if err != nil {
		printError(fmt.Sprintf("rsync staging failed: %s", err))
		os.Exit(1)
	}

	printStep("📁", "Injecting guaranteed runtime workspace storage skeletons...")
	skeletons := []string{
		"bootstrap/cache",
		"storage/logs",
		"storage/framework/cache/data",
		"storage/framework/sessions",
		"storage/framework/views",
	}
	for _, fldr := range skeletons {
		targetFldr := filepath.Join(distDir, fldr)
		debugLog("Ensuring subdirectory exists inside dist: %s", targetFldr)
		os.MkdirAll(targetFldr, 0755)
	}

	logFile := filepath.Join(distDir, "storage", "logs", "laravel.log")
	debugLog("Creating storage/logs/laravel.log inside dist")
	if f, err := os.OpenFile(logFile, os.O_RDWR|os.O_CREATE, 0644); err == nil {
		f.Close()
	}

	debugLog("Removing cached bootstrap files inside dist")
	cacheGlob := filepath.Join(distDir, "bootstrap", "cache", "*.php")
	files, err := filepath.Glob(cacheGlob)
	if err == nil {
		for _, f := range files {
			debugLog("Removing bootstrap cache file: %s", f)
			os.Remove(f)
		}
	}

	printStep("🚀", fmt.Sprintf("Running %s package composition inside /%s...", env, FolderDist))
	composerEnv := map[string]string{
		"APP_ENV":       "testing",
		"DB_CONNECTION": "sqlite",
		"DB_DATABASE":   ":memory:",
	}

	composerCmd := []string{
		"composer", "install", "--no-dev", "--no-interaction",
		"--prefer-dist", "--optimize-autoloader", "--classmap-authoritative",
		"--no-progress",
	}

	err = runCommand(composerCmd, distDir, verbose, true, composerEnv)
	if err != nil {
		printError("Isolated package optimization failed.")
		os.Exit(1)
	}

	err = runCommand([]string{"php", "artisan", "optimize:clear"}, distDir, verbose, true, nil)
	if err != nil {
		os.Exit(1)
	}

	debugLog("Removing cached bootstrap files inside dist again")
	files, err = filepath.Glob(cacheGlob)
	if err == nil {
		for _, f := range files {
			debugLog("Removing bootstrap cache file: %s", f)
			os.Remove(f)
		}
	}

	unnecessaryTargets := []string{
		"node_modules",
		"vite.config.js",
		"vite.config.ts",
		"tailwind.config.js",
		"tailwind.config.ts",
		"postcss.config.js",
		"phpunit.xml",
		".git",
		".github",
		"tests",
	}
	debugLog("Cleaning up unnecessary targets in production build")
	for _, target := range unnecessaryTargets {
		targetPath := filepath.Join(distDir, target)
		if _, err := os.Stat(targetPath); err == nil {
			debugLog("Deleting target: %s", targetPath)
			os.RemoveAll(targetPath)
		}
	}

	capitalizedEnv := strings.ToUpper(env[:1]) + env[1:]
	printSuccess(fmt.Sprintf("%s application successfully containerized inside local file path: /%s", capitalizedEnv, FolderDist), false)
}

func runClearCache(projectRoot string, verbose bool) {
	printStep("⚡", "Clear and Build Cache")

	debugLog("Clearing artisan cache...")
	runCommand([]string{"php", "artisan", "-q", "cache:clear"}, projectRoot, verbose, true, nil)
	debugLog("Caching config...")
	runCommand([]string{"php", "artisan", "-q", "config:cache"}, projectRoot, verbose, true, nil)

	debugLog("Clearing events...")
	runCommand([]string{"php", "artisan", "-q", "event:clear"}, projectRoot, verbose, true, nil)
	debugLog("Caching events...")
	runCommand([]string{"php", "artisan", "-q", "event:cache"}, projectRoot, verbose, true, nil)

	debugLog("Clearing routes...")
	runCommand([]string{"php", "artisan", "-q", "route:clear"}, projectRoot, verbose, true, nil)
	debugLog("Caching routes...")
	runCommand([]string{"php", "artisan", "-q", "route:cache"}, projectRoot, verbose, true, nil)

	debugLog("Clearing views...")
	runCommand([]string{"php", "artisan", "-q", "view:clear"}, projectRoot, verbose, true, nil)
	debugLog("Caching views...")
	runCommand([]string{"php", "artisan", "-q", "view:cache"}, projectRoot, verbose, true, nil)
}

func runPrepare(env string, verbose bool, projectRoot string) {
	artisanPath := filepath.Join(projectRoot, "artisan")
	if _, err := os.Stat(artisanPath); os.IsNotExist(err) {
		printError("Aborted. No 'artisan' binary detected in the current working directory.")
		os.Exit(1)
	}

	printStep("⚙️", fmt.Sprintf("Preparing environment and clearing caches/logs for: %s", env))
	envSource := filepath.Join(projectRoot, fmt.Sprintf(".env.%s", env))
	commonSource := filepath.Join(projectRoot, ".env.common")
	targetEnv := filepath.Join(projectRoot, ".env")

	if sourceStat, err := os.Stat(envSource); err == nil && !sourceStat.IsDir() {
		if commonStat, err2 := os.Stat(commonSource); err2 == nil && !commonStat.IsDir() {
			debugLog("Both config blueprints exist: %s, %s. Compiling config matrix...", envSource, commonSource)
			err = mergeEnvFiles(envSource, commonSource, targetEnv)
			if err != nil {
				printError(fmt.Sprintf("Failed to merge env files: %s", err))
				os.Exit(1)
			}
			if verbose {
				printSuccess("Compiled configuration matrix rules dynamically.", true)
			}
		} else {
			printError(fmt.Sprintf("Missing required mapping blueprints (.env.%s or .env.common)", env))
			os.Exit(1)
		}
	} else {
		printError(fmt.Sprintf("Missing required mapping blueprints (.env.%s or .env.common)", env))
		os.Exit(1)
	}

	printStep("🧹", "Clearing active workspace framework cache fragments...")
	debugLog("Running php artisan optimize:clear locally...")
	runCommand([]string{"php", "artisan", "optimize:clear"}, projectRoot, verbose, true, nil)

	debugLog("Clearing storage logs...")
	logsDir := filepath.Join(projectRoot, "storage", "logs")
	entries, err := os.ReadDir(logsDir)
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				filePath := filepath.Join(logsDir, entry.Name())
				debugLog("Removing log file: %s", filePath)
				os.Remove(filePath)
			}
		}
	}
}
