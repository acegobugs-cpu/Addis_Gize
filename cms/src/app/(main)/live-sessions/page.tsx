"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import Link from "next/link";
import Select from "react-select";
import {
  Radio,
  Play,
  Square,
  RefreshCw,
  ExternalLink,
  Pencil,
  Languages,
} from "lucide-react";
import {
  endLiveSession,
  getActiveLiveSessions,
  getCategories,
  startLiveSession,
} from "@/app/lib/api";
import { Cat } from "@/app/types/category";
import { Locale } from "@/app/types/locale";
import { LiveSession } from "@/app/types/liveSession";

function slugify(value: string): string {
  return value
    .slice(0, 250)
    .normalize("NFKD")
    .replace(/[^\u1200-\u137F\w\s-]/gu, "")
    .trim()
    .replace(/\s+/g, "-")
    .toLowerCase();
}

export default function LiveSessionsPage() {
  const [sessions, setSessions] = useState<LiveSession[]>([]);
  const [categories, setCategories] = useState<Cat[]>([]);
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [endingId, setEndingId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);

  const [locale, setLocale] = useState<Locale>("am");
  const [title, setTitle] = useState("");
  const [slug, setSlug] = useState("");
  const [slugEdited, setSlugEdited] = useState(false);
  const [categoryIds, setCategoryIds] = useState<string[]>([]);
  const [summary, setSummary] = useState("");
  const [streamUrl, setStreamUrl] = useState("");

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [sessionsRes, categoriesRes] = await Promise.all([
        getActiveLiveSessions(),
        getCategories(),
      ]);
      setSessions(Array.isArray(sessionsRes.data) ? sessionsRes.data : []);
      setCategories(Array.isArray(categoriesRes.data) ? categoriesRes.data : []);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to load live sessions"
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const handleTitleChange = (val: string) => {
    setTitle(val);
    if (!slugEdited) {
      setSlug(slugify(val));
    }
  };

  const categoryOptions = categories.map((cat: Cat) => {
    const translation = cat[locale];
    return {
      value: cat.id,
      label: translation?.name || `Missing Translation (${locale})`,
    };
  });

  const handleStart = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSuccess(null);
    setSubmitting(true);

    try {
      const res = await startLiveSession({
        stream_url: streamUrl.trim() || undefined,
        category_ids: categoryIds,
        translations: [
          {
            locale,
            title: title.trim(),
            slug: slug.trim(),
            summary: summary.trim() || undefined,
          },
        ],
      });

      if (res.data) {
        setSessions((prev) => [res.data!, ...prev]);
      } else {
        await loadData();
      }

      setSuccess(`Live session "${title.trim()}" (${locale}) started.`);
      setTitle("");
      setSlug("");
      setSlugEdited(false);
      setCategoryIds([]);
      setSummary("");
      setStreamUrl("");
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to start live session"
      );
    } finally {
      setSubmitting(false);
    }
  };

  const handleEnd = async (session: LiveSession) => {
    setError(null);
    setSuccess(null);
    setEndingId(session.id);

    const displayTitle =
      session.translations?.find((t) => t.locale === locale)?.title ||
      session.translations?.[0]?.title ||
      session.id;

    try {
      await endLiveSession(session.id);
      setSessions((prev) => prev.filter((s) => s.id !== session.id));
      setSuccess(`Live session "${displayTitle}" ended.`);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to end live session"
      );
    } finally {
      setEndingId(null);
    }
  };

  return (
    <div className="mx-auto max-w-5xl p-6 space-y-8 text-ink">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="flex items-center gap-2 text-2xl font-bold">
            <Radio className="text-red-600" size={24} />
            Live Sessions
          </h1>
          <p className="mt-1 text-sm text-muted">
            Start and end localized live broadcasts across supported languages.
          </p>
        </div>

        <button
          type="button"
          onClick={loadData}
          disabled={loading}
          className="inline-flex items-center gap-2 rounded-md border border-border bg-surface px-3 py-2 text-sm font-medium text-ink hover:bg-canvas transition-colors disabled:opacity-50"
        >
          <RefreshCw size={15} className={loading ? "animate-spin" : ""} />
          Refresh
        </button>
      </div>

      {error && (
        <div className="rounded-md border border-red-500/40 bg-red-500/10 px-4 py-3 text-sm text-red-600">
          {error}
        </div>
      )}

      {success && (
        <div className="rounded-md border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-700">
          {success}
        </div>
      )}

      {/* Start New Live Session Form */}
      <section className="rounded-xl border border-border bg-surface p-6 shadow-sm">
        <h2 className="text-lg font-semibold mb-4">Start New Live Stream</h2>
        <form onSubmit={handleStart} className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs font-medium text-muted uppercase">
              Language *
            </label>
            <select
              value={locale}
              onChange={(e) => setLocale(e.target.value as Locale)}
              required
              className="w-full rounded-md border border-border bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-east"
            >
              <option value="om">Oromo (om)</option>
              <option value="am">Amharic (am)</option>
              <option value="en">English (en)</option>
              <option value="sw">Swahili (sw)</option>
            </select>
          </div>

          <div>
            <label className="mb-1 block text-xs font-medium text-muted uppercase">
              Categories
            </label>
            <Select
              instanceId="live-session-category-select"
              isMulti
              options={categoryOptions}
              value={categoryOptions.filter((opt) =>
                categoryIds.includes(opt.value)
              )}
              onChange={(selected) =>
                setCategoryIds(
                  selected ? selected.map((opt) => opt.value) : []
                )
              }
              className="text-sm text-black"
              classNamePrefix="react-select"
            />
          </div>

          <div>
            <label className="mb-1 block text-xs font-medium text-muted uppercase">
              Title *
            </label>
            <input
              type="text"
              required
              minLength={2}
              value={title}
              onChange={(e) => handleTitleChange(e.target.value)}
              placeholder="Breaking News: Press Briefing"
              className="w-full rounded-md border border-border bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-east"
            />
          </div>

          <div>
            <label className="mb-1 block text-xs font-medium text-muted uppercase">
              Slug *
            </label>
            <input
              type="text"
              required
              minLength={2}
              value={slug}
              onChange={(e) => {
                setSlugEdited(true);
                setSlug(e.target.value);
              }}
              placeholder="breaking-news-press-briefing"
              className="w-full rounded-md border border-border bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-east"
            />
          </div>

          <div className="md:col-span-2">
            <label className="mb-1 block text-xs font-medium text-muted uppercase">
              Stream URL
            </label>
            <input
              type="url"
              value={streamUrl}
              onChange={(e) => setStreamUrl(e.target.value)}
              placeholder="https://stream.example.com/live/index.m3u8"
              className="w-full rounded-md border border-border bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-east"
            />
          </div>

          <div className="md:col-span-2">
            <label className="mb-1 block text-xs font-medium text-muted uppercase">
              Summary
            </label>
            <textarea
              rows={2}
              value={summary}
              onChange={(e) => setSummary(e.target.value)}
              placeholder="Short description of the live broadcast..."
              className="w-full rounded-md border border-border bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-east"
            />
          </div>

          <div className="md:col-span-2 flex justify-end">
            <button
              type="submit"
              disabled={submitting}
              className="inline-flex items-center gap-2 rounded-md bg-red-600 px-4 py-2 text-sm font-semibold text-white hover:bg-red-700 transition-colors disabled:opacity-50"
            >
              <Play size={16} />
              {submitting ? "Starting..." : "Start Live Stream"}
            </button>
          </div>
        </form>
      </section>

      {/* Active Live Sessions */}
      <section className="rounded-xl border border-border bg-surface p-6 shadow-sm">
        <div className="mb-4 flex items-center justify-between">
          <h2 className="text-lg font-semibold">
            Currently Live ({sessions.length})
          </h2>
        </div>

        {loading ? (
          <p className="text-sm text-muted">Loading active streams...</p>
        ) : sessions.length === 0 ? (
          <p className="text-sm text-muted">
            No live streams are currently active.
          </p>
        ) : (
          <div className="divide-y divide-border">
            {sessions.map((session) => {
              const tr =
                session.translations?.find((t) => t.locale === locale) ||
                session.translations?.[0];
              const categoryNames = (session.categories || [])
                .map((c) => c[locale]?.name || c.en?.name || c.am?.name)
                .filter(Boolean);

              return (
                <div
                  key={session.id}
                  className="flex flex-col gap-3 py-4 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="inline-flex items-center gap-1 rounded-full bg-red-600 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider text-white">
                        LIVE
                      </span>
                      {tr && (
                        <span className="rounded bg-canvas px-1.5 py-0.5 text-[10px] font-semibold uppercase text-muted border border-border">
                          {tr.locale}
                        </span>
                      )}
                      {categoryNames.map((name, idx) => (
                        <span
                          key={idx}
                          className="text-xs font-medium uppercase text-muted"
                        >
                          {name}
                        </span>
                      ))}
                      {tr && (
                        <span className="text-xs text-muted">/{tr.slug}</span>
                      )}
                    </div>
                    <h3 className="mt-1 text-base font-semibold text-ink">
                      {tr?.title || session.id}
                    </h3>
                    {tr?.summary && (
                      <p className="mt-0.5 text-xs text-muted line-clamp-2">
                        {tr.summary}
                      </p>
                    )}
                    {session.stream_url && (
                      <a
                        href={session.stream_url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="mt-1 inline-flex items-center gap-1 text-xs text-east hover:underline"
                      >
                        {session.stream_url}
                        <ExternalLink size={12} />
                      </a>
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-2 shrink-0">
                    <Link
                      href={`/live-sessions/${session.id}/edit`}
                      className="inline-flex items-center gap-1.5 rounded-md border border-border bg-canvas px-3 py-2 text-xs font-semibold text-ink hover:bg-surface transition-colors"
                    >
                      <Pencil size={13} />
                      Edit
                    </Link>
                    <Link
                      href={`/live-sessions/${session.id}/locale`}
                      className="inline-flex items-center gap-1.5 rounded-md border border-border bg-canvas px-3 py-2 text-xs font-semibold text-ink hover:bg-surface transition-colors"
                    >
                      <Languages size={13} />
                      Add Locale
                    </Link>
                    <button
                      type="button"
                      onClick={() => handleEnd(session)}
                      disabled={endingId === session.id}
                      className="inline-flex items-center gap-1.5 rounded-md border border-red-500/40 bg-red-600/10 px-3 py-2 text-xs font-semibold text-red-600 hover:bg-red-600 hover:text-white transition-colors disabled:opacity-50"
                    >
                      <Square size={14} />
                      {endingId === session.id ? "Ending..." : "End Stream"}
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>
    </div>
  );
}
