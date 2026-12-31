import type { MutableRefObject } from "react";
import type { TFunction } from "i18next";
import { API_ROOT } from "@/apiTransport";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { printPdfDocument } from "@/lib/printExportDocument";
import { serverPath } from "@/lib/serverOrigin";
import { askServerForApp } from "./appAskServer";
import { saveAppFile, type AppFileSaveTarget } from "./appFileSave";
import { appBridgeRefusal, type AppFrameAnswer } from "./appFrameBridge";
import { pageUsed } from "./appFramePress";
import { downloadAppFile, focusFrameAfterPrint, printAppPages } from "./appHandOver";
import { peopleHere } from "../../../../shared-web/src/peopleHere";
import { openTabNow } from "../../../../shared-web/src/tabAhead";

// What a service's screen opened on a page's file — the office's Word, Excel,
// PowerPoint and Hangul editors — may ask of Leafen: as much as an app that
// opens a file and nothing else (an app's "openedFile" reach), answered by
// the file's window itself, as the person. It holds no token. It reads the
// file it opened, and only that one — the file in view, which a save or a
// kept copy makes another —; its saves go where the window keeps the file
// (saveAppFile, which the window asks about a newer version for), each
// naming the service in the page's history as a save through an app named
// the app; it asks which of the accounts and names the file's comments are
// under are nobody's here, and learns no one's name or address by it; and it
// hands Leafen a notice, a file to download, pages or a PDF to print and an
// outside link to open after asking. Every other call — another file, a page,
// a store, an action, a room — is refused as one Leafen doesn't know, whatever
// path or name it gives.

/** What a service's screen asks by for whose the comments in its file are. */
const PEOPLE_HERE = "/people-here?";

/** The calls a service's file screen makes, answered for the file in view (fileId) and nothing else. */
export function serviceFileCalls({ service, token, fileId, fileSave, t, notice, frame, extra }: {
  /** The service whose screen it is, which its saves name in the page's history. */
  service: string;
  /** The person's own sign-in, which the answers are asked with. */
  token: () => string;
  /** The file in view: the one opened, then a copy kept or the latest opened. */
  fileId: () => string;
  fileSave?: MutableRefObject<AppFileSaveTarget | null>;
  t: TFunction;
  notice(message: string): void;
  frame: () => HTMLIFrameElement | null;
  /** What only the window answers (setUnsaved, closeEditor). */
  extra?: AppFrameAnswer;
}): AppFrameAnswer {
  async function answer(method: string, params: Record<string, unknown>, ended?: AbortSignal): Promise<unknown> {
    if (method === "api") {
      const verb = String(params.method ?? "GET").toUpperCase();
      const path = String(params.path ?? "");
      const own = fileId();
      if (verb === "GET" && path.startsWith(PEOPLE_HERE)) {
        const asked = new URLSearchParams(path.slice(PEOPLE_HERE.length));
        const get = (from: string) => fetch(serverPath(from), { headers: { authorization: `Bearer ${token()}` } });
        return { status: 200, body: await peopleHere(get, asked.getAll("account").slice(0, 1000), asked.getAll("name")) };
      }
      // The file's bytes, read as the person: the one path, the one verb.
      if (verb !== "GET" || !own || path !== `/files/${encodeURIComponent(own)}` || params.body != null) throw appBridgeRefusal("unknownCall");
      const response = await askServerForApp(() => fetch(serverPath(`${API_ROOT}${path}`), { headers: { authorization: `Bearer ${token()}` } }), undefined, false);
      const contentType = response.headers.get("content-type") ?? "";
      if (response.ok && !/\bjson\b/iu.test(contentType)) return { status: response.status, body: await response.arrayBuffer(), contentType };
      const text = await response.text();
      let body: unknown = null;
      try { body = text ? JSON.parse(text) : null; } catch { body = null; }
      return { status: response.status, body };
    }
    if (method === "saveFile") return saveAppFile(params, fileSave, async () => token(), service);
    if (method === "notice") {
      notice(String(params.message ?? "").slice(0, 200));
      return null;
    }
    if (method === "downloadFile") return downloadAppFile(params, frame());
    if (method === "printPages") {
      if (!ended) throw appBridgeRefusal("unknownCall");
      return printAppPages(params, ended, frame());
    }
    if (method === "printDocument") {
      if (!ended) throw appBridgeRefusal("unknownCall");
      if (!(params.bytes instanceof ArrayBuffer)) throw appBridgeRefusal("invalidCall");
      if (!(await pageUsed())) throw appBridgeRefusal("needsClick");
      focusFrameAfterPrint(frame(), ended);
      await printPdfDocument(params.bytes, ended).catch(() => { throw appBridgeRefusal("invalidCall"); });
      return null;
    }
    if (method === "openLink") {
      // A link in the document, opened in a tab of its own once the person says so; a letter starts in their own mail.
      const url = new URL(String(params.url ?? ""));
      // Safari opens nothing by a press in the frame: by one here, then.
      if (url.protocol === "mailto:") return openTabNow(url.href) || (await confirmAction({ message: url.pathname, confirmLabel: t("appHost.openLinkAction") }) && openTabNow(url.href));
      if (url.protocol !== "https:" && url.protocol !== "http:") throw appBridgeRefusal("invalidCall");
      const go = await confirmAction({ message: t("appHost.openLink", { host: url.host }), confirmLabel: t("appHost.openLinkAction") });
      return go && openTabNow(url.href);
    }
    if (extra && (method === "setUnsaved" || method === "closeEditor")) return extra(method, params);
    throw appBridgeRefusal("unknownCall");
  }
  // A call that never reached Leafen says so in the person's words, not the browser's.
  return (method, params, ended) => answer(method, params, ended).catch((failure: unknown) => {
    if (failure instanceof TypeError && /fetch|network|load failed/iu.test(failure.message)) throw new Error(`unreachable: ${t("appHost.unreachable")}`);
    throw failure;
  });
}
