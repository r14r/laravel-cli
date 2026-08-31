package utils

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
)

// Console colors
const (
	ColorReset  = "\033[0m"
	ColorRed    = "\033[1;31m"
	ColorGreen  = "\033[1;32m"
	ColorYellow = "\033[1;33m"
	ColorBlue   = "\033[1;34m"
	ColorWhite  = "\033[0;37m"
)

var DebugEnabled = false

func PrintStep(icon, message string) {
	fmt.Printf("%s%s %s%s\n", ColorBlue, icon, message, ColorReset)
}

func PrintSuccess(message string, indent bool) {
	prefix := ""
	if indent {
		prefix = "    "
	}
	fmt.Printf("%s%s✅ %s%s\n", prefix, ColorGreen, message, ColorReset)
}

func PrintWarning(message string, indent bool) {
	prefix := ""
	if indent {
		prefix = "    "
	}
	fmt.Printf("%s%s⚠️  WARNING: %s%s\n", prefix, ColorYellow, message, ColorReset)
}

func PrintError(message string) {
	fmt.Fprintf(os.Stderr, "%s❌ Error: %s%s\n", ColorRed, message, ColorReset)
}

func PrintInfo(message string, indent bool) {
	prefix := ""
	if indent {
		prefix = "    "
	}
	fmt.Printf("%s%s%s%s\n", prefix, ColorWhite, message, ColorReset)
}

func DebugLog(format string, v ...interface{}) {
	if DebugEnabled {
		log.Printf("[DEBUG] "+format, v...)
	}
}

func SetupDebugging(debugEnabled bool) {
	DebugEnabled = debugEnabled
	if !debugEnabled {
		return
	}
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
	log.SetOutput(os.Stdout)
	DebugLog("Debug logging initialized. Core diagnostic engine active.")
}

func FormatBytes(num int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value := float64(num)
	for _, unit := range units {
		if value < 1024.0 || unit == units[len(units)-1] {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
		value /= 1024.0
	}
	return fmt.Sprintf("%d B", num)
}

func RunCommand(args []string, cwd string, verbose bool, quietOnSuccess bool, extraEnv map[string]string) error {
	if len(args) == 0 {
		return fmt.Errorf("empty command")
	}
	DebugLog("Running %s in folder '%s'...", strings.Join(args, " "), cwd)
	
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = cwd
	
	if extraEnv != nil {
		env := os.Environ()
		for k, v := range extraEnv {
			env = append(env, fmt.Sprintf("%s=%s", k, v))
		}
		cmd.Env = env
	}

	var stdoutBuf, stderrBuf bytes.Buffer
	if verbose && !quietOnSuccess {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		err := cmd.Run()
		if err != nil {
			PrintError(fmt.Sprintf("Command failed: %s", strings.Join(args, " ")))
			return err
		}
		return nil
	}

	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	err := cmd.Run()

	if err != nil {
		PrintError(fmt.Sprintf("Command failed: %s", strings.Join(args, " ")))
		stderrStr := stderrBuf.String()
		stdoutStr := stdoutBuf.String()
		if len(strings.TrimSpace(stderrStr)) > 0 {
			for _, line := range strings.Split(stderrStr, "\n") {
				if len(strings.TrimSpace(line)) > 0 {
					fmt.Printf("    %s| %s%s\n", ColorRed, line, ColorReset)
				}
			}
		} else if len(strings.TrimSpace(stdoutStr)) > 0 {
			for _, line := range strings.Split(stdoutStr, "\n") {
				if len(strings.TrimSpace(line)) > 0 {
					fmt.Printf("    %s| %s%s\n", ColorRed, line, ColorReset)
				}
			}
		}
		return err
	}

	if verbose {
		stdoutStr := stdoutBuf.String()
		if len(strings.TrimSpace(stdoutStr)) > 0 {
			for _, line := range strings.Split(stdoutStr, "\n") {
				if len(strings.TrimSpace(line)) > 0 {
					PrintInfo(line, true)
				}
			}
		}
	}
	return nil
}
