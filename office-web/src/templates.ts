// The templates a new file starts from, made by scripts/templates/make.mjs:
// each kind's, in the words of the language the screens speak where there
// are files in it, else in English.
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
  return listed[kind].map(({ id, category, name }) => ({ id, category: category as Category, name: name[spoken], file: at(id, endings[kind]), picture: at(id, "webp") }));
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
