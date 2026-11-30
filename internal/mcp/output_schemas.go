package mcp

import (
	"encoding/json"

	"github.com/chubuk/mcp-is/internal/integration/insales"
)

// Output shapes for core tools (WithOutputSchema). ids are strings; lists use the house envelope.

type ProductsPage struct {
	Items   []insales.Product `json:"items"`
	Total   int               `json:"total"`
	Page    int               `json:"page"`
	PerPage int               `json:"per_page"`
	Summary bool              `json:"summary,omitempty"`
}

// PagesPage — конверт list_pages: summary=true означает, что content страниц
// не включён (полный текст — get_page или include_content=true).
type PagesPage struct {
	Items   []insales.Page `json:"items"`
	Total   int            `json:"total"`
	Page    int            `json:"page"`
	PerPage int            `json:"per_page"`
	Summary bool           `json:"summary,omitempty"`
}

// VariantsPage — конверт list_variants (типизированные варианты).
type VariantsPage struct {
	Items []insales.Variant `json:"items"`
	Total int               `json:"total"`
}

// BlogsPage — конверт list_blogs (типизированные блоги).
type BlogsPage struct {
	Items []insales.Blog `json:"items"`
	Total int            `json:"total"`
}

// objectItemsPageSchema — конверт {items:[объект], total} для list-инструментов,
// чьи элементы приходят как []any (категории, коллекции, изображения, поля):
// описывает форму ответа, не фиксируя чужие поля.
var objectItemsPageSchema = json.RawMessage(`{"type":"object","properties":{"items":{"type":"array","items":{"type":"object","additionalProperties":true}},"total":{"type":"integer"}},"required":["items","total"]}`)

// BlogPostsPage — конверт list_blog_posts: summary=true означает, что body_html
// не включён (полный текст — get_blog_post или include_body=true).
type BlogPostsPage struct {
	Items   []insales.BlogPost `json:"items"`
	Total   int                `json:"total"`
	Page    int                `json:"page"`
	PerPage int                `json:"per_page"`
	Summary bool               `json:"summary,omitempty"`
}

type OrdersPage struct {
	Items   []insales.Order `json:"items"`
	Total   int             `json:"total"`
	Page    int             `json:"page"`
	PerPage int             `json:"per_page"`
}

type ClientsPage struct {
	Items   []any `json:"items"`
	Total   int   `json:"total"`
	Page    int   `json:"page"`
	PerPage int   `json:"per_page"`
}

type SearchProductDetailsOut struct {
	Product    any `json:"product,omitempty"`
	Products   any `json:"products,omitempty"`
	MetaFields any `json:"meta_fields,omitempty"`
	Message    any `json:"message,omitempty"`
}

type OrderFullDetailsOut struct {
	Order      any `json:"order,omitempty"`
	Client     any `json:"client,omitempty"`
	MetaFields any `json:"meta_fields,omitempty"`
}

type ClientFullProfileOut struct {
	Client            any `json:"client,omitempty"`
	RecentOrders      any `json:"recent_orders,omitempty"`
	MetaFields        any `json:"meta_fields,omitempty"`
	BonusTransactions any `json:"bonus_transactions,omitempty"`
}

type CatalogSearchOut struct {
	Items   []insales.Product `json:"items"`
	Total   int               `json:"total"`
	Page    int               `json:"page"`
	PerPage int               `json:"per_page"`
}

type CollectionProductsOut struct {
	Collection any               `json:"collection,omitempty"`
	Products   []insales.Product `json:"products,omitempty"`
}

// ── Raw outputSchema для мутационных инструментов (компромисс, план 3c #4) ──

// mutationResultSchema — форма ответа update/delete-инструментов (см. MutationResult).
var mutationResultSchema = json.RawMessage(`{"type":"object","properties":{
"ok":{"type":"boolean"},
"action":{"type":"string","enum":["create","update","delete"]},
"resource":{"type":"string"},
"id":{"type":"string"},
"title":{"type":"string"},
"changed_fields":{"type":"object","description":"{поле:{old,new}}","additionalProperties":{"type":"object","properties":{"old":{},"new":{}},"required":["old","new"]}},
"ignored_keys":{"type":"array","items":{"type":"string"}},
"data":{"type":"object","additionalProperties":true},
"deleted":{"type":"object","description":"Снимок до удаления","additionalProperties":true},
"message":{"type":"string"}},"required":["ok","action","resource","id"]}`)

// createdObjectSchema — форма ответа create-инструментов (созданный объект InSales).
var createdObjectSchema = json.RawMessage(`{"type":"object","additionalProperties":true}`)

// outputSchemaFor возвращает raw outputSchema по имени инструмента:
// update_*/delete_*/add_*/decline_* → MutationResult; create_* → generic object; иначе nil.
// Вызывается из addTool — дрейф невозможен: новые мутационные инструменты
// автоматически получают схему по классу.
func outputSchemaFor(name string) json.RawMessage {
	switch ToolClass(name) {
	case ClassDelete:
		return mutationResultSchema
	case ClassWrite:
		if len(name) >= 7 && name[:7] == "create_" {
			return createdObjectSchema
		}
		return mutationResultSchema
	default:
		return nil
	}
}
