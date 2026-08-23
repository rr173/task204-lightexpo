package report

import (
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

func TestDraftReportCannotPublishDirectly(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	arts := store.NewArtworkStore(st.DB())
	artID, err := arts.Create(&model.Artwork{Name: "发布藏品", AccessionNo: "BUG10-ART", AnnualDoseLimit: 100, Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	trialID, err := trials.Create(&model.Trial{ArtworkID: artID, Name: "发布试验", Status: model.TrialCompleted, CurrentPhase: 1, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.NewDoseStore(st.DB()).UpsertCursor(&model.DoseCursor{TrialID: trialID, AccumulatedDose: 10}); err != nil {
		t.Fatal(err)
	}
	s := New(store.NewReportStore(st.DB()), trials, store.NewDoseStore(st.DB()), store.NewPauseStore(st.DB()))
	rep, err := s.Generate(trialID, "草稿")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Status != model.ReportDraft {
		t.Fatalf("new report status=%q", rep.Status)
	}
	if _, err := s.Publish(rep.ID); err != model.ErrForbidden {
		t.Fatalf("draft publish error = %v, want %v", err, model.ErrForbidden)
	}
}
