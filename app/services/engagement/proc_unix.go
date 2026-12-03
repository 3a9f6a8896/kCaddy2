package engagement

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// startDetached starts exe in its own session so it outlives mgmt, and reaps it in the background.
func startDetached(exe string, args, env []string, logPath string) (int, error) {
	logf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		_ = logf.Close()
		return 0, err
	}
	go func() {
		_ = cmd.Wait()
		_ = logf.Close()
	}()
	return cmd.Process.Pid, nil
}

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	// A zombie (exited, not yet reaped) counts as dead.
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return syscall.Kill(pid, 0) == nil
	}
	if i := strings.LastIndexByte(string(data), ')'); i >= 0 && i+2 < len(data) {
		return data[i+2] != 'Z'
	}
	return true
}

// pidMatches guards against pid reuse: the process must be a kcaddy "caddy run" for this config.
func pidMatches(pid int, configPath string) bool {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return false
	}
	args := strings.Split(strings.TrimRight(string(data), "\x00"), "\x00")
	var hasRun, hasConfig bool
	for i, a := range args {
		if a == "run" {
			hasRun = true
		}
		if a == "--config" && i+1 < len(args) && samePath(args[i+1], configPath) {
			hasConfig = true
		}
	}
	return hasRun && hasConfig
}

// findCaddy locates the caddy binary: explicit folder/file, PATH, the kcaddy executable's
// folder, then the working directory.
func findCaddy(location, executable string) (string, error) {
	isFile := func(p string) bool {
		fi, err := os.Stat(p)
		return err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0
	}
	if location != "" {
		if !filepath.IsAbs(location) {
			return "", fmt.Errorf("caddy location %q must be an absolute path", location)
		}
		if isFile(location) {
			return location, nil
		}
		if p := filepath.Join(location, "caddy"); isFile(p) {
			return p, nil
		}
		return "", fmt.Errorf("no caddy binary at %q", location)
	}
	if p, err := exec.LookPath("caddy"); err == nil {
		return filepath.Abs(p)
	}
	dirs := []string{filepath.Dir(executable)}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	for _, d := range dirs {
		if p := filepath.Join(d, "caddy"); isFile(p) {
			return p, nil
		}
	}
	return "", fmt.Errorf("caddy binary not found on PATH or next to %s; enter its folder in the Run dialog", executable)
}
