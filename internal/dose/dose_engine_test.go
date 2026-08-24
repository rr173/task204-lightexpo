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

// TestAdvancePhaseSingleStep 验证阶段推进每次只前进一个阶段：
// 一个采样批的剂量跨过当前阶段目标后，游标只进入下一阶段，
// 不会跳过中间阶段（回归 bug：CurrentPhase + 2 跳序）。
func TestAdvancePhaseSingleStep(t *testing.T) {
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

	artID, err := artworks.Create(&model.Artwork{
		Name: "唐卡", AccessionNo: "ACC-1", Category: "纺织品",
		AnnualDoseLimit: 2000, Status: model.ArtworkStatusActive, CreatedAt: timeNow(),
	})
	if err != nil {
		t.Fatal(err)
	}
	trID, err := trials.Create(&model.Trial{
		ArtworkID: artID, Name: "t", Status: model.TrialRunning,
		CurrentPhase: 1, CreatedAt: timeNow(),
	})
	if err != nil {
		t.Fatal(err)
	}
	// 三阶段：目标 100 / 200 / 400。
	for i, name := range []string{"低照度", "标准", "高照度"} {
		targets := []float64{100, 200, 400}
		if _, err := trials.InsertPhase(&model.TrialPhase{
			TrialID: trID, Seq: i + 1, Name: name, TargetDose: targets[i], CreatedAt: timeNow(),
		}); err != nil {
			t.Fatal(err)
		}
	}

	// 上报一个跨过阶段一目标且接近阶段二目标的批次（350 > 100，350 < 200？)。
	// 这里直接跨过阶段一，剂量为 350，落在阶段二（目标 200）之上、阶段三（目标 400）之下。
	// 修复前：CurrentPhase 被置为 1+2=3，跳过阶段二（seq=2）。
	// 修复后：只前进到下一阶段 seq=2。
	batchID, err := samples.InsertBatch(&model.SampleBatch{
		TrialID: trID, BatchNo: "B1", LightSource: 1, Status: model.SamplePending,
		SampleCount: 1, ReceivedAt: timeNow(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := samples.InsertPoints([]*model.SamplePoint{{
		BatchID: batchID, CouponID: 1, Lux: 350, DurationHours: 1, SpectralWeight: 1, MeasuredAt: timeNow(),
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.IntegrateBatch(trID, batchID); err != nil {
		t.Fatalf("integrate: %v", err)
	}
	got, err := trials.GetByID(trID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CurrentPhase != 2 {
		t.Fatalf("phase = %d, want 2 (advance one phase only)", got.CurrentPhase)
	}

	// 再上报一个跨过阶段二目标的批次（剂量 100 → 累计 450 > 200，且 > 阶段三 400），
	// 应只前进到阶段三（seq=3），不跳过。
	batchID2, err := samples.InsertBatch(&model.SampleBatch{
		TrialID: trID, BatchNo: "B2", LightSource: 1, Status: model.SamplePending,
		SampleCount: 1, ReceivedAt: timeNow(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := samples.InsertPoints([]*model.SamplePoint{{
		BatchID: batchID2, CouponID: 1, Lux: 100, DurationHours: 1, SpectralWeight: 1, MeasuredAt: timeNow(),
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.IntegrateBatch(trID, batchID2); err != nil {
		t.Fatalf("integrate2: %v", err)
	}
	got2, err := trials.GetByID(trID)
	if err != nil {
		t.Fatal(err)
	}
	if got2.CurrentPhase != 3 {
		t.Fatalf("phase = %d, want 3 (advance one phase only)", got2.CurrentPhase)
	}

	// 已在末尾阶段，再次跨过目标不应越过末尾。
	batchID3, err := samples.InsertBatch(&model.SampleBatch{
		TrialID: trID, BatchNo: "B3", LightSource: 1, Status: model.SamplePending,
		SampleCount: 1, ReceivedAt: timeNow(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := samples.InsertPoints([]*model.SamplePoint{{
		BatchID: batchID3, CouponID: 1, Lux: 1000, DurationHours: 1, SpectralWeight: 1, MeasuredAt: timeNow(),
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.IntegrateBatch(trID, batchID3); err != nil {
		t.Fatalf("integrate3: %v", err)
	}
	got3, err := trials.GetByID(trID)
	if err != nil {
		t.Fatal(err)
	}
	if got3.CurrentPhase != 3 {
		t.Fatalf("phase = %d, want 3 (no advance past last phase)", got3.CurrentPhase)
	}
}

func timeNow() time.Time { return time.Now().UTC() }
