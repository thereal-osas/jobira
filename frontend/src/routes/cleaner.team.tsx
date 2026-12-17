import { createFileRoute } from "@tanstack/react-router";
import { WorkspacePage } from "@/components/jobira/workspace-page";

export const Route = createFileRoute("/cleaner/team")({
  head: () => ({ meta: [{ title: "My team | Jobira" }, { name: "description", content: "Set up your pair or team and manage who's in it." }] }),
  component: WorkspacePage,
});
