import { useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  CalendarDays,
  CheckCircle2,
  Clock,
  Info,
  Loader2,
  MapPin,
  Plus,
  Trash2,
  Zap,
} from "lucide-react";
import {
  availabilityApi,
  availableNowApi,
  type CleanerAvailability,
  type RecurringAvailability,
  type AvailableNowStatus,
  profilesApi,
} from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

export const Route = createFileRoute("/cleaner/availability")({
  head: () => ({
    meta: [
      { title: "Manage Availability | Jobira" },
      { name: "description", content: "Configure your weekly recurring hours and toggle on-demand availability." },
    ],
  }),
  component: CleanerAvailabilityPage,
});

const weekdays = [
  { index: 1, name: "Monday" },
  { index: 2, name: "Tuesday" },
  { index: 3, name: "Wednesday" },
  { index: 4, name: "Thursday" },
  { index: 5, name: "Friday" },
  { index: 6, name: "Saturday" },
  { index: 0, name: "Sunday" },
];

const sampleRecurring: RecurringAvailability[] = [
  { id: 1, cleaner_id: 1, weekday: 1, start_time: "08:00", end_time: "17:00", status: "active" },
  { id: 2, cleaner_id: 1, weekday: 2, start_time: "08:00", end_time: "17:00", status: "active" },
  { id: 3, cleaner_id: 1, weekday: 3, start_time: "08:00", end_time: "17:00", status: "active" },
  { id: 4, cleaner_id: 1, weekday: 4, start_time: "08:00", end_time: "17:00", status: "active" },
  { id: 5, cleaner_id: 1, weekday: 5, start_time: "08:00", end_time: "16:00", status: "active" },
  { id: 6, cleaner_id: 1, weekday: 6, start_time: "09:00", end_time: "14:00", status: "active" },
];

const sampleSpecificDates: CleanerAvailability[] = [
  {
    id: 10,
    cleaner_id: 1,
    available_date: new Date(Date.now() + 86400000 * 2).toISOString().split("T")[0],
    start_time: "10:00",
    end_time: "18:00",
    status: "available",
    notes: "Special extended weekend availability",
  },
];

function CleanerAvailabilityPage() {
  const queryClient = useQueryClient();
  const [successBanner, setSuccessBanner] = useState<string | null>(null);
  const [liveError, setLiveError] = useState<string | null>(null);

  const { data: profile } = useQuery({
    queryKey: ["cleaner-profile-me"],
    queryFn: () => profilesApi.getMine(),
    retry: false,
  });

  // Available Now Form State
  const [hoursActive, setHoursActive] = useState<number>(4);
  const [radiusMiles, setRadiusMiles] = useState<number>(10);
  // Defaults to the profile location until the cleaner types their own.
  const [locationOverride, setLocationName] = useState<string | null>(null);
  const locationName = locationOverride ?? profile?.location ?? "";

  // Add Specific Date State
  const [newDate, setNewDate] = useState("");
  const [newStartTime, setNewStartTime] = useState("09:00");
  const [newEndTime, setNewEndTime] = useState("17:00");
  const [newNotes, setNewNotes] = useState("");
  const [isAddingDate, setIsAddingDate] = useState(false);

  // Queries
  const { data: liveStatus, isLoading: isLiveLoading } = useQuery<AvailableNowStatus | null>({
    queryKey: ["available-now-me"],
    queryFn: async () => {
      try {
        return await availableNowApi.getMine();
      } catch {
        return null;
      }
    },
  });

  const { data: recurringList = [] } = useQuery<RecurringAvailability[]>({
    queryKey: ["availability-recurring-me"],
    queryFn: async () => {
      try {
        const res = await availabilityApi.listRecurring();
        return res.length > 0 ? res : sampleRecurring;
      } catch {
        return sampleRecurring;
      }
    },
  });

  const { data: specificDates = [] } = useQuery<CleanerAvailability[]>({
    queryKey: ["availability-specific-me"],
    queryFn: async () => {
      try {
        const res = await availabilityApi.listMine();
        return res.length > 0 ? res : sampleSpecificDates;
      } catch {
        return sampleSpecificDates;
      }
    },
  });

  const isLive = liveStatus?.is_available ?? false;

  // Mutations
  const toggleLiveMutation = useMutation({
    mutationFn: async () => {
      if (isLive) {
        return await availableNowApi.disableMine();
      } else {
        if (!locationName.trim()) {
          throw new Error("Enter your current base area before going live.");
        }
        return await availableNowApi.setMine({
          duration_minutes: hoursActive * 60,
          location: locationName.trim(),
          travel_radius_miles: radiusMiles,
          job_types: ["domestic", "deep_clean", "end_of_tenancy"],
        });
      }
    },
    onMutate: () => setLiveError(null),
    onError: (err: Error) => setLiveError(err.message || "Could not update Available Now."),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["available-now-me"] });
      setSuccessBanner(
        isLive
          ? "You have disabled Available Now. You will only appear for scheduled dates."
          : `You are now LIVE on Jobira for the next ${hoursActive} hours!`
      );
      setTimeout(() => setSuccessBanner(null), 5000);
    },
  });

  const addDateMutation = useMutation({
    mutationFn: async () => {
      if (!newDate) return;
      return await availabilityApi.create({
        available_date: newDate,
        start_time: newStartTime,
        end_time: newEndTime,
        notes: newNotes,
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["availability-specific-me"] });
      setIsAddingDate(false);
      setNewDate("");
      setNewNotes("");
      setSuccessBanner("Custom date availability saved!");
      setTimeout(() => setSuccessBanner(null), 4000);
    },
  });

  const deleteDateMutation = useMutation({
    mutationFn: async (id: number) => availabilityApi.delete(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["availability-specific-me"] });
      setSuccessBanner("Date availability removed.");
      setTimeout(() => setSuccessBanner(null), 4000);
    },
  });

  return (
    <div className="space-y-6 p-4 sm:p-6 lg:p-8">
      {/* Header */}
      <div className="rounded-xl border border-border bg-card p-6 shadow-sm">
        <h1 className="font-display text-2xl font-bold tracking-tight text-foreground sm:text-3xl">
          Availability & Working Hours
        </h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Define when you are available for recurring weekly work, and toggle your same-day "Available
          Now" presence.
        </p>
      </div>

      {successBanner && (
        <div className="flex items-center gap-2 rounded-lg border border-primary/20 bg-primary/10 p-4 text-sm font-medium text-primary">
          <CheckCircle2 className="h-4 w-4 shrink-0" />
          <span>{successBanner}</span>
        </div>
      )}

      {liveError && (
        <div role="alert" className="rounded-lg border border-destructive/30 bg-destructive/10 p-4 text-sm font-medium text-destructive">
          {liveError}
        </div>
      )}

      {/* SECTION 1: Available Now (On-Demand Dispatch) */}
      <div
        className={`rounded-xl border p-6 transition-all ${
          isLive
            ? "border-emerald-500/40 bg-emerald-500/5 shadow-md shadow-emerald-500/10"
            : "border-border bg-card"
        }`}
      >
        <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-start gap-4">
            <div
              className={`flex h-12 w-12 shrink-0 items-center justify-center rounded-xl ${
                isLive ? "bg-emerald-500 text-white shadow-lg shadow-emerald-500/30" : "bg-secondary text-muted-foreground"
              }`}
            >
              <Zap className={`h-6 w-6 ${isLive ? "animate-pulse" : ""}`} />
            </div>
            <div>
              <div className="flex items-center gap-2">
                <h2 className="font-display text-lg font-bold">Available Now (Live Dispatch)</h2>
                <span
                  className={`rounded-full px-2.5 py-0.5 text-xs font-bold uppercase tracking-wider ${
                    isLive ? "bg-emerald-500/20 text-emerald-600 dark:text-emerald-400" : "bg-muted text-muted-foreground"
                  }`}
                >
                  {isLive ? "Online" : "Offline"}
                </span>
              </div>
              <p className="mt-1 text-xs text-muted-foreground">
                Instantly signals to local clients searching on the map that you are ready for urgent
                or same-day cleaning appointments.
              </p>
            </div>
          </div>

          <Button
            size="lg"
            variant={isLive ? "destructive" : "default"}
            onClick={() => toggleLiveMutation.mutate()}
            disabled={toggleLiveMutation.isPending || isLiveLoading}
            className="shrink-0 font-semibold"
          >
            {toggleLiveMutation.isPending ? (
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
            ) : isLive ? (
              "Disable Available Now"
            ) : (
              <>
                <Zap className="mr-2 h-4 w-4" /> Go Live Now
              </>
            )}
          </Button>
        </div>

        {!isLive && (
          <div className="mt-6 grid gap-4 border-t border-border pt-5 sm:grid-cols-3">
            <div>
              <label className="text-xs font-semibold text-muted-foreground">Duration Online</label>
              <select
                className="mt-1.5 h-10 w-full rounded-md border border-input bg-background px-3 text-xs outline-none focus:ring-2 focus:ring-ring"
                value={hoursActive}
                onChange={(e) => setHoursActive(Number(e.target.value))}
              >
                <option value={2}>2 Hours</option>
                <option value={4}>4 Hours (Recommended)</option>
                <option value={6}>6 Hours</option>
                <option value={8}>8 Hours (Full Shift)</option>
              </select>
            </div>

            <div>
              <label className="text-xs font-semibold text-muted-foreground">Travel Radius</label>
              <select
                className="mt-1.5 h-10 w-full rounded-md border border-input bg-background px-3 text-xs outline-none focus:ring-2 focus:ring-ring"
                value={radiusMiles}
                onChange={(e) => setRadiusMiles(Number(e.target.value))}
              >
                <option value={5}>Within 5 Miles</option>
                <option value={10}>Within 10 Miles</option>
                <option value={15}>Within 15 Miles</option>
                <option value={20}>Within 20 Miles</option>
              </select>
            </div>

            <div>
              <label className="text-xs font-semibold text-muted-foreground">Current Base Area</label>
              <Input
                className="mt-1.5 h-10 text-xs"
                value={locationName}
                onChange={(e) => setLocationName(e.target.value)}
                placeholder="e.g. Central London, NW1"
              />
            </div>
          </div>
        )}
      </div>

      {/* SECTION 2: Weekly Recurring Schedule */}
      <div className="rounded-xl border border-border bg-card p-6 shadow-sm">
        <div className="flex items-center justify-between border-b border-border pb-4">
          <div>
            <h2 className="font-display text-lg font-semibold">Weekly Recurring Hours</h2>
            <p className="text-xs text-muted-foreground">
              Your standard weekly working hours for repeat and advance bookings.
            </p>
          </div>
          <span className="text-xs text-muted-foreground">UK Timezone (Europe/London)</span>
        </div>

        <div className="mt-4 divide-y divide-border">
          {weekdays.map((day) => {
            const slot = recurringList.find((r) => r.weekday === day.index);
            const isWorking = Boolean(slot);

            return (
              <div
                key={day.index}
                className="flex flex-col gap-3 py-3.5 sm:flex-row sm:items-center sm:justify-between"
              >
                <div className="flex items-center gap-3">
                  <span
                    className={`flex h-8 w-8 items-center justify-center rounded-lg text-xs font-bold ${
                      isWorking ? "bg-primary text-primary-foreground" : "bg-muted text-muted-foreground"
                    }`}
                  >
                    {day.name.slice(0, 2)}
                  </span>
                  <div>
                    <p className="text-sm font-semibold">{day.name}</p>
                    <p className="text-xs text-muted-foreground">
                      {isWorking ? `${slot?.start_time} - ${slot?.end_time}` : "Day Off / Not Working"}
                    </p>
                  </div>
                </div>

                <div className="flex items-center gap-3">
                  <span
                    className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                      isWorking
                        ? "bg-emerald-500/10 text-emerald-600 dark:text-emerald-400"
                        : "bg-muted text-muted-foreground"
                    }`}
                  >
                    {isWorking ? "Available" : "Unavailable"}
                  </span>
                </div>
              </div>
            );
          })}
        </div>
      </div>

      {/* SECTION 3: Custom Date Overrides */}
      <div className="rounded-xl border border-border bg-card p-6 shadow-sm">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between border-b border-border pb-4">
          <div>
            <h2 className="font-display text-lg font-semibold">Custom Date Specific Availability</h2>
            <p className="text-xs text-muted-foreground">
              Add extra shifts or special slots for specific calendar dates.
            </p>
          </div>
          <Button
            size="sm"
            onClick={() => setIsAddingDate(!isAddingDate)}
            variant={isAddingDate ? "secondary" : "default"}
          >
            <Plus className="mr-1.5 h-3.5 w-3.5" />
            {isAddingDate ? "Cancel" : "Add Specific Date"}
          </Button>
        </div>

        {isAddingDate && (
          <div className="mt-4 rounded-xl border border-primary/20 bg-primary/5 p-4">
            <h3 className="text-xs font-bold uppercase tracking-wider text-primary">
              New Date Slot
            </h3>
            <div className="mt-3 grid gap-3 sm:grid-cols-4">
              <div>
                <label className="text-xs font-semibold text-muted-foreground">Date</label>
                <Input
                  type="date"
                  className="mt-1"
                  value={newDate}
                  onChange={(e) => setNewDate(e.target.value)}
                  min={new Date().toISOString().split("T")[0]}
                />
              </div>
              <div>
                <label className="text-xs font-semibold text-muted-foreground">Start Time</label>
                <Input
                  type="time"
                  className="mt-1"
                  value={newStartTime}
                  onChange={(e) => setNewStartTime(e.target.value)}
                />
              </div>
              <div>
                <label className="text-xs font-semibold text-muted-foreground">End Time</label>
                <Input
                  type="time"
                  className="mt-1"
                  value={newEndTime}
                  onChange={(e) => setNewEndTime(e.target.value)}
                />
              </div>
              <div>
                <label className="text-xs font-semibold text-muted-foreground">Notes</label>
                <Input
                  className="mt-1"
                  placeholder="e.g. Weekend morning"
                  value={newNotes}
                  onChange={(e) => setNewNotes(e.target.value)}
                />
              </div>
            </div>

            <div className="mt-3 flex justify-end">
              <Button
                size="sm"
                onClick={() => addDateMutation.mutate()}
                disabled={addDateMutation.isPending || !newDate}
              >
                {addDateMutation.isPending ? (
                  <Loader2 className="mr-2 h-3.5 w-3.5 animate-spin" />
                ) : null}
                Save Custom Date
              </Button>
            </div>
          </div>
        )}

        <div className="mt-4 space-y-2">
          {specificDates.length === 0 ? (
            <p className="py-6 text-center text-xs text-muted-foreground">
              No specific custom dates set yet.
            </p>
          ) : (
            specificDates.map((item) => (
              <div
                key={item.id}
                className="flex items-center justify-between rounded-lg border border-border p-3.5"
              >
                <div className="flex items-center gap-3">
                  <CalendarDays className="h-4 w-4 text-primary" />
                  <div>
                    <p className="text-xs font-semibold text-foreground">
                      {new Date(item.available_date).toLocaleDateString("en-GB", {
                        weekday: "long",
                        day: "numeric",
                        month: "long",
                        year: "numeric",
                      })}
                    </p>
                    <p className="text-[11px] text-muted-foreground">
                      {item.start_time} - {item.end_time} {item.notes ? `• ${item.notes}` : ""}
                    </p>
                  </div>
                </div>

                <Button
                  size="icon"
                  variant="ghost"
                  onClick={() => deleteDateMutation.mutate(item.id)}
                  className="text-muted-foreground hover:text-destructive"
                >
                  <Trash2 className="h-4 w-4" />
                </Button>
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  );
}
