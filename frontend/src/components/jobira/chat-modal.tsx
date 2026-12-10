import { useState, useEffect, useRef } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  MessageSquare,
  Send,
  X,
  Loader2,
  Clock,
  CheckCheck,
  Calendar,
  ChevronLeft,
  Sparkles,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  chatApi,
  type Message,
} from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { errorMessage } from "@/lib/api-errors";
import { ErrorState } from "./state-panel";

const conversationPollMs = 30_000;
const messagePollMs = 15_000;
// chat.ErrMessageTooLong
const maxMessageLength = 4000;

interface ChatModalProps {
  isOpen: boolean;
  onClose: () => void;
  bookingId?: number;
  initialConversationId?: number;
  recipientName?: string;
}

export function ChatModal({
  isOpen,
  onClose,
  bookingId,
  initialConversationId,
  recipientName,
}: ChatModalProps) {
  const { user } = useAuth();
  const queryClient = useQueryClient();
  // The conversation the user picked (or the parent passed in). When there
  // is none, the booking's conversation or the first one is shown.
  const [chosenConversationId, setSelectedConversationId] = useState<number | null>(
    initialConversationId ?? null
  );
  const [messageText, setMessageText] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const messagesEndRef = useRef<HTMLDivElement | null>(null);

  // Follow a new initialConversationId from the parent without an effect.
  const [lastInitialId, setLastInitialId] = useState(initialConversationId);
  if (initialConversationId !== lastInitialId) {
    setLastInitialId(initialConversationId);
    if (initialConversationId) setSelectedConversationId(initialConversationId);
  }

  // Polling is deliberately slow: the API is rate limited per IP and chat
  // has no push channel yet. React Query pauses it while the tab is hidden.
  const {
    data: conversations = [],
    isLoading: loadingConversations,
    error: conversationsError,
    refetch: refetchConversations,
  } = useQuery({
    queryKey: ["chat", "conversations"],
    queryFn: () => chatApi.listConversations(),
    enabled: isOpen && !!user,
    refetchInterval: isOpen ? conversationPollMs : false,
  });

  useEffect(() => {
    if (!isOpen) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [isOpen, onClose]);

  const bookingConversation = bookingId ? conversations.find((c) => c.booking_id === bookingId) : undefined;
  const selectedConversationId =
    chosenConversationId ?? bookingConversation?.id ?? (bookingId ? null : (conversations[0]?.id ?? null));

  // Start the booking's conversation if it doesn't exist yet.
  const startConversation = useMutation({
    mutationFn: (id: number) => chatApi.createConversation(id),
    onSuccess: (conv) => {
      setSelectedConversationId(conv.id);
      void queryClient.invalidateQueries({ queryKey: ["chat", "conversations"] });
    },
    onError: (err) => {
      console.error("Failed to initialize conversation", err);
      setErrorMsg("Could not load or start conversation for this booking.");
    },
  });
  const isInitializing = startConversation.isPending;
  const { mutate: startConversationFor } = startConversation;

  useEffect(() => {
    if (!isOpen || initialConversationId || !bookingId || loadingConversations) return;
    // errorMsg stops a failed create (e.g. a 403) from retrying in a loop.
    if (!bookingConversation && !chosenConversationId && !isInitializing && !errorMsg) {
      startConversationFor(bookingId);
    }
  }, [isOpen, initialConversationId, bookingId, loadingConversations, bookingConversation, chosenConversationId, isInitializing, errorMsg, startConversationFor]);

  // Load messages for the active conversation
  const { data: messages = [], isLoading: loadingMessages } = useQuery({
    queryKey: ["chat", "messages", selectedConversationId],
    queryFn: () =>
      selectedConversationId ? chatApi.listMessages(selectedConversationId) : Promise.resolve([]),
    enabled: isOpen && !!selectedConversationId,
    refetchInterval: isOpen && !!selectedConversationId ? messagePollMs : false,
  });

  // Scroll to bottom whenever messages update
  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages]);

  // Mark the open conversation as read only when it has unread messages,
  // then refresh the list so the unread badges clear.
  const activeUnread = conversations.find((c) => c.id === selectedConversationId)?.unread_count ?? 0;
  useEffect(() => {
    if (!isOpen || !selectedConversationId || activeUnread === 0) return;
    chatApi
      .markAsRead(selectedConversationId)
      .then(() => queryClient.invalidateQueries({ queryKey: ["chat", "conversations"] }))
      .catch(() => {});
  }, [isOpen, selectedConversationId, activeUnread, queryClient]);

  // Send message mutation
  const sendMutation = useMutation({
    mutationFn: async ({ convId, text }: { convId: number; text: string }) => {
      return chatApi.sendMessage(convId, text);
    },
    onSuccess: (newMessage) => {
      setMessageText("");
      queryClient.setQueryData<Message[]>(
        ["chat", "messages", selectedConversationId],
        (old = []) => [...old, newMessage]
      );
      void queryClient.invalidateQueries({ queryKey: ["chat", "conversations"] });
    },
    onError: (err) => {
      setErrorMsg(errorMessage(err, "Failed to send message. Please try again."));
    },
  });

  const handleSendMessage = (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    if (!messageText.trim() || !selectedConversationId || sendMutation.isPending) return;
    setErrorMsg(null);
    sendMutation.mutate({ convId: selectedConversationId, text: messageText.trim() });
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      handleSendMessage();
    }
  };

  if (!isOpen) return null;

  const activeConv = conversations.find((c) => c.id === selectedConversationId);
  const activeTitle =
    recipientName ||
    activeConv?.other_user_name ||
    (activeConv ? `Booking #${activeConv.booking_id}` : "Chat");

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-2 sm:p-4 backdrop-blur-sm animate-in fade-in duration-200">
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Booking messages"
        className="relative flex h-[85vh] max-h-[700px] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-border bg-card shadow-2xl"
      >
        {/* Top Header */}
        <header className="flex h-16 items-center justify-between border-b border-border bg-card px-4 sm:px-6">
          <div className="flex items-center gap-3">
            {/* Mobile back button when viewing conversation */}
            {selectedConversationId && conversations.length > 1 && (
              <Button
                variant="ghost"
                size="icon"
                className="md:hidden"
                onClick={() => setSelectedConversationId(null)}
              >
                <ChevronLeft className="h-5 w-5" />
              </Button>
            )}
            <div className="flex h-10 w-10 items-center justify-center rounded-full bg-primary/10 text-primary">
              <MessageSquare className="h-5 w-5" />
            </div>
            <div>
              <h2 className="font-display text-base font-bold text-foreground">
                {activeTitle}
              </h2>
              <p className="text-xs text-muted-foreground">
                {activeConv?.booking_id ? `Linked to Booking #${activeConv.booking_id}` : "Direct Messaging"}
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <Button
              variant="ghost"
              size="icon"
              onClick={onClose}
              className="text-muted-foreground hover:text-foreground"
            >
              <X className="h-5 w-5" />
            </Button>
          </div>
        </header>

        {/* Body Content */}
        <div className="flex flex-1 overflow-hidden">
          {/* Conversation List Sidebar (hidden on mobile if conversation is selected) */}
          <aside
            className={`w-full flex-col border-r border-border bg-muted/20 md:flex md:w-72 lg:w-80 ${
              selectedConversationId ? "hidden md:flex" : "flex"
            }`}
          >
            <div className="border-b border-border p-3 text-xs font-semibold text-muted-foreground uppercase tracking-wider">
              Conversations ({conversations.length})
            </div>

            <div className="flex-1 overflow-y-auto divide-y divide-border/60">
              {loadingConversations ? (
                <div className="flex flex-col items-center justify-center p-8 text-center text-xs text-muted-foreground">
                  <Loader2 className="mb-2 h-5 w-5 animate-spin text-primary" />
                  Loading conversations...
                </div>
              ) : conversationsError ? (
                <div className="p-3">
                  <ErrorState error={conversationsError} onRetry={() => void refetchConversations()} compact />
                </div>
              ) : conversations.length === 0 ? (
                <div className="p-6 text-center text-xs text-muted-foreground">
                  <p>No conversations found.</p>
                  <p className="mt-1">Messages initiated from bookings will appear here.</p>
                </div>
              ) : (
                conversations.map((conv) => {
                  const isSelected = conv.id === selectedConversationId;
                  const timeStr = conv.last_message_at
                    ? new Date(conv.last_message_at).toLocaleDateString("en-GB", {
                        hour: "2-digit",
                        minute: "2-digit",
                      })
                    : "";

                  return (
                    <button
                      key={conv.id}
                      onClick={() => setSelectedConversationId(conv.id)}
                      className={`flex w-full items-start gap-3 p-3 text-left transition-colors hover:bg-muted/50 ${
                        isSelected ? "bg-primary/10 border-l-4 border-primary" : ""
                      }`}
                    >
                      <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-secondary font-bold text-xs">
                        {conv.other_user_name ? conv.other_user_name.slice(0, 2).toUpperCase() : "U"}
                      </div>
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center justify-between">
                          <p className="truncate text-xs font-bold text-foreground">
                            {conv.other_user_name || `Booking #${conv.booking_id}`}
                          </p>
                          {timeStr && (
                            <span className="text-[10px] text-muted-foreground">{timeStr}</span>
                          )}
                        </div>
                        <p className="mt-0.5 truncate text-[11px] text-muted-foreground">
                          {conv.last_message || "No messages yet"}
                        </p>
                        <div className="mt-1 flex items-center gap-1.5 text-[10px] text-muted-foreground">
                          <Calendar className="h-2.5 w-2.5" />
                          <span>Booking #{conv.booking_id}</span>
                          {conv.unread_count > 0 && (
                            <span className="ml-auto rounded-full bg-primary px-1.5 py-0.2 text-[9px] font-bold text-primary-foreground">
                              {conv.unread_count}
                            </span>
                          )}
                        </div>
                      </div>
                    </button>
                  );
                })
              )}
            </div>
          </aside>

          {/* Active Chat Conversation Area */}
          <main
            className={`flex flex-1 flex-col bg-background ${
              !selectedConversationId ? "hidden md:flex" : "flex"
            }`}
          >
            {isInitializing ? (
              <div className="flex flex-1 flex-col items-center justify-center p-8 text-center">
                <Loader2 className="h-8 w-8 animate-spin text-primary" />
                <p className="mt-3 text-sm font-semibold">Connecting to conversation...</p>
              </div>
            ) : !selectedConversationId ? (
              <div className="flex flex-1 flex-col items-center justify-center p-8 text-center text-muted-foreground">
                <div className="flex h-12 w-12 items-center justify-center rounded-full bg-secondary">
                  <MessageSquare className="h-6 w-6 text-muted-foreground" />
                </div>
                <h3 className="mt-3 font-display font-semibold text-foreground">Select a Conversation</h3>
                <p className="mt-1 text-xs">Choose a conversation from the sidebar to view messages.</p>
                {errorMsg && (
                  <p role="alert" className="mt-3 text-xs font-medium text-destructive">
                    {errorMsg}
                  </p>
                )}
              </div>
            ) : (
              <>
                {/* Messages Scroll Area */}
                <div className="flex-1 overflow-y-auto p-4 sm:p-6 space-y-4">
                  {loadingMessages ? (
                    <div className="flex h-full items-center justify-center">
                      <Loader2 className="h-6 w-6 animate-spin text-primary" />
                    </div>
                  ) : messages.length === 0 ? (
                    <div className="flex h-full flex-col items-center justify-center text-center text-muted-foreground">
                      <div className="rounded-full bg-primary/10 p-4 text-primary">
                        <Sparkles className="h-6 w-6" />
                      </div>
                      <h4 className="mt-3 text-sm font-bold text-foreground">Start the conversation</h4>
                      <p className="mt-1 max-w-xs text-xs">
                        Discuss details, access instructions, cleaning preferences or schedule changes.
                      </p>
                      <div className="mt-4 flex flex-wrap justify-center gap-2">
                        {[
                          "Hello! Looking forward to the booking.",
                          "Could you confirm the property access details?",
                          "Are there any specific focus areas?",
                        ].map((prompt) => (
                          <button
                            key={prompt}
                            onClick={() => setMessageText(prompt)}
                            className="rounded-full border border-border bg-card px-3 py-1 text-xs text-muted-foreground hover:border-primary hover:text-foreground transition-colors"
                          >
                            {prompt}
                          </button>
                        ))}
                      </div>
                    </div>
                  ) : (
                    messages.map((msg) => {
                      const isMe = user?.id ? msg.sender_id === user.id : false;
                      const timeStr = new Date(msg.created_at).toLocaleTimeString("en-GB", {
                        hour: "2-digit",
                        minute: "2-digit",
                      });

                      return (
                        <div
                          key={msg.id}
                          className={`flex flex-col ${isMe ? "items-end" : "items-start"}`}
                        >
                          <div
                            className={`max-w-[80%] rounded-2xl px-4 py-2.5 text-xs sm:text-sm shadow-sm ${
                              isMe
                                ? "bg-primary text-primary-foreground rounded-br-none"
                                : "bg-muted text-foreground rounded-bl-none"
                            }`}
                          >
                            <p className="whitespace-pre-wrap leading-relaxed">{msg.content}</p>
                          </div>
                          <div className="mt-1 flex items-center gap-1 text-[10px] text-muted-foreground px-1">
                            <Clock className="h-2.5 w-2.5" />
                            <span>{timeStr}</span>
                            {isMe && msg.is_read && (
                              <CheckCheck className="h-3 w-3 text-primary ml-1" />
                            )}
                          </div>
                        </div>
                      );
                    })
                  )}
                  <div ref={messagesEndRef} />
                </div>

                {/* Error Banner */}
                {errorMsg && (
                  <div className="bg-destructive/10 px-4 py-2 text-xs text-destructive border-t border-destructive/20 flex justify-between items-center">
                    <span>{errorMsg}</span>
                    <button onClick={() => setErrorMsg(null)} className="font-bold underline ml-2">
                      Dismiss
                    </button>
                  </div>
                )}

                {/* Input Composer */}
                <form
                  onSubmit={handleSendMessage}
                  className="flex items-center gap-2 border-t border-border bg-card p-3 sm:p-4"
                >
                  <Input
                    value={messageText}
                    onChange={(e) => setMessageText(e.target.value)}
                    onKeyDown={handleKeyDown}
                    placeholder="Type a message... (Press Enter to send)"
                    aria-label="Message"
                    maxLength={maxMessageLength}
                    disabled={sendMutation.isPending}
                    className="flex-1 text-xs sm:text-sm"
                  />
                  <Button
                    type="submit"
                    disabled={!messageText.trim() || sendMutation.isPending}
                    className="gap-1.5"
                  >
                    {sendMutation.isPending ? (
                      <Loader2 className="h-4 w-4 animate-spin" />
                    ) : (
                      <Send className="h-4 w-4" />
                    )}
                    <span className="hidden sm:inline">Send</span>
                  </Button>
                </form>
              </>
            )}
          </main>
        </div>
      </div>
    </div>
  );
}
