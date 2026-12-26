package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const unit = "herdr-task-watch"
const label = "com.herdr-task.watch"

func scheduler() string {
	if runtime.GOOS == "darwin" {
		return envOr("WATCH_SCHEDULER", "launchd")
	}
	return envOr("WATCH_SCHEDULER", "systemd")
}

func unitPath() string {
	return filepath.Join(envOr("XDG_CONFIG_HOME", filepath.Join(os.Getenv("HOME"), ".config")), "systemd/user", unit)
}

func plistPath() string {
	return filepath.Join(envOr("LAUNCH_AGENTS_DIR", filepath.Join(os.Getenv("HOME"), "Library/LaunchAgents")), label+".plist")
}

func domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

func (c taskCLI) install(args []string) int {
	load := len(args) == 0 || args[0] == ""
	if !load && args[0] != "--no-load" {
		return c.fail(2, "usage: %s/install-watch.sh [--no-load]", c.scripts)
	}
	s := scheduler()
	if s != "launchd" && s != "systemd" {
		return c.fail(1, "ERROR: WATCH_SCHEDULER must be launchd or systemd (got: %s)", s)
	}
	if err := os.MkdirAll(c.root, 0777); err != nil {
		return c.fail(1, "%v", err)
	}
	if s == "launchd" {
		return c.launchd(load)
	}
	return c.systemd(load)
}

func writeConfig(path, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0777); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), 0666)
}

var xmlEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func (c taskCLI) launchd(load bool) int {
	path := plistPath()
	rootEnv := ""
	if root := os.Getenv("HERDR_TASKS_ROOT"); root != "" {
		rootEnv = "    <key>HERDR_TASKS_ROOT</key><string>" + xmlEscape.Replace(root) + "</string>"
	}
	log := xmlEscape.Replace(c.root + "/.watch-launchd.log")
	body := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>/bin/bash</string>
    <string>%s</string>
  </array>
  <key>RunAtLoad</key><true/>
  <key>StartInterval</key><integer>1800</integer>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key><string>%s</string>
    <key>LANG</key><string>en_US.UTF-8</string>
%s
  </dict>
  <key>StandardOutPath</key><string>%s</string>
  <key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, label, xmlEscape.Replace(c.scripts+"/watch-tick.sh"), xmlEscape.Replace(os.Getenv("PATH")), rootEnv, log, log)
	if err := writeConfig(path, body); err != nil {
		return c.fail(1, "%v", err)
	}
	cmd := exec.Command("plutil", "-lint", path)
	cmd.Stderr = c.err
	if rc := c.execute(cmd); rc != 0 {
		return rc
	}
	fmt.Fprintln(c.out, "wrote", path)
	if !load {
		return 0
	}
	_ = exec.Command("launchctl", "bootout", domain()+"/"+label).Run()
	for i := range 5 {
		cmd := exec.Command("launchctl", "bootstrap", domain(), path)
		cmd.Stdout, cmd.Stderr = c.out, c.err
		if cmd.Run() == nil {
			break
		}
		if i == 4 {
			return c.fail(1, "ERROR: launchctl bootstrap failed")
		}
		time.Sleep(time.Second)
	}
	fmt.Fprintf(c.out, "loaded %s (every 30 minutes); disable with: touch %s/.watch-disabled\n", label, c.root)
	return 0
}

func systemdQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%").Replace(s) + `"`
}

func (c taskCLI) systemd(load bool) int {
	service, timer := unitPath()+".service", unitPath()+".timer"
	rootEnv := ""
	if root := os.Getenv("HERDR_TASKS_ROOT"); root != "" {
		rootEnv = "Environment=" + systemdQuote("HERDR_TASKS_ROOT="+root)
	}
	tick := strings.ReplaceAll(c.scripts+"/watch-tick.sh", "$", "$$")
	body := fmt.Sprintf(`[Unit]
Description=herdr-task watcher: run watch.d checks and wake coordinators on change

[Service]
Type=oneshot
ExecStart=%s
Environment=%s
%s
`, systemdQuote(tick), systemdQuote("PATH="+os.Getenv("PATH")), rootEnv)
	if err := writeConfig(service, body); err != nil {
		return c.fail(1, "%v", err)
	}
	if err := writeConfig(timer, `[Unit]
Description=Run herdr-task watcher every 30 minutes

[Timer]
OnCalendar=*:0/30
Persistent=true

[Install]
WantedBy=timers.target
`); err != nil {
		return c.fail(1, "%v", err)
	}
	if _, err := exec.LookPath("systemd-analyze"); err == nil {
		cmd := exec.Command("systemd-analyze", "--user", "verify", service, timer)
		cmd.Stderr = c.err
		if rc := c.execute(cmd); rc != 0 {
			return rc
		}
	}
	fmt.Fprintln(c.out, "wrote", service, "and", timer)
	if !load {
		return 0
	}
	for _, args := range [][]string{{"--user", "daemon-reload"}, {"--user", "enable", unit + ".timer"}, {"--user", "restart", unit + ".timer"}} {
		cmd := exec.Command("systemctl", args...)
		cmd.Stdout, cmd.Stderr = c.out, c.err
		if rc := c.execute(cmd); rc != 0 {
			return rc
		}
	}
	fmt.Fprintf(c.out, "enabled %s.timer (every 30 minutes); disable with: touch %s/.watch-disabled\nlogs: journalctl --user -u %s.service\n", unit, c.root, unit)
	return 0
}

func (c taskCLI) uninstall(args []string) int {
	if len(args) != 0 {
		return c.fail(2, "usage: %s/uninstall-watch.sh", c.scripts)
	}
	switch s := scheduler(); s {
	case "launchd":
		_ = exec.Command("launchctl", "bootout", domain()+"/"+label).Run()
		c.removeConfig(plistPath())
		fmt.Fprintln(c.out, "removed", label)
	case "systemd":
		_ = exec.Command("systemctl", "--user", "disable", "--now", unit+".timer").Run()
		c.removeConfig(unitPath() + ".service")
		c.removeConfig(unitPath() + ".timer")
		_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		_ = exec.Command("systemctl", "--user", "reset-failed", unit+".service").Run()
		fmt.Fprintln(c.out, "removed", unit)
	default:
		return c.fail(1, "ERROR: WATCH_SCHEDULER must be launchd or systemd (got: %s)", s)
	}
	return 0
}

func (c taskCLI) removeConfig(path string) {
	if err := syscall.Unlink(path); err != nil && !os.IsNotExist(err) {
		fmt.Fprintf(c.err, "rm: %s: %v\n", path, err)
	}
}
