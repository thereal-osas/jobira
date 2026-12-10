import { createFileRoute } from "@tanstack/react-router";
import { BillingSuccessPage } from "@/components/jobira/billing-return";
import { requireAuth } from "@/lib/route-guards";

// Point STRIPE_SUCCESS_URL at this page, e.g. https://app.example.com/billing/success
export const Route = createFileRoute("/billing/success")({
  head: () => ({ meta: [{ title: "Payment received | Jobira" }] }),
  beforeLoad: requireAuth,
  component: BillingSuccessPage,
});
