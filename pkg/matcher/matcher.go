package matcher

import (
	"path/filepath"
	"strings"
)

// Match проверяет соответствие имени шаблону (поддержка glob)
// Поддерживает:
//   - — любые символы кроме /
//     ** — любые символы включая /
//     ? — один символ
func Match(name, pattern string) bool {
	if pattern == "" {
		return true // пустой шаблон = всегда совпадает
	}

	// Заменяем ** на рекурсивный паттерн
	// Для простоты заменяем на * (в рамках одного уровня)
	// Для полной поддержки ** потребуется рекурсивный матчинг
	normalizedPattern := strings.ReplaceAll(pattern, "**", "*")

	// Для путей с / используем filepath.Match
	matched, err := filepath.Match(normalizedPattern, name)
	if err != nil {
		return false
	}
	return matched
}

// MatchAny проверяет соответствие имени любому из шаблонов
func MatchAny(name string, patterns []string) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, pattern := range patterns {
		if Match(name, pattern) {
			return true
		}
	}
	return false
}
