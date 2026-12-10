import { createFileRoute } from "@tanstack/react-router";
import { BillingCancelPage } from "@/components/jobira/billing-return";

// Point STRIPE_CANCEL_URL at this page, e.g. https://app.example.com/billing/cancel
export const Route = createFileRoute("/billing/cancel")({
  head: () => ({ meta: [{ title: "Checkout cancelled | Jobira" }] }),
  component: BillingCancelPage,
});
