import { useQuery } from "@tanstack/react-query";
import { savedJobsApi } from "./api";

export function useSavedJobs(enabled = true) {
  return useQuery({ queryKey: ["saved-jobs"], queryFn: savedJobsApi.listMine, enabled });
}
