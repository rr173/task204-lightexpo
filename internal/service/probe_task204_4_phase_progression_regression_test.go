package service

import (
	"testing"
	"time"

	"task204-lightexpo/internal/plan"
	"task204-lightexpo/internal/sample"
	"task204-lightexpo/internal/store"
)

func TestDoseAdvancesExactlyOnePhasePerBoundary(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	art, err := app.Plan.RegisterArtwork("阶段藏品", "BUG4-ART", "纸本", "纸", 10000)
	if err != nil {
		t.Fatal(err)
	}
	coupon, err := app.Plan.AddCoupon(art.ID, "试片", "左上", 0)
	if err != nil {
		t.Fatal(err)
	}
	src, err := app.CreateLightSource("阶段光源", "LED", 4000, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ActivateLightSource(src.ID); err != nil {
		t.Fatal(err)
	}
	tr, err := app.Plan.CreateTrial(art.ID, "阶段试验", []plan.PhaseInput{
		{Name: "一", TargetDose: 100}, {Name: "二", TargetDose: 300},
		{Name: "三", TargetDose: 600}, {Name: "四", TargetDose: 1000},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Control.Start(tr.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := app.SubmitSampleAndIntegrate(tr.ID, "BUG4-BATCH", src.ID, []sample.SampleInput{{
		CouponID: coupon.ID, Lux: 150, DurationHours: 1, SpectralWeight: 1,
		MeasuredAt: time.Now().UTC().Add(-time.Hour),
	}}); err != nil {
		t.Fatal(err)
	}
	got, err := app.Plan.GetTrial(tr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CurrentPhase != 2 {
		t.Fatalf("current phase = %d, want 2", got.CurrentPhase)
	}
}
