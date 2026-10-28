import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { applicationsApi } from "@/lib/api";
import { classifyApiError, errorMessage } from "@/lib/api-errors";

export function ApplyForm({
  jobId,
  defaultRate,
  onApplied,
  onCancel,
}: {
  jobId: number;
  defaultRate: number;
  onApplied: () => void;
  onCancel: () => void;
}) {
  const queryClient = useQueryClient();
  const [coverMessage, setCoverMessage] = useState("");
  const [proposedRate, setProposedRate] = useState(defaultRate);
  const [formError, setFormError] = useState<string | null>(null);

  const applyMutation = useMutation({
    mutationFn: () =>
      applicationsApi.apply(jobId, {
        cover_message: coverMessage.trim(),
        proposed_rate: Math.max(0, Math.round(proposedRate)),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["applications"] });
      onApplied();
    },
    onError: (err) =>
      setFormError(
        classifyApiError(err) === "limit"
          ? "You've used today's free applications. Upgrade your plan to keep applying."
          : errorMessage(err, "Could not submit your application."),
      ),
  });

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!coverMessage.trim()) {
      setFormError("Write a short message introducing yourself.");
      return;
    }
    setFormError(null);
    applyMutation.mutate();
  };

  return (
    <form onSubmit={handleSubmit} className="mt-4 space-y-3 border-t border-border pt-4">
      {formError && (
        <p role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs font-medium text-destructive">
          {formError}
        </p>
      )}
      <div>
        <label htmlFor={`cover-${jobId}`} className="text-xs font-semibold text-muted-foreground">
          Message to the client
        </label>
        <Textarea
          id={`cover-${jobId}`}
          className="mt-1.5 min-h-[90px] text-xs"
          value={coverMessage}
          onChange={(e) => setCoverMessage(e.target.value)}
          placeholder="Introduce yourself and say why you're a good fit…"
        />
      </div>
      <div className="flex flex-wrap items-end gap-3">
        <div>
          <label htmlFor={`rate-${jobId}`} className="text-xs font-semibold text-muted-foreground">
            Your proposed rate (£)
          </label>
          <Input
            id={`rate-${jobId}`}
            type="number"
            min={0}
            step={1}
            className="mt-1.5 w-32 text-xs"
            value={proposedRate}
            onChange={(e) => setProposedRate(Number(e.target.value))}
          />
        </div>
        <Button type="submit" size="sm" disabled={applyMutation.isPending}>
          {applyMutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
          Send application
        </Button>
        <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
