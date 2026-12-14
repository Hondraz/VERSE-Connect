// Package client talks to a VERSE-TRADE server using the Connect protocol.
package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Hondraz/VERSE-Connect/internal/parser"
)

var Version = "1.2.1"

type Mission struct {
	Name   string `json:"name"`
	Phase  string `json:"phase"`
	Paused bool   `json:"paused"`
}

type Response struct {
	OK       bool              `json:"ok"`
	Received int               `json:"received"`
	Mission  *Mission          `json:"mission"`
	Last     map[string]string `json:"last"`
}

type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func New(baseURL, token string) *Client {
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), Token: token,
		HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// Send posts one batch (max 100 events, per server protocol).
// An empty batch is a heartbeat that also reports game/log state.
func (c *Client) Send(events []parser.Event, gameRunning, logOK bool) (*Response, error) {
	if c.BaseURL == "" || c.Token == "" {
		return nil, fmt.Errorf("not paired")
	}
	if len(events) > 100 {
		events = events[:100]
	}
	if events == nil {
		events = []parser.Event{}
	}
	body, _ := json.Marshal(map[string]any{
		"version": Version, "log_ok": logOK, "game_running": gameRunning, "events": events,
	})
	req, err := http.NewRequest(http.MethodPost, c.BaseURL+"/api/connect/events", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server HTTP %d", res.StatusCode)
	}
	var out Response
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
