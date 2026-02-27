package retention

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"harbor-retention/internal/config"
	"harbor-retention/internal/harbor"

	"github.com/sirupsen/logrus"
)

// Processor обрабатывает артефакты согласно политикам хранения
type Processor struct {
	client     *harbor.Client
	config     *config.Config
	engine     *PolicyEngine
	stats      *Stats
	logger     *logrus.Logger
	cancelFunc context.CancelFunc
}

func NewProcessor(client *harbor.Client, cfg *config.Config, logger *logrus.Logger) *Processor {
	return &Processor{
		client: client,
		config: cfg,
		engine: NewPolicyEngine(cfg.RulesConfig, logger),
		stats:  NewStats(),
		logger: logger,
	}
}

// Run запускает процесс очистки
func (p *Processor) Run() error {
	// Контекст с таймаутом и отменой
	ctx, cancel := context.WithTimeout(context.Background(), p.config.MaxRuntime)
	p.cancelFunc = cancel
	defer cancel()

	// Graceful shutdown
	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stopChan
		p.logger.Warn("Received shutdown signal, initiating graceful shutdown...")
		cancel()
	}()

	p.stats.Start()
	defer p.stats.End() // ← КРИТИЧНО: сразу после Start()

	p.logger.Info("Starting Harbor retention process")
	p.logger.WithFields(logrus.Fields{
		"dry_run":         p.config.DryRun,
		"min_age_days":    p.config.MinAgeDays,
		"max_delete":      p.config.MaxDeletePerRun,
		"max_runtime":     p.config.MaxRuntime,
		"rules_count":     len(p.config.RulesConfig.Rules),
		"global_excludes": p.config.RulesConfig.GlobalExcludes,
	}).Info("Retention configuration")

	// Извлечение проектов из правил
	projects := p.extractProjectsFromRules()
	if len(projects) == 0 {
		return fmt.Errorf("no projects found in rules configuration")
	}

	p.logger.Infof("Processing %d projects: %v", len(projects), projects)

	for _, project := range projects {
		if err := p.processProject(ctx, project); err != nil {
			p.logger.WithError(err).Errorf("Failed to process project %s", project)
			p.stats.RecordError("project_processing", project, "")
		}

		// Проверка отмены
		select {
		case <-ctx.Done():
			p.logger.Warn("Retention process cancelled")
			return ctx.Err()
		default:
		}

		// Проверка лимита удалений
		if p.config.MaxDeletePerRun > 0 && p.stats.Deleted >= p.config.MaxDeletePerRun {
			p.logger.Warnf("Reached max delete limit (%d), stopping", p.config.MaxDeletePerRun)
			break
		}
	}

	p.printSummary()
	p.writeReport()

	p.logger.Info("Retention process completed successfully")
	return nil
}

// extractProjectsFromRules извлекает уникальные проекты из правил
func (p *Processor) extractProjectsFromRules() []string {
	projectSet := make(map[string]bool)

	// Из правил
	for _, rule := range p.config.RulesConfig.Rules {
		if rule.Project != "" && !strings.Contains(rule.Project, "*") {
			projectSet[rule.Project] = true
		}
	}

	// Из переменной окружения (для обратной совместимости)
	projectsEnv := os.Getenv("HARBOR_PROJECTS")
	if projectsEnv != "" {
		for _, proj := range strings.Split(projectsEnv, ",") {
			proj = strings.TrimSpace(proj)
			if proj != "" {
				projectSet[proj] = true
			}
		}
	}

	projects := make([]string, 0, len(projectSet))
	for proj := range projectSet {
		projects = append(projects, proj)
	}
	return projects
}

func (p *Processor) processProject(ctx context.Context, projectName string) error {
	projectName = strings.TrimSpace(projectName)
	p.logger.WithField("project", projectName).Info("Processing project")

	repos, err := p.client.ListRepositories(ctx, projectName, p.config.PageSize)
	if err != nil {
		return fmt.Errorf("failed to list repositories: %w", err)
	}

	p.logger.WithFields(logrus.Fields{
		"project": projectName,
		"count":   len(repos),
	}).Info("Repositories found")

	for _, repo := range repos {
		// Проверка отмены
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		// === ИСПРАВЛЕНИЕ: очистка имени ДО вызова обработки ===
		repoName := strings.TrimSpace(repo.Name)
		if strings.Contains(repoName, "/") {
			parts := strings.Split(repoName, "/")
			cleanName := parts[len(parts)-1]
			p.logger.WithFields(logrus.Fields{
				"project":    projectName,
				"repo_raw":   repo.Name,
				"repo_clean": cleanName,
			}).Debug("Cleaning repository name (using last part after '/')")
			repoName = cleanName
		}

		if err := p.processRepository(ctx, projectName, repoName); err != nil {
			p.logger.WithError(err).Errorf("Failed to process repository %s/%s", projectName, repoName)
			p.stats.RecordError("repository_processing", projectName, repoName)
		}
	}

	return nil
}

func (p *Processor) processRepository(ctx context.Context, projectName, repoName string) error {
	// === ШАГ 1: Финальная валидация имени репозитория ===
	projectName = strings.TrimSpace(projectName)
	repoName = strings.TrimSpace(repoName)

	// Дополнительная защита: если имя всё ещё содержит "/", берём последнюю часть
	if strings.Contains(repoName, "/") {
		parts := strings.Split(repoName, "/")
		cleanName := parts[len(parts)-1]
		p.logger.WithFields(logrus.Fields{
			"project":    projectName,
			"repo_raw":   repoName,
			"repo_clean": cleanName,
		}).Warn("Repository name still contains '/', using last part")
		repoName = cleanName
	}

	p.logger.WithFields(logrus.Fields{
		"project": projectName,
		"repo":    repoName,
	}).Debug("Processing repository")

	// === ШАГ 2: Запрос артефактов (ТОЛЬКО ОДИН РАЗ!) ===
	artifacts, err := p.client.ListArtifacts(ctx, projectName, repoName, p.config.PageSize)
	if err != nil {
		return fmt.Errorf("failed to list artifacts for %s/%s: %w", projectName, repoName, err)
	}

	p.logger.WithFields(logrus.Fields{
		"project": projectName,
		"repo":    repoName,
		"count":   len(artifacts),
	}).Info("Artifacts found")

	p.stats.TotalArtifacts += len(artifacts)

	// === ШАГ 3: Обработка артефактов ===
	// Группировка артефактов по правилам
	ruleGroups := make(map[string][]ArtifactWithTag)

	for _, artifact := range artifacts {
		// Пропуск артефактов без тегов при необходимости
		if len(artifact.Tags) == 0 {
			if p.config.KeepUntagged {
				continue
			}
			continue
		}

		for _, tag := range artifact.Tags {
			keep, ruleID, reason := p.engine.ShouldKeep(
				projectName,
				repoName,
				tag.Name,
				artifact.PushTime,
				tag.Immutable,
				p.config.MinAgeDays,
			)

			if keep {
				p.stats.RecordProcessed(projectName, repoName, ruleID, true)
				p.logger.WithFields(logrus.Fields{
					"project": projectName,
					"repo":    repoName,
					"tag":     tag.Name,
					"reason":  reason,
				}).Debug("Keeping artifact")
				continue
			}

			// Добавление в группу для удаления
			ruleGroups[ruleID] = append(ruleGroups[ruleID], ArtifactWithTag{
				Digest:    artifact.Digest,
				Tag:       tag.Name,
				PushTime:  artifact.PushTime,
				PullTime:  artifact.PullTime,
				Project:   projectName,
				Repo:      repoName,
				RuleID:    ruleID,
				Keep:      keep,
				Reason:    reason,
				Immutable: tag.Immutable,
			})
		}
	}

	// Обработка каждой группы по правилу
	for ruleID, items := range ruleGroups {
		p.processRuleGroup(ctx, ruleID, items)
	}

	return nil
}

func (p *Processor) processRuleGroup(ctx context.Context, ruleID string, items []ArtifactWithTag) {
	if len(items) == 0 {
		return
	}

	// Сортировка по времени (новые первыми)
	sort.Slice(items, func(i, j int) bool {
		return items[i].PushTime.After(items[j].PushTime)
	})

	// Получение количества для хранения
	keepCount := 0
	for _, rule := range p.config.RulesConfig.Rules {
		if rule.ID == ruleID {
			keepCount = rule.Keep
			break
		}
	}

	p.logger.WithFields(logrus.Fields{
		"rule_id":   ruleID,
		"total":     len(items),
		"keep":      keepCount,
		"to_delete": len(items) - keepCount,
	}).Info("Processing rule group")

	// Применение политики: сохранить первые N, остальные удалить
	for i, item := range items {
		if i < keepCount {
			p.stats.RecordProcessed(item.Project, item.Repo, item.RuleID, true)
			p.logger.WithFields(logrus.Fields{
				"project":  item.Project,
				"repo":     item.Repo,
				"tag":      item.Tag,
				"position": i + 1,
				"keep":     keepCount,
			}).Debug("Keeping artifact (within keep count)")
			continue
		}

		// Удаление артефакта
		p.deleteArtifact(ctx, item)
	}
}

func (p *Processor) deleteArtifact(ctx context.Context, item ArtifactWithTag) {
	action := "would_delete"
	if !p.config.DryRun {
		if err := p.client.DeleteArtifact(ctx, item.Project, item.Repo, item.Tag); err != nil {
			p.logger.WithError(err).Errorf("Failed to delete %s/%s:%s", item.Project, item.Repo, item.Tag)
			p.stats.RecordError("deletion_failed", item.Project, item.Repo)
			return
		}
		action = "deleted"
	}

	p.stats.RecordProcessed(item.Project, item.Repo, item.RuleID, false)

	logFields := logrus.Fields{
		"project":   item.Project,
		"repo":      item.Repo,
		"tag":       item.Tag,
		"rule_id":   item.RuleID,
		"push_time": item.PushTime.Format(time.RFC3339),
		"dry_run":   p.config.DryRun,
	}

	if p.config.DryRun {
		p.logger.WithFields(logFields).Info("Would delete artifact (dry-run)")
	} else {
		p.logger.WithFields(logFields).Info("Deleted artifact")
	}

	p.stats.AddToReport(
		fmt.Sprintf("[%s] %s: %s/%s:%s (pushed: %s)",
			item.RuleID, action, item.Project, item.Repo, item.Tag, item.PushTime.Format(time.RFC3339)),
	)
}

func (p *Processor) printSummary() {
	// Защита от нулевого времени
	if p.stats.StartTime.IsZero() {
		p.logger.Warn("StartTime is zero, cannot calculate duration")
		return
	}
	if p.stats.EndTime.IsZero() {
		p.stats.EndTime = time.Now()
	}
	if p.stats.EndTime.Before(p.stats.StartTime) {
		p.stats.EndTime = p.stats.StartTime.Add(1 * time.Millisecond)
	}

	duration := p.stats.EndTime.Sub(p.stats.StartTime)

	p.logger.WithFields(logrus.Fields{
		"dry_run":    p.config.DryRun,
		"duration":   duration.String(),
		"total":      p.stats.TotalArtifacts,
		"processed":  p.stats.Processed,
		"deleted":    p.stats.Deleted,
		"errors":     p.stats.Errors,
		"max_delete": p.config.MaxDeletePerRun,
	}).Info("Retention summary")

	for _, rule := range p.config.RulesConfig.Rules {
		if stats, exists := p.stats.ByRule[rule.ID]; exists {
			p.logger.WithFields(logrus.Fields{
				"rule_id": rule.ID,
				"desc":    rule.Description,
				"total":   stats.Total,
				"kept":    stats.Kept,
				"deleted": stats.Deleted,
			}).Info("Rule statistics")
		}
	}
}

func (p *Processor) writeReport() {
	if p.config.ReportFile == "" {
		return
	}

	content := strings.Join(p.stats.Report, "\n")
	if err := os.WriteFile(p.config.ReportFile, []byte(content), 0644); err != nil {
		p.logger.WithError(err).Errorf("Failed to write report to %s", p.config.ReportFile)
	} else {
		p.logger.Infof("Report written to %s (%d lines)", p.config.ReportFile, len(p.stats.Report))
	}
}

// Shutdown инициирует graceful shutdown
func (p *Processor) Shutdown() {
	if p.cancelFunc != nil {
		p.cancelFunc()
	}
}
