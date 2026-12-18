import { useDeferredValue, useId, useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Building2, Download, Loader2, MailCheck, MailX, Share2, Trash2, UserCheck, Users } from "lucide-react";
import { MetricGrid, PortalTitle } from "@/components/jobira/portal-shell";
import { Dialog, FormError, Notice, selectClassName, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { DataTable, Pager, SearchField, StatusPill } from "@/components/jobira/trust";
import { formatDate } from "@/lib/trust";
import { Button } from "@/components/ui/button";
import { adminApi, type WaitlistSignup } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { SERVICES, serviceLabel } from "@/lib/services";

export const Route = createFileRoute("/admin/waitlist")({
  head: () => ({ meta: [{ title: "Waitlist | Jobira Admin" }, { name: "description", content: "People waiting for Jobira to launch in their area." }] }),
  component: WaitlistPage,
});

const PAGE_SIZE = 50;

// "cleaner" is the provider account, whatever the profession.
const roleLabels: Record<string, string> = { client: "Needs help", cleaner: "Professional", company: "Business" };

function WaitlistPage() {
  const roleId = useId();
  const serviceId = useId();
  const [search, setSearch] = useState("");
  const [role, setRole] = useState("");
  const [service, setService] = useState("");
  const [offset, setOffset] = useState(0);
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const [removing, setRemoving] = useState<WaitlistSignup | null>(null);
  const queryClient = useQueryClient();
  const deferredSearch = useDeferredValue(search.trim());

  const filters = { role, service, search: deferredSearch, limit: PAGE_SIZE, offset };
  const waitlist = useQuery({ queryKey: ["admin", "waitlist", filters], queryFn: () => adminApi.listWaitlist(filters), placeholderData: keepPreviousData });

  const exportCsv = useMutation({
    mutationFn: adminApi.exportWaitlist,
    onSuccess: (blob) => {
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = `jobira-waitlist-${new Date().toISOString().slice(0, 10)}.csv`;
      link.click();
      URL.revokeObjectURL(url);
    },
    onError: (error) => setNotice({ tone: "error", text: errorMessage(error, "Could not export the waitlist.") }),
  });

  // People can ask to leave the list or to stop news and updates (see the
  // Privacy Policy). Both are recorded in the admin audit log.
  const refresh = () => void queryClient.invalidateQueries({ queryKey: ["admin", "waitlist"] });
  const remove = useMutation({
    mutationFn: (signup: WaitlistSignup) => adminApi.removeFromWaitlist(signup.id),
    onSuccess: (_, signup) => {
      setRemoving(null);
      setNotice({ tone: "success", text: `${signup.email} was removed from the waitlist.` });
      refresh();
    },
  });
  const stopMarketing = useMutation({
    mutationFn: (signup: WaitlistSignup) => adminApi.stopWaitlistMarketing(signup.id),
    onSuccess: (_, signup) => {
      setNotice({ tone: "success", text: `${signup.email} won't get news and updates any more.` });
      refresh();
    },
    onError: (error) => setNotice({ tone: "error", text: errorMessage(error, "Could not update their email preferences.") }),
  });

  const stats = waitlist.data?.stats;
  const pct = (n: number) => (stats && stats.total > 0 ? `${Math.round((n / stats.total) * 100)}%` : "—");

  return (
    <>
      <PortalTitle
        title="Waitlist"
        description="People who signed up before launch. Only email those who opted in to updates (the consent column). If someone asks to leave or to stop emails, use the buttons on their row."
        action={
          <Button variant="outline" onClick={() => exportCsv.mutate()} disabled={exportCsv.isPending}>
            {exportCsv.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Download className="h-4 w-4" />}
            Export CSV
          </Button>
        }
      />

      {stats && (
        <MetricGrid
          items={[
            { label: "Signed up", value: String(stats.total), note: `+${stats.joined_last_7_days} this week`, icon: Users, tone: "blue" },
            { label: "Professionals", value: String(stats.cleaners), note: pct(stats.cleaners), icon: UserCheck },
            { label: "Clients & businesses", value: String(stats.clients + stats.companies), note: `${stats.companies} businesses`, icon: Building2, tone: "violet" },
            { label: "Came from a referral", value: String(stats.referred), note: pct(stats.referred), icon: Share2, tone: "orange" },
            { label: "Have registered", value: String(stats.registered), note: `${pct(stats.registered)} · ${stats.marketing_consent} opted in`, icon: MailCheck },
          ]}
        />
      )}

      {stats && stats.top_areas.length > 0 && (
        <section className="dashboard-card mt-4 p-4" aria-labelledby="top-areas">
          <h2 id="top-areas" className="font-display font-semibold">
            Where demand is
          </h2>
          <p className="text-xs text-muted-foreground">Postcode areas with the most sign-ups. Launch where you have both professionals and clients.</p>
          <ul className="mt-3 flex flex-wrap gap-2">
            {stats.top_areas.map((area) => (
              <li key={area.postcode} className="rounded-full border border-border px-3 py-1 text-xs">
                <strong>{area.postcode}</strong> · {area.count}
              </li>
            ))}
          </ul>
        </section>
      )}

      {stats && (stats.top_services ?? []).length > 0 && (
        <section className="dashboard-card mt-4 p-4" aria-labelledby="top-services">
          <h2 id="top-services" className="font-display font-semibold">
            Services in demand
          </h2>
          <p className="text-xs text-muted-foreground">What people offer or are looking for, including services they typed themselves.</p>
          <ul className="mt-3 flex flex-wrap gap-2">
            {stats.top_services.map((item) => (
              <li key={item.service} className="rounded-full border border-border px-3 py-1 text-xs">
                <strong>{serviceLabel(item.service)}</strong> · {item.count}
              </li>
            ))}
          </ul>
        </section>
      )}

      <section className="dashboard-card mt-4 grid gap-3 p-3 md:grid-cols-[2fr_1fr_1fr]">
        <SearchField
          label="Search the waitlist"
          value={search}
          onChange={(v) => {
            setSearch(v);
            setOffset(0);
          }}
          placeholder="Email, name, postcode area, source or service"
        />
        <label htmlFor={roleId} className="sr-only">
          Role
        </label>
        <select
          id={roleId}
          className={selectClassName}
          value={role}
          onChange={(e) => {
            setRole(e.target.value);
            setOffset(0);
          }}
        >
          <option value="">Everyone</option>
          <option value="cleaner">Professionals</option>
          <option value="client">Looking for help</option>
          <option value="company">Businesses</option>
        </select>
        <label htmlFor={serviceId} className="sr-only">
          Service
        </label>
        <select
          id={serviceId}
          className={selectClassName}
          value={service}
          onChange={(e) => {
            setService(e.target.value);
            setOffset(0);
          }}
        >
          <option value="">Any service</option>
          {SERVICES.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
      </section>

      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <section className="dashboard-card mt-4">
        {waitlist.isLoading ? (
          <div className="p-4">
            <StatePanel kind="loading" title="Loading the waitlist…" />
          </div>
        ) : waitlist.isError ? (
          <div className="p-4">
            <ErrorState error={waitlist.error} onRetry={() => void waitlist.refetch()} />
          </div>
        ) : (waitlist.data?.signups ?? []).length === 0 ? (
          <div className="p-4">
            <StatePanel kind="empty" title={search || role || service ? "No one matches" : "No one on the waitlist yet"} message={search || role || service ? undefined : "Share the /coming-soon page to start collecting sign-ups."} />
          </div>
        ) : (
          <>
            <DataTable
              caption="Waitlist sign-ups"
              head={
                <tr>
                  <th scope="col" className="px-4 py-3">Person</th>
                  <th scope="col">Joining as</th>
                  <th scope="col">Service</th>
                  <th scope="col">Area</th>
                  <th scope="col">Source</th>
                  <th scope="col">Referrals</th>
                  <th scope="col">Consent</th>
                  <th scope="col">Joined</th>
                  <th scope="col" className="pr-4">
                    <span className="sr-only">Requests</span>
                  </th>
                </tr>
              }
            >
              {(waitlist.data?.signups ?? []).map((signup) => (
                <tr key={signup.id} className="border-t border-border">
                  <td className="px-4 py-3">
                    <p className="font-semibold">{signup.full_name || "—"}</p>
                    <p className="text-muted-foreground">{signup.email}</p>
                  </td>
                  <td className="py-3">
                    {roleLabels[signup.role] ?? signup.role}
                    {signup.registered && (
                      <span className="ml-1">
                        <StatusPill status="active" label="Registered" />
                      </span>
                    )}
                  </td>
                  <td className="py-3">{signup.service ? serviceLabel(signup.service) : "—"}</td>
                  <td className="py-3">{signup.postcode || "—"}</td>
                  <td className="py-3">
                    {signup.source || "—"}
                    {signup.referred_by_id && <span className="block text-muted-foreground">Referred by #{signup.referred_by_id}</span>}
                  </td>
                  <td className="py-3">{signup.referral_count}</td>
                  <td className="py-3">{signup.marketing_consent ? "Yes" : "No"}</td>
                  <td className="py-3">{formatDate(signup.created_at)}</td>
                  <td className="py-3 pr-4">
                    <div className="flex justify-end gap-1">
                      {signup.marketing_consent && (
                        <Button size="sm" variant="ghost" disabled={stopMarketing.isPending} onClick={() => stopMarketing.mutate(signup)} aria-label={`Stop news and updates for ${signup.email}`}>
                          <MailX className="h-4 w-4" /> Stop emails
                        </Button>
                      )}
                      <Button size="sm" variant="ghost" className="text-destructive" onClick={() => setRemoving(signup)} aria-label={`Remove ${signup.email} from the waitlist`}>
                        <Trash2 className="h-4 w-4" /> Remove
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
            </DataTable>
            <Pager total={waitlist.data?.total ?? 0} limit={PAGE_SIZE} offset={offset} onChange={setOffset} />
          </>
        )}
      </section>

      {removing && (
        <Dialog
          title="Remove from the waitlist?"
          size="md"
          onClose={() => {
            setRemoving(null);
            remove.reset();
          }}
          footer={
            <>
              <Button
                variant="outline"
                onClick={() => {
                  setRemoving(null);
                  remove.reset();
                }}
              >
                Cancel
              </Button>
              <Button variant="destructive" disabled={remove.isPending} onClick={() => remove.mutate(removing)}>
                {remove.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
                Remove
              </Button>
            </>
          }
        >
          <p className="text-sm text-muted-foreground">
            Only do this when <strong className="text-foreground">{removing.email}</strong> has asked to leave the list or to have their details
            deleted. Their details are deleted and can't be brought back. People they referred stay on the list.
          </p>
          {remove.isError && (
            <div className="mt-3">
              <FormError>{errorMessage(remove.error, "Could not remove them from the waitlist.")}</FormError>
            </div>
          )}
        </Dialog>
      )}
    </>
  );
}
