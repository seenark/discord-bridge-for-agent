import { Label } from "@relay/ui/components/label";
import { cn } from "@relay/ui/lib/utils";
import { useId, type ReactElement, type ReactNode, cloneElement } from "react";

/** Label + control + hint with the id wiring done once. The control must accept `id` and `aria-describedby`. */
export function Field({
  label,
  hint,
  children,
  className,
}: {
  label: string;
  hint?: ReactNode;
  children: ReactElement<{ id?: string; "aria-describedby"?: string }>;
  className?: string;
}) {
  const id = useId();
  const hintId = `${id}-hint`;
  return (
    <div className={cn("flex flex-col gap-1.5", className)}>
      <Label htmlFor={id} className="text-sm font-medium">
        {label}
      </Label>
      {cloneElement(children, { id, "aria-describedby": hint ? hintId : undefined })}
      {hint && (
        <p id={hintId} className="text-muted-foreground text-[length:var(--text-meta)]">
          {hint}
        </p>
      )}
    </div>
  );
}
