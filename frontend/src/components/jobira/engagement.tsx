import { useEffect, useId, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Activity, Bookmark, BookmarkCheck, Loader2, Send } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { jobMessagesApi, jobPulseApi, savedJobsApi } from "@/lib/api";
import { describeJobAge, describePulse, pulseToneClasses, type PulseTone } from "@/lib/job-pulse";
import { errorMessage, isApiErrorStatus } from "@/lib/api-errors";
import { useAuth } from "@/lib/auth-context";
import { formatDateTime } from "@/lib/bookings";
import { useSavedJobs } from "@/lib/engagement";
import { cn } from "@/lib/utils";
import { Dialog, FormError } from "./dialog";
import { ErrorState, StatePanel } from "./state-panel";

function useJobPulse(jobId: number) {
  return useQuery({
    queryKey: ["job-pulse", jobId],
    queryFn: () => jobPulseApi.get(jobId),
    staleTime: 60_000,
    retry: false,
  });
}

// Public Job Pulse widget. It is supplementary, so it renders nothing
// while loading or if the pulse can't be read.
export function JobPulseBadge({ jobId, showMessage = false }: { jobId: number; showMessage?: boolean }) {
  const pulse = useJobPulse(jobId);

  if (!pulse.data) return null;
  const view = describePulse(pulse.data);

  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      <span className={cn("inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-semibold", pulseToneClasses[view.tone])} title={view.message}>
        <Activity className="h-3 w-3" aria-hidden="true" />
        <span className="sr-only">Job Pulse: </span>
        {view.label}
        {!view.filled && pulse.data.application_count > 0 && ` · ${pulse.data.application_count} applied`}
      </span>
      {showMessage && <span className="text-xs text-muted-foreground">{view.message}</span>}
    </span>
  );
}

const meterTone: Record<PulseTone, string> = {
  quiet: "bg-muted-foreground/40",
  active: "bg-accent",
  warm: "bg-warning",
  hot: "bg-destructive",
  filled: "bg-brand-leaf",
};

// The fuller pulse shown on a job's details: level, a 0-100 interest meter
// and the counts behind it. Renders nothing if the pulse can't be read.
export function JobPulseCard({ jobId }: { jobId: number }) {
  const pulse = useJobPulse(jobId);

  if (!pulse.data) return null;
  const data = pulse.data;
  const view = describePulse(data);
  const score = view.filled ? 100 : Math.min(100, Math.max(0, data.pulse_score));

  // Blue mixed with the card colour (not see-through), so it stays clearly
  // blue on the green details panel.
  return (
    <section className="rounded-lg border border-accent/40 bg-[color-mix(in_oklab,var(--accent)_14%,var(--card))] p-4 shadow-sm dark:bg-[color-mix(in_oklab,var(--accent)_22%,var(--card))]" aria-label="Job Pulse">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="flex items-center gap-2 text-[0.68rem] font-extrabold uppercase tracking-[0.17em] text-muted-foreground">
          <span className={cn("h-2 w-2 rounded-full", view.filled ? "bg-brand-leaf" : "animate-pulse bg-brand-leaf")} aria-hidden="true" />
          Job Pulse
        </p>
        <span className={cn("rounded-full px-2 py-0.5 text-[11px] font-semibold", pulseToneClasses[view.tone])}>{view.label}</span>
      </div>
      <p className="mt-2 text-sm font-semibold">{view.message}</p>
      {!view.filled && (
        <div className="mt-3" role="meter" aria-label="Interest level" aria-valuemin={0} aria-valuemax={100} aria-valuenow={score}>
          <div className="h-1.5 overflow-hidden rounded-full bg-muted">
            <div className={cn("h-full rounded-full transition-[width] duration-700", meterTone[view.tone])} style={{ width: `${Math.max(4, score)}%` }} />
          </div>
        </div>
      )}
      <dl className="mt-3 grid grid-cols-3 gap-2 text-center">
        <div className="rounded-md bg-card p-2">
          <dt className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">Applications</dt>
          <dd className="font-display text-lg font-semibold">{data.application_count}</dd>
        </div>
        <div className="rounded-md bg-card p-2">
          <dt className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">Last 24h</dt>
          <dd className="font-display text-lg font-semibold">{data.recent_application_count}</dd>
        </div>
        <div className="rounded-md bg-card p-2">
          <dt className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">Posted</dt>
          <dd className="font-display text-sm font-semibold leading-7">{describeJobAge(data.job_age_hours).replace("Posted ", "")}</dd>
        </div>
      </dl>
    </section>
  );
}

export function SaveJobButton({ jobId, size = "sm" }: { jobId: number; size?: "sm" | "default" }) {
  const queryClient = useQueryClient();
  const saved = useSavedJobs();
  const isSaved = (saved.data ?? []).some((item) => item.job_id === jobId);

  const toggle = useMutation({
    mutationFn: (): Promise<unknown> => (isSaved ? savedJobsApi.delete(jobId) : savedJobsApi.save(jobId)),
    onSettled: () => void queryClient.invalidateQueries({ queryKey: ["saved-jobs"] }),
  });

  return (
    <Button
      size={size}
      variant="outline"
      onClick={() => toggle.mutate()}
      disabled={saved.isLoading || toggle.isPending}
      aria-pressed={isSaved}
      title={toggle.isError ? errorMessage(toggle.error) : undefined}
    >
      {toggle.isPending ? (
        <Loader2 className="h-4 w-4 animate-spin" />
      ) : isSaved ? (
        <BookmarkCheck className="h-4 w-4 text-brand-leaf" />
      ) : (
        <Bookmark className="h-4 w-4" />
      )}
      {isSaved ? "Saved" : "Save"}
    </Button>
  );
}

const maxMessageLength = 2000;

// Messages about a job between the client and one applicant. Booking chat
// is a separate system (see chat-modal.tsx).
export function JobMessagesPanel({ jobId, counterpartId, counterpartName }: { jobId: number; counterpartId: number; counterpartName: string }) {
  const { user } = useAuth();
  const queryClient = useQueryClient();
  const inputId = useId();
  const [text, setText] = useState("");
  const endRef = useRef<HTMLDivElement | null>(null);

  const messages = useQuery({
    queryKey: ["job-messages", jobId],
    queryFn: () => jobMessagesApi.list(jobId),
    refetchInterval: 20_000,
  });

  const thread = (messages.data ?? []).filter(
    (m) =>
      (m.sender_id === user?.id && m.receiver_id === counterpartId) ||
      (m.sender_id === counterpartId && m.receiver_id === user?.id),
  );

  useEffect(() => {
    endRef.current?.scrollIntoView({ block: "nearest" });
  }, [thread.length]);

  const send = useMutation({
    mutationFn: (content: string) => jobMessagesApi.send(jobId, { receiver_id: counterpartId, content }),
    onSuccess: () => {
      setText("");
      void queryClient.invalidateQueries({ queryKey: ["job-messages", jobId] });
    },
  });

  const submit = () => {
    const content = text.trim();
    if (content && !send.isPending) send.mutate(content);
  };

  return (
    <div className="flex min-h-[320px] flex-col gap-3">
      <div className="max-h-[50vh] min-h-40 flex-1 space-y-3 overflow-y-auto rounded-lg border border-border bg-background p-3" aria-live="polite">
        {messages.isLoading ? (
          <StatePanel kind="loading" title="Loading messages…" compact />
        ) : messages.isError ? (
          isApiErrorStatus(messages.error, 403) ? (
            <StatePanel kind="forbidden" title="You can't message about this job" message="Only the client and the job's applicants can send job messages." compact />
          ) : (
            <ErrorState error={messages.error} onRetry={() => void messages.refetch()} compact />
          )
        ) : thread.length === 0 ? (
          <StatePanel kind="empty" title={`No messages with ${counterpartName} yet`} message="Ask a question about the job before you book." compact />
        ) : (
          thread.map((m) => {
            const mine = m.sender_id === user?.id;
            return (
              <div key={m.id} className={cn("flex flex-col", mine ? "items-end" : "items-start")}>
                <p
                  className={cn(
                    "max-w-[85%] whitespace-pre-wrap rounded-2xl px-3.5 py-2 text-sm",
                    mine ? "rounded-br-none bg-primary text-primary-foreground" : "rounded-bl-none bg-muted text-foreground",
                  )}
                >
                  {m.content}
                </p>
                <span className="mt-1 px-1 text-[10px] text-muted-foreground">{formatDateTime(m.created_at)}</span>
              </div>
            );
          })
        )}
        <div ref={endRef} />
      </div>

      {send.isError && <FormError>{errorMessage(send.error, "Could not send the message.")}</FormError>}

      <form
        className="flex items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <label htmlFor={inputId} className="sr-only">
          Message {counterpartName}
        </label>
        <Textarea
          id={inputId}
          value={text}
          maxLength={maxMessageLength}
          rows={2}
          placeholder={`Message ${counterpartName}…`}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey) {
              e.preventDefault();
              submit();
            }
          }}
        />
        <Button type="submit" disabled={!text.trim() || send.isPending} aria-label="Send message">
          {send.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
        </Button>
      </form>
    </div>
  );
}

export function JobMessagesDialog({
  jobId,
  jobTitle,
  counterpartId,
  counterpartName,
  onClose,
}: {
  jobId: number;
  jobTitle: string;
  counterpartId: number;
  counterpartName: string;
  onClose: () => void;
}) {
  return (
    <Dialog kicker={`Job messages · ${jobTitle}`} title={counterpartName} onClose={onClose}>
      <JobMessagesPanel jobId={jobId} counterpartId={counterpartId} counterpartName={counterpartName} />
    </Dialog>
  );
}
