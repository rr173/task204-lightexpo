package report

import (
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

func TestSupersedeMissingReportReturnsNotFound(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	arts := store.NewArtworkStore(st.DB())
	artID, err := arts.Create(&model.Artwork{Name: "报告藏品", AccessionNo: "BUG7-ART", AnnualDoseLimit: 100, Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	trialID, err := trials.Create(&model.Trial{ArtworkID: artID, Name: "报告试验", Status: model.TrialCompleted, CurrentPhase: 1, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.NewDoseStore(st.DB()).UpsertCursor(&model.DoseCursor{TrialID: trialID, AccumulatedDose: 10}); err != nil {
		t.Fatal(err)
	}
	s := New(store.NewReportStore(st.DB()), trials, store.NewDoseStore(st.DB()), store.NewPauseStore(st.DB()))
	old, err := s.Generate(trialID, "报告")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Submit(old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Supersede(old.ID, 9999); err != model.ErrNotFound {
		t.Fatalf("missing replacement report error = %v, want %v", err, model.ErrNotFound)
	}
}
