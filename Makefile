# =============================================================================
# Harbor Retention Cleanup — Makefile
# =============================================================================

SHELL := /bin/bash
.ONESHELL:
.SHELLFLAGS := -eu -o pipefail -c
MAKEFLAGS += --no-builtin-rules

# =============================================================================
# Конфигурация
# =============================================================================

# Репозиторий образа (переопределяется через IMAGE_REPO=...)
IMAGE_REPO ?= harbor.example.com/infra
IMAGE_NAME ?= harbor-retention

# Целевая платформа для Kubernetes (стандартно linux/amd64)
PLATFORM ?= linux/amd64

# Версия: автоматически из git tag или текущего коммита
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev-$(shell date +%Y%m%d)")
BUILD_DATE = $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
GIT_COMMIT = $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
GIT_BRANCH = $(shell git rev-parse --abbrev-ref HEAD 2>/dev/null || echo "unknown")

# Флаг "чистый релиз" (без суффиксов -dirty/-g*)
IS_RELEASE = $(shell echo "$(VERSION)" | grep -Eq '^[vV]?[0-9]+\.[0-9]+\.[0-9]+$$' && echo "true" || echo "false")

# Docker buildx builder (авто-создание при необходимости)
BUILDER_NAME = harbor-retention-builder

# =============================================================================
# Проверки окружения
# =============================================================================

# Проверка наличия docker
ifeq ($(shell command -v docker 2>/dev/null),)
$(error Docker не установлен. Установите Docker Desktop для macOS)
endif

# Проверка наличия buildx
ifeq ($(shell docker buildx version 2>/dev/null),)
$(error Docker Buildx не установлен. Обновите Docker Desktop до версии 20.10+)
endif

# Создание/настройка buildx builder для кросс-компиляции
.PHONY: setup-builder
setup-builder:
	@echo "🔧 Настройка Docker Buildx builder..."
	@if ! docker buildx inspect $(BUILDER_NAME) >/dev/null 2>&1; then \
		docker buildx create --name $(BUILDER_NAME) --driver docker-container --use; \
	else \
		docker buildx use $(BUILDER_NAME); \
	fi
	@docker buildx inspect $(BUILDER_NAME) | grep -q "linux/amd64" || \
		(echo "⚠️  Builder не поддерживает linux/amd64. Запускаем загрузку..."; \
		 docker buildx inspect --bootstrap $(BUILDER_NAME))

# =============================================================================
# Цели сборки
# =============================================================================

.PHONY: build
build: setup-builder
	@echo "🐳 Сборка образа для $(PLATFORM): $(IMAGE_REPO)/$(IMAGE_NAME):$(VERSION)"
	@echo "   Версия: $(VERSION)"
	@echo "   Платформа: $(PLATFORM)"
	@echo "   Git commit: $(GIT_COMMIT)"
	@docker buildx build \
		--platform $(PLATFORM) \
		--build-arg VERSION=$(VERSION) \
		--build-arg BUILD_DATE=$(BUILD_DATE) \
		--build-arg GIT_COMMIT=$(GIT_COMMIT) \
		--build-arg GIT_BRANCH=$(GIT_BRANCH) \
		--tag $(IMAGE_REPO)/$(IMAGE_NAME):$(VERSION) \
		--output type=docker \
		.
	@echo "✅ Образ собран: $(IMAGE_REPO)/$(IMAGE_NAME):$(VERSION)"

.PHONY: build-multi
build-multi: setup-builder
	@echo "🐳 Сборка мультиплатформенного образа (linux/amd64,linux/arm64)..."
	@docker buildx build \
		--platform linux/amd64,linux/arm64 \
		--build-arg VERSION=$(VERSION) \
		--build-arg BUILD_DATE=$(BUILD_DATE) \
		--build-arg GIT_COMMIT=$(GIT_COMMIT) \
		--build-arg GIT_BRANCH=$(GIT_BRANCH) \
		--tag $(IMAGE_REPO)/$(IMAGE_NAME):$(VERSION) \
		--push \
		.
	@echo "✅ Мультиплатформенный образ запушен: $(IMAGE_REPO)/$(IMAGE_NAME):$(VERSION)"

.PHONY: login
login:
ifndef NEXUS_USER
	$(error NEXUS_USER не установлен. Пример: make login NEXUS_USER='robot$$project+name' NEXUS_PASS='токен')
endif
ifndef NEXUS_PASS
	$(error NEXUS_PASS не установлен)
endif
	@echo "🔑 Аутентификация в $(IMAGE_REPO)..."
	@echo "$(NEXUS_PASS)" | docker login $(shell echo $(IMAGE_REPO) | cut -d/ -f1) -u "$(NEXUS_USER)" --password-stdin
	@echo "✅ Успешная аутентификация"

.PHONY: push
push: login
	@echo "📤 Пуш образа: $(IMAGE_REPO)/$(IMAGE_NAME):$(VERSION)"
	@docker push $(IMAGE_REPO)/$(IMAGE_NAME):$(VERSION)
	@echo "✅ Образ запушен"

.PHONY: tag-latest
tag-latest:
ifeq ($(IS_RELEASE),true)
	@echo "🏷️  Присваивание тега 'latest' (релизная версия)"
	@docker tag $(IMAGE_REPO)/$(IMAGE_NAME):$(VERSION) $(IMAGE_REPO)/$(IMAGE_NAME):latest
	@docker push $(IMAGE_REPO)/$(IMAGE_NAME):latest
	@echo "✅ Тег 'latest' обновлён"
else
	@echo "⚠️  Пропуск тега 'latest' для не-релизной версии: $(VERSION)"
	@echo "💡 Релизные версии должны иметь формат: v1.2.3 (без суффиксов -dirty/-g*)"
endif

.PHONY: release
release: build push tag-latest
	@echo ""
	@echo "🚀 Релиз успешно задеплоен:"
	@echo "   Версия: $(VERSION)"
	@echo "   Образ: $(IMAGE_REPO)/$(IMAGE_NAME):$(VERSION)"
ifeq ($(IS_RELEASE),true)
	@echo "   Latest: $(IMAGE_REPO)/$(IMAGE_NAME):latest"
endif

.PHONY: dev
dev:
	@VERSION="dev-$(shell date +%Y%m%d-%H%M%S)" $(MAKE) build PLATFORM=linux/amd64
	@echo ""
	@echo "🔧 Дев-образ готов: $(IMAGE_REPO)/$(IMAGE_NAME):dev-$(shell date +%Y%m%d-%H%M%S)"
	@echo "💡 Для тестирования:"
	@echo "   docker run --rm $(IMAGE_REPO)/$(IMAGE_NAME):dev-$(shell date +%Y%m%d-%H%M%S) version"

.PHONY: version
version:
	@echo "$(VERSION)"

.PHONY: clean
clean:
	@echo "🧹 Очистка локальных образов..."
	@-docker rmi $(IMAGE_REPO)/$(IMAGE_NAME):$(VERSION) 2>/dev/null || true
	@-docker rmi $(IMAGE_REPO)/$(IMAGE_NAME):latest 2>/dev/null || true
	@echo "✅ Очистка завершена"

.PHONY: help
help:
	@echo "Harbor Retention Cleanup — Makefile"
	@echo "======================================"
	@echo ""
	@echo "ОСНОВНЫЕ КОМАНДЫ:"
	@echo "  make build        Собрать образ для linux/amd64 (Kubernetes)"
	@echo "  make release      Собрать + запушить релиз (требует NEXUS_USER/PASS)"
	@echo "  make dev          Собрать дев-образ с временной версией"
	@echo "  make version      Показать текущую версию"
	@echo ""
	@echo "ПЛАТФОРМЫ:"
	@echo "  make build PLATFORM=linux/amd64   ← Стандарт для Kubernetes (по умолчанию)"
	@echo "  make build PLATFORM=linux/arm64   ← Для ARM-кластеров"
	@echo "  make build-multi                  ← Мультиплатформенная сборка (amd64+arm64)"
	@echo ""
	@echo "АУТЕНТИФИКАЦИЯ:"
	@echo "  make login NEXUS_USER='robot$$user' NEXUS_PASS='токен'"
	@echo ""
	@echo "ПЕРЕМЕННЫЕ:"
	@echo "  IMAGE_REPO=...    Базовый репозиторий (по умолчанию: $(IMAGE_REPO))"
	@echo "  VERSION=...       Версия образа (автоизвлечение из git)"
	@echo "  PLATFORM=...      Целевая платформа (по умолчанию: linux/amd64)"
	@echo ""
	@echo "ПРИМЕРЫ:"
	@echo "  # Сборка релиза на чистом теге v1.2.3:"
	@echo "  git checkout v1.2.3"
	@echo "  make release \\"
	@echo "    IMAGE_REPO=harbor.example.com/infra \\"
	@echo "    NEXUS_USER='robot$$project+name' \\"
	@echo "    NEXUS_PASS='ваш_токен'"
	@echo ""
	@echo "  # Дев-сборка на macOS ARM для тестирования:"
	@echo "  make dev"
	@echo ""
	@echo "  # Принудительная сборка под amd64 (для Kubernetes):"
	@echo "  make build PLATFORM=linux/amd64"

# Защита от случайного запуска без цели
.DEFAULT_GOAL := help