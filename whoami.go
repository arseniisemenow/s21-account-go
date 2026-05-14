package s21account

import (
	"fmt"
	"strings"
	"time"
)

// RenderWhoami produces the human-readable /whoami body for a logged-in
// user's account row. Three sections:
//
//   1) Identity line: "You're logged in as <login> (<campus>).".
//   2) Usage line: "Last used: 4 minutes ago." or "Not used yet.".
//   3) Health line: "Creds healthy." or a description of the failure run
//      and how long until auto-logout.
func RenderWhoami(a S21Account, now time.Time) string {
	var b strings.Builder
	if a.CampusName != "" {
		fmt.Fprintf(&b, "You're logged in as %s (%s).\n", a.S21Login, a.CampusName)
	} else {
		fmt.Fprintf(&b, "You're logged in as %s.\n", a.S21Login)
	}
	if a.LastUsedAt == nil {
		b.WriteString("Last used: never.\n")
	} else {
		fmt.Fprintf(&b, "Last used: %s ago.\n", formatRelative(now.Sub(*a.LastUsedAt)))
	}
	if a.S21CredsFailedAt == nil {
		b.WriteString("Creds healthy.")
		return b.String()
	}
	elapsed := now.Sub(*a.S21CredsFailedAt)
	remaining := AutoLogoutAfter - elapsed
	if remaining <= 0 {
		fmt.Fprintf(&b, "S21 rejected your stored credentials %s ago — you should be auto-logged-out on the next cron tick. Re-/login when you have working creds.",
			formatRelative(elapsed))
	} else {
		fmt.Fprintf(&b, "S21 rejected your stored credentials %s ago. You'll be auto-logged-out in %s unless you re-/login.",
			formatRelative(elapsed), formatRelative(remaining))
	}
	return b.String()
}

// formatRelative renders a positive duration as a human chunk: seconds /
// minutes / hours / days / "Nd Hh" past a day boundary. Always positive
// (callers responsible for the "ago"/"until" framing).
func formatRelative(d time.Duration) string {
	if d < time.Minute {
		return "less than a minute"
	}
	if d < time.Hour {
		mins := int(d / time.Minute)
		return pluralize(mins, "minute")
	}
	if d < 24*time.Hour {
		hours := int(d / time.Hour)
		return pluralize(hours, "hour")
	}
	days := int(d / (24 * time.Hour))
	hours := int((d % (24 * time.Hour)) / time.Hour)
	if hours == 0 {
		return pluralize(days, "day")
	}
	return fmt.Sprintf("%s %s", pluralize(days, "day"), pluralize(hours, "hour"))
}

func pluralize(n int, unit string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", unit)
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
