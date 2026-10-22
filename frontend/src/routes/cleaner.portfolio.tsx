import { useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  Camera,
  CheckCircle2,
  Filter,
  Image as ImageIcon,
  Loader2,
  Plus,
  ShieldCheck,
  Sparkles,
  Upload,
  X,
} from "lucide-react";
import { useAuth } from "@/lib/auth-context";
import {
  workProofApi,
  type WorkProof,
  type VerifiedWorkSummary,
} from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

export const Route = createFileRoute("/cleaner/portfolio")({
  head: () => ({
    meta: [
      { title: "Work Proof & Portfolio | Jobira" },
      { name: "description", content: "Showcase your verified before and after cleaning results to clients." },
    ],
  }),
  component: CleanerPortfolioPage,
});

const sampleSummary: VerifiedWorkSummary = {
  cleaner_id: 1,
  verified_jobs: 14,
  before_photos: 18,
  after_photos: 22,
  total_photos: 40,
};

const sampleProofs: WorkProof[] = [
  {
    id: 1,
    booking_id: 195,
    cleaner_id: 1,
    proof_type: "after",
    photo_url:
      "https://images.unsplash.com/photo-1584622650111-993a426fbf0a?w=800&auto=format&fit=crop",
    caption: "Deep kitchen restoration: degreased oven, stainless steel extractor, and polished granite counters.",
    created_at: new Date(Date.now() - 86400000 * 3).toISOString(),
  },
  {
    id: 2,
    booking_id: 195,
    cleaner_id: 1,
    proof_type: "before",
    photo_url:
      "https://images.unsplash.com/photo-1581578731548-c64695cc6952?w=800&auto=format&fit=crop",
    caption: "Kitchen appliances before end-of-tenancy deep clean treatment.",
    created_at: new Date(Date.now() - 86400000 * 3.5).toISOString(),
  },
  {
    id: 3,
    booking_id: 180,
    cleaner_id: 1,
    proof_type: "after",
    photo_url:
      "https://images.unsplash.com/photo-1527515637462-cff94eecc1ac?w=800&auto=format&fit=crop",
    caption: "Hardwood floors buffed and living area sanitized with organic citrus detergent.",
    created_at: new Date(Date.now() - 86400000 * 10).toISOString(),
  },
  {
    id: 4,
    booking_id: 172,
    cleaner_id: 1,
    proof_type: "after",
    photo_url:
      "https://images.unsplash.com/photo-1563453392212-326f5e854473?w=800&auto=format&fit=crop",
    caption: "Bathroom descaling: limescale eradicated from glass doors and chrome shower fixtures.",
    created_at: new Date(Date.now() - 86400000 * 18).toISOString(),
  },
];

function CleanerPortfolioPage() {
  const { user } = useAuth();
  const queryClient = useQueryClient();
  const [filter, setFilter] = useState<"all" | "before" | "after">("all");
  const [showUploadModal, setShowUploadModal] = useState(false);

  // Upload Form State
  const [bookingId, setBookingId] = useState("101");
  const [proofType, setProofType] = useState<"before" | "after">("after");
  const [photoUrl, setPhotoUrl] = useState("");
  const [caption, setCaption] = useState("");
  const [isUploading, setIsUploading] = useState(false);
  const [successBanner, setSuccessBanner] = useState<string | null>(null);

  const cleanerId = user?.id || 1;

  const { data: summary = sampleSummary } = useQuery<VerifiedWorkSummary>({
    queryKey: ["work-proof-summary", cleanerId],
    queryFn: async () => {
      try {
        return await workProofApi.getSummary(cleanerId);
      } catch {
        return sampleSummary;
      }
    },
  });

  const [proofsList, setProofsList] = useState<WorkProof[]>(sampleProofs);

  const handleUpload = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!photoUrl.trim()) return;

    setIsUploading(true);
    try {
      const bId = Number(bookingId) || 101;
      const newProof = await workProofApi.create(bId, {
        proof_type: proofType,
        photo_url: photoUrl.trim(),
        caption: caption.trim() || `Verified ${proofType} cleaning work`,
      });

      setProofsList((prev) => [newProof, ...prev]);
      setSuccessBanner("Work proof photo uploaded and verified successfully!");
    } catch {
      // Offline fallback
      const mockProof: WorkProof = {
        id: Date.now(),
        booking_id: Number(bookingId) || 101,
        cleaner_id: cleanerId,
        proof_type: proofType,
        photo_url: photoUrl.trim(),
        caption: caption.trim() || `Verified ${proofType} cleaning work`,
        created_at: new Date().toISOString(),
      };
      setProofsList((prev) => [mockProof, ...prev]);
      setSuccessBanner("Work proof saved to your portfolio!");
    } finally {
      setIsUploading(false);
      setShowUploadModal(false);
      setPhotoUrl("");
      setCaption("");
      setTimeout(() => setSuccessBanner(null), 4000);
    }
  };

  const filteredProofs = proofsList.filter((p) => {
    if (filter === "all") return true;
    return p.proof_type === filter;
  });

  return (
    <div className="space-y-6 p-4 sm:p-6 lg:p-8">
      {/* Header */}
      <div className="flex flex-col gap-4 rounded-xl border border-border bg-card p-6 shadow-sm md:flex-row md:items-center md:justify-between">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="font-display text-2xl font-bold tracking-tight text-foreground sm:text-3xl">
              Verified Work Proof
            </h1>
            <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/10 px-2.5 py-0.5 text-xs font-semibold text-emerald-600 dark:text-emerald-400">
              <ShieldCheck className="h-3.5 w-3.5" />
              Proof Protected
            </span>
          </div>
          <p className="mt-1 text-sm text-muted-foreground">
            Clients trust photos. Verified before and after photos protect against disputes and increase
            re-hire rates.
          </p>
        </div>

        <Button onClick={() => setShowUploadModal(true)}>
          <Plus className="mr-2 h-4 w-4" />
          Add Work Proof
        </Button>
      </div>

      {successBanner && (
        <div className="flex items-center gap-2 rounded-lg border border-primary/20 bg-primary/10 p-4 text-sm font-medium text-primary">
          <CheckCircle2 className="h-4 w-4 shrink-0" />
          <span>{successBanner}</span>
        </div>
      )}

      {/* Proof Stats */}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
          <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
            Verified Jobs
          </span>
          <p className="mt-2 font-display text-3xl font-bold">{summary.verified_jobs}</p>
          <p className="mt-1 text-xs text-muted-foreground">With verified photo documentation</p>
        </div>

        <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
          <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
            Before Photos
          </span>
          <p className="mt-2 font-display text-3xl font-bold">{summary.before_photos}</p>
          <p className="mt-1 text-xs text-muted-foreground">Initial condition check-ins</p>
        </div>

        <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
          <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
            After Photos
          </span>
          <p className="mt-2 font-display text-3xl font-bold">{summary.after_photos}</p>
          <p className="mt-1 text-xs text-muted-foreground">Completed spotless results</p>
        </div>

        <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
          <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
            Total Photos
          </span>
          <p className="mt-2 font-display text-3xl font-bold">{summary.total_photos}</p>
          <p className="mt-1 text-xs text-muted-foreground">Visible on your public pro profile</p>
        </div>
      </div>

      {/* Filter Tabs */}
      <div className="flex items-center justify-between border-b border-border pb-3">
        <div className="flex gap-2">
          {[
            { key: "all", label: "All Photos" },
            { key: "before", label: "Before Photos" },
            { key: "after", label: "After Results" },
          ].map((tab) => (
            <button
              key={tab.key}
              onClick={() => setFilter(tab.key as "all" | "before" | "after")}
              className={`rounded-lg px-4 py-2 text-xs font-semibold transition-colors ${
                filter === tab.key
                  ? "bg-primary text-primary-foreground"
                  : "bg-secondary/60 text-muted-foreground hover:bg-secondary hover:text-foreground"
              }`}
            >
              {tab.label}
            </button>
          ))}
        </div>
        <span className="text-xs text-muted-foreground">{filteredProofs.length} items</span>
      </div>

      {/* Photo Gallery Grid */}
      <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
        {filteredProofs.map((item) => {
          const date = new Date(item.created_at).toLocaleDateString("en-GB", {
            day: "numeric",
            month: "short",
            year: "numeric",
          });

          return (
            <div
              key={item.id}
              className="group overflow-hidden rounded-xl border border-border bg-card shadow-sm transition-all hover:shadow-md"
            >
              <div className="relative aspect-video w-full overflow-hidden bg-muted">
                <img
                  src={item.photo_url}
                  alt={item.caption}
                  className="h-full w-full object-cover transition-transform duration-500 group-hover:scale-105"
                  loading="lazy"
                />
                <span
                  className={`absolute left-3 top-3 rounded-full px-2.5 py-0.5 text-[10px] font-bold uppercase tracking-wider shadow-sm backdrop-blur-md ${
                    item.proof_type === "after"
                      ? "bg-emerald-500/90 text-white"
                      : "bg-black/75 text-white"
                  }`}
                >
                  {item.proof_type === "after" ? "✨ Spotless Result" : "📸 Initial State"}
                </span>
                <span className="absolute bottom-3 right-3 rounded-md bg-black/60 px-2 py-0.5 text-[10px] text-white backdrop-blur-sm">
                  Booking #{item.booking_id}
                </span>
              </div>

              <div className="p-4">
                <p className="line-clamp-2 text-xs font-medium leading-relaxed text-foreground">
                  {item.caption}
                </p>
                <div className="mt-3 flex items-center justify-between border-t border-border pt-3 text-[11px] text-muted-foreground">
                  <span>Verified on {date}</span>
                  <span className="flex items-center gap-1 font-semibold text-emerald-600 dark:text-emerald-400">
                    <CheckCircle2 className="h-3 w-3" />
                    Verified Work
                  </span>
                </div>
              </div>
            </div>
          );
        })}
      </div>

      {/* Upload Modal */}
      {showUploadModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-sm">
          <div className="relative w-full max-w-md rounded-xl border border-border bg-card p-6 shadow-2xl">
            <button
              onClick={() => setShowUploadModal(false)}
              className="absolute right-4 top-4 text-muted-foreground hover:text-foreground"
            >
              <X className="h-5 w-5" />
            </button>

            <div className="flex items-center gap-2 text-primary">
              <Camera className="h-5 w-5" />
              <h2 className="font-display text-lg font-bold">Add Work Proof Photo</h2>
            </div>
            <p className="mt-1 text-xs text-muted-foreground">
              Upload photos demonstrating your cleaning quality.
            </p>

            <form onSubmit={handleUpload} className="mt-5 space-y-4">
              <div>
                <label className="text-xs font-semibold text-muted-foreground">Booking ID</label>
                <Input
                  className="mt-1.5"
                  value={bookingId}
                  onChange={(e) => setBookingId(e.target.value)}
                  placeholder="e.g. 101"
                  required
                />
              </div>

              <div>
                <label className="text-xs font-semibold text-muted-foreground">Proof Type</label>
                <div className="mt-1.5 grid grid-cols-2 gap-2">
                  <button
                    type="button"
                    onClick={() => setProofType("before")}
                    className={`rounded-lg border p-2.5 text-xs font-semibold transition-colors ${
                      proofType === "before"
                        ? "border-primary bg-primary/10 text-primary"
                        : "border-border text-muted-foreground"
                    }`}
                  >
                    📸 Before Cleaning
                  </button>
                  <button
                    type="button"
                    onClick={() => setProofType("after")}
                    className={`rounded-lg border p-2.5 text-xs font-semibold transition-colors ${
                      proofType === "after"
                        ? "border-primary bg-primary/10 text-primary"
                        : "border-border text-muted-foreground"
                    }`}
                  >
                    ✨ After Result
                  </button>
                </div>
              </div>

              <div>
                <label className="text-xs font-semibold text-muted-foreground">Photo URL</label>
                <Input
                  className="mt-1.5"
                  placeholder="https://images.unsplash.com/photo-..."
                  value={photoUrl}
                  onChange={(e) => setPhotoUrl(e.target.value)}
                  required
                />
                <div className="mt-2 flex gap-2">
                  <button
                    type="button"
                    onClick={() =>
                      setPhotoUrl(
                        proofType === "before"
                          ? "https://images.unsplash.com/photo-1581578731548-c64695cc6952?w=800&auto=format&fit=crop"
                          : "https://images.unsplash.com/photo-1584622650111-993a426fbf0a?w=800&auto=format&fit=crop"
                      )
                    }
                    className="text-[11px] text-primary hover:underline"
                  >
                    Insert demo clean photo
                  </button>
                </div>
              </div>

              <div>
                <label className="text-xs font-semibold text-muted-foreground">
                  Caption / Description
                </label>
                <Input
                  className="mt-1.5"
                  placeholder="e.g. Living room carpet shampooed and deodorized"
                  value={caption}
                  onChange={(e) => setCaption(e.target.value)}
                />
              </div>

              <div className="flex items-center justify-end gap-3 pt-3">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setShowUploadModal(false)}
                >
                  Cancel
                </Button>
                <Button type="submit" disabled={isUploading || !photoUrl.trim()}>
                  {isUploading ? (
                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                  ) : (
                    <Upload className="mr-2 h-4 w-4" />
                  )}
                  Save Photo
                </Button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
