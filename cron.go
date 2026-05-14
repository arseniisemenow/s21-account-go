package s21account

import (
	"errors"
	"fmt"
	"time"
)

// Warning cadence. The cron sends a DM at the moment of first failure,
// then again as elapsed-time crosses these milestones. At AutoLogoutAfter
// the row is deleted and a final DM is sent.
var WarningMilestones = []time.Duration{
	24 * time.Hour,     // 1d
	3 * 24 * time.Hour, // 3d
	6 * 24 * time.Hour, // 6d
}

// AutoLogoutAfter is how long S21 must reject a row's creds before the
// cron auto-logs the user out (deletes the row).
const AutoLogoutAfter = 7 * 24 * time.Hour

// Decision is the cron's recommended action for one row this tick. Returned
// by ApplyAuthResult as a pure value; the per-bot wrapper translates this
// into store writes + messenger DMs.
type Decision struct {
	// UpdatedAccount is the row state the bot should Upsert when
	// PersistUpdate is true. Reflects any markers / LastUsedAt changes.
	UpdatedAccount S21Account
	// PersistUpdate is true when UpdatedAccount differs from input.
	PersistUpdate bool
	// WarningDM, when non-empty, is the DM body the bot should send to the
	// account holder.
	WarningDM string
	// Logout, when true, means the bot should Delete this row AND send the
	// LogoutDM (which will be non-empty).
	Logout   bool
	LogoutDM string
}

// ApplyAuthResult is the pure-function brain for the per-row cron loop.
// Given an account and the outcome of probing its creds against S21 at
// `now`, it returns the recommended Decision.
//
// authErr semantics:
//   - nil: S21 accepted the creds. Decision clears failure markers (if any),
//     updates LastUsedAt, and asks for an Upsert.
//   - ErrInvalidCredentials: S21 rejected. Decision sets / advances failure
//     markers, may include a WarningDM, may set Logout if the 7-day
//     deadline has passed.
//   - any other error: treated as transient (S21 outage etc). Decision is
//     a no-op.
func ApplyAuthResult(a S21Account, authErr error, now time.Time) Decision {
	switch {
	case authErr == nil:
		// Healthy. Clear markers if previously failing.
		updated := a
		usedAt := now.UTC()
		updated.LastUsedAt = &usedAt
		updated.UpdatedAt = now
		dirty := a.LastUsedAt == nil || !a.LastUsedAt.Equal(usedAt)
		if a.S21CredsFailedAt != nil || a.S21CredsLastWarnedAt != nil {
			updated.S21CredsFailedAt = nil
			updated.S21CredsLastWarnedAt = nil
			dirty = true
		}
		return Decision{UpdatedAccount: updated, PersistUpdate: dirty}

	case errors.Is(authErr, ErrInvalidCredentials):
		return applyCredsRejection(a, now)

	default:
		// Transient — no state change.
		return Decision{}
	}
}

func applyCredsRejection(a S21Account, now time.Time) Decision {
	// First failure of a fresh run.
	if a.S21CredsFailedAt == nil {
		updated := a
		t := now.UTC()
		updated.S21CredsFailedAt = &t
		updated.S21CredsLastWarnedAt = &t
		updated.UpdatedAt = now
		return Decision{
			UpdatedAccount: updated,
			PersistUpdate:  true,
			WarningDM:      firstFailureDM(a.S21Login),
		}
	}
	elapsed := now.Sub(*a.S21CredsFailedAt)
	if elapsed >= AutoLogoutAfter {
		return Decision{
			UpdatedAccount: a,
			Logout:         true,
			LogoutDM:       autoLogoutDM(a.S21Login, elapsed),
		}
	}
	if !milestoneDue(a, now) {
		return Decision{} // no-op tick
	}
	updated := a
	t := now.UTC()
	updated.S21CredsLastWarnedAt = &t
	updated.UpdatedAt = now
	return Decision{
		UpdatedAccount: updated,
		PersistUpdate:  true,
		WarningDM:      milestoneDM(a.S21Login, elapsed),
	}
}

// milestoneDue reports whether a warning DM is due for this tick.
// True when the largest crossed milestone is greater than the milestone
// the last warning was sent at.
func milestoneDue(a S21Account, now time.Time) bool {
	if a.S21CredsFailedAt == nil || a.S21CredsLastWarnedAt == nil {
		return true
	}
	elapsed := now.Sub(*a.S21CredsFailedAt)
	sinceWarn := a.S21CredsLastWarnedAt.Sub(*a.S21CredsFailedAt)
	for _, m := range WarningMilestones {
		if elapsed >= m && sinceWarn < m {
			return true
		}
	}
	return false
}

func firstFailureDM(login string) string {
	return fmt.Sprintf(
		"Heads up: S21 just rejected your stored credentials for login %q. "+
			"If your password changed, run /login to update. I'll DM you again at 1d / 3d / 6d if it stays broken; at 7d I'll log you out automatically.",
		login)
}

func milestoneDM(login string, elapsed time.Duration) string {
	return fmt.Sprintf(
		"S21 has rejected your stored credentials for %s now (login %q). "+
			"Please /login again, or I'll auto-log-you-out at the 7-day mark.",
		formatDuration(elapsed), login)
}

func autoLogoutDM(login string, elapsed time.Duration) string {
	return fmt.Sprintf(
		"S21 rejected your stored credentials for %s. I've logged you out (login %q). "+
			"Run /login any time to start them up again. "+
			"Any API keys you minted are unaffected.",
		formatDuration(elapsed), login)
}

// formatDuration renders an elapsed time as Nd Hh, trimmed for readability.
func formatDuration(d time.Duration) string {
	days := int(d / (24 * time.Hour))
	hours := int((d % (24 * time.Hour)) / time.Hour)
	switch {
	case days > 0 && hours > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case days > 0:
		return fmt.Sprintf("%dd", days)
	default:
		return fmt.Sprintf("%dh", hours)
	}
}
