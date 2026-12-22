package handlers

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"

	"github.com/Geetur/Notery/internal/models"
	"github.com/Geetur/Notery/internal/payment"
)

func TestPayoutWorkerRetriesWithTheSameTransfer(t *testing.T) {
	app := testApp(t)
	sqlDB, err := app.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	creatorID := seedUser(t, app.DB, "payout-creator")
	buyerID := seedUser(t, app.DB, "payout-buyer")
	noteID := seedApprovedNote(t, app.DB, creatorID)
	if err := app.DB.Model(&models.User{}).Where("id = ?", creatorID).Updates(map[string]interface{}{
		"stripe_account_id": "acct_original",
		"payout_enabled":    true,
	}).Error; err != nil {
		t.Fatal(err)
	}

	order := models.Order{
		UserID:          buyerID,
		Status:          models.OrderPending,
		TotalCents:      100,
		Currency:        "usd",
		PaymentIntentID: "pi_payout_test",
		IdempotencyKey:  "payout_test",
	}
	if err := app.DB.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.DB.Create(&models.OrderItem{OrderID: order.ID, NoteID: noteID, PriceCents: 100}).Error; err != nil {
		t.Fatal(err)
	}

	var attempts []payment.CreateTransferParams
	app.Payment = &payment.MockService{
		VerifyFn: func([]byte, string) (*payment.WebhookEvent, error) {
			return &payment.WebhookEvent{
				Type:            payment.EventPaymentSucceeded,
				PaymentIntentID: order.PaymentIntentID,
				AmountCents:     order.TotalCents,
				Currency:        order.Currency,
				ChargeID:        "ch_payout_test",
			}, nil
		},
		CreateTransferFn: func(_ context.Context, request payment.CreateTransferParams) (string, error) {
			attempts = append(attempts, request)
			return "tr_original", nil
		},
	}

	if err := app.DB.Exec(`CREATE TRIGGER fail_payout_insert BEFORE INSERT ON payout_records
		BEGIN SELECT RAISE(ABORT, 'simulate payout insert failure'); END`).Error; err != nil {
		t.Fatal(err)
	}
	assertStatus(t, serveWebhook(app, []byte("{}"), "test"), http.StatusInternalServerError)
	var purchaseCount int64
	if err := app.DB.Model(&models.Purchase{}).Where("order_id = ?", order.ID).Count(&purchaseCount).Error; err != nil || purchaseCount != 0 {
		t.Fatalf("purchase should roll back with payout insert, count=%d, err=%v", purchaseCount, err)
	}
	if err := app.DB.Exec("DROP TRIGGER fail_payout_insert").Error; err != nil {
		t.Fatal(err)
	}

	assertStatus(t, serveWebhook(app, []byte("{}"), "test"), http.StatusOK)
	assertStatus(t, serveWebhook(app, []byte("{}"), "test"), http.StatusOK)
	var payouts []models.PayoutRecord
	if err := app.DB.Where("order_id = ?", order.ID).Find(&payouts).Error; err != nil {
		t.Fatal(err)
	}
	if len(attempts) != 0 || len(payouts) != 1 || payouts[0].NextAttemptAt == nil {
		t.Fatalf("expected one queued payout and no Stripe call, got %d rows and %d calls", len(payouts), len(attempts))
	}

	// Stripe accepts the transfer, but the completion write is lost.
	if err := app.DB.Exec(`CREATE TRIGGER fail_payout_completion BEFORE UPDATE OF stripe_transfer_id ON payout_records
		BEGIN SELECT RAISE(ABORT, 'simulate completion write failure'); END`).Error; err != nil {
		t.Fatal(err)
	}
	if claimed, err := app.processNextPayout(t.Context()); !claimed || err == nil {
		t.Fatalf("first attempt should reach Stripe and fail to record completion, claimed=%t, err=%v", claimed, err)
	}
	if err := app.DB.Exec("DROP TRIGGER fail_payout_completion").Error; err != nil {
		t.Fatal(err)
	}
	if err := app.DB.Model(&payouts[0]).Update("next_attempt_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.DB.Model(&models.User{}).Where("id = ?", creatorID).Update("stripe_account_id", "acct_changed").Error; err != nil {
		t.Fatal(err)
	}

	restarted := &App{DB: app.DB, Payment: app.Payment}
	if claimed, err := restarted.processNextPayout(t.Context()); !claimed || err != nil {
		t.Fatalf("retry should complete, claimed=%t, err=%v", claimed, err)
	}
	if len(attempts) != 2 || attempts[0] != attempts[1] ||
		attempts[1].DestinationAccountID != "acct_original" ||
		attempts[1].SourceChargeID != "ch_payout_test" ||
		attempts[1].IdempotencyKey == "" {
		t.Fatalf("retry changed the Stripe transfer parameters: %+v", attempts)
	}
	var completed models.PayoutRecord
	if err := app.DB.First(&completed, payouts[0].ID).Error; err != nil ||
		completed.Status != models.PayoutCompleted || completed.StripeTransferID != "tr_original" || completed.NextAttemptAt != nil {
		t.Fatalf("payout should be completed: %+v, err=%v", completed, err)
	}
}

func TestPayoutWorkerLeavesAmbiguousOldTransfersForReview(t *testing.T) {
	app := testApp(t)
	now := time.Now()
	due := now.Add(-time.Minute)
	expired := now.Add(-24 * time.Hour)
	payouts := []models.PayoutRecord{
		{Status: models.PayoutPending},
		{Status: models.PayoutPending, FirstAttemptAt: &expired, NextAttemptAt: &due},
	}
	if err := app.DB.Create(&payouts).Error; err != nil {
		t.Fatal(err)
	}
	app.Payment = &payment.MockService{
		CreateTransferFn: func(context.Context, payment.CreateTransferParams) (string, error) {
			t.Fatal("worker tried to send an ambiguous transfer")
			return "", nil
		},
	}
	if claimed, err := app.processNextPayout(t.Context()); !claimed || err != nil {
		t.Fatalf("the expired payout should be marked for review, claimed=%t, err=%v", claimed, err)
	}
	if claimed, err := app.processNextPayout(t.Context()); claimed || err != nil {
		t.Fatalf("the legacy payout should stay outside the queue, claimed=%t, err=%v", claimed, err)
	}
	var review models.PayoutRecord
	if err := app.DB.First(&review, payouts[1].ID).Error; err != nil ||
		review.Status != models.PayoutNeedsReview || review.NextAttemptAt != nil || review.ReviewReason == "" {
		t.Fatalf("missing review state: %+v, err=%v", review, err)
	}
}

func TestPayoutWorkerClaimsOnlyOnceOnPostgres(t *testing.T) {
	dsn := os.Getenv("NOTERY_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("PostgreSQL integration database unavailable")
	}

	schemaName := fmt.Sprintf("payout_test_%d", time.Now().UnixNano())
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{TablePrefix: schemaName + "."},
	})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	if err := db.Exec("CREATE SCHEMA " + schemaName).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec("DROP SCHEMA " + schemaName + " CASCADE") })
	if err := db.AutoMigrate(&models.PayoutRecord{}); err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(-time.Minute)
	payout := models.PayoutRecord{
		NoteID:               1,
		Status:               models.PayoutPending,
		CreatorPayoutCents:   60,
		DestinationAccountID: "acct_test",
		SourceChargeID:       "ch_postgres",
		Currency:             "usd",
		NextAttemptAt:        &due,
	}
	if err := db.Create(&payout).Error; err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	started := make(chan struct{})
	release := make(chan struct{})
	first := &App{DB: db, Payment: &payment.MockService{
		CreateTransferFn: func(ctx context.Context, _ payment.CreateTransferParams) (string, error) {
			close(started)
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-release:
				return "tr_postgres", nil
			}
		},
	}}
	done := make(chan error, 1)
	go func() {
		claimed, err := first.processNextPayout(ctx)
		if !claimed && err == nil {
			err = fmt.Errorf("first worker found no payout")
		}
		done <- err
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("first worker failed to start payout: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	second := &App{DB: db, Payment: &payment.MockService{}}
	claimed, err := second.processNextPayout(ctx)
	close(release)
	firstErr := <-done
	if claimed || err != nil || firstErr != nil {
		t.Fatalf("expected one payout claim, second claim=%t, second err=%v, first err=%v", claimed, err, firstErr)
	}
	if err := db.First(&payout, payout.ID).Error; err != nil ||
		payout.Status != models.PayoutCompleted || payout.Attempts != 1 {
		t.Fatalf("expected one completed attempt, got %+v, err=%v", payout, err)
	}
}
