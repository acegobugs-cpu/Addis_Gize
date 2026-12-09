import { Story } from "./article";
import { isValidLocale, Locale, SUPPORTED_LOCALES } from "./locale";

export interface Translation {
  id?: string;
  locale: Locale;
  name: string;
  slug: string;
}

export type Cat = {
  id: string;
} & Partial<Record<Locale, Translation>>;

export interface CategoryLocale {
  id?: string;
  locale: Locale;
  name: string;
  slug: string;
  catID?: string;
}

export type Category = Cat;

export type CategoryArticle = CategoryLocale & {
  articles: Story[];
};