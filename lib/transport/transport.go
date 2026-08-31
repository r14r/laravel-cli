package transport

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"laravel-cli/lib/config"
	"laravel-cli/lib/utils"
)

func IsHidden(filePath string) bool {
	parts := strings.Split(filepath.ToSlash(filePath), "/")
	for _, part := range parts {
		if strings.HasPrefix(part, ".") && part != "." && part != ".." {
			return true
		}
	}
	return false
}

func MatchesAnyPattern(value string, patterns []string) bool {
	parts := strings.Split(value, "/")
	for _, pattern := range patterns {
		valToMatch := value
		if strings.HasPrefix(pattern, "/") && !strings.HasPrefix(value, "/") {
			valToMatch = "/" + value
		}
		if matched, _ := filepath.Match(pattern, valToMatch); matched {
			return true
		}

		for _, part := range parts {
			partToMatch := part
			if strings.HasPrefix(pattern, "/") && !strings.HasPrefix(part, "/") {
				partToMatch = "/" + part
			}
			if matched, _ := filepath.Match(pattern, partToMatch); matched {
				return true
			}
		}
	}
	return false
}

func ShouldIncludeFile(relPath string, excludePatterns []string, includeHidden bool) bool {
	if !includeHidden && IsHidden(relPath) {
		return false
	}
	return !MatchesAnyPattern(relPath, excludePatterns)
}

func NormalizeRemotePath(parts ...string) string {
	var cleanParts []string
	for _, part := range parts {
		if part != "" {
			clean := strings.Trim(part, "/")
			if clean != "" {
				cleanParts = append(cleanParts, clean)
			}
		}
	}
	return "/" + strings.Join(cleanParts, "/")
}

func BuildRemoteRoot(remoteBase string, domainArg, envArg, destPath *string, buildDist bool) string {
	utils.DebugLog("Building remote root. Base: %s, buildDist: %t", remoteBase, buildDist)
	envFolder := ""
	if envArg != nil {
		envFolder = *envArg
	}
	if buildDist {
		envFolder = "dist"
	} else if envFolder == "production" {
		envFolder = "prod"
	} else if envFolder == "development" {
		envFolder = "dev"
	}

	domain := ""
	if domainArg != nil {
		domain = *domainArg
	}

	var root string
	if envFolder != "" {
		root = NormalizeRemotePath(remoteBase, domain, envFolder)
	} else {
		root = NormalizeRemotePath(remoteBase, domain)
	}

	if destPath != nil && *destPath != "" {
		root = NormalizeRemotePath(root, *destPath)
	}
	utils.DebugLog("Built remote root path: %s", root)
	return root
}

func CollectUploadItems(source string, remoteRoot string, excludePatterns []string, includeHidden, filesOnly bool) ([]config.UploadItem, error) {
	utils.DebugLog("Collecting upload items. Source: %s, Remote Root: %s, Exclude patterns: %v, Include hidden: %t, Files only: %t", source, remoteRoot, excludePatterns, includeHidden, filesOnly)

	absSource, err := filepath.Abs(source)
	if err != nil {
		return nil, err
	}

	stat, err := os.Stat(absSource)
	if err != nil {
		return nil, err
	}

	var items []config.UploadItem

	if !stat.IsDir() {
		relFile := filepath.Base(absSource)
		if ShouldIncludeFile(relFile, excludePatterns, includeHidden) {
			items = append(items, config.UploadItem{
				LocalFile:  absSource,
				RemoteFile: path.Join(remoteRoot, relFile),
				Size:       stat.Size(),
			})
		}
		utils.DebugLog("Collected single file for upload: %v", items)
		return items, nil
	}

	if filesOnly {
		entries, err := os.ReadDir(absSource)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			localFile := filepath.Join(absSource, entry.Name())
			info, err := entry.Info()
			if err != nil {
				continue
			}
			relFile := entry.Name()
			if ShouldIncludeFile(relFile, excludePatterns, includeHidden) {
				items = append(items, config.UploadItem{
					LocalFile:  localFile,
					RemoteFile: path.Join(remoteRoot, relFile),
					Size:       info.Size(),
				})
			}
		}
		utils.DebugLog("Collected %d files-only items for upload.", len(items))
		return items, nil
	}

	err = filepath.Walk(absSource, func(pathStr string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		relPath, err := filepath.Rel(absSource, pathStr)
		if err != nil {
			return err
		}

		if relPath == "." {
			return nil
		}

		relPathPosix := filepath.ToSlash(relPath)

		if info.IsDir() {
			if !ShouldIncludeFile(relPathPosix, excludePatterns, includeHidden) {
				return filepath.SkipDir
			}
			return nil
		}

		if ShouldIncludeFile(relPathPosix, excludePatterns, includeHidden) {
			items = append(items, config.UploadItem{
				LocalFile:  pathStr,
				RemoteFile: path.Join(remoteRoot, relPathPosix),
				Size:       info.Size(),
			})
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	utils.DebugLog("Recursively collected %d items for upload.", len(items))
	return items, nil
}

func IterRemoteDirs(items []config.UploadItem) []string {
	seen := make(map[string]bool)
	var ordered []string
	for _, item := range items {
		dir := path.Dir(item.RemoteFile)
		if dir == "/" || dir == "." {
			continue
		}
		parts := strings.Split(strings.Trim(dir, "/"), "/")
		current := ""
		for _, part := range parts {
			if part == "" {
				continue
			}
			current = current + "/" + part
			if !seen[current] {
				seen[current] = true
				ordered = append(ordered, current)
			}
		}
	}
	return ordered
}

func GetSSHAuthMethods() ([]ssh.AuthMethod, error) {
	var methods []ssh.AuthMethod

	if socket := os.Getenv("SSH_AUTH_SOCK"); socket != "" {
		if conn, err := net.Dial("unix", socket); err == nil {
			agentClient := agent.NewClient(conn)
			methods = append(methods, ssh.PublicKeysCallback(agentClient.Signers))
			utils.DebugLog("Added ssh-agent authentication method.")
		}
	}

	home, err := os.UserHomeDir()
	if err == nil {
		keyFiles := []string{
			filepath.Join(home, ".ssh", "id_rsa"),
			filepath.Join(home, ".ssh", "id_ed25519"),
			filepath.Join(home, ".ssh", "id_ecdsa"),
			filepath.Join(home, ".ssh", "id_dsa"),
		}
		for _, keyFile := range keyFiles {
			if keyBytes, err := os.ReadFile(keyFile); err == nil {
				signer, err := ssh.ParsePrivateKey(keyBytes)
				if err == nil {
					methods = append(methods, ssh.PublicKeys(signer))
					utils.DebugLog("Added private key auth method: %s", keyFile)
				} else {
					utils.DebugLog("Key %s has passphrase or is invalid: %s", keyFile, err)
				}
			}
		}
	}

	if len(methods) == 0 {
		return nil, fmt.Errorf("no SSH authentication methods found (agent or keys)")
	}
	return methods, nil
}

func ParseTarget(target string) (string, string, error) {
	parts := strings.SplitN(target, "@", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid target format, must be user@host: %s", target)
	}
	return parts[0], parts[1], nil
}

func ConnectSSH(username, hostname string, port int) (*ssh.Client, error) {
	authMethods, err := GetSSHAuthMethods()
	if err != nil {
		return nil, err
	}

	config := &ssh.ClientConfig{
		User:            username,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         30 * time.Second,
	}

	addr := fmt.Sprintf("%s:%d", hostname, port)
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return nil, err
	}
	return client, nil
}

type ProgressBar struct {
	Total   int
	Current int
	Quiet   bool
}

func (pb *ProgressBar) Update(n int) {
	pb.Current = n
	if pb.Quiet {
		return
	}
	percent := float64(pb.Current) / float64(pb.Total) * 100
	barLength := 20
	filledLength := int(percent / 100 * float64(barLength))
	bar := strings.Repeat("=", filledLength) + strings.Repeat(" ", barLength-filledLength)
	fmt.Printf("\rUpload: %3.0f%%|%s| %d/%d", percent, bar, pb.Current, pb.Total)
	if pb.Current == pb.Total {
		fmt.Println()
	}
}

func SftpUploadFile(client *sftp.Client, localFile, remoteFile string) error {
	local, err := os.Open(localFile)
	if err != nil {
		return err
	}
	defer local.Close()

	remote, err := client.Create(remoteFile)
	if err != nil {
		return err
	}
	defer remote.Close()

	_, err = remote.ReadFrom(local)
	return err
}

func HandleSFTPTransport(items []config.UploadItem, source string, remoteRoot string, target string, port int, verbose, quiet, noConfirm bool, isSubfolder bool) error {
	username, hostname, err := ParseTarget(target)
	if err != nil {
		return err
	}

	utils.PrintStep("📡", "SFTP: Connecting to host...")
	sshClient, err := ConnectSSH(username, hostname, port)
	if err != nil {
		return fmt.Errorf("SSH connection failed: %w", err)
	}
	defer sshClient.Close()

	sftpClient, err := sftp.NewClient(sshClient)
	if err != nil {
		return fmt.Errorf("SFTP connection failed: %w", err)
	}
	defer sftpClient.Close()

	utils.PrintStep("🔍", "Validating server directories...")
	dirsToCreate := IterRemoteDirs(items)
	if !isSubfolder {
		standardDirs := []string{
			path.Join(remoteRoot, "bootstrap/cache"),
			path.Join(remoteRoot, "storage/framework/cache"),
			path.Join(remoteRoot, "storage/framework/sessions"),
			path.Join(remoteRoot, "storage/framework/views"),
			path.Join(remoteRoot, "storage/logs"),
		}
		for _, m := range standardDirs {
			found := false
			for _, d := range dirsToCreate {
				if d == m {
					found = true
					break
				}
			}
			if !found {
				dirsToCreate = append(dirsToCreate, m)
			}
		}
	}

	utils.DebugLog("Validating and ensuring remote directories: %v", dirsToCreate)
	for _, rDir := range dirsToCreate {
		_, err := sftpClient.Stat(rDir)
		if err != nil {
			utils.DebugLog("Creating remote directory: %s", rDir)
			err = sftpClient.MkdirAll(rDir)
			if err != nil {
				return fmt.Errorf("failed to create remote directory %s: %w", rDir, err)
			}
		} else {
			utils.DebugLog("Remote directory already exists: %s", rDir)
		}
	}

	utils.PrintStep("📡", "Streaming files via SFTP...")
	pb := ProgressBar{
		Total: len(items),
		Quiet: quiet,
	}
	pb.Update(0)

	for i, item := range items {
		utils.DebugLog("SFTP Uploading: %s -> %s (%s)", item.LocalFile, item.RemoteFile, utils.FormatBytes(item.Size))
		err := SftpUploadFile(sftpClient, item.LocalFile, item.RemoteFile)
		if err != nil {
			pb.Update(pb.Total)
			return fmt.Errorf("failed to upload %s: %w", item.LocalFile, err)
		}
		pb.Update(i + 1)
	}
	utils.DebugLog("All items successfully uploaded via SFTP.")
	return nil
}

func HandleRsyncTransport(source string, remoteRoot string, target string, excludePatterns []string, sandbox, verbose bool, isSubfolder bool) int {
	utils.PrintStep("📡", fmt.Sprintf("RSYNC: Running with dest %s...", remoteRoot))

	rsyncCmd := []string{"rsync", "-avz", "--delete", "-e", "ssh -o UpdateHostKeys=no"}
	if sandbox {
		rsyncCmd = append(rsyncCmd, "--dry-run")
	}

	for _, pattern := range excludePatterns {
		rsyncCmd = append(rsyncCmd, fmt.Sprintf("--exclude=%s", pattern))
	}

	var rsyncPath string
	if isSubfolder {
		rsyncPath = fmt.Sprintf("mkdir -p %s && rsync", remoteRoot)
	} else {
		var mkdirCmds []string
		standardSubs := []string{
			"bootstrap/cache",
			"storage/framework/cache",
			"storage/framework/sessions",
			"storage/framework/views",
			"storage/logs",
		}
		for _, sub := range standardSubs {
			mkdirCmds = append(mkdirCmds, fmt.Sprintf("mkdir -p %s", path.Join(remoteRoot, sub)))
		}
		rsyncPath = fmt.Sprintf("mkdir -p %s && %s && rsync", remoteRoot, strings.Join(mkdirCmds, " && "))
	}

	rsyncCmd = append(rsyncCmd, fmt.Sprintf("--rsync-path=%s", rsyncPath))
	rsyncCmd = append(rsyncCmd, source+"/", fmt.Sprintf("%s:%s/", target, remoteRoot))

	utils.DebugLog("Formulated RSYNC command: %v", rsyncCmd)
	utils.DebugLog("Executing RSYNC process...")

	cmd := exec.Command(rsyncCmd[0], rsyncCmd[1:]...)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	if verbose {
		cmd.Stdout = os.Stdout
	}

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			exitCode = exitError.ExitCode()
		} else {
			exitCode = 1
		}
		utils.DebugLog("RSYNC process completed with exit code: %d", exitCode)
		if stderrBuf.Len() > 0 {
			utils.DebugLog("RSYNC error stream: %s", stderrBuf.String())
		}
		return exitCode
	}

	utils.DebugLog("RSYNC process completed with exit code: 0")

	if !sandbox && !isSubfolder {
		utils.DebugLog("Triggering remote artisan cache optimization commands via SSH...")
		parts := strings.SplitN(target, "@", 2)
		if len(parts) == 2 {
			user := parts[0]
			host := parts[1]

			optCmds := []string{"config:cache", "route:cache", "view:cache"}
			for _, cmdStr := range optCmds {
				utils.PrintStep(" ", cmdStr)
				sshCmd := []string{
					"ssh", "-o", "UpdateHostKeys=no",
					fmt.Sprintf("%s@%s", user, host),
					fmt.Sprintf("php %s/artisan %s", remoteRoot, cmdStr),
				}
				utils.DebugLog("Executing remote optimization command: %v", sshCmd)
				utils.RunCommand(sshCmd, source, verbose, true, nil)
			}
		}
	}

	return 0
}
