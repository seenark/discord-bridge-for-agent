import { Alert, AlertDescription, AlertTitle } from "@relay/ui/components/alert";
import { Button } from "@relay/ui/components/button";
import { cn } from "@relay/ui/lib/utils";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, Check, RotateCcw, Send, XCircle } from "lucide-react";
import { useState, type ReactNode } from "react";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { CopyButton } from "@/components/copy-button";
import { Field } from "@/components/field";
import { areaClass, buttonClass, fieldClass } from "@/components/ui-classes";
import { Textarea } from "@relay/ui/components/textarea";
import { Input } from "@relay/ui/components/input";
import { api } from "@/lib/api";
import type { JobDetail } from "@/lib/api-types.gen";
import { MaxReplyLength } from "@/lib/api-types.gen";
import { isRepo } from "@/lib/format";
import { useApiMutation } from "@/lib/mutations";
import { jobQuery, mappingsQuery } from "@/lib/queries";

/** POST /api/jobs/:id/<action>. Every action returns the fresh JobDetail. */
function useJobAction<V = void>(
  id: number,
  action: string,
  success: string | ((job: JobDetail) => string | null),
) {
  const queryClient = useQueryClient();
  return useApiMutation<JobDetail, V>({
    mutationFn: (body) => api<JobDetail>("POST", `/api/jobs/${id}/${action}`, body),
    invalidate: [["jobs"], ["status"]],
    success,
    onSuccess: (job) => {
      queryClient.setQueryData(jobQuery(id).queryKey, job);
      if (job.post_error && (action === "approve" || action === "retry-post")) {
        toast.error(`Discord did not accept the reply: ${job.post_error}`);
      }
    },
  });
}

function Panel({
  title,
  children,
  tone,
}: {
  title: string;
  children: ReactNode;
  tone?: "attention";
}) {
  return (
    <section
      aria-label={title}
      className={cn(
        "bg-card flex flex-col gap-3 rounded-2xl border p-4",
        tone === "attention" && "border-primary/40",
      )}
    >
      <h2 className="text-sm font-semibold">{title}</h2>
      {children}
    </section>
  );
}

const codepoints = (s: string) => [...s].length;

function ReplyPanel({ job }: { job: JobDetail }) {
  const result = job.result!;
  const [text, setText] = useState(result.approved_reply || result.draft_reply);
  const [confirmDiscard, setConfirmDiscard] = useState(false);

  const approve = useJobAction<{ text: string }>(job.id, "approve", (updated) =>
    updated.post_error ? null : job.can_post ? "Reply posted to Discord" : "Marked as sent",
  );
  const retry = useJobAction(job.id, "retry-post", (updated) =>
    updated.post_error ? null : "Reply posted to Discord",
  );
  const discard = useJobAction(job.id, "discard", "Draft discarded");

  const length = codepoints(text);
  const tooLong = length > MaxReplyLength;
  const empty = text.trim().length === 0;
  const busy = approve.isPending || retry.isPending || discard.isPending;

  function submit() {
    approve.mutate({ text });
  }

  return (
    <Panel title="Draft reply" tone="attention">
      {job.post_error && (
        <Alert variant="destructive">
          <AlertTriangle />
          <AlertTitle className="text-sm font-medium">The post failed</AlertTitle>
          <AlertDescription className="text-sm [overflow-wrap:anywhere]">
            {job.post_error}. Retry posts your last approved text again.
          </AlertDescription>
        </Alert>
      )}

      <Field
        label="Reply"
        hint={
          job.can_post
            ? `Posted as a reply to ${job.mentioner.name}'s message, with a note that an agent drafted it and you approved it.`
            : "Relay cannot post where this came from. Copy the reply and send it yourself."
        }
      >
        <Textarea
          value={text}
          onChange={(e) => setText(e.target.value)}
          className={cn(areaClass, "min-h-40")}
          aria-invalid={tooLong}
        />
      </Field>
      <p
        className={cn(
          "text-right text-[length:var(--text-meta)] tabular-nums",
          tooLong ? "text-destructive font-medium" : "text-muted-foreground",
        )}
        aria-live="polite"
      >
        {length}/{MaxReplyLength}
      </p>

      <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap">
        {job.can_post ? (
          <Button
            className={cn(buttonClass, "sm:order-1")}
            disabled={busy || tooLong || empty}
            onClick={submit}
          >
            <Send data-icon="inline-start" />
            Approve &amp; post
          </Button>
        ) : (
          <>
            <CopyButton value={text} label="Copy reply" variant="default" disabled={empty} />
            <Button
              variant="outline"
              className={buttonClass}
              disabled={busy || tooLong || empty}
              onClick={submit}
            >
              <Check data-icon="inline-start" />
              Mark as sent
            </Button>
          </>
        )}
        {job.post_error && (
          <Button
            variant="outline"
            className={buttonClass}
            disabled={busy}
            onClick={() => retry.mutate()}
          >
            <RotateCcw data-icon="inline-start" />
            Retry post
          </Button>
        )}
        <Button
          variant="ghost"
          className={cn(buttonClass, "text-destructive hover:text-destructive sm:ml-auto")}
          disabled={busy}
          onClick={() => setConfirmDiscard(true)}
        >
          <XCircle data-icon="inline-start" />
          Discard
        </Button>
      </div>

      <ConfirmDialog
        open={confirmDiscard}
        onOpenChange={setConfirmDiscard}
        title="Discard this draft?"
        description="Nothing will be posted to Discord. The job moves to History as discarded."
        confirmLabel="Discard draft"
        destructive
        pending={discard.isPending}
        onConfirm={() => discard.mutate(undefined, { onSuccess: () => setConfirmDiscard(false) })}
      />
    </Panel>
  );
}

function DecisionPanel({ job }: { job: JobDetail }) {
  const open = job.decisions.find((d) => d.answer === null) ?? job.decisions.at(-1);
  const [answer, setAnswer] = useState("");
  const send = useJobAction<{ answer: string }>(job.id, "answer", "Answer sent to the agent");

  if (!open) return null;
  const busy = send.isPending;

  return (
    <Panel title="The agent needs a decision" tone="attention">
      <p className="text-sm font-medium [overflow-wrap:anywhere]">{open.question}</p>
      {open.options.length > 0 && (
        <div
          className="flex flex-col gap-2 sm:flex-row sm:flex-wrap"
          role="group"
          aria-label="Options"
        >
          {open.options.map((option) => (
            <Button
              key={option}
              variant="outline"
              className={cn(
                buttonClass,
                "h-auto min-h-11 justify-start whitespace-normal py-2 text-left",
              )}
              disabled={busy}
              onClick={() => send.mutate({ answer: option })}
            >
              {option}
            </Button>
          ))}
        </div>
      )}
      <Field label={open.options.length ? "Or write your own answer" : "Your answer"}>
        <Textarea
          value={answer}
          onChange={(e) => setAnswer(e.target.value)}
          className={areaClass}
          placeholder="Type an answer for the agent"
        />
      </Field>
      <Button
        className={cn(buttonClass, "self-start")}
        disabled={busy || answer.trim() === ""}
        onClick={() => send.mutate({ answer: answer.trim() })}
      >
        <Send data-icon="inline-start" />
        Send answer
      </Button>
    </Panel>
  );
}

function ProjectPanel({ job }: { job: JobDetail }) {
  const { data } = useQuery(mappingsQuery);
  const repos = [...new Set(data?.mappings.map((m) => m.repo) ?? [])];
  const [repo, setRepo] = useState("");
  const pick = useJobAction<{ repo: string }>(
    job.id,
    "project",
    (j) => `Queued for ${j.project_repo}`,
  );
  const value = repo.trim();
  const invalid = value !== "" && !isRepo(value);

  return (
    <Panel title="Which project is this about?" tone="attention">
      <p className="text-muted-foreground text-sm">
        Relay cannot tell from the channel. Pick a mapped repository or type one.
      </p>
      {repos.length > 0 && (
        <div className="flex flex-wrap gap-2" role="group" aria-label="Mapped repositories">
          {repos.map((r) => (
            <Button
              key={r}
              type="button"
              variant={value === r ? "default" : "outline"}
              aria-pressed={value === r}
              className="h-10 rounded-full px-4 font-mono text-[13px]"
              onClick={() => setRepo(r)}
            >
              {r}
            </Button>
          ))}
        </div>
      )}
      <Field label="Repository" hint={invalid ? "Use the form owner/repo." : "owner/repo"}>
        <Input
          value={repo}
          onChange={(e) => setRepo(e.target.value)}
          className={cn(fieldClass, "font-mono")}
          placeholder="acme/web"
          autoCapitalize="off"
          autoCorrect="off"
          spellCheck={false}
          aria-invalid={invalid}
        />
      </Field>
      <Button
        className={cn(buttonClass, "self-start")}
        disabled={pick.isPending || value === "" || invalid}
        onClick={() => pick.mutate({ repo: value })}
      >
        Queue for agent
      </Button>
    </Panel>
  );
}

function StalledPanel({ job }: { job: JobDetail }) {
  const [confirmClose, setConfirmClose] = useState(false);
  const requeue = useJobAction(job.id, "requeue", "Job requeued");
  const close = useJobAction(job.id, "close", "Job closed");
  const busy = requeue.isPending || close.isPending;

  return (
    <Panel title="This job stalled" tone="attention">
      <p className="text-muted-foreground text-sm">
        The agent's claim expired twice without a result. Requeue to try again, or close it for
        good.
      </p>
      <div className="flex flex-col gap-2 sm:flex-row">
        <Button className={buttonClass} disabled={busy} onClick={() => requeue.mutate()}>
          <RotateCcw data-icon="inline-start" />
          Requeue
        </Button>
        <Button
          variant="outline"
          className={buttonClass}
          disabled={busy}
          onClick={() => setConfirmClose(true)}
        >
          Close job
        </Button>
      </div>
      <ConfirmDialog
        open={confirmClose}
        onOpenChange={setConfirmClose}
        title="Close this job?"
        description="It moves to History as skipped, closed by you. The agent will not pick it up again."
        confirmLabel="Close job"
        destructive
        pending={close.isPending}
        onConfirm={() => close.mutate(undefined, { onSuccess: () => setConfirmClose(false) })}
      />
    </Panel>
  );
}

function PostedPanel({ job }: { job: JobDetail }) {
  return (
    <Panel title="Posted reply">
      <p className="text-sm whitespace-pre-wrap [overflow-wrap:anywhere]">{job.posted_reply}</p>
    </Panel>
  );
}

/** The one panel that matches what the job needs from the owner right now. */
export function JobActions({ job }: { job: JobDetail }) {
  switch (job.state) {
    case "awaiting_approval":
      return job.result ? <ReplyPanel key={job.result.created_at} job={job} /> : null;
    case "needs_decision":
      return <DecisionPanel job={job} />;
    case "awaiting_project":
      return <ProjectPanel job={job} />;
    case "stalled":
      return <StalledPanel job={job} />;
    case "done":
      return job.posted_reply ? <PostedPanel job={job} /> : null;
    default:
      return null;
  }
}
