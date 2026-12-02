import { cn } from "@relay/ui/lib/utils";
import { memo } from "react";
import ReactMarkdown, { type Components } from "react-markdown";

/**
 * Safe Markdown for untrusted Discord text. Raw HTML is not parsed (react-markdown escapes it),
 * unsafe URL schemes are dropped by react-markdown's default URL transform, links open in a new
 * tab without a referrer, and images are never fetched: they render as links.
 */
const components: Components = {
  a: ({ href, children }) => (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer nofollow ugc"
      className="text-primary [overflow-wrap:anywhere] underline underline-offset-2"
    >
      {children}
    </a>
  ),
  img: ({ src, alt }) =>
    typeof src === "string" ? (
      <a
        href={src}
        target="_blank"
        rel="noopener noreferrer nofollow ugc"
        className="text-primary [overflow-wrap:anywhere] underline underline-offset-2"
      >
        {alt || "image link"}
      </a>
    ) : null,
  p: ({ children }) => <p className="my-1.5 first:mt-0 last:mb-0">{children}</p>,
  ul: ({ children }) => <ul className="my-1.5 list-disc pl-5">{children}</ul>,
  ol: ({ children }) => <ol className="my-1.5 list-decimal pl-5">{children}</ol>,
  blockquote: ({ children }) => (
    <blockquote className="text-muted-foreground my-1.5 border-l-2 pl-3">{children}</blockquote>
  ),
  h1: ({ children }) => <p className="my-1.5 font-semibold">{children}</p>,
  h2: ({ children }) => <p className="my-1.5 font-semibold">{children}</p>,
  h3: ({ children }) => <p className="my-1.5 font-semibold">{children}</p>,
  pre: ({ children }) => (
    <pre className="bg-muted my-2 overflow-x-auto rounded-lg p-3 font-mono text-[13px]">
      {children}
    </pre>
  ),
  code: ({ children, className }) => (
    <code
      className={cn(
        "bg-muted rounded px-1 py-0.5 font-mono text-[0.875em] [overflow-wrap:anywhere]",
        className,
      )}
    >
      {children}
    </code>
  ),
};

export const Markdown = memo(function Markdown({
  children,
  className,
}: {
  children: string;
  className?: string;
}) {
  return (
    <div className={cn("[overflow-wrap:anywhere]", className)}>
      <ReactMarkdown components={components}>{children}</ReactMarkdown>
    </div>
  );
});
