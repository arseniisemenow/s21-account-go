// Package s21account is the shared cred-lending model for the S21 family of
// Telegram bots (ttbot, the identity bot). Both bots use it to:
//
//   - let a user "log in" by handing over their S21 credentials in a
//     two-step force-reply flow;
//   - persist the row with the password encrypted at rest;
//   - pick a healthy account row to make outbound S21 calls on behalf of
//     callers, falling back to other accounts when S21 rejects a row's
//     stored creds;
//   - run a 15-minute cron probe per row that marks failure timestamps,
//     fans out warning DMs at 1d / 3d / 6d, and auto-logs out at 7d.
//
// The package is storage- and Telegram-agnostic. Each bot supplies its own
// Store, Cipher, and S21Client implementations, plus its own messenger
// glue for the DMs the package decides to emit.
package s21account

import (
	"errors"
	"time"
)

// S21Account is one row in the per-bot s21_accounts table — a single user's
// stored S21 credentials together with the markers the cron uses to drive
// the failure cadence.
//
// Same row shape on both bots. The package never inspects the
// S21CredsEncrypted bytes; it only round-trips them through the configured
// Cipher when it needs the plaintext password to call S21.
type S21Account struct {
	TelegramID           int64
	S21Login             string
	S21CredsEncrypted    string
	CampusID             string
	CampusName           string
	CreatedAt            time.Time
	UpdatedAt            time.Time
	LastUsedAt           *time.Time // nil = never used
	S21CredsFailedAt     *time.Time // nil = healthy. non-nil = marked bad at this time.
	S21CredsLastWarnedAt *time.Time // nil = no warning DM sent yet in current failure run.
}

// IsHealthy reports whether this row's creds are currently considered good.
// PickHealthy skips rows that aren't healthy.
func (a S21Account) IsHealthy() bool { return a.S21CredsFailedAt == nil }

// Sentinel errors. Callers branch on these via errors.Is.
var (
	// ErrNotFound is returned by Store.Get when no row exists for the given
	// telegram_id, and by /whoami when the caller isn't logged in.
	ErrNotFound = errors.New("s21account: not found")

	// ErrInvalidCredentials means S21 rejected the supplied login/password.
	// Callers of PickHealthy whose `fn` returns this sentinel get automatic
	// fallback to the next healthy row.
	ErrInvalidCredentials = errors.New("s21account: invalid credentials")

	// ErrAuthUnavailable means the S21 auth provider is transiently down.
	// PickHealthy propagates this without marking the row bad.
	ErrAuthUnavailable = errors.New("s21account: auth provider unavailable")

	// ErrNoHealthy means there are no healthy rows to pick from (either the
	// table is empty or every row is marked bad).
	ErrNoHealthy = errors.New("s21account: no healthy account available")
)
