import { useState } from "react";
import { Check, Copy } from "lucide-react";
import { useCleanerName } from "@/lib/cleaner-names";
import { cn } from "@/lib/utils";

export function CleanerName({ cleanerId, name }: { cleanerId: number; name?: string }) {
  return <>{useCleanerName(cleanerId, name)}</>;
}

// A cleaner's short ID, e.g. JB-7KQ4M.
export function CleanerCode({ code, className }: { code?: string; className?: string }) {
  if (!code) return null;
  return (
    <span className={cn("rounded bg-secondary px-1.5 py-0.5 font-mono text-[0.68rem] font-semibold tracking-wide text-muted-foreground", className)}>
      {code}
    </span>
  );
}

// The signed-in cleaner's own ID, with a button to copy it.
export function MyJobiraId({ code }: { code?: string }) {
  const [copied, setCopied] = useState(false);
  if (!code) return null;

  const copy = () => {
    void navigator.clipboard?.writeText(code).then(() => {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    });
  };

  return (
    <p className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
      Your Jobira ID
      <CleanerCode code={code} className="text-xs text-foreground" />
      <button type="button" onClick={copy} className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-xs font-semibold text-primary hover:bg-hover">
        {copied ? <Check className="h-3.5 w-3.5" aria-hidden="true" /> : <Copy className="h-3.5 w-3.5" aria-hidden="true" />}
        {copied ? "Copied" : "Copy"}
      </button>
      <span className="sr-only" aria-live="polite">
        {copied ? "Jobira ID copied" : ""}
      </span>
    </p>
  );
}
