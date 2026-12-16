"use client";

import { use, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeft, Languages } from "lucide-react";
import { addLiveSessionLocale, getLiveSessionById } from "@/app/lib/api";
import { LiveSession } from "@/app/types/liveSession";
import { getMissingLocales, LOCALE_LABELS, Locale } from "@/app/types/locale";

interface PageProps {
  params: Promise<{ id: string }>;
}

function slugify(value: string): string {
  return value
    .slice(0, 250)
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/[^፡-፯\u1200-\u137F\w\s-]/gu, "")
    .trim()
    .replace(/\s+/g, "-")
    .toLowerCase();
}

export default function AddLiveSessionLocalePage({ params }: PageProps) {
  const router = useRouter();
  const { id: sessionId } = use(params);

  const [session, setSession] = useState<LiveSession | null>(null);
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [success, setSuccess] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [locale, setLocale] = useState<Locale | "">("");
  const [title, setTitle] = useState("");
  const [slug, setSlug] = useState("");
  const [slugEdited, setSlugEdited] = useState(false);
  const [summary, setSummary] = useState("");

  useEffect(() => {
    async function loadSession() {
      try {
        setLoading(true);
        const res = await getLiveSessionById(sessionId);
        if (res?.data) {
          setSession(res.data);
          const existingLocales =
            res.data.translations?.map((t) => t.locale) || [];
          const missing = getMissingLocales(existingLocales);
          setLocale(missing[0] || "");
        }
      } catch (err) {
        setError(
          err instanceof Error ? err.message : "Failed to load live session."
        );
      } finally {
        setLoading(false);
      }
    }

    if (sessionId) loadSession();
  }, [sessionId]);

  const missingLocales = session
    ? getMissingLocales(session.translations?.map((t) => t.locale) || [])
    : [];

  const handleTitleChange = (val: string) => {
    setTitle(val);
    if (!slugEdited) {
      setSlug(slugify(val));
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!session || !locale) return;

    setSubmitting(true);
    setError(null);

    try {
      await addLiveSessionLocale({
        live_session_id: session.id,
        locale,
        title: title.trim(),
        slug: slug.trim(),
        summary: summary.trim() || undefined,
      });

      setSuccess(true);
      setTimeout(() => {
        router.push("/live-sessions");
      }, 800);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to add translation."
      );
    } finally {
      setSubmitting(false);
    }
  };

  if (loading) {
    return (
      <div className="mx-auto max-w-3xl p-6 text-sm text-muted">
        Loading live session...
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-3xl p-6 space-y-6 text-ink">
      <div className="flex items-center justify-between">
        <div>
          <Link
            href="/live-sessions"
            className="inline-flex items-center gap-1.5 text-sm text-muted hover:text-ink transition-colors"
          >
            <ArrowLeft size={16} />
            Back to Live Sessions
          </Link>
          <h1 className="mt-2 flex items-center gap-2 text-2xl font-bold">
            <Languages size={22} className="text-east" />
            Add Live Session Translation
          </h1>
          {session?.translations?.[0] && (
            <p className="mt-1 text-sm text-muted">
              Base: {session.translations[0].title} ({session.translations[0].locale})
            </p>
          )}
        </div>
      </div>

      {error && (
        <div className="rounded-md border border-red-500/40 bg-red-500/10 px-4 py-3 text-sm text-red-600">
          {error}
        </div>
      )}

      {success && (
        <div className="rounded-md border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-700">
          Translation added! Redirecting...
        </div>
      )}

      {missingLocales.length === 0 ? (
        <div className="rounded-xl border border-border bg-surface p-6 text-sm text-muted">
          All supported locales ({Object.keys(LOCALE_LABELS).join(", ")}) already
          exist for this live session.
        </div>
      ) : (
        <form
          onSubmit={handleSubmit}
          className="rounded-xl border border-border bg-surface p-6 shadow-sm space-y-4"
        >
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
              {missingLocales.map((loc) => (
                <option key={loc} value={loc}>
                  {LOCALE_LABELS[loc].name} ({loc})
                </option>
              ))}
            </select>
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
              placeholder="Translated live stream title"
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
              placeholder="translated-live-slug"
              className="w-full rounded-md border border-border bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-east"
            />
          </div>

          <div>
            <label className="mb-1 block text-xs font-medium text-muted uppercase">
              Summary
            </label>
            <textarea
              rows={3}
              value={summary}
              onChange={(e) => setSummary(e.target.value)}
              placeholder="Translated summary..."
              className="w-full rounded-md border border-border bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-east"
            />
          </div>

          <div className="flex justify-end">
            <button
              type="submit"
              disabled={submitting}
              className="rounded-md bg-east px-4 py-2 text-sm font-semibold text-canvas hover:bg-east-hover transition-colors disabled:opacity-50"
            >
              {submitting ? "Adding..." : "Add Translation"}
            </button>
          </div>
        </form>
      )}
    </div>
  );
}
