import { useId, useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2 } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { Dialog, FormError, FormField, Notice, selectClassName, type NoticeValue } from "@/components/jobira/dialog";
import { FilterTabs } from "@/components/jobira/bookings";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { DataTable, SearchField, StatusPill } from "@/components/jobira/trust";
import { formatDate } from "@/lib/trust";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { adminApi, type AdminSubscriptionPlan, type AdminUserSubscription } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { formatPence } from "@/lib/billing";

export const Route = createFileRoute("/admin/settings")({
  head: () => ({ meta: [{ title: "Plans & subscriptions | Jobira Admin" }, { name: "description", content: "Manage Jobira subscription plans and user subscriptions." }] }),
  component: SettingsPage,
});

type Tab = "plans" | "subscriptions";

// adminsubscriptions.isAllowedSubscriptionStatus
const subscriptionStatuses = ["trial", "active", "past_due", "cancelled", "expired"] as const;

// Limits of 999999 mean "unlimited" in the seeded plans.
function limitText(value: number) {
  return value >= 999999 ? "Unlimited" : String(value);
}

function SettingsPage() {
  const [tab, setTab] = useState<Tab>("plans");
  const [notice, setNotice] = useState<NoticeValue | null>(null);

  return (
    <>
      <PortalTitle title="Plans & subscriptions" description="The plans people can buy, and every user's subscription." />
      <FilterTabs
        label="Settings sections"
        value={tab}
        onChange={setTab}
        tabs={[
          { value: "plans", label: "Plans" },
          { value: "subscriptions", label: "User subscriptions" },
        ]}
      />
      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}
      <div className="mt-4">{tab === "plans" ? <Plans onNotice={setNotice} /> : <Subscriptions onNotice={setNotice} />}</div>
    </>
  );
}

function Plans({ onNotice }: { onNotice: (n: NoticeValue) => void }) {
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState<AdminSubscriptionPlan | null>(null);
  const plans = useQuery({ queryKey: ["admin", "plans"], queryFn: adminApi.listPlans });

  const disable = useMutation({
    mutationFn: (plan: AdminSubscriptionPlan) => adminApi.disablePlan(plan.id),
    onSuccess: (_, plan) => {
      void queryClient.invalidateQueries({ queryKey: ["admin", "plans"] });
      void queryClient.invalidateQueries({ queryKey: ["subscription-plans"] });
      onNotice({ tone: "success", text: `${plan.name} is no longer offered. Existing subscribers keep it.` });
    },
    onError: (error) => onNotice({ tone: "error", text: errorMessage(error, "Could not disable the plan.") }),
  });

  if (plans.isLoading) return <StatePanel kind="loading" title="Loading plans…" />;
  if (plans.isError) return <ErrorState error={plans.error} onRetry={() => void plans.refetch()} />;

  const list = plans.data ?? [];
  if (list.length === 0) return <StatePanel kind="empty" title="No plans" message="Plans are created by database migrations." />;

  return (
    <section className="dashboard-card">
      <p className="border-b border-border p-4 text-xs text-muted-foreground">
        Plans are created by database migrations, because each one needs feature entitlements and a Stripe price. Stripe charges the price set on its own price object, so prices
        aren't edited here. To change a price, create a new Stripe price and run <code>go run ./cmd/stripe-prices</code>.
      </p>
      <DataTable
        caption="Subscription plans"
        head={
          <tr>
            <th scope="col" className="px-4 py-3">Plan</th>
            <th scope="col">For</th>
            <th scope="col">Price</th>
            <th scope="col">Job posts</th>
            <th scope="col">Applications</th>
            <th scope="col">Seats</th>
            <th scope="col">Status</th>
            <th scope="col" className="pr-4 text-right">Actions</th>
          </tr>
        }
      >
        {list.map((plan) => (
          <tr key={plan.id} className="border-t border-border">
            <td className="px-4 py-3 font-semibold">
              {plan.name}
              <span className="block font-normal text-muted-foreground">#{plan.id}</span>
            </td>
            <td className="py-3 capitalize">{plan.role_type}</td>
            <td className="py-3">
              {formatPence(plan.price_pence)}
              <span className="block text-muted-foreground">{plan.billing_interval}</span>
            </td>
            <td className="py-3">{limitText(plan.job_post_limit)}</td>
            <td className="py-3">{limitText(plan.application_limit)}</td>
            <td className="py-3">{plan.cleaner_seat_limit || "—"}</td>
            <td className="py-3">
              <StatusPill status={plan.is_active ? "active" : "closed"} label={plan.is_active ? "Offered" : "Retired"} />
            </td>
            <td className="py-3 pr-4 text-right">
              <div className="flex justify-end gap-1">
                <Button size="sm" variant="outline" onClick={() => setEditing(plan)}>
                  Edit
                </Button>
                {plan.is_active && (
                  <Button size="sm" variant="outline" className="text-destructive" onClick={() => disable.mutate(plan)} disabled={disable.isPending}>
                    Retire
                  </Button>
                )}
              </div>
            </td>
          </tr>
        ))}
      </DataTable>

      {editing && (
        <EditPlanDialog
          plan={editing}
          onClose={() => setEditing(null)}
          onSaved={() => {
            onNotice({ tone: "success", text: `${editing.name} saved.` });
            setEditing(null);
          }}
        />
      )}
    </section>
  );
}

function EditPlanDialog({ plan, onClose, onSaved }: { plan: AdminSubscriptionPlan; onClose: () => void; onSaved: () => void }) {
  const queryClient = useQueryClient();
  const nameId = useId();
  const postsId = useId();
  const appsId = useId();
  const seatsId = useId();
  const [name, setName] = useState(plan.name);
  const [jobPostLimit, setJobPostLimit] = useState(String(plan.job_post_limit));
  const [applicationLimit, setApplicationLimit] = useState(String(plan.application_limit));
  const [seatLimit, setSeatLimit] = useState(String(plan.cleaner_seat_limit));
  const [isActive, setIsActive] = useState(plan.is_active);

  const numbers = [jobPostLimit, applicationLimit, seatLimit].map(Number);
  const valid = name.trim() !== "" && numbers.every((n) => Number.isInteger(n) && n >= 0);

  const save = useMutation({
    // PUT replaces every field. The repository doesn't write stripe_price_id,
    // so an empty value here leaves the stored price ID alone.
    mutationFn: () =>
      adminApi.updatePlan(plan.id, {
        name: name.trim(),
        role_type: plan.role_type,
        price_pence: plan.price_pence,
        billing_interval: plan.billing_interval,
        job_post_limit: numbers[0],
        application_limit: numbers[1],
        cleaner_seat_limit: numbers[2],
        stripe_price_id: "",
        is_active: isActive,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["admin", "plans"] });
      void queryClient.invalidateQueries({ queryKey: ["subscription-plans"] });
      onSaved();
    },
  });

  return (
    <Dialog
      kicker="Edit plan"
      title={plan.name}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => save.mutate()} disabled={!valid || save.isPending}>
            {save.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <FormField id={nameId} label="Name">
          <Input id={nameId} value={name} onChange={(e) => setName(e.target.value)} maxLength={100} />
        </FormField>
        <div className="grid gap-3 sm:grid-cols-3">
          <FormField id={postsId} label="Job posts" hint="999999 = unlimited">
            <Input id={postsId} type="number" min={0} value={jobPostLimit} onChange={(e) => setJobPostLimit(e.target.value)} />
          </FormField>
          <FormField id={appsId} label="Applications">
            <Input id={appsId} type="number" min={0} value={applicationLimit} onChange={(e) => setApplicationLimit(e.target.value)} />
          </FormField>
          <FormField id={seatsId} label="Seats">
            <Input id={seatsId} type="number" min={0} value={seatLimit} onChange={(e) => setSeatLimit(e.target.value)} />
          </FormField>
        </div>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={isActive} onChange={(e) => setIsActive(e.target.checked)} />
          Offered on the pricing page
        </label>
        <p className="text-xs text-muted-foreground">
          Price: {formatPence(plan.price_pence)} / {plan.billing_interval} ({plan.role_type}). Not editable here.
        </p>
        {save.isError && <FormError>{errorMessage(save.error, "Could not save the plan.")}</FormError>}
      </div>
    </Dialog>
  );
}

function Subscriptions({ onNotice }: { onNotice: (n: NoticeValue) => void }) {
  const [search, setSearch] = useState("");
  const [editing, setEditing] = useState<AdminUserSubscription | null>(null);
  const subscriptions = useQuery({ queryKey: ["admin", "user-subscriptions"], queryFn: adminApi.listUserSubscriptions });

  if (subscriptions.isLoading) return <StatePanel kind="loading" title="Loading subscriptions…" />;
  if (subscriptions.isError) return <ErrorState error={subscriptions.error} onRetry={() => void subscriptions.refetch()} />;

  const term = search.trim().toLowerCase();
  const list = (subscriptions.data ?? []).filter((s) => !term || `${s.user_full_name} ${s.user_email} ${s.plan_name ?? ""}`.toLowerCase().includes(term));

  return (
    <section className="dashboard-card">
      <div className="border-b border-border p-3">
        <SearchField label="Search subscriptions" value={search} onChange={setSearch} placeholder="Name, email or plan" />
      </div>
      {list.length === 0 ? (
        <div className="p-4">
          <StatePanel kind="empty" title={term ? "No subscriptions match" : "No subscriptions yet"} message={term ? undefined : "Subscriptions appear when users start a trial or buy a plan."} />
        </div>
      ) : (
        <DataTable
          caption="User subscriptions"
          head={
            <tr>
              <th scope="col" className="px-4 py-3">User</th>
              <th scope="col">Plan</th>
              <th scope="col">Status</th>
              <th scope="col">Current period ends</th>
              <th scope="col" className="pr-4 text-right">Actions</th>
            </tr>
          }
        >
          {list.map((subscription) => (
            <tr key={subscription.id} className="border-t border-border">
              <td className="px-4 py-3">
                <p className="font-semibold">{subscription.user_full_name}</p>
                <p className="text-muted-foreground">
                  #{subscription.user_id} · {subscription.user_email}
                </p>
              </td>
              <td className="py-3">{subscription.plan_name ?? "No plan"}</td>
              <td className="py-3">
                <StatusPill status={subscription.status === "past_due" ? "pending" : subscription.status} label={subscription.status.replace("_", " ")} />
                {subscription.status === "trial" && subscription.trial_ends_at && <span className="block text-muted-foreground">Ends {formatDate(subscription.trial_ends_at)}</span>}
              </td>
              <td className="py-3">{formatDate(subscription.current_period_end)}</td>
              <td className="py-3 pr-4 text-right">
                <Button size="sm" variant="outline" onClick={() => setEditing(subscription)}>
                  Change
                </Button>
              </td>
            </tr>
          ))}
        </DataTable>
      )}

      {editing && (
        <EditSubscriptionDialog
          subscription={editing}
          onClose={() => setEditing(null)}
          onSaved={() => {
            onNotice({ tone: "success", text: `Subscription for ${editing.user_full_name} updated.` });
            setEditing(null);
          }}
        />
      )}
    </section>
  );
}

function EditSubscriptionDialog({ subscription, onClose, onSaved }: { subscription: AdminUserSubscription; onClose: () => void; onSaved: () => void }) {
  const queryClient = useQueryClient();
  const planId = useId();
  const statusId = useId();
  const plans = useQuery({ queryKey: ["admin", "plans"], queryFn: adminApi.listPlans });
  const [selectedPlan, setSelectedPlan] = useState(subscription.plan_id ? String(subscription.plan_id) : "");
  const [status, setStatus] = useState(subscription.status);

  const save = useMutation({
    mutationFn: () => adminApi.updateUserSubscription(subscription.user_id, { plan_id: Number(selectedPlan), status }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["admin", "user-subscriptions"] });
      onSaved();
    },
  });

  return (
    <Dialog
      kicker="Change subscription"
      title={subscription.user_full_name}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => save.mutate()} disabled={!selectedPlan || save.isPending}>
            {save.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <p className="rounded-md border border-warning/40 bg-warning/10 p-3 text-xs text-warning">
          This only changes Jobira's record. It doesn't change or refund anything in Stripe, and the next Stripe webhook for this customer can overwrite it. Use it for support fixes
          and complimentary access.
        </p>
        <FormField id={planId} label="Plan">
          <select id={planId} className={selectClassName} value={selectedPlan} onChange={(e) => setSelectedPlan(e.target.value)}>
            <option value="">Choose a plan</option>
            {(plans.data ?? []).map((plan) => (
              <option key={plan.id} value={plan.id}>
                {plan.name} ({formatPence(plan.price_pence)}/{plan.billing_interval}){plan.is_active ? "" : " · retired"}
              </option>
            ))}
          </select>
        </FormField>
        <FormField id={statusId} label="Status">
          <select id={statusId} className={selectClassName} value={status} onChange={(e) => setStatus(e.target.value)}>
            {subscriptionStatuses.map((value) => (
              <option key={value} value={value}>
                {value.replace("_", " ")}
              </option>
            ))}
          </select>
        </FormField>
        {save.isError && <FormError>{errorMessage(save.error, "Could not update the subscription.")}</FormError>}
      </div>
    </Dialog>
  );
}
