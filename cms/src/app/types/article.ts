import { Cat, CategoryLocale } from "./category";
import { Locale } from "./locale";
import { Media } from "./media";

export interface Article {
  id: string;
  tag: string;
  media?: Media;
  category_ids: string[];
  categories: Cat[];
  translations: ArticleTranslation[];
  created_at: string;
  updated_at: string;
}

export interface ArticleTranslation {
  id: string;
  article_id?: string;
  locale: Locale;
  title: string;
  slug: string;
  description?: string;
  content?: any; // JSON content from Tiptap editor
  editor_id: number;
  published_at?: string;
  updated_at?: string;
}

export interface Story {
  id: string;
  article_id?: string;
  tag: string;
  media?: Media;
  category_ids: string[];
  categories: CategoryLocale[];
  locale: string;
  title: string;
  slug: string;
  description?: string;
  content?: any; // JSON content from Tiptap editor
  editor_id: number;
  published_at?: string;
  updated_at?: string;
}

export interface ArticleUpdate {
  id: string;
  tag: string;
  media?: Media;
  category_ids: string[];
  categories?: Cat[];
  translation: Partial<ArticleTranslation>;
  updated_at: string;
}

export interface ArticleCreate {
  tag: string;
  category_ids: string[];
  media?: Media;
  translation: Partial<ArticleTranslationCreate>;
}

export interface ArticleTranslationCreate {
  locale: string;
  title: string;
  slug: string;
  description: string;
  content?: any; // JSON content from Tiptap editor
  // published_at?: string;
  // updated_at?: string;
}