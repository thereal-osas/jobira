import { createFileRoute } from "@tanstack/react-router";
import { NotificationsPage } from "@/components/jobira/notifications";

export const Route = createFileRoute("/cleaner/notifications")({
  head: () => ({ meta: [{ title: "Notifications | Jobira" }] }),
  component: NotificationsPage,
});
