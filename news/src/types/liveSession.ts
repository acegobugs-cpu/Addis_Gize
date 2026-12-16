import { CategoryLocale } from "./category";
import { Locale } from "./locale";

export type LiveSessionStatus = "draft" | "scheduled" | "live" | "ended";

export interface LiveSessionLocale {
  id: string;
  live_session_id: string;
  locale: Locale;
  title: string;
  slug: string;
  summary?: string;
  created_at: string;
  updated_at: string;
}

export type LocalizedCategory = {
  id: string;
} & Partial<Record<Locale, CategoryLocale>>;

export interface LiveSession {
  id: string;
  stream_url?: string;
  status: LiveSessionStatus;
  version: number;
  started_at?: string;
  ended_at?: string;
  created_at: string;
  updated_at: string;
  translations: LiveSessionLocale[];
  categories?: LocalizedCategory[];
}

export interface SessionEndedPayload {
  id: string;
}

export function pickLiveSessionLocale(
  session: LiveSession,
  locale: Locale | string
): LiveSessionLocale | undefined {
  if (!session.translations || session.translations.length === 0) {
    return undefined;
  }
  return (
    session.translations.find((t) => t.locale === locale) ??
    session.translations[0]
  );
}

export function pickLiveSessionCategories(
  session: LiveSession,
  locale: Locale | string
): string[] {
  if (!session.categories || session.categories.length === 0) {
    return [];
  }
  return session.categories
    .map(
      (cat) =>
        cat[locale as Locale]?.name ??
        cat.am?.name ??
        cat.en?.name ??
        cat.om?.name ??
        cat.sw?.name
    )
    .filter((name): name is string => Boolean(name));
}
