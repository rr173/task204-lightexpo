package model

import "time"

// Report 表示试验完成后的发布报告。
//
// 状态机：draft（草稿）→ pending_review（待复核）→ published（已发布）
// → superseded（替代）。封存（sealed）后报告不可覆盖；新报告版本替代旧版本。
type Report struct {
	ID          int64     `json:"id"`
	TrialID     int64     `json:"trial_id"`
	Version     int       `json:"version"`
	Status      string    `json:"status"`
	Summary     string    `json:"summary"`
	ContentJSON string    `json:"content_json"`
	CreatedAt   time.Time `json:"created_at"`
	PublishedAt time.Time `json:"published_at,omitempty"`
}

// ReportStatus 常量。
const (
	ReportDraft      = "draft"
	ReportPending    = "pending_review"
	ReportPublished  = "published"
	ReportSuperseded = "superseded"
)
