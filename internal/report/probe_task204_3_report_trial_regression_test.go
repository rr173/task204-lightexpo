package report

import (
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

func TestSupersedeRejectsCrossTrialReport(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	arts := store.NewArtworkStore(st.DB())
	art1, err := arts.Create(&model.Artwork{Name: "A1", AccessionNo: "BUG3-A1", AnnualDoseLimit: 100, Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	art2, err := arts.Create(&model.Artwork{Name: "A2", AccessionNo: "BUG3-A2", AnnualDoseLimit: 100, Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	tr1, err := trials.Create(&model.Trial{ArtworkID: art1, Name: "T1", Status: model.TrialCompleted, CurrentPhase: 1, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	tr2, err := trials.Create(&model.Trial{ArtworkID: art2, Name: "T2", Status: model.TrialCompleted, CurrentPhase: 1, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	doses := store.NewDoseStore(st.DB())
	if err := doses.UpsertCursor(&model.DoseCursor{TrialID: tr1, AccumulatedDose: 10}); err != nil {
		t.Fatal(err)
	}
	if err := doses.UpsertCursor(&model.DoseCursor{TrialID: tr2, AccumulatedDose: 20}); err != nil {
		t.Fatal(err)
	}
	s := New(store.NewReportStore(st.DB()), trials, doses, store.NewPauseStore(st.DB()))
	old, err := s.Generate(tr1, "old")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Submit(old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(old.ID); err != nil {
		t.Fatal(err)
	}
	other, err := s.Generate(tr2, "other")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Supersede(old.ID, other.ID); err != model.ErrForbidden {
		t.Fatalf("cross-trial supersede should be forbidden, got %v", err)
	}
	got, err := s.Get(old.ID)
	if err != nil || got.Status != model.ReportPublished {
		t.Fatalf("old report changed after rejected supersede: %+v err=%v", got, err)
	}
}
