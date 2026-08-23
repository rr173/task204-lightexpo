package model

import "time"

// PauseEvent 表示一次试验暂停事件，记录暂停理由与恢复时间。
type PauseEvent struct {
	ID        int64     `json:"id"`
	TrialID   int64     `json:"trial_id"`
	Reason    string    `json:"reason"`
	PausedAt  time.Time `json:"paused_at"`
	ResumedAt time.Time `json:"resumed_at,omitempty"`
}

// OverLimitReview 表示一次超限复核记录。
// 试验进入 over_limit 后，只有通过复核（人工判断）才能继续终止流程。
type OverLimitReview struct {
	ID         int64     `json:"id"`
	TrialID    int64     `json:"trial_id"`
	Reviewer   string    `json:"reviewer"`
	Note       string    `json:"note"`
	Action     string    `json:"action"`
	ReviewedAt time.Time `json:"reviewed_at"`
}

// OverLimitReviewAction 常量。
const (
	ReviewActionHold      = "hold"
	ReviewActionTerminate = "terminate"
)
