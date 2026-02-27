package harbor

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/sirupsen/logrus"
)

// Ping checks if Harbor is reachable
func (c *Client) Ping(ctx context.Context) error {
	c.logger.Debug("Pinging Harbor API")
	return c.do(ctx, "GET", "/api/v2.0/ping", nil, nil, nil)
}

// ListRepositories возвращает список репозиториев БЕЗ префикса проекта
func (c *Client) ListRepositories(ctx context.Context, projectName string, pageSize int) ([]Repository, error) {
	var allRepos []Repository
	page := 1

	for {
		// Временная структура для парсинга ответа API
		var rawRepos []struct {
			Name string `json:"name"` // Полное имя: "project/repo-name"
		}

		query := url.Values{}
		query.Set("page_size", fmt.Sprintf("%d", pageSize))
		query.Set("page", fmt.Sprintf("%d", page))

		path := fmt.Sprintf("/api/v2.0/projects/%s/repositories", url.PathEscape(projectName))
		if err := c.do(ctx, "GET", path, query, nil, &rawRepos); err != nil {
			return nil, fmt.Errorf("failed to list repositories for project %s: %w", projectName, err)
		}

		// Обрезаем префикс проекта из имени
		for _, r := range rawRepos {
			// Надёжный способ: всегда брать часть ПОСЛЕ последнего "/"
			// Примеры:
			//   "project/repo"       → "repo"
			//   "project/proj-repo"  → "proj-repo"
			//   "project/sub/repo"   → "repo"
			parts := strings.Split(r.Name, "/")
			repoName := parts[len(parts)-1]

			// Отладка для диагностики
			c.logger.Debugf("Raw repo name: '%s' → cleaned: '%s'", r.Name, repoName)

			allRepos = append(allRepos, Repository{Name: repoName})
		}

		if len(rawRepos) < pageSize {
			break
		}
		page++
	}

	c.logger.Debugf("Found %d repositories in project %s", len(allRepos), projectName)
	return allRepos, nil
}

// ListArtifacts returns all artifacts in a repository with pagination
func (c *Client) ListArtifacts(ctx context.Context, projectName, repoName string, pageSize int) ([]Artifact, error) {

	c.logger.WithFields(logrus.Fields{
		"project":   projectName,
		"repo":      repoName,
		"has_slash": strings.Contains(repoName, "/"),
	}).Debug("Fetching artifacts")

	var allArtifacts []Artifact
	page := 1

	for {
		var artifacts []Artifact
		query := url.Values{}
		query.Set("with_tag", "true")
		query.Set("with_label", "false")
		query.Set("with_scan_overview", "false")
		query.Set("with_immutable_status", "true")
		query.Set("page_size", fmt.Sprintf("%d", pageSize))
		query.Set("page", fmt.Sprintf("%d", page))

		encodedRepoName := url.PathEscape(repoName)
		path := fmt.Sprintf("/api/v2.0/projects/%s/repositories/%s/artifacts",
			url.PathEscape(projectName), encodedRepoName)

		if err := c.do(ctx, "GET", path, query, nil, &artifacts); err != nil {
			return nil, fmt.Errorf("failed to list artifacts for %s/%s: %w", projectName, repoName, err)
		}

		allArtifacts = append(allArtifacts, artifacts...)
		if len(artifacts) < pageSize {
			break // последняя страница
		}
		page++
	}

	c.logger.Debugf("Found %d artifacts in %s/%s", len(allArtifacts), projectName, repoName)
	return allArtifacts, nil
}

// DeleteArtifact deletes an artifact by tag
func (c *Client) DeleteArtifact(ctx context.Context, projectName, repoName, tag string) error {
	c.logger.WithFields(logrus.Fields{
		"project": projectName,
		"repo":    repoName,
		"tag":     tag,
	}).Info("Deleting artifact")

	encodedRepoName := url.PathEscape(repoName)
	path := fmt.Sprintf("/api/v2.0/projects/%s/repositories/%s/artifacts/%s",
		url.PathEscape(projectName), encodedRepoName, url.PathEscape(tag))

	if err := c.do(ctx, "DELETE", path, nil, nil, nil); err != nil {
		return fmt.Errorf("failed to delete artifact %s/%s:%s: %w", projectName, repoName, tag, err)
	}

	return nil
}
