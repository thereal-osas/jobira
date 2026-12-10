import { useMutation, useQueryClient } from "@tanstack/react-query";
import { notificationsApi } from "./api";

export function useNotificationMutations(onError?: (err: unknown) => void) {
  const queryClient = useQueryClient();
  const refresh = () => void queryClient.invalidateQueries({ queryKey: ["notifications"] });

  const markRead = useMutation({ mutationFn: notificationsApi.markAsRead, onSuccess: refresh, onError });
  const markAllRead = useMutation({ mutationFn: notificationsApi.markAllAsRead, onSuccess: refresh, onError });

  return { markRead, markAllRead };
}
