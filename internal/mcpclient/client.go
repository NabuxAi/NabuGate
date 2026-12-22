package mcpclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxResponse = 262144

type Server struct {
	URL       string   `yaml:"url"`
	ReadTools []string `yaml:"read_tools"`
}
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Annotations struct {
		ReadOnly bool `json:"readOnlyHint"`
	} `json:"annotations"`
}
type Client struct {
	endpoint, token, session, version string
	http                              *http.Client
	seq                               int
	allowed                           map[string]bool
}

// New uses only an operator-configured HTTPS endpoint and caller-owned bearer.
// No redirect can send the credential to a different origin.
func New(s Server, token string) (*Client, error) {
	u, err := url.Parse(s.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("MCP endpoint must be a configured HTTPS URL")
	}
	if strings.TrimSpace(token) == "" || len(token) > 8192 {
		return nil, errors.New("MCP account authorization required")
	}
	c := &Client{endpoint: u.String(), token: token, version: "2025-03-26", http: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, allowed: map[string]bool{}}
	for _, name := range s.ReadTools {
		c.allowed[name] = true
	}
	return c, nil
}

type envelope struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code int `json:"code"`
	} `json:"error"`
}

func (c *Client) rpc(ctx context.Context, method string, params any, notify bool) (json.RawMessage, error) {
	c.seq++
	id := c.seq
	obj := map[string]any{"jsonrpc": "2.0", "method": method}
	if !notify {
		obj["id"] = id
	}
	if params != nil {
		obj["params"] = params
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", c.version)
	if c.session != "" {
		req.Header.Set("Mcp-Session-Id", c.session)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, errors.New("MCP connection failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("MCP HTTP %d", resp.StatusCode)
	}
	if session := resp.Header.Get("Mcp-Session-Id"); session != "" {
		c.session = session
	}
	if notify {
		return nil, nil
	}
	var msg envelope
	if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		scanner := bufio.NewScanner(io.LimitReader(resp.Body, maxResponse+1))
		scanner.Buffer(make([]byte, 4096), maxResponse)
		found := false
		var data []string
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data:") {
				data = append(data, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
			if line == "" && len(data) > 0 {
				if json.Unmarshal([]byte(strings.Join(data, "\n")), &msg) == nil && msg.ID == id {
					found = true
					break
				}
				data = nil
			}
		}
		if !found {
			return nil, errors.New("MCP response missing or oversized")
		}
	} else {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
		if err != nil || len(raw) > maxResponse {
			return nil, errors.New("MCP response too large")
		}
		if json.Unmarshal(raw, &msg) != nil || msg.ID != id {
			return nil, errors.New("MCP invalid JSON-RPC response")
		}
	}
	if msg.Error != nil {
		return nil, fmt.Errorf("MCP RPC error %d", msg.Error.Code)
	}
	if len(msg.Result) == 0 {
		return nil, errors.New("MCP result missing")
	}
	return msg.Result, nil
}
func (c *Client) Initialize(ctx context.Context) error {
	raw, err := c.rpc(ctx, "initialize", map[string]any{"protocolVersion": c.version, "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "NabuGate", "version": "1.0"}}, false)
	if err != nil {
		return err
	}
	var res struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if json.Unmarshal(raw, &res) != nil || res.ProtocolVersion == "" {
		return errors.New("MCP protocol negotiation failed")
	}
	c.version = res.ProtocolVersion
	_, err = c.rpc(ctx, "notifications/initialized", nil, true)
	return err
}
func (c *Client) ListReadTools(ctx context.Context) ([]Tool, error) {
	out := []Tool{}
	cursor := ""
	for page := 0; page < 5; page++ {
		params := map[string]string{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := c.rpc(ctx, "tools/list", params, false)
		if err != nil {
			return nil, err
		}
		var result struct {
			Tools []Tool `json:"tools"`
			Next  string `json:"nextCursor"`
		}
		if err = json.Unmarshal(raw, &result); err != nil {
			return nil, errors.New("invalid MCP tool list")
		}
		for _, t := range result.Tools {
			if c.allowed[t.Name] && t.Annotations.ReadOnly {
				out = append(out, t)
			}
		}
		if result.Next == "" || result.Next == cursor {
			break
		}
		cursor = result.Next
	}
	return out, nil
}
func (c *Client) CallRead(ctx context.Context, name string, args map[string]any) (json.RawMessage, error) {
	if !c.allowed[name] {
		return nil, errors.New("MCP tool is not on the read-only allowlist")
	}
	tools, err := c.ListReadTools(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range tools {
		if t.Name == name {
			raw, err := c.rpc(ctx, "tools/call", map[string]any{"name": name, "arguments": args}, false)
			if err != nil {
				return nil, err
			}
			var res struct {
				IsError bool `json:"isError"`
			}
			if json.Unmarshal(raw, &res) != nil || res.IsError {
				return nil, errors.New("MCP tool returned an error")
			}
			return raw, nil
		}
	}
	return nil, errors.New("MCP tool unavailable or not read-only")
}

// Close releases a negotiated server session. Some servers do not implement
// DELETE; a refused cleanup is harmless and must not affect the answer.
func (c *Client) Close(ctx context.Context) {
	if c.session == "" {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.endpoint, nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Mcp-Session-Id", c.session)
	req.Header.Set("MCP-Protocol-Version", c.version)
	if resp, err := c.http.Do(req); err == nil {
		resp.Body.Close()
	}
}
