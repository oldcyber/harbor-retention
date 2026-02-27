package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"

	"harbor-retention/internal/config"
	"harbor-retention/internal/harbor"
	"harbor-retention/internal/logger"
	"harbor-retention/internal/retention"
)

func main() {
	// Загрузка конфигурации
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load configuration: %v\n", err)
		//fmt.Fprintf(os.Stderr, "Failed to load configuration: %v\n", err)
		os.Exit(1)
	}

	// Валидация конфигурации
	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "Invalid configuration: %v\n", err)
		os.Exit(1)
	}

	// Инициализация логгера
	log, err := logger.Init(cfg.LogLevel, cfg.LogFormat)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}

	log.WithFields(logrus.Fields{
		"version": "1.0.0",
		"dry_run": cfg.DryRun,
	}).Info("Harbor Retention starting")

	// Создание клиента Harbor
	client, err := harbor.NewClient(cfg.HarborURL, cfg.Username, cfg.Password, cfg.Timeout, log)
	if err != nil {
		log.WithError(err).Fatal("Failed to create Harbor client")
	}

	// Проверка подключения
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := client.Ping(ctx); err != nil {
		log.WithError(err).Fatal("Failed to connect to Harbor")
	}
	log.Info("Successfully connected to Harbor")

	// Создание процессора
	processor := retention.NewProcessor(client, cfg, log)

	// Graceful shutdown
	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-stopChan
		log.WithField("signal", sig).Warn("Shutdown signal received, stopping retention process...")
		processor.Shutdown()
	}()

	// Запуск процесса очистки
	if err := processor.Run(); err != nil {
		log.WithError(err).Fatal("Retention process failed")
	}

	log.Info("Harbor Retention finished successfully")
}
