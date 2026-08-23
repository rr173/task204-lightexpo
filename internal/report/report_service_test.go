package report

import (
	"strings"
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

func TestReportLifecycleAndSealedImmutability(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	artworks := store.NewArtworkStore(st.DB())
	artID, err := artworks.Create(&model.Artwork{
		Name: "报告测试藏品", AccessionNo: "REPORT-1", AnnualDoseLimit: 1000,
		Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	trialID, err := trials.Create(&model.Trial{
		ArtworkID: artID, Name: "报告测试", Status: model.TrialCompleted,
		CurrentPhase: 1, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	doses := store.NewDoseStore(st.DB())
	if err := doses.UpsertCursor(&model.DoseCursor{TrialID: trialID, AccumulatedDose: 240}); err != nil {
		t.Fatal(err)
	}
	s := New(store.NewReportStore(st.DB()), trials, doses, store.NewPauseStore(st.DB()))
	rep, err := s.Generate(trialID, "初版报告")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rep.ContentJSON, "240") {
		t.Fatalf("report snapshot misses accumulated dose: %s", rep.ContentJSON)
	}
	if _, err := s.Submit(rep.ID); err != nil {
		t.Fatal(err)
	}
	published, err := s.Publish(rep.ID)
	if err != nil || published.Status != model.ReportPublished {
		t.Fatalf("publish failed: %+v, %v", published, err)
	}
	if err := trials.SetStatus(trialID, model.TrialSealed, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Generate(trialID, "不应覆盖"); err != model.ErrTrialSealed {
		t.Fatalf("sealed trial should reject a new report, got %v", err)
	}
}
