# Harbor Retention Utility — User Guide

The `harbor-retention` utility provides a flexible system for managing image retention policies through configurable rules based on regular expressions.

## 🧩 Rules Concept

Rules are applied **sequentially** in ascending priority order. Each rule defines:

1. **What to match** — regex pattern for tags
2. **Where to apply** — project and repository (optional)
3. **How many to keep** — count of recent versions
4. **Priority** — conflict resolution

## ⚙️ Configuration via Environment Variables

### Required Parameters

| Variable | Description | Example |
|----------|-------------|---------|
| `HARBOR_URL` | Harbor Registry URL | `https://harbor.example.com` |
| `HARBOR_USERNAME` | Username or Robot Account | `robot$<PROJECT>+<NAME>` |
| `HARBOR_PASSWORD` | Password or token | `<YOUR_TOKEN>` |

### Behavior Options

| Variable | Default | Description |
|----------|---------|-------------|
| `DRY_RUN` | `true` | Test mode (no deletion) |
| `KEEP_UNTAGGED` | `true` | Keep artifacts without tags |
| `MIN_AGE_DAYS` | `0` | Minimum age for deletion (days) |
| `MAX_DELETE_PER_RUN` | `0` | Max deletions per run (0 = unlimited) |
| `MAX_RUNTIME_MINUTES` | `60` | Maximum execution time |
| `REPORT_FILE` | `/tmp/harbor-retention-report.txt` | Output report file |

### Global Exclusions

| Variable | Default | Description |
|----------|---------|-------------|
| `GLOBAL_EXCLUDE_TAGS` | `latest,stable,prod,main` | Tags that are never deleted |

> 💡 **Tip:** Leave empty to disable: `GLOBAL_EXCLUDE_TAGS=`

## 📏 Rules Syntax

Rules are defined via `RULE_N_*` variables, where `N` is the rule number (0, 1, 2...).

### Required Rule Parameters

| Variable | Description | Example |
|----------|-------------|---------|
| `RULE_N_PATTERN` | Regex pattern for tags | `^[0-9]+\.[0-9]+\.[0-9]+$` |
| `RULE_N_KEEP` | Number of versions to keep | `10` |

### Optional Rule Parameters

| Variable | Default | Description |
|----------|---------|-------------|
| `RULE_N_PROJECT` | `*` (any) | Project filter (glob) |
| `RULE_N_REPOSITORY` | `*` (any) | Repository filter (glob) |
| `RULE_N_PRIORITY` | `0` | Rule priority (higher = applied earlier) |
| `RULE_N_EXCLUDE` | `false` | If `true` — tags are excluded from deletion |
| `RULE_N_DESCRIPTION` | — | Description for logs |

## 🔑 Regex Syntax

The utility uses Go's standard `regexp` library (RE2 syntax). **Important:** not all shortcuts work!

| Need | ❌ Wrong | ✅ Correct |
|------|----------|------------|
| Digit | `\d` | `[0-9]` |
| Word character | `\w` | `[a-zA-Z0-9_]` |
| Literal dot | `.` | `\\.` or `[.]` |
| Any char except dot | `[^.]` | `[^.]` |
| 2-4 repetitions | `\{2,4\}` | `{2,4}` |

### Working Pattern Examples

| Scenario | Regex | Tag Examples |
|----------|-------|--------------|
| Semver (release) | `^[0-9]+\.[0-9]+\.[0-9]+$` | `1.2.3`, `2026.01.15` |
| Semver + suffix | `^[0-9]+\.[0-9]+\.[0-9]+-` | `1.2.3-rc`, `2026.01.15-dev.1` |
| 4-number version | `^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$` | `4.7.9.1`, `6.0.14.10` |
| With `v` prefix | `^v[0-9]+\.[0-9]+\.[0-9]+` | `v1.0.50`, `v2.1.11-rc` |
| Branch + task | `^feature/[A-Z]+-[0-9]+$` | `feature/ABC-123` |
| Commit hash | `^sha256:[a-f0-9]{64}$` | `sha256:a1b2c3...` |
| Catch-all (trap) | `.*` | `any-tag`, `junk` |

> ⚠️ **Important:** In `.env` files **do NOT use quotes** around regexes:
> ```bash
> # ❌ BAD:
> RULE_0_PATTERN='^[0-9]+\.[0-9]+\.[0-9]+$'
> 
> # ✅ GOOD:
> RULE_0_PATTERN=^[0-9]+\.[0-9]+\.[0-9]+$
> ```

## 🧪 Configuration Examples

### Scenario 1: Standard Scheme

```bash
# Release tags (3 numbers)
RULE_0_PATTERN=^[0-9]+\.[0-9]+\.[0-9]+$
RULE_0_KEEP=10
RULE_0_PROJECT=myproject
RULE_0_REPOSITORY=*
RULE_0_PRIORITY=100

# Pre-release tags (3 numbers + suffix)
RULE_1_PATTERN=^[0-9]+\.[0-9]+\.[0-9]+-
RULE_1_KEEP=5
RULE_1_PROJECT=myproject
RULE_1_REPOSITORY=*
RULE_1_PRIORITY=90

# Release tags (4 numbers)
RULE_2_PATTERN=^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$
RULE_2_KEEP=10
RULE_2_PROJECT=myproject
RULE_2_REPOSITORY=*
RULE_2_PRIORITY=80

# Pre-release tags (4 numbers + suffix)
RULE_3_PATTERN=^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+-
RULE_3_KEEP=5
RULE_3_PROJECT=myproject
RULE_3_REPOSITORY=*
RULE_3_PRIORITY=70

# Protect critical tags
RULE_98_PATTERN=^(latest|stable|prod|main|dev|master)$
RULE_98_KEEP=0
RULE_98_EXCLUDE=true
RULE_98_PRIORITY=200

# Cleanup "junk" (everything else)
RULE_99_PATTERN=.*
RULE_99_KEEP=1
RULE_99_PRIORITY=10
```

### Scenario 2: Aggressive Dev Environment Cleanup

```bash
# Only for dev repositories
RULE_0_PATTERN=.*
RULE_0_KEEP=3
RULE_0_PROJECT=myproject
RULE_0_REPOSITORY=*-dev
RULE_0_PRIORITY=50
RULE_0_DESCRIPTION=Aggressive cleanup for dev repos
```

### Scenario 3: Production Images Protection

```bash
# Production repositories — keep 30 versions
RULE_0_PATTERN=^[0-9]+\.[0-9]+\.[0-9]+$
RULE_0_KEEP=30
RULE_0_PROJECT=myproject
RULE_0_REPOSITORY=*-prod
RULE_0_PRIORITY=150

# Other repositories — standard policy
RULE_1_PATTERN=^[0-9]+\.[0-9]+\.[0-9]+$
RULE_1_KEEP=10
RULE_1_PROJECT=myproject
RULE_1_REPOSITORY=*
RULE_1_PRIORITY=100
```

## 🔍 Debugging and Diagnostics

### 1. Enable Debug Logs

```bash
LOG_LEVEL=debug DRY_RUN=true ./harbor-retention
```

Look for in logs:

```log
# Tag matching against rule:
{"rule_id":"rule-1","pattern":"^[0-9]+\\.[0-9]+\\.[0-9]+-","tag":"2026.1.15-rc.1","matches":true}

# Rule application:
{"rule_id":"rule-1","tag":"2026.1.15-rc.1","action":"keep","reason":"within keep count"}

# Deletion candidate:
{"rule_id":"rule-1","tag":"2026.1.10-rc.1","action":"would_delete","dry_run":true}
```

### 2. Test Pattern Matching Manually

Build the test utility:

```bash
go build -o test-pattern cmd/test-pattern/main.go
```

Run:

```bash
./test-pattern '^[0-9]+\.[0-9]+\.[0-9]+-' 2026.1.15-rc.1 2.1.11 v1.0.0
```

Output:

```
Pattern: ^[0-9]+\.[0-9]+\.[0-9]+-
Results:
  ✅ YES 2026.1.15-rc.1
  ✅ YES 2.1.11-rc
  ❌ NO  v1.0.0
```

### 3. Check Report Contents

```bash
cat /tmp/harbor-retention-report.txt | head -20
```

Example output:

```log
[rule-1] would_delete: myproject/my-service:2025.12.2-rc.33 (pushed: 2026-01-15T10:23:45Z)
[rule-0] would_delete: myproject/my-ui:2026.01.13 (pushed: 2026-01-28T07:12:00Z)
```

## 🚨 Troubleshooting

### Issue: No artifacts are being deleted

**Check:**
1. `DRY_RUN=true` — must be `false` for actual deletion
2. `MIN_AGE_DAYS` — ensure artifacts are older than this value
3. Rules are properly configured — check with `LOG_LEVEL=debug`

### Issue: Wrong tags are being deleted

**Check:**
1. Regex patterns are correct — use test-pattern utility
2. Priority order — higher priority rules execute first
3. Project/repository filters match your artifacts

### Issue: Cannot connect to Harbor

**Check:**
1. `HARBOR_URL` is correct and accessible from container
2. Robot account has valid token and hasn't expired
3. Robot account has Pull and Delete permissions

### Issue: Job completes but nothing happens

**Check:**
1. Check logs: `kubectl logs job/<job-name>`
2. Ensure `REPORT_FILE` is writable (not read-only filesystem)
3. Verify projects exist in Harbor

---

For more help, create an Issue on GitHub.
