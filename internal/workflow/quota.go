package workflow

// This file applies "stop agent starts" and "resume agent starts" of
// issue-states.md: before every start of an agent, and at the end of each
// agent run, the quota usage decides whether cumin goes on starting agents;
// while agent starts are stopped, the stored usage decides when to try
// again. A stored usage that is new enough decides a start without a
// minimal run. The limits are the pure rules of internal/quota.
// docs/ja/designs/usage-limits/index.md records the design; the minimal
// run that reads the usage is in internal/agent.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/agent"
	"github.com/cloveclovedev/cumin-works/internal/core/config"
	"github.com/cloveclovedev/cumin-works/internal/core/state"
	"github.com/cloveclovedev/cumin-works/internal/notify"
	"github.com/cloveclovedev/cumin-works/internal/platform/github"
	"github.com/cloveclovedev/cumin-works/internal/quota"
)

// quotaNotices keeps cumin from sending the same notification of "stop agent
// starts" twice. It lives in memory: a restart may send one more, and the
// state file holds nothing for it
// (docs/ja/designs/usage-limits/notifications.md, on duplicate
// notifications).
type quotaNotices struct {
	// told holds the windows that cumin notified about since agent starts last
	// resumed.
	told map[quota.Name]bool
	// resetTold is the expiry of the limit reset that cumin notified in
	// the sentence of the weekly stop (CWK-LIMIT-015), and zero for none.
	// It holds for one registration: a decision without a limit reset or
	// with the weekly window below its limit clears it, and a new expiry
	// is a new registration. It is apart from told, so that a notification
	// of the weekly stop before the registration does not silence it.
	resetTold time.Time
	// unreadTold says that cumin notified that the usage was not read,
	// since the last read that succeeded.
	unreadTold bool
	// allowanceWarning is the last reason why the allowance file was not
	// read, so that the same reason is logged once.
	allowanceWarning string
	// limitResetWarning is the last reason why the limit reset file was
	// not read, so that the same reason is logged once.
	limitResetWarning string
}

// causeUnread is the cause of a stop when the usage was not read. The
// other causes are the names of the windows (quota.FiveHour, quota.Weekly).
const causeUnread = state.CauseUnread

// stopCauses holds the causes that stop the agent starts now, apart from
// the marks of the notifications, so that cumin logs once when a cause
// begins and once when it ends (CWK-LIMIT-012). It lives in memory: a
// restart logs a cause that goes on once more.
type stopCauses map[string]bool

// decideStopCauses takes the windows that stop the agent starts in a
// decision from a usage that cumin read at readAt. When read is true, the
// usage was just read or kept, so the cause unread ends too; a decision
// from the stored usage alone keeps it. A decision from a usage that is
// older than the last one changes nothing, so that a poll and the end of
// a run that decide together never undo the newer causes. It reports the
// causes that begin and the causes that end, in a fixed order.
func (s *Service) decideStopCauses(stopped []quota.Name, readAt time.Time, read bool) (begun, ended []string) {
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	if readAt.Before(s.quotaStopsReadAt) {
		return nil, nil
	}
	s.quotaStopsReadAt = readAt
	now := map[string]bool{}
	for _, window := range stopped {
		now[string(window)] = true
	}
	if !read && s.quotaStops[causeUnread] {
		now[causeUnread] = true
	}
	for _, cause := range []string{string(quota.FiveHour), string(quota.Weekly), causeUnread} {
		switch {
		case now[cause] && !s.quotaStops[cause]:
			begun = append(begun, cause)
		case !now[cause] && s.quotaStops[cause]:
			ended = append(ended, cause)
		}
	}
	s.quotaStops = now
	return begun, ended
}

// beginUnreadCause adds the cause unread after a read that failed, and
// reports whether the cause begins now. The windows keep their causes: a
// read that fails decides nothing about them.
func (s *Service) beginUnreadCause() bool {
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	if s.quotaStops[causeUnread] {
		return false
	}
	if s.quotaStops == nil {
		s.quotaStops = stopCauses{}
	}
	s.quotaStops[causeUnread] = true
	return true
}

// logResumes writes one info line of "resume agent starts" for each cause
// that ended. The lines hold no usage number.
func logResumes(log *slog.Logger, ended []string, fields ...any) {
	for _, cause := range ended {
		// The messages give no reason: an allowance also ends the 5h
		// cause, and a window can still stop the start after a read.
		message := "resume agent starts: the quota window no longer stops the start"
		if cause == causeUnread {
			message = "resume agent starts: the quota usage was read again"
		}
		log.Info(message, append([]any{"cause", cause}, fields...)...)
	}
}

// logStops writes one info line of "stop agent starts" for each cause that
// began, and one debug line when only causes that go on stop the start.
func logStops(ctx context.Context, log *slog.Logger, message string, begun []string, fields ...any) {
	if len(begun) == 0 {
		log.Log(ctx, slog.LevelDebug, message, fields...)
		return
	}
	for _, cause := range begun {
		log.Info(message, append([]any{"cause", cause}, fields...)...)
	}
}

// noteQuotaUnread records that the read of the usage failed in this poll.
// The later requests of the poll wait without a new minimal run, which
// would fail the same way, until the next poll reads again
// (forgetQuotaUnread).
func (s *Service) noteQuotaUnread() {
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	s.quotaUnread = true
}

// forgetQuotaUnread takes back the mark at the start of a poll, once for
// all repositories.
func (s *Service) forgetQuotaUnread() {
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	s.quotaUnread = false
}

// quotaUnreadInPoll says whether the read of the usage failed in this
// poll.
func (s *Service) quotaUnreadInPoll() bool {
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	return s.quotaUnread
}

// now is the time of the quota decisions. Tests set Service.Now.
func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// quotaAllowsStart is the quota part of the one check before every start
// of an agent (permitStart, its only caller): the usage decides against
// the limits. A stored usage that is new enough (quota.Fresh) decides
// without a minimal run; an older or missing one costs one minimal run
// that reads the usage again. A read that fails is kept for the rest of
// the poll, so the later requests of that poll wait with no minimal run.
// It runs before the label change and before
// the count of the request, so that a stopped start leaves the issue as it
// was and a later poll decides again.
//
// It reports false when the agent must not start: the usage was not read,
// or a window is at or above its limit. cumin notifies once for each
// cause, until agent starts resume. With false, it reports the causes of
// this stop (5h, weekly, unread), for the stopped time (CWK-LIMIT-011).
func (s *Service) quotaAllowsStart(ctx context.Context, log *slog.Logger, request string, role config.Role, target Target, number int) (bool, []string) {
	if s.Agents == nil {
		log.Error("stop agent starts: no agent service is configured; the quota usage was not read", "request", request)
		return false, nil
	}
	// The time of the last removal of the limit reset is read once for
	// this check, with the fields of the request ("read after the
	// removal").
	removedAt := s.removedAt(log.With("request", request))
	// A stored usage that is new enough decides, with no minimal run.
	if usage, readAt, fresh := s.freshUsage(removedAt); fresh {
		log.Debug("the stored quota usage is new enough; no minimal run", "request", request)
		return s.usageAllowsStart(ctx, log, request, target, number, usage, readAt)
	}
	// While the stored usage stops the agent starts, no minimal run happens
	// before the next try time. Usage only rises until a reset, so no
	// earlier read could pass.
	if next, waiting := s.nextTry(removedAt); waiting {
		// After a restart, the causes in memory are empty: the stored
		// usage gives them, so that the stop and the resume are logged.
		causes := s.storedStopCauses(ctx, log, request, target, number, next)
		log.Debug("agent starts stopped: the request waits for the next try time", "request", request, "next_try", next)
		return false, causes
	}
	// One failed read is enough for one poll: a new minimal run would fail
	// the same way. The first failure already sent a notification.
	if s.quotaUnreadInPoll() {
		log.Debug("agent starts stopped: the quota usage was not read in this poll; no minimal run", "request", request)
		return false, []string{causeUnread}
	}
	read, err := s.Agents.ReadQuota(ctx, role)
	if err != nil {
		s.noteQuotaUnread()
		var notRead *agent.QuotaNotRead
		reason := err.Error()
		var cliFields []any
		if errors.As(err, &notRead) {
			reason = notRead.Reason
			// The exit code and the safe text of the CLI go to the log
			// only, never to the notification.
			cliFields = notRead.LogFields()
		}
		// A cause that begins is an info line; a later failure of the same
		// cause is a debug line.
		var begun []string
		if s.beginUnreadCause() {
			begun = append(begun, causeUnread)
		}
		logStops(ctx, log, "stop agent starts: the quota usage was not read", begun, append([]any{"request", request, "reason", reason}, cliFields...)...)
		s.quotaMu.Lock()
		tell := !s.quota.unreadTold
		s.quota.unreadTold = true
		s.quotaMu.Unlock()
		if tell && !s.notifyQuota(ctx, log, target, number,
			"The quota usage was not read before the start of an agent ("+reason+"). cumin starts no agent until a read succeeds.") {
			// The channel failed: the next poll tries again.
			s.quotaMu.Lock()
			s.quota.unreadTold = false
			s.quotaMu.Unlock()
		}
		return false, []string{causeUnread}
	}
	usage, readAt := s.keepUsage(log, read)
	return s.usageAllowsStart(ctx, log, request, target, number, usage, readAt)
}

// storedStopCauses decides the causes from the stored usage while the
// request waits for the next try time. A cause that begins here, as after
// a restart, is one info line; the causes that go on log nothing more. A
// weekly stop while a limit reset is there sends the notification of the
// limit reset when cumin has not sent it yet (CWK-LIMIT-015): a
// registration after the weekly stop makes no new read before the weekly
// reset. The other notifications wait for a read. It returns the windows
// that stop the start.
func (s *Service) storedStopCauses(ctx context.Context, log *slog.Logger, request string, target Target, number int, next time.Time) []string {
	stored, ok := s.State.Quota()
	if !ok {
		return nil
	}
	decision := quota.Decide(quota.StoredUsage(stored), s.quotaSettings(), s.allowance(log), s.now())
	begun, ended := s.decideStopCauses(decision.Stopped, stored.ReadAt, false)
	logResumes(log, ended, "request", request)
	if len(begun) > 0 {
		logStops(ctx, log, "stop agent starts: the quota limit is reached", begun, "request", request, "windows", decision.Stopped, "next_try", next)
	}
	if decision.LimitReset && slices.Contains(decision.Stopped, quota.Weekly) {
		s.tellQuotaWindow(ctx, log, target, number, quota.Weekly, true)
	} else {
		s.quotaMu.Lock()
		s.quota.resetTold = time.Time{}
		s.quotaMu.Unlock()
	}
	return windowCauses(decision.Stopped)
}

// windowCauses returns the causes of the windows that stop a start.
func windowCauses(stopped []quota.Name) []string {
	causes := make([]string, 0, len(stopped))
	for _, window := range stopped {
		causes = append(causes, string(window))
	}
	return causes
}

// readBeforeReset is "read before the reset" (CWK-LIMIT-010): in the
// quota.ReadBeforeReset before the weekly reset of the stored usage,
// moved forward by whole weeks when it has passed, the
// poll reads the usage once, with no agent to start and while the starts
// wait for the next try time too. A read that succeeds is kept as every
// other read (keepUsage), so the record of the week gets it. A read that
// fails is logged only: it stops no start and sends no notification, and
// cumin does not try again before this reset.
func (s *Service) readBeforeReset(ctx context.Context) {
	if s.Agents == nil {
		return
	}
	stored, ok := s.State.Quota()
	if !ok {
		return
	}
	reset, read := quota.ReadsBeforeReset(quota.StoredUsage(stored).Weekly.ResetsAt, stored.ReadAt, s.now())
	if !read {
		return
	}
	s.quotaMu.Lock()
	tried := s.readBeforeResetTried.Equal(reset)
	s.readBeforeResetTried = reset
	s.quotaMu.Unlock()
	if tried {
		return
	}
	log := s.logger()
	usage, err := s.Agents.ReadQuota(ctx, config.RolePlanner)
	if err != nil {
		if ctx.Err() != nil {
			// The stop of cumin ended the read: it was not a try.
			s.quotaMu.Lock()
			s.readBeforeResetTried = time.Time{}
			s.quotaMu.Unlock()
		}
		var notRead *agent.QuotaNotRead
		reason := err.Error()
		var cliFields []any
		if errors.As(err, &notRead) {
			reason = notRead.Reason
			cliFields = notRead.LogFields()
		}
		log.Info("read before the reset: the quota usage was not read", append([]any{"reason", reason}, cliFields...)...)
		return
	}
	log.Debug("read before the reset: the quota usage was read", "weekly_reset", reset)
	s.keepUsage(log, usage)
}

// usageAllowsStart decides one start from a usage, stored or just read. At
// a limit, cumin notifies once for each window. A cause that begins or
// ends is an info line; a stop by causes that go on is a debug line. With
// false, it reports the windows that stop the start.
func (s *Service) usageAllowsStart(ctx context.Context, log *slog.Logger, request string, target Target, number int, usage quota.Usage, readAt time.Time) (bool, []string) {
	decision := s.decideQuota(log, usage)
	begun, ended := s.decideStopCauses(decision.Stopped, readAt, true)
	logResumes(log, ended, "request", request)
	if decision.Allows() {
		return true, nil
	}
	next, _ := quota.NextTry(usage, s.quotaSettings(), s.allowance(log), s.now())
	logStops(ctx, log, "stop agent starts: the quota limit is reached", begun, "request", request, "windows", decision.Stopped, "next_try", next)
	s.tellQuotaLimit(ctx, log, target, number, decision)
	return false, windowCauses(decision.Stopped)
}

// freshUsage returns the stored usage and its read time when cumin read
// it a short time ago (quota.Fresh), so that a start decides from it
// without a minimal run. A usage from before the last removal of the
// limit reset at removedAt is never new enough ("read after the removal",
// quota.ReadBeforeRemoval).
func (s *Service) freshUsage(removedAt time.Time) (quota.Usage, time.Time, bool) {
	stored, ok := s.State.Quota()
	now := s.now()
	if !ok || !quota.Fresh(stored.ReadAt, now, s.quotaSettings().ReadInterval) ||
		quota.ReadBeforeRemoval(stored.ReadAt, removedAt, now) {
		return quota.Usage{}, time.Time{}, false
	}
	return quota.StoredUsage(stored), stored.ReadAt, true
}

// quotaAfterRun applies "stop agent starts" at the end of an agent run: the
// usage that the run reported decides whether agent starts stop now, before
// the next start decides. The run itself is done; nothing else changes.
func (s *Service) quotaAfterRun(ctx context.Context, log *slog.Logger, target Target, number int, run *agent.Run) {
	if run == nil || !run.QuotaRead {
		return
	}
	usage, readAt := s.keepUsage(log, run.Quota)
	decision := s.decideQuota(log, usage)
	begun, ended := s.decideStopCauses(decision.Stopped, readAt, true)
	logResumes(log, ended)
	if decision.Allows() {
		return
	}
	logStops(ctx, log, "stop agent starts: the quota limit is reached at the end of a run", begun, "windows", decision.Stopped)
	s.tellQuotaLimit(ctx, log, target, number, decision)
}

// keepUsage stores a usage that was read, ends the silence after an unread
// usage, and returns the usage that the state now holds, which the caller
// decides from, with its read time. The lock covers the read and the write of the state, so
// that two runs that end together do not lose a reading: a later read that fails is a new failure. A state that
// cannot be saved costs only a minimal run after a restart.
func (s *Service) keepUsage(log *slog.Logger, read agent.QuotaUsage) (quota.Usage, time.Time) {
	// The limit reset file is read before the lock: allowance takes quotaMu
	// for its warning.
	limitReset := s.limitReset(log)
	removedAt := limitReset.RemovedAt
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	s.quota.unreadTold = false
	// Runs that overlap can end in any order, so each window keeps the
	// newer of the stored reading and this one. An older reading never
	// makes the next try time earlier.
	usage := toUsage(read)
	readAt := read.ReadAt
	now := s.now()
	if readAt.IsZero() {
		readAt = now
	}
	stored, ok := s.State.Quota()
	// "read after the removal" (CWK-LIMIT-013): the limit reset brought
	// the weekly usage back to 0. A reading from after the last removal
	// replaces a stored usage from before it, also a higher one in the
	// same window. A reading from before the removal that comes in after
	// the replacement changes no window.
	storedBefore := ok && quota.ReadBeforeRemoval(stored.ReadAt, removedAt, now)
	readBefore := quota.ReadBeforeRemoval(readAt, removedAt, now)
	switch {
	case storedBefore && !readBefore:
		log.Debug("read after the removal: the stored quota usage is replaced")
		ok = false
	case ok && !storedBefore && readBefore:
		log.Debug("read after the removal: a quota reading from before the removal is ignored")
		usage = quota.StoredUsage(stored)
	}
	if ok {
		// A reading that came in late keeps the later time: the kept
		// values are never older than the stored time says.
		if stored.ReadAt.After(readAt) {
			readAt = stored.ReadAt
		}
		kept := quota.StoredUsage(stored)
		usage.FiveHour = quota.Newer(usage.FiveHour, kept.FiveHour)
		usage.Weekly = quota.Newer(usage.Weekly, kept.Weekly)
	}
	err := s.State.SetQuota(quota.ToStored(usage, readAt))
	if err != nil {
		log.Error("the quota usage was not kept", "error", err.Error())
	}
	s.keepWeek(log, read, limitReset.ExpiresAt)
	return usage, readAt
}

// keepWeek updates the record of the week with one read of the usage
// (CWK-LIMIT-009, one record for each week). The rule of the week is
// state.AddWeekRead. The records live in memory after the first read of
// the file. A file that cannot be read is an empty list with one warning;
// a failed write is logged and stops no start. The record notes a limit
// reset when the read is before limitResetUntil, the expiry of the
// registered limit reset. The caller holds quotaMu.
func (s *Service) keepWeek(log *slog.Logger, read agent.QuotaUsage, limitResetUntil time.Time) {
	if s.WeeksPath == "" || read.Weekly.ResetsAt.IsZero() {
		return
	}
	s.loadWeeks(log)
	// The record keeps the time of this read, so that a read that came in
	// late goes to the record of its week (state.AddWeekRead).
	readAt := read.ReadAt
	if readAt.IsZero() {
		readAt = s.now()
	}
	*s.weeks = state.AddWeekRead(*s.weeks, state.WeekRecord{
		ResetsAt:    read.Weekly.ResetsAt,
		Utilization: read.Weekly.Utilization,
		ReadAt:      readAt,
		Target:      s.quotaSettings().Weekly.Target,
		LimitReset:  readAt.Before(limitResetUntil),
	})
	if err := state.WriteWeeks(s.WeeksPath, *s.weeks); err != nil {
		log.Error("the week record was not kept", "path", s.WeeksPath, "error", err.Error())
	}
}

// StoppedPoll is what the end of one poll notes for the stopped time
// (CWK-LIMIT-011, time for each cause). It lives in memory: the first poll
// after a start of cumin adds no time.
type StoppedPoll struct {
	// At is the end of the poll.
	At time.Time
	// Causes are the causes that the notes held at the end of the poll.
	Causes map[string]bool
}

// stoppedStepLimit is how many poll intervals a step of the stopped time
// may last. A longer step, as after a sleep of the Host, adds nothing.
const stoppedStepLimit = 3

// StoppedStep is the rule of one step of the stopped time at the end of a
// poll (CWK-LIMIT-011, time for each cause). before is what the end of the
// poll before noted, and now what the end of this poll notes. It returns
// the causes that both polls note, in a fixed order, and the time since the
// end of the poll before. It returns no cause at the first poll after a
// start of cumin (before.At is zero), for a step back of the clock, and for
// a step longer than stoppedStepLimit poll intervals. A poll interval of 0
// sets no such limit.
func StoppedStep(before, now StoppedPoll, pollInterval time.Duration) ([]string, time.Duration) {
	if before.At.IsZero() {
		return nil, 0
	}
	step := now.At.Sub(before.At)
	if step <= 0 || (pollInterval > 0 && step > stoppedStepLimit*pollInterval) {
		return nil, 0
	}
	var both []string
	for _, cause := range []string{string(quota.FiveHour), string(quota.Weekly), causeUnread} {
		if now.Causes[cause] && before.Causes[cause] {
			both = append(both, cause)
		}
	}
	if len(both) == 0 {
		return nil, 0
	}
	return both, step
}

// addStoppedTime applies the stopped time at the end of each poll
// (CWK-LIMIT-011, time for each cause). It notes the causes of every
// repository (noteStopCauses), and adds the step that StoppedStep decides
// to the record of the week (state.AddStoppedTime). A failed write is
// logged and stops no start.
func (s *Service) addStoppedTime(log *slog.Logger) {
	now := StoppedPoll{At: s.now(), Causes: map[string]bool{}}
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	for _, noted := range s.stopNotes {
		for cause := range noted {
			now.Causes[cause] = true
		}
	}
	before := s.stoppedPoll
	s.stoppedPoll = now
	causes, step := StoppedStep(before, now, s.PollInterval)
	if len(causes) == 0 || s.WeeksPath == "" {
		return
	}
	s.loadWeeks(log)
	if len(*s.weeks) == 0 {
		return
	}
	*s.weeks = state.AddStoppedTime(*s.weeks, now.At, causes, step)
	if err := state.WriteWeeks(s.WeeksPath, *s.weeks); err != nil {
		log.Error("the stopped time was not kept", "path", s.WeeksPath, "error", err.Error())
	}
}

// loadWeeks reads the week record file once in a run of cumin. A file
// that cannot be read is an empty list with one warning. The caller holds
// quotaMu.
func (s *Service) loadWeeks(log *slog.Logger) {
	if s.weeks != nil {
		return
	}
	weeks, err := state.ReadWeeks(s.WeeksPath)
	if err != nil {
		log.Warn("the week record file was not read; cumin starts an empty list", "path", s.WeeksPath, "error", err.Error())
	}
	s.weeks = &weeks
}

// nextTry reports the next try time while the stored usage stops the
// agent starts, and false when a start may read the usage now. A usage
// from before the last removal of the limit reset at removedAt sets no
// next try time ("read after the removal", quota.ReadBeforeRemoval): the
// start reads the usage now.
func (s *Service) nextTry(removedAt time.Time) (time.Time, bool) {
	stored, ok := s.State.Quota()
	if !ok {
		return time.Time{}, false
	}
	now := s.now()
	if quota.ReadBeforeRemoval(stored.ReadAt, removedAt, now) {
		return time.Time{}, false
	}
	next, stopped := quota.NextTry(quota.StoredUsage(stored), s.quotaSettings(), s.allowance(s.logger()), now)
	if !stopped || !now.Before(next) {
		return time.Time{}, false
	}
	return next, true
}

// allowance reads the allowance file that `cumin quota allow` writes ("resume
// agent starts") and the limit reset file that `cumin quota reset add`
// writes (CWK-LIMIT-014).
// cumin reads them at every check, so that a new registration counts at the
// next poll. A file that cannot be read is no registration, with one warning
// that names the path, until the reason changes.
func (s *Service) allowance(log *slog.Logger) quota.Allowance {
	return s.allowanceWith(log, s.limitReset(log))
}

// allowanceWith is allowance with a limit reset file that the caller has
// already read, so that one check reads the file once.
func (s *Service) allowanceWith(log *slog.Logger, limitReset state.LimitReset) quota.Allowance {
	var allowance quota.Allowance
	if s.AllowancePath != "" {
		read, err := state.ReadAllowance(s.AllowancePath)
		if s.warnOnce(&s.quota.allowanceWarning, err) {
			log.Warn("the allowance file was not read; cumin goes on without an allowance", "path", s.AllowancePath, "error", err.Error())
		}
		allowance.FiveHourUntil = read.FiveHourUntil
	}
	allowance.WeeklyUntil = limitReset.ExpiresAt
	return allowance
}

// removedAt is the time of the last removal of the limit reset that
// `cumin quota reset remove` writes (CWK-LIMIT-013, "read after the
// removal"), and zero for no removal. cumin reads the file at every check, as for allowance, so that
// the rule holds after a restart.
func (s *Service) removedAt(log *slog.Logger) time.Time {
	return s.limitReset(log).RemovedAt
}

// limitReset reads the limit reset file. A file that cannot be read is no
// registration and no removal, with one warning that names the path,
// until the reason changes.
func (s *Service) limitReset(log *slog.Logger) state.LimitReset {
	if s.LimitResetPath == "" {
		return state.LimitReset{}
	}
	read, err := state.ReadLimitReset(s.LimitResetPath)
	if s.warnOnce(&s.quota.limitResetWarning, err) {
		log.Warn("the limit reset file was not read; cumin goes on without a limit reset", "path", s.LimitResetPath, "error", err.Error())
	}
	return read
}

// warnOnce keeps the reason of err in last, and reports whether the reason
// is new, so that the same reason is logged once.
func (s *Service) warnOnce(last *string, err error) bool {
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	if err == nil {
		*last = ""
		return false
	}
	warn := err.Error() != *last
	*last = err.Error()
	return warn
}

func (s *Service) quotaSettings() config.QuotaSettings {
	if s.Settings == nil {
		return config.QuotaSettings{}
	}
	return s.Settings.Quota
}

// decideQuota applies the limits of the Host settings to one usage. The
// numbers go to the debug log only (docs/ja/designs/usage-limits/index.md).
func (s *Service) decideQuota(log *slog.Logger, usage quota.Usage) quota.Decision {
	decision := quota.Decide(usage, s.quotaSettings(), s.allowance(log), s.now())
	s.forgetResumedWindows(decision)
	log.Debug("quota usage",
		"five_hour_utilization", usage.FiveHour.Utilization, "five_hour_limit", decision.FiveHourLimit,
		"weekly_utilization", usage.Weekly.Utilization, "weekly_limit", decision.WeeklyLimit)
	return decision
}

// forgetResumedWindows takes back the mark of each window that is below its
// limit in this read. A window that stops again later is a new stop, and
// cumin notifies about it again, whatever the other window does.
func (s *Service) forgetResumedWindows(decision quota.Decision) {
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	for window := range s.quota.told {
		if !slices.Contains(decision.Stopped, window) {
			delete(s.quota.told, window)
		}
	}
	if !decision.LimitReset || !slices.Contains(decision.Stopped, quota.Weekly) {
		s.quota.resetTold = time.Time{}
	}
}

// tellQuotaLimit notifies once for each window that stops the
// agent starts, until agent starts resume.
func (s *Service) tellQuotaLimit(ctx context.Context, log *slog.Logger, target Target, number int, decision quota.Decision) {
	for _, window := range decision.Stopped {
		s.tellQuotaWindow(ctx, log, target, number, window, decision.LimitReset && window == quota.Weekly)
	}
}

// tellQuotaWindow notifies once that window stops the agent starts. With
// limitReset, the weekly stop has a mark of its own (resetTold, the expiry
// that cumin notified), and the notification tells to use the limit reset
// (CWK-LIMIT-015), once for each registration. It also sets
// the mark of the window, so that the expiry of the limit reset during the
// same stop sends nothing more. The marks are set before the send, so that
// a poll and the end of a run never send the same notification twice, and
// taken back when the channel fails, so that a later check tries again.
func (s *Service) tellQuotaWindow(ctx context.Context, log *slog.Logger, target Target, number int, window quota.Name, limitReset bool) {
	// The limit reset file is read before the lock: limitReset takes
	// quotaMu for its warning.
	var expiry time.Time
	if limitReset {
		expiry = s.limitReset(log).ExpiresAt
	}
	s.quotaMu.Lock()
	if s.quota.told == nil {
		s.quota.told = map[quota.Name]bool{}
	}
	toldBefore := s.quota.told[window]
	resetBefore := s.quota.resetTold
	tell := !toldBefore
	if limitReset {
		tell = !expiry.Equal(resetBefore)
		s.quota.resetTold = expiry
	}
	s.quota.told[window] = true
	s.quotaMu.Unlock()
	if tell && !s.notifyQuota(ctx, log, target, number, limitReason(window, limitReset)) {
		s.quotaMu.Lock()
		if limitReset {
			s.quota.resetTold = resetBefore
		}
		if !toldBefore {
			delete(s.quota.told, window)
		}
		s.quotaMu.Unlock()
	}
}

// notifyQuota sends one notification of "stop agent starts". The quota belongs to the account
// of the Host, and the marks against a second notification are shared by
// every repository, so the Host setting decides, as for a poll that keeps
// failing. A repository that turns its notifications off would otherwise
// silence the stop for every repository. The issue whose start or run met the limit is the link. It
// reports false when the channel failed.
func (s *Service) notifyQuota(ctx context.Context, log *slog.Logger, target Target, number int, reason string) bool {
	return s.notify(ctx, log, discordEnabled(s.Settings), notify.Notification{
		Action:     string(ActionStopAgentStarts),
		Reason:     reason,
		Repository: target.Repository.String(),
		Subject:    fmt.Sprintf("issue #%d", number),
		Link:       github.IssueURL(target.Repository.Owner, target.Repository.Name, number),
	})
}

func toUsage(read agent.QuotaUsage) quota.Usage {
	return quota.Usage{
		FiveHour: quota.Window{Utilization: read.FiveHour.Utilization, ResetsAt: read.FiveHour.ResetsAt},
		Weekly:   quota.Window{Utilization: read.Weekly.Utilization, ResetsAt: read.Weekly.ResetsAt},
	}
}
