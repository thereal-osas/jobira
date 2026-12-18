import { createFileRoute } from "@tanstack/react-router";
import { ContactEmail, LegalPage } from "@/components/jobira/legal";

export const Route = createFileRoute("/cookies")({
  head: () => ({
    meta: [
      { title: "Cookie Policy | Jobira" },
      { name: "description", content: "What the Jobira website stores on your device, and why." },
    ],
  }),
  component: CookiesPage,
});

// Everything the site stores on a device. Keep this in step with the code:
// search the frontend for localStorage and sessionStorage when changing it.
const inventory = [
  {
    name: "jobira_waitlist_code (local storage)",
    when: "When you join the waiting list on this device",
    purpose: "Remembers your referral code, so this device shows your place on the list and your link when you come back.",
    duration: 'Until you clear your browser data or choose "Not you? Sign up with a different email"',
    category: "Strictly necessary for a feature you use",
  },
  {
    name: "jobira-theme-override (local storage)",
    when: "Only if you choose light or dark mode yourself",
    purpose: "Remembers the look you chose. Otherwise the site follows the time of day and stores nothing.",
    duration: "Until you clear your browser data or switch back to automatic",
    category: "A preference you set",
  },
  {
    name: "jobira_auth_token and jobira_auth_user (local storage)",
    when: "Only when you sign in. Before launch, only the Jobira team can sign in",
    purpose: "Keeps you signed in.",
    duration: "Until you log out. Sign-ins expire after 24 hours",
    category: "Strictly necessary",
  },
  {
    name: "jobira.pendingPaygJob (session storage)",
    when: "Not used by the waiting list. After launch, only while paying for a job",
    purpose: "Remembers which job you were paying for when you come back from the payment page.",
    duration: "Removed once read, or when you close the tab",
    category: "Strictly necessary",
  },
];

function CookiesPage() {
  return (
    <LegalPage title="Cookie Policy">
      <h2>What cookies and similar technologies are</h2>
      <p>
        Cookies are small files stored on a device. Websites may also use local storage, scripts and other technologies to store or access
        information on a device. This policy explains the technologies used by the Jobira waiting-list website and how you can manage them.
      </p>

      <h2>How Jobira uses them</h2>
      <p>
        <strong>We do not use cookies.</strong> We do not use analytics, advertising or tracking technologies, and we do not load content from
        other companies: our fonts and images are served from our own site. Our emails do not contain tracking images. Links to share your
        referral link, such as WhatsApp, only contact that service if you click them.
      </p>
      <p>
        The site stores a few items in your browser&apos;s local storage or session storage, listed below. All are first-party (set by Jobira only)
        and are used only to provide what you ask for. Technologies necessary to provide the service you request may operate without optional
        cookie consent.
      </p>

      <h2>What we store</h2>
      {inventory.map((item) => (
        <section key={item.name}>
          <h3>{item.name}</h3>
          <ul>
            <li>
              <strong>Provider:</strong> Jobira (first-party)
            </li>
            <li>
              <strong>When:</strong> {item.when}
            </li>
            <li>
              <strong>Purpose:</strong> {item.purpose}
            </li>
            <li>
              <strong>Duration:</strong> {item.duration}
            </li>
            <li>
              <strong>Category:</strong> {item.category}
            </li>
          </ul>
        </section>
      ))}

      <h2>Your choices</h2>
      <p>
        Because we do not use optional technologies, there is nothing to accept or reject and no cookie banner. You can clear this information at
        any time in your browser settings. If you do, this device will no longer show your place on the list (you stay on the list) and you will
        need to sign in again. If we ever add optional technologies, we will ask for your permission first and update this policy.
      </p>
      <p>
        For questions, contact <ContactEmail />.
      </p>
    </LegalPage>
  );
}
