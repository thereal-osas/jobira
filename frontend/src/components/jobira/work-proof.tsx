import { useId, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { workProofApi, type Booking } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { Dialog, FormError, FormField, selectClassName } from "./dialog";

// Photo upload waits for the file-hosting decision, so proof is added by URL for now.
export function WorkProofDialog({ booking, title, onClose, onDone }: { booking: Booking; title: string; onClose: () => void; onDone: () => void }) {
  const idPrefix = useId();
  const [proofType, setProofType] = useState<"before" | "after">(booking.status === "confirmed" ? "before" : "after");
  const [photoUrl, setPhotoUrl] = useState("");
  const [caption, setCaption] = useState("");
  const [error, setError] = useState<string | null>(null);

  const mutation = useMutation({
    mutationFn: () => workProofApi.create(booking.id, { proof_type: proofType, photo_url: photoUrl.trim(), caption: caption.trim() }),
    onSuccess: onDone,
    onError: (err) => setError(errorMessage(err, "Could not save the work proof.")),
  });

  const submit = () => {
    if (!/^https?:\/\//i.test(photoUrl.trim())) {
      setError("Enter the full web address of the photo, starting with https://");
      return;
    }
    setError(null);
    mutation.mutate();
  };

  return (
    <Dialog
      kicker="Add work proof"
      title={title}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Not now
          </Button>
          <Button onClick={submit} disabled={mutation.isPending}>
            {mutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save proof
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <p className="text-xs leading-5 text-muted-foreground">Before and after photos mark the booking as verified work on your profile.</p>
        {error && <FormError>{error}</FormError>}
        <FormField id={`${idPrefix}-type`} label="Photo type">
          <select id={`${idPrefix}-type`} className={selectClassName} value={proofType} onChange={(e) => setProofType(e.target.value as "before" | "after")}>
            <option value="before">Before cleaning</option>
            <option value="after">After cleaning</option>
          </select>
        </FormField>
        <FormField id={`${idPrefix}-url`} label="Photo URL">
          <Input id={`${idPrefix}-url`} type="url" placeholder="https://" value={photoUrl} onChange={(e) => setPhotoUrl(e.target.value)} />
        </FormField>
        <FormField id={`${idPrefix}-caption`} label="Caption (optional)">
          <Input id={`${idPrefix}-caption`} value={caption} onChange={(e) => setCaption(e.target.value)} />
        </FormField>
      </div>
    </Dialog>
  );
}
