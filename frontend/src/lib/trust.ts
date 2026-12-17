import { parseApiDate, type ReportType, type VerificationType } from "./api";

export const verificationTypeLabels: Record<VerificationType, string> = {
  id_check: "ID check",
  right_to_work: "Right to work",
  dbs_check: "DBS check",
  insurance: "Insurance",
};

export const reportTypeLabels: Record<ReportType, string> = {
  user: "A person's behaviour",
  job: "A job listing",
  booking: "A booking",
  message: "A message",
  abuse: "Abuse or harassment",
  no_show: "Someone didn't turn up",
  spam: "Spam or scam",
};

export function formatDate(value: string | null | undefined, withTime = false): string {
  const date = parseApiDate(value);
  if (!date) return "—";
  return date.toLocaleString("en-GB", withTime ? { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" } : { day: "numeric", month: "short", year: "numeric" });
}
