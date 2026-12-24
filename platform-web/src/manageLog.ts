// What was done of the app's management, in its window (manage.ts): the same
// lines the server's administrators read in Server admin
// (web PlatformAppManagedLog.tsx), read once they are asked for.
import { listed } from "@leafen/shared-web/sentenceGap";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { part, press, type Managed, type Managing } from "./manage";
import { element, ownWords, refusalOf } from "./parts";
import { withNames } from "./words";

type Line = {
  id: number; at: string; did: string; by?: string; people?: string[]; version?: string; app?: string; dropped?: boolean;
  managers?: "stayed" | "backup" | "unknown";
};

/** The log under its button, or with shown read at once. */
export function managedLog({ app, language, session, text }: Pick<Managing, "language" | "session" | "text"> & { app: Pick<Managed, "id" | "managers"> }, shown = false): HTMLElement {
  if (!app.managers.at) return element("span");
  const when = new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" });
  const said = (line: Line): string => {
    const did = line.did === "address" && line.dropped ? "addressDropped" : line.managers ? { stayed: "restoredStayed", backup: "restoredBackup", unknown: "restoredUnknown" }[line.managers] : line.did;
    const words = (text as Record<string, string>)[`log.${did}`] ?? "";
    return withNames(words, { people: listed(line.people ?? [], language), version: line.version ?? "", app: line.app ?? "" });
  };
  const list = element("ul", undefined, "manage-log"), note = element("p", "", "muted");
  note.setAttribute("role", "status");
  const more = press(text.logMore), open = press(text.logOpen);
  more.hidden = true;
  let before = 0;
  const read = async () => {
    open.hidden = true;
    note.textContent = text.reading;
    try {
      const response = await fetchSignedIn(`/a/_platform/api/managed/log?${new URLSearchParams({ app: app.id, ...(before ? { before: String(before) } : {}) })}`, {}, session);
      if (!response.ok) throw await refusalOf(response);
      const { lines, next } = (await response.json()) as { lines: Line[]; next?: number };
      list.append(...lines.map((line) => {
        const row = element("li"), under = element("span", undefined, "muted");
        under.append(ownWords(element("span", line.by || text["log.server"])), ` · ${when.format(new Date(line.at))}`);
        row.append(element("span", said(line)), under);
        return row;
      }));
      before = next ?? 0;
      more.hidden = !next;
      note.textContent = "";
    } catch {
      note.textContent = text.failed;
      open.hidden = list.childElementCount > 0;
    }
  };
  open.addEventListener("click", () => void read());
  more.addEventListener("click", () => void read());
  if (shown) void read();
  return part("log", text.log, open, list, more, note);
}
