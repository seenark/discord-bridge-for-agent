package domain

import "testing"

func TestNext_SpecArrows(t *testing.T) {
	cases := []struct {
		from  JobState
		event JobEvent
		to    JobState
	}{
		{JobStateAwaitingProject, JobEventPickProject, JobStatePending},
		{JobStatePending, JobEventClaim, JobStateClaimed},
		{JobStateClaimed, JobEventProgress, JobStateClaimed},
		{JobStateClaimed, JobEventLeaseExpiredRetry, JobStatePending},
		{JobStateClaimed, JobEventLeaseExpiredStall, JobStateStalled},
		{JobStateClaimed, JobEventRequestDecision, JobStateNeedsDecision},
		{JobStateNeedsDecision, JobEventAnswerDecision, JobStatePending},
		{JobStateClaimed, JobEventSubmitResult, JobStateAwaitingApproval},
		{JobStateClaimed, JobEventSkip, JobStateSkipped},
		{JobStateAwaitingApproval, JobEventPostSucceeded, JobStateDone},
		{JobStateAwaitingApproval, JobEventDiscard, JobStateDiscarded},
		{JobStateStalled, JobEventRequeue, JobStatePending},
		{JobStateStalled, JobEventClose, JobStateSkipped},
	}
	for _, c := range cases {
		got, ok := Next(c.from, c.event)
		if !ok || got != c.to {
			t.Errorf("Next(%s,%s) = %s,%v; want %s", c.from, c.event, got, ok, c.to)
		}
		if !CanTransition(c.from, c.to) {
			t.Errorf("CanTransition(%s,%s) = false", c.from, c.to)
		}
	}
}

func TestNext_RejectsEverythingElse(t *testing.T) {
	allowed := map[[2]string]bool{}
	for from, m := range transitions {
		for ev := range m {
			allowed[[2]string{string(from), string(ev)}] = true
		}
	}
	events := []JobEvent{JobEventPickProject, JobEventClaim, JobEventProgress, JobEventLeaseExpiredRetry,
		JobEventLeaseExpiredStall, JobEventRequestDecision, JobEventAnswerDecision, JobEventSubmitResult,
		JobEventSkip, JobEventPostSucceeded, JobEventDiscard, JobEventRequeue, JobEventClose}
	for _, s := range AllStates {
		for _, e := range events {
			_, ok := Next(s, e)
			if ok != allowed[[2]string{string(s), string(e)}] {
				t.Errorf("Next(%s,%s) ok=%v disagrees with table", s, e, ok)
			}
		}
	}
}

func TestTerminalStatesHaveNoExit(t *testing.T) {
	for _, s := range AllStates {
		if s.Terminal() && len(transitions[s]) != 0 {
			t.Errorf("terminal state %s has outgoing transitions", s)
		}
	}
	for _, s := range []JobState{JobStateDone, JobStateDiscarded, JobStateSkipped} {
		if !s.Terminal() {
			t.Errorf("%s should be terminal", s)
		}
	}
	if JobStateStalled.Terminal() {
		t.Error("stalled is not terminal: the owner can requeue it")
	}
}

func TestCanTransition_NoShortcuts(t *testing.T) {
	for _, c := range [][2]JobState{
		{JobStatePending, JobStateDone},
		{JobStateAwaitingProject, JobStateClaimed},
		{JobStateNeedsDecision, JobStateClaimed},
		{JobStateDone, JobStatePending},
		{JobStateStalled, JobStateDone},
	} {
		if CanTransition(c[0], c[1]) {
			t.Errorf("CanTransition(%s,%s) should be false", c[0], c[1])
		}
	}
}

func TestLeaseExpiryEvent(t *testing.T) {
	if LeaseExpiryEvent(0) != JobEventLeaseExpiredRetry || LeaseExpiryEvent(1) != JobEventLeaseExpiredStall {
		t.Fatal("first expiry requeues, second stalls")
	}
}

func TestFollowUpStates(t *testing.T) {
	for s, want := range map[JobState]bool{
		JobStateAwaitingProject: true, JobStatePending: true, JobStateClaimed: true, JobStateNeedsDecision: true,
		JobStateAwaitingApproval: false, JobStateDone: false, JobStateDiscarded: false, JobStateSkipped: false, JobStateStalled: false,
	} {
		if s.AcceptsFollowUp() != want {
			t.Errorf("%s AcceptsFollowUp = %v", s, !want)
		}
	}
}
