// Command lightexpo 是博物馆藏品光照暴露试验台的入口。
//
// 支持三个标志：
//   - --addr :8080      HTTP 监听地址（默认 :8080）
//   - --db ./data.db    SQLite 数据库路径（默认 ./lightexpo.db）
//   - --smoke-test      执行端到端冒烟：真实创建藏品/试片/光源/试验、
//                       上报采样并积分、触发暂停恢复与超限复核、生成并发布报告，
//                       关闭并重新打开同一数据库验证持久化与重启恢复，
//                       随后以 0 退出码结束。
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"task204-lightexpo/internal/httpapi"
	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/plan"
	"task204-lightexpo/internal/sample"
	"task204-lightexpo/internal/service"
	"task204-lightexpo/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dbPath := flag.String("db", "./lightexpo.db", "SQLite database path")
	smoke := flag.Bool("smoke-test", false, "run end-to-end smoke test and exit")
	flag.Parse()

	if *smoke {
		if err := runSmokeTest(*dbPath); err != nil {
			fmt.Fprintln(os.Stderr, "SMOKE TEST FAILED:", err)
			os.Exit(1)
		}
		fmt.Println("SMOKE TEST PASSED")
		return
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	app, err := service.New(db)
	if err != nil {
		log.Fatalf("init services: %v", err)
	}
	srv := httpapi.New(app)
	log.Printf("task204-lightexpo listening on %s (db=%s)", *addr, *dbPath)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatalf("http server: %v", err)
	}
}

// runSmokeTest 执行端到端冒烟测试：
//
//  1. 打开数据库 A，登记藏品/试片/光源，创建两阶段试验并启动；
//  2. 上报采样批 B001 并积分（验证累计剂量与阶段推进）；
//  3. 重复上报 B001 → 被拒绝为 duplicate，不重复累加；
//  4. 上报 B002 触发超限 → 试验转 over_limit；无复核时 terminate 被拒绝；
//  5. 记录超限复核（terminate）→ 终止试验 → 生成报告 → 复核 → 发布；
//  6. 关闭数据库 A，重新打开同一路径数据库 B，验证游标剂量与报告仍在（重启恢复）；
//  7. 封存试验后再生成报告 → 被拒绝。
func runSmokeTest(dbPath string) error {
	if dbPath != ":memory:" {
		_ = os.Remove(dbPath)
	}

	db, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	app, err := service.New(db)
	if err != nil {
		db.Close()
		return fmt.Errorf("init services: %w", err)
	}

	// --- 步骤 1：登记与创建 ---
	art, err := app.Plan.RegisterArtwork("唐卡·药师佛", "ACC-0088", "纺织品", "丝绸与矿物颜料", 2000)
	if err != nil {
		db.Close()
		return fmt.Errorf("register artwork: %w", err)
	}
	coupon, err := app.Plan.AddCoupon(art.ID, "试片-右下", "画面右下 20cm 区域", 0)
	if err != nil {
		db.Close()
		return fmt.Errorf("add coupon: %w", err)
	}
	_ = coupon

	src, err := app.CreateLightSource("LED-4000K", "LED", 4000, 1.0)
	if err != nil {
		db.Close()
		return fmt.Errorf("create light source: %w", err)
	}
	if _, err := app.ActivateLightSource(src.ID); err != nil {
		db.Close()
		return fmt.Errorf("activate light source: %w", err)
	}

	tr, err := app.Plan.CreateTrial(art.ID, "唐卡光照试验-批次1", []plan.PhaseInput{
		{Name: "低照度验证", TargetDose: 500},
		{Name: "标准展陈", TargetDose: 1200},
	})
	if err != nil {
		db.Close()
		return fmt.Errorf("create trial: %w", err)
	}
	if err := app.Control.Start(tr.ID); err != nil {
		db.Close()
		return fmt.Errorf("start trial: %w", err)
	}

	// --- 步骤 2：采样并积分 ---
	measuredAt := time.Now().UTC().Add(-2 * time.Hour)
	batch, delta, over, err := app.SubmitSampleAndIntegrate(tr.ID, "B001", src.ID, []sample.SampleInput{
		{CouponID: coupon.ID, Lux: 150, DurationHours: 2, SpectralWeight: 1.0, MeasuredAt: measuredAt},
	})
	if err != nil {
		db.Close()
		return fmt.Errorf("submit batch B001: %w", err)
	}
	if batch.Status != model.SampleIntegrated {
		db.Close()
		return fmt.Errorf("batch B001 should be integrated, got %s", batch.Status)
	}
	// 150 lx * 2 h * 1.0 = 300 lx·h
	if delta != 300 {
		db.Close()
		return fmt.Errorf("delta dose = %.1f, want 300", delta)
	}
	if over {
		db.Close()
		return fmt.Errorf("B001 should not trigger over limit")
	}
	cursor, _ := app.Dose.GetCursor(tr.ID)
	if cursor.AccumulatedDose != 300 {
		db.Close()
		return fmt.Errorf("cursor dose = %.1f, want 300", cursor.AccumulatedDose)
	}

	// --- 步骤 3：重复上报去重 ---
	_, _, _, err = app.SubmitSampleAndIntegrate(tr.ID, "B001", src.ID, []sample.SampleInput{
		{CouponID: coupon.ID, Lux: 999, DurationHours: 9, SpectralWeight: 9, MeasuredAt: measuredAt},
	})
	if err != model.ErrDuplicate {
		db.Close()
		return fmt.Errorf("duplicate B001 should be rejected, got %v", err)
	}
	cursor, _ = app.Dose.GetCursor(tr.ID)
	if cursor.AccumulatedDose != 300 {
		db.Close()
		return fmt.Errorf("dose must not accumulate on duplicate, got %.1f", cursor.AccumulatedDose)
	}

	// --- 步骤 3.5：暂停与恢复（更换光源） ---
	if _, err := app.Control.Pause(tr.ID, "更换光源：LED-4000K 换为 LED-5000K"); err != nil {
		db.Close()
		return fmt.Errorf("pause trial: %w", err)
	}
	if err := app.Control.Resume(tr.ID); err != nil {
		db.Close()
		return fmt.Errorf("resume trial: %w", err)
	}
	pauseEvents, err := app.Control.Pauses(tr.ID)
	if err != nil {
		db.Close()
		return fmt.Errorf("list pauses: %w", err)
	}
	if len(pauseEvents) != 1 || pauseEvents[0].ResumedAt.IsZero() {
		db.Close()
		return fmt.Errorf("pause event should be resumed")
	}

	// --- 步骤 4：超限 → 复核守卫 ---
	// 2000 lx * 2 h = 4000 lx·h > 限值 2000
	_, _, over, err = app.SubmitSampleAndIntegrate(tr.ID, "B002", src.ID, []sample.SampleInput{
		{CouponID: coupon.ID, Lux: 2000, DurationHours: 2, SpectralWeight: 1.0, MeasuredAt: measuredAt},
	})
	if err != nil {
		db.Close()
		return fmt.Errorf("submit batch B002: %w", err)
	}
	if !over {
		db.Close()
		return fmt.Errorf("B002 should trigger over limit")
	}
	trAfter, _ := app.Plan.GetTrial(tr.ID)
	if trAfter.Status != model.TrialOverLimit {
		db.Close()
		return fmt.Errorf("trial should be over_limit, got %s", trAfter.Status)
	}

	// 未复核时终止 → 拒绝
	if err := app.Control.Terminate(tr.ID); err == nil {
		db.Close()
		return fmt.Errorf("terminate without review must be rejected")
	}
	// 复核（terminate）后终止 → 允许
	if _, err := app.Control.ReviewOverLimit(tr.ID, "conservator-A", "光谱复核确认超限", model.ReviewActionTerminate); err != nil {
		db.Close()
		return fmt.Errorf("review over limit: %w", err)
	}
	if err := app.Control.Terminate(tr.ID); err != nil {
		db.Close()
		return fmt.Errorf("terminate after review: %w", err)
	}

	// --- 步骤 5：报告闭环 ---
	rep, err := app.Report.Generate(tr.ID, "唐卡光照试验报告 v1")
	if err != nil {
		db.Close()
		return fmt.Errorf("generate report: %w", err)
	}
	if rep.Status != model.ReportDraft {
		db.Close()
		return fmt.Errorf("report should be draft, got %s", rep.Status)
	}
	if _, err := app.Report.Submit(rep.ID); err != nil {
		db.Close()
		return fmt.Errorf("submit report: %w", err)
	}
	pub, err := app.Report.Publish(rep.ID)
	if err != nil {
		db.Close()
		return fmt.Errorf("publish report: %w", err)
	}
	if pub.Status != model.ReportPublished {
		db.Close()
		return fmt.Errorf("report should be published, got %s", pub.Status)
	}

	// 已完成试验不允许暂停
	if _, err := app.Control.Pause(tr.ID, "不应成功"); err != model.ErrForbidden {
		db.Close()
		return fmt.Errorf("pause on completed trial must be rejected, got %v", err)
	}

	// --- 步骤 6：重启恢复 ---
	db.Close()

	db2, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("reopen db: %w", err)
	}
	defer db2.Close()
	app2, err := service.New(db2)
	if err != nil {
		return fmt.Errorf("reinit services: %w", err)
	}

	restored, err := app2.Plan.GetTrial(tr.ID)
	if err != nil {
		return fmt.Errorf("trial not restored: %w", err)
	}
	if restored.Status != model.TrialCompleted {
		return fmt.Errorf("restored trial status = %s, want completed", restored.Status)
	}
	cursor2, err := app2.Dose.GetCursor(tr.ID)
	if err != nil {
		return fmt.Errorf("cursor not restored: %w", err)
	}
	if cursor2.AccumulatedDose != 4300 {
		return fmt.Errorf("restored dose = %.1f, want 4300", cursor2.AccumulatedDose)
	}
	reports2, err := app2.Report.ListByTrial(tr.ID)
	if err != nil {
		return fmt.Errorf("reports not restored: %w", err)
	}
	if len(reports2) != 1 || reports2[0].Status != model.ReportPublished {
		return fmt.Errorf("published report not restored")
	}

	// --- 步骤 7：封存守卫 ---
	if err := app2.Control.Seal(tr.ID); err != nil {
		return fmt.Errorf("seal trial: %w", err)
	}
	if _, err := app2.Report.Generate(tr.ID, "封存后报告"); err != model.ErrTrialSealed {
		return fmt.Errorf("sealed trial must reject new report, got %v", err)
	}
	// 封存后不允许采样
	_, _, _, err = app2.SubmitSampleAndIntegrate(tr.ID, "B003", src.ID, []sample.SampleInput{
		{CouponID: coupon.ID, Lux: 100, DurationHours: 1, SpectralWeight: 1, MeasuredAt: time.Now().UTC()},
	})
	if err != model.ErrTrialSealed {
		return fmt.Errorf("sealed trial must reject samples, got %v", err)
	}

	return nil
}
