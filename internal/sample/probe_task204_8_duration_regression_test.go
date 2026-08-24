package sample

import (
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

func TestNonPositiveDurationIsRejected(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	arts := store.NewArtworkStore(st.DB())
	artID, err := arts.Create(&model.Artwork{Name: "时长藏品", AccessionNo: "BUG8-ART", AnnualDoseLimit: 1000, Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	couponID, err := arts.InsertCoupon(&model.Coupon{ArtworkID: artID, Name: "试片", ExposureLimit: 1000, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	trialID, err := trials.Create(&model.Trial{ArtworkID: artID, Name: "时长试验", Status: model.TrialRunning, CurrentPhase: 1, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	lights := store.NewLightSourceStore(st.DB())
	sourceID, err := lights.Create(&model.LightSource{Name: "时长光源", SourceType: "LED", DefaultWeight: 1, Status: model.LightSourceActive, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	s := New(store.NewSampleStore(st.DB()), arts, trials, lights)
	_, err = s.SubmitBatch(trialID, "BUG8-BATCH", sourceID, []SampleInput{{CouponID: couponID, Lux: 10, DurationHours: -0.5, SpectralWeight: 1, MeasuredAt: time.Now().UTC().Add(-time.Hour)}})
	if err != model.ErrBadRequest {
		t.Fatalf("negative duration error = %v, want %v", err, model.ErrBadRequest)
	}
}
