"use client";

import { FormEvent, use, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import Select from "react-select";
import { ArrowLeft, Save } from "lucide-react";
import {
  getCategories,
  getLiveSessionById,
  updateLiveSession,
} from "@/app/lib/api";
import { Cat } from "@/app/types/category";
import { LOCALE_LABELS, Locale } from "@/app/types/locale";
import { LiveSession, LiveSessionLocale } from "@/app/types/liveSession";

interface PageProps {
  params: Promise<{ id: string }>;
}

export default function EditLiveSessionPage({ params }: PageProps) {
  const router = useRouter();
  const { id: sessionId } = use(params);

  const [session, setSession] = useState<LiveSession | null>(null);
  const [categories, setCategories] = useState<Cat[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState(false);

  const [selectedLocale, setSelectedLocale] = useState<Locale>("am");
  const [streamUrl, setStreamUrl] = useState("");
  const [categoryIds, setCategoryIds] = useState<string[]>([]);
  const [translations, setTranslations] = useState<
    Record<string, Partial<LiveSessionLocale>>
  >({});

  useEffect(() => {
    async function loadData() {
      setLoading(true);
      setError(null);
      try {
        const [catRes, sessionRes] = await Promise.all([
          getCategories(),
          getLiveSessionById(sessionId),
        ]);

        if (catRes?.data) setCategories(catRes.data);
        if (!sessionRes?.data) {
          throw new Error("Live session not found.");
        }

        const data = sessionRes.data;
        setSession(data);
        setStreamUrl(data.stream_url || "");
        setCategoryIds(data.categories?.map((c) => c.id) || []);

        const initialMap: Record<string, Partial<LiveSessionLocale>> = {};
        data.translations?.forEach((t) => {
          initialMap[t.locale] = {
            id: t.id,
            locale: t.locale,
            title: t.title || "",
            slug: t.slug || "",
            summary: t.summary || "",
          };
        });
        setTranslations(initialMap);

        if (data.translations?.[0]?.locale) {
          setSelectedLocale(data.translations[0].locale);
        }
      } catch (err) {
        setError(
          err instanceof Error ? err.message : "Failed to load live session."
        );
      } finally {
        setLoading(false);
      }
    }

    if (sessionId) loadData();
  }, [sessionId]);

  const updateTranslationField = (
    loc: Locale,
    updates: Partial<LiveSessionLocale>
  ) => {
    setTranslations((prev) => ({
      ...prev,
      [loc]: {
        ...prev[loc],
        locale: loc,
        ...updates,
      },
    }));
  };

  const categoryOptions = categories.map((cat: Cat) => {
    const tr = cat[selectedLocale];
    return {
      value: cat.id,
      label: tr?.name || `Missing Translation (${selectedLocale})`,
    };
  });

  const activeTranslation = translations[selectedLocale] || {
    locale: selectedLocale,
    title: "",
    slug: "",
    summary: "",
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError(null);
    setSuccess(false);

    try {
      const updated = await updateLiveSession(sessionId, {
        stream_url: streamUrl,
        category_ids: categoryIds,
        translation: {
          id: activeTranslation.id,
          locale: selectedLocale,
          title: activeTranslation.title?.trim(),
          slug: activeTranslation.slug?.trim(),
          summary: activeTranslation.summary?.trim(),
        },
      });

      if (updated.data) {
        setSession(updated.data);
      }
      setSuccess(true);
      setTimeout(() => {
        router.push("/live-sessions");
      }, 800);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to update live session."
      );
    } finally {
      setSaving(false);
    }
  };

  if (loading) {
    return (
      <div className="mx-auto max-w-4xl p-6 text-sm text-muted">
        Loading live session...
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-4xl p-6 space-y-6 text-ink">
      <div>
        <Link
          href="/live-sessions"
          className="inline-flex items-center gap-1.5 text-sm text-muted hover:text-ink transition-colors"
        >
          <ArrowLeft size={16} />
          Back to Live Sessions
        </Link>
        <h1 className="mt-2 text-2xl font-bold">Edit Live Session</h1>
        <p className="mt-1 text-sm text-muted">
          Update stream URL, categories, or localized metadata.
        </p>
      </div>

      {error && (
        <div className="rounded-md border border-red-500/40 bg-red-500/10 px-4 py-3 text-sm text-red-600">
          {error}
        </div>
      )}

      {success && (
        <div className="rounded-md border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-700">
          Live session updated! Redirecting...
        </div>
      )}

      <form
        onSubmit={handleSubmit}
        className="rounded-xl border border-border bg-surface p-6 shadow-sm space-y-5"
      >
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs font-medium text-muted uppercase">
              Language
            </label>
            <select
              value={selectedLocale}
              onChange={(e) => setSelectedLocale(e.target.value as Locale)}
              className="w-full rounded-md border border-border bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-east"
            >
              {(Object.keys(LOCALE_LABELS) as Locale[]).map((loc) => (
                <option key={loc} value={loc}>
                  {LOCALE_LABELS[loc].name} ({loc})
                  {translations[loc] ? "" : " — new"}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label className="mb-1 block text-xs font-medium text-muted uppercase">
              Categories
            </label>
            <Select
              instanceId="edit-live-session-category-select"
              isMulti
              options={categoryOptions}
              value={categoryOptions.filter((opt) =>
                categoryIds.includes(opt.value)
              )}
              onChange={(selected) =>
                setCategoryIds(selected ? selected.map((opt) => opt.value) : [])
              }
              className="text-sm text-black"
              classNamePrefix="react-select"
            />
          </div>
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

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs font-medium text-muted uppercase">
              Title ({selectedLocale}) *
            </label>
            <input
              type="text"
              required
              minLength={2}
              value={activeTranslation.title || ""}
              onChange={(e) =>
                updateTranslationField(selectedLocale, {
                  title: e.target.value,
                })
              }
              className="w-full rounded-md border border-border bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-east"
            />
          </div>

          <div>
            <label className="mb-1 block text-xs font-medium text-muted uppercase">
              Slug ({selectedLocale}) *
            </label>
            <input
              type="text"
              required
              minLength={2}
              value={activeTranslation.slug || ""}
              onChange={(e) =>
                updateTranslationField(selectedLocale, { slug: e.target.value })
              }
              className="w-full rounded-md border border-border bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-east"
            />
          </div>
        </div>

        <div>
          <label className="mb-1 block text-xs font-medium text-muted uppercase">
            Summary ({selectedLocale})
          </label>
          <textarea
            rows={3}
            value={activeTranslation.summary || ""}
            onChange={(e) =>
              updateTranslationField(selectedLocale, {
                summary: e.target.value,
              })
            }
            className="w-full rounded-md border border-border bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-east"
          />
        </div>

        <div className="flex items-center justify-between pt-2">
          <Link
            href={`/live-sessions/${session?.id || sessionId}/locale`}
            className="text-xs font-semibold text-east hover:underline"
          >
            + Add another locale translation
          </Link>
          <button
            type="submit"
            disabled={saving}
            className="inline-flex items-center gap-2 rounded-md bg-east px-4 py-2 text-sm font-semibold text-canvas hover:bg-east-hover transition-colors disabled:opacity-50"
          >
            <Save size={15} />
            {saving ? "Saving..." : "Save Changes"}
          </button>
        </div>
      </form>
    </div>
  );
}
