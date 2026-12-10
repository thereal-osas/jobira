import { useQueries, useQuery } from "@tanstack/react-query";
import { publicProfilesApi, type CleanerProfile } from "./api";

// Shown when a cleaner's profile can't be loaded, e.g. it was removed.
const unknownCleaner = "Cleaner";

const profileQuery = (cleanerId: number) => ({
  queryKey: ["public-profile", cleanerId],
  queryFn: () => publicProfilesApi.get(cleanerId),
  retry: false,
  staleTime: 5 * 60_000,
});

function labelFor(profile: CleanerProfile | undefined, isLoading: boolean) {
  return profile?.full_name || profile?.public_code || (isLoading ? "Loading…" : unknownCleaner);
}

// A cleaner's name for clients. Pass the name when the response already has
// it; otherwise it is looked up from their public profile. An id of 0 turns
// the lookup off.
export function useCleanerName(cleanerId: number, knownName?: string): string {
  const query = useQuery({ ...profileQuery(cleanerId), enabled: !knownName && cleanerId > 0 });
  return knownName || labelFor(query.data, query.isLoading);
}

// The same for a list: returns a function from cleaner id to name.
export function useCleanerNames(cleanerIds: number[]): (cleanerId: number) => string {
  const unique = [...new Set(cleanerIds.filter((id) => id > 0))];
  const results = useQueries({ queries: unique.map(profileQuery) });
  const names = new Map(unique.map((id, index) => [id, labelFor(results[index]?.data, results[index]?.isLoading ?? false)]));
  return (cleanerId) => names.get(cleanerId) ?? unknownCleaner;
}
