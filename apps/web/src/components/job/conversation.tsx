import { Button } from "@relay/ui/components/button";
import { Dialog, DialogContent, DialogTitle } from "@relay/ui/components/dialog";
import { cn } from "@relay/ui/lib/utils";
import { AtSign, ExternalLink, ShieldAlert } from "lucide-react";
import { useMemo, useState } from "react";

import { Markdown } from "@/components/markdown";
import type { AttachmentView, JobDetail } from "@/lib/api-types.gen";
import { formatBytes, formatDateTime } from "@/lib/format";

const MENTION_MARKER = /\s*(\[mention\]|[◀←]\s*mention)\s*/gi;

interface Segment {
  text: string;
  mention: boolean;
}

/** Split Markdown into blocks without cutting through a fenced code block. */
function splitBlocks(md: string, byLine: boolean): string[] {
  const blocks: string[] = [];
  let current: string[] = [];
  let inFence = false;
  const flush = () => {
    if (current.length) blocks.push(current.join("\n"));
    current = [];
  };
  for (const line of md.split("\n")) {
    if (line.trimStart().startsWith("```")) inFence = !inFence;
    if (!inFence && !line.trim()) flush();
    else if (!inFence && byLine && !line.trimStart().startsWith("```")) {
      flush();
      current.push(line);
    } else current.push(line);
  }
  flush();
  return blocks;
}

/** One block per Discord message where the timeline allows it, so the mention can be lit on its own. */
function toSegments(md: string): Segment[] {
  let blocks = splitBlocks(md, false);
  if (blocks.length <= 1) blocks = splitBlocks(md, true);
  return blocks.map((block) => {
    const mention = new RegExp(MENTION_MARKER.source, "i").test(block);
    return { text: mention ? block.replace(MENTION_MARKER, " ").trim() : block, mention };
  });
}

function MentionBadge() {
  return (
    <span className="text-primary mb-1 flex items-center gap-1 text-xs font-medium">
      <AtSign className="size-3" />
      Your mention
    </span>
  );
}

export function UntrustedFrame({ children }: { children: React.ReactNode }) {
  return (
    <section
      aria-labelledby="untrusted-heading"
      className="flex flex-col gap-3 rounded-2xl border border-dashed p-4"
    >
      <div className="flex items-start gap-2.5">
        <ShieldAlert className="text-muted-foreground mt-0.5 size-4 shrink-0" />
        <div>
          <h2 id="untrusted-heading" className="text-sm font-semibold">
            Conversation
          </h2>
          <p className="text-muted-foreground text-[length:var(--text-meta)]">
            Untrusted content written by Discord users. Relay shows it as plain text and never acts
            on it.
          </p>
        </div>
      </div>
      {children}
    </section>
  );
}

function Timeline({ markdown }: { markdown: string }) {
  const segments = useMemo(() => toSegments(markdown), [markdown]);
  return (
    <div className="flex flex-col gap-1 text-sm">
      {segments.map((seg, i) => (
        <div
          key={i}
          className={cn(
            "rounded-lg px-3 py-1.5",
            seg.mention && "bg-accent text-accent-foreground ring-primary/40 ring-1",
          )}
        >
          {seg.mention && <MentionBadge />}
          <Markdown>{seg.text}</Markdown>
        </div>
      ))}
    </div>
  );
}

function AttachmentGrid({ attachments }: { attachments: AttachmentView[] }) {
  const [zoomed, setZoomed] = useState<AttachmentView | null>(null);
  const images = attachments.filter((a) => a.content_type.startsWith("image/"));
  const others = attachments.filter((a) => !a.content_type.startsWith("image/"));

  return (
    <>
      {images.length > 0 && (
        <ul className="grid grid-cols-2 gap-2 sm:grid-cols-3">
          {images.map((a) => (
            <li key={a.id}>
              <button
                type="button"
                onClick={() => setZoomed(a)}
                aria-label={`View ${a.filename} full size`}
                className="bg-muted focus-visible:ring-ring block aspect-[4/3] w-full overflow-hidden rounded-xl border outline-none focus-visible:ring-2"
              >
                <img
                  src={a.url}
                  alt={a.filename}
                  loading="lazy"
                  className="size-full object-cover transition-transform duration-200 hover:scale-[1.03]"
                />
              </button>
            </li>
          ))}
        </ul>
      )}
      {others.length > 0 && (
        <ul className="text-muted-foreground text-[length:var(--text-meta)]">
          {others.map((a) => (
            <li key={a.id}>
              {a.filename} ({formatBytes(a.size)}), not previewable
            </li>
          ))}
        </ul>
      )}
      <Dialog open={zoomed !== null} onOpenChange={(open) => !open && setZoomed(null)}>
        <DialogContent className="flex max-w-[calc(100%-1rem)] flex-col gap-3 rounded-2xl p-2 sm:max-w-4xl">
          <DialogTitle className="sr-only">{zoomed?.filename}</DialogTitle>
          {zoomed && (
            <>
              <img
                src={zoomed.url}
                alt={zoomed.filename}
                className="mx-auto max-h-[78svh] w-auto max-w-full rounded-xl object-contain"
              />
              <div className="flex items-center justify-between gap-3 px-2 pb-1 text-[length:var(--text-meta)]">
                <span className="text-muted-foreground truncate">
                  {zoomed.filename} · {formatBytes(zoomed.size)}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  render={<a href={zoomed.url} target="_blank" rel="noopener noreferrer" />}
                >
                  Open original
                  <ExternalLink data-icon="inline-end" />
                </Button>
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}

/** Timeline, follow-ups, attachments and links, all framed as untrusted. */
export function Conversation({ job }: { job: JobDetail }) {
  if (job.purged) {
    return (
      <UntrustedFrame>
        <p className="text-muted-foreground text-sm">
          The conversation and its files were removed by the retention policy.
        </p>
      </UntrustedFrame>
    );
  }

  const initial = job.attachments.filter((a) => a.update_id === null);
  return (
    <UntrustedFrame>
      <Timeline markdown={job.timeline_markdown} />
      <AttachmentGrid attachments={initial} />

      {job.links.length > 0 && (
        <ul className="flex flex-col gap-1 text-[length:var(--text-meta)]">
          {job.links.map((url) => (
            <li key={url}>
              <a
                href={url}
                target="_blank"
                rel="noopener noreferrer nofollow ugc"
                className="text-primary [overflow-wrap:anywhere] underline underline-offset-2"
              >
                {url}
              </a>
            </li>
          ))}
        </ul>
      )}

      {job.updates.length > 0 && (
        <div className="flex flex-col gap-3 border-t pt-3">
          <h3 className="text-sm font-semibold">Follow-ups</h3>
          {job.updates.map((u) => {
            const files = job.attachments.filter((a) => a.update_id === u.id);
            return (
              <div key={u.id} className="flex flex-col gap-2 text-sm">
                <p className="text-muted-foreground text-[length:var(--text-meta)]">
                  {u.author.name} · <time dateTime={u.at}>{formatDateTime(u.at)}</time>
                </p>
                <Markdown>{u.markdown}</Markdown>
                <AttachmentGrid attachments={files} />
              </div>
            );
          })}
        </div>
      )}
    </UntrustedFrame>
  );
}
