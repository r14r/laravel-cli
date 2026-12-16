package builder

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"laravel-cli/lib/config"
	"laravel-cli/lib/utils"
)

func MergeEnvFiles(envSource, commonSource, targetEnv string) error {
	utils.DebugLog("Merging env files. Source: %s, Common: %s, Target: %s", envSource, commonSource, targetEnv)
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
	utils.DebugLog("Env files merged successfully.")
	return nil
}

func CheckViteLeaks(buildDir string) ([]string, error) {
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

func ExecuteDistributionBuild(env string, skipFrontend bool, verbose bool, projectRoot string) {
	utils.DebugLog("Executing distribution build. Env: %s, skipFrontend: %t, verbose: %t, projectRoot: %s", env, skipFrontend, verbose, projectRoot)
	artisanPath := filepath.Join(projectRoot, "artisan")
	if _, err := os.Stat(artisanPath); os.IsNotExist(err) {
		utils.PrintError("Aborted. No 'artisan' binary detected in the current working directory.")
		os.Exit(1)
	}

	utils.PrintStep("⚙️", fmt.Sprintf("Setting up environment context rules for: %s", env))
	envSource := filepath.Join(projectRoot, fmt.Sprintf(".env.%s", env))
	envCommon := filepath.Join(projectRoot, ".env.common")
	envTarget := filepath.Join(projectRoot, ".env")

	if sourceStat, err := os.Stat(envSource); err == nil && !sourceStat.IsDir() {
		if commonStat, err2 := os.Stat(envCommon); err2 == nil && !commonStat.IsDir() {
			utils.DebugLog("Both config blueprints exist: %s, %s. Compiling config matrix...", envSource, envCommon)
			err = MergeEnvFiles(envSource, envCommon, envTarget)
			if err != nil {
				utils.PrintError(fmt.Sprintf("Failed to merge env files: %s", err))
				os.Exit(1)
			}
			if verbose {
				utils.PrintSuccess("Compiled configuration matrix rules dynamically.", true)
			}
		} else {
			utils.PrintError(fmt.Sprintf("Missing required mapping blueprints (.env.%s or .env.common)", env))
			os.Exit(1)
		}
	} else {
		utils.PrintError(fmt.Sprintf("Missing required mapping blueprints (.env.%s or .env.common)", env))
		os.Exit(1)
	}

	utils.PrintStep("🧹", "Clearing active workspace framework cache fragments...")
	err := utils.RunCommand([]string{"php", "artisan", "optimize:clear"}, projectRoot, verbose, true, nil)
	if err != nil {
		os.Exit(1)
	}

	utils.DebugLog("Clearing storage logs...")
	logsDir := filepath.Join(projectRoot, "storage", "logs")
	entries, err := os.ReadDir(logsDir)
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				filePath := filepath.Join(logsDir, entry.Name())
				utils.DebugLog("Removing local log file: %s", filePath)
				os.Remove(filePath)
			}
		}
	}

	utils.PrintStep("🔗", "Refreshing application symbolic assets...")
	err = utils.RunCommand([]string{"php", "artisan", "storage:link", "--force", "--relative"}, projectRoot, verbose, true, nil)
	if err != nil {
		os.Exit(1)
	}

	packageJsonPath := filepath.Join(projectRoot, "package.json")
	if !skipFrontend {
		if stat, err := os.Stat(packageJsonPath); err == nil && !stat.IsDir() {
			utils.PrintStep("📦", fmt.Sprintf("Executing isolated %s frontend asset compilation...", env))

			hotFile := filepath.Join(projectRoot, "public", "hot")
			if _, err := os.Stat(hotFile); err == nil {
				utils.DebugLog("Removing existing local hot file...")
				os.Remove(hotFile)
			}

			buildDir := filepath.Join(projectRoot, "public", "build")
			if _, err := os.Stat(buildDir); err == nil {
				utils.DebugLog("Removing existing public/build folder...")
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

			utils.DebugLog("Determined package manager: %s", pkgManager)
			utils.PrintInfo(fmt.Sprintf("Running clean frontend dependency installation (%s)...", pkgManager), true)

			err = utils.RunCommand(installCmd, projectRoot, verbose, false, nil)
			if err != nil {
				utils.PrintError(fmt.Sprintf("Frontend install failed: %s. Aborting deployment.", err))
				os.Exit(1)
			}

			utils.PrintInfo(fmt.Sprintf("Streaming %s Vite build output...", env), true)
			err = utils.RunCommand(buildCmd, projectRoot, verbose, false, nil)
			if err != nil {
				utils.PrintError(fmt.Sprintf("Frontend build failed: %s. Aborting deployment.", err))
				os.Exit(1)
			}

			if _, err := os.Stat(buildDir); err == nil {
				utils.DebugLog("Checking Vite assets for local host server leaks...")
				leaks, err := CheckViteLeaks(buildDir)
				if err != nil {
					utils.DebugLog("Vite leak check error: %s", err)
				}
				if len(leaks) > 0 {
					utils.PrintWarning("Dev server/Vite host leaks identified inside compiled assets folder!", true)
					for _, leakFile := range leaks {
						utils.PrintInfo(fmt.Sprintf("  ↳ Contaminated file asset: %s", leakFile), true)
					}
				} else {
					if verbose {
						utils.PrintSuccess("Asset integrity check passed.", true)
					}
				}
			} else {
				utils.DebugLog("Vite build directory public/build was not found after building.")
				utils.PrintError("Vite build completed, but the 'public/build' folder was not created!")
				os.Exit(1)
			}
		}
	}

	utils.PrintStep("🏗️", fmt.Sprintf("Staging deployment target payload collection into folder: /%s", config.FolderDist))
	distDir := filepath.Clean(filepath.Join(projectRoot, config.FolderDist))
	if _, err := os.Stat(distDir); err == nil {
		utils.DebugLog("Removing existing local dist directory: %s", distDir)
		os.RemoveAll(distDir)
	}
	err = os.MkdirAll(distDir, 0755)
	if err != nil {
		utils.PrintError(fmt.Sprintf("Failed to create dist directory: %s", err))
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

	utils.DebugLog("Resolved existing sync files: %v", existingFiles)
	utils.DebugLog("Resolved existing sync folders: %v", existingFolders)

	excludePatterns := append([]string{}, config.DefaultExcludes...)
	excludePatterns = append(excludePatterns, config.ProjectExcludes["laravel"]...)

	rsyncCmd := []string{"rsync", "-a", "-L"}
	for _, pat := range excludePatterns {
		rsyncCmd = append(rsyncCmd, fmt.Sprintf("--exclude=%s", pat))
	}
	rsyncCmd = append(rsyncCmd, existingFiles...)
	rsyncCmd = append(rsyncCmd, existingFolders...)
	rsyncCmd = append(rsyncCmd, distDir+"/")

	err = utils.RunCommand(rsyncCmd, projectRoot, verbose, true, nil)
	if err != nil {
		utils.PrintError(fmt.Sprintf("rsync staging failed: %s", err))
		os.Exit(1)
	}

	utils.PrintStep("📁", "Injecting guaranteed runtime workspace storage skeletons...")
	skeletons := []string{
		"bootstrap/cache",
		"storage/logs",
		"storage/framework/cache/data",
		"storage/framework/sessions",
		"storage/framework/views",
	}
	for _, fldr := range skeletons {
		targetFldr := filepath.Join(distDir, fldr)
		utils.DebugLog("Ensuring subdirectory exists inside dist: %s", targetFldr)
		os.MkdirAll(targetFldr, 0755)
	}

	logFile := filepath.Join(distDir, "storage", "logs", "laravel.log")
	utils.DebugLog("Creating storage/logs/laravel.log inside dist")
	if f, err := os.OpenFile(logFile, os.O_RDWR|os.O_CREATE, 0644); err == nil {
		f.Close()
	}

	utils.DebugLog("Removing cached bootstrap files inside dist")
	cacheGlob := filepath.Join(distDir, "bootstrap", "cache", "*.php")
	files, err := filepath.Glob(cacheGlob)
	if err == nil {
		for _, f := range files {
			utils.DebugLog("Removing bootstrap cache file: %s", f)
			os.Remove(f)
		}
	}

	utils.PrintStep("🚀", fmt.Sprintf("Running %s package composition inside /%s...", env, config.FolderDist))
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

	err = utils.RunCommand(composerCmd, distDir, verbose, true, composerEnv)
	if err != nil {
		utils.PrintError("Isolated package optimization failed.")
		os.Exit(1)
	}

	utils.PrintStep("🧹", "Removing non-runtime Composer vendor files from production distribution...")
	pruned, pruneErr := PruneProductionVendor(distDir)
	if pruneErr != nil {
		utils.PrintError(fmt.Sprintf("Production vendor pruning failed: %s", pruneErr))
		os.Exit(1)
	}
	utils.PrintInfo(fmt.Sprintf("Pruned %d non-runtime vendor files.", pruned), true)

	err = utils.RunCommand([]string{"php", "artisan", "optimize:clear"}, distDir, verbose, true, nil)
	if err != nil {
		os.Exit(1)
	}

	utils.DebugLog("Removing cached bootstrap files inside dist again")
	files, err = filepath.Glob(cacheGlob)
	if err == nil {
		for _, f := range files {
			utils.DebugLog("Removing bootstrap cache file: %s", f)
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
	utils.DebugLog("Cleaning up unnecessary targets in production build")
	for _, target := range unnecessaryTargets {
		targetPath := filepath.Join(distDir, target)
		if _, err := os.Stat(targetPath); err == nil {
			utils.DebugLog("Deleting target: %s", targetPath)
			os.RemoveAll(targetPath)
		}
	}

	capitalizedEnv := strings.ToUpper(env[:1]) + env[1:]
	utils.PrintSuccess(fmt.Sprintf("%s application successfully containerized inside local file path: /%s", capitalizedEnv, config.FolderDist), false)
}

func RunClearCache(projectRoot string, verbose bool) {
	utils.PrintStep("⚡", "Clear and Build Cache")

	utils.DebugLog("Clearing artisan cache...")
	utils.RunCommand([]string{"php", "artisan", "-q", "cache:clear"}, projectRoot, verbose, true, nil)
	utils.DebugLog("Caching config...")
	utils.RunCommand([]string{"php", "artisan", "-q", "config:cache"}, projectRoot, verbose, true, nil)

	utils.DebugLog("Clearing events...")
	utils.RunCommand([]string{"php", "artisan", "-q", "event:clear"}, projectRoot, verbose, true, nil)
	utils.DebugLog("Caching events...")
	utils.RunCommand([]string{"php", "artisan", "-q", "event:cache"}, projectRoot, verbose, true, nil)

	utils.DebugLog("Clearing routes...")
	utils.RunCommand([]string{"php", "artisan", "-q", "route:clear"}, projectRoot, verbose, true, nil)
	utils.DebugLog("Caching routes...")
	utils.RunCommand([]string{"php", "artisan", "-q", "route:cache"}, projectRoot, verbose, true, nil)

	utils.DebugLog("Clearing views...")
	utils.RunCommand([]string{"php", "artisan", "-q", "view:clear"}, projectRoot, verbose, true, nil)
	utils.DebugLog("Caching views...")
	utils.RunCommand([]string{"php", "artisan", "-q", "view:cache"}, projectRoot, verbose, true, nil)
}

func RunPrepare(env string, verbose bool, projectRoot string) {
	artisanPath := filepath.Join(projectRoot, "artisan")
	if _, err := os.Stat(artisanPath); os.IsNotExist(err) {
		utils.PrintError("Aborted. No 'artisan' binary detected in the current working directory.")
		os.Exit(1)
	}

	utils.PrintStep("⚙️", fmt.Sprintf("Preparing environment and clearing caches/logs for: %s", env))
	envSource := filepath.Join(projectRoot, fmt.Sprintf(".env.%s", env))
	commonSource := filepath.Join(projectRoot, ".env.common")
	targetEnv := filepath.Join(projectRoot, ".env")

	if sourceStat, err := os.Stat(envSource); err == nil && !sourceStat.IsDir() {
		if commonStat, err2 := os.Stat(commonSource); err2 == nil && !commonStat.IsDir() {
			utils.DebugLog("Both config blueprints exist: %s, %s. Compiling config matrix...", envSource, commonSource)
			err = MergeEnvFiles(envSource, commonSource, targetEnv)
			if err != nil {
				utils.PrintError(fmt.Sprintf("Failed to merge env files: %s", err))
				os.Exit(1)
			}
			if verbose {
				utils.PrintSuccess("Compiled configuration matrix rules dynamically.", true)
			}
		} else {
			utils.PrintError(fmt.Sprintf("Missing required mapping blueprints (.env.%s or .env.common)", env))
			os.Exit(1)
		}
	} else {
		utils.PrintError(fmt.Sprintf("Missing required mapping blueprints (.env.%s or .env.common)", env))
		os.Exit(1)
	}

	utils.PrintStep("🧹", "Clearing active workspace framework cache fragments...")
	utils.DebugLog("Running php artisan optimize:clear locally...")
	utils.RunCommand([]string{"php", "artisan", "optimize:clear"}, projectRoot, verbose, true, nil)

	utils.DebugLog("Clearing storage logs...")
	logsDir := filepath.Join(projectRoot, "storage", "logs")
	entries, err := os.ReadDir(logsDir)
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				filePath := filepath.Join(logsDir, entry.Name())
				utils.DebugLog("Removing log file: %s", filePath)
				os.Remove(filePath)
			}
		}
	}
}
