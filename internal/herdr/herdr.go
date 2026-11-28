// Package herdr runs the herdr CLI.
package herdr

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"os/exec"
)

type Workspace struct {
	ID    string `json:"workspace_id"`
	Label string `json:"label"`
}

// CLI runs the herdr command found on PATH.
type CLI struct{}

func (CLI) run(ctx context.Context, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "herdr", args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("herdr %v: %w: %s", args, err, bytes.TrimSpace(stderr.Bytes()))
	}
	return stdout.Bytes(), nil
}

func (c CLI) Workspaces(ctx context.Context) ([]Workspace, error) {
	out, err := c.run(ctx, "workspace", "list")
	if err != nil {
		return nil, err
	}
	var resp struct {
		Result struct {
			Workspaces []Workspace `json:"workspaces"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil, fmt.Errorf("herdr workspace list: %w", err)
	}
	return resp.Result.Workspaces, nil
}

// ReportActions shows "要対応 <value>" as the workspace's $actions sidebar
// token, or clears it when value is empty.
func (c CLI) ReportActions(ctx context.Context, workspaceID, value string) error {
	args := []string{"workspace", "report-metadata", workspaceID, "--source", "master-actions"}
	if value == "" {
		args = append(args, "--clear-token", "actions")
	} else {
		args = append(args, "--token", "actions=要対応 "+value)
	}
	_, err := c.run(ctx, args...)
	return err
}
