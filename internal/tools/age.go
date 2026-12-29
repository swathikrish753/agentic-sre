package tools

import (
	"fmt"
	"time"
)

// ago turns a time into "45s ago", "3m ago", "2h ago" or "5d ago", like kubectl's AGE column.
// Without it the model can't tell a crash from 2 minutes ago from one 3 hours ago.
func ago(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}
