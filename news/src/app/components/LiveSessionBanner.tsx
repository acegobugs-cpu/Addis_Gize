"use client";

import Link from "next/link";
import { Radio, X, ArrowRight } from "lucide-react";
import { useLiveSessions } from "./LiveSessionsProvider";
import { useLocale } from "./TranslationProvider";
import {
  pickLiveSessionCategories,
  pickLiveSessionLocale,
} from "@/types/liveSession";

export default function LiveSessionBanner() {
  const { bannerSessions, dismissSession } = useLiveSessions();
  const lan = useLocale() || "am";

  if (bannerSessions.length === 0) return null;

  return (
    <div
      aria-live="polite"
      className="fixed bottom-4 right-4 z-50 flex w-96 max-w-[calc(100vw-2rem)] flex-col gap-2.5"
    >
      {bannerSessions.map((session) => {
        const tr = pickLiveSessionLocale(session, lan);
        if (!tr) return null;
        const categoryNames = pickLiveSessionCategories(session, lan);

        return (
          <div
            key={session.id}
            role="status"
            className="flex items-start justify-between gap-3 rounded-lg border border-red-500/40 bg-canvas p-4 shadow-xl"
          >
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-2">
                <span className="inline-flex items-center gap-1 rounded bg-red-600 px-1.5 py-0.5 text-[10px] font-bold uppercase tracking-wider text-white">
                  <Radio size={11} />
                  LIVE
                </span>
                {categoryNames.length > 0 && (
                  <span className="truncate text-xs font-medium uppercase tracking-wide text-muted">
                    {categoryNames.join(" • ")}
                  </span>
                )}
              </div>

              <p className="mt-1.5 text-sm font-bold text-ink line-clamp-2">
                {tr.title}
              </p>

              {tr.summary && (
                <p className="mt-1 text-xs text-muted line-clamp-2">
                  {tr.summary}
                </p>
              )}

              <Link
                href={`/${lan}/live/${tr.slug}`}
                className="mt-2.5 inline-flex items-center gap-1 text-xs font-semibold text-red-600 hover:text-red-700"
              >
                Watch Live
                <ArrowRight size={13} />
              </Link>
            </div>

            <button
              type="button"
              onClick={() => dismissSession(session.id)}
              aria-label={`Dismiss live notification for ${tr.title}`}
              className="rounded p-1 text-muted transition-colors hover:bg-surface hover:text-ink"
            >
              <X size={16} />
            </button>
          </div>
        );
      })}
    </div>
  );
}
