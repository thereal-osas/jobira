import { useQuery, useQueryClient } from "@tanstack/react-query";
import { bookingsApi, workHistoryApi, type Booking, type WorkHistoryEntry } from "./api";

export function formatDateTime(value: string | null | undefined): string {
  if (!value) return "Not scheduled";
  return new Date(value).toLocaleString("en-GB", { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
}

export function formatSchedule(start: string | null | undefined, end: string | null | undefined): string {
  if (!start) return "Not scheduled";
  if (!end) return formatDateTime(start);
  const endTime = new Date(end).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
  return `${formatDateTime(start)} – ${endTime}`;
}

// Formats a YYYY-MM-DD date without shifting it through UTC.
export function formatDay(date: string, options: Intl.DateTimeFormatOptions = { weekday: "short", day: "numeric", month: "short" }): string {
  return new Date(`${date}T00:00:00`).toLocaleDateString("en-GB", options);
}

// The API only accepts "HH:MM". Accepts "09:00", "09:00:00" or a full
// timestamp and returns "09:00".
export function clock(value: string): string {
  return /(\d{2}:\d{2})/.exec(value)?.[1] ?? value;
}

export function isoDate(date: Date): string {
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 10);
}

export function todayISODate(): string {
  return isoDate(new Date());
}

export function addDays(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00`);
  d.setDate(d.getDate() + days);
  return isoDate(d);
}

// Combines a local date and time into an RFC 3339 timestamp.
export function localToRFC3339(date: string, time: string): string {
  return new Date(`${date}T${time}:00`).toISOString();
}

export function hasNoShow(booking: Booking): boolean {
  return booking.no_show_status !== "" && booking.no_show_status !== "none";
}

// No-shows can be reported from 15 minutes after the scheduled start.
export function canReportNoShow(booking: Booking, now = Date.now()): boolean {
  if (booking.status !== "confirmed" || hasNoShow(booking) || !booking.scheduled_at) return false;
  return now >= new Date(booking.scheduled_at).getTime() + 15 * 60 * 1000;
}

export type BookingItem = { booking: Booking; history?: WorkHistoryEntry };

export function bookingTitle(item: BookingItem): string {
  return item.history?.job_title || `Job #${item.booking.job_id}`;
}

export function scheduledTime(booking: Booking): number {
  return new Date(booking.scheduled_at ?? booking.created_at).getTime();
}

export function useInvalidateBookings() {
  const queryClient = useQueryClient();
  return () => {
    for (const key of [["bookings"], ["work-history"], ["booking-timeline"], ["notifications"], ["preferred-cleaners"], ["repeat-bookings"]]) {
      void queryClient.invalidateQueries({ queryKey: key });
    }
  };
}

// /bookings/me is the source of truth for status and no-shows; work history
// adds the job title, names and location. Admins can't read work history.
export function useMyBookings() {
  const bookingsQuery = useQuery({ queryKey: ["bookings", "mine"], queryFn: bookingsApi.listMine });
  const historyQuery = useQuery({ queryKey: ["work-history", "mine"], queryFn: workHistoryApi.listMine });

  const historyByBooking = new Map((historyQuery.data ?? []).map((entry) => [entry.booking_id, entry]));
  const items: BookingItem[] = (bookingsQuery.data ?? []).map((booking) => ({ booking, history: historyByBooking.get(booking.id) }));

  return { bookingsQuery, historyQuery, items };
}
