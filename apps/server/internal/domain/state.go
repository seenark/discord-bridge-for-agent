package domain

// JobState is a node of the job state machine (docs/specs/relay.md).
type JobState string

const (
	JobStateAwaitingProject  JobState = "awaiting_project"
	JobStatePending          JobState = "pending"
	JobStateClaimed          JobState = "claimed"
	JobStateNeedsDecision    JobState = "needs_decision"
	JobStateAwaitingApproval JobState = "awaiting_approval"
	JobStateDone             JobState = "done"
	JobStateDiscarded        JobState = "discarded"
	JobStateSkipped          JobState = "skipped"
	JobStateStalled          JobState = "stalled"
)

// AllStates lists every state in lifecycle order.
var AllStates = []JobState{
	JobStateAwaitingProject, JobStatePending, JobStateClaimed, JobStateNeedsDecision,
	JobStateAwaitingApproval, JobStateDone, JobStateDiscarded, JobStateSkipped, JobStateStalled,
}

func (s JobState) Valid() bool {
	for _, v := range AllStates {
		if v == s {
			return true
		}
	}
	return false
}

// Terminal states never change again.
func (s JobState) Terminal() bool {
	return s == JobStateDone || s == JobStateDiscarded || s == JobStateSkipped
}

// AcceptsFollowUp reports whether a follow-up message may be appended to a job
// in this state instead of creating a new linked job.
func (s JobState) AcceptsFollowUp() bool {
	switch s {
	case JobStateAwaitingProject, JobStatePending, JobStateClaimed, JobStateNeedsDecision:
		return true
	}
	return false
}

// JobEvent is a named arrow of the state machine.
type JobEvent string

const (
	JobEventPickProject       JobEvent = "pick_project"        // owner picks repo
	JobEventClaim             JobEvent = "claim"               // agent claim_job
	JobEventProgress          JobEvent = "progress"            // agent report_progress (lease extended)
	JobEventLeaseExpiredRetry JobEvent = "lease_expired_retry" // 1st expiry -> pending
	JobEventLeaseExpiredStall JobEvent = "lease_expired_stall" // 2nd expiry -> stalled
	JobEventRequestDecision   JobEvent = "request_decision"    // agent asks owner
	JobEventAnswerDecision    JobEvent = "answer_decision"     // owner answers
	JobEventSubmitResult      JobEvent = "submit_result"       // agent finishes
	JobEventSkip              JobEvent = "skip"                // agent skip_job
	JobEventPostSucceeded     JobEvent = "post_succeeded"      // owner approves and post works
	JobEventDiscard           JobEvent = "discard"             // owner discards draft
	JobEventRequeue           JobEvent = "requeue"             // owner requeues stalled job
	JobEventClose             JobEvent = "close"               // owner closes stalled job
)

// transitions is the spec's state machine as data. A failed post is not an
// event: the job stays in awaiting_approval with post_error recorded.
var transitions = map[JobState]map[JobEvent]JobState{
	JobStateAwaitingProject: {JobEventPickProject: JobStatePending},
	JobStatePending:         {JobEventClaim: JobStateClaimed},
	JobStateClaimed: {
		JobEventProgress:          JobStateClaimed,
		JobEventLeaseExpiredRetry: JobStatePending,
		JobEventLeaseExpiredStall: JobStateStalled,
		JobEventRequestDecision:   JobStateNeedsDecision,
		JobEventSubmitResult:      JobStateAwaitingApproval,
		JobEventSkip:              JobStateSkipped,
	},
	JobStateNeedsDecision:    {JobEventAnswerDecision: JobStatePending},
	JobStateAwaitingApproval: {JobEventPostSucceeded: JobStateDone, JobEventDiscard: JobStateDiscarded},
	JobStateStalled:          {JobEventRequeue: JobStatePending, JobEventClose: JobStateSkipped},
}

// Next returns the state reached from state by event, or false when the
// machine has no such arrow.
func Next(state JobState, event JobEvent) (JobState, bool) {
	to, ok := transitions[state][event]
	return to, ok
}

// CanTransition reports whether any event moves from to to.
func CanTransition(from, to JobState) bool {
	for _, target := range transitions[from] {
		if target == to {
			return true
		}
	}
	return false
}

// LeaseExpiryEvent picks the arrow for a lease that just expired, given how
// many expiries the job had before this one.
func LeaseExpiryEvent(previousExpiries int) JobEvent {
	if previousExpiries == 0 {
		return JobEventLeaseExpiredRetry
	}
	return JobEventLeaseExpiredStall
}
