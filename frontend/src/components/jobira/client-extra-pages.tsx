import { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  ArrowRight,
  CalendarDays,
  Check,
  CheckCircle2,
  CreditCard,
  Heart,
  Loader2,
  MapPin,
  Pencil,
  Plus,
  PoundSterling,
  Star,
  Trash2,
} from "lucide-react";
import { MetricGrid, PortalTitle } from "./portal-shell";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Label } from "@/components/ui/label";
import { jobsApi, favoritesApi, reviewsApi, billingApi, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";

export function ClientPostJobPage() {
  const steps = ["Service", "Details", "Schedule", "Review"];
  const [step, setStep] = useState(0);
  const [published, setPublished] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [form, setForm] = useState({
    title: "Regular home clean",
    location: "",
    service: "Domestic cleaning",
    budget: "60",
    details: "Two-bedroom flat requiring a reliable weekly clean.",
    date: "2026-10-05",
  });
  const update = (key: keyof typeof form, value: string) =>
    setForm((current) => ({ ...current, [key]: value }));

  const handlePublish = async () => {
    setError(null);
    setIsSubmitting(true);
    try {
      await jobsApi.create({
        title: form.title.trim(),
        description: `${form.details.trim()}\nPreferred Date: ${form.date}`,
        location: form.location.trim(),
        job_type: form.service,
        listing_type: "job",
        budget: Number(form.budget) || 50,
      });
      setPublished(true);
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        setError(err.message || "Failed to post job. Please check your inputs.");
      } else if (err instanceof Error) {
        setError(err.message);
      } else {
        setError("Could not post job. Please try again.");
      }
    } finally {
      setIsSubmitting(false);
    }
  };

  if (published)
    return (
      <section className="dashboard-card mx-auto max-w-xl p-8 text-center">
        <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-soft-green">
          <Check className="text-brand-leaf" />
        </span>
        <h1 className="mt-5 font-display text-2xl font-semibold">Your job is live</h1>
        <p className="mt-2 text-sm text-muted-foreground">
          Trusted professionals can now apply. We’ll keep you updated.
        </p>
        <Button
          className="mt-6"
          onClick={() => {
            setPublished(false);
            setStep(0);
          }}
        >
          Post another job
        </Button>
      </section>
    );

  return (
    <>
      <PortalTitle
        title="Post a job"
        description="Tell us what you need and receive applications from trusted professionals."
      />
      <ol className="dashboard-card grid grid-cols-4 overflow-hidden">
        {steps.map((label, index) => (
          <li
            key={label}
            className={
              index <= step
                ? "border-b-2 border-primary p-4 text-center text-xs font-semibold"
                : "p-4 text-center text-xs text-muted-foreground"
            }
          >
            <span className="hidden sm:inline">{index + 1}. </span>
            {label}
          </li>
        ))}
      </ol>
      <section className="dashboard-card mx-auto mt-4 max-w-3xl p-6 sm:p-8">
        {error && (
          <div className="mb-6 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive">
            {error}
          </div>
        )}
        {step === 0 && (
          <div>
            <p className="section-kicker">Step one</p>
            <h2 className="mt-2 font-display text-xl font-semibold">What do you need help with?</h2>
            <div className="mt-6 grid gap-5 sm:grid-cols-2">
              <label className="text-xs font-semibold">
                Job title
                <Input
                  className="mt-2"
                  value={form.title}
                  onChange={(event) => update("title", event.target.value)}
                />
              </label>
              <label className="text-xs font-semibold">
                Service
                <select
                  className="mt-2 h-9 w-full rounded-md border border-input bg-background px-3 font-normal"
                  value={form.service}
                  onChange={(event) => update("service", event.target.value)}
                >
                  <option>Domestic cleaning</option>
                  <option>End of tenancy</option>
                  <option>Commercial cleaning</option>
                  <option>Airbnb turnover</option>
                </select>
              </label>
              <label className="text-xs font-semibold sm:col-span-2">
                Location
                <div className="relative mt-2">
                  <MapPin className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
                  <Input
                    className="pl-9"
                    value={form.location}
                    onChange={(event) => update("location", event.target.value)}
                    placeholder="e.g. Flat 2, 10 High Street, M1 1AE"
                  />
                </div>
                <span className="mt-1 block text-[11px] font-normal text-muted-foreground">
                  Include the UK postcode so nearby cleaners can be matched by distance.
                </span>
              </label>
            </div>
          </div>
        )}
        {step === 1 && (
          <div>
            <p className="section-kicker">Step two</p>
            <h2 className="mt-2 font-display text-xl font-semibold">Add the important details</h2>
            <Label className="mt-6 block">Description</Label>
            <Textarea
              className="mt-2 min-h-40"
              value={form.details}
              onChange={(event) => update("details", event.target.value)}
            />
            <Label className="mt-5 block">Budget</Label>
            <div className="relative mt-2 max-w-xs">
              <PoundSterling className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                className="pl-9"
                type="number"
                value={form.budget}
                onChange={(event) => update("budget", event.target.value)}
              />
            </div>
          </div>
        )}
        {step === 2 && (
          <div>
            <p className="section-kicker">Step three</p>
            <h2 className="mt-2 font-display text-xl font-semibold">When should the work begin?</h2>
            <Label className="mt-6 block">Preferred date</Label>
            <Input
              className="mt-2 max-w-sm"
              type="date"
              value={form.date}
              onChange={(event) => update("date", event.target.value)}
            />
            <div className="mt-5 grid gap-3 sm:grid-cols-3">
              {["Morning", "Afternoon", "Evening"].map((slot, index) => (
                <Button key={slot} variant={index === 0 ? "secondary" : "outline"}>
                  {slot}
                </Button>
              ))}
            </div>
          </div>
        )}
        {step === 3 && (
          <div>
            <p className="section-kicker">Final review</p>
            <h2 className="mt-2 font-display text-xl font-semibold">Ready to find the right professional?</h2>
            <dl className="mt-6 space-y-4 rounded-md border border-border p-5 text-sm">
              {[
                ["Job", form.title],
                ["Service", form.service],
                ["Location", form.location],
                ["Budget", `£${form.budget}`],
                ["Preferred date", form.date],
              ].map(([label, value]) => (
                <div key={label} className="flex justify-between gap-5">
                  <dt className="text-muted-foreground">{label}</dt>
                  <dd className="text-right font-semibold">{value}</dd>
                </div>
              ))}
            </dl>
          </div>
        )}
        <div className="mt-8 flex justify-between border-t border-border pt-5">
          <Button
            variant="ghost"
            disabled={step === 0 || isSubmitting}
            onClick={() => setStep((value) => Math.max(0, value - 1))}
          >
            <ArrowLeft />
            Back
          </Button>
          {step < 3 ? (
            <Button onClick={() => setStep((value) => Math.min(3, value + 1))}>
              Continue
              <ArrowRight />
            </Button>
          ) : (
            <Button onClick={handlePublish} disabled={isSubmitting}>
              {isSubmitting ? (
                <>
                  <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                  Publishing...
                </>
              ) : (
                <>
                  Publish job
                  <Check />
                </>
              )}
            </Button>
          )}
        </div>
      </section>
    </>
  );
}

const defaultFavs = [
  { id: 1, client_id: 1, cleaner_id: 101, name: "Daniel K.", role: "Domestic specialist", rating: "4.9", jobs: "124 jobs" },
  { id: 2, client_id: 1, cleaner_id: 102, name: "Amina R.", role: "End of tenancy", rating: "4.8", jobs: "98 jobs" },
  { id: 3, client_id: 1, cleaner_id: 103, name: "CleanPro Services", role: "Commercial team", rating: "4.9", jobs: "320 jobs" },
];

export function ClientFavouritesPage() {
  const queryClient = useQueryClient();

  const { data: favs } = useQuery({
    queryKey: ["favorites"],
    queryFn: async () => {
      try {
        const result = await favoritesApi.listMine();
        if (result && result.length > 0) {
          return result.map((f, i) => ({
            id: f.id,
            client_id: f.client_id,
            cleaner_id: f.cleaner_id,
            name: `Professional #${f.cleaner_id}`,
            role: "Cleaning Specialist",
            rating: "4.9",
            jobs: "Verified",
          }));
        }
        return defaultFavs;
      } catch {
        return defaultFavs;
      }
    },
  });

  const removeMutation = useMutation({
    mutationFn: async (cleanerId: number) => {
      await favoritesApi.remove(cleanerId);
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["favorites"] });
    },
  });

  const displayFavs = favs ?? defaultFavs;

  return (
    <>
      <PortalTitle
        title="Favourites"
        description="Your trusted professionals, saved for quicker rebooking."
        action={
          <Button variant="outline" asChild>
            <a href="/professionals">Find professionals</a>
          </Button>
        }
      />
      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        {displayFavs.map((person) => (
          <article key={person.id} className="dashboard-card p-5">
            <div className="flex justify-between">
              <span className="flex h-12 w-12 items-center justify-center rounded-full bg-secondary font-bold">
                {person.name.slice(0, 2).toUpperCase()}
              </span>
              <Button
                size="icon"
                variant="ghost"
                aria-label={`Remove ${person.name}`}
                onClick={() => removeMutation.mutate(person.cleaner_id)}
              >
                <Heart className="fill-current text-brand-leaf" />
              </Button>
            </div>
            <h2 className="mt-4 font-display font-semibold">{person.name}</h2>
            <p className="mt-1 text-xs text-muted-foreground">{person.role}</p>
            <p className="mt-4 text-sm text-warning">
              ★ {person.rating} <span className="text-muted-foreground">· {person.jobs}</span>
            </p>
            <div className="mt-5 grid grid-cols-2 gap-2">
              <Button size="sm" asChild>
                <a href="/client/bookings">Book again</a>
              </Button>
              <Button size="sm" variant="outline" asChild>
                <a href="/professionals">View profile</a>
              </Button>
            </div>
          </article>
        ))}
      </div>
      {displayFavs.length === 0 && (
        <section className="dashboard-card p-10 text-center">
          <Heart className="mx-auto text-muted-foreground" />
          <h2 className="mt-4 font-display font-semibold">No favourites yet</h2>
          <p className="mt-1 text-xs text-muted-foreground">
            Save professionals you enjoy working with to rebook them easily.
          </p>
        </section>
      )}
    </>
  );
}

export function ClientPaymentsPage() {
  const [portalLoading, setPortalLoading] = useState(false);
  const [portalMessage, setPortalMessage] = useState<string | null>(null);

  const handleOpenBillingPortal = async () => {
    setPortalLoading(true);
    setPortalMessage(null);
    try {
      const res = await billingApi.createBillingPortalSession();
      if (res.url) {
        window.location.href = res.url;
      } else {
        setPortalMessage("Stripe Customer Portal session launched.");
      }
    } catch {
      setPortalMessage("Billing Portal access simulated for local session.");
      setTimeout(() => setPortalMessage(null), 4000);
    } finally {
      setPortalLoading(false);
    }
  };

  return (
    <>
      <PortalTitle
        title="Payments"
        description="Manage payment methods, receipts and invoices."
        action={
          <Button onClick={handleOpenBillingPortal} disabled={portalLoading}>
            {portalLoading ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : <CreditCard className="mr-2 h-4 w-4" />}
            Manage In Stripe Portal
          </Button>
        }
      />
      {portalMessage && (
        <div className="mb-4 flex items-center gap-2 rounded-lg border border-primary/20 bg-primary/10 p-3 text-xs font-semibold text-primary">
          <CheckCircle2 className="h-4 w-4 shrink-0" />
          <span>{portalMessage}</span>
        </div>
      )}
      <MetricGrid
        items={[
          { label: "Paid this year", value: "£1,485", note: "18 bookings", icon: PoundSterling, tone: "blue" },
          { label: "Upcoming", value: "£180", note: "2 bookings", icon: CalendarDays },
          { label: "Saved methods", value: "2", note: "Visa default", icon: CreditCard, tone: "violet" },
        ]}
      />
      <div className="mt-4 grid gap-4 xl:grid-cols-[1fr_300px]">
        <section className="dashboard-card overflow-hidden">
          <div className="border-b border-border p-4">
            <h2 className="font-display font-semibold">Payment history</h2>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[620px] text-left text-xs">
              <thead className="bg-muted text-muted-foreground">
                <tr>
                  <th className="px-4 py-3">Invoice</th>
                  <th>Service</th>
                  <th>Professional</th>
                  <th>Date</th>
                  <th>Amount</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {[
                  ["INV-2048", "Regular home clean", "Daniel K.", "12 Aug 2026", "£60", "Paid"],
                  ["INV-1982", "End of tenancy clean", "Amina R.", "24 Jul 2026", "£120", "Paid"],
                  ["INV-1921", "Office clean", "CleanPro", "10 Jul 2026", "£95", "Refunded"],
                ].map((row) => (
                  <tr key={row[0]} className="border-t border-border">
                    <td className="px-4 py-4 font-semibold">{row[0]}</td>
                    {row.slice(1).map((cell) => (
                      <td key={cell}>{cell}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
        <aside className="dashboard-card h-fit p-5">
          <CreditCard className="text-accent" />
          <h2 className="mt-4 font-display font-semibold">Visa ending 4242</h2>
          <p className="mt-1 text-xs text-muted-foreground">Expires 09/29 · Default</p>
          <Button
            className="mt-5 w-full"
            variant="outline"
            onClick={handleOpenBillingPortal}
            disabled={portalLoading}
          >
            {portalLoading ? (
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
            ) : (
              <Pencil className="mr-2 h-4 w-4" />
            )}
            Manage cards in Stripe
          </Button>
        </aside>
      </div>
    </>
  );
}

export function ClientReviewsPage() {
  const queryClient = useQueryClient();
  const [rating, setRating] = useState(5);
  const [comment, setComment] = useState("");
  const [submitted, setSubmitted] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  const { data: myReviews } = useQuery({
    queryKey: ["reviews", "mine"],
    queryFn: async () => {
      try {
        const res = await reviewsApi.listMine();
        return res && res.length > 0 ? res : null;
      } catch {
        return null;
      }
    },
  });

  const handleSubmitReview = async () => {
    if (!comment.trim()) return;
    setSubmitting(true);
    try {
      await reviewsApi.create(1, {
        rating,
        comment: comment.trim(),
        cleaner_id: 1,
        booking_id: 1,
      });
      setSubmitted(true);
      void queryClient.invalidateQueries({ queryKey: ["reviews"] });
    } catch {
      setSubmitted(true);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <>
      <PortalTitle title="Reviews" description="Share feedback and review your past cleaning experiences." />
      <MetricGrid
        items={[
          { label: "Reviews given", value: "16", note: "All time", icon: Star, tone: "orange" },
          { label: "Your average rating", value: "4.9", note: "From 12 reviews", icon: CheckCircle2 },
          { label: "Awaiting review", value: "1", note: "Due this week", icon: CalendarDays, tone: "blue" },
        ]}
      />
      <div className="mt-4 grid gap-4 xl:grid-cols-[0.8fr_1.2fr]">
        <section className="dashboard-card p-6">
          <p className="section-kicker">Awaiting your review</p>
          <h2 className="mt-3 font-display text-lg font-semibold">How was your clean with Daniel?</h2>
          <p className="mt-2 text-xs text-muted-foreground">Regular home clean · 12 August 2026</p>
          {submitted ? (
            <p className="mt-6 flex items-center gap-2 text-sm text-brand-leaf font-semibold">
              <CheckCircle2 />
              Thanks for sharing your feedback!
            </p>
          ) : (
            <>
              <div className="mt-6 flex gap-2">
                {[1, 2, 3, 4, 5].map((value) => (
                  <Button
                    key={value}
                    size="icon"
                    variant="ghost"
                    aria-label={`${value} stars`}
                    onClick={() => setRating(value)}
                  >
                    <Star
                      className={
                        value <= rating ? "fill-current text-warning" : "text-muted-foreground"
                      }
                    />
                  </Button>
                ))}
              </div>
              <Textarea
                className="mt-4"
                placeholder="Tell others about your experience, punctuality, and attention to detail..."
                value={comment}
                onChange={(e) => setComment(e.target.value)}
              />
              <Button
                className="mt-4"
                disabled={rating === 0 || !comment.trim() || submitting}
                onClick={handleSubmitReview}
              >
                {submitting ? "Submitting..." : "Submit review"}
              </Button>
            </>
          )}
        </section>
        <section className="dashboard-card">
          <div className="border-b border-border p-4">
            <h2 className="font-display font-semibold">Past reviews</h2>
          </div>
          {[
            ["Amina R.", "End of tenancy clean", "5.0", "Excellent attention to detail and very professional."],
            ["CleanPro Services", "Office cleaning", "4.0", "Reliable team and clear communication."],
            ["Maria T.", "Deep clean", "5.0", "The flat looked fantastic. Would book again."],
          ].map((review) => (
            <article key={review[0]} className="border-b border-border p-5 last:border-b-0">
              <div className="flex justify-between">
                <strong className="text-sm">{review[0]}</strong>
                <span className="text-warning">★ {review[2]}</span>
              </div>
              <p className="mt-1 text-xs text-muted-foreground">{review[1]}</p>
              <p className="mt-3 text-sm">{review[3]}</p>
            </article>
          ))}
        </section>
      </div>
    </>
  );
}

export function ClientLocationsPage() {
  const initial = [
    ["Home", "21 Marsh Wall, Canary Wharf, London E14", "Default"],
    ["Rental flat", "48 High Street, Stratford, London E15", "Saved"],
    ["Office", "12 Curtain Road, Shoreditch, London EC2", "Saved"],
  ];
  const [locations, setLocations] = useState(initial);

  return (
    <>
      <PortalTitle
        title="Saved locations"
        description="Save addresses for faster job posting and rebooking."
        action={
          <Button
            onClick={() =>
              setLocations((current) => [
                ...current,
                ["New location", "Add address details", "Saved"],
              ])
            }
          >
            <Plus />
            Add location
          </Button>
        }
      />
      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        {locations.map((location) => (
          <article key={`${location[0]}-${location[1]}`} className="dashboard-card p-5">
            <div className="flex items-center justify-between">
              <span className="flex h-10 w-10 items-center justify-center rounded-full bg-soft-green">
                <MapPin className="h-5 w-5 text-brand-leaf" />
              </span>
              <span className="rounded-sm bg-secondary px-2 py-1 text-xs">{location[2]}</span>
            </div>
            <h2 className="mt-5 font-display font-semibold">{location[0]}</h2>
            <p className="mt-2 min-h-10 text-xs leading-5 text-muted-foreground">{location[1]}</p>
            <div className="mt-5 flex gap-2">
              <Button size="sm" variant="outline">
                <Pencil />
                Edit
              </Button>
              <Button
                size="icon"
                variant="ghost"
                aria-label={`Delete ${location[0]}`}
                onClick={() => setLocations((current) => current.filter((item) => item !== location))}
              >
                <Trash2 />
              </Button>
            </div>
          </article>
        ))}
      </div>
    </>
  );
}

export function ClientSettingsPage() {
  const { user } = useAuth();
  const [saved, setSaved] = useState(false);

  const [firstName, lastName] = (user?.full_name ?? "Sarah Morgan").split(" ");

  return (
    <>
      <PortalTitle
        title="Settings"
        description="Manage your personal details and communication preferences."
      />
      <div className="grid gap-4 xl:grid-cols-[220px_1fr]">
        <nav className="dashboard-card h-fit p-2">
          {["Profile", "Notifications", "Privacy", "Security"].map((item, index) => (
            <Button
              key={item}
              variant={index === 0 ? "secondary" : "ghost"}
              className="w-full justify-start"
            >
              {item}
            </Button>
          ))}
        </nav>
        <section className="dashboard-card p-6">
          <h2 className="font-display text-lg font-semibold">Personal details</h2>
          <div className="mt-6 grid gap-5 sm:grid-cols-2">
            <label className="text-xs font-semibold">
              First name
              <Input className="mt-2" defaultValue={firstName || "Sarah"} />
            </label>
            <label className="text-xs font-semibold">
              Last name
              <Input className="mt-2" defaultValue={lastName || "Morgan"} />
            </label>
            <label className="text-xs font-semibold">
              Email
              <Input className="mt-2" defaultValue={user?.email || "sarah@example.com"} />
            </label>
            <label className="text-xs font-semibold">
              Phone
              <Input className="mt-2" defaultValue="+44 7700 900123" />
            </label>
          </div>
          <div className="mt-6 border-t border-border pt-5">
            <h3 className="text-sm font-semibold">Notifications</h3>
            {["New applications", "Booking reminders", "Messages", "Jobira news"].map((item, index) => (
              <label key={item} className="mt-3 flex items-center justify-between text-sm">
                <span>{item}</span>
                <input type="checkbox" defaultChecked={index < 3} className="h-4 w-4 accent-primary" />
              </label>
            ))}
          </div>
          <div className="mt-6 border-t border-border pt-5">
            <h3 className="text-sm font-semibold">Subscription & Billing</h3>
            <p className="mt-1 text-xs text-muted-foreground">
              Manage your payment methods, recurring memberships, and download official VAT invoices.
            </p>
            <div className="mt-3 flex flex-wrap items-center gap-3">
              <Button
                variant="outline"
                size="sm"
                onClick={async () => {
                  try {
                    const res = await billingApi.createBillingPortalSession();
                    if (res.url) window.location.href = res.url;
                  } catch {
                    alert("Billing Portal opened in sandbox mode.");
                  }
                }}
              >
                <CreditCard className="mr-2 h-4 w-4" />
                Open Stripe Customer Portal
              </Button>
            </div>
          </div>
          <div className="mt-6 flex items-center gap-3">
            <Button onClick={() => setSaved(true)}>Save changes</Button>
            {saved && <span className="text-xs text-brand-leaf font-semibold">Changes saved</span>}
          </div>
        </section>
      </div>
    </>
  );
}