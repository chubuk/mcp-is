package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

// summary-режимы list-*: по умолчанию тяжёлые поля не уходят, а include_*
// возвращает полный объект. Проверяем оба режима через реальные handler'ы.

func summaryStructured(t *testing.T, res *mcp.CallToolResult) map[string]any {
	t.Helper()
	sc, ok := res.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("structuredContent = %T, want map", res.StructuredContent)
	}
	return sc
}

func firstItem(t *testing.T, sc map[string]any) map[string]any {
	t.Helper()
	items, ok := sc["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("items = %v, want 1 element", sc["items"])
	}
	item, ok := items[0].(map[string]any)
	if !ok {
		t.Fatalf("item = %T, want map", items[0])
	}
	return item
}

func TestSummaryListProducts(t *testing.T) {
	mock := newChainMock(t, func(rec recordedCall) string {
		return `[{"id":1,"title":"t","description":"long desc","short_description":"short",
			"images":[{"id":1,"url":"u"}],"product_field_values":[{"value":"v"}],
			"variants":[{"id":10,"title":"v1","price":"100","sku":"s","quantity":3}]}]`
	})
	h := newChainHarness(t, mock)

	sc := summaryStructured(t, callTool(t, h, context.Background(), "list_products", map[string]any{}))
	if sc["summary"] != true {
		t.Errorf("summary flag = %v, want true", sc["summary"])
	}
	item := firstItem(t, sc)
	for _, key := range []string{"description", "short_description", "images", "field_values"} {
		if _, present := item[key]; present {
			t.Errorf("summary item must not contain %q: %v", key, item)
		}
	}
	if _, present := item["variants"]; !present {
		t.Errorf("summary item must keep variants: %v", item)
	}

	sc = summaryStructured(t, callTool(t, h, context.Background(), "list_products", map[string]any{"include_full": true}))
	if _, present := sc["summary"]; present {
		t.Errorf("full mode must not set summary flag: %v", sc["summary"])
	}
	item = firstItem(t, sc)
	if item["description"] != "long desc" {
		t.Errorf("full mode description = %v, want 'long desc'", item["description"])
	}
}

func TestSummaryListPages(t *testing.T) {
	mock := newChainMock(t, func(rec recordedCall) string {
		return `[{"id":1,"title":"p","content":"<html>body</html>","handle":"h"}]`
	})
	h := newChainHarness(t, mock)

	sc := summaryStructured(t, callTool(t, h, context.Background(), "list_pages", map[string]any{}))
	if sc["summary"] != true {
		t.Errorf("summary flag = %v, want true", sc["summary"])
	}
	if item := firstItem(t, sc); item["content"] != "" {
		t.Errorf("summary page content = %v, want empty", item["content"])
	}
	if sc["page"] == nil || sc["per_page"] == nil {
		t.Errorf("envelope must carry page/per_page: %v", sc)
	}

	sc = summaryStructured(t, callTool(t, h, context.Background(), "list_pages", map[string]any{"include_content": true}))
	if item := firstItem(t, sc); item["content"] != "<html>body</html>" {
		t.Errorf("include_content page content = %v", item["content"])
	}
}

func TestSummaryListBlogPosts(t *testing.T) {
	mock := newChainMock(t, func(rec recordedCall) string {
		if rec.Method == http.MethodGet && strings.Contains(rec.Path, "/articles.json") {
			return `[{"id":1,"title":"post","body_html":"<p>long body</p>","author":"a","permalink":"pp"}]`
		}
		return `[]`
	})
	h := newChainHarness(t, mock)

	sc := summaryStructured(t, callTool(t, h, context.Background(), "list_blog_posts", map[string]any{"blog_id": "1"}))
	if sc["summary"] != true {
		t.Errorf("summary flag = %v, want true", sc["summary"])
	}
	if item := firstItem(t, sc); item["body_html"] != "" {
		t.Errorf("summary post body_html = %v, want empty", item["body_html"])
	}

	sc = summaryStructured(t, callTool(t, h, context.Background(), "list_blog_posts", map[string]any{"blog_id": "1", "include_body": true}))
	if item := firstItem(t, sc); item["body_html"] != "<p>long body</p>" {
		t.Errorf("include_body body_html = %v", item["body_html"])
	}
}

// Крупные list-ответы не дублируются в text: превью + structuredContent.
func TestToolResult_LargeListPreview(t *testing.T) {
	items := make([]map[string]any, 0, 30)
	for i := 0; i < 30; i++ {
		items = append(items, map[string]any{
			"id":    fmt.Sprint(i + 1),
			"title": strings.Repeat("товар ", 10),
		})
	}
	res := toolResult(items)
	text := res.Content[0].(mcp.TextContent).Text
	if strings.Contains(text, `"items"`) {
		t.Errorf("large list text must be a preview, got full JSON (%d bytes)", len(text))
	}
	if !strings.Contains(text, "30 items (total=30)") || !strings.Contains(text, "structuredContent") {
		t.Errorf("preview text = %q", text)
	}
	sc, _ := res.StructuredContent.(map[string]any)
	raw, _ := json.Marshal(sc["items"])
	var got []any
	if err := json.Unmarshal(raw, &got); err != nil || len(got) != 30 {
		t.Errorf("structuredContent items = %d, want 30 (err %v)", len(got), err)
	}
}

// Мелкие ответы и объекты без items остаются полным JSON (мутации, get_*).
func TestToolResult_SmallAndObjectPayloadsStayFull(t *testing.T) {
	small := toolResult([]map[string]any{{"id": "1", "title": "t"}})
	if text := small.Content[0].(mcp.TextContent).Text; !strings.HasPrefix(text, `{"items"`) {
		t.Errorf("small list must stay full JSON, got %q", text)
	}

	bigObject := map[string]any{"ok": true, "action": "update", "resource": "product", "id": "1",
		"data": map[string]any{"description": strings.Repeat("x", 3000)}}
	res := toolResult(bigObject)
	text := res.Content[0].(mcp.TextContent).Text
	if !strings.Contains(text, `"ok":true`) || len(text) < 1500 {
		t.Errorf("object payload must stay full JSON, got %d bytes", len(text))
	}
}

// list_blog_posts: пагинация режется локально (articles.json в InSales не документирован),
// total — все записи блога, не размер страницы.
func TestListBlogPosts_Pagination(t *testing.T) {
	posts := `[` +
		`{"id":1,"title":"p1"},{"id":2,"title":"p2"},{"id":3,"title":"p3"},` +
		`{"id":4,"title":"p4"},{"id":5,"title":"p5"},{"id":6,"title":"p6"},{"id":7,"title":"p7"}]`
	mock := newChainMock(t, func(rec recordedCall) string {
		if strings.Contains(rec.Path, "/articles.json") {
			return posts
		}
		return `[]`
	})
	h := newChainHarness(t, mock)

	pg := func(page, perPage string) (int, int, int) {
		res := callTool(t, h, context.Background(), "list_blog_posts", map[string]any{
			"blog_id": "1", "page": json.Number(page), "per_page": json.Number(perPage),
		})
		var out struct {
			Items []any `json:"items"`
			Total int   `json:"total"`
			Page  int   `json:"page"`
		}
		raw, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return len(out.Items), out.Total, out.Page
	}

	if n, total, _ := pg("1", "5"); n != 5 || total != 7 {
		t.Errorf("page1: items=%d total=%d, want 5/7", n, total)
	}
	if n, total, page := pg("2", "5"); n != 2 || total != 7 || page != 2 {
		t.Errorf("page2: items=%d total=%d page=%d, want 2/7/2", n, total, page)
	}
	if n, total, _ := pg("3", "5"); n != 0 || total != 7 {
		t.Errorf("page3: items=%d total=%d, want 0/7", n, total)
	}
}

// list_products: default per_page = 10 (схема и pageArgsDefault).
func TestListProducts_DefaultPerPage(t *testing.T) {
	mock := newChainMock(t, func(rec recordedCall) string { return `[]` })
	h := newChainHarness(t, mock)
	res := callTool(t, h, context.Background(), "list_products", map[string]any{})
	var out struct {
		PerPage int `json:"per_page"`
	}
	raw, _ := json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(raw, &out)
	if out.PerPage != 10 {
		t.Errorf("default per_page = %d, want 10", out.PerPage)
	}
}

// F8: новые outputSchema для типизированных list-* должны проходить runtime-валидацию
// (WithOutputSchemaValidation включён) на реальных ответах service-слоя.
func TestOutputSchemaListTools_Validate(t *testing.T) {
	mock := newChainMock(t, func(rec recordedCall) string {
		if strings.HasSuffix(rec.Path, ".json") && strings.Contains(rec.Path, "/products/") {
			return `[{"id":10,"title":"v1","price":"100","sku":"s","quantity":1}]`
		}
		return `[{"id":1,"title":"item","handle":"h","created_at":"2026-01-01","updated_at":"2026-01-01"}]`
	})
	h := newChainHarness(t, mock)

	cases := []struct {
		name string
		args map[string]any
	}{
		{"list_categories", map[string]any{}},
		{"list_collections", map[string]any{}},
		{"list_images", map[string]any{"product_id": "1"}},
		{"list_variants", map[string]any{"product_id": "1"}},
		{"list_blogs", map[string]any{}},
		{"list_product_fields", map[string]any{}},
	}
	for _, tc := range cases {
		res := callTool(t, h, context.Background(), tc.name, tc.args) // fails the test on IsError
		if res.StructuredContent == nil {
			t.Errorf("%s: structuredContent missing", tc.name)
		}
	}
}
