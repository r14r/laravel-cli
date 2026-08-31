package main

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
)

func isHidden(filePath string) bool {
	parts := strings.Split(filepath.ToSlash(filePath), "/")
	for _, part := range parts {
		if strings.HasPrefix(part, ".") && part != "." && part != ".." {
			return true
		}
	}
	return false
}

func matchesAnyPattern(value string, patterns []string) bool {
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

func shouldIncludeFile(relPath string, excludePatterns []string, includeHidden bool) bool {
	if !includeHidden && isHidden(relPath) {
		return false
	}
	return !matchesAnyPattern(relPath, excludePatterns)
}

func normalizeRemotePath(parts ...string) string {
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

func buildRemoteRoot(remoteBase string, domainArg, envArg, destPath *string, buildDist bool) string {
	debugLog("Building remote root. Base: %s, buildDist: %t", remoteBase, buildDist)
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
		root = normalizeRemotePath(remoteBase, domain, envFolder)
	} else {
		root = normalizeRemotePath(remoteBase, domain)
	}

	if destPath != nil && *destPath != "" {
		root = normalizeRemotePath(root, *destPath)
	}
	debugLog("Built remote root path: %s", root)
	return root
}

func collectUploadItems(source string, remoteRoot string, excludePatterns []string, includeHidden, filesOnly bool) ([]UploadItem, error) {
	debugLog("Collecting upload items. Source: %s, Remote Root: %s, Exclude patterns: %v, Include hidden: %t, Files only: %t", source, remoteRoot, excludePatterns, includeHidden, filesOnly)

	absSource, err := filepath.Abs(source)
	if err != nil {
		return nil, err
	}

	stat, err := os.Stat(absSource)
	if err != nil {
		return nil, err
	}

	var items []UploadItem

	if !stat.IsDir() {
		relFile := filepath.Base(absSource)
		if shouldIncludeFile(relFile, excludePatterns, includeHidden) {
			items = append(items, UploadItem{
				LocalFile:  absSource,
				RemoteFile: path.Join(remoteRoot, relFile),
				Size:       stat.Size(),
			})
		}
		debugLog("Collected single file for upload: %v", items)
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
			if shouldIncludeFile(relFile, excludePatterns, includeHidden) {
				items = append(items, UploadItem{
					LocalFile:  localFile,
					RemoteFile: path.Join(remoteRoot, relFile),
					Size:       info.Size(),
				})
			}
		}
		debugLog("Collected %d files-only items for upload.", len(items))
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
			if !shouldIncludeFile(relPathPosix, excludePatterns, includeHidden) {
				return filepath.SkipDir
			}
			return nil
		}

		if shouldIncludeFile(relPathPosix, excludePatterns, includeHidden) {
			items = append(items, UploadItem{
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

	debugLog("Recursively collected %d items for upload.", len(items))
	return items, nil
}

func iterRemoteDirs(items []UploadItem) []string {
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

func getSSHAuthMethods() ([]ssh.AuthMethod, error) {
	var methods []ssh.AuthMethod

	if socket := os.Getenv("SSH_AUTH_SOCK"); socket != "" {
		if conn, err := net.Dial("unix", socket); err == nil {
			agentClient := agent.NewClient(conn)
			methods = append(methods, ssh.PublicKeysCallback(agentClient.Signers))
			debugLog("Added ssh-agent authentication method.")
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
					debugLog("Added private key auth method: %s", keyFile)
				} else {
					debugLog("Key %s has passphrase or is invalid: %s", keyFile, err)
				}
			}
		}
	}

	if len(methods) == 0 {
		return nil, fmt.Errorf("no SSH authentication methods found (agent or keys)")
	}
	return methods, nil
}

func parseTarget(target string) (string, string, error) {
	parts := strings.SplitN(target, "@", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid target format, must be user@host: %s", target)
	}
	return parts[0], parts[1], nil
}

func connectSSH(username, hostname string, port int) (*ssh.Client, error) {
	authMethods, err := getSSHAuthMethods()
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

func sftpUploadFile(client *sftp.Client, localFile, remoteFile string) error {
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

func handleSFTPTransport(items []UploadItem, source string, remoteRoot string, target string, port int, verbose, quiet, noConfirm bool, isSubfolder bool) error {
	username, hostname, err := parseTarget(target)
	if err != nil {
		return err
	}

	printStep("📡", "SFTP: Connecting to host...")
	sshClient, err := connectSSH(username, hostname, port)
	if err != nil {
		return fmt.Errorf("SSH connection failed: %w", err)
	}
	defer sshClient.Close()

	sftpClient, err := sftp.NewClient(sshClient)
	if err != nil {
		return fmt.Errorf("SFTP connection failed: %w", err)
	}
	defer sftpClient.Close()

	printStep("🔍", "Validating server directories...")
	dirsToCreate := iterRemoteDirs(items)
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

	debugLog("Validating and ensuring remote directories: %v", dirsToCreate)
	for _, rDir := range dirsToCreate {
		_, err := sftpClient.Stat(rDir)
		if err != nil {
			debugLog("Creating remote directory: %s", rDir)
			err = sftpClient.MkdirAll(rDir)
			if err != nil {
				return fmt.Errorf("failed to create remote directory %s: %w", rDir, err)
			}
		} else {
			debugLog("Remote directory already exists: %s", rDir)
		}
	}

	printStep("📡", "Streaming files via SFTP...")
	pb := ProgressBar{
		Total: len(items),
		Quiet: quiet,
	}
	pb.Update(0)

	for i, item := range items {
		debugLog("SFTP Uploading: %s -> %s (%s)", item.LocalFile, item.RemoteFile, formatBytes(item.Size))
		err := sftpUploadFile(sftpClient, item.LocalFile, item.RemoteFile)
		if err != nil {
			pb.Update(pb.Total)
			return fmt.Errorf("failed to upload %s: %w", item.LocalFile, err)
		}
		pb.Update(i + 1)
	}
	debugLog("All items successfully uploaded via SFTP.")
	return nil
}

func handleRsyncTransport(source string, remoteRoot string, target string, excludePatterns []string, sandbox, verbose bool, isSubfolder bool) int {
	printStep("📡", fmt.Sprintf("RSYNC: Running with dest %s...", remoteRoot))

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

	debugLog("Formulated RSYNC command: %v", rsyncCmd)
	debugLog("Executing RSYNC process...")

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
		debugLog("RSYNC process completed with exit code: %d", exitCode)
		if stderrBuf.Len() > 0 {
			debugLog("RSYNC error stream: %s", stderrBuf.String())
		}
		return exitCode
	}

	debugLog("RSYNC process completed with exit code: 0")

	if !sandbox && !isSubfolder {
		debugLog("Triggering remote artisan cache optimization commands via SSH...")
		parts := strings.SplitN(target, "@", 2)
		if len(parts) == 2 {
			user := parts[0]
			host := parts[1]

			optCmds := []string{"config:cache", "route:cache", "view:cache"}
			for _, cmdStr := range optCmds {
				printStep(" ", cmdStr)
				sshCmd := []string{
					"ssh", "-o", "UpdateHostKeys=no",
					fmt.Sprintf("%s@%s", user, host),
					fmt.Sprintf("php %s/artisan %s", remoteRoot, cmdStr),
				}
				debugLog("Executing remote optimization command: %v", sshCmd)
				runCommand(sshCmd, source, verbose, true, nil)
			}
		}
	}

	return 0
}
