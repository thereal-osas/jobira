import { createFileRoute } from "@tanstack/react-router";
import { NotificationsPage } from "@/components/jobira/notifications";

export const Route = createFileRoute("/admin/notifications")({
  head: () => ({ meta: [{ title: "Notifications | Jobira" }] }),
  component: NotificationsPage,
});
