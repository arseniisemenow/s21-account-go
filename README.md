# s21-account-go

Shared cred-lending model for the S21 Telegram bots (ttbot, identity bot). Both bots persist S21 credentials per Telegram user, fall back across rows when S21 rejects, and nag the user via DM ahead of an auto-logout at 7 days of continuous rejection.

## What it does

- **`/login` server side.** `ValidateAndStore` authenticates `(login, password)` against S21, encrypts the password via the caller-supplied Cipher, upserts the row keyed by `telegram_id`. Re-login from the same `telegram_id` rotates creds in place (preserves `created_at`, wipes failure markers, refreshes `last_used_at`).
- **`PickHealthy(...)` for outbound S21 calls.** Iterates healthy rows oldest-first, hands the plaintext creds to a user-supplied closure. On `ErrInvalidCredentials` it marks the row bad and tries the next. Returns `ErrNoHealthy` when nothing's left.
- **`ApplyAuthResult(...)` for the per-row cron probe.** Pure function: given a row and the outcome of probing its creds at `now`, returns a `Decision` describing whether to upsert, send a warning DM, or delete the row + send a final "I've logged you out" DM. Bot wires the Decision into its messenger + store.
- **`RenderWhoami(...)` for the `/whoami` command.** Renders identity + last-used age + healthy/marked-bad status with countdown to auto-logout.

## Storage contract

Each bot wires its own `Store` implementation (YDB-backed in production, in-memory in tests):

```go
type Store interface {
    Get(ctx, telegramID) (S21Account, error)
    List(ctx) ([]S21Account, error)   // MUST be ordered by CreatedAt ASC
    Upsert(ctx, S21Account) error
    Delete(ctx, telegramID) error
}
```

Row shape (`s21_accounts` table on both bots — same shape):

| Column | Type | Notes |
|---|---|---|
| `telegram_id` | Uint64 PK | Telegram ID of the user who logged in |
| `s21_login` | Utf8 | The S21 login they handed over |
| `s21_creds_encrypted` | Utf8 | AES-256-GCM ciphertext of the password (per-bot cipher) |
| `campus_id` | Utf8 | From S21 profile at /login time |
| `campus_name` | Utf8 | Same |
| `created_at` | Timestamp | First /login |
| `updated_at` | Timestamp | Most recent /login |
| `last_used_at` | Timestamp? | Most recent successful S21 auth (cron probe or live use) |
| `s21_creds_failed_at` | Timestamp? | First failure in current run; cleared on next success |
| `s21_creds_last_warned_at` | Timestamp? | Last warning DM sent |

## Per-bot wiring sketch

```go
// In the bot's handler for /login (force-reply step 2):
account, err := s21account.ValidateAndStore(ctx, store, cipher, s21Client,
    msg.From.ID, login, password, now)

// In the bot's outbound S21 call site:
err := s21account.PickHealthy(ctx, store, cipher, now,
    func(login, password string) error {
        _, err := s21Client.LookupByLogin(ctx, login, password, target)
        if errors.Is(err, s21Client.ErrInvalidCredentials) {
            return s21account.ErrInvalidCredentials
        }
        return err
    })

// In the bot's cron loop:
for _, a := range listAllAccounts(ctx) {
    pw, _ := cipher.Decrypt(a.S21CredsEncrypted)
    _, authErr := s21Client.Authenticate(ctx, a.S21Login, pw)
    d := s21account.ApplyAuthResult(a, authErr, now)
    if d.Logout {
        _ = store.Delete(ctx, a.TelegramID)
        _, _ = messenger.SendMessage(ctx, a.TelegramID, d.LogoutDM)
        continue
    }
    if d.PersistUpdate {
        _ = store.Upsert(ctx, d.UpdatedAccount)
    }
    if d.WarningDM != "" {
        _, _ = messenger.SendMessage(ctx, a.TelegramID, d.WarningDM)
    }
}
```

## Tests

The package self-tests the whole logic surface (ValidateAndStore, PickHealthy, ApplyAuthResult, RenderWhoami). Bots don't need to re-test the algorithm; they only need to test their own glue.

```sh
go test ./...
```

## Versioning

Tagged versions follow `vMAJOR.MINOR.PATCH`. Breaking interface changes bump MINOR (the package is pre-1.0); pure additions bump PATCH.
