import { useQuery } from "@tanstack/react-query";
import { CalendarDays, Loader2 } from "lucide-react";
import { availabilityApi, type CalendarSlot } from "@/lib/api";
import { errorMessage, isApiErrorStatus } from "@/lib/api-errors";
import { addDays, clock, formatDay, todayISODate } from "@/lib/bookings";
import { cn } from "@/lib/utils";

const slotTone: Record<string, string> = {
  available: "bg-soft-green text-brand-leaf",
  busy: "bg-warning/15 text-warning",
  unavailable: "bg-secondary text-muted-foreground",
};

const sourceLabel: Record<string, string> = {
  recurring: "Weekly hours",
  specific: "Date slot",
  override: "Override",
  block: "Time off",
};

function groupByDate(slots: CalendarSlot[]): [string, CalendarSlot[]][] {
  const groups = new Map<string, CalendarSlot[]>();
  for (const slot of slots) {
    groups.set(slot.date, [...(groups.get(slot.date) ?? []), slot]);
  }
  return [...groups.entries()];
}

// Shows what the public calendar endpoint returns. Reasons are only shown to
// the cleaner themselves because time-off reasons can be personal.
export function CleanerCalendar({ cleanerId, days = 14, showReasons = false }: { cleanerId: number; days?: number; showReasons?: boolean }) {
  const from = todayISODate();
  const to = addDays(from, days - 1);

  const calendarQuery = useQuery({
    queryKey: ["availability", "calendar", cleanerId, from, to],
    queryFn: () => availabilityApi.getCalendar(cleanerId, from, to),
  });

  if (calendarQuery.isLoading) {
    return <Loader2 className="h-4 w-4 animate-spin text-muted-foreground" aria-label="Loading availability" />;
  }

  if (calendarQuery.isError) {
    return <p className="text-xs text-destructive">{errorMessage(calendarQuery.error, "Couldn't load availability.")}</p>;
  }

  const groups = groupByDate(calendarQuery.data ?? []);

  if (groups.length === 0) {
    return <p className="text-xs text-muted-foreground">No availability published for the next {days} days.</p>;
  }

  return (
    <ul className="space-y-2">
      {groups.map(([date, slots]) => (
        <li key={date} className="grid gap-1.5 sm:grid-cols-[120px_1fr] sm:items-start">
          <span className="text-xs font-semibold">{formatDay(date)}</span>
          <span className="flex flex-wrap gap-1.5">
            {slots.map((slot, index) => (
              <span
                key={`${slot.source}-${slot.start_time}-${index}`}
                className={cn("rounded px-2 py-0.5 text-[11px] font-medium", slotTone[slot.status] ?? slotTone.unavailable)}
                title={showReasons && slot.reason ? slot.reason : undefined}
              >
                {clock(slot.start_time)}–{clock(slot.end_time)} · <span className="capitalize">{slot.status}</span>
                <span className="opacity-70"> · {sourceLabel[slot.source] ?? slot.source}</span>
                {showReasons && slot.reason && <span className="opacity-70"> · {slot.reason}</span>}
              </span>
            ))}
          </span>
        </li>
      ))}
    </ul>
  );
}

export function NextAvailableSummary({ cleanerId }: { cleanerId: number }) {
  const nextQuery = useQuery({
    queryKey: ["availability", "next", cleanerId],
    queryFn: () => availabilityApi.getNextAvailable(cleanerId),
    retry: (count, err) => !isApiErrorStatus(err, 404) && count < 2,
  });

  if (nextQuery.isLoading) return null;

  return (
    <p className="flex items-center gap-2 text-xs">
      <CalendarDays className="h-3.5 w-3.5 text-brand-leaf" aria-hidden="true" />
      {nextQuery.data ? (
        <span>
          Next available{" "}
          <strong>
            {formatDay(nextQuery.data.date)}, {clock(nextQuery.data.start_time)}–{clock(nextQuery.data.end_time)}
          </strong>
        </span>
      ) : isApiErrorStatus(nextQuery.error, 404) ? (
        <span className="text-muted-foreground">No availability in the next 30 days</span>
      ) : (
        <span className="text-muted-foreground">Availability unavailable right now</span>
      )}
    </p>
  );
}
