import { useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQueries, useQuery } from "@tanstack/react-query";
import { BadgeCheck, Heart, Mail, MapPin, ShieldCheck, Star, ThumbsUp, Users } from "lucide-react";
import { MetricGrid, PortalTitle } from "@/components/jobira/portal-shell";
import { Notice, type NoticeValue } from "@/components/jobira/dialog";
import { InviteDialog } from "@/components/jobira/invite-dialog";
import { FilterTabs } from "@/components/jobira/bookings";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Button } from "@/components/ui/button";
import { cleaningTeamApi, jobInvitationsApi, jobsApi, publicProfilesApi, recentViewsApi, type CleaningTeamMember } from "@/lib/api";
import { formatDateTime } from "@/lib/bookings";
import { cn } from "@/lib/utils";
import { CleanerName } from "@/components/jobira/cleaner-name";

export const Route = createFileRoute("/client/team")({
  head: () => ({ meta: [{ title: "My professionals | Jobira" }, { name: "description", content: "The professionals you've worked with, your favourites and invitations you've sent." }] }),
  component: TeamPage,
});

type Tab = "team" | "recent" | "invitations";

function TeamPage() {
  const [tab, setTab] = useState<Tab>("team");
  const [notice, setNotice] = useState<NoticeValue | null>(null);

  return (
    <>
      <PortalTitle title="My professionals" description="Professionals you've booked, favourited or set as preferred, and the job invitations you've sent." />
      <FilterTabs
        label="My professionals sections"
        value={tab}
        onChange={setTab}
        tabs={[
          { value: "team", label: "Cleaning team" },
          { value: "recent", label: "Recently viewed" },
          { value: "invitations", label: "Sent invitations" },
        ]}
      />
      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}
      <div className="mt-4">{tab === "team" ? <TeamOverview onNotice={setNotice} /> : tab === "recent" ? <RecentlyViewed /> : <SentInvitations />}</div>
    </>
  );
}

function TeamOverview({ onNotice }: { onNotice: (n: NoticeValue) => void }) {
  const [inviting, setInviting] = useState<CleaningTeamMember | null>(null);
  const team = useQuery({ queryKey: ["cleaning-team"], queryFn: cleaningTeamApi.getMine });

  if (team.isLoading) return <StatePanel kind="loading" title="Loading your cleaning team…" />;
  if (team.isError) return <ErrorState error={team.error} onRetry={() => void team.refetch()} />;

  const data = team.data;
  const members = data?.members ?? [];

  return (
    <div className="space-y-4">
      {data && (
        <MetricGrid
          items={[
            { label: "Cleaners", value: String(data.total_members), note: "In your team", icon: Users, tone: "blue" },
            { label: "Preferred", value: String(data.preferred_count), note: "First to ask", icon: ThumbsUp },
            { label: "Favourites", value: String(data.favorite_count), note: "Saved", icon: Heart, tone: "violet" },
            { label: "Housekeepers", value: String(data.housekeeper_count), note: "Regular cleans", icon: ShieldCheck, tone: "orange" },
          ]}
        />
      )}

      {members.length === 0 ? (
        <StatePanel
          kind="empty"
          title="No cleaners in your team yet"
          message="Cleaners appear here once you've booked them, added them to favourites or set them as preferred."
          action={
            <Button asChild size="sm">
              <Link to="/professionals">Find professionals</Link>
            </Button>
          }
        />
      ) : (
        <ul className="grid gap-3 md:grid-cols-2">
          {members.map((member) => (
            <TeamMemberCard key={member.cleaner_id} member={member} onInvite={() => setInviting(member)} />
          ))}
        </ul>
      )}

      {inviting && (
        <InviteDialog
          cleanerId={inviting.cleaner_id}
          cleanerName={inviting.cleaner_name}
          onClose={() => setInviting(null)}
          onSent={(jobTitle) => {
            onNotice({ tone: "success", text: `${inviting.cleaner_name} has been invited to "${jobTitle}".` });
            setInviting(null);
          }}
        />
      )}
    </div>
  );
}

function TeamMemberCard({ member, onInvite }: { member: CleaningTeamMember; onInvite: () => void }) {
  const services = member.services ?? [];

  return (
    <li className="dashboard-card flex flex-col gap-3 p-5">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="font-display font-semibold">{member.cleaner_name}</p>
          <p className="text-xs text-muted-foreground">
            {member.service_role || member.relationship_type}
            {member.location && (
              <>
                {" · "}
                <MapPin className="inline h-3 w-3" aria-hidden="true" /> {member.location}
              </>
            )}
          </p>
        </div>
        <div className="flex shrink-0 flex-wrap justify-end gap-1">
          {member.is_preferred && <span className="rounded-full bg-soft-green px-2 py-0.5 text-[11px] font-semibold text-brand-leaf">Preferred</span>}
          {member.is_favorite && <span className="rounded-full bg-violet/10 px-2 py-0.5 text-[11px] font-semibold text-violet">Favourite</span>}
          {member.is_verified && <span className="rounded-full bg-accent/10 px-2 py-0.5 text-[11px] font-semibold text-accent">Verified</span>}
        </div>
      </div>

      <dl className="grid grid-cols-3 gap-2 text-center text-xs">
        <div className="rounded-md bg-secondary/50 p-2">
          <dt className="text-muted-foreground">Jobs together</dt>
          <dd className="mt-0.5 font-semibold">{member.completed_jobs_together}</dd>
        </div>
        <div className="rounded-md bg-secondary/50 p-2">
          <dt className="text-muted-foreground">Rating</dt>
          <dd className="mt-0.5 font-semibold">
            {member.total_reviews > 0 ? (
              <>
                <Star className="inline h-3 w-3 text-warning" aria-hidden="true" /> {member.average_rating.toFixed(1)} ({member.total_reviews})
              </>
            ) : (
              "No reviews"
            )}
          </dd>
        </div>
        <div className="rounded-md bg-secondary/50 p-2">
          <dt className="text-muted-foreground">Reliability</dt>
          <dd className="mt-0.5 font-semibold">{member.reliability_score}</dd>
        </div>
      </dl>

      {services.length > 0 && <p className="text-xs text-muted-foreground">Services: {services.join(", ")}</p>}
      {member.last_booked_at && <p className="text-xs text-muted-foreground">Last booked {formatDateTime(member.last_booked_at)}</p>}
      {member.private_note && <p className="rounded-md border border-border p-2 text-xs italic text-muted-foreground">Your note: {member.private_note}</p>}

      <div className="mt-auto flex flex-wrap gap-2">
        <Button size="sm" variant="outline" onClick={onInvite}>
          <Mail className="h-4 w-4" />
          Invite to a job
        </Button>
        <Button size="sm" variant="ghost" asChild>
          <Link to="/professionals/$cleanerId" params={{ cleanerId: String(member.cleaner_id) }}>
            Profile
          </Link>
        </Button>
        {member.can_rebook && (
          <Button size="sm" variant="ghost" asChild>
            <Link to="/client/rebook">Rebook</Link>
          </Button>
        )}
      </div>
    </li>
  );
}

const invitationTone: Record<string, string> = {
  pending: "bg-warning/15 text-warning",
  accepted: "bg-soft-green text-brand-leaf",
  declined: "bg-secondary text-muted-foreground",
};

function SentInvitations() {
  const invitations = useQuery({ queryKey: ["job-invitations", "sent"], queryFn: jobInvitationsApi.listSent });
  const jobs = useQuery({ queryKey: ["client", "jobs"], queryFn: jobsApi.listMine });
  const team = useQuery({ queryKey: ["cleaning-team"], queryFn: cleaningTeamApi.getMine });

  const jobTitles = new Map((jobs.data ?? []).map((job) => [job.id, job.title]));
  const cleanerNames = new Map((team.data?.members ?? []).map((m) => [m.cleaner_id, m.cleaner_name]));

  if (invitations.isLoading) return <StatePanel kind="loading" title="Loading invitations…" />;
  if (invitations.isError) return <ErrorState error={invitations.error} onRetry={() => void invitations.refetch()} />;

  const list = invitations.data ?? [];
  if (list.length === 0) {
    return <StatePanel kind="empty" title="No invitations sent yet" message="Invite cleaners from your team to apply for your open jobs." />;
  }

  return (
    <ul className="dashboard-card divide-y divide-border">
      {list.map((invite) => (
        <li key={invite.id} className="flex flex-wrap items-start justify-between gap-3 p-4 text-sm">
          <div className="min-w-0">
            <p className="font-semibold"><CleanerName cleanerId={invite.cleaner_id} name={cleanerNames.get(invite.cleaner_id)} /></p>
            <p className="text-xs text-muted-foreground">
              {jobTitles.get(invite.job_id) ?? `Job #${invite.job_id}`} · Sent {formatDateTime(invite.created_at)}
            </p>
            {invite.message && <p className="mt-1 text-xs italic text-muted-foreground">“{invite.message}”</p>}
          </div>
          <span className={cn("rounded-full px-2 py-0.5 text-xs font-semibold capitalize", invitationTone[invite.status] ?? "bg-secondary")}>
            {invite.status}
          </span>
        </li>
      ))}
    </ul>
  );
}

function RecentlyViewed() {
  const views = useQuery({ queryKey: ["recent-views"], queryFn: recentViewsApi.listMine });
  const list = views.data ?? [];
  const profiles = useQueries({
    queries: list.map((view) => ({
      queryKey: ["public-profile", view.cleaner_id],
      queryFn: () => publicProfilesApi.get(view.cleaner_id),
      retry: false,
    })),
  });

  if (views.isLoading) return <StatePanel kind="loading" title="Loading recently viewed cleaners…" />;
  if (views.isError) return <ErrorState error={views.error} onRetry={() => void views.refetch()} />;
  if (list.length === 0) {
    return (
      <StatePanel
        kind="empty"
        title="You haven't viewed any cleaners yet"
        message="Cleaner profiles you open appear here, so you can find them again."
        action={
          <Button asChild size="sm">
            <Link to="/professionals">Find professionals</Link>
          </Button>
        }
      />
    );
  }

  return (
    <ul className="dashboard-card divide-y divide-border">
      {list.map((view, index) => {
        const profile = profiles[index]?.data;
        return (
          <li key={view.id} className="flex flex-wrap items-center justify-between gap-3 p-4 text-sm">
            <div className="min-w-0">
              <p className="flex items-center gap-1 font-semibold">
                {profile?.full_name || profile?.public_code || (profiles[index]?.isLoading ? "Loading…" : "Cleaner")}
                {profile?.is_verified && <BadgeCheck className="h-4 w-4 text-brand-leaf" aria-label="Verified" />}
              </p>
              <p className="text-xs text-muted-foreground">
                {profile ? [profile.city || profile.location, profile.postcode_area].filter(Boolean).join(" · ") || "Location not set" : profiles[index]?.isError ? "Profile no longer available" : "…"}
                {" · "}Viewed {formatDateTime(view.viewed_at)}
              </p>
            </div>
            {!profiles[index]?.isError && (
              <Button asChild size="sm" variant="outline">
                <Link to="/professionals/$cleanerId" params={{ cleanerId: String(view.cleaner_id) }}>
                  View profile
                </Link>
              </Button>
            )}
          </li>
        );
      })}
    </ul>
  );
}
