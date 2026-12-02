package testkit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// MCPClient is an MCP session over streamable HTTP with a Bearer key.
type MCPClient struct {
	app     *App
	Session *mcp.ClientSession
}

type bearerTransport struct{ key string }

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.key)
	return http.DefaultTransport.RoundTrip(r)
}

// TryMCP connects to /mcp with key. A rejected key shows up as an error here.
func (a *App) TryMCP(key string) (*MCPClient, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "testkit", Version: "0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   a.URL + "/mcp",
		HTTPClient: &http.Client{Transport: bearerTransport{key: key}},
		MaxRetries: -1,
	}, nil)
	if err != nil {
		return nil, err
	}
	a.T.Cleanup(func() { _ = session.Close() })
	return &MCPClient{app: a, Session: session}, nil
}

// MCP is TryMCP that fails the test on error.
func (a *App) MCP(key string) *MCPClient {
	a.T.Helper()
	c, err := a.TryMCP(key)
	if err != nil {
		a.T.Fatalf("testkit: connect MCP: %v", err)
	}
	return c
}

// Call invokes a tool. args may be a struct from internal/api or a map.
func (m *MCPClient) Call(tool string, args any) (*mcp.CallToolResult, error) {
	return m.Session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
}

// CallInto calls a tool, requires success, and decodes the structured output
// (or, failing that, the first text content as JSON) into out. out may be nil.
func (m *MCPClient) CallInto(tool string, args, out any) {
	m.app.T.Helper()
	res, err := m.Call(tool, args)
	if err != nil {
		m.app.T.Fatalf("testkit: %s: %v", tool, err)
	}
	if res.IsError {
		m.app.T.Fatalf("testkit: %s returned a tool error: %s", tool, TextOf(res))
	}
	if out == nil {
		return
	}
	raw, err := resultJSON(res)
	if err != nil {
		m.app.T.Fatalf("testkit: %s: %v", tool, err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		m.app.T.Fatalf("testkit: %s: decode %s: %v", tool, raw, err)
	}
}

// CallError calls a tool and returns the error text, failing the test when the
// call succeeded. A protocol-level error is returned as its message.
func (m *MCPClient) CallError(tool string, args any) string {
	m.app.T.Helper()
	res, err := m.Call(tool, args)
	if err != nil {
		return err.Error()
	}
	if !res.IsError {
		m.app.T.Fatalf("testkit: %s succeeded, expected an error: %s", tool, TextOf(res))
	}
	return TextOf(res)
}

// TextOf joins the text contents of a result.
func TextOf(res *mcp.CallToolResult) string {
	var parts []string
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, t.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func resultJSON(res *mcp.CallToolResult) ([]byte, error) {
	if res.StructuredContent != nil {
		return json.Marshal(res.StructuredContent)
	}
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			return []byte(t.Text), nil
		}
	}
	return nil, fmt.Errorf("result has no structured or text content")
}
