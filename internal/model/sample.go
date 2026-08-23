package model

import "time"

// SampleBatch 表示一次传感器上报的采样批。
//
// 状态机：pending（待接收）→ integrated（已积分）| anomaly（异常）| duplicate（重复）。
// 同 trial 下 batch_no 唯一；重复上报的批次标记为 duplicate 且不参与积分。
type SampleBatch struct {
	ID           int64     `json:"id"`
	TrialID      int64     `json:"trial_id"`
	BatchNo      string    `json:"batch_no"`
	LightSource  int64     `json:"light_source_id"`
	ReceivedAt   time.Time `json:"received_at"`
	Status       string    `json:"status"`
	SampleCount  int       `json:"sample_count"`
	RejectReason string    `json:"reject_reason,omitempty"`
}

// SampleBatchStatus 常量。
const (
	SamplePending    = "pending"
	SampleIntegrated = "integrated"
	SampleAnomaly    = "anomaly"
	SampleDuplicate  = "duplicate"
)

// SamplePoint 表示采样批内单个试片位点的照度采样。
// Lux 为照度（lx），DurationHours 为该采样的暴露时长（h），
// SpectralWeight 为光谱损伤权重（含光源与藏品材料的综合因子）。
type SamplePoint struct {
	ID             int64     `json:"id"`
	BatchID        int64     `json:"batch_id"`
	CouponID       int64     `json:"coupon_id"`
	Lux            float64   `json:"lux"`
	DurationHours  float64   `json:"duration_hours"`
	SpectralWeight float64   `json:"spectral_weight"`
	MeasuredAt     time.Time `json:"measured_at"`
}

// DoseCursor 表示某试验的剂量积分游标。
//
// 持久化恢复的关键：重启后从 LastBatchID/LastSampleID 之后继续积分，
// AccumulatedDose 为已确认累计剂量（lx·h），LastIntegratedAt 为最后积分时刻。
type DoseCursor struct {
	TrialID          int64     `json:"trial_id"`
	LastBatchID      int64     `json:"last_batch_id"`
	LastSampleID     int64     `json:"last_sample_id"`
	AccumulatedDose  float64   `json:"accumulated_dose_lxh"`
	LastIntegratedAt time.Time `json:"last_integrated_at"`
}

// DoseLedgerEntry 表示一次剂量积分明细，用于审计与重放。
type DoseLedgerEntry struct {
	ID         int64     `json:"id"`
	TrialID    int64     `json:"trial_id"`
	BatchID    int64     `json:"batch_id"`
	CouponID   int64     `json:"coupon_id"`
	DeltaDose  float64   `json:"delta_dose_lxh"`
	PhaseSeq   int       `json:"phase_seq"`
	RecordedAt time.Time `json:"recorded_at"`
}
