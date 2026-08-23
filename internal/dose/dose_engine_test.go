package dose

import (
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

func TestIsOverLimit(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	eng := New(store.NewDoseStore(st.DB()), store.NewTrialStore(st.DB()), store.NewSampleStore(st.DB()))

	// 无采样记录：游标为零，0 < 1000 → 未超限
	over, err := eng.IsOverLimit(1, 1000)
	if err != nil {
		t.Fatalf("isOverLimit: %v", err)
	}
	if over {
		t.Fatal("empty cursor must not be over limit")
	}
	// 非法限值
	if _, err := eng.IsOverLimit(1, 0); err != model.ErrBadRequest {
		t.Fatalf("non-positive limit should be rejected, got %v", err)
	}
}

func TestIntegrateBatchIdempotent(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	artworks := store.NewArtworkStore(st.DB())
	trials := store.NewTrialStore(st.DB())
	samples := store.NewSampleStore(st.DB())
	doses := store.NewDoseStore(st.DB())
	eng := New(doses, trials, samples)

	// 先插入藏品满足外键约束
	artID, err := artworks.Create(&model.Artwork{
		Name: "唐卡", AccessionNo: "ACC-1", Category: "纺织品",
		AnnualDoseLimit: 2000, Status: model.ArtworkStatusActive, CreatedAt: timeNow(),
	})
	if err != nil {
		t.Fatal(err)
	}

	// 构造一条 pending 批次与采样点
	_, err = trials.Create(&model.Trial{ArtworkID: artID, Name: "t", Status: model.TrialRunning, CurrentPhase: 1, CreatedAt: timeNow()})
	if err != nil {
		t.Fatal(err)
	}
	batchID, err := samples.InsertBatch(&model.SampleBatch{
		TrialID: 1, BatchNo: "B1", LightSource: 1, Status: model.SamplePending, SampleCount: 1,
		ReceivedAt: timeNow(),
	})
	if err != nil {
		t.Fatal(err)
	}
	point := &model.SamplePoint{BatchID: batchID, CouponID: 1, Lux: 100, DurationHours: 2, SpectralWeight: 1, MeasuredAt: timeNow()}
	if err := samples.InsertPoints([]*model.SamplePoint{point}); err != nil {
		t.Fatal(err)
	}
	delta, err := eng.IntegrateBatch(1, batchID)
	if err != nil {
		t.Fatalf("integrate: %v", err)
	}
	if delta != 200 {
		t.Fatalf("delta = %.1f, want 200", delta)
	}
	// 再次积分同一批次：状态已 integrated，不重复累加。
	delta2, err := eng.IntegrateBatch(1, batchID)
	if err != nil {
		t.Fatalf("reintegrate: %v", err)
	}
	if delta2 != 0 {
		t.Fatalf("re-integrated delta = %.1f, want 0", delta2)
	}
	cursor, err := doses.GetCursor(1)
	if err != nil {
		t.Fatal(err)
	}
	if cursor.AccumulatedDose != 200 {
		t.Fatalf("cursor dose = %.1f, want 200", cursor.AccumulatedDose)
	}
}

func timeNow() time.Time { return time.Now().UTC() }
