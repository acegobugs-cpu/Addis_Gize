export type LiveSessionStatus = "draft" | "scheduled" | "live" | "ended";

export interface LiveSession {
  id: string;
  slug: string;
  title: string;
  summary?: string;
  category?: string;
  stream_url?: string;
  status: LiveSessionStatus;
  version: number;
  started_at?: string;
  ended_at?: string;
  created_at: string;
  updated_at: string;
}

export interface StartLiveSessionPayload {
  slug: string;
  title: string;
  summary?: string;
  category?: string;
  stream_url?: string;
}
