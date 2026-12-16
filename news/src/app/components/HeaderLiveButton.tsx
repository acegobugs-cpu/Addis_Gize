"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { Radio, ExternalLink, ChevronDown } from "lucide-react";
import { useLiveSessions } from "./LiveSessionsProvider";
import { useLocale } from "./TranslationProvider";
import {
  pickLiveSessionCategories,
  pickLiveSessionLocale,
} from "@/types/liveSession";

export default function HeaderLiveButton() {
  const { activeSessions } = useLiveSessions();
  const lan = useLocale() || "am";
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const handleClickOutside = (e: MouseEvent) => {
      if (
        containerRef.current &&
        !containerRef.current.contains(e.target as Node)
      ) {
        setOpen(false);
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };

    document.addEventListener("mousedown", handleClickOutside);
    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
      document.removeEventListener("keydown", handleKeyDown);
    };
  }, []);

  if (activeSessions.length === 0) return null;

  return (
    <div ref={containerRef} className="relative z-50">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        aria-haspopup="menu"
        className="inline-flex items-center gap-2 rounded-full bg-red-600 px-3 py-1.5 text-xs font-bold uppercase tracking-wider text-white shadow-sm transition-colors hover:bg-red-700 focus:outline-none focus:ring-2 focus:ring-red-500 focus:ring-offset-2"
      >
        <span className="relative flex h-2 w-2">
          <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-white opacity-75" />
          <span className="relative inline-flex h-2 w-2 rounded-full bg-white" />
        </span>
        <span>LIVE ({activeSessions.length})</span>
        <ChevronDown
          size={14}
          className={`transition-transform duration-150 ${open ? "rotate-180" : ""}`}
        />
      </button>

      {open && (
        <div
          role="menu"
          className="absolute right-0 mt-2 w-80 max-w-[90vw] rounded-lg border border-border bg-canvas shadow-xl overflow-hidden"
        >
          <div className="flex items-center justify-between border-b border-border bg-surface px-4 py-2.5">
            <span className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-red-600">
              <Radio size={14} />
              Live Now ({activeSessions.length})
            </span>
          </div>

          <ul className="max-h-80 divide-y divide-border overflow-y-auto">
            {activeSessions.map((session) => {
              const tr = pickLiveSessionLocale(session, lan);
              if (!tr) return null;
              const categoryNames = pickLiveSessionCategories(session, lan);

              return (
                <li key={session.id}>
                  <Link
                    href={`/${lan}/live/${tr.slug}`}
                    onClick={() => setOpen(false)}
                    className="flex items-start justify-between gap-3 px-4 py-3 text-left transition-colors hover:bg-surface"
                  >
                    <div className="min-w-0 flex-1">
                      {categoryNames.length > 0 && (
                        <span className="mb-0.5 block truncate text-[10px] font-semibold uppercase tracking-wider text-red-600">
                          {categoryNames.join(" • ")}
                        </span>
                      )}
                      <p className="truncate text-sm font-semibold text-ink">
                        {tr.title}
                      </p>
                      {tr.summary && (
                        <p className="mt-0.5 line-clamp-2 text-xs text-muted">
                          {tr.summary}
                        </p>
                      )}
                    </div>
                    <ExternalLink size={14} className="mt-1 shrink-0 text-muted" />
                  </Link>
                </li>
              );
            })}
          </ul>
        </div>
      )}
    </div>
  );
}
