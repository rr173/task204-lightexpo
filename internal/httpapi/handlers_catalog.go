package httpapi

import (
	"net/http"
	"time"

	"task204-lightexpo/internal/plan"
)

// createArtwork 登记藏品。
//
// POST /api/artworks
// Body: {"name":"...","accession_no":"...","category":"...","material":"...","annual_dose_limit_lxh":10000}
func (s *Server) createArtwork(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name            string  `json:"name"`
		AccessionNo     string  `json:"accession_no"`
		Category        string  `json:"category"`
		Material        string  `json:"material"`
		AnnualDoseLimit float64 `json:"annual_dose_limit_lxh"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	art, err := s.app.Plan.RegisterArtwork(in.Name, in.AccessionNo, in.Category,
		in.Material, in.AnnualDoseLimit)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, art)
}

// listArtworks 列出全部藏品。
func (s *Server) listArtworks(w http.ResponseWriter, _ *http.Request) {
	arts, err := s.app.Plan.ListArtworks()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"artworks": arts})
}

// getArtwork 读取藏品详情。
func (s *Server) getArtwork(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	art, err := s.app.Plan.Artwork(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, art)
}

// addCoupon 为藏品登记试片。
//
// POST /api/artworks/{id}/coupons
// Body: {"name":"试片A","location":"画面右上","exposure_limit_lxh":0}  // 0 表示继承藏品限值
func (s *Server) addCoupon(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct {
		Name           string  `json:"name"`
		Location       string  `json:"location"`
		ExposureLimit  float64 `json:"exposure_limit_lxh"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	c, err := s.app.Plan.AddCoupon(id, in.Name, in.Location, in.ExposureLimit)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// listCoupons 列出某藏品的试片。
func (s *Server) listCoupons(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	coupons, err := s.app.Coupons(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"coupons": coupons})
}

// createLightSource 登记光源配置（初始 draft）。
//
// POST /api/light-sources
// Body: {"name":"LED-4000K","source_type":"LED","color_temp_k":4000,"default_spectral_weight":1.2}
func (s *Server) createLightSource(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name           string  `json:"name"`
		SourceType     string  `json:"source_type"`
		ColorTempK     int     `json:"color_temp_k"`
		DefaultWeight  float64 `json:"default_spectral_weight"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if in.Name == "" || in.DefaultWeight <= 0 {
		writeErr(w, errBadRequestText("name required and weight must be positive"))
		return
	}
	src, err := s.app.CreateLightSource(in.Name, in.SourceType, in.ColorTempK, in.DefaultWeight)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, src)
}

// listLightSources 列出全部光源。
func (s *Server) listLightSources(w http.ResponseWriter, _ *http.Request) {
	lights, err := s.app.LightSources()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"light_sources": lights})
}

// activateLightSource 光源草稿 → 生效。
func (s *Server) activateLightSource(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	src, err := s.app.ActivateLightSource(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, src)
}

// disableLightSource 光源 → 停用。
func (s *Server) disableLightSource(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	src, err := s.app.DisableLightSource(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, src)
}

// createTrial 创建试验计划。
//
// POST /api/trials
// Body: {"artwork_id":1,"name":"试运行","phases":[{"name":"低照度","target_dose_lxh":500},{"name":"高照度","target_dose_lxh":2000}]}
func (s *Server) createTrial(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ArtworkID int64            `json:"artwork_id"`
		Name      string           `json:"name"`
		Phases    []plan.PhaseInput `json:"phases"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	tr, err := s.app.Plan.CreateTrial(in.ArtworkID, in.Name, in.Phases)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, tr)
}

// listTrials 列出全部试验。
func (s *Server) listTrials(w http.ResponseWriter, _ *http.Request) {
	trials, err := s.app.Plan.ListTrials()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"trials": trials})
}

// getTrial 读取试验详情。
func (s *Server) getTrial(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	tr, err := s.app.Plan.GetTrial(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tr)
}

// getTrialPhases 列出试验的阶段。
func (s *Server) getTrialPhases(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	phases, err := s.app.Plan.Phases(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"phases": phases})
}

// startTrial 启动试验。
func (s *Server) startTrial(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := s.app.Control.Start(id); err != nil {
		writeErr(w, err)
		return
	}
	tr, _ := s.app.Plan.GetTrial(id)
	writeJSON(w, http.StatusOK, tr)
}

// pauseTrial 暂停试验并记录理由。
func (s *Server) pauseTrial(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	ev, err := s.app.Control.Pause(id, in.Reason)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

// resumeTrial 恢复试验。
func (s *Server) resumeTrial(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := s.app.Control.Resume(id); err != nil {
		writeErr(w, err)
		return
	}
	tr, _ := s.app.Plan.GetTrial(id)
	writeJSON(w, http.StatusOK, tr)
}

// terminateTrial 终止试验（超限需先复核）。
func (s *Server) terminateTrial(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := s.app.Control.Terminate(id); err != nil {
		writeErr(w, err)
		return
	}
	tr, _ := s.app.Plan.GetTrial(id)
	writeJSON(w, http.StatusOK, tr)
}

// sealTrial 封存试验。
func (s *Server) sealTrial(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := s.app.Control.Seal(id); err != nil {
		writeErr(w, err)
		return
	}
	tr, _ := s.app.Plan.GetTrial(id)
	writeJSON(w, http.StatusOK, tr)
}

// errBadRequestText 构造带信息的 bad request 错误。
func errBadRequestText(msg string) error {
	return &badRequestError{msg: msg}
}

type badRequestError struct{ msg string }

func (e *badRequestError) Error() string { return e.msg }

// nowStr 当前 UTC 时间戳字符串。
func nowStr() string { return time.Now().UTC().Format(time.RFC3339Nano) }
