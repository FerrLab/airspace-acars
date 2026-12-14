import { useState, useEffect, useRef, useCallback } from "react";
import { ChatService, SettingsService } from "../../bindings/airspace-acars";
import { playNotificationSound, type ChatSoundType } from "@/lib/notification-sounds";

/** Where the chat remembers the pilot's user id, learnt from the first message they send. */
export const CHAT_USER_ID_KEY = "acars_chat_user_id";

/** Plays the sound the pilot chose, read now so a change in Settings counts at once. */
async function ping() {
  const settings = await SettingsService.GetSettings();
  playNotificationSound((settings.chatSound as ChatSoundType) || "default");
}

/**
 * Watches the chat from the app shell: lights the unread dot while the chat is
 * closed, and pings for a message from someone else whichever tab is open. The
 * ping used to belong to the chat tab, which is unmounted behind any other, so
 * it was only heard by a pilot already reading the chat.
 */
export function useUnreadChat(isChatOpen: boolean, localMode = false) {
  const [hasUnread, setHasUnread] = useState(false);
  const lastSeenIdRef = useRef<number>(0);
  const initializedRef = useRef(false);

  // When the user opens the chat tab, clear the unread indicator
  useEffect(() => {
    if (isChatOpen) {
      setHasUnread(false);
    }
  }, [isChatOpen]);

  const markSeen = useCallback(() => {
    setHasUnread(false);
  }, []);

  // Poll for new messages (skip in local mode)
  useEffect(() => {
    if (localMode) return;
    let active = true;

    async function check() {
      try {
        const resp = await ChatService.GetMessages(1);
        if (!active || !resp) return;

        const messages = resp.data ?? [];
        const maxId = Math.max(0, ...messages.map((m) => m.id));

        if (!initializedRef.current) {
          // First poll: just record the current max ID, don't flag as unread
          lastSeenIdRef.current = maxId;
          initializedRef.current = true;
          return;
        }

        if (maxId > lastSeenIdRef.current) {
          const lastSeenId = lastSeenIdRef.current;
          lastSeenIdRef.current = maxId;
          if (!isChatOpen) {
            setHasUnread(true);
          }
          const myUserId = Number(localStorage.getItem(CHAT_USER_ID_KEY));
          if (messages.some((m) => m.id > lastSeenId && m.sender_id !== myUserId)) {
            await ping();
          }
        }
      } catch {
        // ignore
      }
    }

    check();
    const interval = setInterval(check, 5_000);
    return () => {
      active = false;
      clearInterval(interval);
    };
  }, [localMode, isChatOpen]);

  return { hasUnread, markSeen };
}
