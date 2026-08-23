// Package httpapi 提供 HTTP 层：路由、handler、中间件与错误映射。
package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/service"
)

// Server 是 HTTP 服务。
type Server struct {
	app *service.App
	mux *http.ServeMux
}

// New 构造 HTTP 服务并注册全部路由。
func New(app *service.App) *Server {
	s := &Server{app: app, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler 返回 HTTP handler（已包日志与恢复中间件）。
func (s *Server) Handler() http.Handler {
	return s.recoverMW(s.logMW(s.mux))
}

// routes 注册全部路由（前缀 /api）。
func (s *Server) routes() {
	// 藏品与试片
	s.mux.HandleFunc("POST /api/artworks", s.createArtwork)
	s.mux.HandleFunc("GET /api/artworks", s.listArtworks)
	s.mux.HandleFunc("GET /api/artworks/{id}", s.getArtwork)
	s.mux.HandleFunc("POST /api/artworks/{id}/coupons", s.addCoupon)
	s.mux.HandleFunc("GET /api/artworks/{id}/coupons", s.listCoupons)

	// 光源
	s.mux.HandleFunc("POST /api/light-sources", s.createLightSource)
	s.mux.HandleFunc("GET /api/light-sources", s.listLightSources)
	s.mux.HandleFunc("POST /api/light-sources/{id}/activate", s.activateLightSource)
	s.mux.HandleFunc("POST /api/light-sources/{id}/disable", s.disableLightSource)

	// 试验与阶段
	s.mux.HandleFunc("POST /api/trials", s.createTrial)
	s.mux.HandleFunc("GET /api/trials", s.listTrials)
	s.mux.HandleFunc("GET /api/trials/{id}", s.getTrial)
	s.mux.HandleFunc("GET /api/trials/{id}/phases", s.getTrialPhases)
	s.mux.HandleFunc("POST /api/trials/{id}/start", s.startTrial)
	s.mux.HandleFunc("POST /api/trials/{id}/pause", s.pauseTrial)
	s.mux.HandleFunc("POST /api/trials/{id}/resume", s.resumeTrial)
	s.mux.HandleFunc("POST /api/trials/{id}/terminate", s.terminateTrial)
	s.mux.HandleFunc("POST /api/trials/{id}/seal", s.sealTrial)

	// 采样
	s.mux.HandleFunc("POST /api/trials/{id}/sample-batches", s.submitSampleBatch)
	s.mux.HandleFunc("GET /api/trials/{id}/sample-batches", s.listSampleBatches)
	s.mux.HandleFunc("GET /api/sample-batches/{id}", s.getSampleBatch)
	s.mux.HandleFunc("GET /api/sample-batches/{id}/points", s.getSamplePoints)

	// 剂量
	s.mux.HandleFunc("GET /api/trials/{id}/dose", s.getDose)
	s.mux.HandleFunc("GET /api/trials/{id}/dose/ledger", s.getDoseLedger)

	// 暂停与超限复核
	s.mux.HandleFunc("GET /api/trials/{id}/pause-events", s.listPauseEvents)
	s.mux.HandleFunc("POST /api/trials/{id}/overlimit-reviews", s.reviewOverLimit)
	s.mux.HandleFunc("GET /api/trials/{id}/overlimit-reviews", s.listReviews)

	// 报告
	s.mux.HandleFunc("POST /api/trials/{id}/reports", s.generateReport)
	s.mux.HandleFunc("GET /api/trials/{id}/reports", s.listReports)
	s.mux.HandleFunc("GET /api/reports/{id}", s.getReport)
	s.mux.HandleFunc("POST /api/reports/{id}/submit", s.submitReport)
	s.mux.HandleFunc("POST /api/reports/{id}/publish", s.publishReport)
	s.mux.HandleFunc("POST /api/reports/{id}/supersede", s.supersedeReport)

	// 自检
	s.mux.HandleFunc("GET /api/health", s.health)
	s.mux.HandleFunc("GET /api/stats", s.stats)
}

// pathID 解析路径参数 id 为 int64。
func pathID(r *http.Request) (int64, error) {
	v := r.PathValue("id")
	if v == "" {
		return 0, model.ErrBadRequest
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return 0, model.ErrBadRequest
	}
	return n, nil
}

// decodeJSON 解析请求体到 v。
func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return model.ErrBadRequest
	}
	return nil
}

// writeJSON 输出 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeErr 将领域错误映射为 HTTP 状态码。
func writeErr(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	var badReq *badRequestError
	switch {
	case errors.As(err, &badReq):
		status = http.StatusBadRequest
	case errors.Is(err, model.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, model.ErrBadRequest),
		errors.Is(err, model.ErrNegativeLux),
		errors.Is(err, model.ErrFutureTime),
		errors.Is(err, model.ErrUnknownCoupon),
		errors.Is(err, model.ErrSourceInactive):
		status = http.StatusBadRequest
	case errors.Is(err, model.ErrDuplicate):
		status = http.StatusConflict
	case errors.Is(err, model.ErrForbidden),
		errors.Is(err, model.ErrTrialNotRunning),
		errors.Is(err, model.ErrTrialSealed),
		errors.Is(err, model.ErrOverLimit),
		errors.Is(err, model.ErrConflict):
		status = http.StatusForbidden
	}
	msg := err.Error()
	if status == http.StatusInternalServerError {
		msg = "internal error"
		log.Printf("http error: %v", err)
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

// logMW 记录请求日志。
func (s *Server) logMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

// recoverMW 捕获 panic，防止单请求崩溃拖垮服务。
func (s *Server) recoverMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic recovered: %v", rec)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// health 自检：返回服务与数据库状态。
func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "task204-lightexpo",
		"time":    time.Now().UTC(),
	})
}

// stats 汇总统计。
func (s *Server) stats(w http.ResponseWriter, _ *http.Request) {
	artworks, err := s.app.Plan.ListArtworks()
	if err != nil {
		writeErr(w, err)
		return
	}
	trials, err := s.app.Plan.ListTrials()
	if err != nil {
		writeErr(w, err)
		return
	}
	lights, err := s.app.LightSources()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"artworks": len(artworks),
		"trials":   len(trials),
		"lights":   len(lights),
	})
}

// isPathPrefix 判断路径是否以指定前缀开始。
func isPathPrefix(path, prefix string) bool {
	return strings.HasPrefix(path, prefix)
}
