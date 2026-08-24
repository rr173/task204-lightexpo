package sample

import (
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

func TestSubmitBatchMarksInvalidPointsAsAnomaly(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	artworks := store.NewArtworkStore(st.DB())
	artID, err := artworks.Create(&model.Artwork{
		Name: "采样测试藏品", AccessionNo: "SAMPLE-1", AnnualDoseLimit: 1000,
		Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	couponID, err := artworks.InsertCoupon(&model.Coupon{
		ArtworkID: artID, Name: "试片", ExposureLimit: 1000, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	trialID, err := trials.Create(&model.Trial{
		ArtworkID: artID, Name: "采样测试", Status: model.TrialRunning,
		CurrentPhase: 1, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	lights := store.NewLightSourceStore(st.DB())
	sourceID, err := lights.Create(&model.LightSource{
		Name: "测试光源", SourceType: "LED", DefaultWeight: 1,
		Status: model.LightSourceActive, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	s := New(store.NewSampleStore(st.DB()), artworks, trials, lights)
	_, err = s.SubmitBatch(trialID, "BAD-1", sourceID, []SampleInput{{
		CouponID: couponID, Lux: -1, DurationHours: 1, SpectralWeight: 1,
		MeasuredAt: time.Now().UTC().Add(-time.Hour),
	}})
	if err != model.ErrNegativeLux {
		t.Fatalf("negative lux should be rejected, got %v", err)
	}
	batches, err := s.BatchesByTrial(trialID)
	if err != nil || len(batches) != 1 {
		t.Fatalf("anomalous batch should be retained: len=%d err=%v", len(batches), err)
	}
	if batches[0].Status != model.SampleAnomaly {
		t.Fatalf("invalid batch status = %q, want anomaly", batches[0].Status)
	}
}

// TestSubmitBatchRejectsSlightlyNegativeDuration 守护时长边界：
// 轻微负值（-0.5）此前的阈值 < -1 会漏过校验，污染剂量积分，
// 现应整批拒绝并保留异常状态、不参与积分。
func TestSubmitBatchRejectsSlightlyNegativeDuration(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	artworks := store.NewArtworkStore(st.DB())
	artID, err := artworks.Create(&model.Artwork{
		Name: "时长边界藏品", AccessionNo: "DUR-1", AnnualDoseLimit: 1000,
		Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	couponID, err := artworks.InsertCoupon(&model.Coupon{
		ArtworkID: artID, Name: "试片", ExposureLimit: 1000, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	trialID, err := trials.Create(&model.Trial{
		ArtworkID: artID, Name: "时长边界试验", Status: model.TrialRunning,
		CurrentPhase: 1, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	lights := store.NewLightSourceStore(st.DB())
	sourceID, err := lights.Create(&model.LightSource{
		Name: "测试光源", SourceType: "LED", DefaultWeight: 1,
		Status: model.LightSourceActive, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	s := New(store.NewSampleStore(st.DB()), artworks, trials, lights)
	_, err = s.SubmitBatch(trialID, "NEG-DUR", sourceID, []SampleInput{{
		CouponID: couponID, Lux: 100, DurationHours: -0.5, SpectralWeight: 1,
		MeasuredAt: time.Now().UTC().Add(-time.Hour),
	}})
	if err != model.ErrBadRequest {
		t.Fatalf("slightly negative duration should be rejected with ErrBadRequest, got %v", err)
	}
	batches, err := s.BatchesByTrial(trialID)
	if err != nil || len(batches) != 1 {
		t.Fatalf("anomalous batch should be retained: len=%d err=%v", len(batches), err)
	}
	if batches[0].Status != model.SampleAnomaly {
		t.Fatalf("batch status = %q, want anomaly", batches[0].Status)
	}
	// 异常批不得落点，杜绝被积分引擎消费为负 delta。
	pts, err := s.PointsByBatch(batches[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 0 {
		t.Fatalf("anomalous batch must not persist sample points, got %d", len(pts))
	}
}
