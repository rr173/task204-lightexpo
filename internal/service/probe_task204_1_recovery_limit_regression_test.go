package service

import (
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/plan"
	"task204-lightexpo/internal/sample"
	"task204-lightexpo/internal/store"
)

func TestResumeCursorExactLimitEntersOverLimit(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	art, err := app.Plan.RegisterArtwork("边界藏品", "BUG1-ART", "纸本", "纸", 1000)
	if err != nil {
		t.Fatal(err)
	}
	coupon, err := app.Plan.AddCoupon(art.ID, "试片", "右上", 0)
	if err != nil {
		t.Fatal(err)
	}
	src, err := app.CreateLightSource("边界光源", "LED", 4000, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ActivateLightSource(src.ID); err != nil {
		t.Fatal(err)
	}
	tr, err := app.Plan.CreateTrial(art.ID, "边界恢复", []plan.PhaseInput{{Name: "阶段一", TargetDose: 500}})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Control.Start(tr.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Sample.SubmitBatch(tr.ID, "BUG1-PENDING", src.ID, []sample.SampleInput{{
		CouponID: coupon.ID, Lux: 1000, DurationHours: 1, SpectralWeight: 1,
		MeasuredAt: time.Now().UTC().Add(-time.Hour),
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ResumeCursor(tr.ID); err != nil {
		t.Fatal(err)
	}
	got, err := app.Plan.GetTrial(tr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != model.TrialOverLimit {
		t.Fatalf("exact-limit recovery status = %q, want %q", got.Status, model.TrialOverLimit)
	}
}
