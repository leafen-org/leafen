import { api } from "@/api";
import { i18next } from "@/i18n";
import { anyDatabaseHeld } from "@/lib/heldDatabases";
import { joinSentences, listed, quoted } from "@/lib/sentenceGap";
import type { Session } from "@/types";
import { confirmAction } from "../ConfirmActionDialog";

/**
 * A database going to the trash, as its question speaks of it: its own
 * sources in all and those still out of the trash, which go with it; its
 * name, where the asker knows it; and the page each source is read on, for
 * its items to be counted.
 */
export type DatabaseGoing = { all: number; live: readonly string[]; name?: string; pageId?: string };

/** How long the question waits for how many of the items the person sees; past it, it leaves that out. */
const COUNT_WAIT_MS = 400;
/** The names it spells out of several databases. */
const NAMES_SHOWN = 3;

/** How many items the databases' sources hold that the person sees; null where that isn't known in time. */
async function itemsGoing(session: Session | null, going: readonly DatabaseGoing[]) {
  if (!session || going.some(({ pageId }) => !pageId)) return null;
  const stop = new AbortController();
  const timer = setTimeout(() => stop.abort(), COUNT_WAIT_MS);
  const late = new Promise<null>((resolve) => stop.signal.addEventListener("abort", () => resolve(null), { once: true }));
  const counted = Promise.all(going.flatMap(({ live, pageId }) => live.map((id) => api.databaseItemCount(session, pageId!, id, stop.signal))))
    .then((counts) => counts.reduce<number | null>((sum, count) => sum === null || count === null ? null : sum + count, 0), () => null);
  try {
    return await Promise.race([counted, late]);
  } finally {
    clearTimeout(timer);
  }
}

/**
 * Moving databases to the trash asks first, from an inline database's block
 * menu, a full-page database's line, its page's "⋯" and the library: which
 * database, by its name, that every item in it goes too and how many of them
 * the person sees — not how many go: items closed to them go as well, and one
 * with nothing but those said it held none — of one of several sources, how
 * many of its sources go too: those still out of the trash, "1" where one of two is in it
 * already with its tabs (one sent there from 데이터 소스 관리 leaves a database
 * of one). Several databases at once say so together, by name, and `beside`
 * is how many other pages chosen with them go. Those with none left go at once,
 * and with one among them a stuck move holds nothing is asked: the server
 * refuses it and says why.
 */
export async function askDatabasesTrash(session: Session | null, databases: readonly DatabaseGoing[], beside = 0) {
  const going = databases.filter(({ live }) => live.length > 0);
  if (!going.length) return true;
  if (session && going.some(({ live, pageId }) => pageId && anyDatabaseHeld(session, pageId, live))) return true;
  const sources = going.reduce((sum, { live }) => sum + live.length, 0);
  const manySources = going.some(({ all }) => all > 1);
  const names = going.flatMap(({ name }) => name ? [quoted(name)] : []);
  const t = i18next.t;
  const count = await itemsGoing(session, going);
  const items = manySources ? t("rowMenu:trashDatabase.detailSources", { count: sources }) : t("rowMenu:trashDatabase.detail");
  const more = names.length - NAMES_SHOWN;
  const which = more > 0 ? t("rowMenu:trashDatabase.namesMore", { names: listed(names.slice(0, NAMES_SHOWN)), count: more }) : listed(names);
  return confirmAction({
    message: names.length === going.length ? t("rowMenu:trashDatabase.titleNamed", { names: which, count: going.length }) : t("rowMenu:trashDatabase.title"),
    detail: joinSentences([items, count ? t("rowMenu:trashDatabase.itemsSeen", { count }) : null, beside > 0 && t("rowMenu:trashDatabase.beside", { count: beside })]),
    confirmLabel: t("rowMenu:actions.moveToTrash"), danger: "filled",
  });
}
