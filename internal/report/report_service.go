// Package report 生成并管理试验报告：草稿 → 待复核 → 已发布 → 替代。
package report

import (
	"encoding/json"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

// Service 是报告服务。
type Service struct {
	reports *store.ReportStore
	trials  *store.TrialStore
	doses   *store.DoseStore
	pauses  *store.PauseStore
}

// New 构造报告服务。
func New(reports *store.ReportStore, trials *store.TrialStore,
	doses *store.DoseStore, pauses *store.PauseStore) *Service {
	return &Service{reports: reports, trials: trials, doses: doses, pauses: pauses}
}

// Generate 为已完成的试验生成报告草稿（version = 最新版本 + 1）。
// 快照包含累计剂量、阶段信息、暂停事件。封存试验的报告不可覆盖。
func (s *Service) Generate(trialID int64, summary string) (*model.Report, error) {
	tr, err := s.trials.GetByID(trialID)
	if err != nil {
		return nil, err
	}
	if tr.Status != model.TrialCompleted && tr.Status != model.TrialSealed {
		return nil, model.ErrForbidden
	}
	// 封存后不允许再生成新报告版本。
	if tr.Status == model.TrialSealed {
		latest, err := s.reports.LatestVersion(trialID)
		if err != nil {
			return nil, err
		}
		if latest > 0 {
			return nil, model.ErrTrialSealed
		}
	}
	cursor, err := s.doses.GetCursor(trialID)
	if err != nil {
		return nil, err
	}
	pauses, err := s.pauses.ListByTrial(trialID)
	if err != nil {
		return nil, err
	}
	pauseInfo := make([]map[string]any, 0, len(pauses))
	for _, p := range pauses {
		pauseInfo = append(pauseInfo, map[string]any{
			"reason":     p.Reason,
			"paused_at":  p.PausedAt,
			"resumed_at": p.ResumedAt,
		})
	}
	content := map[string]any{
		"trial_id":             trialID,
		"trial_name":           tr.Name,
		"trial_status":         tr.Status,
		"accumulated_dose_lxh": cursor.AccumulatedDose,
		"pause_events":         pauseInfo,
		"generated_at":         time.Now().UTC(),
	}
	contentJSON, err := json.Marshal(content)
	if err != nil {
		return nil, err
	}
	latest, err := s.reports.LatestVersion(trialID)
	if err != nil {
		return nil, err
	}
	rep := &model.Report{
		TrialID:     trialID,
		Version:     latest + 1,
		Status:      model.ReportDraft,
		Summary:     summary,
		ContentJSON: string(contentJSON),
		CreatedAt:   time.Now().UTC(),
	}
	id, err := s.reports.Insert(rep)
	if err != nil {
		return nil, err
	}
	return s.reports.GetByID(id)
}

// Submit 提交复核：draft → pending_review。
func (s *Service) Submit(reportID int64) (*model.Report, error) {
	rep, err := s.reports.GetByID(reportID)
	if err != nil {
		return nil, err
	}
	if rep.Status != model.ReportDraft {
		return nil, model.ErrForbidden
	}
	if err := s.reports.SetStatus(reportID, model.ReportPending, ""); err != nil {
		return nil, err
	}
	return s.reports.GetByID(reportID)
}

// Publish 发布报告：pending_review → published。
// 封存试验允许首次发布，但已发布版本不可覆盖（只能走替代）。
func (s *Service) Publish(reportID int64) (*model.Report, error) {
	rep, err := s.reports.GetByID(reportID)
	if err != nil {
		return nil, err
	}
	if rep.Status != model.ReportPending {
		return nil, model.ErrForbidden
	}
	if err := s.reports.SetStatus(reportID, model.ReportPublished,
		time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return nil, err
	}
	return s.reports.GetByID(reportID)
}

// Supersede 以新报告替代旧报告：旧 published → superseded。
func (s *Service) Supersede(oldReportID, newReportID int64) (*model.Report, error) {
	oldRep, err := s.reports.GetByID(oldReportID)
	if err != nil {
		return nil, err
	}
	if oldRep.Status != model.ReportPublished {
		return nil, model.ErrForbidden
	}
	newRep, err := s.reports.GetByID(newReportID)
	if err != nil {
		return nil, err
	}
	// 版本替代仅限同试验：一个试验的已发布报告不应被另一试验的报告替代。
	if oldRep.TrialID != newRep.TrialID {
		return nil, model.ErrForbidden
	}
	if err := s.reports.SetStatus(oldReportID, model.ReportSuperseded, ""); err != nil {
		return nil, err
	}
	return newRep, nil
}

// Get 读取报告。
func (s *Service) Get(id int64) (*model.Report, error) { return s.reports.GetByID(id) }

// ListByTrial 列出某试验的报告。
func (s *Service) ListByTrial(trialID int64) ([]*model.Report, error) {
	return s.reports.ListByTrial(trialID)
}
