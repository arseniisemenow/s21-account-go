package s21account

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestApplyAuthResult_HealthyTickClearsMarkers(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	failed := now.Add(-2 * time.Hour)
	a := S21Account{
		TelegramID:           100,
		S21Login:             "alice",
		S21CredsFailedAt:     &failed,
		S21CredsLastWarnedAt: &failed,
	}
	d := ApplyAuthResult(a, nil, now)
	if !d.PersistUpdate {
		t.Fatalf("recovery should request a persist")
	}
	if d.UpdatedAccount.S21CredsFailedAt != nil || d.UpdatedAccount.S21CredsLastWarnedAt != nil {
		t.Errorf("markers should be cleared; got failed=%v warned=%v",
			d.UpdatedAccount.S21CredsFailedAt, d.UpdatedAccount.S21CredsLastWarnedAt)
	}
	if d.UpdatedAccount.LastUsedAt == nil || !d.UpdatedAccount.LastUsedAt.Equal(now.UTC()) {
		t.Errorf("LastUsedAt should be set to now; got %v", d.UpdatedAccount.LastUsedAt)
	}
	if d.WarningDM != "" || d.Logout {
		t.Errorf("healthy tick should be silent; got DM=%q logout=%v", d.WarningDM, d.Logout)
	}
}

func TestApplyAuthResult_HealthyTickFromCleanStateIsLowFriction(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	a := S21Account{TelegramID: 100, S21Login: "alice"}
	d := ApplyAuthResult(a, nil, now)
	if !d.PersistUpdate {
		t.Errorf("LastUsedAt write should trigger persist on first probe")
	}
	if d.UpdatedAccount.LastUsedAt == nil {
		t.Errorf("LastUsedAt should be set; got nil")
	}
}

func TestApplyAuthResult_TransientErrorIsNoop(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	a := S21Account{TelegramID: 100, S21Login: "alice"}
	d := ApplyAuthResult(a, errors.New("upstream 502"), now)
	if d.PersistUpdate || d.WarningDM != "" || d.Logout {
		t.Errorf("transient error should be a no-op; got %+v", d)
	}
}

func TestApplyAuthResult_FirstFailureSetsMarkersAndFirstDM(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	a := S21Account{TelegramID: 100, S21Login: "alice"}
	d := ApplyAuthResult(a, ErrInvalidCredentials, now)
	if !d.PersistUpdate {
		t.Fatalf("first failure should request persist")
	}
	if d.UpdatedAccount.S21CredsFailedAt == nil || !d.UpdatedAccount.S21CredsFailedAt.Equal(now.UTC()) {
		t.Errorf("S21CredsFailedAt should be set to now")
	}
	if d.UpdatedAccount.S21CredsLastWarnedAt == nil || !d.UpdatedAccount.S21CredsLastWarnedAt.Equal(now.UTC()) {
		t.Errorf("S21CredsLastWarnedAt should be set to now")
	}
	if d.WarningDM == "" {
		t.Errorf("first failure should emit a DM")
	}
	if !strings.Contains(d.WarningDM, "alice") {
		t.Errorf("DM should mention login; got %q", d.WarningDM)
	}
	if d.Logout {
		t.Errorf("first failure shouldn't trigger logout")
	}
}

func TestApplyAuthResult_NoSpamWithinMilestone(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t0 := now.Add(-30 * time.Minute)
	a := S21Account{
		TelegramID:           100,
		S21Login:             "alice",
		S21CredsFailedAt:     &t0,
		S21CredsLastWarnedAt: &t0,
	}
	d := ApplyAuthResult(a, ErrInvalidCredentials, now)
	if d.WarningDM != "" {
		t.Errorf("no DM within 1d milestone; got %q", d.WarningDM)
	}
	if d.PersistUpdate {
		t.Errorf("no state change within milestone")
	}
}

func TestApplyAuthResult_MilestonesFireOnceEach(t *testing.T) {
	failedAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, m := range WarningMilestones {
		now := failedAt.Add(m + time.Minute)
		warnedBefore := failedAt
		a := S21Account{
			TelegramID:           100,
			S21Login:             "alice",
			S21CredsFailedAt:     &failedAt,
			S21CredsLastWarnedAt: &warnedBefore,
		}
		d := ApplyAuthResult(a, ErrInvalidCredentials, now)
		if d.WarningDM == "" {
			t.Errorf("milestone %s: expected a DM", m)
			continue
		}
		if !d.PersistUpdate || d.UpdatedAccount.S21CredsLastWarnedAt == nil ||
			!d.UpdatedAccount.S21CredsLastWarnedAt.Equal(now.UTC()) {
			t.Errorf("milestone %s: last_warned_at should advance to now; got %v",
				m, d.UpdatedAccount.S21CredsLastWarnedAt)
		}
	}
}

func TestApplyAuthResult_AutoLogoutAt7Days(t *testing.T) {
	failedAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	now := failedAt.Add(AutoLogoutAfter + time.Minute)
	warned := failedAt
	a := S21Account{
		TelegramID:           100,
		S21Login:             "alice",
		S21CredsFailedAt:     &failedAt,
		S21CredsLastWarnedAt: &warned,
	}
	d := ApplyAuthResult(a, ErrInvalidCredentials, now)
	if !d.Logout {
		t.Fatalf("7d should trigger auto-logout")
	}
	if d.LogoutDM == "" {
		t.Errorf("auto-logout should emit a DM")
	}
	if !strings.Contains(d.LogoutDM, "alice") {
		t.Errorf("LogoutDM should mention login; got %q", d.LogoutDM)
	}
}
