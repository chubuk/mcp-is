package mcp

import (
	"encoding/json"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Бюджеты core-поверхности: tools/list платится в каждом промпте клиента,
// поэтому рост схем и описаний должен ломать тест, а не тихо съедать контекст.
// 0.15.2 — 68 187 B, 0.16.1 — 69 691 B, после сжатия общих outputSchema — 61 089 B.
const (
	coreToolsBudgetBytes     = 64000
	instructionsBudgetBytes  = 1600
	coreToolsExpectedMinimum = 45
	coreToolsExpectedMaximum = 50
)

func TestCoreSurfaceTokenBudget(t *testing.T) {
	s := server.NewMCPServer("test", "1.0", server.WithToolCapabilities(true), server.WithOutputSchemaValidation())
	RegisterTools(s, nil)
	RegisterDiscoveryTools(s, nil, nil)

	total, count := 0, 0
	for name := range coreToolNames {
		st := s.GetTool(name)
		if st == nil {
			t.Errorf("core tool %q not registered", name)
			continue
		}
		b, err := json.Marshal(st.Tool)
		if err != nil {
			t.Fatalf("marshal %q: %v", name, err)
		}
		total += len(b)
		count++
	}
	if count < coreToolsExpectedMinimum || count > coreToolsExpectedMaximum {
		t.Errorf("core surface = %d tools, want %d–%d", count, coreToolsExpectedMinimum, coreToolsExpectedMaximum)
	}
	if total > coreToolsBudgetBytes {
		t.Errorf("core tools/list = %d B, budget %d B — сократите описания/схемы (токены платит каждый клиент)", total, coreToolsBudgetBytes)
	}
	if len(baseInstructions) > instructionsBudgetBytes {
		t.Errorf("instructions = %d B, budget %d B", len(baseInstructions), instructionsBudgetBytes)
	}
}

// Крупные list-ответы не должны дублироваться в TextContent: дважды один
// payload — это ровно 2× токенов на каждый вызов.
func TestToolResultTextNotDuplicated(t *testing.T) {
	items := make([]map[string]any, 40)
	for i := range items {
		items[i] = map[string]any{"id": "1", "title": "товар", "description": "описание товара для объёма"}
	}
	res := toolResult(items)
	full, _ := json.Marshal(res.StructuredContent)
	text := res.Content[0].(mcp.TextContent).Text
	if len(text) > 400 {
		t.Errorf("text = %d B при structuredContent %d B — крупный список должен идти превью", len(text), len(full))
	}
}
