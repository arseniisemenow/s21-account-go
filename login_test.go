package s21account

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestValidateAndStore_FirstLogin(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	s21 := newFakeS21()
	s21.set("alice", "pw", Profile{Login: "alice", CampusID: "kazan", CampusName: "21 Kazan"})

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	a, err := ValidateAndStore(ctx, store, reverseCipher{}, s21, 100, "alice", "pw", now)
	if err != nil {
		t.Fatalf("ValidateAndStore: %v", err)
	}
	if a.TelegramID != 100 || a.S21Login != "alice" || a.CampusName != "21 Kazan" {
		t.Fatalf("row: %+v", a)
	}
	if !a.CreatedAt.Equal(now) || !a.UpdatedAt.Equal(now) {
		t.Fatalf("timestamps: created=%v updated=%v want %v", a.CreatedAt, a.UpdatedAt, now)
	}
	if a.LastUsedAt == nil || !a.LastUsedAt.Equal(now.UTC()) {
		t.Fatalf("last_used_at: %v want %v", a.LastUsedAt, now)
	}
	if a.S21CredsFailedAt != nil || a.S21CredsLastWarnedAt != nil {
		t.Fatalf("fresh row should have nil failure markers; got %+v", a)
	}

	stored, err := store.Get(ctx, 100)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if stored.S21CredsEncrypted != "wp" { // reverseCipher("pw") = "wp"
		t.Errorf("stored ciphertext: %q want %q", stored.S21CredsEncrypted, "wp")
	}
}

func TestValidateAndStore_RelogPreservesCreatedAtAndClearsMarkers(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	s21 := newFakeS21()
	s21.set("alice", "pw", Profile{Login: "alice", CampusName: "21 Kazan"})

	first := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	_, err := ValidateAndStore(ctx, store, reverseCipher{}, s21, 100, "alice", "pw", first)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a failure run by setting markers.
	a, _ := store.Get(ctx, 100)
	bad := first.Add(time.Hour)
	a.S21CredsFailedAt = &bad
	a.S21CredsLastWarnedAt = &bad
	_ = store.Upsert(ctx, a)

	// Re-login a day later with a new password.
	later := first.Add(24 * time.Hour)
	s21.set("alice", "pw2", Profile{Login: "alice", CampusName: "21 Kazan"})
	rotated, err := ValidateAndStore(ctx, store, reverseCipher{}, s21, 100, "alice", "pw2", later)
	if err != nil {
		t.Fatalf("re-login: %v", err)
	}
	if !rotated.CreatedAt.Equal(first) {
		t.Errorf("CreatedAt should be preserved; got %v want %v", rotated.CreatedAt, first)
	}
	if !rotated.UpdatedAt.Equal(later) {
		t.Errorf("UpdatedAt should advance; got %v want %v", rotated.UpdatedAt, later)
	}
	if rotated.S21CredsFailedAt != nil || rotated.S21CredsLastWarnedAt != nil {
		t.Errorf("re-login should clear markers; got %+v", rotated)
	}
	if rotated.S21CredsEncrypted != "2wp" { // reverse("pw2") = "2wp"
		t.Errorf("ciphertext should reflect new password; got %q", rotated.S21CredsEncrypted)
	}
}

func TestValidateAndStore_RejectsInvalidCreds(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	s21 := newFakeS21()
	// no set → any login is rejected
	_, err := ValidateAndStore(ctx, store, reverseCipher{}, s21, 100, "alice", "wrong", time.Now())
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("want ErrInvalidCredentials, got %v", err)
	}
	if _, err := store.Get(ctx, 100); !errors.Is(err, ErrNotFound) {
		t.Errorf("row should not be stored on bad creds; got err=%v", err)
	}
}

func TestValidateAndStore_TransientErrorSurfaced(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	s21 := newFakeS21()
	s21.failTransient(errors.New("network down"))
	_, err := ValidateAndStore(ctx, store, reverseCipher{}, s21, 100, "alice", "pw", time.Now())
	if !errors.Is(err, ErrAuthUnavailable) {
		t.Fatalf("want ErrAuthUnavailable, got %v", err)
	}
}
