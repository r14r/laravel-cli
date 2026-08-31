package main

import (
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type stringSlice []string

func (s *stringSlice) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSlice) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func main() {
	flagSet := flag.NewFlagSet("laravel-cli", flag.ExitOnError)

	versionOpt := flagSet.Bool("version", false, "Show the current version and exit.")
	onlyVersionOpt := flagSet.Bool("only-version", false, "Print only the version number (used with --version).")

	buildOpt := flagSet.Bool("build", false, "Compile workspace dynamically into dist.")
	deployOpt := flagSet.Bool("deploy", false, "Deploy distribution package.")
	clearCacheOpt := flagSet.Bool("clear-cache", false, "Clear and build all Laravel caches.")
	prepareOpt := flagSet.Bool("prepare", false, "Prepare environment files and clear caches/logs.")

	envOpt := flagSet.String("env", "", "Environment: dev, prod, test")
	domainOpt := flagSet.String("domain", "", "Domain name")
	sourceOpt := flagSet.String("source", "", "Active source directory (defaults to ../app.dist)")
	destOpt := flagSet.String("dest", "", "Remote destination path")

	skipFrontendOpt := flagSet.Bool("skip-frontend", false, "Skip Vite compilation")
	forceRebuildOpt := flagSet.Bool("force-rebuild", false, "Force rebuild distribution package")
	transportOpt := flagSet.String("transport", "rsync", "Transport: rsync, sftp")
	sandboxOpt := flagSet.Bool("sandbox", false, "Run in dry-run/sandbox mode")
	verboseOpt := flagSet.Bool("verbose", false, "Enable verbose output")
	debugOpt := flagSet.Bool("debug", false, "Enable debug logging")
	quietOpt := flagSet.Bool("quiet", false, "Suppress output")

	targetOpt := flagSet.String("target", DefaultSFTPTarget, "SFTP user@host target")
	portOpt := flagSet.Int("port", 22, "SFTP port")

	var excludeOpt stringSlice
	flagSet.Var(&excludeOpt, "exclude", "Patterns to exclude from deployment (can be repeated)")

	var excludeTypeOpt stringSlice
	flagSet.Var(&excludeTypeOpt, "exclude-type", "Project type excludes (defaults to 'laravel', can be repeated)")

	noDefaultExcludesOpt := flagSet.Bool("no-default-excludes", false, "Disable default exclude rules")
	hiddenOpt := flagSet.Bool("hidden", false, "Include hidden files in transfer")
	filesOnlyOpt := flagSet.Bool("files-only", false, "Transfer only files directly in directory (SFTP only)")
	noConfirmOpt := flagSet.Bool("no-confirm", false, "Do not confirm SFTP transfers")
	folderOpt := flagSet.String("folder", "", "Deploy only a specific subfolder path")
	buildDistOpt := flagSet.Bool("build-dist", false, "Only deploy build app to dist remote directory")

	flagSet.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage of laravel-cli:\n")
		flagSet.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nSample Usages:\n  ./laravel-cli --deploy --domain app.de --env prod\n")
	}

	err := flagSet.Parse(os.Args[1:])
	if err != nil {
		flagSet.Usage()
		os.Exit(2)
	}

	if *versionOpt {
		if *onlyVersionOpt {
			fmt.Println(DefaultVersion)
		} else {
			fmt.Printf("laravel-cli v%s (go)\n", DefaultVersion)
		}
		os.Exit(0)
	}

	actionCount := 0
	if *buildOpt {
		actionCount++
	}
	if *deployOpt {
		actionCount++
	}
	if *clearCacheOpt {
		actionCount++
	}
	if *prepareOpt {
		actionCount++
	}

	if actionCount == 0 {
		fmt.Fprintln(os.Stderr, "Error: one of --build, --deploy, --clear-cache, or --prepare is required")
		flagSet.Usage()
		os.Exit(2)
	}
	if actionCount > 1 {
		fmt.Fprintln(os.Stderr, "Error: actions --build, --deploy, --clear-cache, and --prepare are mutually exclusive")
		flagSet.Usage()
		os.Exit(2)
	}

	if *folderOpt != "" && !*deployOpt {
		fmt.Fprintln(os.Stderr, "Error: --folder can only be used with --deploy")
		os.Exit(2)
	}
	if *buildDistOpt && !*deployOpt {
		fmt.Fprintln(os.Stderr, "Error: --build-dist can only be used with --deploy")
		os.Exit(2)
	}
	if *prepareOpt && *envOpt == "" {
		fmt.Fprintln(os.Stderr, "Error: --prepare requires --env")
		os.Exit(2)
	}

	env := *envOpt
	if env == "dev" {
		env = "development"
	} else if env == "prod" {
		env = "production"
	}

	setupDebugging(*debugOpt)
	debugLog("Command line arguments parsed.")

	projectRoot, err := os.Getwd()
	if err != nil {
		printError(fmt.Sprintf("Failed to resolve project root: %s", err))
		os.Exit(1)
	}
	debugLog("Resolved project root directory: %s", projectRoot)

	if *buildOpt {
		buildEnv := env
		if buildEnv == "" {
			buildEnv = "development"
		}
		executeDistributionBuild(buildEnv, *skipFrontendOpt, *verboseOpt, projectRoot)
		os.Exit(0)
	}

	if *clearCacheOpt {
		runClearCache(projectRoot, *verboseOpt)
		os.Exit(0)
	}

	if *prepareOpt {
		runPrepare(env, *verboseOpt, projectRoot)
		os.Exit(0)
	}

	if *deployOpt {
		status := runDeploymentSequence(
			env, *domainOpt, *sourceOpt, *destOpt,
			*skipFrontendOpt, *forceRebuildOpt, *transportOpt,
			*sandboxOpt, *verboseOpt, *debugOpt, *quietOpt,
			*targetOpt, *portOpt, excludeOpt, excludeTypeOpt,
			*noDefaultExcludesOpt, *hiddenOpt, *filesOnlyOpt,
			*noConfirmOpt, *folderOpt, *buildDistOpt,
			projectRoot,
		)
		os.Exit(status)
	}
}

func runDeploymentSequence(
	env, domain, source, dest string,
	skipFrontend, forceRebuild bool,
	transport string,
	sandbox, verbose, debug, quiet bool,
	target string,
	port int,
	exclude, excludeType []string,
	noDefaultExcludes, hidden, filesOnly, noConfirm bool,
	folder string,
	buildDist bool,
	projectRoot string,
) int {
	activeSource := source
	if activeSource == "" {
		activeSource = FolderDist
	}

	distFolder := filepath.Clean(filepath.Join(projectRoot, activeSource))
	debugLog("Deployment distribution folder resolved to: %s", distFolder)

	folderExists := false
	if stat, err := os.Stat(distFolder); err == nil && stat.IsDir() {
		folderExists = true
	}

	if !folderExists || forceRebuild {
		debugLog("Staged distribution folder status: exists=%t, forceRebuild=%t", folderExists, forceRebuild)
		printWarning("Distribution folder not found. Auto-compiling...", false)
		buildEnv := env
		if buildEnv == "" {
			buildEnv = "production"
		}
		executeDistributionBuild(buildEnv, skipFrontend, verbose, projectRoot)
	}

	var excludePatterns []string
	excludePatterns = append(excludePatterns, exclude...)

	activeExcludeTypes := excludeType
	if len(activeExcludeTypes) == 0 {
		activeExcludeTypes = []string{"laravel"}
	}

	debugLog("Initial user-specified exclude patterns: %v", excludePatterns)
	for _, raw := range activeExcludeTypes {
		for _, pType := range strings.Split(raw, ",") {
			pType = strings.ToLower(strings.TrimSpace(pType))
			if pType == "" {
				continue
			}
			if rules, exists := ProjectExcludes[pType]; exists {
				var finalRules []string
				for _, r := range rules {
					if r == "/vendor" || r == "vendor" {
						continue
					}
					finalRules = append(finalRules, r)
				}
				excludePatterns = append(excludePatterns, finalRules...)
				debugLog("Added project type '%s' exclude rules: %v", pType, finalRules)
			}
		}
	}

	if !noDefaultExcludes {
		var defaultFiltered []string
		for _, pat := range DefaultExcludes {
			if pat != ".env" {
				defaultFiltered = append(defaultFiltered, pat)
			}
		}
		excludePatterns = append(defaultFiltered, excludePatterns...)
		debugLog("Appended default exclude patterns (excluding '.env')")
	}

	debugLog("Final resolved list of exclude patterns: %v", excludePatterns)

	base := DefaultRemoteBaseSFTP
	if transport == "rsync" {
		base = DefaultRemoteBaseRsync
	}
	debugLog("Selected transport: %s. Remote base path: %s", transport, base)

	var envArg *string
	if env != "" {
		envArg = &env
	}
	var domainArg *string
	if domain != "" {
		domainArg = &domain
	}
	var destArg *string
	if dest != "" {
		destArg = &dest
	}

	remoteRoot := buildRemoteRoot(base, domainArg, envArg, destArg, buildDist)
	debugLog("Determined remote root directory: %s", remoteRoot)

	isSubfolder := false
	if folder != "" {
		cleanFolder := strings.Trim(folder, "/")
		localTarget := filepath.Join(distFolder, cleanFolder)
		debugLog("Deploying subfolder folder parameter: %s", folder)
		if stat, err := os.Stat(localTarget); err != nil || !stat.IsDir() {
			printError(fmt.Sprintf("Folder to deploy does not exist: %s", localTarget))
			return 1
		}
		distFolder = localTarget
		remoteRoot = path.Join(remoteRoot, cleanFolder)
		isSubfolder = true
		debugLog("Subfolder adjusted paths: distFolder=%s, remoteRoot=%s", distFolder, remoteRoot)
	}

	if transport == "rsync" {
		debugLog("Initiating RSYNC transport...")
		status := handleRsyncTransport(distFolder, remoteRoot, target, excludePatterns, sandbox, verbose || debug, isSubfolder)
		debugLog("RSYNC transport finished with exit status code: %d", status)
		if status == 0 {
			printSuccess("RSYNC: deployment completed.", false)
		}
		return status
	} else {
		debugLog("Collecting files for SFTP upload...")
		items, err := collectUploadItems(distFolder, remoteRoot, excludePatterns, hidden, filesOnly)
		if err != nil {
			printError(fmt.Sprintf("Failed to collect files: %s", err))
			return 1
		}
		debugLog("Collected %d items for SFTP transfer", len(items))
		if len(items) == 0 {
			debugLog("No items to transfer. SFTP sequence finished.")
			return 0
		}
		if sandbox {
			debugLog("Sandbox mode enabled. Skipping actual SFTP transfer.")
			return 0
		}

		debugLog("Initiating SFTP transport connection...")
		err = handleSFTPTransport(items, distFolder, remoteRoot, target, port, verbose || debug, quiet, noConfirm, isSubfolder)
		if err != nil {
			debugLog("SFTP transport sequence failed: %s", err)
			printError(fmt.Sprintf("SFTP error: %s", err))
			return 1
		}
		debugLog("SFTP transport successfully finished.")
		printSuccess("SFTP deployment completed.", false)
		return 0
	}
}
