package workflow

// This file holds the sentence of the notification of "stop agent starts".
// It is pure: quota.go sends the notification.

import (
	"fmt"

	"github.com/cloveclovedev/cumin-works/internal/quota"
)

// limitReason is the sentence for a window that stops the agent starts.
// limitReset says that a limit reset is there: the weekly sentence then
// tells to use it (CWK-LIMIT-015).
func limitReason(window quota.Name, limitReset bool) string {
	if window == quota.Weekly && limitReset {
		return "The weekly quota window reached its limit while a limit reset is there. Use the limit reset before it expires, then run the command cumin quota reset remove. cumin starts no agent until the window resets or the limit reset is used and removed. The agent runs that are going on end as usual."
	}
	if window == quota.Weekly {
		return "The weekly quota window reached its pace limit. cumin starts no agent until the pace limit rises above the usage or the window resets. The agent runs that are going on end as usual."
	}
	return fmt.Sprintf("The %s quota window reached its limit. cumin starts no agent until the window resets or the command cumin quota allow runs. The agent runs that are going on end as usual.", window)
}
