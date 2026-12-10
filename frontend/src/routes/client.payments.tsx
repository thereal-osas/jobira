import { createFileRoute } from "@tanstack/react-router";
import { PlanAndBillingPage } from "@/components/jobira/billing";

export const Route = createFileRoute("/client/payments")({
  head: () => ({
    meta: [
      { title: "Plan and billing | Jobira" },
      { name: "description", content: "Your Jobira plan, usage, billing portal and job posting payments." },
    ],
  }),
  component: () => <PlanAndBillingPage role="client" />,
});
