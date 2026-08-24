package sample

import (
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

func TestZeroSpectralWeightUsesSourceDefault(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	arts := store.NewArtworkStore(st.DB())
	artID, err := arts.Create(&model.Artwork{Name: "权重藏品", AccessionNo: "BUG5-ART", AnnualDoseLimit: 1000, Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	couponID, err := arts.InsertCoupon(&model.Coupon{ArtworkID: artID, Name: "试片", ExposureLimit: 1000, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	trialID, err := trials.Create(&model.Trial{ArtworkID: artID, Name: "权重试验", Status: model.TrialRunning, CurrentPhase: 1, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	lights := store.NewLightSourceStore(st.DB())
	sourceID, err := lights.Create(&model.LightSource{Name: "默认权重光源", SourceType: "LED", DefaultWeight: 1.5, Status: model.LightSourceActive, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	s := New(store.NewSampleStore(st.DB()), arts, trials, lights)
	b, err := s.SubmitBatch(trialID, "BUG5-BATCH", sourceID, []SampleInput{{CouponID: couponID, Lux: 10, DurationHours: 1, SpectralWeight: 0, MeasuredAt: time.Now().UTC().Add(-time.Hour)}})
	if err != nil {
		t.Fatal(err)
	}
	points, err := s.PointsByBatch(b.ID)
	if err != nil || len(points) != 1 {
		t.Fatalf("points=%d err=%v", len(points), err)
	}
	if points[0].SpectralWeight != 1.5 {
		t.Fatalf("stored weight = %.1f, want 1.5", points[0].SpectralWeight)
	}
}
