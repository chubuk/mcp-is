package mcp

import (
	"context"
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
