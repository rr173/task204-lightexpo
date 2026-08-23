package control

import (
	"sync"
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

func TestConcurrentPauseCreatesOneEvent(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.DB().SetMaxOpenConns(1)
	arts := store.NewArtworkStore(st.DB())
	artID, err := arts.Create(&model.Artwork{Name: "并发藏品", AccessionNo: "BUG9-ART", AnnualDoseLimit: 1000, Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	trialID, err := trials.Create(&model.Trial{ArtworkID: artID, Name: "并发暂停", Status: model.TrialRunning, CurrentPhase: 1, CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	s := New(trials, store.NewPauseStore(st.DB()), store.NewOverLimitStore(st.DB()))
	start := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if _, err := s.Pause(trialID, "并发换源"); err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()
	events, err := s.Pauses(trialID)
	if err != nil {
		t.Fatal(err)
	}
	if successes != 1 || len(events) != 1 {
		t.Fatalf("pause successes=%d events=%d, want one each", successes, len(events))
	}
}
