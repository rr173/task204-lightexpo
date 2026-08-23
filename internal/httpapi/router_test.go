package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"task204-lightexpo/internal/service"
	"task204-lightexpo/internal/store"
)

func TestHandlerHealthAndArtworkWrite(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app, err := service.New(st)
	if err != nil {
		t.Fatal(err)
	}
	h := New(app).Handler()

	health := httptest.NewRecorder()
	h.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if health.Code != http.StatusOK || !strings.Contains(health.Body.String(), `"status":"ok"`) {
		t.Fatalf("health response = %d %s", health.Code, health.Body.String())
	}

	body := strings.NewReader(`{"name":"HTTP测试藏品","accession_no":"HTTP-1","category":"纸本","material":"纸","annual_dose_limit_lxh":1000}`)
	created := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/artworks", body)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(created, req)
	if created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), `"status":"active"`) {
		t.Fatalf("create response = %d %s", created.Code, created.Body.String())
	}
}
