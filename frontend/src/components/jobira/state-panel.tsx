import type { LucideIcon } from "lucide-react";
import { AlertTriangle, Clock3, Inbox, Loader2, Lock, Sparkles } from "lucide-react";
import type { ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { classifyApiError, errorMessage, type ApiErrorKind } from "@/lib/api-errors";
import { cn } from "@/lib/utils";

export type StateKind = "loading" | "empty" | "error" | "forbidden" | "limit" | "payment-pending";

const stateDefaults: Record<StateKind, { icon: LucideIcon; title: string; tone: string }> = {
  loading: { icon: Loader2, title: "Loading…", tone: "text-muted-foreground" },
  empty: { icon: Inbox, title: "Nothing here yet", tone: "text-muted-foreground" },
  error: { icon: AlertTriangle, title: "Something went wrong", tone: "text-destructive" },
  forbidden: { icon: Lock, title: "You don't have access to this", tone: "text-warning" },
  limit: { icon: Sparkles, title: "You've reached your plan limit", tone: "text-primary" },
  "payment-pending": { icon: Clock3, title: "Payment pending", tone: "text-warning" },
};

export function StatePanel({
  kind,
  title,
  message,
  action,
  compact = false,
}: {
  kind: StateKind;
  title?: string;
  message?: ReactNode;
  action?: ReactNode;
  compact?: boolean;
}) {
  const { icon: Icon, title: defaultTitle, tone } = stateDefaults[kind];

  return (
    <div
      role={kind === "error" ? "alert" : "status"}
      aria-live={kind === "loading" ? "polite" : undefined}
      className={cn(
        "flex flex-col items-center justify-center rounded-xl border border-dashed border-border bg-card text-center",
        compact ? "gap-2 p-5" : "gap-3 p-10",
      )}
    >
      <Icon className={cn("h-6 w-6", tone, kind === "loading" && "animate-spin")} aria-hidden="true" />
      <p className="font-display text-sm font-semibold text-foreground">{title ?? defaultTitle}</p>
      {message && <p className="max-w-md text-xs leading-5 text-muted-foreground">{message}</p>}
      {action && <div className="mt-1">{action}</div>}
    </div>
  );
}

const errorKindState: Record<ApiErrorKind, { kind: StateKind; title?: string; message?: string }> = {
  unauthorized: { kind: "forbidden", title: "Your session has ended", message: "Please log in again to continue." },
  forbidden: { kind: "forbidden" },
  limit: { kind: "limit" },
  payment: { kind: "payment-pending", title: "Payment required" },
  not_found: { kind: "empty", title: "Not found" },
  invalid: { kind: "error", title: "Request was not accepted" },
  rate_limited: { kind: "error", title: "Too many requests", message: "Please wait a moment and try again." },
  network: { kind: "error", title: "Can't reach Jobira", message: "Check your connection and try again." },
  server: { kind: "error" },
};

export function ErrorState({
  error,
  onRetry,
  action,
  compact,
}: {
  error: unknown;
  onRetry?: () => void;
  action?: ReactNode;
  compact?: boolean;
}) {
  const mapped = errorKindState[classifyApiError(error)];

  return (
    <StatePanel
      kind={mapped.kind}
      title={mapped.title}
      message={mapped.message ?? errorMessage(error)}
      compact={compact}
      action={
        action ??
        (onRetry && (
          <Button variant="outline" size="sm" onClick={onRetry}>
            Try again
          </Button>
        ))
      }
    />
  );
}
