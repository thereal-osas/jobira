import { createFileRoute, Link } from "@tanstack/react-router";
import { ContactEmail, Detail, LegalPage } from "@/components/jobira/legal";
import { LEGAL } from "@/lib/legal";

export const Route = createFileRoute("/privacy")({
  head: () => ({
    meta: [
      { title: "Privacy Policy | Jobira" },
      { name: "description", content: "How Jobira uses your information when you visit jobira.uk or join the waiting list." },
    ],
  }),
  component: PrivacyPage,
});

function PrivacyPage() {
  return (
    <LegalPage title="Waiting List Privacy Policy">
      <h2>Who we are</h2>
      <p>
        Jobira is a planned UK cleaning marketplace. This notice explains how {LEGAL.operator}, uses personal information when you visit jobira.uk
        or join our waiting list. {LEGAL.controller} is the controller of that information.
      </p>
      <p>
        Contact: <ContactEmail />. Business contact address: <Detail value={LEGAL.businessAddress} missing="business contact address" />.
      </p>

      <h2>Information we collect</h2>
      <p>
        When you join, we collect your email address and whether you are looking for help, offering a service or running a business. You can also
        choose to give us your first name, the service you are interested in and your postcode. We only keep the first half of your postcode (for
        example M1), never the full postcode.
      </p>
      <p>
        We also store the date you joined, whether you agreed to receive news and updates, your referral code, who referred you if you joined with a
        friend&apos;s link, how many people have joined with your link, and the campaign or link you arrived from, if any. If you contact us, we
        retain the information you choose to provide in your enquiry.
      </p>
      <p>
        When you visit the site, our server records each request: the page or address requested, the result, how long it took and the time. It does
        not record your IP address. To prevent misuse, it briefly holds your IP address in memory (for up to 15 minutes) to count how many requests
        come from it; this is not saved. Our hosting providers may keep their own technical logs, which can include your IP address and browser
        details. See our <Link to="/cookies">Cookie Policy</Link> for what is stored on your device.
      </p>
      <p>
        Only your email address and how you are joining are needed to join. If you do not provide them, we cannot register you. The other fields
        are optional. Please do not submit identity documents, DBS certificates, payment details or other sensitive information through this
        waiting list.
      </p>

      <h2>How we use information and our lawful bases</h2>
      <ul>
        <li>
          <strong>Waiting-list administration:</strong> to record your interest, confirm your registration, manage requests to leave the list and
          provide the launch notification you expressly request. Your place on the list is worked out from how many people joined with your link,
          then from when you joined. Our proposed lawful basis is legitimate interests in operating the requested waiting list and communicating
          about it; we balance these interests against your rights.
        </li>
        <li>
          <strong>Optional marketing:</strong> if you separately opt in, we use your email address to send Jobira news, feature updates and
          promotional offers. The lawful basis is your consent. You can withdraw it at any time.
        </li>
        <li>
          <strong>Security and service improvement:</strong> we use necessary technical information to maintain the site, prevent misuse and
          investigate faults. Our proposed basis is legitimate interests in operating a safe, reliable service. We do not use optional tracking;
          see our <Link to="/cookies">Cookie Policy</Link>.
        </li>
        <li>
          <strong>Legal obligations:</strong> where required, we process information to meet our obligations or respond to lawful requests. The
          basis is legal obligation where applicable.
        </li>
      </ul>

      <h2>Who receives your information</h2>
      <p>
        We use service providers to operate the site, host and store registrations, send emails and maintain security. These providers are
        Railway (hosts our server and the database where registrations are stored), Vercel (hosts the website) and{" "}
        <Detail value={LEGAL.emailProvider} missing="email provider" /> (sends our emails). They receive only the information needed for their
        services. We may also disclose information to professional advisers or authorities where necessary and lawful.
      </p>
      <p>
        We do not publish your registration details or make them available to cleaners, recruiters or customers through the waiting list. Anyone
        you share your referral link with can see your place on the list, how many people have joined with your link, how you are joining and the
        service you chose. They cannot see your name, email address or postcode.
      </p>

      <h2>International transfers</h2>
      <p>
        <Detail
          value={LEGAL.internationalTransfers}
          missing="where data is processed outside the UK, the safeguards used and how to get a copy, or a statement that no restricted transfers happen"
        />
      </p>

      <h2>How long we keep information</h2>
      <p>
        We retain waiting-list registrations <Detail value={LEGAL.waitlistRetention} missing="retention period" /> and remove or anonymise
        information when it is no longer needed, subject to lawful retention requirements. Technical logs are retained for{" "}
        <Detail value={LEGAL.logRetention} missing="log retention period" />; backups expire after{" "}
        <Detail value={LEGAL.backupRetention} missing="backup retention period" />.
      </p>
      <p>
        If you leave the waiting list or unsubscribe, we may retain limited records of your request and communication preferences as necessary to
        honour your choice and demonstrate compliance. We review marketing data periodically and do not retain it indefinitely without a valid
        reason.
      </p>

      <h2>Your choices and rights</h2>
      <p>
        You can request access to your information, correction, deletion, restriction or portability where applicable, or object to processing
        based on legitimate interests. You can object to direct marketing at any time and withdraw consent without affecting earlier lawful
        processing. To exercise your rights, email <ContactEmail />.
      </p>
      <p>
        We may ask for information to verify your identity. We aim to respond within the applicable statutory time limits. If you are unhappy with
        our handling of your information, you can also complain to the Information Commissioner&apos;s Office at{" "}
        <a href="https://ico.org.uk/make-a-complaint/" target="_blank" rel="noopener noreferrer">
          ico.org.uk/make-a-complaint
        </a>
        .
      </p>

      <h2>Security and changes</h2>
      <p>
        We use appropriate technical and organisational measures to protect your information. We do not make decisions about you by automated means
        that have legal or similarly significant effects; the only automatic step is working out your place on the list. We may update this notice
        when our practices change and will communicate material changes as appropriate. We intend to incorporate Jobira. If responsibility for your
        data changes, we will explain that change and your rights.
      </p>
    </LegalPage>
  );
}
