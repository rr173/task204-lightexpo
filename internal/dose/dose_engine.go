// Package dose 实现光照剂量积分引擎：按阶段累加照度×时长×光谱权重，
// 维护可恢复的积分游标，并判断是否越过藏品允许阈值。
package dose

import (
	"fmt"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

// Engine 是剂量积分引擎。
type Engine struct {
	doses  *store.DoseStore
	trials *store.TrialStore
	samp   *store.SampleStore
}

// New 构造积分引擎。
func New(doses *store.DoseStore, trials *store.TrialStore,
	samp *store.SampleStore) *Engine {
	return &Engine{doses: doses, trials: trials, samp: samp}
}

// IntegrateBatch 将某个采样批的剂量累加到试验游标上，并写积分明细。
//
// 幂等语义：积分只对状态为 pending 的批次执行；integrated/anomaly/duplicate
// 批次不重复累加。返回该批次的积分增量（lx·h）。
func (e *Engine) IntegrateBatch(trialID, batchID int64) (float64, error) {
	batch, err := e.samp.GetBatch(batchID)
	if err != nil {
		return 0, err
	}
	if batch.TrialID != trialID {
		return 0, model.ErrBadRequest
	}
	if batch.Status != model.SamplePending {
		// 已积分或异常/重复批次：不做重复累加。
		return 0, nil
	}
	points, err := e.samp.PointsByBatch(batchID)
	if err != nil {
		return 0, err
	}
	tr, err := e.trials.GetByID(trialID)
	if err != nil {
		return 0, err
	}
	phases, err := e.trials.PhasesByTrial(trialID)
	if err != nil {
		return 0, err
	}
	cursor, err := e.doses.GetCursor(trialID)
	if err != nil {
		return 0, err
	}

	var delta float64
	for _, p := range points {
		d := p.Lux * p.DurationHours * p.SpectralWeight
		delta += d
		entry := &model.DoseLedgerEntry{
			TrialID:    trialID,
			BatchID:    batchID,
			CouponID:   p.CouponID,
			DeltaDose:  d,
			PhaseSeq:   tr.CurrentPhase,
			RecordedAt: time.Now().UTC(),
		}
		if err := e.doses.AppendLedger(entry); err != nil {
			return 0, err
		}
	}

	cursor.AccumulatedDose += delta
	cursor.LastBatchID = batchID
	cursor.LastSampleID = latestSampleID(points)
	cursor.LastIntegratedAt = time.Now().UTC()
	if err := e.doses.UpsertCursor(cursor); err != nil {
		return 0, err
	}
	if err := e.samp.SetBatchStatus(batchID, model.SampleIntegrated, ""); err != nil {
		return 0, err
	}

	// 阶段推进：当前阶段的目标剂量已达成且还有后续阶段 → 推进游标。
	if err := e.advancePhaseIfNeeded(tr, phases, cursor.AccumulatedDose); err != nil {
		return 0, err
	}
	return delta, nil
}

// advancePhaseIfNeeded 若累计剂量越过当前阶段目标且存在后续阶段，则推进试验阶段。
func (e *Engine) advancePhaseIfNeeded(tr *model.Trial, phases []*model.TrialPhase, total float64) error {
	if len(phases) == 0 {
		return nil
	}
	var current *model.TrialPhase
	for _, p := range phases {
		if p.Seq == tr.CurrentPhase {
			current = p
			break
		}
	}
	if current == nil || current.TargetDose <= 0 {
		return nil
	}
	if total < current.TargetDose {
		return nil
	}
	if tr.CurrentPhase >= len(phases) {
		return nil
	}
	next := tr.CurrentPhase + 1
	return e.trials.AdvancePhase(tr.ID, next)
}

// IsOverLimit 判断试验累计剂量是否达到或越过给定允许阈值（lx·h）。
// 返回 true 表示超限；达到上限即视为越界——试验只能进入复核流程，
// 不允许继续曝光（control 层强制该约束）。
func (e *Engine) IsOverLimit(trialID int64, allowLimit float64) (bool, error) {
	if allowLimit <= 0 {
		return false, model.ErrBadRequest
	}
	cursor, err := e.doses.GetCursor(trialID)
	if err != nil {
		return false, err
	}
	// 累计剂量达到允许上限（==）即越界：藏品已暴露至年允许上限，
	// 必须进入超限复核，不得继续曝光。仅严格小于上限时才允许正常继续。
	return cursor.AccumulatedDose >= allowLimit, nil
}

// GetCursor 返回试验的积分游标。
func (e *Engine) GetCursor(trialID int64) (*model.DoseCursor, error) {
	return e.doses.GetCursor(trialID)
}

// Ledger 返回试验的积分明细。
func (e *Engine) Ledger(trialID int64) ([]*model.DoseLedgerEntry, error) {
	return e.doses.LedgerByTrial(trialID)
}

func latestSampleID(points []*model.SamplePoint) int64 {
	var max int64
	for _, p := range points {
		if p.ID > max {
			max = p.ID
		}
	}
	return max
}

// String 便于调试。
func (e *Engine) String() string { return fmt.Sprintf("dose.Engine(%p)", e) }
