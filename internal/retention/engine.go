package retention

import (
	"time"

	"harbor-retention/internal/config"
	"harbor-retention/pkg/matcher"

	"github.com/sirupsen/logrus"
)

// ArtifactWithTag представляет артефакт с метаданными для обработки
type ArtifactWithTag struct {
	Digest    string
	Tag       string
	PushTime  time.Time
	PullTime  time.Time
	Project   string
	Repo      string
	RuleID    string
	Keep      bool
	Reason    string
	Immutable bool
}

// PolicyEngine применяет правила к артефактам
type PolicyEngine struct {
	rulesConfig *config.RulesConfig
	logger      *logrus.Logger
}

func NewPolicyEngine(rulesConfig *config.RulesConfig, logger *logrus.Logger) *PolicyEngine {
	return &PolicyEngine{
		rulesConfig: rulesConfig,
		logger:      logger,
	}
}

// ClassifyTag определяет, какое правило применяется к тегу
func (e *PolicyEngine) ClassifyTag(project, repo, tag string) (applies bool, rule *config.Rule, reason string) {
	// Глобальные исключения
	for _, excluded := range e.rulesConfig.GlobalExcludes {
		if tag == excluded {
			e.logger.WithFields(logrus.Fields{
				"project": project,
				"repo":    repo,
				"tag":     tag,
				"reason":  "global_exclude",
			}).Debug("Tag excluded by global rule")
			return true, nil, "global exclude"
		}
	}

	// Поиск подходящего правила (по приоритету)
	candidateRules := []config.Rule{}
	for _, r := range e.rulesConfig.Rules {
		// Проверка проекта
		if !matcher.Match(project, r.Project) {
			continue
		}
		// Проверка репозитория
		if !matcher.Match(repo, r.Repository) {
			continue
		}
		// Проверка тега + ОТЛАДКА
		matches := r.Pattern.MatchString(tag)
		e.logger.WithFields(logrus.Fields{
			"rule_id":      r.ID,
			"pattern":      r.PatternStr,
			"tag":          tag,
			"matches":      matches,
			"project":      project,
			"repo":         repo,
			"rule_project": r.Project,
			"rule_repo":    r.Repository,
		}).Debug("Rule match attempt")

		if matches {
			candidateRules = append(candidateRules, r)
		}
	}

	if len(candidateRules) == 0 {
		e.logger.WithFields(logrus.Fields{
			"project": project,
			"repo":    repo,
			"tag":     tag,
		}).Debug("No matching rule found for tag")
		return false, nil, "no matching rule"
	}

	// Выбираем правило с наивысшим приоритетом
	selected := candidateRules[0]
	for _, r := range candidateRules[1:] {
		if r.Priority > selected.Priority {
			selected = r
		}
	}

	e.logger.WithFields(logrus.Fields{
		"project":  project,
		"repo":     repo,
		"tag":      tag,
		"rule_id":  selected.ID,
		"priority": selected.Priority,
		"pattern":  selected.PatternStr,
	}).Debug("Tag matched rule")

	return true, &selected, "matched rule " + selected.ID
}

// ShouldKeep определяет, следует ли сохранить артефакт
func (e *PolicyEngine) ShouldKeep(project, repo, tag string, pushTime time.Time, immutable bool, minAgeDays int) (keep bool, ruleID string, reason string) {
	// Неизменяемые теги всегда сохраняются
	if immutable {
		return true, "", "immutable tag"
	}

	// Проверка минимального возраста
	if minAgeDays > 0 {
		minAge := time.Now().AddDate(0, 0, -minAgeDays)
		if pushTime.After(minAge) {
			return true, "", "too young (min age not reached)"
		}
	}

	applies, rule, classificationReason := e.ClassifyTag(project, repo, tag)
	if !applies {
		return true, "", "no matching rule (default keep)"
	}

	// Глобальное исключение или правило с Exclude=true
	if rule == nil || rule.Exclude {
		return true, "", classificationReason
	}

	return false, rule.ID, classificationReason
}
