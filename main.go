package main

import (
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"laravel-cli/lib/builder"
	"laravel-cli/lib/config"
	"laravel-cli/lib/transport"
	"laravel-cli/lib/utils"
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

	targetOpt := flagSet.String("target", config.DefaultSFTPTarget, "SFTP user@host target")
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
			fmt.Println(config.DefaultVersion)
		} else {
			fmt.Printf("laravel-cli v%s (go)\n", config.DefaultVersion)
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

	utils.SetupDebugging(*debugOpt)
	utils.DebugLog("Command line arguments parsed.")

	projectRoot, err := os.Getwd()
	if err != nil {
		utils.PrintError(fmt.Sprintf("Failed to resolve project root: %s", err))
		os.Exit(1)
	}
	utils.DebugLog("Resolved project root directory: %s", projectRoot)

	if *buildOpt {
		buildEnv := env
		if buildEnv == "" {
			buildEnv = "development"
		}
		builder.ExecuteDistributionBuild(buildEnv, *skipFrontendOpt, *verboseOpt, projectRoot)
		os.Exit(0)
	}

	if *clearCacheOpt {
		builder.RunClearCache(projectRoot, *verboseOpt)
		os.Exit(0)
	}

	if *prepareOpt {
		builder.RunPrepare(env, *verboseOpt, projectRoot)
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
	transportOptVal string,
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
		activeSource = config.FolderDist
	}

	distFolder := filepath.Clean(filepath.Join(projectRoot, activeSource))
	utils.DebugLog("Deployment distribution folder resolved to: %s", distFolder)

	folderExists := false
	if stat, err := os.Stat(distFolder); err == nil && stat.IsDir() {
		folderExists = true
	}

	if !folderExists || forceRebuild {
		utils.DebugLog("Staged distribution folder status: exists=%t, forceRebuild=%t", folderExists, forceRebuild)
		utils.PrintWarning("Distribution folder not found. Auto-compiling...", false)
		buildEnv := env
		if buildEnv == "" {
			buildEnv = "production"
		}
		builder.ExecuteDistributionBuild(buildEnv, skipFrontend, verbose, projectRoot)
	}

	var excludePatterns []string
	excludePatterns = append(excludePatterns, exclude...)

	activeExcludeTypes := excludeType
	if len(activeExcludeTypes) == 0 {
		activeExcludeTypes = []string{"laravel"}
	}

	utils.DebugLog("Initial user-specified exclude patterns: %v", excludePatterns)
	for _, raw := range activeExcludeTypes {
		for _, pType := range strings.Split(raw, ",") {
			pType = strings.ToLower(strings.TrimSpace(pType))
			if pType == "" {
				continue
			}
			if rules, exists := config.ProjectExcludes[pType]; exists {
				var finalRules []string
				for _, r := range rules {
					if r == "/vendor" || r == "vendor" {
						continue
					}
					finalRules = append(finalRules, r)
				}
				excludePatterns = append(excludePatterns, finalRules...)
				utils.DebugLog("Added project type '%s' exclude rules: %v", pType, finalRules)
			}
		}
	}

	if !noDefaultExcludes {
		var defaultFiltered []string
		for _, pat := range config.DefaultExcludes {
			if pat != ".env" {
				defaultFiltered = append(defaultFiltered, pat)
			}
		}
		excludePatterns = append(defaultFiltered, excludePatterns...)
		utils.DebugLog("Appended default exclude patterns (excluding '.env')")
	}

	utils.DebugLog("Final resolved list of exclude patterns: %v", excludePatterns)

	base := config.DefaultRemoteBaseSFTP
	if transportOptVal == "rsync" {
		base = config.DefaultRemoteBaseRsync
	}
	utils.DebugLog("Selected transport: %s. Remote base path: %s", transportOptVal, base)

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

	remoteRoot := transport.BuildRemoteRoot(base, domainArg, envArg, destArg, buildDist)
	utils.DebugLog("Determined remote root directory: %s", remoteRoot)

	isSubfolder := false
	if folder != "" {
		cleanFolder := strings.Trim(folder, "/")
		localTarget := filepath.Join(distFolder, cleanFolder)
		utils.DebugLog("Deploying subfolder folder parameter: %s", folder)
		if stat, err := os.Stat(localTarget); err != nil || !stat.IsDir() {
			utils.PrintError(fmt.Sprintf("Folder to deploy does not exist: %s", localTarget))
			return 1
		}
		distFolder = localTarget
		remoteRoot = path.Join(remoteRoot, cleanFolder)
		isSubfolder = true
		utils.DebugLog("Subfolder adjusted paths: distFolder=%s, remoteRoot=%s", distFolder, remoteRoot)
	}

	if transportOptVal == "rsync" {
		utils.DebugLog("Initiating RSYNC transport...")
		status := transport.HandleRsyncTransport(distFolder, remoteRoot, target, excludePatterns, sandbox, verbose || debug, isSubfolder)
		utils.DebugLog("RSYNC transport finished with exit status code: %d", status)
		if status == 0 {
			utils.PrintSuccess("RSYNC: deployment completed.", false)
		}
		return status
	} else {
		utils.DebugLog("Collecting files for SFTP upload...")
		items, err := transport.CollectUploadItems(distFolder, remoteRoot, excludePatterns, hidden, filesOnly)
		if err != nil {
			utils.PrintError(fmt.Sprintf("Failed to collect files: %s", err))
			return 1
		}
		utils.DebugLog("Collected %d items for SFTP transfer", len(items))
		if len(items) == 0 {
			utils.DebugLog("No items to transfer. SFTP sequence finished.")
			return 0
		}
		if sandbox {
			utils.DebugLog("Sandbox mode enabled. Skipping actual SFTP transfer.")
			return 0
		}

		utils.DebugLog("Initiating SFTP transport connection...")
		err = transport.HandleSFTPTransport(items, distFolder, remoteRoot, target, port, verbose || debug, quiet, noConfirm, isSubfolder)
		if err != nil {
			utils.DebugLog("SFTP transport sequence failed: %s", err)
			utils.PrintError(fmt.Sprintf("SFTP error: %s", err))
			return 1
		}
		utils.DebugLog("SFTP transport successfully finished.")
		utils.PrintSuccess("SFTP deployment completed.", false)
		return 0
	}
}
