import { ApiError } from "./api";

export type ApiErrorKind =
  | "unauthorized"
  | "forbidden"
  | "limit"
  | "payment"
  | "not_found"
  | "invalid"
  | "rate_limited"
  | "network"
  | "server";

// The backend signals free-tier usage limits with 403 and a message that
// mentions the limit (e.g. "free job post limit reached"), and seat limits
// with 402, so both are checked here.
export function classifyApiError(error: unknown): ApiErrorKind {
  if (error instanceof ApiError) {
    if (error.status === 401) return "unauthorized";
    if (error.status === 402) return "payment";
    if (error.status === 403) return /limit/i.test(error.message) ? "limit" : "forbidden";
    if (error.status === 404) return "not_found";
    if (error.status === 400 || error.status === 409 || error.status === 422) return "invalid";
    if (error.status === 429) return "rate_limited";
    return "server";
  }

  if (error instanceof TypeError) return "network";

  return "server";
}

export function isApiErrorStatus(error: unknown, status: number): boolean {
  return error instanceof ApiError && error.status === status;
}

export function errorMessage(error: unknown, fallback = "Something went wrong. Please try again."): string {
  if (error instanceof ApiError || error instanceof Error) {
    return error.message || fallback;
  }
  return fallback;
}
