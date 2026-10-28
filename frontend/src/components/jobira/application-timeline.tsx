import { useQuery } from "@tanstack/react-query";
import { Loader2 } from "lucide-react";
import { applicationsApi } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";

export function ApplicationTimelineList({ applicationId }: { applicationId: number }) {
  const timelineQuery = useQuery({
    queryKey: ["application-timeline", applicationId],
    queryFn: () => applicationsApi.getTimeline(applicationId),
  });

  const events = timelineQuery.data?.events ?? [];

  return (
    <div>
      <p className="text-[11px] font-bold uppercase tracking-wider text-muted-foreground">Timeline</p>
      {timelineQuery.isLoading ? (
        <Loader2 className="mt-2 h-4 w-4 animate-spin text-muted-foreground" aria-label="Loading timeline" />
      ) : timelineQuery.isError ? (
        <p className="mt-2 text-xs text-destructive">{errorMessage(timelineQuery.error, "Couldn't load the timeline.")}</p>
      ) : events.length === 0 ? (
        <p className="mt-2 text-xs text-muted-foreground">No events recorded yet.</p>
      ) : (
        <ol className="mt-2 space-y-2 border-l border-border pl-3">
          {events.map((event) => (
            <li key={event.id} className="text-xs">
              <span className="font-semibold capitalize">{event.status.replaceAll("_", " ")}</span>
              <span className="text-muted-foreground">
                {" "}
                · {new Date(event.created_at).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}
              </span>
              {event.note && <p className="text-muted-foreground">{event.note}</p>}
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}
