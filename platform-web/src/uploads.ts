// Files a person gives an app at its screen (upload in the SDK): chosen in a
// window of Leafen's over it, from their device or their drive, or handed over
// by the screen, which had one dropped on it or took it with the camera. This
// page sends them to the app's own place (internal/platform/file_sends.go); the
// app hears of those that came, each with a pass, and an action of the person's
// puts each where it belongs within a day.
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn, signRequest } from "@leafen/shared-web/signedInRequests";
import type { AppFile, Asker, Told } from "./appFiles";
import { pressedInApp, saidYes } from "./appPress";
import { type AppWindow, openWindow, windowBusy } from "./appWindow";
import { chooseFiles } from "./driveWindow";
import { element, ownWords } from "./parts";
import { mostAsked } from "./pickPeople";
import { refusal } from "./refusals";
import { sendPieces } from "./sends";
import { withNames, wordsIn } from "./words";

/** One that wasn't sent, with why. */
class Refusal extends Error {
  constructor(readonly code: unknown, readonly said?: unknown) {
    super(String(code));
  }
}

/** Asks one of the app's routes for files of the person's. */
async function asks(by: Asker, body: object): Promise<{ file?: AppFile; upload?: string }> {
  const response = await fetchSignedIn(`/a/${by.slug}/_/uploads`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }, by.session);
  // A server from before has no such route.
  if (response.status === 405) throw new Refusal("not_here");
  const answer = (await response.json()) as { file?: AppFile; upload?: string; error?: unknown; message?: unknown };
  if (!response.ok) throw new Refusal(answer.error, answer.message);
  return answer;
}

/** Sends one file of the person's device to the app. */
async function send(by: Asker, blob: Blob, name: string, signal: AbortSignal, progress: (sent: number) => void): Promise<AppFile> {
  const { upload } = await asks(by, { name, type: blob.type, size: blob.size });
  const address = `/a/${by.slug}/_/uploads/${encodeURIComponent(upload ?? "")}`;
  // Let go of, or the page closed on it: nothing of it stays there.
  const drop = () => {
    const headers = new Headers();
    signRequest(headers, by.session);
    void fetch(serverPath(address), { method: "DELETE", headers, keepalive: true }).catch(() => undefined);
  };
  window.addEventListener("pagehide", drop);
  try {
    const { status, body } = await sendPieces({ session: by.session, blob, address, signal, progress }, ({ body: has }) => (typeof has.received === "number" ? has.received : undefined));
    if (status >= 400 || !body.file) throw new Refusal(body.error, body.message);
    return body.file as AppFile;
  } catch (why) {
    drop();
    throw why;
  } finally {
    window.removeEventListener("pagehide", drop);
  }
}

/** Answers a screen's ask for files. */
export async function takeUploads(by: Asker, asked: { most?: unknown; blob?: unknown; name?: unknown }): Promise<Told> {
  const no = (why: unknown): Told => ({ ok: false, ...(why instanceof Refusal ? refusal(by.language, why.code, why.said) : refusal(by.language, "unreachable")) });
  if (asked.blob instanceof Blob) {
    const name = typeof asked.name === "string" && asked.name.trim() ? asked.name : wordsIn(by.language, "send").unnamed;
    try {
      return { ok: true, files: [await send(by, asked.blob, name, new AbortController().signal, () => undefined)] };
    } catch (why) {
      return no(why);
    }
  }
  if (!(await pressedInApp())) return no(new Refusal("not_pressed"));
  if (await windowBusy()) return { ok: true, files: null };
  return { ok: true, files: await chosen(by, mostAsked(asked.most)) };
}

/** The window: where the files come from, then how they go. Answers those that came, null where the person let it be. */
async function chosen(by: Asker, most: number): Promise<AppFile[] | null> {
  const text = wordsIn(by.language, "send");
  const back = by.roomFor?.();
  let given: File[] | null = null, drive = false, came: AppFile[] | null = null;
  const input = element("input");
  input.type = "file";
  input.multiple = most > 1;
  input.hidden = true;
  const cancel = element("button", text.cancel);
  cancel.type = "button";
  const heading = withNames(text.title, { app: by.name });
  const ways = (over: AppWindow) => {
    const way = (label: string, under: string, press: () => void) => {
      const button = element("button", undefined, "send-way");
      button.type = "button";
      button.append(element("span", label), element("span", under, "muted"));
      button.addEventListener("click", press);
      return button;
    };
    const said = element("p", "", "muted");
    said.setAttribute("role", "status");
    input.addEventListener("change", () => {
      const files = [...(input.files ?? [])];
      input.value = "";
      if (files.length > most) {
        said.textContent = withNames(text.most, { count: String(most) });
        return;
      }
      if (!files.length) return;
      given = files;
      void go(over, files);
    });
    return [way(text.device, text.deviceUnder, () => input.click()), way(text.fromDrive, text.driveUnder, () => { drive = true; over.close(true); }), said, input];
  };
  const stop = new AbortController();
  const lines = element("ul", undefined, "send-list");
  const go = async (over: AppWindow, files: File[]) => {
    const rows = files.map((file) => {
      const row = element("li"), bar = element("progress");
      bar.max = Math.max(1, file.size);
      bar.value = 0;
      bar.setAttribute("aria-label", file.name);
      row.append(ownWords(element("span", file.name)), bar);
      return { file, row, bar, sent: undefined as AppFile | undefined };
    });
    const said = element("p", text.sending, "muted");
    said.setAttribute("role", "status");
    const again = element("button", wordsIn(by.language, "main").again, "first");
    again.type = "button";
    again.hidden = true;
    const work = async () => {
      again.hidden = true;
      said.textContent = text.sending;
      try {
        for (const each of rows) {
          each.sent ??= await send(by, each.file, each.file.name, stop.signal, (sent) => { each.bar.value = sent; });
          each.bar.value = each.bar.max;
        }
      } catch (why) {
        if (stop.signal.aborted) return;
        said.textContent = why instanceof Refusal ? refusal(by.language, why.code, why.said).message : wordsIn(by.language, "main").unreachable;
        again.hidden = false;
        again.focus();
        return;
      }
      came = rows.map(({ sent }) => sent as AppFile);
      over.close(true);
    };
    again.addEventListener("click", () => void work());
    lines.replaceChildren(...rows.map(({ row }) => row));
    const acts = element("div", undefined, "acts");
    acts.append(again, cancel);
    over.card.replaceChildren(element("h2", heading), lines, said, acts);
    cancel.focus();
    await work();
  };
  await openWindow({ asked: true, language: by.language, label: heading, name: { send: "files" }, first: () => cancel, draw: (over) => {
    cancel.addEventListener("click", () => over.close());
    over.card.addEventListener("close", () => { if (!came && !drive) stop.abort(); });
    const acts = element("div", undefined, "acts");
    acts.append(cancel);
    over.card.append(element("h2", heading), ...(most > 1 ? [element("p", withNames(text.upTo, { count: String(most) }), "muted")] : []), ...ways(over), acts);
  } });
  if (drive && !given) came = await fromDrive(by, most);
  if (came) saidYes();
  back?.();
  return came;
}

/** Files of the person's drive, chosen in its window and copied for the app. */
async function fromDrive(by: Asker, most: number): Promise<AppFile[] | null> {
  const picked = await chooseFiles(by, most);
  if (!picked?.length) return null;
  const text = wordsIn(by.language, "send");
  const came: AppFile[] = [], kept: string[] = [];
  let why: unknown;
  for (const { id, name } of picked) {
    try {
      const { file } = await asks(by, { from: id });
      if (file) came.push(file);
    } catch (error) {
      kept.push(name);
      why ??= error;
    }
  }
  // What didn't go is said, as the app hears only of what did.
  if (kept.length > 0) {
    const close = element("button", text.close, "first");
    close.type = "button";
    await openWindow({ asked: false, language: by.language, label: text.notSent, first: () => close, draw: (over) => {
      close.addEventListener("click", () => over.close(true));
      const list = element("ul", undefined, "send-list");
      list.append(...kept.map((name) => { const row = element("li"); row.append(ownWords(element("span", name))); return row; }));
      const acts = element("div", undefined, "acts");
      acts.append(close);
      over.card.append(element("h2", text.notSent), list, element("p", why instanceof Refusal ? refusal(by.language, why.code, why.said).message : wordsIn(by.language, "main").unreachable), acts);
    } });
  }
  return came.length > 0 ? came : null;
}
