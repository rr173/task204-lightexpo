package model

import "time"

// Trial 表示一次针对某藏品的分阶段光照暴露试验。
//
// 状态机：
//   planning（计划）→ running（进行中）→ paused（已暂停）→ running（恢复）
//   → over_limit（超限）→ completed（完成）→ sealed（封存）。
//
// over_limit 是终态之前的强制守卫：越过允许阈值后，除记录复核外
// 不接受新的采样写入；复核通过后可人工终止为 completed。
type Trial struct {
	ID           int64     `json:"id"`
	ArtworkID    int64     `json:"artwork_id"`
	Name         string    `json:"name"`
	Status       string    `json:"status"`
	CurrentPhase int       `json:"current_phase"`
	StartedAt    time.Time `json:"started_at,omitempty"`
	CompletedAt  time.Time `json:"completed_at,omitempty"`
	SealedAt     time.Time `json:"sealed_at,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// TrialStatus 常量。
const (
	TrialPlanning  = "planning"
	TrialRunning   = "running"
	TrialPaused    = "paused"
	TrialOverLimit = "over_limit"
	TrialCompleted = "completed"
	TrialSealed    = "sealed"
)

// TrialPhase 表示试验内的一个阶段，如"低照度暴露""高照度验证"。
// TargetDose 为该阶段的剂量目标（lx·h），积分引擎按阶段推进游标。
type TrialPhase struct {
	ID         int64     `json:"id"`
	TrialID    int64     `json:"trial_id"`
	Seq        int       `json:"seq"`
	Name       string    `json:"name"`
	TargetDose float64   `json:"target_dose_lxh"`
	CreatedAt  time.Time `json:"created_at"`
}
