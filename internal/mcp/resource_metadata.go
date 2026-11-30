package mcp

import (
	"net/http"

	"github.com/mark3labs/mcp-go/server"
)

// ResourceMetadataHandler отдаёт OAuth 2.0 Protected Resource Metadata (RFC 9728)
// для MCP-эндпоинта: клиент по ней узнаёт, что ресурс существует и принимает
// Bearer в заголовке. Authorization Server у нас нет — аутентификация остаётся
// по API-ключу, поэтому authorization_servers не публикуется.
// Возвращает путь монтирования (с суффиксом ресурса, напр. .../mcp) и handler.
func (s *MCPServer) ResourceMetadataHandler(resource string) (string, http.Handler) {
	cfg := server.ProtectedResourceMetadataConfig{
		Resource:               resource,
		ScopesSupported:        []string{"mcp"},
		BearerMethodsSupported: []string{"header"},
		ResourceName:           "MCP IS",
		ResourceDocumentation:  s.documentationURL(resource),
	}
	return server.ProtectedResourceMetadataPath(resource), server.NewProtectedResourceMetadataHandler(cfg)
}

// documentationURL — база ресурса без пути эндпоинта (https://host/mcp → https://host).
func (s *MCPServer) documentationURL(resource string) string {
	if i := len(resource) - len("/mcp"); i > 0 && resource[i:] == "/mcp" {
		return resource[:i]
	}
	return resource
}

// WellKnownResourceMetadataPath — базовый путь without ресурса: часть клиентов
// (и RFC 9728 §3.1) пробует его до path-квалифицированного варианта.
const WellKnownResourceMetadataPath = server.WellKnownProtectedResourcePath
