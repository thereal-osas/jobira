import { createFileRoute } from "@tanstack/react-router";
import { WorkspacePage } from "@/components/jobira/workspace-page";

export const Route = createFileRoute("/client/company")({
  head: () => ({ meta: [{ title: "Company | Jobira" }, { name: "description", content: "Set up your company or agency and manage its team." }] }),
  component: WorkspacePage,
});
