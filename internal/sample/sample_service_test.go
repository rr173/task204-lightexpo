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

// TestSubmitBatchZeroWeightFallsBackToDefault 验证上报光谱权重为 0
// （JSON 缺省零值，表示"用光源默认权重"）时，落库的采样点应采用光源的
// DefaultWeight 而非 0，否则该点对剂量积分贡献为 0，导致剂量失真。
func TestSubmitBatchZeroWeightFallsBackToDefault(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	artworks := store.NewArtworkStore(st.DB())
	artID, err := artworks.Create(&model.Artwork{
		Name: "权重回退测试", AccessionNo: "SAMPLE-2", AnnualDoseLimit: 1000,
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
		ArtworkID: artID, Name: "权重回退", Status: model.TrialRunning,
		CurrentPhase: 1, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	// 光源默认权重为 0.7。
	lights := store.NewLightSourceStore(st.DB())
	sourceID, err := lights.Create(&model.LightSource{
		Name: "测试光源", SourceType: "LED", DefaultWeight: 0.7,
		Status: model.LightSourceActive, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	s := New(store.NewSampleStore(st.DB()), artworks, trials, lights)

	batch, err := s.SubmitBatch(trialID, "W0-1", sourceID, []SampleInput{{
		CouponID: couponID, Lux: 100, DurationHours: 2, SpectralWeight: 0,
		MeasuredAt: time.Now().UTC().Add(-time.Hour),
	}})
	if err != nil {
		t.Fatalf("submit zero-weight batch: %v", err)
	}
	points, err := s.PointsByBatch(batch.ID)
	if err != nil || len(points) != 1 {
		t.Fatalf("want 1 point, got %d (err=%v)", len(points), err)
	}
	if points[0].SpectralWeight != 0.7 {
		t.Fatalf("zero weight must fall back to source default, got %v want 0.7",
			points[0].SpectralWeight)
	}

	// 同样，负权重也应回退到默认值。
	batch2, err := s.SubmitBatch(trialID, "W0-2", sourceID, []SampleInput{{
		CouponID: couponID, Lux: 100, DurationHours: 2, SpectralWeight: -1,
		MeasuredAt: time.Now().UTC().Add(-time.Hour),
	}})
	if err != nil {
		t.Fatalf("submit negative-weight batch: %v", err)
	}
	points2, err := s.PointsByBatch(batch2.ID)
	if err != nil || len(points2) != 1 || points2[0].SpectralWeight != 0.7 {
		t.Fatalf("negative weight must fall back to source default, got %v",
			points2[0].SpectralWeight)
	}

	// 正权重应原样保留，不替换为默认值。
	batch3, err := s.SubmitBatch(trialID, "W0-3", sourceID, []SampleInput{{
		CouponID: couponID, Lux: 100, DurationHours: 2, SpectralWeight: 0.5,
		MeasuredAt: time.Now().UTC().Add(-time.Hour),
	}})
	if err != nil {
		t.Fatalf("submit positive-weight batch: %v", err)
	}
	points3, err := s.PointsByBatch(batch3.ID)
	if err != nil || len(points3) != 1 || points3[0].SpectralWeight != 0.5 {
		t.Fatalf("positive weight must be preserved, got %v", points3[0].SpectralWeight)
	}
}
