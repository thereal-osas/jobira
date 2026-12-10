import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CheckCheck, Clock } from "lucide-react";
import { PortalTitle } from "./portal-shell";
import { Notice, type NoticeValue } from "./dialog";
import { ErrorState, StatePanel } from "./state-panel";
import { FilterTabs } from "./bookings";
import { Button } from "@/components/ui/button";
import { notificationsApi, type NotificationItem } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { formatDateTime } from "@/lib/bookings";
import { useNotificationMutations } from "@/lib/notifications";
import { cn } from "@/lib/utils";

export function NotificationRow({ notification, onRead, compact }: { notification: NotificationItem; onRead: (id: number) => void; compact?: boolean }) {
  return (
    <li>
      <button
        type="button"
        onClick={() => !notification.is_read && onRead(notification.id)}
        aria-label={notification.is_read ? undefined : `${notification.title}. Mark as read`}
        className={cn(
          "flex w-full items-start gap-3 rounded-lg text-left transition-colors hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
          compact ? "p-3" : "p-4",
          !notification.is_read && "bg-primary/5",
        )}
      >
        <span className={cn("mt-1.5 h-2 w-2 shrink-0 rounded-full", notification.is_read ? "bg-muted" : "bg-primary")} aria-hidden="true" />
        <span className="min-w-0 flex-1">
          <span className={cn("block font-bold text-foreground", compact ? "text-xs" : "text-sm")}>{notification.title}</span>
          <span className={cn("mt-0.5 block leading-relaxed text-muted-foreground", compact ? "text-[11px]" : "text-xs")}>{notification.message}</span>
          <span className="mt-1 flex items-center gap-1 text-[10px] text-muted-foreground">
            <Clock className="h-2.5 w-2.5" aria-hidden="true" />
            {formatDateTime(notification.created_at)}
            {!notification.is_read && <span className="sr-only"> · unread</span>}
          </span>
        </span>
      </button>
    </li>
  );
}

const tabs = [
  { value: "all", label: "All" },
  { value: "unread", label: "Unread" },
] as const;

export function NotificationsPage() {
  const [tab, setTab] = useState<"all" | "unread">("all");
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const { markRead, markAllRead } = useNotificationMutations((err) => setNotice({ tone: "error", text: errorMessage(err) }));

  const listQuery = useQuery({
    queryKey: ["notifications", tab],
    queryFn: tab === "unread" ? notificationsApi.listUnread : notificationsApi.listMine,
  });
  const countQuery = useQuery({ queryKey: ["notifications", "count"], queryFn: notificationsApi.countUnread });

  const notifications = listQuery.data ?? [];
  const unread = countQuery.data ?? 0;

  return (
    <>
      <PortalTitle
        title="Notifications"
        description="Booking updates, reminders and messages from Jobira."
        action={
          <Button variant="outline" disabled={unread === 0 || markAllRead.isPending} onClick={() => markAllRead.mutate()}>
            <CheckCheck className="h-4 w-4" />
            Mark all as read
          </Button>
        }
      />

      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <section className="dashboard-card mt-4">
        <header className="border-b border-border p-4">
          <FilterTabs
            label="Filter notifications"
            value={tab}
            onChange={setTab}
            tabs={tabs.map((t) => ({ ...t, count: t.value === "unread" ? unread : undefined }))}
          />
        </header>
        <div className="p-4">
          {listQuery.isLoading ? (
            <StatePanel kind="loading" title="Loading notifications…" />
          ) : listQuery.isError ? (
            <ErrorState error={listQuery.error} onRetry={() => void listQuery.refetch()} />
          ) : notifications.length === 0 ? (
            <StatePanel kind="empty" title={tab === "unread" ? "You're all caught up" : "No notifications yet"} />
          ) : (
            <ul className="space-y-1">
              {notifications.map((n) => (
                <NotificationRow key={n.id} notification={n} onRead={(id) => markRead.mutate(id)} />
              ))}
            </ul>
          )}
        </div>
      </section>
    </>
  );
}
