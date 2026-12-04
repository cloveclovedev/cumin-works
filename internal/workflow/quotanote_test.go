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
	reason := limitReason(quota.FiveHour)
	if strings.Contains(reason, "time band") {
		t.Errorf("the 5h reason names a time band: %q", reason)
	}
	if !strings.Contains(reason, "until the window resets or the command cumin quota allow runs") {
		t.Errorf("the 5h reason does not name the reset and the allowance: %q", reason)
	}
}
