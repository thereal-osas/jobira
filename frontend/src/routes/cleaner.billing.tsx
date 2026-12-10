import { createFileRoute } from "@tanstack/react-router";
import { PlanAndBillingPage } from "@/components/jobira/billing";

export const Route = createFileRoute("/cleaner/billing")({
  head: () => ({
    meta: [
      { title: "Plan and billing | Jobira" },
      { name: "description", content: "Your Jobira plan, usage and billing portal." },
    ],
  }),
  component: () => <PlanAndBillingPage role="cleaner" />,
});
