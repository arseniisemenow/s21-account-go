package s21account

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// PickHealthy lends one healthy row's credentials to `fn`, retrying with
// the next healthy row on credential rejection.
//
// Algorithm (per call):
//
//  1. List all rows from the store. Filter to those with S21CredsFailedAt
//     == nil (healthy). Order is dictated by Store.List (oldest first by
//     contract).
//  2. For each healthy row, decrypt the password and invoke
//     fn(login, password). If fn returns nil, mark this row's LastUsedAt
//     and return nil to the caller.
//  3. If fn returns ErrInvalidCredentials, mark this row's
//     S21CredsFailedAt = now in the store and continue to the next row.
//  4. If fn returns any other error, return it (no row-marking; could be
//     a transient S21 outage, missing data, etc).
//  5. If we exhaust all healthy rows, return ErrNoHealthy.
//
// fn receives the plaintext login and password. The caller is expected to
// use those creds to make S21 / identity-service calls; if S21 returns
// "invalid credentials", fn translates that into ErrInvalidCredentials
// (the sentinel from this package) before returning.
//
// Concurrent invocations are safe: marking a row bad is idempotent. Two
// callers can both mark the same row bad with slightly different `now`s;
// the small drift doesn't affect the cron's 7-day clock materially.
func PickHealthy(
	ctx context.Context,
	store Store, cipher Cipher, now time.Time,
	fn func(login, password string) error,
) error {
	rows, err := store.List(ctx)
	if err != nil {
		return fmt.Errorf("list accounts: %w", err)
	}
	var attempted bool
	for _, row := range rows {
		if !row.IsHealthy() {
			continue
		}
		attempted = true
		password, derr := cipher.Decrypt(row.S21CredsEncrypted)
		if derr != nil {
			// Encryption-key mismatch is operator-side. Mark this row bad
			// (the bot can't use it) and continue.
			markBad(ctx, store, row, now)
			continue
		}
		err := fn(row.S21Login, password)
		if err == nil {
			markUsed(ctx, store, row, now)
			return nil
		}
		if errors.Is(err, ErrInvalidCredentials) {
			markBad(ctx, store, row, now)
			continue
		}
		// Other error: propagate to caller. Don't mark — could be transient.
		return err
	}
	if !attempted {
		return ErrNoHealthy
	}
	return ErrNoHealthy
}

func markBad(ctx context.Context, store Store, a S21Account, now time.Time) {
	if a.S21CredsFailedAt != nil {
		return // already marked
	}
	t := now.UTC()
	a.S21CredsFailedAt = &t
	a.S21CredsLastWarnedAt = &t
	a.UpdatedAt = now
	_ = store.Upsert(ctx, a)
}

func markUsed(ctx context.Context, store Store, a S21Account, now time.Time) {
	t := now.UTC()
	a.LastUsedAt = &t
	_ = store.Upsert(ctx, a)
}
