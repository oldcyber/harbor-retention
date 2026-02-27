# Harbor Retention Cleanup

[![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8)](https://golang.org)
[![Harbor Compatibility](https://img.shields.io/badge/Harbor-2.0%2B-4A90E2)](https://goharbor.io)

English version | [Русская версия](./README.md)

A utility for flexible management of Docker image retention policies in Harbor Registry with support for custom regex patterns, contextual rules, and safe deletion.

> 💡 **Why not built-in retention policies?**  
> Harbor's built-in policies use limited `doublestar` syntax (no regex) and don't allow:
> - Distinguishing tags by semantic versions (`1.2.3` vs `1.2.3-feature`)
> - Applying different policies to different projects/repositories
> - Protecting critical tags with high priority
> - Cleaning up "junk" tags that don't match any rule

---

## 🌐 Architecture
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
          ┌────────▼─────────┐
          │ harbor-retention  │
          │ • Flexible rules  │
          │ • Dry-run mode    │
          │ • Detailed logs   │
          └───────────────────┘
```

## ✨ Features

| Feature | Description |
|---------|-------------|
| **Flexible Rules** | Unlimited rules with regex patterns |
| **Contextual Filters** | Bind rules to projects, repositories, tags |
| **Priorities** | Conflict resolution via priority system |
| **Exclusions** | Protect critical tags with `EXCLUDE=true` |
| **Dry-run Mode** | Safe verification before actual deletion |
| **Graceful Shutdown** | Clean stop on signal reception |
| **Robot Accounts** | Token-based authentication support |
| **Minimal Permissions** | Requires only `Pull` + `Delete` |

## 🚀 Quick Start

### 1. Create a Robot Account in Harbor

1. Projects → `<YOUR_PROJECT>` → **Robot Accounts** → **New Robot Account**
   - Name: `retention-cleanup`
   - Permissions: Repository `**` (all repositories), Actions: Pull + Delete
   - Expiration: 365 days
2. Copy the token (shown only once!)

### 2. Create Kubernetes Secret

```bash
kubectl create secret generic harbor-robot-token \
  --namespace=harbor \
  --from-literal=username='robot$<PROJECT>+<NAME>' \
  --from-literal='password=<YOUR_TOKEN>'
```

### 3. Configure CronJob

```yaml
# k8s/cronjob.yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: harbor-retention
  namespace: harbor
spec:
  schedule: "0 2 * *"  # Daily at 2:00 UTC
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

### 4. Test with Dry-run Mode

```bash
# First enable dry-run
kubectl patch cronjob harbor-retention -n harbor \
  --type='json' -p='[{"op": "replace", "path": "/spec/jobTemplate/spec/template/spec/containers/0/env/2/value", "value": "true"}]'

# Run manually
kubectl create job --from=cronjob/harbor-retention harbor-retention-test -n harbor

# Check logs
kubectl logs -f job/harbor-retention-test -n harbor | grep "Would delete"

# Check report
kubectl cp harbor/harbor-retention-test:/tmp/harbor-retention-report.txt ./report.txt
cat ./report.txt
```

### 🔒 Security

| Recommendation | Implementation |
|---------------|----------------|
| Minimal permissions | Use only Pull + Delete |
| Robot Accounts | Don't use user accounts |
| Expiration | Set expiry ≤ 365 days |
| Network policies | Limit access to Harbor API only |
| Non-root container | Run as user 10001 |
| Read-only FS | readOnlyRootFilesystem: true |
| Dropped capabilities | drop: [ALL] |

### 📁 Project Structure

```
harbor-retention/
├── cmd/                  # Application entry point
├── internal/
│   ├── config/           # Environment configuration loading
│   ├── harbor/           # Harbor API client
│   ├── retention/       # Retention policy engine
│   └── logger/          # Structured logging
├── pkg/
│   └── matcher/         # Glob matcher for projects/repositories
├── docs/                # Documentation
│   ├── UTILITY.md        # User guide (Russian)
│   └── UTILITY_eng.md   # User guide (English)
├── k8s/                 # Kubernetes manifests
│   ├── cronjob.yaml
│   ├── serviceaccount.yaml
│   └── role.yaml
├── Dockerfile
├── go.mod
└── README.md            # This file
```

### 🧪 Requirements

| Component | Version | Notes |
|-----------|---------|-------|
| Harbor | 2.0+ | API v2.0 |
| Go | 1.21+ | For building |
| Kubernetes | 1.20+ | For deployment |
| Docker | 20.10+ | For image building |

### 📜 License

MIT License.

### 🤝 Contributing

1. Fork the repository
2. Create a branch (`git checkout -b feature/AmazingFeature`)
3. Commit your changes (`git commit -m 'Add some AmazingFeature'`)
4. Push to the branch (`git push origin feature/AmazingFeature`)
5. Open a Pull Request

### 📞 Support

For questions and support, create an Issue or contact your team chat.

> 💡 Tip: Always run with DRY_RUN=true before using in production!
