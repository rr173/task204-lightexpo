package sample

import (
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

func TestUnknownCouponReturnsDomainError(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	arts := store.NewArtworkStore(st.DB())
	artID, err := arts.Create(&model.Artwork{Name: "空指针藏品", AccessionNo: "BUG6-ART", AnnualDoseLimit: 1000, Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	trialID, err := trials.Create(&model.Trial{ArtworkID: artID, Name: "空指针试验", Status: model.TrialRunning, CurrentPhase: 1, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	lights := store.NewLightSourceStore(st.DB())
	sourceID, err := lights.Create(&model.LightSource{Name: "空指针光源", SourceType: "LED", DefaultWeight: 1, Status: model.LightSourceActive, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	s := New(store.NewSampleStore(st.DB()), arts, trials, lights)
	_, err = s.SubmitBatch(trialID, "BUG6-BATCH", sourceID, []SampleInput{{CouponID: 9999, Lux: 10, DurationHours: 1, SpectralWeight: 1, MeasuredAt: time.Now().UTC().Add(-time.Hour)}})
	if err != model.ErrUnknownCoupon {
		t.Fatalf("unknown coupon error = %v, want %v", err, model.ErrUnknownCoupon)
	}
}
