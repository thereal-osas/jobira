import { useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import {
  BriefcaseBusiness,
  CalendarDays,
  CheckCircle2,
  Clock,
  ExternalLink,
  FileText,
  Inbox,
  Loader2,
  Mail,
  Send,
  User,
  XCircle,
} from "lucide-react";
import { applicationsApi, jobInvitationsApi, type Application, type JobInvitation } from "@/lib/api";
import { Button } from "@/components/ui/button";

export const Route = createFileRoute("/cleaner/applications")({
  head: () => ({
    meta: [
      { title: "Proposals & Invitations | Jobira" },
      { name: "description", content: "Track your submitted cleaning proposals and direct client invitations." },
    ],
  }),
  component: CleanerApplicationsPage,
});

const sampleApplications: Application[] = [
  {
    id: 501,
    job_id: 201,
    cleaner_id: 1,
    proposed_rate: 22,
    cover_message:
      "Hello! I have over 5 years of experience in deep residential and end-of-tenancy cleans. I bring all eco-friendly supplies and guarantee 100% satisfaction.",
    status: "pending",
    created_at: new Date(Date.now() - 3600000 * 8).toISOString(),
    updated_at: new Date(Date.now() - 3600000 * 8).toISOString(),
    job: {
      id: 201,
      client_id: 10,
      title: "Bi-Weekly 3-Bed Apartment Clean",
      description: "Looking for an experienced cleaner for regular apartment maintenance.",
      location: "Islington, London",
      job_type: "domestic",
      listing_type: "standard",
      budget: 65,
      status: "open",
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
    },
  },
  {
    id: 502,
    job_id: 204,
    cleaner_id: 1,
    proposed_rate: 25,
    cover_message:
      "Hi there, I specialize in commercial office sanitation. I can accommodate early morning or late evening slots so your staff is not disturbed.",
    status: "accepted",
    created_at: new Date(Date.now() - 86400000 * 2).toISOString(),
    updated_at: new Date(Date.now() - 86400000 * 1).toISOString(),
    job: {
      id: 204,
      client_id: 12,
      title: "Office Deep Cleaning & Disinfection",
      description: "Thorough office clean and surface sanitization required weekly.",
      location: "Canary Wharf, London",
      job_type: "commercial",
      listing_type: "standard",
      budget: 150,
      status: "assigned",
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
    },
  },
];

const sampleInvitations: JobInvitation[] = [
  {
    id: 301,
    job_id: 208,
    client_id: 15,
    cleaner_id: 1,
    status: "pending",
    message:
      "Hi Alex, I loved your profile and verified reviews! We need someone reliable for our boutique studio weekly. Are you available this Friday?",
    created_at: new Date(Date.now() - 3600000 * 4).toISOString(),
    job: {
      id: 208,
      client_id: 15,
      title: "Weekly Boutique Fitness Studio Clean",
      description: "Studio space clean and mop after evening fitness classes.",
      location: "Soho, London",
      job_type: "commercial",
      listing_type: "standard",
      budget: 90,
      status: "open",
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
    },
  },
];

function CleanerApplicationsPage() {
  const [tab, setTab] = useState<"proposals" | "invitations">("proposals");

  const { data: applications = [], isLoading: isAppsLoading } = useQuery<Application[]>({
    queryKey: ["cleaner-applications-mine"],
    queryFn: async () => {
      try {
        const res = await applicationsApi.listMine();
        return res.length > 0 ? res : sampleApplications;
      } catch {
        return sampleApplications;
      }
    },
  });

  const { data: invitations = [], isLoading: isInvitesLoading } = useQuery<JobInvitation[]>({
    queryKey: ["cleaner-invitations-received"],
    queryFn: async () => {
      try {
        const res = await jobInvitationsApi.listReceived();
        return res.length > 0 ? res : sampleInvitations;
      } catch {
        return sampleInvitations;
      }
    },
  });

  const getStatusBadge = (status: string) => {
    switch (status.toLowerCase()) {
      case "accepted":
        return (
          <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/10 px-2.5 py-0.5 text-xs font-semibold text-emerald-600 dark:text-emerald-400">
            <CheckCircle2 className="h-3.5 w-3.5" />
            Accepted
          </span>
        );
      case "rejected":
        return (
          <span className="inline-flex items-center gap-1 rounded-full bg-destructive/10 px-2.5 py-0.5 text-xs font-semibold text-destructive">
            <XCircle className="h-3.5 w-3.5" />
            Declined
          </span>
        );
      default:
        return (
          <span className="inline-flex items-center gap-1 rounded-full bg-amber-500/10 px-2.5 py-0.5 text-xs font-semibold text-amber-600 dark:text-amber-400">
            <Clock className="h-3.5 w-3.5" />
            Under Review
          </span>
        );
    }
  };

  return (
    <div className="space-y-6 p-4 sm:p-6 lg:p-8">
      <div className="flex flex-col gap-4 rounded-xl border border-border bg-card p-6 shadow-sm md:flex-row md:items-center md:justify-between">
        <div>
          <h1 className="font-display text-2xl font-bold tracking-tight text-foreground sm:text-3xl">
            Proposals & Invitations
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            Manage your outgoing client applications and incoming direct invites.
          </p>
        </div>

        <Button asChild>
          <Link to="/jobs">
            <BriefcaseBusiness className="mr-2 h-4 w-4" />
            Browse New Jobs
          </Link>
        </Button>
      </div>

      {/* Tabs */}
      <div className="flex border-b border-border">
        <button
          onClick={() => setTab("proposals")}
          className={`flex items-center gap-2 border-b-2 px-6 py-3 text-sm font-semibold transition-colors ${
            tab === "proposals"
              ? "border-primary text-primary"
              : "border-transparent text-muted-foreground hover:text-foreground"
          }`}
        >
          <Send className="h-4 w-4" />
          Submitted Proposals ({applications.length})
        </button>
        <button
          onClick={() => setTab("invitations")}
          className={`flex items-center gap-2 border-b-2 px-6 py-3 text-sm font-semibold transition-colors ${
            tab === "invitations"
              ? "border-primary text-primary"
              : "border-transparent text-muted-foreground hover:text-foreground"
          }`}
        >
          <Mail className="h-4 w-4" />
          Direct Invitations ({invitations.length})
        </button>
      </div>

      {/* Proposals List */}
      {tab === "proposals" && (
        <div className="space-y-4">
          {isAppsLoading ? (
            <div className="flex h-48 items-center justify-center">
              <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
            </div>
          ) : applications.length === 0 ? (
            <div className="rounded-xl border border-border bg-card p-12 text-center">
              <Inbox className="mx-auto h-10 w-10 text-muted-foreground" />
              <h2 className="mt-3 text-base font-semibold">No proposals submitted yet</h2>
              <p className="mt-1 text-xs text-muted-foreground">
                Browse open job listings across your city and send customized quotes to clients.
              </p>
              <Button size="sm" className="mt-4" asChild>
                <Link to="/jobs">Explore Available Jobs</Link>
              </Button>
            </div>
          ) : (
            applications.map((app) => {
              const date = new Date(app.created_at).toLocaleDateString("en-GB", {
                day: "numeric",
                month: "short",
                year: "numeric",
              });

              return (
                <div
                  key={app.id}
                  className="rounded-xl border border-border bg-card p-5 shadow-sm transition-shadow hover:shadow-md"
                >
                  <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                    <div>
                      <div className="flex flex-wrap items-center gap-2">
                        <h2 className="font-display text-base font-bold text-foreground">
                          {app.job?.title || `Job #${app.job_id}`}
                        </h2>
                        {getStatusBadge(app.status)}
                      </div>
                      <p className="mt-1 flex items-center gap-2 text-xs text-muted-foreground">
                        <span>Submitted on {date}</span>
                        <span>•</span>
                        <span>Job #{app.job_id}</span>
                        {app.job?.location && (
                          <>
                            <span>•</span>
                            <span>{app.job.location}</span>
                          </>
                        )}
                      </p>
                    </div>

                    <div className="text-right">
                      <span className="text-xs text-muted-foreground">Your Proposed Rate</span>
                      <p className="font-display text-xl font-bold text-foreground">
                        £{app.proposed_rate}/hr
                      </p>
                    </div>
                  </div>

                  <div className="mt-4 rounded-lg bg-secondary/50 p-3.5 text-xs leading-relaxed text-muted-foreground">
                    <p className="font-semibold text-foreground">Cover Note:</p>
                    <p className="mt-1">{app.cover_message}</p>
                  </div>

                  <div className="mt-4 flex items-center justify-between border-t border-border pt-4">
                    <span className="text-xs text-muted-foreground">
                      Client Budget: {app.job?.budget ? `£${app.job.budget}` : "Flexible"}
                    </span>
                    <div className="flex items-center gap-2">
                      <Button variant="outline" size="sm" asChild>
                        <Link to="/cleaner/bookings">View Bookings</Link>
                      </Button>
                    </div>
                  </div>
                </div>
              );
            })
          )}
        </div>
      )}

      {/* Invitations List */}
      {tab === "invitations" && (
        <div className="space-y-4">
          {isInvitesLoading ? (
            <div className="flex h-48 items-center justify-center">
              <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
            </div>
          ) : invitations.length === 0 ? (
            <div className="rounded-xl border border-border bg-card p-12 text-center">
              <Mail className="mx-auto h-10 w-10 text-muted-foreground" />
              <h2 className="mt-3 text-base font-semibold">No invitations received yet</h2>
              <p className="mt-1 text-xs text-muted-foreground">
                Turn on "Available Now" and complete your profile to receive direct invites from
                local clients.
              </p>
              <Button size="sm" className="mt-4" asChild>
                <Link to="/cleaner/profile">Optimize Profile</Link>
              </Button>
            </div>
          ) : (
            invitations.map((invite) => {
              const date = new Date(invite.created_at).toLocaleDateString("en-GB", {
                day: "numeric",
                month: "short",
                year: "numeric",
              });

              return (
                <div
                  key={invite.id}
                  className="rounded-xl border border-primary/20 bg-card p-5 shadow-sm transition-shadow hover:shadow-md"
                >
                  <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                    <div>
                      <div className="flex items-center gap-2">
                        <span className="rounded-full bg-primary/10 px-2 py-0.5 text-[11px] font-semibold text-primary">
                          Direct Invitation
                        </span>
                        <span className="text-xs text-muted-foreground">Received {date}</span>
                      </div>
                      <h2 className="mt-2 font-display text-base font-bold text-foreground">
                        {invite.job?.title || `Job Opportunity #${invite.job_id}`}
                      </h2>
                      {invite.job?.location && (
                        <p className="mt-0.5 text-xs text-muted-foreground">
                          Location: {invite.job.location}
                        </p>
                      )}
                    </div>

                    <div className="text-right">
                      <span className="text-xs text-muted-foreground">Offered Budget</span>
                      <p className="font-display text-xl font-bold text-foreground">
                        {invite.job?.budget ? `£${invite.job.budget}` : "Open Rate"}
                      </p>
                    </div>
                  </div>

                  {invite.message && (
                    <div className="mt-4 rounded-lg border border-primary/10 bg-primary/5 p-3.5 text-xs leading-relaxed">
                      <p className="font-semibold text-primary">Message from Client:</p>
                      <p className="mt-1 text-muted-foreground">{invite.message}</p>
                    </div>
                  )}

                  <div className="mt-4 flex items-center justify-end gap-3 border-t border-border pt-4">
                    <Button variant="outline" size="sm">
                      Decline
                    </Button>
                    <Button size="sm" asChild>
                      <Link to="/jobs">Accept & Apply</Link>
                    </Button>
                  </div>
                </div>
              );
            })
          )}
        </div>
      )}
    </div>
  );
}
