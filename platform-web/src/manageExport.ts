// All an app keeps in one bundle, for whoever manages it, in the window of its
// management (manage.ts): the same bundle the server's administrators export in
// Server admin › Apps (web PlatformAppExportDialog.tsx), made behind this
// window by the server (internal/platform/takeout.go). It is downloaded at an
// address given to the person alone, which asks no login of its own.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { isPackagedClient } from "@leafen/shared-web/packagedOrigins";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { heldBack, part, press, problemLine, sizeOf, type Words } from "./manage";
import { element, refusalOf, Refused, unsaid } from "./parts";
import { refusalIn, withNames } from "./words";

type Bundle = {
  state: "making" | "ready" | "failed"; why?: string; waits?: boolean; percent: number; moment?: string; ends?: string;
  tables: number; people: number; files: number; rooms?: number;
  /** How many files a data protection rule kept out, how much couldn't be read, and whether the drive was off. */
  kept?: number; missed?: number; filesOff?: boolean;
  /** taken: downloaded whole. */
  parts: { bytes: number; taken?: boolean }[];
};

/** How the person's bundle of an app stands, with the app's name and whether it was removed, its data kept, or gone since, the bundle all there is. */
export type Exported = { takeout: Bundle | null; name: string; removed: boolean; gone?: boolean; needs?: number; room?: number; filesOff?: boolean };

const route = "/a/_platform/api/admin/takeout";
/** How often one being made is looked at, and one of which a part is on its way to the person's disk. */
const lookEvery = 1_000;

/** Reads how it stands; a refusal is thrown where the app's data isn't the person's to export. */
export async function readExported(app: string, session: Session): Promise<Exported> {
  const response = await fetchSignedIn(`${route}?${new URLSearchParams({ app })}`, {}, session);
  if (!response.ok) throw await refusalOf(response);
  return (await response.json()) as Exported;
}

/** Has the browser save a part: from the app's own window, which would hold gigabytes itself, the device's browser. */
function download(url: string, beside: HTMLElement): void {
  const address = new URL(serverPath(url), window.location.href).href;
  if (isPackagedClient()) {
    window.open(address, "_blank", "noopener,noreferrer");
    return;
  }
  const link = element("a");
  link.href = address;
  link.download = "";
  beside.append(link);
  link.click();
  link.remove();
}

export function exportSection({ app, session, language, text }: { app: string; session: Session; language: string; text: Words }): HTMLElement {
  const said = element("p"), inside = element("div", undefined, "manage-export"), problem = problemLine();
  said.setAttribute("role", "status");
  const section = part("export", text.export, said, inside, problem);
  const when = new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" });
  const count = (number: number) => new Intl.NumberFormat(language).format(number);
  const failed = (error: unknown) => {
    problem.textContent = error instanceof Refused ? refusalIn(text, error.code) ?? unsaid(error.code, text.failed) : text.unreachable;
  };
  const muted = (line: string) => element("p", line, "muted");

  const send = async (to: "" | "/part" | "/drop", more: object = {}): Promise<unknown> => {
    const response = await fetchSignedIn(route + to, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app, ...more }) }, session);
    if (!response.ok) throw await refusalOf(response);
    return response.json();
  };
  /** A button that does something of the bundle, and then shows how it stands. */
  const act = (label: string, work: () => Promise<unknown>, first = false) => {
    const button = press(label, first ? "first" : undefined);
    button.addEventListener("click", () => {
      problem.textContent = "";
      // What takes this button's place has the keyboard, if this had it.
      const here = button === document.activeElement, letGo = heldBack([...inside.querySelectorAll("button")]);
      void work().then(() => look(here)).catch((error: unknown) => {
        failed(error);
        letGo();
      });
    });
    return button;
  };
  const acts = (...buttons: HTMLButtonElement[]) => {
    const line = element("div", undefined, "manage-acts");
    line.append(...buttons);
    return line;
  };
  const begin = (label: string) => act(label, () => send(""), true);

  // The parts whose download began here: once whole, the server says so, and when the bundle goes then.
  const begun = new Set<number>();
  const parts = (bundle: Bundle) => bundle.parts.map(({ bytes, taken }, at) => {
    const size = sizeOf(bytes, language);
    const button = press(bundle.parts.length === 1 ? withNames(taken ? text.exportDownloadAgain : text.exportDownload, { size })
      : withNames(taken ? text.exportDownloadPartAgain : text.exportDownloadPart, { part: count(at + 1), of: count(bundle.parts.length), size }), taken ? undefined : "first");
    button.addEventListener("click", () => {
      problem.textContent = "";
      const letGo = heldBack([button]);
      void send("/part", { part: at + 1 }).then((given) => {
        download((given as { url: string }).url, section);
        begun.add(at);
        lookSoon();
      }).catch(failed).finally(letGo);
    });
    return button;
  });

  const shown = ({ takeout: bundle, gone, needs = 0, room, filesOff }: Exported): [string, HTMLElement[]] => {
    if (bundle?.state === "making") {
      const bar = element("progress");
      bar.max = 100;
      bar.value = bundle.percent;
      bar.setAttribute("aria-label", text.exportProgress);
      return [bundle.waits ? text.exportWaits : text.exportMaking, [bar, acts(act(text.exportStop, () => send("/drop")))]];
    }
    if (bundle?.state === "ready") {
      const holds = withNames(text.exportHolds, { tables: count(bundle.tables), people: count(bundle.people), files: count(bundle.files) });
      return [withNames(text.exportReady, { date: when.format(new Date(bundle.moment ?? "")) }), [
        element("p", bundle.rooms ? `${holds} · ${withNames(text.exportRooms, { count: count(bundle.rooms) })}` : holds),
        ...(bundle.filesOff ? [muted(text.exportFilesOff)] : []),
        ...(bundle.kept ? [muted(withNames(text.exportKept, { count: count(bundle.kept) }))] : []),
        ...(bundle.missed ? [muted(withNames(text.exportMissed, { count: count(bundle.missed) }))] : []),
        acts(...parts(bundle)),
        ...(bundle.parts.length > 1 ? [muted(text.exportTogether)] : []),
        ...(gone ? [muted(text.exportGone)] : []),
        muted([...(bundle.parts.every((each) => each.taken) ? [text.exportTaken] : []), withNames(text.exportEnds, { date: when.format(new Date(bundle.ends ?? "")) })].join(" ")),
        acts(act(text.exportDrop, () => send("/drop")), ...(gone ? [] : [act(text.exportAgain, () => send(""))])),
      ]];
    }
    if (gone) return [text.exportGoneAll, []];
    const short = room !== undefined && needs > room, start = begin(bundle ? text.exportAgain : text.exportBegin);
    start.disabled = short;
    return [bundle ? bundle.why === "disk_low" ? text.exportFailedDisk : text.exportFailed : text.exportLead, [
      ...(bundle ? [] : [muted(text.exportYours)]),
      ...(filesOff ? [muted(text.exportFilesOff)] : []),
      ...(short ? [element("p", withNames(text.exportShort, { needs: sizeOf(needs, language), room: sizeOf(Math.max(0, room), language) }), "problem")] : []),
      acts(start),
    ]];
  };

  let drawn = "", next = 0;
  const lookSoon = () => {
    window.clearTimeout(next);
    next = window.setTimeout(() => { if (section.isConnected) void look().catch(failed); }, lookEvery);
  };
  const look = async (pressed = false): Promise<void> => {
    const read = await readExported(app, session), { takeout: bundle } = read, making = bundle?.state === "making";
    const bar = making ? inside.querySelector("progress") : null, [line, rest] = shown(read), now = JSON.stringify([bundle, read.gone]);
    // Said once each, not at every look.
    if (said.textContent !== line) said.textContent = line;
    if (bar && bundle) bar.value = bundle.percent;
    else if (making || now !== drawn) {
      const held = pressed && !document.querySelector(":focus") || inside.contains(document.activeElement);
      inside.replaceChildren(...rest);
      if (held) inside.querySelector<HTMLButtonElement>("button:not(:disabled)")?.focus();
    }
    drawn = now;
    if (bundle?.state !== "ready") begun.clear();
    if (making || bundle?.parts.some(({ taken }, at) => !taken && begun.has(at))) lookSoon();
  };
  said.textContent = text.reading;
  void look().catch((error: unknown) => {
    said.textContent = "";
    failed(error);
  });
  return section;
}
