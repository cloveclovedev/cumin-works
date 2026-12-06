package workflow

import (
	"strings"
	"testing"

	"github.com/cloveclovedev/cumin-works/internal/quota"
)

// CWK-LIMIT-006: the 5h window has one threshold and no time bands, so the
// notification of "stop agent starts" names only the reset and the
// allowance as ways to resume.
func TestTheFiveHourStopNotificationNamesNoTimeBand(t *testing.T) {
	reason := limitReason(quota.FiveHour, false)
	if strings.Contains(reason, "time band") {
		t.Errorf("the 5h reason names a time band: %q", reason)
	}
	if !strings.Contains(reason, "until the window resets or the command cumin quota allow runs") {
		t.Errorf("the 5h reason does not name the reset and the allowance: %q", reason)
	}
}

// CWK-LIMIT-015: while a limit reset is there, the weekly sentence tells to
// use it and to remove it after. Without a limit reset, the weekly sentence
// names the pace limit and no limit reset. No sentence holds a number.
func TestTheWeeklyStopNotificationTellsToUseTheLimitReset(t *testing.T) {
	withReset := limitReason(quota.Weekly, true)
	for _, want := range []string{"limit reset is there", "Use the limit reset before it expires", "cumin quota reset remove"} {
		if !strings.Contains(withReset, want) {
			t.Errorf("the weekly reason with a limit reset does not say %q: %q", want, withReset)
		}
	}
	without := limitReason(quota.Weekly, false)
	if strings.Contains(without, "limit reset") || !strings.Contains(without, "reached its pace limit") {
		t.Errorf("the weekly reason without a limit reset = %q, want the pace limit only", without)
	}
	if limitReason(quota.FiveHour, true) != limitReason(quota.FiveHour, false) {
		t.Error("a limit reset changes the 5h reason")
	}
	for _, reason := range []string{withReset, without} {
		if strings.ContainsAny(reason, "0123456789") {
			t.Errorf("the weekly reason holds a number: %q", reason)
		}
	}
}
