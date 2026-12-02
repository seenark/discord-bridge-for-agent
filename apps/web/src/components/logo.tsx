import { cn } from "@relay/ui/lib/utils";

export function Logo({ className }: { className?: string }) {
  return (
    <img src="/icon.svg" alt="" aria-hidden className={cn("size-8 rounded-[28%]", className)} />
  );
}

export function Wordmark({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-2.5", className)}>
      <Logo />
      <span className="text-lg font-semibold tracking-tight">Relay</span>
    </span>
  );
}
