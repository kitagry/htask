package herdr

import (
	"context"
	"encoding/json/v2"
)

type Pane struct {
	ID    string  `json:"pane_id"`
	Tab   string  `json:"tab_id"`
	Label string  `json:"label"`
	Agent *string `json:"agent"`
}

type Tab struct {
	ID    string `json:"tab_id"`
	Label string `json:"label"`
}

type Agent struct {
	Pane      string `json:"pane_id"`
	Workspace string `json:"workspace_id"`
	Name      string `json:"agent"`
	Status    string `json:"agent_status"`
	CWD       string `json:"cwd"`
	Session   struct {
		Value string `json:"value"`
	} `json:"agent_session"`
}

type listing struct {
	Panes  []Pane  `json:"panes"`
	Tabs   []Tab   `json:"tabs"`
	Agents []Agent `json:"agents"`
}

func (c CLI) list(ctx context.Context, args ...string) (listing, error) {
	data, err := c.run(ctx, args...)
	if err != nil {
		return listing{}, err
	}
	var resp struct {
		Result listing `json:"result"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return listing{}, err
	}
	return resp.Result, nil
}

func (c CLI) Agents(ctx context.Context) ([]Agent, error) {
	l, err := c.list(ctx, "agent", "list")
	return l.Agents, err
}

func (c CLI) Panes(ctx context.Context, ws string) ([]Pane, error) {
	l, err := c.list(ctx, "pane", "list", "--workspace", ws)
	return l.Panes, err
}

func (c CLI) Tabs(ctx context.Context, ws string) ([]Tab, error) {
	l, err := c.list(ctx, "tab", "list", "--workspace", ws)
	return l.Tabs, err
}
