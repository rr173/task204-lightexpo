package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/plan"
	"task204-lightexpo/internal/sample"
	"task204-lightexpo/internal/service"
	"task204-lightexpo/internal/store"
)

func TestHoldReviewCannotTerminateOverLimit(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app, err := service.New(st)
	if err != nil {
		t.Fatal(err)
	}
	art, err := app.Plan.RegisterArtwork("复核藏品", "BUG2-ART", "纸本", "纸", 100)
	if err != nil {
		t.Fatal(err)
	}
	coupon, err := app.Plan.AddCoupon(art.ID, "试片", "左上", 0)
	if err != nil {
		t.Fatal(err)
	}
	src, err := app.CreateLightSource("复核光源", "LED", 4000, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ActivateLightSource(src.ID); err != nil {
		t.Fatal(err)
	}
	tr, err := app.Plan.CreateTrial(art.ID, "复核试验", []plan.PhaseInput{{Name: "阶段一", TargetDose: 50}})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Control.Start(tr.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, over, err := app.SubmitSampleAndIntegrate(tr.ID, "BUG2-BATCH", src.ID, []sample.SampleInput{{
		CouponID: coupon.ID, Lux: 100, DurationHours: 1, SpectralWeight: 1,
		MeasuredAt: time.Now().UTC().Add(-time.Hour),
	}}); err != nil || !over {
		t.Fatalf("expected over-limit sample, over=%v err=%v", over, err)
	}
	h := New(app).Handler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/trials/"+strconv.FormatInt(tr.ID, 10)+"/overlimit-reviews", strings.NewReader(`{"reviewer":"r1","note":"继续观察","action":"hold"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("review status = %d body=%s", rec.Code, rec.Body.String())
	}
	reviews, err := app.Control.Reviews(tr.ID)
	if err != nil || len(reviews) != 1 || reviews[0].Action != model.ReviewActionHold {
		t.Fatalf("hold review was not preserved: %+v err=%v", reviews, err)
	}
	if err := app.Control.Terminate(tr.ID); err != model.ErrForbidden {
		t.Fatalf("hold review must not authorize termination, got %v", err)
	}
}
