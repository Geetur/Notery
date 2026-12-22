package handlers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Geetur/Notery/internal/models"
	"github.com/Geetur/Notery/internal/payment"
)

const (
	payoutPollInterval = 10 * time.Second
	payoutRequestLimit = 20 * time.Second
	payoutLease        = 2 * time.Minute
	// Stripe can prune idempotency keys after 24 hours.
	payoutRetryWindow = 23 * time.Hour
)

// recordPayout saves the revenue split and any work to transfer the creator's share.
// It runs in the same transaction as the purchase and order update.
func (app *App) recordPayout(tx *gorm.DB, order models.Order, item models.OrderItem, creatorID uint64, now time.Time) error {
	flatFee, marketplaceFee, creatorAmount := models.CalculatePayoutSplit(item.PriceCents)
	record := models.PayoutRecord{
		OrderID:             order.ID,
		NoteID:              item.NoteID,
		CreatorID:           creatorID,
		BuyerID:             order.UserID,
		GrossCents:          item.PriceCents,
		FlatFeeCents:        flatFee,
		MarketplaceFeeCents: marketplaceFee,
		CreatorPayoutCents:  creatorAmount,
		Status:              models.PayoutRetained,
	}
	if app.Payment != nil && creatorAmount > 0 {
		var creator models.User
		err := tx.Select("id", "stripe_account_id", "payout_enabled").First(&creator, creatorID).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if creator.PayoutEnabled && creator.StripeAccountID != "" {
			record.DestinationAccountID = creator.StripeAccountID
			record.SourceChargeID = order.ChargeID
			record.Currency = order.Currency
			if record.SourceChargeID == "" || record.Currency == "" {
				record.Status = models.PayoutNeedsReview
				record.ReviewReason = "Missing Stripe charge ID or order currency"
			} else {
				record.Status = models.PayoutPending
				record.NextAttemptAt = &now
			}
		}
	}
	return tx.Create(&record).Error
}

// RunPayoutWorker drains due payouts on startup and polls for new work.
func (app *App) RunPayoutWorker(ctx context.Context) {
	if app.Payment == nil {
		return
	}
	ticker := time.NewTicker(payoutPollInterval)
	defer ticker.Stop()

	for ctx.Err() == nil {
		processed, err := app.processNextPayout(ctx)
		if err != nil && ctx.Err() == nil {
			purchaseLog.Log("PAYOUT", "Worker database error", "error", err)
		}
		if err == nil && processed {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (app *App) processNextPayout(ctx context.Context) (bool, error) {
	var payout models.PayoutRecord
	err := app.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		// A NULL next attempt marks legacy records that must be reconciled manually.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("status = ? AND next_attempt_at <= ?", models.PayoutPending, now).
			Order("next_attempt_at, id").Take(&payout).Error; err != nil {
			return err
		}

		if payout.FirstAttemptAt == nil {
			payout.FirstAttemptAt = &now
		}
		if !now.Add(payoutRequestLimit).Before(payout.FirstAttemptAt.Add(payoutRetryWindow)) {
			payout.Status = models.PayoutNeedsReview
			return tx.Model(&payout).Updates(map[string]interface{}{
				"status":          payout.Status,
				"next_attempt_at": nil,
				"review_reason":   "Stripe idempotency retry window ended",
			}).Error
		}

		leaseUntil := now.Add(payoutLease)
		payout.NextAttemptAt = &leaseUntil
		payout.Attempts++
		return tx.Model(&payout).Updates(map[string]interface{}{
			"first_attempt_at": payout.FirstAttemptAt,
			"next_attempt_at":  payout.NextAttemptAt,
			"attempts":         payout.Attempts,
		}).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if payout.Status == models.PayoutNeedsReview {
		purchaseLog.Log("PAYOUT", "Retry window ended", "payout_id", payout.ID)
		return true, nil
	}

	deadline := time.Now().Add(payoutRequestLimit)
	for _, limit := range []time.Time{*payout.NextAttemptAt, payout.FirstAttemptAt.Add(payoutRetryWindow)} {
		if limit.Before(deadline) {
			deadline = limit
		}
	}
	requestCtx, cancel := context.WithDeadline(ctx, deadline)
	transferID, transferErr := app.Payment.CreateTransfer(requestCtx, payment.CreateTransferParams{
		PayoutID:             payout.ID,
		AmountCents:          payout.CreatorPayoutCents,
		Currency:             payout.Currency,
		DestinationAccountID: payout.DestinationAccountID,
		TransferGroup:        fmt.Sprintf("order_%d", payout.OrderID),
		SourceChargeID:       payout.SourceChargeID,
		IdempotencyKey:       fmt.Sprintf("notery-payout-%s-%d", payout.SourceChargeID, payout.NoteID),
	})
	cancel()

	update := app.DB.WithContext(ctx).Model(&models.PayoutRecord{}).
		Where("id = ? AND status = ? AND attempts = ?", payout.ID, models.PayoutPending, payout.Attempts)
	if transferErr != nil || transferID == "" {
		purchaseLog.Log("PAYOUT", "Transfer outcome unconfirmed", "payout_id", payout.ID, "error", transferErr)
		delay := time.Minute << min(payout.Attempts-1, 5)
		return true, update.Update("next_attempt_at", time.Now().Add(delay)).Error
	}
	err = update.Updates(map[string]interface{}{
		"status":             models.PayoutCompleted,
		"stripe_transfer_id": transferID,
		"next_attempt_at":    nil,
	}).Error
	return true, err
}
