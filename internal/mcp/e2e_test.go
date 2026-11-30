package mcp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
)

// newE2EServer — продакшн-сервер без БД-репозиториев: реестр тулов, фильтры,
// hooks и recovery как в бою; вызовы InSales-тулов не выполняются.
func newE2EServer(t *testing.T) *MCPServer {
	t.Helper()
	return NewMCPServer(nil, false, false, "RU", nil, nil)
}

func e2eStart(t *testing.T, c *client.Client) *mcp.InitializeResult {
	t.Helper()
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("client start: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	req := mcp.InitializeRequest{}
	req.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	req.Params.ClientInfo = mcp.Implementation{Name: "e2e-test", Version: "1.0"}
	res, err := c.Initialize(context.Background(), req)
	if err != nil {
		t.Fatalf("initialize: %v", err)
	}
	return res
}

// TestE2E_CoreSurfaceProtocol — e2e через реальный MCP-клиент: initialize →
// tools/list (core surface) → discovery meta-tools → ошибки вызова.
func TestE2E_CoreSurfaceProtocol(t *testing.T) {
	srv := newE2EServer(t)
	c, err := client.NewInProcessClient(srv.mcpServer)
	if err != nil {
		t.Fatalf("in-process client: %v", err)
	}
	initRes := e2eStart(t, c)
	if initRes.ServerInfo.Name != "mcp-is" {
		t.Errorf("server info: %+v", initRes.ServerInfo)
	}

	// tools/list по умолчанию = core surface (32 tools).
	tools, err := c.ListTools(context.Background(), mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("tools/list: %v", err)
	}
	if len(tools.Tools) != len(coreToolNames) {
		t.Errorf("core surface size = %d, want %d", len(tools.Tools), len(coreToolNames))
	}
	seen := map[string]bool{}
	for _, tool := range tools.Tools {
		seen[tool.Name] = true
		if !isCoreTool(tool.Name) {
			t.Errorf("non-core tool %q leaked into core tools/list", tool.Name)
		}
		if tool.Description == "" {
			t.Errorf("tool %q has empty description", tool.Name)
		}
		if tool.InputSchema.Type != "object" {
			t.Errorf("tool %q input schema type = %q, want object", tool.Name, tool.InputSchema.Type)
		}
	}
	for name := range coreToolNames {
		if !seen[name] {
			t.Errorf("core tool %q missing from tools/list", name)
		}
	}
	if seen["update_webhook"] {
		t.Error("long-tail update_webhook must not be in core tools/list")
	}

	// Discovery: поиск по каталогу находит long-tail тулзы.
	res, err := c.CallTool(context.Background(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "search_insales_tools",
			Arguments: map[string]any{"query": "update_webhook"},
		},
	})
	if err != nil {
		t.Fatalf("search_insales_tools: %v", err)
	}
	if res.IsError {
		t.Fatalf("search_insales_tools errored: %v", res.Content)
	}
	text, _ := res.Content[0].(mcp.TextContent)
	if !strings.Contains(text.Text, "update_webhook") {
		t.Errorf("search must find update_webhook, got: %s", text.Text)
	}

	// call_insales_tool: неизвестный тул → понятная ошибка, не паника.
	res, err = c.CallTool(context.Background(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "call_insales_tool",
			Arguments: map[string]any{"name": "nope_tool"},
		},
	})
	if err != nil {
		t.Fatalf("call_insales_tool: %v", err)
	}
	if !res.IsError {
		t.Errorf("unknown tool must be an error result")
	}

	// Прямой вызов скрытого long-tail тулза — дружелюбная ошибка guard'а
	// («существует, но скрыт — вызовите через call_insales_tool»), не выполнение.
	res, err = c.CallTool(context.Background(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "update_webhook",
			Arguments: map[string]any{"webhook_id": "1"},
		},
	})
	if err != nil {
		t.Fatalf("hidden tool call should return tool-level error, not transport error: %v", err)
	}
	if !res.IsError {
		t.Fatalf("hidden tool call must be an error result, got: %v", res.Content)
	}
	if txt, ok := res.Content[0].(mcp.TextContent); !ok || !strings.Contains(txt.Text, "call_insales_tool") {
		t.Errorf("hidden tool error must point to call_insales_tool, got: %v", res.Content)
	}
}

// TestE2E_AllModeListsFullCatalog — MCP_TOOLS_MODE=all отдаёт весь каталог (282).
func TestE2E_AllModeListsFullCatalog(t *testing.T) {
	t.Setenv("MCP_TOOLS_MODE", "all")
	srv := newE2EServer(t)
	c, err := client.NewInProcessClient(srv.mcpServer)
	if err != nil {
		t.Fatalf("in-process client: %v", err)
	}
	e2eStart(t, c)

	tools, err := c.ListTools(context.Background(), mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("tools/list: %v", err)
	}
	if len(tools.Tools) != 282 {
		t.Errorf("full catalog = %d tools, want 282", len(tools.Tools))
	}
}

// TestE2E_ReadOnlyKeyHidesWrites — read-only сессия отдаёт только read-тулзы.
func TestE2E_ReadOnlyKeyHidesWrites(t *testing.T) {
	srv := NewMCPServer(nil, true, false, "RU", nil, nil)
	c, err := client.NewInProcessClient(srv.mcpServer)
	if err != nil {
		t.Fatalf("in-process client: %v", err)
	}
	e2eStart(t, c)

	tools, err := c.ListTools(context.Background(), mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("tools/list: %v", err)
	}
	for _, tool := range tools.Tools {
		if isWrite := tool.Annotations.ReadOnlyHint == nil || !*tool.Annotations.ReadOnlyHint; isWrite {
			t.Errorf("write tool %q visible in read-only session", tool.Name)
		}
	}
}

// TestE2E_StreamableHTTP — тот же сервер через HTTP-транспорт (wire-формат JSON-RPC).
func TestE2E_StreamableHTTP(t *testing.T) {
	srv := newE2EServer(t)
	hs := httptest.NewServer(srv)
	t.Cleanup(hs.Close)

	c, err := client.NewStreamableHttpClient(hs.URL + "/mcp")
	if err != nil {
		t.Fatalf("http client: %v", err)
	}
	e2eStart(t, c)

	tools, err := c.ListTools(context.Background(), mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("tools/list over http: %v", err)
	}
	if len(tools.Tools) != len(coreToolNames) {
		t.Errorf("http core surface = %d, want %d", len(tools.Tools), len(coreToolNames))
	}
}

// F10: stateless server/discover (protocol 2026-07-28) отдаёт поддерживаемые
// ревизии и инструкции — без initialize и без сессии.
func TestE2E_ServerDiscoverStateless(t *testing.T) {
	srv := newE2EServer(t)
	hs := httptest.NewServer(srv)
	t.Cleanup(hs.Close)

	body := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{`,
		`"io.modelcontextprotocol/protocolVersion":"2026-07-28",`,
		`"io.modelcontextprotocol/clientInfo":{"name":"discover-test","version":"1"},`,
		`"io.modelcontextprotocol/clientCapabilities":{}}}}`,
	}, "")
	req, err := http.NewRequest(http.MethodPost, hs.URL+"/mcp", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", mcp.ProtocolVersion20260728)
	req.Header.Set("Mcp-Method", "server/discover")

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(res.Body)
		t.Fatalf("server/discover status = %d: %s", res.StatusCode, raw)
	}
	raw, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(raw), "2026-07-28") {
		t.Errorf("discover response must advertise 2026-07-28: %s", raw)
	}
}

// RFC 9728: метаданные ресурса отдаются по path-квалифицированному пути
// и содержат resource identifier.
func TestResourceMetadataHandler(t *testing.T) {
	srv := newE2EServer(t)
	path, h := srv.ResourceMetadataHandler("https://mcp-is.ru/mcp")
	if path != "/.well-known/oauth-protected-resource/mcp" {
		t.Errorf("metadata path = %q", path)
	}
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"resource":"https://mcp-is.ru/mcp"`) {
		t.Errorf("metadata must carry resource identifier: %s", body)
	}
	if !strings.Contains(body, `"bearer_methods_supported":["header"]`) {
		t.Errorf("metadata must advertise bearer header: %s", body)
	}
}
