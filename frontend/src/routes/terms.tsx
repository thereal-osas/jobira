import { createFileRoute, Link } from "@tanstack/react-router";
import { ContactEmail, LegalPage } from "@/components/jobira/legal";
import { LEGAL } from "@/lib/legal";

export const Route = createFileRoute("/terms")({
  head: () => ({
    meta: [
      { title: "Waiting List Terms | Jobira" },
      { name: "description", content: "The terms for joining the Jobira waiting list." },
    ],
  }),
  component: TermsPage,
});

function TermsPage() {
  return (
    <LegalPage title="Waiting List Terms">
      <h2>About the waiting list</h2>
      <p>
        The waiting list is operated by {LEGAL.operator}, for the planned UK cleaning marketplace. It allows individuals and businesses to register
        interest in the future service. Joining is free and does not require payment or the purchase of a subscription.
      </p>

      <h2>Eligibility and registration</h2>
      <p>
        You must be at least 18 years old and provide accurate contact details. If registering on behalf of a business, you must have authority to
        do so. Do not submit someone else&apos;s details without proper authority or use the form to send spam or unlawful content.
      </p>

      <h2>What registration means</h2>
      <p>
        Registration records your interest and allows us to send the registration-related communications you request. It does not create a
        marketplace account, guarantee access on a particular date, establish a contract for cleaning services, guarantee employment, work, bookings
        or earnings, or guarantee any particular price or promotional offer. Future marketplace use will be governed by separate terms presented at
        that time.
      </p>

      <h2>Launch and availability</h2>
      <p>
        We may introduce access in stages and change the proposed launch date, features or availability as development progresses. If the waiting
        list closes, we will handle your information as described in our <Link to="/privacy">Privacy Policy</Link>. Nothing in these terms excludes
        rights or remedies that cannot lawfully be excluded.
      </p>

      <h2>Leaving the waiting list and contact</h2>
      <p>
        You may leave the waiting list at any time by emailing <ContactEmail />. Optional marketing preferences may be changed separately via the
        unsubscribe link in marketing emails, or by emailing us. See our <Link to="/privacy">Privacy Policy</Link> for how we handle your
        information.
      </p>
    </LegalPage>
  );
}
