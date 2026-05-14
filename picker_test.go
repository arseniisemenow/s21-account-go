package s21account

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPickHealthy_NoRows(t *testing.T) {
	err := PickHealthy(context.Background(), newMemStore(), reverseCipher{}, time.Now(),
		func(login, password string) error { return nil })
	if !errors.Is(err, ErrNoHealthy) {
		t.Fatalf("want ErrNoHealthy, got %v", err)
	}
}

func TestPickHealthy_OldestHealthyFirst(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	// Two healthy rows. Oldest = alice.
	_ = store.Upsert(ctx, S21Account{
		TelegramID: 100, S21Login: "alice", S21CredsEncrypted: "wp",
		CreatedAt: now.Add(-2 * time.Hour),
	})
	_ = store.Upsert(ctx, S21Account{
		TelegramID: 200, S21Login: "bob", S21CredsEncrypted: "xx",
		CreatedAt: now.Add(-1 * time.Hour),
	})

	var seenLogin string
	err := PickHealthy(ctx, store, reverseCipher{}, now, func(login, password string) error {
		seenLogin = login
		return nil
	})
	if err != nil {
		t.Fatalf("PickHealthy: %v", err)
	}
	if seenLogin != "alice" {
		t.Errorf("oldest-first should pick alice; got %q", seenLogin)
	}

	// LastUsedAt should be set on the picked row.
	a, _ := store.Get(ctx, 100)
	if a.LastUsedAt == nil || !a.LastUsedAt.Equal(now.UTC()) {
		t.Errorf("LastUsedAt should be now; got %v", a.LastUsedAt)
	}
	b, _ := store.Get(ctx, 200)
	if b.LastUsedAt != nil {
		t.Errorf("non-picked row should not be touched; got %v", b.LastUsedAt)
	}
}

func TestPickHealthy_FallsBackOnInvalidCreds(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	_ = store.Upsert(ctx, S21Account{
		TelegramID: 100, S21Login: "alice", S21CredsEncrypted: "wp",
		CreatedAt: now.Add(-2 * time.Hour),
	})
	_ = store.Upsert(ctx, S21Account{
		TelegramID: 200, S21Login: "bob", S21CredsEncrypted: "xx",
		CreatedAt: now.Add(-1 * time.Hour),
	})

	// alice's creds are now bad upstream; bob's are fine. fn echoes that.
	var attempts []string
	err := PickHealthy(ctx, store, reverseCipher{}, now, func(login, password string) error {
		attempts = append(attempts, login)
		if login == "alice" {
			return ErrInvalidCredentials
		}
		return nil
	})
	if err != nil {
		t.Fatalf("PickHealthy: %v", err)
	}
	if len(attempts) != 2 || attempts[0] != "alice" || attempts[1] != "bob" {
		t.Errorf("attempts: %v want [alice bob]", attempts)
	}

	// alice should be marked bad; bob should be marked used.
	a, _ := store.Get(ctx, 100)
	if a.S21CredsFailedAt == nil {
		t.Errorf("alice should be marked bad")
	}
	b, _ := store.Get(ctx, 200)
	if b.S21CredsFailedAt != nil {
		t.Errorf("bob shouldn't be marked bad; got %v", b.S21CredsFailedAt)
	}
	if b.LastUsedAt == nil {
		t.Errorf("bob's LastUsedAt should be set on success")
	}
}

func TestPickHealthy_AllBadReturnsErrNoHealthy(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	bad := now.Add(-time.Hour)
	_ = store.Upsert(ctx, S21Account{
		TelegramID: 100, S21Login: "alice", S21CredsEncrypted: "wp",
		CreatedAt: now.Add(-2 * time.Hour), S21CredsFailedAt: &bad,
	})

	err := PickHealthy(ctx, store, reverseCipher{}, now, func(login, password string) error {
		t.Fatalf("fn should not be called when no healthy rows; got login=%q", login)
		return nil
	})
	if !errors.Is(err, ErrNoHealthy) {
		t.Errorf("want ErrNoHealthy, got %v", err)
	}
}

func TestPickHealthy_NonInvalidErrorPropagates(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	_ = store.Upsert(ctx, S21Account{
		TelegramID: 100, S21Login: "alice", S21CredsEncrypted: "wp",
		CreatedAt: now.Add(-2 * time.Hour),
	})
	transient := errors.New("upstream 502")
	err := PickHealthy(ctx, store, reverseCipher{}, now, func(login, password string) error {
		return transient
	})
	if err != transient {
		t.Fatalf("want propagated transient err; got %v", err)
	}
	// alice should NOT be marked bad — error wasn't ErrInvalidCredentials.
	a, _ := store.Get(ctx, 100)
	if a.S21CredsFailedAt != nil {
		t.Errorf("transient error should not mark row bad; got %v", a.S21CredsFailedAt)
	}
}

func TestPickHealthy_DecryptFailureMarksBadAndContinues(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	_ = store.Upsert(ctx, S21Account{
		TelegramID: 100, S21Login: "alice", S21CredsEncrypted: "wp",
		CreatedAt: now.Add(-2 * time.Hour),
	})
	err := PickHealthy(ctx, store, errPlaintextCipher{}, now, func(login, password string) error {
		t.Fatalf("fn should not be called when decrypt fails")
		return nil
	})
	if !errors.Is(err, ErrNoHealthy) {
		t.Errorf("want ErrNoHealthy after all rows fail to decrypt; got %v", err)
	}
	a, _ := store.Get(ctx, 100)
	if a.S21CredsFailedAt == nil {
		t.Errorf("decrypt-failed row should be marked bad")
	}
}

func TestPickHealthy_PassesDecryptedPassword(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	// reverseCipher: ciphertext "tpw" -> plaintext "wpt".
	_ = store.Upsert(ctx, S21Account{
		TelegramID: 100, S21Login: "alice", S21CredsEncrypted: "tpw",
		CreatedAt: now,
	})
	var got string
	_ = PickHealthy(ctx, store, reverseCipher{}, now, func(login, password string) error {
		got = password
		return nil
	})
	if got != "wpt" {
		t.Errorf("password should be decrypted form; got %q want %q", got, "wpt")
	}
}
