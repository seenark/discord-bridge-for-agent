# Relay

Relay turns Discord mentions of the owner into jobs that an AI coding agent works on, and gates every reply back to Discord behind the owner's approval.

## Parts

**Core**:
The central service that owns jobs, state, playbooks, the approval queue, the web UI and the MCP endpoint.
_Avoid_: Server, backend, hub

**Discord side**:
The part that listens to Discord, collects context, and posts approved replies.
_Avoid_: Bot (ambiguous with the Discord bot user), listener

**Agent**:
Any MCP-capable AI coding assistant (Orca today, Hermes later) that claims and works on jobs.
_Avoid_: Bot, worker, AI

**Owner**:
The single person the bridge works for: the one whose mentions trigger jobs and who approves replies.
_Avoid_: User, admin

## Intake

**Mention**:
A Discord message that pings the owner directly, by reply-ping, or through a role the owner holds.
_Avoid_: Ping, tag

**Mentioner**:
The author of a mention.
_Avoid_: Requester, sender

**Debounce window**:
The wait after a mention, reset by further messages from the same mentioner in the same channel, before context is collected.
_Avoid_: Delay, grace period

**Follow-up window**:
The period after a job is created during which new messages from the same mentioner are added to that job.
_Avoid_: Continuation

**Timeline**:
The Markdown rendering of recent channel messages around a mention, with authors, times and a marker on the mention.
_Avoid_: Transcript, history, log

**Bundle**:
Everything collected for one job: the timeline, downloaded attachments, links and the project mapping.
_Avoid_: Context, payload, package

**Send to Agent**:
The message context-menu command the owner triggers by hand to turn a single message (including DMs) into a job.
_Avoid_: Send to Orca, forward, share

## Work

**Job**:
One unit of agent work created from a bundle, tracked through its states until done, skipped, failed or stalled.
_Avoid_: Task, ticket, request

**Category**:
The kind of job the agent decides it is, such as bug fix or project-update question.
_Avoid_: Type, intent, kind

**Playbook**:
The instructions Core hands the agent for one category.
_Avoid_: Prompt, recipe, template

**Project mapping**:
The configured link from a Discord channel to the repository the agent should open.
_Avoid_: Repo map, channel config

**Lease**:
A time-limited claim an agent holds on a job; when it expires the job returns to the queue or is marked stalled.
_Avoid_: Lock, checkout

**Doorbell**:
Whatever prompts an agent to call Core and claim a job, such as a schedule or a content-free GitHub issue.
_Avoid_: Trigger, webhook, notification

**Decision request**:
A question with options the agent puts to the owner mid-job.
_Avoid_: Prompt, confirmation

## Approval

**Result**:
What the agent submits when it finishes a job: category, confidence, summary, artifacts and a draft reply.
_Avoid_: Output, response

**Draft reply**:
Text the agent proposes for Discord; it is never posted without the owner's approval.
_Avoid_: Answer, response, message

**Approval**:
The owner's decision to post, edit-then-post, or discard a draft reply.
_Avoid_: Review (code review happens on GitHub)

**Pending item**:
A result or decision request waiting for the owner in the web UI.
_Avoid_: Inbox item, notification
