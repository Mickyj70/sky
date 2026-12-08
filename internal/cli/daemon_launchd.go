package cli

import (
	"context"
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func daemonAgentTarget(dir string) (string, string, string, error) {
	if runtime.GOOS != "darwin" {
		return "", "", "", fmt.Errorf("supervised start and stop require macOS; use sky daemon run with your supervisor")
	}
	canonical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", "", "", err
	}
	// Use the canonical path so an alias does not register a second service.
	sum := sha256.Sum256([]byte(canonical))
	return canonical, fmt.Sprintf("gui/%d", os.Getuid()), fmt.Sprintf("io.github.mickyj70.sky.%x", sum[:16]), nil
}

func startDaemonAgent(ctx context.Context, dir string, timeout time.Duration, record bool) error {
	dir, domain, label, err := daemonAgentTarget(dir)
	if err != nil {
		return err
	}
	status, err := readDaemonStatus(ctx, dir)
	if err != nil {
		return err
	}
	if !status.Configured {
		return fmt.Errorf("daemon is not configured; run sky daemon configure --max-requests N")
	}
	if status.Running {
		return fmt.Errorf("daemon is already running")
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{executable, "daemon", "run", "--data-dir", dir, "--timeout", timeout.String()}
	if record {
		args = append(args, "--record")
	}
	plist, err := daemonAgentPlist(label, args)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "sky-launch-agent-*.plist")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(plist)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return launchctl(ctx, "bootstrap", domain, file.Name())
}

func stopDaemonAgent(ctx context.Context, dir string) error {
	_, domain, label, err := daemonAgentTarget(dir)
	if err != nil {
		return err
	}
	return launchctl(ctx, "bootout", domain+"/"+label)
}

func launchctl(ctx context.Context, args ...string) error {
	out, err := exec.CommandContext(ctx, "/bin/launchctl", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl %s: %w (%s)", args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}

func daemonAgentPlist(label string, args []string) ([]byte, error) {
	var out strings.Builder
	out.WriteString(xml.Header)
	out.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>Label</key><string>`)
	if err := xml.EscapeText(&out, []byte(label)); err != nil {
		return nil, err
	}
	out.WriteString("</string><key>ProgramArguments</key><array>")
	for _, arg := range args {
		out.WriteString("<string>")
		if err := xml.EscapeText(&out, []byte(arg)); err != nil {
			return nil, err
		}
		out.WriteString("</string>")
	}
	out.WriteString(`</array>
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
<key>ThrottleInterval</key><integer>30</integer>
</dict></plist>`)
	return []byte(out.String()), nil
}
