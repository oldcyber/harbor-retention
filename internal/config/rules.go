package config

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Rule представляет одно правило хранения
type Rule struct {
	ID          string         `json:"id"`
	Pattern     *regexp.Regexp `json:"pattern"`
	PatternStr  string         `json:"pattern_str"`
	Keep        int            `json:"keep"`
	Project     string         `json:"project"`
	Repository  string         `json:"repository"`
	Priority    int            `json:"priority"`
	Exclude     bool           `json:"exclude"`
	Description string         `json:"description"`
}

// RulesConfig содержит все правила и глобальные исключения
type RulesConfig struct {
	Rules          []Rule   `json:"rules"`
	GlobalExcludes []string `json:"global_excludes"`
}

// Validate проверяет корректность правил
func (rc *RulesConfig) Validate() error {
	if len(rc.Rules) == 0 {
		return fmt.Errorf("no rules defined")
	}

	ruleIDs := make(map[string]bool)
	for i, rule := range rc.Rules {
		if rule.ID == "" {
			return fmt.Errorf("rule %d has empty ID", i)
		}
		if ruleIDs[rule.ID] {
			return fmt.Errorf("duplicate rule ID: %s", rule.ID)
		}
		ruleIDs[rule.ID] = true

		if rule.Pattern == nil {
			return fmt.Errorf("rule %s has invalid pattern", rule.ID)
		}
		if rule.Keep < 0 {
			return fmt.Errorf("rule %s has negative KEEP value", rule.ID)
		}
	}

	return nil
}

// LoadRules загружает правила из переменных окружения
func LoadRules() (*RulesConfig, error) {
	rules := []Rule{}
	ruleIndices := map[int]bool{}

	// Собираем все индексы правил
	for _, env := range os.Environ() {
		if strings.HasPrefix(env, "RULE_") && strings.Contains(env, "_PATTERN=") {
			parts := strings.SplitN(env, "=", 2)
			key := parts[0]
			// Извлекаем индекс: RULE_0_PATTERN → 0
			idxPart := strings.TrimPrefix(key, "RULE_")
			idxStr := strings.SplitN(idxPart, "_", 2)[0]
			if idx, err := strconv.Atoi(idxStr); err == nil {
				ruleIndices[idx] = true
			}
		}
	}

	if len(ruleIndices) == 0 {
		return nil, fmt.Errorf("no rules defined. Set at least RULE_0_PATTERN")
	}

	// Сортируем индексы
	indices := []int{}
	for idx := range ruleIndices {
		indices = append(indices, idx)
	}
	sort.Ints(indices)

	// Загружаем каждое правило
	for _, idx := range indices {
		rule, err := loadRule(idx)
		if err != nil {
			return nil, fmt.Errorf("failed to load rule %d: %w", idx, err)
		}
		if rule != nil {
			rules = append(rules, *rule)
		}
	}

	// Глобальные исключения
	globalExcludes := []string{}
	excludeStr := os.Getenv("GLOBAL_EXCLUDE_TAGS")
	if excludeStr != "" {
		for _, tag := range strings.Split(excludeStr, ",") {
			tag = strings.TrimSpace(tag)
			if tag != "" {
				globalExcludes = append(globalExcludes, tag)
			}
		}
	}

	return &RulesConfig{
		Rules:          rules,
		GlobalExcludes: globalExcludes,
	}, nil
}

func loadRule(idx int) (*Rule, error) {
	prefix := fmt.Sprintf("RULE_%d_", idx)

	patternStr := os.Getenv(prefix + "PATTERN")
	if patternStr == "" {
		return nil, fmt.Errorf("PATTERN not defined for rule %d", idx)
	}

	// Валидация: проверяем, что паттерн не содержит \d, \w, \s
	invalidPatterns := []struct {
		pattern string
		reason  string
	}{
		{`\d`, "use [0-9] instead of \\d"},
		{`\D`, "use [^0-9] instead of \\D"},
		{`\w`, "use [a-zA-Z0-9_] instead of \\w"},
		{`\W`, "use [^a-zA-Z0-9_] instead of \\W"},
		{`\s`, "use [ \\t\\n\\r] instead of \\s"},
		{`\S`, "use [^ \\t\\n\\r] instead of \\S"},
	}

	for _, check := range invalidPatterns {
		if strings.Contains(patternStr, check.pattern) {
			return nil, fmt.Errorf(
				"invalid regex pattern for rule %d: '%s' contains %s (%s)",
				idx, patternStr, check.pattern, check.reason,
			)
		}
	}

	pattern, err := regexp.Compile(patternStr)
	if err != nil {
		return nil, fmt.Errorf("invalid regex pattern for rule %d ('%s'): %w", idx, patternStr, err)
	}

	keepStr := os.Getenv(prefix + "KEEP")
	if keepStr == "" {
		return nil, fmt.Errorf("KEEP not defined for rule %d", idx)
	}
	keep, err := strconv.Atoi(keepStr)
	if err != nil {
		return nil, fmt.Errorf("invalid KEEP value '%s' for rule %d: %w", keepStr, idx, err)
	}
	if keep < 0 {
		return nil, fmt.Errorf("KEEP value %d cannot be negative for rule %d", keep, idx)
	}

	priorityStr := os.Getenv(prefix + "PRIORITY")
	priority := 0
	if priorityStr != "" {
		if p, err := strconv.Atoi(priorityStr); err == nil {
			priority = p
		}
	}

	excludeStr := os.Getenv(prefix + "EXCLUDE")
	exclude := false
	if excludeStr != "" {
		if e, err := strconv.ParseBool(excludeStr); err == nil {
			exclude = e
		}
	}

	return &Rule{
		ID:          fmt.Sprintf("rule-%d", idx),
		Pattern:     pattern,
		PatternStr:  patternStr,
		Keep:        keep,
		Project:     os.Getenv(prefix + "PROJECT"),
		Repository:  os.Getenv(prefix + "REPOSITORY"),
		Priority:    priority,
		Exclude:     exclude,
		Description: os.Getenv(prefix + "DESCRIPTION"),
	}, nil
}
