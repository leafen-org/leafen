// Whoever an app was given to manage does it here, in a window of Leafen's
// over the app's page (shared-web appManage.ts): who may use it, its secrets,
// what it keeps, and who manages it with them. What it reaches outside is the
// server's administrators' to change, and is only shown. Each thing is asked
// of the server as it is done, which says whose it is to do
// (internal/platform/managers.go); the app's own screen hears of none of it.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { listed } from "@leafen/shared-web/sentenceGap";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { openWindow } from "./appWindow";
import { audienceSection } from "./manageAudience";
import { exportSection, readExported } from "./manageExport";
import { guestsSection } from "./manageGuests";
import { managersSection } from "./managePeople";
import { secretsSection } from "./manageSecrets";
import { managedLog } from "./manageLog";
import { element, ownWords, refusalOf, Refused, unsaid } from "./parts";
import { refusalIn, withNames, wordsIn } from "./words";

export type Person = { userId: string; name: string; email: string };
export type Group = { id: string; name: string };
export type Managed = {
  id: string; slug: string; name: string; version: string;
  managers: { handed: boolean; people?: (Person & { off?: boolean })[]; nobody?: boolean; at?: string };
  /** Whether the person is one of those it was passed on to, and whether they administer the server. */
  you: boolean; administrator: boolean;
  who: { of: "everyone" | "guests" | "some"; people?: Person[]; nobody?: boolean };
  groups: Group[];
  storage: { dataBytes: number; filesKept?: boolean; filesBytes?: number; trashBytes?: number };
  /** Whom it lets in with no account, null for an app that asks for none; `files` are megabytes, of one and of all theirs. */
  guests?: { on: boolean; address: boolean; acts: { name: string; address?: boolean }[]; files?: { each: number; all: number } | null } | null;
  /** The addresses the administrator gives it: one each, or a list of them. */
  settings: { key: string; name: string; value: string; lines?: { number: number; name: string; address: string }[] }[];
  secrets: { name: string; to: string[]; set: boolean; unread?: boolean; spare?: boolean }[];
  accounts: { key: string; name: string; help?: string; fields: { key: string; name: string; secret?: boolean }[]; given: boolean; unread?: boolean }[];
};

export type Words = ReturnType<typeof wordsIn<"manage">>;

/** What a part of the window works with. */
export type Managing = {
  app: Managed;
  session: Session;
  language: string;
  text: Words;
  /** Sends a change, a refusal thrown. */
  send: (route: string, body: object) => Promise<unknown>;
  /** Runs a press's work: its buttons wait, and what went wrong is said beside them. */
  run: (buttons: HTMLButtonElement[], problem: HTMLElement, work: () => Promise<void>) => void;
  /**
   * Reads the app anew and draws the window again, the keyboard kept on what is marked data-at so. A part someone is in
   * the middle of (data-unsaved in it), a token half typed while another was saved say, stays as it stands.
   */
  again: (at?: string) => Promise<void>;
  close: () => void;
};

/** A button of the window's. */
export function press(label: string, className?: string): HTMLButtonElement {
  const button = element("button", label, className);
  button.type = "button";
  return button;
}

/** Where a part says what went wrong. */
export function problemLine(): HTMLElement {
  const line = element("p", "", "problem");
  line.setAttribute("role", "alert");
  return line;
}

/**
 * Holds buttons while what a press on one of them began is under way; what it
 * answers lets them go, and gives the keyboard back to the one that was
 * pressed: a browser takes it from a button that can't be pressed.
 */
export function heldBack(buttons: HTMLButtonElement[]): () => void {
  const were = buttons.map((button) => button.disabled), pressed = buttons.find((button) => button === document.activeElement);
  for (const button of buttons) button.disabled = true;
  return () => {
    buttons.forEach((button, at) => { button.disabled = were[at] ?? false; });
    if (pressed?.isConnected && !document.querySelector(":focus")) pressed.focus({ preventScroll: true });
  };
}

/** The window's name and its way out, which stay in sight as its parts scroll under them. */
function head(title: string, done: HTMLButtonElement): HTMLElement {
  const line = element("div", undefined, "manage-head");
  line.append(element("h2", title), done);
  return line;
}

/** What marks the part of the window someone is in the middle of. */
const unsaved = "[data-unsaved]";
/** Puts the parts as read anew where they stand, but for what someone is in the middle of; a secret by itself, beside another being typed. */
function renew(card: HTMLElement, drawn: HTMLElement[]) {
  const anew = element("div");
  anew.append(...drawn);
  for (const each of anew.querySelectorAll<HTMLElement>("[data-manage]")) {
    const stands = card.querySelector(`[data-manage="${CSS.escape(each.dataset.manage ?? "")}"]`);
    if (stands && stands !== each && !stands.querySelector(unsaved)) stands.replaceWith(each);
  }
}

/** A part of the window under its name. */
export function part(name: string, title: string, ...inside: (Node | string)[]): HTMLElement {
  const section = element("section", undefined, "manage-part");
  section.dataset.manage = name;
  section.append(element("h3", title), ...inside);
  return section;
}

async function read(slug: string, session: Session): Promise<Managed> {
  const response = await fetchSignedIn(`/a/_platform/api/managed/app?${new URLSearchParams({ app: `app:${slug}` })}`, {}, session);
  if (!response.ok) throw await refusalOf(response);
  return (await response.json()) as Managed;
}

/** What a size reads as: the same number and unit as Server admin says of it (web/src files.ts, formatFileSize). */
export function sizeOf(bytes: number, language: string): string {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let size = bytes, at = 0;
  while (size >= 1024 && at < units.length - 1) { size /= 1024; at += 1; }
  // Isolated, so that a right-to-left sentence keeps the unit after the number.
  return `\u2066${new Intl.NumberFormat(language, { maximumFractionDigits: 1, useGrouping: false }).format(size)} ${units[at]}\u2069`;
}

function storageSection({ app, language, text }: Managing): HTMLElement {
  const { storage } = app;
  const lines = [withNames(text.data, { size: sizeOf(storage.dataBytes, language) })];
  if (storage.filesKept && storage.filesBytes !== undefined) {
    lines.push(withNames(text.files, { size: sizeOf(storage.filesBytes, language), trash: sizeOf(storage.trashBytes ?? 0, language) }));
  }
  if (!storage.filesKept) return part("storage", text.storage, element("p", lines.join(" · ")));
  // Its files, and its trash, are looked at in the drive, among the apps' files, where no one else has them all.
  const open = element("a", text.filesOpen);
  open.href = serverPath("/drive/apps");
  open.target = "_blank";
  open.rel = "noopener";
  return part("storage", text.storage, element("p", lines.join(" · ")), open);
}

function addressesSection({ app, text }: Managing): HTMLElement[] {
  if (!app.settings.length) return [];
  const list = element("ul", undefined, "manage-list");
  for (const setting of app.settings) {
    const row = element("li"), lines = (setting.lines ?? []).map((line) => withNames(text.addressListed, { name: line.name, address: line.address }));
    const values = lines.length ? lines : [setting.value].filter(Boolean);
    row.append(ownWords(element("strong", setting.name)), ...(values.length ? values.map((value) => ownWords(element("span", value))) : [element("span", text.addressNone, "muted")]));
    list.append(row);
  }
  return [part("addresses", text.addresses, list, element("p", text.addressesWhose, "muted"))];
}

/** Opens the window of an app's management over its page; false where it isn't the person's to manage. */
export async function showManage(app: { slug: string; name: string }, session: Session, language: string): Promise<boolean> {
  const text = wordsIn(language, "manage");
  let held: Managed;
  try {
    held = await read(app.slug, session);
  } catch (error) {
    if (!(error instanceof Refused)) throw error;
    return showEnded(app, session, language);
  }
  const title = withNames(text.title, { app: held.name });
  let done: HTMLButtonElement | null = null;
  return openWindow({ asked: false, language, label: title, name: { manage: app.slug }, first: () => done, draw: (over) => {
    const problemOf = (error: unknown) => (error instanceof Refused ? refusalIn(text, error.code) ?? unsaid(error.code, text.failed) : text.unreachable);
    const parts = (): HTMLElement[] => {
      const managing: Managing = {
        app: held, session, language, text,
        send: async (route, body) => {
          const response = await fetchSignedIn(`/a/_platform/api/${route}`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: held.id, ...body }) }, session);
          if (!response.ok) throw await refusalOf(response);
          return response.json();
        },
        run: (buttons, problem, work) => {
          problem.textContent = "";
          const letGo = heldBack(buttons);
          void work().catch((error: unknown) => { problem.textContent = problemOf(error); }).finally(letGo);
        },
        again: async (at) => {
          held = await read(app.slug, session);
          const top = over.card.scrollTop;
          if (over.card.querySelector(unsaved)) renew(over.card, parts());
          else draw();
          // The keys stay where something is typed.
          if (document.activeElement?.closest(unsaved)) return;
          over.shown();
          if (at) over.card.querySelector<HTMLElement>(`[data-at="${CSS.escape(at)}"]`)?.focus({ preventScroll: true });
          over.card.scrollTop = top;
        },
        close: () => over.close(true),
      };
      const admin = press(text.inServerAdmin);
      admin.addEventListener("click", () => window.location.assign(serverPath(`/server/apps?part=installed&app=${encodeURIComponent(held.slug)}`)));
      return [audienceSection(managing), ...guestsSection(managing), ...secretsSection(managing), ...addressesSection(managing),
        storageSection(managing), exportSection({ app: held.id, session, language, text }), managersSection(managing), managedLog(managing), ...(held.administrator ? [admin] : [])];
    };
    const draw = () => {
      done = press(text.close);
      done.addEventListener("click", () => over.close(true));
      over.card.classList.add("manage-window");
      over.card.replaceChildren(head(title, done), ...parts());
    };
    draw();
  } });
}

/**
 * Someone who managed the app before has its history as far as that ended,
 * which what they were told of it opens; one who manages an app that was
 * removed has what it kept, to export it, too. One who never did has no window.
 */
async function showEnded(app: { slug: string; name: string }, session: Session, language: string): Promise<boolean> {
  const text = wordsIn(language, "manage"), id = `app:${app.slug}`;
  const [log, kept] = await Promise.all([fetchSignedIn(`/a/_platform/api/managed/log?${new URLSearchParams({ app: id })}`, {}, session),
    readExported(id, session).catch(() => undefined)]);
  if (!log.ok && !kept?.takeout) return false;
  const removed = kept?.removed === true, title = withNames(text.title, { app: kept?.name || app.name }), done = press(text.close);
  return openWindow({ asked: false, language, label: title, name: { manage: app.slug }, first: () => done, draw: (over) => {
    done.addEventListener("click", () => over.close(true));
    over.card.classList.add("manage-window");
    const history = managedLog({ app: { id, managers: { handed: true, at: "ended" } }, language, session, text }, true);
    over.card.append(head(title, done), element("p", removed ? kept.gone ? text.removedGone : text.removed : text.ended));
    if (removed) over.card.append(exportSection({ app: id, session, language, text }));
    if (log.ok) over.card.append(history);
  } });
}

/** People by the names they go by, in a line. */
export const named = (people: readonly Person[], language: string): string => listed(people.map((person) => person.name || person.email), language);
