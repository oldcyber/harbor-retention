package retention

import (
	"fmt"
	"sync"
	"time"
)

// Stats собирает статистику выполнения
type Stats struct {
	mu sync.Mutex

	StartTime      time.Time
	EndTime        time.Time
	TotalArtifacts int
	Processed      int
	Deleted        int
	Errors         int
	ByRule         map[string]*RuleStats
	Report         []string
}

// RuleStats содержит статистику по правилу
type RuleStats struct {
	Total   int
	Kept    int
	Deleted int
}

func NewStats() *Stats {
	return &Stats{
		ByRule: make(map[string]*RuleStats),
	}
}

func (s *Stats) Start() {
	s.StartTime = time.Now()
}

func (s *Stats) End() {
	s.EndTime = time.Now()
}

// RecordProcessed фиксирует обработку артефакта
func (s *Stats) RecordProcessed(project, repo, ruleID string, kept bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.Processed++

	if _, exists := s.ByRule[ruleID]; !exists {
		s.ByRule[ruleID] = &RuleStats{}
	}
	stats := s.ByRule[ruleID]
	stats.Total++

	// Обновление статистики по правилу
	if kept {
		stats.Kept++
	} else {
		stats.Deleted++
		s.Deleted++
	}
}

// RecordError фиксирует ошибку
func (s *Stats) RecordError(errType, project, repo string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.Errors++
}

// AddToReport добавляет строку в отчёт
func (s *Stats) AddToReport(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.Report = append(s.Report, line)
}

// internal/retention/stats.go
func (s *Stats) GetSummary() string {
	if s.StartTime.IsZero() {
		return "Retention stats incomplete: StartTime not set"
	}
	if s.EndTime.IsZero() {
		s.EndTime = time.Now()
	}
	if s.EndTime.Before(s.StartTime) {
		// Защита от временной аномалии
		s.EndTime = s.StartTime.Add(1 * time.Millisecond)
	}

	duration := s.EndTime.Sub(s.StartTime)
	return fmt.Sprintf(
		"Retention completed: processed=%d, deleted=%d, errors=%d, duration=%s",
		s.Processed,
		s.Deleted,
		s.Errors,
		duration.String(),
	)
}
