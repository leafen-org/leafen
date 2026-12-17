// What an outside editor's page and the page around it tell each other:
// the messages WOPI's editors and their hosts post to one another's windows,
// as Microsoft published them and Collabora Online has them. The editor says
// what has been saved and what the file is called, asks for a new token
// before the file's runs out, and leaves saving under another name to here.
import type { SaveState } from "./saves";

export type Told = {
  /** The editor's page is there and speaks. */
  there: () => void;
  saved: (state: SaveState) => void;
  named: (name: string) => void;
  /** It needs another token: the one it has runs out, or the drive took it no more. */
  token: () => void;
  saveAs: (format: string) => void;
  /** It saved the file under another name and goes on with that one. */
  movedTo: (name: string) => void;
};

/** How long a save the editor is done with may take to reach the drive, before it is said not to have. */
const reaches = 30_000;

type Message = { MessageId?: string; Values?: Record<string, unknown> };

const read = (data: unknown): Message | null => {
  try {
    return (typeof data === "string" ? JSON.parse(data) : data) as Message | null;
  } catch {
    return null;
  }
};

export type Talk = {
  token: (token: string, until: number) => void;
  saveAs: (name: string) => void;
  /** Asks for a save of what is unsaved and waits for it: whether the drive has it all. */
  settle: () => Promise<boolean>;
  stop: () => void;
};

export function talk(page: () => Window | null, origin: string, told: Told): Talk {
  let state: SaveState = "saved";
  let late = 0;
  const waiting = new Set<(state: SaveState) => void>();
  const come = (next: SaveState) => {
    window.clearTimeout(late);
    // Its own save is done; the drive's is when it says the file's new time.
    if (next === "saving") late = window.setTimeout(() => come("failed"), reaches);
    state = next;
    told.saved(next);
    for (const wait of waiting) wait(next);
  };
  const send = (MessageId: string, Values: Record<string, unknown> = {}) =>
    page()?.postMessage(JSON.stringify({ MessageId, SendTime: Date.now(), Values }), origin);
  const take = (event: MessageEvent) => {
    if (event.origin !== origin || event.source !== page()) return;
    const message = read(event.data);
    if (!message?.MessageId) return;
    const values = message.Values ?? {};
    told.there();
    switch (message.MessageId) {
      case "App_LoadingStatus":
        if (values.Status === "Frame_Ready" || values.Status === "Document_Loaded") send("Host_PostmessageReady");
        break;
      case "Doc_ModifiedStatus":
        if (values.Modified) come("unsaved");
        else come(state === "unsaved" ? "saving" : "saved");
        break;
      case "Doc_LastModifiedTime":
        if (state === "saving") come("saved");
        break;
      case "Action_Save_Resp":
        if (values.success && typeof values.fileName === "string") told.movedTo(values.fileName);
        else if (!values.success && values.result !== "unmodified") come("failed");
        break;
      case "Doc_Title":
        if (typeof values.DocName === "string" && values.DocName) told.named(values.DocName);
        break;
      case "App_TokenExpired":
        told.token();
        break;
      case "UI_SaveAs":
        told.saveAs(typeof values.format === "string" ? values.format : "");
        break;
    }
  };
  window.addEventListener("message", take);
  return {
    token: (token, until) => send("Reset_Access_Token", { token, ttl: String(until) }),
    saveAs: (Filename) => send("Action_SaveAs", { Filename, Notify: true }),
    settle: () => {
      if (state === "saved") return Promise.resolve(true);
      send("Action_Save", { Notify: true, DontTerminateEdit: true, DontSaveIfUnmodified: true });
      return new Promise((resolve) => {
        const done = (next: SaveState) => {
          if (next !== "saved" && next !== "failed") return;
          waiting.delete(done);
          resolve(next === "saved");
        };
        waiting.add(done);
        window.setTimeout(() => done("failed"), reaches + 5_000);
      });
    },
    stop: () => {
      window.clearTimeout(late);
      window.removeEventListener("message", take);
    },
  };
}
