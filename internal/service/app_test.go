package service

import (
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/plan"
	"task204-lightexpo/internal/sample"
	"task204-lightexpo/internal/store"
)

func TestResumeCursorRechecksOverLimit(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	art, err := app.Plan.RegisterArtwork("恢复测试藏品", "RESUME-1", "纸本", "纸", 1000)
	if err != nil {
		t.Fatal(err)
	}
	coupon, err := app.Plan.AddCoupon(art.ID, "试片", "右上", 0)
	if err != nil {
		t.Fatal(err)
	}
	src, err := app.CreateLightSource("恢复光源", "LED", 4000, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ActivateLightSource(src.ID); err != nil {
		t.Fatal(err)
	}
	tr, err := app.Plan.CreateTrial(art.ID, "恢复试验", []plan.PhaseInput{{Name: "阶段一", TargetDose: 500}})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Control.Start(tr.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Sample.SubmitBatch(tr.ID, "PENDING-1", src.ID, []sample.SampleInput{{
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
		t.Fatalf("recovered over-limit trial status = %q, want %q", got.Status, model.TrialOverLimit)
	}
}

// TestSubmitAtExactLimitTriggersOverLimit 锁定边界语义：实时上报路径上
// 累计剂量刚好等于藏品允许上限时，必须进入超限复核，而不是保持 running。
// 与重启恢复路径（TestResumeCursorRechecksOverLimit）保持一致。
func TestSubmitAtExactLimitTriggersOverLimit(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	art, err := app.Plan.RegisterArtwork("边界测试藏品", "EXACT-1", "纸本", "纸", 1000)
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
	tr, err := app.Plan.CreateTrial(art.ID, "边界试验", []plan.PhaseInput{{Name: "阶段一", TargetDose: 2000}})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Control.Start(tr.ID); err != nil {
		t.Fatal(err)
	}
	// 1000 lx * 1 h * 1.0 = 1000 lx·h，恰好等于年度允许上限。
	_, _, over, err := app.SubmitSampleAndIntegrate(tr.ID, "EXACT-B1", src.ID, []sample.SampleInput{{
		CouponID: coupon.ID, Lux: 1000, DurationHours: 1, SpectralWeight: 1,
		MeasuredAt: time.Now().UTC().Add(-time.Hour),
	}})
	if err != nil {
		t.Fatalf("submit at exact limit: %v", err)
	}
	if !over {
		t.Fatal("dose == limit must be reported as over-limit")
	}
	got, err := app.Plan.GetTrial(tr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != model.TrialOverLimit {
		t.Fatalf("dose == limit trial status = %q, want %q", got.Status, model.TrialOverLimit)
	}
}

// TestSubmitBelowLimitStaysRunning 确保修复未改变低于上限时的正常行为：
// 累计剂量严格小于允许上限时，试验保持 running，overLimit 为 false。
func TestSubmitBelowLimitStaysRunning(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	art, err := app.Plan.RegisterArtwork("低于上限测试藏品", "BELOW-1", "纸本", "纸", 1000)
	if err != nil {
		t.Fatal(err)
	}
	coupon, err := app.Plan.AddCoupon(art.ID, "试片", "右上", 0)
	if err != nil {
		t.Fatal(err)
	}
	src, err := app.CreateLightSource("低于上限光源", "LED", 4000, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ActivateLightSource(src.ID); err != nil {
		t.Fatal(err)
	}
	tr, err := app.Plan.CreateTrial(art.ID, "低于上限试验", []plan.PhaseInput{{Name: "阶段一", TargetDose: 2000}})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Control.Start(tr.ID); err != nil {
		t.Fatal(err)
	}
	// 999 lx·h，严格小于 1000 上限。
	_, _, over, err := app.SubmitSampleAndIntegrate(tr.ID, "BELOW-B1", src.ID, []sample.SampleInput{{
		CouponID: coupon.ID, Lux: 999, DurationHours: 1, SpectralWeight: 1,
		MeasuredAt: time.Now().UTC().Add(-time.Hour),
	}})
	if err != nil {
		t.Fatalf("submit below limit: %v", err)
	}
	if over {
		t.Fatal("dose < limit must not be over-limit")
	}
	got, err := app.Plan.GetTrial(tr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != model.TrialRunning {
		t.Fatalf("dose < limit trial status = %q, want %q", got.Status, model.TrialRunning)
	}
}
