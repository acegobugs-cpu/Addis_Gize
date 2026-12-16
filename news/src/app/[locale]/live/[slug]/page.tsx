"use client";

import { useParams } from "next/navigation";
import Link from "next/link";
import { Radio, ArrowLeft, ExternalLink } from "lucide-react";
import { useLiveSessions } from "@/app/components/LiveSessionsProvider";
import {
  pickLiveSessionCategories,
  pickLiveSessionLocale,
} from "@/types/liveSession";

export default function LiveSessionPage() {
  const params = useParams<{ locale: string; slug: string }>();
  const { activeSessions } = useLiveSessions();
  const locale = params?.locale || "am";
  const slug = params?.slug;

  const session = activeSessions.find((s) =>
    s.translations?.some((t) => t.slug === slug)
  );

  if (!session) {
    return (
      <div className="mx-auto max-w-4xl px-4 py-16 text-center">
        <div className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-full bg-surface text-muted">
          <Radio size={24} />
        </div>
        <h1 className="text-2xl font-bold text-ink">
          This live session is not currently active
        </h1>
        <p className="mt-2 text-sm text-muted">
          The broadcast may have ended or has not started yet.
        </p>
        <Link
          href={`/${locale}`}
          className="mt-6 inline-flex items-center gap-2 rounded-md bg-east px-4 py-2 text-sm font-medium text-canvas hover:bg-east-hover transition-colors"
        >
          <ArrowLeft size={16} />
          Back to Home
        </Link>
      </div>
    );
  }

  const tr =
    pickLiveSessionLocale(session, locale) ||
    session.translations.find((t) => t.slug === slug);
  const categoryNames = pickLiveSessionCategories(session, locale);

  return (
    <div className="mx-auto max-w-5xl px-4 py-8">
      <div className="mb-4 flex items-center justify-between">
        <Link
          href={`/${locale}`}
          className="inline-flex items-center gap-1.5 text-sm font-medium text-muted hover:text-ink transition-colors"
        >
          <ArrowLeft size={16} />
          Back to News
        </Link>
        <span className="inline-flex items-center gap-1.5 rounded-full bg-red-600 px-3 py-1 text-xs font-bold uppercase tracking-wider text-white">
          <span className="h-2 w-2 animate-pulse rounded-full bg-white" />
          LIVE
        </span>
      </div>

      <div className="rounded-xl border border-border bg-surface p-6 shadow-sm">
        {categoryNames.length > 0 && (
          <span className="text-xs font-semibold uppercase tracking-wider text-red-600">
            {categoryNames.join(" • ")}
          </span>
        )}
        <h1 className="mt-1 text-2xl font-bold text-ink md:text-3xl">
          {tr?.title}
        </h1>
        {tr?.summary && (
          <p className="mt-3 text-base text-muted">{tr.summary}</p>
        )}

        {session.stream_url ? (
          <div className="mt-6">
            <div className="aspect-video w-full overflow-hidden rounded-lg border border-border bg-black">
              <iframe
                src={session.stream_url}
                title={tr?.title || "Live Stream"}
                className="h-full w-full"
                allow="autoplay; fullscreen; picture-in-picture"
                allowFullScreen
              />
            </div>
            <div className="mt-3 flex justify-end">
              <a
                href={session.stream_url}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1.5 text-xs font-medium text-east hover:underline"
              >
                Open stream in new tab
                <ExternalLink size={13} />
              </a>
            </div>
          </div>
        ) : (
          <div className="mt-6 flex aspect-video w-full flex-col items-center justify-center rounded-lg border border-dashed border-border bg-canvas p-6 text-center">
            <Radio size={32} className="mb-2 text-red-600 animate-pulse" />
            <p className="text-sm font-medium text-ink">
              Live updates in progress
            </p>
            <p className="mt-1 text-xs text-muted">
              No video stream URL attached to this live desk session.
            </p>
          </div>
        )}
      </div>
    </div>
  );
}
