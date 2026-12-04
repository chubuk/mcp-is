package mcp

import (
	"fmt"
	"strings"
)

// plantools.go — грамматика plans.allowed_tools и её серверная валидация.
// '' = все тулы. Токены CSV: точное имя, prefix*, class:<класс>,
// group:<группа>, group:<группа>:<класс>. Группа service (search/call/store_info)
// всегда доступна: без неё агент теряет весь интерфейс discovery.

const serviceGroup = "service"

var planTokenClasses = map[string]bool{
	ClassRead:   true,
	ClassWrite:  true,
	ClassDelete: true,
}

// planGroups — множество известных групп (из реестра toolMeta; для валидации токенов).
func planGroups() map[string]bool {
	groups := make(map[string]bool, 24)
	for _, meta := range toolMeta {
		groups[meta.Group] = true
	}
	return groups
}

// PlanAllowsTool — разрешён ли тул CSV allowed_tools тарифа.
// Неизвестное имя fail-closed (ToolMetaFor даёт класс delete, группу unknown).
func PlanAllowsTool(csv, name string) bool {
	if strings.TrimSpace(csv) == "" {
		return true
	}
	meta := ToolMetaFor(name)
	if meta.Group == serviceGroup {
		return true
	}
	for _, entry := range strings.Split(csv, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		switch {
		case entry == name:
			return true
		case strings.HasSuffix(entry, "*") && strings.HasPrefix(name, strings.TrimSuffix(entry, "*")):
			return true
		case strings.HasPrefix(entry, "class:"):
			if strings.TrimPrefix(entry, "class:") == meta.Class {
				return true
			}
		case strings.HasPrefix(entry, "group:"):
			parts := strings.Split(strings.TrimPrefix(entry, "group:"), ":")
			if parts[0] != meta.Group {
				continue
			}
			if len(parts) == 1 || (len(parts) == 2 && parts[1] == meta.Class) {
				return true
			}
		}
	}
	return false
}

// ValidateToolTokens — проверка CSV редактора тарифа (plans API): известные
// группы/классы, синтаксис токенов. Точные имена и префиксы не валидируются.
func ValidateToolTokens(csv string) error {
	if strings.TrimSpace(csv) == "" {
		return nil
	}
	groups := planGroups()
	for _, entry := range strings.Split(csv, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		switch {
		case strings.HasPrefix(entry, "class:"):
			if !planTokenClasses[strings.TrimPrefix(entry, "class:")] {
				return fmt.Errorf("неизвестный класс в токене %q (допустимо: read, write, delete)", entry)
			}
		case strings.HasPrefix(entry, "group:"):
			parts := strings.Split(strings.TrimPrefix(entry, "group:"), ":")
			if len(parts) > 2 {
				return fmt.Errorf("лишние части в токене %q (формат: group:<группа>[:<класс>])", entry)
			}
			if !groups[parts[0]] {
				return fmt.Errorf("неизвестная группа в токене %q", entry)
			}
			if len(parts) == 2 && !planTokenClasses[parts[1]] {
				return fmt.Errorf("неизвестный класс в токене %q (допустимо: read, write, delete)", entry)
			}
		}
	}
	return nil
}
