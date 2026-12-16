import { Cat } from "./category";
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
  categories?: Cat[];
}

export interface StartLiveSessionLocalePayload {
  locale: Locale;
  title: string;
  slug: string;
  summary?: string;
}

export interface StartLiveSessionPayload {
  stream_url?: string;
  category_ids?: string[];
  translations: StartLiveSessionLocalePayload[];
}

export interface AddLiveSessionLocalePayload {
  live_session_id: string;
  locale: Locale;
  title: string;
  slug: string;
  summary?: string;
}

export interface LiveSessionTranslationPatch {
  id?: string;
  locale?: Locale;
  title?: string;
  slug?: string;
  summary?: string;
}

export interface LiveSessionPatch {
  stream_url?: string;
  category_ids?: string[];
  translation?: LiveSessionTranslationPatch;
}
