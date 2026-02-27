# Harbor Retention Cleanup

[![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8)](https://golang.org)
[![Harbor Compatibility](https://img.shields.io/badge/Harbor-2.0%2B-4A90E2)](https://goharbor.io)

[English version](./README_eng.md) | Русская версия

---

Утилита для гибкого управления политиками хранения образов в Harbor с поддержкой произвольных регулярных выражений, контекстных правил и безопасного удаления.

> 💡 **Почему не встроенные политики хранения?**  
> Встроенные политики Harbor используют ограниченный синтаксис `doublestar` (без регулярок) и не позволяют:
> - Различать теги по семантическим версиям (`1.2.3` vs `1.2.3-feature`)
> - Применять разные политики к разным проектам/репозиториям
> - Защищать критически важные теги с высоким приоритетом
> - Удалять "мусорные" теги, не попавшие под правила

---

## 🌐 Архитектура
```
┌─────────────────────────────────────────────────────────────┐
│ Kubernetes Cluster                                          │
├───────────────┬──────────────────────┬──────────────────────┤
│ CronJob       │ Harbor Registry      │ Logging              │
│ (daily run)   │ (v2.0+)              │ (structured)         │
└───────┬───────┴──────────┬───────────┴──────────────────────┘
        │                  │
        └──────────┬───────┘
                   │
         ┌─────────▼─────────┐
         │ harbor-retention  │
         │ • Flexible rules  │
         │ • Dry-run mode    │
         │ • Detailed logs   │
         └───────────────────┘
```

## ✨ Особенности

| Фича | Описание |
|------|----------|
| **Гибкие правила** | Произвольное количество правил с регулярными выражениями |
| **Контекстные фильтры** | Привязка правил к проектам, репозиториям, тегам |
| **Приоритеты** | Разрешение конфликтов через систему приоритетов |
| **Исключения** | Защита критических тегов через `EXCLUDE=true` |
| **Dry-run режим** | Безопасная проверка перед реальным удалением |
| **Graceful shutdown** | Безопасная остановка при получении сигнала |
| **Robot Accounts** | Поддержка аутентификации через токены |
| **Минимальные права** | Требуются только `Pull` + `Delete` |

## 🚀 Быстрый старт

### 1. Создайте Robot Account в Harbor

1. Projects → `<YOUR_PROJECT>` → **Robot Accounts** → **New Robot Account**
   - Name: `retention-cleanup`
   - Permissions: Repository `**` (все репозитории), Actions: Pull + Delete
   - Expiration: 365 дней
2. Скопируйте токен (показывается один раз!)

### 2. Создайте Kubernetes Secret

```bash
kubectl create secret generic harbor-robot-token \
  --namespace=harbor \
  --from-literal=username='robot$<PROJECT>+<NAME>' \
  --from-literal='password=<YOUR_TOKEN>'
```

### 3. Настройте CronJob

```yaml
# k8s/cronjob.yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: harbor-retention
  namespace: harbor
spec:
  schedule: "0 2 * * *"  # Ежедневно в 2:00 UTC
  successfulJobsHistoryLimit: 3
  failedJobsHistoryLimit: 3
  jobTemplate:
    spec:
      template:
        spec:
          serviceAccountName: harbor-retention
          containers:
          - name: harbor-retention
            image: harbor.example.com/infra/harbor-retention:1.0.0
            envFrom:
            - secretRef:
                name: harbor-robot-token
            env:
            - name: HARBOR_URL
              value: "https://harbor.example.com"
            - name: DRY_RUN
              value: "false"
            - name: MIN_AGE_DAYS
              value: "1"
            - name: RULE_0_PATTERN
              value: "^[0-9]+\\.[0-9]+\\.[0-9]+$"
            - name: RULE_0_KEEP
              value: "10"
            - name: RULE_0_PROJECT
              value: "<YOUR_PROJECT>"
            - name: RULE_0_REPOSITORY
              value: "*"
            - name: RULE_0_PRIORITY
              value: "100"
            resources:
              requests:
                memory: "128Mi"
                cpu: "100m"
              limits:
                memory: "256Mi"
                cpu: "200m"
            securityContext:
              allowPrivilegeEscalation: false
              readOnlyRootFilesystem: true
              capabilities:
                drop:
                - ALL
          restartPolicy: OnFailure
          securityContext:
            runAsNonRoot: true
            runAsUser: 10001
            runAsGroup: 10001
            fsGroup: 10001
```

### 4. Запустите в режиме тестирования

```bash
# Сначала включите dry-run
kubectl patch cronjob harbor-retention -n harbor \
  --type='json' -p='[{"op": "replace", "path": "/spec/jobTemplate/spec/template/spec/containers/0/env/2/value", "value": "true"}]'

# Запустите вручную
kubectl create job --from=cronjob/harbor-retention harbor-retention-test -n harbor

# Проверьте логи
kubectl logs -f job/harbor-retention-test -n harbor | grep "Would delete"

# Проверьте отчёт
kubectl cp harbor/harbor-retention-test:/tmp/harbor-retention-report.txt ./report.txt
cat ./report.txt
```

### 🔒 Безопасность

| Рекомендация | Реализация |
|--------------|------------|
| Минимальные права | Используйте только Pull + Delete |
| Robot Accounts | Не используйте учётные записи пользователей |
| Срок действия | Устанавливайте expiration ≤ 365 дней |
| Сетевые политики | Ограничьте доступ только к Harbor API |
| Non-root контейнер | Запуск от пользователя 10001 |
| Read-only FS | readOnlyRootFilesystem: true |
| Dropped capabilities | drop: [ALL] |

### 📁 Структура проекта

```
harbor-retention/
├── cmd/                  # Точка входа приложения
├── internal/
│   ├── config/           # Загрузка конфигурации из env
│   ├── harbor/           # Клиент Harbor API
│   ├── retention/        # Движок политик хранения
│   └── logger/           # Структурированное логирование
├── pkg/
│   └── matcher/          # Glob-матчер для проектов/репозиториев
├── docs/                 # Документация
│   ├── UTILITY.md        # Руководство (английский)
│   └── UTILITY_eng.md   # Руководство (русский)
├── k8s/                  # Манифесты Kubernetes
│   ├── cronjob.yaml
│   ├── serviceaccount.yaml
│   └── role.yaml
├── Dockerfile
├── go.mod
└── README.md             # Этот файл
```

### 🧪 Требования

| Компонент | Версия | Примечание |
|-----------|--------|------------|
| Harbor | 2.0+ | API v2.0 |
| Go | 1.21+ | Для сборки |
| Kubernetes | 1.20+ | Для деплоя |
| Docker | 20.10+ | Для сборки образа |

### 📜 Лицензия

Проект распространяется под лицензией MIT.

### 🤝 Вклад в проект

1. Форкните репозиторий
2. Создайте ветку (`git checkout -b feature/AmazingFeature`)
3. Зафиксируйте изменения (`git commit -m 'Add some AmazingFeature'`)
4. Отправьте ветку (`git push origin feature/AmazingFeature`)
5. Откройте Pull Request

### 📞 Поддержка

Для вопросов и поддержки создайте Issue или напишите в чат вашей команды.

> 💡 Совет: Всегда запускайте в DRY_RUN=true перед первым использованием в продакшне!
