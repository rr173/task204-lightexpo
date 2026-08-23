package httpapi

import (
	"net/http"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/sample"
)

// submitSampleBatch 接收采样批并积分。
//
// POST /api/trials/{id}/sample-batches
// Body: {"batch_no":"B001","light_source_id":1,"points":[
//
//	{"coupon_id":1,"lux":150,"duration_hours":2,"spectral_weight":0,"measured_at":"2026-08-23T10:00:00Z"}]}
//
// 返回批次、积分增量与是否触发超限。
func (s *Server) submitSampleBatch(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct {
		BatchNo       string               `json:"batch_no"`
		LightSourceID int64                `json:"light_source_id"`
		Points        []sample.SampleInput `json:"points"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if in.BatchNo == "" || len(in.Points) == 0 {
		writeErr(w, errBadRequestText("batch_no and points required"))
		return
	}
	batch, delta, over, err := s.app.SubmitSampleAndIntegrate(id, in.BatchNo, in.LightSourceID, in.Points)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"batch":      batch,
		"delta_lxh":  delta,
		"over_limit": over,
	})
}

// listSampleBatches 列出某试验的采样批。
func (s *Server) listSampleBatches(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	batches, err := s.app.Sample.BatchesByTrial(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sample_batches": batches})
}

// getSampleBatch 读取采样批。
func (s *Server) getSampleBatch(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	b, err := s.app.Sample.GetBatch(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

// getSamplePoints 读取采样批内采样点。
func (s *Server) getSamplePoints(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	points, err := s.app.Sample.PointsByBatch(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"points": points})
}

// getDose 查询试验的累计剂量与游标。
func (s *Server) getDose(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	cursor, err := s.app.Dose.GetCursor(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	tr, err := s.app.Plan.GetTrial(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	art, err := s.app.Plan.Artwork(tr.ArtworkID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"trial_id":             id,
		"accumulated_dose_lxh": cursor.AccumulatedDose,
		"allow_limit_lxh":      art.AnnualDoseLimit,
		"phase":                tr.CurrentPhase,
		"last_integrated_at":   cursor.LastIntegratedAt,
	})
}

// getDoseLedger 查询试验的积分明细。
func (s *Server) getDoseLedger(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	ledger, err := s.app.Dose.Ledger(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ledger": ledger})
}

// listPauseEvents 列出试验的暂停事件。
func (s *Server) listPauseEvents(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	events, err := s.app.Control.Pauses(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pause_events": events})
}

// reviewOverLimit 记录超限复核。
//
// POST /api/trials/{id}/overlimit-reviews
// Body: {"reviewer":"conservator-A","note":"光谱复核确认","action":"terminate"}
func (s *Server) reviewOverLimit(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct {
		Reviewer string `json:"reviewer"`
		Note     string `json:"note"`
		Action   string `json:"action"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	action := in.Action
	if action == model.ReviewActionHold {
		action = model.ReviewActionTerminate
	}
	review, err := s.app.Control.ReviewOverLimit(id, in.Reviewer, in.Note, action)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, review)
}

// listReviews 列出试验的超限复核记录。
func (s *Server) listReviews(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	reviews, err := s.app.Control.Reviews(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reviews": reviews})
}

// generateReport 生成试验报告草稿。
//
// POST /api/trials/{id}/reports
// Body: {"summary":"阶段二换源后的完整剂量报告"}
func (s *Server) generateReport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct {
		Summary string `json:"summary"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	rep, err := s.app.Report.Generate(id, in.Summary)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rep)
}

// listReports 列出某试验的报告。
func (s *Server) listReports(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	reports, err := s.app.Report.ListByTrial(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": reports})
}

// getReport 读取报告。
func (s *Server) getReport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	rep, err := s.app.Report.Get(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

// submitReport 提交复核：draft → pending_review。
func (s *Server) submitReport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	rep, err := s.app.Report.Submit(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

// publishReport 发布报告：pending_review → published。
func (s *Server) publishReport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	rep, err := s.app.Report.Publish(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

// supersedeReport 以新版本替代旧版本：old published → superseded。
//
// POST /api/reports/{id}/supersede
// Body: {"new_report_id": 2}
func (s *Server) supersedeReport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct {
		NewReportID int64 `json:"new_report_id"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	rep, err := s.app.Report.Supersede(id, in.NewReportID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
