package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

// Config содержит всю конфигурацию приложения
type Config struct {
	// Harbor API
	HarborURL  string        `json:"harbor_url"`
	Username   string        `json:"username"`
	Password   string        `json:"password"`
	DryRun     bool          `json:"dry_run"`
	PageSize   int           `json:"page_size"`
	Timeout    time.Duration `json:"timeout"`
	RetryCount int           `json:"retry_count"`
	RetryDelay time.Duration `json:"retry_delay"`

	// Поведение
	KeepUntagged    bool          `json:"keep_untagged"`
	MinAgeDays      int           `json:"min_age_days"`
	MaxDeletePerRun int           `json:"max_delete_per_run"`
	ReportFile      string        `json:"report_file"`
	MaxRuntime      time.Duration `json:"max_runtime"`

	// Правила хранения
	RulesConfig *RulesConfig `json:"rules_config"`

	// Метрики
	MetricsEnabled bool   `json:"metrics_enabled"`
	MetricsAddr    string `json:"metrics_addr"`

	// Логирование
	LogLevel  string `json:"log_level"`
	LogFormat string `json:"log_format"`
}

// Validate проверяет корректность конфигурации
func (c *Config) Validate() error {
	if c.HarborURL == "" {
		return errors.New("HARBOR_URL is required")
	}
	if c.Username == "" {
		return errors.New("HARBOR_USERNAME is required")
	}
	if c.Password == "" {
		return errors.New("HARBOR_PASSWORD is required")
	}
	if c.PageSize <= 0 || c.PageSize > 1000 {
		return errors.New("PAGE_SIZE must be between 1 and 1000")
	}
	if c.RetryCount < 0 || c.RetryCount > 10 {
		return errors.New("RETRY_COUNT must be between 0 and 10")
	}
	if c.MaxDeletePerRun < 0 {
		return errors.New("MAX_DELETE_PER_RUN cannot be negative")
	}
	if c.MinAgeDays < 0 {
		return errors.New("MIN_AGE_DAYS cannot be negative")
	}
	if c.RulesConfig == nil || len(c.RulesConfig.Rules) == 0 {
		return errors.New("at least one retention rule must be defined")
	}
	if err := c.RulesConfig.Validate(); err != nil {
		return fmt.Errorf("rules validation failed: %w", err)
	}
	return nil
}

// Load загружает конфигурацию из переменных окружения
func Load() (*Config, error) {
	// Загрузка .env файла (опционально)
	_ = godotenv.Load()

	cfg := &Config{}

	// Harbor API
	cfg.HarborURL = getEnv("HARBOR_URL", "")
	cfg.Username = getEnv("HARBOR_USERNAME", "")
	cfg.Password = getEnv("HARBOR_PASSWORD", "")

	dryRunStr := getEnv("DRY_RUN", "true")
	var err error
	cfg.DryRun, err = strconv.ParseBool(dryRunStr)
	if err != nil {
		return nil, fmt.Errorf("invalid DRY_RUN value '%s': %w", dryRunStr, err)
	}

	cfg.PageSize, err = parseIntEnv("PAGE_SIZE", 100, 1, 1000)
	if err != nil {
		return nil, err
	}

	timeoutSec, err := parseIntEnv("TIMEOUT_SECONDS", 30, 5, 300)
	if err != nil {
		return nil, err
	}
	cfg.Timeout = time.Duration(timeoutSec) * time.Second

	cfg.RetryCount, err = parseIntEnv("RETRY_COUNT", 3, 0, 10)
	if err != nil {
		return nil, err
	}

	retryDelaySec, err := parseIntEnv("RETRY_DELAY_SECONDS", 2, 1, 30)
	if err != nil {
		return nil, err
	}
	cfg.RetryDelay = time.Duration(retryDelaySec) * time.Second

	// Поведение
	keepUntaggedStr := getEnv("KEEP_UNTAGGED", "true")
	cfg.KeepUntagged, err = strconv.ParseBool(keepUntaggedStr)
	if err != nil {
		return nil, fmt.Errorf("invalid KEEP_UNTAGGED value '%s': %w", keepUntaggedStr, err)
	}

	cfg.MinAgeDays, err = parseIntEnv("MIN_AGE_DAYS", 0, 0, 3650)
	if err != nil {
		return nil, err
	}

	cfg.MaxDeletePerRun, err = parseIntEnv("MAX_DELETE_PER_RUN", 0, 0, 10000)
	if err != nil {
		return nil, err
	}

	cfg.ReportFile = getEnv("REPORT_FILE", "/tmp/harbor-retention-report.txt")

	maxRuntimeMin, err := parseIntEnv("MAX_RUNTIME_MINUTES", 60, 1, 1440)
	if err != nil {
		return nil, err
	}
	cfg.MaxRuntime = time.Duration(maxRuntimeMin) * time.Minute

	// Метрики
	metricsEnabledStr := getEnv("METRICS_ENABLED", "true")
	cfg.MetricsEnabled, err = strconv.ParseBool(metricsEnabledStr)
	if err != nil {
		return nil, fmt.Errorf("invalid METRICS_ENABLED value '%s': %w", metricsEnabledStr, err)
	}
	cfg.MetricsAddr = getEnv("METRICS_ADDR", ":9090")

	// Логирование
	cfg.LogLevel = getEnv("LOG_LEVEL", "info")
	cfg.LogFormat = getEnv("LOG_FORMAT", "json")

	// Загрузка правил
	rulesCfg, err := LoadRules()
	if err != nil {
		return nil, fmt.Errorf("failed to load retention rules: %w", err)
	}
	cfg.RulesConfig = rulesCfg

	return cfg, nil
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func parseIntEnv(key string, defaultValue, min, max int) (int, error) {
	valueStr := getEnv(key, fmt.Sprintf("%d", defaultValue))
	value, err := strconv.Atoi(valueStr)
	if err != nil {
		return 0, fmt.Errorf("invalid %s value '%s': %w", key, valueStr, err)
	}
	if value < min || value > max {
		return 0, fmt.Errorf("%s value %d out of range [%d, %d]", key, value, min, max)
	}
	return value, nil
}
