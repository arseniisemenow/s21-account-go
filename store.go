package s21account

import "context"

// Store is the per-bot persistence interface for s21_accounts rows. Each
// bot wires this to its own YDB-backed implementation.
//
// IMPORTANT: List must return rows ordered by CreatedAt ascending. PickHealthy
// relies on the ordering to give "oldest healthy row first" semantics
// deterministically.
type Store interface {
	// Get returns the row for the given telegram_id. Returns ErrNotFound
	// when no row exists.
	Get(ctx context.Context, telegramID int64) (S21Account, error)

	// List returns every row, ordered by CreatedAt ascending (oldest first).
	// Healthy and marked-bad rows are returned together; the picker filters.
	List(ctx context.Context) ([]S21Account, error)

	// Upsert writes the row. Implementations must key by TelegramID and
	// MUST preserve the existing CreatedAt when updating an existing row
	// (only the original /login time is the "first seen" timestamp). Other
	// columns are last-write-wins.
	Upsert(ctx context.Context, a S21Account) error

	// Delete removes the row for the given telegram_id. Idempotent: deleting
	// a row that doesn't exist returns nil.
	Delete(ctx context.Context, telegramID int64) error
}

// Cipher is the per-bot crypto wrapper for the password column. The package
// only calls Encrypt() once at /login time and Decrypt() each time it needs
// the plaintext to make an S21 call.
type Cipher interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(ciphertext string) (string, error)
}

// Profile is the subset of S21 user data this package stores. Mirrors what
// the bots' existing s21 packages return.
type Profile struct {
	Login      string
	CampusID   string
	CampusName string
}

// S21Client is the per-bot S21 wrapper this package uses to probe creds.
//
// Authenticate MUST return ErrInvalidCredentials (the sentinel from this
// package) when S21 rejects the login/password pair. Other errors are
// treated as transport / outage and don't trigger row-marking.
type S21Client interface {
	Authenticate(ctx context.Context, login, password string) (Profile, error)
}
