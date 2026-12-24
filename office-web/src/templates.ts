// The templates a new file starts from, made by scripts/templates/make.mjs:
// each kind's, named in the language the screens speak, its file in Korean or
// in English.
import { t, type MessageKey } from "./i18n";
import listed from "./templates/index.json";
import type { HomeKind } from "./kinds";

export type Category = "work" | "personal" | "letters" | "resume" | "education";
export type Template = { id: string; category: Category; name: string; file: string; picture: string };

const files = import.meta.glob<string>("./templates/*/*/*.{docx,xlsx,pptx,hwpx,webp}", { query: "?url&no-inline", import: "default", eager: true });
const endings: Record<HomeKind, string> = { document: "docx", spreadsheets: "xlsx", presentation: "pptx", hwp: "hwpx" };

/** A kind's templates, in the gallery's order. */
export function templatesOf(kind: HomeKind, language: string): Template[] {
  const spoken = language.toLowerCase().startsWith("ko") ? "ko" : "en";
  const at = (id: string, ending: string) => files[`./templates/${spoken}/${kind}/${id}.${ending}`];
  const name = (id: string) => t(`template.${kind}.${id.replace(/-(\w)/gu, (_, letter: string) => letter.toUpperCase())}` as MessageKey);
  return listed[kind].map(({ id, category }) => ({ id, category: category as Category, name: name(id), file: at(id, endings[kind]), picture: at(id, "webp") }));
}

const usedKey = (kind: HomeKind) => `leafen:office:templates:${kind}`;

/** The ones beside the blank file: those this browser started from last, then the first of the others. */
export function recentFirst(kind: HomeKind, all: Template[]): Template[] {
  const used = JSON.parse(window.localStorage.getItem(usedKey(kind)) ?? "[]") as string[];
  return [...used.flatMap((id) => all.find((one) => one.id === id) ?? []), ...all.filter(({ id }) => !used.includes(id))];
}

export function startedFrom(kind: HomeKind, id: string): void {
  const used = JSON.parse(window.localStorage.getItem(usedKey(kind)) ?? "[]") as string[];
  window.localStorage.setItem(usedKey(kind), JSON.stringify([id, ...used.filter((one) => one !== id)].slice(0, 6)));
}
