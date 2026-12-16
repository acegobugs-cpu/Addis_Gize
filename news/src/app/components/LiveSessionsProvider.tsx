"use client";

import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react";
import { LiveSession, SessionEndedPayload } from "@/types/liveSession";

export const DISMISSED_LIVE_SESSIONS_STORAGE_KEY = "dismissed_live_session_ids";

interface LiveSessionsContextValue {
  activeSessions: LiveSession[];
  bannerSessions: LiveSession[];
  dismissedIds: Set<string>;
  dismissSession: (sessionId: string) => void;
  isConnected: boolean;
}

const LiveSessionsContext = createContext<LiveSessionsContextValue | undefined>(
  undefined
);

function getApiBaseUrl(): string {
  const raw = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";
  return raw.replace(/\/$/, "");
}

function readDismissedIdsFromStorage(): Set<string> {
  if (typeof window === "undefined") return new Set();
  try {
    const raw = window.localStorage.getItem(DISMISSED_LIVE_SESSIONS_STORAGE_KEY);
    if (!raw) return new Set();
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return new Set();
    return new Set(parsed.filter((item): item is string => typeof item === "string"));
  } catch {
    return new Set();
  }
}

function writeDismissedIdsToStorage(ids: Set<string>): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(
      DISMISSED_LIVE_SESSIONS_STORAGE_KEY,
      JSON.stringify(Array.from(ids))
    );
  } catch {
    // Ignore storage quota or private-mode errors gracefully
  }
}

export function LiveSessionsProvider({
  children,
}: {
  children: React.ReactNode;
}) {
  const [activeSessions, setActiveSessions] = useState<LiveSession[]>([]);
  const [dismissedIds, setDismissedIds] = useState<Set<string>>(() =>
    readDismissedIdsFromStorage()
  );
  const [isConnected, setIsConnected] = useState(false);

  // Ensure dismissedIds are hydrated on mount for SSR/client consistency
  useEffect(() => {
    setDismissedIds(readDismissedIdsFromStorage());
  }, []);

  useEffect(() => {
    const streamUrl = `${getApiBaseUrl()}/api/v1/live-sessions/stream`;
    const eventSource = new EventSource(streamUrl);

    eventSource.onopen = () => {
      setIsConnected(true);
    };

    eventSource.onerror = () => {
      setIsConnected(false);
    };

    eventSource.addEventListener("snapshot", (event: MessageEvent) => {
      try {
        const snapshot = JSON.parse(event.data) as LiveSession[];
        if (Array.isArray(snapshot)) {
          setActiveSessions(snapshot);
        }
      } catch {
        // Ignore malformed snapshot payload
      }
    });

    eventSource.addEventListener("session_started", (event: MessageEvent) => {
      try {
        const started = JSON.parse(event.data) as LiveSession;
        if (!started?.id) return;
        setActiveSessions((prev) => {
          const exists = prev.some((s) => s.id === started.id);
          if (exists) {
            return prev.map((s) =>
              s.id === started.id && started.version >= s.version ? started : s
            );
          }
          return [started, ...prev];
        });
      } catch {
        // Ignore malformed session_started payload
      }
    });

    eventSource.addEventListener("session_ended", (event: MessageEvent) => {
      try {
        const payload = JSON.parse(event.data) as SessionEndedPayload;
        if (!payload?.id) return;
        setActiveSessions((prev) => prev.filter((s) => s.id !== payload.id));
      } catch {
        // Ignore malformed session_ended payload
      }
    });

    eventSource.addEventListener("session_updated", (event: MessageEvent) => {
      try {
        const updated = JSON.parse(event.data) as LiveSession;
        if (!updated?.id) return;
        setActiveSessions((prev) =>
          prev.map((s) =>
            s.id === updated.id && updated.version >= s.version ? updated : s
          )
        );
      } catch {
        // Ignore malformed session_updated payload
      }
    });

    return () => {
      eventSource.close();
      setIsConnected(false);
    };
  }, []);

  const dismissSession = useCallback((sessionId: string) => {
    setDismissedIds((prev) => {
      if (prev.has(sessionId)) return prev;
      const next = new Set(prev);
      next.add(sessionId);
      writeDismissedIdsToStorage(next);
      return next;
    });
  }, []);

  const bannerSessions = useMemo(
    () => activeSessions.filter((s) => !dismissedIds.has(s.id)),
    [activeSessions, dismissedIds]
  );

  const value = useMemo(
    () => ({
      activeSessions,
      bannerSessions,
      dismissedIds,
      dismissSession,
      isConnected,
    }),
    [activeSessions, bannerSessions, dismissedIds, dismissSession, isConnected]
  );

  return (
    <LiveSessionsContext.Provider value={value}>
      {children}
    </LiveSessionsContext.Provider>
  );
}

export function useLiveSessions() {
  const ctx = useContext(LiveSessionsContext);
  if (!ctx) {
    throw new Error("useLiveSessions must be used within a LiveSessionsProvider");
  }
  return ctx;
}
