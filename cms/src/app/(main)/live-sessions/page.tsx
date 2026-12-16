"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import { Radio, Play, Square, RefreshCw, ExternalLink } from "lucide-react";
import {
  endLiveSession,
  getActiveLiveSessions,
  startLiveSession,
} from "@/app/lib/api";
import { LiveSession } from "@/app/types/liveSession";

function slugify(value: string): string {
  return value
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
}

export default function LiveSessionsPage() {
  const [sessions, setSessions] = useState<LiveSession[]>([]);
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [endingId, setEndingId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);

  const [title, setTitle] = useState("");
  const [slug, setSlug] = useState("");
  const [slugEdited, setSlugEdited] = useState(false);
  const [category, setCategory] = useState("");
  const [summary, setSummary] = useState("");
  const [streamUrl, setStreamUrl] = useState("");

  const loadSessions = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await getActiveLiveSessions();
      setSessions(Array.isArray(res.data) ? res.data : []);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to load active sessions"
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadSessions();
  }, [loadSessions]);

  const handleTitleChange = (val: string) => {
    setTitle(val);
    if (!slugEdited) {
      setSlug(slugify(val));
    }
  };

  const handleStart = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSuccess(null);
    setSubmitting(true);

    try {
      const res = await startLiveSession({
        title: title.trim(),
        slug: slug.trim(),
        category: category.trim() || undefined,
        summary: summary.trim() || undefined,
        stream_url: streamUrl.trim() || undefined,
      });

      if (res.data) {
        setSessions((prev) => [res.data!, ...prev]);
      } else {
        await loadSessions();
      }

      setSuccess(`Live session "${title.trim()}" started.`);
      setTitle("");
      setSlug("");
      setSlugEdited(false);
      setCategory("");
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

    try {
      await endLiveSession(session.id);
      setSessions((prev) => prev.filter((s) => s.id !== session.id));
      setSuccess(`Live session "${session.title}" ended.`);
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
            Start and end independent live broadcasts. Changes are pushed to
            readers in real time.
          </p>
        </div>

        <button
          type="button"
          onClick={loadSessions}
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

          <div>
            <label className="mb-1 block text-xs font-medium text-muted uppercase">
              Category
            </label>
            <input
              type="text"
              value={category}
              onChange={(e) => setCategory(e.target.value)}
              placeholder="Politics"
              className="w-full rounded-md border border-border bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-east"
            />
          </div>

          <div>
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
            {sessions.map((session) => (
              <div
                key={session.id}
                className="flex flex-col gap-3 py-4 sm:flex-row sm:items-center sm:justify-between"
              >
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span className="inline-flex items-center gap-1 rounded-full bg-red-600 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider text-white">
                      LIVE
                    </span>
                    {session.category && (
                      <span className="text-xs font-medium uppercase text-muted">
                        {session.category}
                      </span>
                    )}
                    <span className="text-xs text-muted">/{session.slug}</span>
                  </div>
                  <h3 className="mt-1 text-base font-semibold text-ink">
                    {session.title}
                  </h3>
                  {session.summary && (
                    <p className="mt-0.5 text-xs text-muted line-clamp-2">
                      {session.summary}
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

                <button
                  type="button"
                  onClick={() => handleEnd(session)}
                  disabled={endingId === session.id}
                  className="inline-flex shrink-0 items-center gap-1.5 rounded-md border border-red-500/40 bg-red-600/10 px-3 py-2 text-xs font-semibold text-red-600 hover:bg-red-600 hover:text-white transition-colors disabled:opacity-50"
                >
                  <Square size={14} />
                  {endingId === session.id ? "Ending..." : "End Stream"}
                </button>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
