package s21account

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ValidateAndStore runs the server-side half of /login: ask S21 to
// authenticate the supplied login/password, then encrypt the password and
// upsert the row. Clears any prior failure markers on success — a fresh
// /login is the canonical "your creds are good again" signal.
//
// Returns the stored row on success. Returns ErrInvalidCredentials when
// S21 rejects the pair; returns ErrAuthUnavailable on transport errors; in
// either error case the store isn't written.
//
// The row's CreatedAt is preserved when this telegram_id already has a
// row (the existing /login time stays); UpdatedAt is set to `now` and
// LastUsedAt is set to `now` (the just-validated auth counts as a use).
func ValidateAndStore(
	ctx context.Context,
	store Store, cipher Cipher, s21 S21Client,
	telegramID int64, login, password string, now time.Time,
) (S21Account, error) {
	profile, err := s21.Authenticate(ctx, login, password)
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		return S21Account{}, ErrInvalidCredentials
	case err != nil:
		return S21Account{}, fmt.Errorf("%w: %v", ErrAuthUnavailable, err)
	}
	enc, err := cipher.Encrypt(password)
	if err != nil {
		return S21Account{}, fmt.Errorf("encrypt: %w", err)
	}
	created := now
	if existing, err := store.Get(ctx, telegramID); err == nil {
		// Re-login from same telegram_id: rotate creds in place. Preserve
		// CreatedAt; wipe failure markers since the auth just succeeded.
		created = existing.CreatedAt
	}
	usedAt := now
	row := S21Account{
		TelegramID:           telegramID,
		S21Login:             profile.Login,
		S21CredsEncrypted:    enc,
		CampusID:             profile.CampusID,
		CampusName:           profile.CampusName,
		CreatedAt:            created,
		UpdatedAt:            now,
		LastUsedAt:           &usedAt,
		S21CredsFailedAt:     nil,
		S21CredsLastWarnedAt: nil,
	}
	if err := store.Upsert(ctx, row); err != nil {
		return S21Account{}, fmt.Errorf("upsert: %w", err)
	}
	return row, nil
}
