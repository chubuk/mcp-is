package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/chubuk/mcp-is/internal/auth"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Активный триал: allowed_tools не применяется — полный функционал (Этап 1.0).
func TestToolHiddenReasonTrialFullAccess(t *testing.T) {
	restricted := "list_products,list_orders"
	ctx := context.WithValue(context.Background(), auth.PlanAllowedToolsKey, restricted)
	if got := toolHiddenReason(ctx, "export_orders", false, false); got != "not_in_plan" {
		t.Fatalf("restricted plan: got %q, want not_in_plan", got)
	}
	future := time.Now().Add(time.Hour)
	ctx = context.WithValue(ctx, auth.TrialUntilKey, &future)
	if got := toolHiddenReason(ctx, "export_orders", false, false); got != "" {
		t.Fatalf("active trial must allow restricted tool, got %q", got)
	}
	past := time.Now().Add(-time.Hour)
	ctx = context.WithValue(ctx, auth.TrialUntilKey, &past)
	if got := toolHiddenReason(ctx, "export_orders", false, false); got != "not_in_plan" {
		t.Fatalf("expired trial must restrict again, got %q", got)
	}
}

func newDiscoveryTestServer() *server.MCPServer {
	s := server.NewMCPServer("test", "1.0")
	s.AddTool(mcp.NewTool("create_menu",
		mcp.WithDescription("Create a navigation menu item"),
		mcp.WithReadOnlyHintAnnotation(false),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		b, _ := json.Marshal(args)
		return mcp.NewToolResultText("created:" + string(b)), nil
	})
	s.AddTool(mcp.NewTool("list_menus",
		mcp.WithDescription("List navigation menus"),
		mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultText(`{"items":[],"total":0}`), nil
	})
	RegisterDiscoveryTools(s, nil, nil)
	return s
}

func TestSearchInSalesTools(t *testing.T) {
	s := newDiscoveryTestServer()
	h := searchInSalesToolsHandler(s)
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "search_insales_tools",
			Arguments: map[string]any{"query": "menu"},
		},
	}
	res, err := h(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res == nil || len(res.Content) == 0 {
		t.Fatal("empty result")
	}
	text := res.Content[0].(mcp.TextContent).Text
	if !containsAll(text, "create_menu", "list_menus") {
		t.Errorf("search result missing tools: %s", text)
	}
}

func TestSearchInSalesToolsHidesWriteInReadOnly(t *testing.T) {
	s := newDiscoveryTestServer()
	h := searchInSalesToolsHandler(s)
	ctx := context.WithValue(context.Background(), mcpReadOnlyKey, true)
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "search_insales_tools",
			Arguments: map[string]any{"query": "menu"},
		},
	}
	res, err := h(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(mcp.TextContent).Text
	if containsAll(text, "create_menu") {
		t.Errorf("write tool must be hidden in read-only: %s", text)
	}
	if !containsAll(text, "list_menus") {
		t.Errorf("read tool must stay visible: %s", text)
	}
}

func TestCallInSalesTool(t *testing.T) {
	s := newDiscoveryTestServer()
	h := callInSalesToolHandler(s, nil)
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "call_insales_tool",
			Arguments: map[string]any{
				"name": "create_menu",
				"args": map[string]any{"title": "Main"},
			},
		},
	}
	res, err := h(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(mcp.TextContent).Text
	if !containsAll(text, "created:", "Main") {
		t.Errorf("call_insales_tool did not dispatch: %s", text)
	}
}

func TestCallInSalesToolBlocksWriteInReadOnly(t *testing.T) {
	s := newDiscoveryTestServer()
	h := callInSalesToolHandler(s, nil)
	ctx := context.WithValue(context.Background(), mcpReadOnlyKey, true)
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "call_insales_tool",
			Arguments: map[string]any{
				"name": "create_menu",
				"args": map[string]any{"title": "Main"},
			},
		},
	}
	res, err := h(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Errorf("expected error for write in read-only, got %v", res)
	}
}

func TestCallInSalesToolUnknown(t *testing.T) {
	s := newDiscoveryTestServer()
	h := callInSalesToolHandler(s, nil)
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "call_insales_tool",
			Arguments: map[string]any{"name": "nope_tool"},
		},
	}
	res, err := h(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Errorf("expected unknown-tool error, got %v", res)
	}
}

func TestCallInSalesToolDenialMessages(t *testing.T) {
	s := newDiscoveryTestServer()
	h := callInSalesToolHandler(s, nil)
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "call_insales_tool",
			Arguments: map[string]any{"name": "list_menus"},
		},
	}

	// Capabilities denied + since/source → remediation с датой и источником.
	capJSON := `{"credentials_ok":true,"domains":{"menus":{"status":"denied","since":"2026-11-01","source":"probe"}}}`
	ctx := context.WithValue(context.Background(), auth.CapabilitiesJSONKey, capJSON)
	res, err := h(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(mcp.TextContent).Text
	if !res.IsError || !containsAll(text, "Нет прав ключа", "menus", "с 2026-11-01", "источник: probe") {
		t.Errorf("capability denial should include since/source, got: %s", text)
	}

	// Policy deny побеждает capabilities denied (off_by_policy).
	polJSON := `{"default":"allow","commands":{"list_menus":false}}`
	ctx2 := context.WithValue(ctx, auth.CommandPolicyJSONKey, polJSON)
	res2, err := h(ctx2, req)
	if err != nil {
		t.Fatal(err)
	}
	text2 := res2.Content[0].(mcp.TextContent).Text
	if !res2.IsError || !containsAll(text2, "отключён политикой") {
		t.Errorf("policy denial should win over capability denial, got: %s", text2)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !jsonContains(s, p) {
			return false
		}
	}
	return true
}

func jsonContains(s, sub string) bool {
	return len(s) >= len(sub) && (stringIndex(s, sub) >= 0)
}

func stringIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestToolResultDualPayload(t *testing.T) {
	payload := map[string]any{"items": []any{map[string]any{"id": "1"}}, "total": 1}
	res := toolResult(payload)
	if res.StructuredContent == nil {
		t.Fatal("StructuredContent missing")
	}
	if len(res.Content) == 0 {
		t.Fatal("text content missing")
	}
	text := res.Content[0].(mcp.TextContent).Text
	if !strings.Contains(text, "\"total\"") {
		t.Errorf("text mirror missing fields: %s", text)
	}
}

func TestLooksLikeRelatedObjectID(t *testing.T) {
	ok := []string{"Blog_1", "Page_2", "Collection_3", "https://example.com", "http://x.ru/a"}
	bad := []string{"", "Blog", "Blog_", "_1", "Page_xx", "just text"}
	for _, s := range ok {
		if !looksLikeRelatedObjectID(s) {
			t.Errorf("want valid: %q", s)
		}
	}
	for _, s := range bad {
		if looksLikeRelatedObjectID(s) {
			t.Errorf("want invalid: %q", s)
		}
	}
}

func TestCoreToolsHaveOutputSchema(t *testing.T) {
	want := []string{
		"list_products", "get_product", "list_orders", "get_order",
		"list_clients", "get_shop_info", "search_product_details",
		"order_full_details", "client_full_profile", "product_catalog_search",
		"collection_products",
	}
	s := server.NewMCPServer("test", "1.0")
	RegisterTools(s, nil)
	for _, name := range want {
		st := s.GetTool(name)
		if st == nil || st.Tool.Name == "" {
			t.Fatalf("tool %s not registered", name)
		}
		if st.Tool.OutputSchema.Type != "object" || len(st.Tool.OutputSchema.Properties) == 0 {
			t.Errorf("%s: outputSchema missing/empty: %+v", name, st.Tool.OutputSchema)
		}
	}
}

// Спека MCP: outputSchema/properties — объекты; bool-схемы (true из полей any)
// ломают строгие типизированные клиенты. addTool обязан чистить их у ВСЕХ инструментов.
func TestNoBoolSchemasAfterRegistration(t *testing.T) {
	s := server.NewMCPServer("test", "1.0")
	RegisterTools(s, nil)
	RegisterDiscoveryTools(s, nil, nil)
	for name, st := range s.ListTools() {
		b, err := json.Marshal(st.Tool.OutputSchema)
		if err != nil {
			t.Fatalf("%s: marshal schema: %v", name, err)
		}
		if len(b) < 4 { // no outputSchema — ok
			continue
		}
		if strings.Contains(string(b), `"items":true`) || strings.Contains(string(b), `"additionalProperties":true`) {
			t.Errorf("%s: boolean schema nodes present: %.300s", name, b)
		}
	}
}

func TestListProductsEnvelope(t *testing.T) {
	got := ProductsPage{Items: nil, Total: 0, Page: 2, PerPage: 10}
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"items", "total", "page", "per_page"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing key %q in %s", k, b)
		}
	}
}

// limit обрезает выдачу, total остаётся числом совпадений до обрезки.
func TestSearchInSalesTools_Limit(t *testing.T) {
	s := server.NewMCPServer("test", "1.0")
	for _, name := range []string{"zzz_one", "zzz_two", "zzz_three", "zzz_four", "zzz_five"} {
		s.AddTool(mcp.NewTool(name, mcp.WithDescription("zzz item"),
			mcp.WithReadOnlyHintAnnotation(true)),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return mcp.NewToolResultText("[]"), nil
			})
	}
	RegisterDiscoveryTools(s, nil, nil)
	h := searchInSalesToolsHandler(s)
	req := mcp.CallToolRequest{Params: mcp.CallToolParams{
		Name:      "search_insales_tools",
		Arguments: map[string]any{"query": "zzz", "limit": float64(2)},
	}}
	res, err := h(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Items []any `json:"items"`
		Total int   `json:"total"`
	}
	text := res.Content[0].(mcp.TextContent).Text
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatalf("decode search result: %v (%s)", err, text)
	}
	if len(payload.Items) != 2 {
		t.Errorf("items = %d, want 2 (limit)", len(payload.Items))
	}
	if payload.Total != 5 {
		t.Errorf("total = %d, want 5 (matches before limit)", payload.Total)
	}
}
