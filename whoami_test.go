package s21account

import (
	"strings"
	"testing"
	"time"
)

func TestRenderWhoami_HealthyWithCampus(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	used := now.Add(-4 * time.Minute)
	a := S21Account{
		S21Login:   "alice",
		CampusName: "21 Kazan",
		LastUsedAt: &used,
	}
	got := RenderWhoami(a, now)
	if !strings.Contains(got, "logged in as alice (21 Kazan)") {
		t.Errorf("missing identity line; got %q", got)
	}
	if !strings.Contains(got, "Last used: 4 minutes ago") {
		t.Errorf("missing usage line; got %q", got)
	}
	if !strings.Contains(got, "Creds healthy") {
		t.Errorf("missing health line; got %q", got)
	}
}

func TestRenderWhoami_NeverUsed(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	a := S21Account{S21Login: "alice", CampusName: "21 Kazan"}
	got := RenderWhoami(a, now)
	if !strings.Contains(got, "Last used: never") {
		t.Errorf("missing never-used line; got %q", got)
	}
}

func TestRenderWhoami_MarkedBadWithCountdown(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	failed := now.Add(-3 * 24 * time.Hour)
	a := S21Account{
		S21Login:         "alice",
		CampusName:       "21 Kazan",
		S21CredsFailedAt: &failed,
	}
	got := RenderWhoami(a, now)
	if !strings.Contains(got, "rejected") || !strings.Contains(got, "3 days") {
		t.Errorf("missing rejection age; got %q", got)
	}
	if !strings.Contains(got, "auto-logged-out in 4 days") {
		t.Errorf("missing countdown; got %q", got)
	}
}

func TestRenderWhoami_NoCampus(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	a := S21Account{S21Login: "alice"}
	got := RenderWhoami(a, now)
	if !strings.Contains(got, "logged in as alice.") {
		t.Errorf("missing identity line without campus; got %q", got)
	}
	if strings.Contains(got, "()") {
		t.Errorf("empty campus shouldn't produce empty parens; got %q", got)
	}
}
