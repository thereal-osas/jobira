import { createFileRoute } from "@tanstack/react-router";
import { MyReportsPage } from "@/components/jobira/reports-page";

export const Route = createFileRoute("/client/reports")({
  head: () => ({ meta: [{ title: "Reports | Jobira" }, { name: "description", content: "Report a problem to the Jobira team and follow its progress." }] }),
  component: () => <MyReportsPage role="client" />,
});
