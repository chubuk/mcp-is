package mcp

import "testing"

func TestPlanAllowsTool(t *testing.T) {
	tests := []struct {
		name string
		csv  string
		tool string
		want bool
	}{
		{"пустой CSV = все", "", "delete_product", true},
		{"пустой CSV пробелы = все", "  ", "list_orders", true},
		{"service-группа всегда доступна", "class:read", "search_insales_tools", true},
		{"service: call_insales_tool", "class:read", "call_insales_tool", true},
		{"service: store_info", "class:read", "store_info", true},
		{"точное имя", "list_products,update_order", "update_order", true},
		{"точного имени нет", "list_products", "delete_product", false},
		{"префикс семейства", "list_product*", "list_products", true},
		{"префикс не матчит похожее имя", "list_products*", "list_product_fields", false},
		{"class:read пропускает чтение", "class:read", "list_orders", true},
		{"class:read не пропускает запись", "class:read", "create_product", false},
		{"class:read не пропускает delete", "class:read", "delete_client", false},
		{"class:delete только delete", "class:delete", "delete_client", true},
		{"group:catalog все классы", "group:catalog", "delete_product", true},
		{"group:catalog:write только запись", "group:catalog:write", "update_product", true},
		{"group:catalog:write не пропускает delete", "group:catalog:write", "delete_product", false},
		{"group чужой группы", "group:orders", "create_product", false},
		{"combo сид-Старт: чтение всего", "class:read,group:catalog:write,group:orders:write,group:clients:write", "client_full_profile", true},
		{"combo сид-Старт: запись товара", "class:read,group:catalog:write,group:orders:write,group:clients:write", "create_product", true},
		{"combo сид-Старт: запись заказа", "class:read,group:catalog:write,group:orders:write,group:clients:write", "update_order", true},
		{"combo сид-Старт: delete запрещён", "class:read,group:catalog:write,group:orders:write,group:clients:write", "delete_product", false},
		{"combo сид-Старт: контент запрещён", "class:read,group:catalog:write,group:orders:write,group:clients:write", "create_blog_post", false},
		{"combo сид-Старт: SEO-чтение через class:read", "class:read,group:catalog:write,group:orders:write,group:clients:write", "get_seo", true},
		{"combo сид-Старт: SEO-запись скрыта (группа seo)", "class:read,group:catalog:write,group:orders:write,group:clients:write", "update_seo", false},
		{"combo сид-Старт: скидки запрещены", "class:read,group:catalog:write,group:orders:write,group:clients:write", "create_discount_code", false},
		{"combo сид-Профи: интеграции запрещены", "group:catalog,group:orders,group:clients", "create_webhook", false},
		{"combo сид-Профи: SEO разрешён", "group:catalog,group:orders,group:clients,group:seo", "update_seo", true},
		{"combo без seo: SEO скрыт", "group:catalog,group:orders,group:clients", "update_seo", false},
		{"combo сид-Профи: блог разрешён", "group:catalog,group:orders,group:clients,group:blog", "create_blog_post", true},
		{"неизвестный тул fail-closed", "class:read", "totally_unknown_tool", false},
		{"неизвестный токен не матчит ничего", "group:", "list_products", false},
		{"пробелы вокруг токенов", " class:read , group:orders:write ", "update_order", true},
	}
	for _, tt := range tests {
		t.Run(tt.name+"/"+tt.tool, func(t *testing.T) {
			if got := PlanAllowsTool(tt.csv, tt.tool); got != tt.want {
				t.Fatalf("PlanAllowsTool(%q, %q) = %v, want %v", tt.csv, tt.tool, got, tt.want)
			}
		})
	}
}

func TestValidateToolTokens(t *testing.T) {
	if err := ValidateToolTokens(""); err != nil {
		t.Fatalf("empty csv must be valid, got %v", err)
	}
	if err := ValidateToolTokens("class:read,group:catalog:write,list_products,products*"); err != nil {
		t.Fatalf("valid csv rejected: %v", err)
	}
	for _, bad := range []string{"class:admin", "group:no_such_group", "group:catalog:admin", "group:catalog:write:extra"} {
		if err := ValidateToolTokens(bad); err == nil {
			t.Fatalf("ValidateToolTokens(%q) = nil, want error", bad)
		}
	}
}
