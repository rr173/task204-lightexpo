// Package service 是应用编排层：组合 plan/sample/dose/control/report，
// 提供完整的业务闭环入口（采样上报→积分→超限守卫 等）。
package service

import (
	"time"

	"task204-lightexpo/internal/control"
	"task204-lightexpo/internal/dose"
	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/plan"
	"task204-lightexpo/internal/report"
	"task204-lightexpo/internal/sample"
	"task204-lightexpo/internal/store"
)

// App 是应用入口，持有各业务服务与存储。
type App struct {
	Plan    *plan.Service
	Sample  *sample.Service
	Dose    *dose.Engine
	Control *control.Service
	Report  *report.Service

	store   *store.Store
	trials  *store.TrialStore
	artwks  *store.ArtworkStore
	samples *store.SampleStore
	lights  *store.LightSourceStore
}

// New 组装应用。
func New(st *store.Store) (*App, error) {
	db := st.DB()
	artworks := store.NewArtworkStore(db)
	trials := store.NewTrialStore(db)
	lights := store.NewLightSourceStore(db)
	samples := store.NewSampleStore(db)
	doses := store.NewDoseStore(db)
	pauses := store.NewPauseStore(db)
	limits := store.NewOverLimitStore(db)
	reports := store.NewReportStore(db)

	return &App{
		Plan:    plan.New(artworks, trials),
		Sample:  sample.New(samples, artworks, trials, lights),
		Dose:    dose.New(doses, trials, samples),
		Control: control.New(trials, pauses, limits),
		Report:  report.New(reports, trials, doses, pauses),

		store:   st,
		trials:  trials,
		artwks:  artworks,
		samples: samples,
		lights:  lights,
	}, nil
}

// SubmitSampleAndIntegrate 是采样上报→积分的串行化闭环：
//
//  1. 接收采样批（含去重与逐点校验）；
//  2. 试验处于 running/paused 才允许积分；sealed/over_limit 拒绝写入；
//  3. 积分该批次剂量到游标；
//  4. 若累计剂量达到或越过藏品允许阈值 → 试验自动转 over_limit（只允许复核）。
//
// 返回批次与积分增量。overLimit=true 表示本次上报触发了超限。
func (a *App) SubmitSampleAndIntegrate(trialID int64, batchNo string, lightSourceID int64,
	points []sample.SampleInput) (*model.SampleBatch, float64, bool, error) {
	tr, err := a.trials.GetByID(trialID)
	if err != nil {
		return nil, 0, false, err
	}
	switch tr.Status {
	case model.TrialSealed:
		return nil, 0, false, model.ErrTrialSealed
	case model.TrialOverLimit:
		return nil, 0, false, model.ErrOverLimit
	case model.TrialCompleted:
		return nil, 0, false, model.ErrForbidden
	case model.TrialPlanning:
		return nil, 0, false, model.ErrForbidden
	}

	batch, err := a.Sample.SubmitBatch(trialID, batchNo, lightSourceID, points)
	if err != nil {
		return nil, 0, false, err
	}
	delta, err := a.Dose.IntegrateBatch(trialID, batch.ID)
	if err != nil {
		return nil, 0, false, err
	}
	// 积分后批次状态已更新为 integrated，重新读取返回给调用方。
	batch, err = a.samples.GetBatch(batch.ID)
	if err != nil {
		return nil, 0, false, err
	}

	// 超限守卫：累计剂量达到或越过藏品允许阈值 → 试验转 over_limit。
	art, err := a.artwks.GetByID(tr.ArtworkID)
	if err != nil {
		return nil, 0, false, err
	}
	over, err := a.Dose.IsOverLimit(trialID, art.AnnualDoseLimit)
	if err != nil {
		return nil, 0, false, err
	}
	if over && tr.Status == model.TrialRunning {
		if err := a.Control.OverLimit(trialID); err != nil {
			return nil, 0, false, err
		}
	}
	return batch, delta, over, nil
}

// ResumeCursor 从游标之后恢复积分：重启后调用，把游标之后所有
// pending 批次补积分，返回补积总量。用于 --smoke-test 的重启恢复验证。
func (a *App) ResumeCursor(trialID int64) (float64, error) {
	cursor, err := a.Dose.GetCursor(trialID)
	if err != nil {
		return 0, err
	}
	batches, err := a.samples.BatchesByTrialAfterID(trialID, cursor.LastBatchID)
	if err != nil {
		return 0, err
	}
	var total float64
	for _, b := range batches {
		if b.Status != model.SamplePending {
			continue
		}
		d, err := a.Dose.IntegrateBatch(trialID, b.ID)
		if err != nil {
			return 0, err
		}
		total += d
	}
	tr, err := a.trials.GetByID(trialID)
	if err != nil {
		return 0, err
	}
	art, err := a.artwks.GetByID(tr.ArtworkID)
	if err != nil {
		return 0, err
	}
	over, err := a.Dose.IsOverLimit(trialID, art.AnnualDoseLimit)
	if err != nil {
		return 0, err
	}
	if over && tr.Status == model.TrialRunning {
		if err := a.Control.OverLimit(trialID); err != nil {
			return 0, err
		}
	}
	return total, nil
}

// Now 返回当前 UTC 时间（便于测试注入与日志）。
func Now() time.Time { return time.Now().UTC() }

// LightSources 返回全部光源配置（供自检统计）。
func (a *App) LightSources() ([]*model.LightSource, error) {
	return a.lights.List()
}

// CreateLightSource 登记光源配置（初始草稿状态）。
func (a *App) CreateLightSource(name, sourceType string, colorTempK int, weight float64) (*model.LightSource, error) {
	if name == "" || weight <= 0 {
		return nil, model.ErrBadRequest
	}
	if colorTempK <= 0 {
		colorTempK = 4000
	}
	src := &model.LightSource{
		Name:          name,
		SourceType:    sourceType,
		ColorTempK:    colorTempK,
		DefaultWeight: weight,
		Status:        model.LightSourceDraft,
		CreatedAt:     time.Now().UTC(),
	}
	id, err := a.lights.Create(src)
	if err != nil {
		return nil, err
	}
	return a.lights.GetByID(id)
}

// ActivateLightSource 光源草稿 → 生效。
func (a *App) ActivateLightSource(id int64) (*model.LightSource, error) {
	src, err := a.lights.GetByID(id)
	if err != nil {
		return nil, err
	}
	if src.Status != model.LightSourceDraft {
		return nil, model.ErrForbidden
	}
	if err := a.lights.SetStatus(id, model.LightSourceActive); err != nil {
		return nil, err
	}
	return a.lights.GetByID(id)
}

// DisableLightSource 光源 → 停用。
func (a *App) DisableLightSource(id int64) (*model.LightSource, error) {
	src, err := a.lights.GetByID(id)
	if err != nil {
		return nil, err
	}
	if src.Status == model.LightSourceDisabled {
		return nil, model.ErrForbidden
	}
	if err := a.lights.SetStatus(id, model.LightSourceDisabled); err != nil {
		return nil, err
	}
	return a.lights.GetByID(id)
}

// Coupons 返回某藏品的试片列表。
func (a *App) Coupons(artworkID int64) ([]*model.Coupon, error) {
	return a.artwks.CouponsByArtwork(artworkID)
}
