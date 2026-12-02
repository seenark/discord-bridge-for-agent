import { Button } from "@relay/ui/components/button";
import { Check, Copy } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { buttonClass } from "./ui-classes";

export function CopyButton({
  value,
  label = "Copy",
  variant = "outline",
  className,
  disabled,
}: {
  value: string;
  label?: string;
  variant?: "default" | "outline" | "secondary" | "ghost";
  className?: string;
  disabled?: boolean;
}) {
  const [copied, setCopied] = useState(false);

  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      toast.error("Could not copy. Select the text and copy it by hand.");
    }
  }

  return (
    <Button
      type="button"
      variant={variant}
      className={className ?? buttonClass}
      onClick={copy}
      disabled={disabled}
    >
      {copied ? <Check data-icon="inline-start" /> : <Copy data-icon="inline-start" />}
      {copied ? "Copied" : label}
    </Button>
  );
}
