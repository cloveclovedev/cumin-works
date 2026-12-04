package workflow

// This file applies the transitions that move a requirement issue with its
// sub-issues: "mark the requirement as in work" (a sub-issue may start) and
// "ask about the remaining sub-issues" (only sub-issues without a status
// label are left), and reads the label times that "mark the requirement as
// in work", a sub-issue that waits for its checks, and the send-back after
// a request for changes of a Maintainer ("send back for changes") need, the
// Issue Owner of the newest cumin/status/ready that "request the split" and
// "request the implementation" need, and the account of the newest status
// label of a state that cumin is about to act from. It also applies "assign
// the issue" with that Issue Owner.
// docs/ja/designs/poll.md, the topics on the label times and on the
// decision of the poll.

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/notify"
	"github.com/cloveclovedev/cumin-works/internal/platform/github"
)

// readLabelTimes adds the label times to each requirement issue of the
// snapshot that needs them (NeedsLabelTimes), with one small query for each.
// A failed read is logged and leaves LabelTimesRead false, so "mark the
// requirement as in work" and "send back for changes" wait for the next
// poll and the other rules go on.
func (s *Service) readLabelTimes(ctx context.Context, log *slog.Logger, token string, target Target, snapshot *Snapshot) {
	for i := range snapshot.RequirementIssues {
		requirement := &snapshot.RequirementIssues[i]
		if !NeedsLabelTimes(*requirement) && !SplitNeedsFacts(*requirement, snapshot.Running[requirement.Number]) {
			continue
		}
		times, rate, err := s.GitHub.ReadLabelTimes(ctx, token, target.Repository.Owner, target.Repository.Name, requirement.Number)
		if err != nil {
			log.Error("the label times were not read", "issue", requirement.Number, "error", err.Error())
			continue
		}
		log.Info("read the label times", "issue", requirement.Number,
			"rate_limit_cost", rate.Cost, "rate_limit_remaining", rate.Remaining)
		requirement.LabelTimesRead = true
		requirement.ReviewAt = times[requirement.Number][statusLabel(requirement.Labels)]
		for j := range requirement.SubIssues {
			sub := &requirement.SubIssues[j]
			sub.ReadyAt = times[sub.Number][LabelReady]
			sub.CheckingAt = times[sub.Number][LabelChecking]
			sub.AwaitingMergeDecisionAt = times[sub.Number][LabelAwaitingMergeDecision]
		}
	}
}

// readReadyIssueOwners reads, for the candidates of "request the split" and of
// "request the implementation", who added the newest cumin/status/ready,
// and stores in the snapshot whether that account is a Maintainer
// (issue-states.md, the ready of a Maintainer). It reads only when a slot
// is free, in the order of the starts, and stops when it has as many
// candidates of a Maintainer as free slots (ReadyActorReads). Only an
// event of the issue itself answers: a candidate carries the label, so no
// ready event among the events that are read means "not a Maintainer". A
// failed read is logged and leaves ReadyRead false, so the issue waits for
// the next poll and the other rules go on.
func (s *Service) readReadyIssueOwners(ctx context.Context, log *slog.Logger, token string, target Target, settings *RepositorySettings, snapshot *Snapshot) {
	numbers, room := ReadyActorReads(*snapshot, s.Settings.MaxIssuesInProgress, settings.Settings.PriorityLabelNames())
	for _, number := range numbers {
		if room == 0 {
			return
		}
		actor, isMaintainer, err := s.readReadyActor(ctx, token, target, number, false)
		if err != nil {
			log.Error("the actor of the newest "+LabelReady+" was not read", "issue", number, "error", err.Error())
			continue
		}
		login := ""
		if isMaintainer {
			login = actor.Login
			room--
		} else {
			s.tellReadyOfAnother(ctx, log, target, settings, *snapshot, number, actor)
		}
		for i := range snapshot.RequirementIssues {
			requirement := &snapshot.RequirementIssues[i]
			if requirement.Number == number {
				requirement.ReadyRead, requirement.ReadyIssueOwner = true, login
			}
			for j := range requirement.SubIssues {
				if sub := &requirement.SubIssues[j]; sub.Number == number {
					sub.ReadyRead, sub.ReadyIssueOwner = true, login
				}
			}
		}
	}
}

// assignReadyIssues applies "assign the issue" (CWK-ACCESS-010, cumin sets
// the assignee) to the issues that IssuesToAssign names, after
// readReadyIssueOwners and before the decision. A failed assignment is
// logged only: the decision of the poll does not read the assignees, so
// the start of the same poll goes on. A later poll tries again only while
// the issue still carries cumin/status/ready and its ready is read again.
func (s *Service) assignReadyIssues(ctx context.Context, log *slog.Logger, token string, target Target, snapshot *Snapshot) {
	for _, assignment := range IssuesToAssign(*snapshot) {
		err := s.GitHub.AddAssignee(ctx, token, target.Repository.Owner, target.Repository.Name, assignment.Number, assignment.Login)
		if err != nil {
			log.Error(string(ActionAssignTheIssue)+": the Maintainer was not assigned; the poll goes on", "issue", assignment.Number, "assignee", assignment.Login, "error", err.Error())
			continue
		}
		log.Info(string(ActionAssignTheIssue)+": assigned the Maintainer who added "+LabelReady, "issue", assignment.Number, "assignee", assignment.Login)
		for i := range snapshot.RequirementIssues {
			requirement := &snapshot.RequirementIssues[i]
			if requirement.Number == assignment.Number {
				requirement.Assignees = []string{assignment.Login}
			}
			for j := range requirement.SubIssues {
				if sub := &requirement.SubIssues[j]; sub.Number == assignment.Number {
					sub.Assignees = []string{assignment.Login}
				}
			}
		}
	}
}

// readStatusActors reads, for each requirement issue that cumin is about to
// act from the state of (StatusActorReads), who added its newest status
// label, and stores in the snapshot whether the label counts as a state
// (issue-states.md, the account that added a status label). Only an event
// of the issue itself answers: the issue carries the label, so no such
// event among the events that are read means "does not count". A failed
// read is logged and leaves StatusRead false, so the issue waits for the
// next poll and the other rules go on.
func (s *Service) readStatusActors(ctx context.Context, log *slog.Logger, token string, target Target, settings *RepositorySettings, snapshot *Snapshot) {
	for _, number := range StatusActorReads(*snapshot) {
		for i := range snapshot.RequirementIssues {
			if requirement := &snapshot.RequirementIssues[i]; requirement.Number == number {
				s.readStatusOfRequirement(ctx, log, token, target, settings, requirement)
			}
		}
	}
}

// readStatusOfRequirement reads who added the newest status label of one
// requirement issue, stores whether the label counts, and notifies when it
// does not (tellStatusOfAnother).
func (s *Service) readStatusOfRequirement(ctx context.Context, log *slog.Logger, token string, target Target, settings *RepositorySettings, requirement *RequirementIssue) {
	label := statusLabel(requirement.Labels)
	actor, counts, err := s.readStatusActor(ctx, token, target, requirement.Number, label, false)
	if err != nil {
		log.Error("the actor of the newest "+label+" was not read", "issue", requirement.Number, "error", err.Error())
		return
	}
	requirement.StatusRead, requirement.StatusCounts = true, counts
	if !counts {
		s.tellStatusOfAnother(ctx, log, target, settings, requirement.Number, label, actor)
	}
}

// toldLabelEvent reports whether cumin already notified about the label
// event of the issue at that time, and remembers the event. The time
// of the event names it, so one event is told once, not at every poll.
func (s *Service) toldLabelEvent(target Target, number int, at time.Time) bool {
	key := fmt.Sprintf("%s#%d", repositoryKey(target.Repository), number)
	s.readyMu.Lock()
	defer s.readyMu.Unlock()
	told, ok := s.readyTold[key]
	if s.readyTold == nil {
		s.readyTold = map[string]time.Time{}
	}
	s.readyTold[key] = at
	return ok && told.Equal(at)
}

// labelActorName names the account of a label event for a notification.
func labelActorName(actor github.LabelActor) string {
	switch {
	case actor.Login != "":
		return actor.Login
	case !actor.At.IsZero():
		return "an account that no longer exists"
	}
	return "an account that cumin could not find among the newest label events"
}

// tellStatusOfAnother logs, and notifies, that another account than
// cumin-core or a Maintainer added the newest status label of the issue, so
// cumin does nothing from that state: no agent, no merge, no label change.
// It does so once for one such event, not at every poll.
func (s *Service) tellStatusOfAnother(ctx context.Context, log *slog.Logger, target Target, settings *RepositorySettings, number int, label string, actor github.LabelActor) {
	if s.toldLabelEvent(target, number, actor.At) {
		return
	}
	log = log.With("issue", number)
	log.Warn("the newest "+label+" is not of cumin-core or of a Maintainer: cumin does nothing until a Maintainer adds the right label again",
		"actor", actor.Login, "actor_type", actor.Type)
	s.notify(ctx, log, settings.notificationOn(), notify.Notification{
		Reason:     fmt.Sprintf("%s was added by %s, which is not cumin-core and not a person with write access. cumin does nothing until a person with write access adds the right label again.", label, labelActorName(actor)),
		Repository: target.Repository.String(),
		Subject:    fmt.Sprintf("issue #%d", number),
		Link:       github.IssueURL(target.Repository.Owner, target.Repository.Name, number),
	})
}

// tellReadyOfAnother logs, and notifies, that another account than a
// Maintainer added the newest cumin/status/ready of the issue, so cumin
// starts nothing for it. It does so once for one such event, not at every
// poll: the time of the event names it.
func (s *Service) tellReadyOfAnother(ctx context.Context, log *slog.Logger, target Target, settings *RepositorySettings, snapshot Snapshot, number int, actor github.LabelActor) {
	if s.toldLabelEvent(target, number, actor.At) {
		return
	}
	action := ActionRequestTheSplit
	if _, isSub := snapshot.SubIssue(number); isSub {
		action = ActionRequestTheImplementation
	}
	log = log.With("action", action, "issue", number)
	log.Warn("the newest "+LabelReady+" is not of a Maintainer: nothing starts until a Maintainer adds the label again",
		"actor", actor.Login, "actor_type", actor.Type)
	by := labelActorName(actor)
	s.notify(ctx, log, settings.notificationOn(), notify.Notification{
		Action:     string(action),
		Reason:     fmt.Sprintf("%s was added by %s, which is not a person with write access. cumin starts nothing until a person with write access adds the label again.", LabelReady, by),
		Repository: target.Repository.String(),
		Subject:    fmt.Sprintf("issue #%d", number),
		Link:       github.IssueURL(target.Repository.Owner, target.Repository.Name, number),
	})
}

// startRequirement applies "mark the requirement as in work": the
// requirement issue moves to cumin/status/implementing. No agent starts;
// the sub-issues start by "request the implementation".
func (s *Service) startRequirement(ctx context.Context, token string, target Target, snapshot Snapshot, a StartRequirement) error {
	labels, err := s.moveRequirement(ctx, token, target, snapshot, a.Number, LabelImplementing)
	if err != nil {
		return fmt.Errorf(string(ActionMarkTheRequirementAsInWork)+": %w", err)
	}
	s.logger().Info(string(ActionMarkTheRequirementAsInWork)+": the sub-issues of the requirement issue are in progress",
		"repository", target.Repository.String(), "issue", a.Number, "labels", labels)
	return nil
}

// reviewRemaining applies "ask about the remaining sub-issues": the
// requirement issue moves to cumin/status/awaiting-plan-review, and cumin
// sends a notification. The
// notification follows the label change, and the next poll no longer sees
// cumin/status/implementing, so one move sends one notification. When the
// label cannot change, nothing is sent, and the next poll tries again.
func (s *Service) reviewRemaining(ctx context.Context, token string, target Target, snapshot Snapshot, settings *RepositorySettings, a ReviewRemaining) error {
	labels, err := s.moveRequirement(ctx, token, target, snapshot, a.Number, LabelAwaitingPlanReview)
	if err != nil {
		return fmt.Errorf(string(ActionAskAboutTheRemainingSubIssues)+": %w", err)
	}
	log := s.logger().With("repository", target.Repository.String(), "issue", a.Number, "action", ActionAskAboutTheRemainingSubIssues)
	log.Info(string(ActionAskAboutTheRemainingSubIssues)+": the remaining sub-issues wait for a Maintainer", "labels", labels)
	owner, repo := target.Repository.Owner, target.Repository.Name
	s.notify(ctx, log, settings.notificationOn(), notify.Notification{
		Action:     string(ActionAskAboutTheRemainingSubIssues),
		Reason:     "The sub-issues that are left have no status label and need a review.",
		Repository: target.Repository.String(),
		Subject:    fmt.Sprintf("issue #%d", a.Number),
		Link:       github.IssueURL(owner, repo, a.Number),
	})
	return nil
}

// moveRequirement replaces the status label of a requirement issue.
func (s *Service) moveRequirement(ctx context.Context, token string, target Target, snapshot Snapshot, number int, status string) ([]string, error) {
	requirement, ok := snapshot.RequirementIssue(number)
	if !ok {
		return nil, fmt.Errorf("issue #%d is not in the snapshot", number)
	}
	return s.moveIssue(ctx, token, target, number, requirement.Labels, status)
}
