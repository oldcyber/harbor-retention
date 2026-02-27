package harbor

import "time"

// Project represents a Harbor project
type Project struct {
	Name      string `json:"name"`
	ProjectID int    `json:"project_id"`
}

// Repository represents a Harbor repository
type Repository struct {
	Name string `json:"name"`
}

// Artifact represents a Harbor artifact (image)
type Artifact struct {
	Digest   string    `json:"digest"`
	Tags     []Tag     `json:"tags"`
	Type     string    `json:"type"`
	Size     int64     `json:"size"`
	PushTime time.Time `json:"push_time"`
	PullTime time.Time `json:"pull_time"`
}

// Tag represents a tag of an artifact
type Tag struct {
	Name      string    `json:"name"`
	PushTime  time.Time `json:"push_time"`
	PullTime  time.Time `json:"pull_time"`
	Immutable bool      `json:"immutable"`
}
