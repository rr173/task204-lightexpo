// Package sample 处理采样批的接收、校验与去重。
package sample

import (
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

// Service 提供采样上报与去重能力。
type Service struct {
	samples *store.SampleStore
	artwks  *store.ArtworkStore
	trials  *store.TrialStore
	lights  *store.LightSourceStore
}

// New 构造采样服务。
func New(samples *store.SampleStore, artwks *store.ArtworkStore,
	trials *store.TrialStore, lights *store.LightSourceStore) *Service {
	return &Service{samples: samples, artwks: artwks, trials: trials, lights: lights}
}

// SubmitBatch 接收一个采样批并写入采样点，返回批记录。
//
// 校验顺序：试验存在且非封存 → 光源已生效 → 批次号未重复（去重）→
// 每个采样点（照度非负、时长非负、时间非未来、试片属于藏品）。任一失败：
// 批次标记为 anomaly 并拒绝，不参与积分。
func (s *Service) SubmitBatch(trialID int64, batchNo string, lightSourceID int64,
	points []SampleInput) (*model.SampleBatch, error) {
	tr, err := s.trials.GetByID(trialID)
	if err != nil {
		return nil, err
	}
	if tr.Status == model.TrialSealed {
		return nil, model.ErrTrialSealed
	}
	src, err := s.lights.GetByID(lightSourceID)
	if err != nil {
		return nil, err
	}
	if src.Status != model.LightSourceActive {
		return nil, model.ErrSourceInactive
	}
	// 去重：同 trial 同 batch_no 已存在 → duplicate，不重复累加。
	exists, err := s.samples.BatchExists(trialID, batchNo)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, model.ErrDuplicate
	}

	batch := &model.SampleBatch{
		TrialID:     trialID,
		BatchNo:     batchNo,
		LightSource: lightSourceID,
		ReceivedAt:  time.Now().UTC(),
		Status:      model.SamplePending,
		SampleCount: len(points),
	}
	batchID, err := s.samples.InsertBatch(batch)
	if err != nil {
		return nil, err
	}

	// 逐点校验，失败则整批置 anomaly。
	now := time.Now().UTC()
	for _, p := range points {
		if p.Lux < 0 {
			s.markAnomaly(batchID, "negative lux")
			return nil, model.ErrNegativeLux
		}
		// 曝光时长必须非负：任何负值（哪怕轻微）都会让剂量积分
		// delta = lux × duration × weight 出现负项，污染累计剂量，故整批拒绝。
		if p.DurationHours < 0 {
			s.markAnomaly(batchID, "negative duration")
			return nil, model.ErrBadRequest
		}
		if p.MeasuredAt.After(now.Add(time.Minute)) {
			s.markAnomaly(batchID, "future measured time")
			return nil, model.ErrFutureTime
		}
		coupon, err := s.artwks.GetCoupon(p.CouponID)
		if err != nil {
			s.markAnomaly(batchID, "unknown coupon")
			return nil, model.ErrUnknownCoupon
		}
		if coupon.ArtworkID != tr.ArtworkID {
			s.markAnomaly(batchID, "coupon not on this artwork")
			return nil, model.ErrUnknownCoupon
		}
	}
	pointsOut := make([]*model.SamplePoint, 0, len(points))
	for _, p := range points {
		w := p.SpectralWeight
		if w <= 0 {
			w = src.DefaultWeight
		}
		pointsOut = append(pointsOut, &model.SamplePoint{
			BatchID:        batchID,
			CouponID:       p.CouponID,
			Lux:            p.Lux,
			DurationHours:  p.DurationHours,
			SpectralWeight: w,
			MeasuredAt:     p.MeasuredAt,
		})
	}
	if err := s.samples.InsertPoints(pointsOut); err != nil {
		return nil, err
	}
	batch.SampleCount = len(pointsOut)
	return s.samples.GetBatch(batchID)
}

// markAnomaly 将批次标记为异常并记录原因。
func (s *Service) markAnomaly(batchID int64, reason string) {
	_ = s.samples.SetBatchStatus(batchID, model.SampleAnomaly, reason)
}

// MarkIntegrated 将批次标记为已积分（由积分引擎调用）。
func (s *Service) MarkIntegrated(batchID int64) error {
	return s.samples.SetBatchStatus(batchID, model.SampleIntegrated, "")
}

// GetBatch 读取采样批。
func (s *Service) GetBatch(id int64) (*model.SampleBatch, error) { return s.samples.GetBatch(id) }

// BatchesByTrial 列出某试验的采样批。
func (s *Service) BatchesByTrial(trialID int64) ([]*model.SampleBatch, error) {
	return s.samples.BatchesByTrial(trialID)
}

// PointsByBatch 读取采样批内采样点。
func (s *Service) PointsByBatch(batchID int64) ([]*model.SamplePoint, error) {
	return s.samples.PointsByBatch(batchID)
}

// SampleInput 是采样上报的输入点。
type SampleInput struct {
	CouponID       int64     `json:"coupon_id"`
	Lux            float64   `json:"lux"`
	DurationHours  float64   `json:"duration_hours"`
	SpectralWeight float64   `json:"spectral_weight"`
	MeasuredAt     time.Time `json:"measured_at"`
}
