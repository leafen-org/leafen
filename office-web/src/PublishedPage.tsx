// A file published to the web (/office/p/<token>): over it a band that says it is published with Leafen
// Office, with Report abuse and Learn more, and under that its name and, where it follows the file as it
// changes, that it is brought up to date every five minutes — the page asks that often and draws it anew
// where it changed. ?embedded=true, the publish window's embed code, has the file alone, for another site's
// frame. The drive answers who may read it, each time (internal/drive/v3/publish.go): anyone with the
// address, or the organization's people alone, signed in; stopped, in the trash or no longer let by the
// organization's settings, it is no longer there.
import { useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { signInAddress } from "@leafen/shared-web/commonSignIn";
import { fileComing } from "@leafen/shared-web/filesComing";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { t, type MessageKey } from "./i18n";
import { homeOf, kindInfo } from "./kinds";
import { setWorkbookLocale } from "./menus/sheetLocale";
import { publishedBase } from "./packages";
import { askedOf, giveBook, sheetOfBook } from "./publishedBook";
import { playingOf, playPublished } from "./publishedDeck";
import { readInLight, readPages } from "./read";
import { Refusal, Said, refusalOf, saidOf } from "./refusals";
import { PublishedReport } from "./PublishedReport";
import { officeJson } from "./shownNames";
import { Opening } from "./Waiting";
import type { PublishedFile } from "./revisionsWire.generated";
import "./published.css";

type Published = Pick<PublishedFile, "locale" | "name" | "mimeType" | "revisionId" | "modifiedTime" | "version" | "publishAuto">;

/** How often a page of a file that follows its changes asks whether it changed, as its page says it does. */
const ASK_AGAIN_MS = 5 * 60_000;
const GUIDE = "https://github.com/leafen-org/leafen/blob/main/docs/guide/office.md#publish-to-the-web";

/**
 * Asks the server as the person signed in here, or as anyone: a sign-in that ended reads what anyone may, and
 * the page doesn't leave for the sign-in screen for it (App.tsx signInAnew) — what the organization's people
 * alone read says to sign in.
 */
async function ask(path: string, init: RequestInit = {}): Promise<Response> {
  const session = loadSession();
  const answer = await fetchSignedIn(path, init, session);
  return answer.status === 401 && session ? fetchSignedIn(path, init, null) : answer;
}

/** What the page says where there is nothing to read, by the drive's refusal. */
function missingOf(error: unknown): MessageKey | null {
  if (!(error instanceof Refusal)) return null;
  if (error.status === 404) return "published.gone";
  if (error.status === 401) return "app.signInNeeded";
  if (error.status === 403) return "published.inside";
  return null;
}

/** How often bytes still being made are asked for again, and how many times. */
const MAKING_MS = 3_000;
const MAKING_MOST = 40;

/** The bytes the page is drawn from: a copy the server makes the first time a version is read. */
async function content(token: string): Promise<Uint8Array> {
  for (let asked = 1; ; asked++) {
    const answer = await ask(`/drive/published/${encodeURIComponent(token)}/content`);
    if (answer.ok) return fileComing(token, answer);
    const refused = await refusalOf(answer, "published content");
    if (refused.reason !== "publishedPending" || asked === MAKING_MOST) throw refused;
    await new Promise((done) => window.setTimeout(done, MAKING_MS));
  }
}

/**
 * The file's bytes and its version as published, drawn to read into a place of its own: put on the page out of sight first,
 * as what it is drawn by — a document's lines, where its pages end — is measured there.
 */
async function drawn(token: string, file: Published, language: string, put: (parts: HTMLElement[]) => void, from: number): Promise<HTMLElement[]> {
  const bytes = await content(token);
  const kind = homeOf(file.mimeType);
  const engine = kind ? kindInfo[kind].engine : null;
  // A workbook is worked out, and its numbers written, in its own locale, whoever reads it.
  setWorkbookLocale(file.locale ?? "");
  const base = await publishedBase(engine ? "office" : "hwp", token, ask);
  if (!base) throw new Said(t("published.noEditor"));
  const into = document.createElement("main");
  const sheets = document.createElement("nav");
  sheets.className = "sheets seen-tabs";
  sheets.hidden = true;
  if (!engine) {
    into.className = "hwp-pages published-unseen";
    put([into]);
    await readPages(base, bytes, into);
    return [into];
  }
  // A presentation is played a slide at a time, as its address says; one brought up to date, from the slide it was at.
  if (engine === "pptx") {
    into.className = "published-deck published-unseen";
    put([into]);
    await playPublished(base, bytes, into, playingOf(window.location.search), from);
    return [into];
  }
  // A workbook asked for as a file is made one and given to the reader, the page saying which.
  const asked = engine === "xlsx" ? askedOf(window.location.search) : null;
  if (asked && asked.output !== "html") {
    const given = await giveBook(base, bytes, file.name, asked, language);
    const told = Object.assign(document.createElement("main"), { className: "published-given published-unseen" });
    const again = Object.assign(document.createElement("button"), { type: "button", className: "pill primary", textContent: t("published.giveAgain") });
    again.addEventListener("click", given.again);
    told.append(Object.assign(document.createElement("p"), { textContent: t("published.given", { name: fileNameInLine(given.name) }) }), again);
    // What an OpenDocument spreadsheet made of it leaves out, said under it.
    if (given.left) told.append(Object.assign(document.createElement("p"), { className: "published-left", textContent: given.left }));
    put([told]);
    return [told];
  }
  if (asked) await sheetOfBook(bytes, asked.sheet);
  into.className = "light published-unseen";
  sheets.classList.add("published-unseen");
  put([into, sheets]);
  // The light view reads the kind of a file by its name, as the drive's preview gives it.
  const name = file.name.toLowerCase().endsWith(`.${engine}`) ? file.name : `${file.name}.${engine}`;
  await readInLight(base, engine, bytes, name, language, into, sheets);
  if (asked?.sheet != null) {
    // One sheet alone, with no way to the others.
    [...sheets.querySelectorAll<HTMLElement>('[role="tab"]')].find((one) => one.textContent === asked.sheet)?.click();
    sheets.hidden = true;
    sheets.dataset.single = "";
  }
  return [into, sheets];
}

export function PublishedPage({ token, embedded, language }: { token: string; embedded: boolean; language: string }) {
  const [file, setFile] = useState<Published | null>(null);
  const [missing, setMissing] = useState<MessageKey | null>(null);
  const [failed, setFailed] = useState("");
  const [reporting, setReporting] = useState(false);
  // The sheet of a workbook in view, named beside the file.
  const [sheet, setSheet] = useState("");
  const stage = useRef<HTMLDivElement>(null);
  // The version drawn: asked again, the same one is left as it is. Till there is one, the page says it opens.
  const shown = useRef("");
  const [drawnOnce, setDrawnOnce] = useState(false);
  useEffect(() => {
    let live = true;
    const look = async () => {
      const answer = await ask(`/drive/published/${encodeURIComponent(token)}`);
      if (!answer.ok) throw await refusalOf(answer, "published file");
      const now = await officeJson<Published>(answer);
      const version = `${now.revisionId}|${now.modifiedTime}|${now.version}`;
      if (!live) return now;
      setFile(now);
      if (version === shown.current) return now;
      // A file given to the reader isn't given again as the one published changes: the page is opened again for that.
      if (shown.current && stage.current?.querySelector(".published-given")) return now;
      const unseen: HTMLElement[] = [];
      const put = (made: HTMLElement[]) => (unseen.push(...made), stage.current?.append(...made));
      const at = Number(stage.current?.querySelector<HTMLElement>(".published-deck")?.dataset.slide ?? 0);
      const parts = await drawn(token, now, language, put, at).catch((error: unknown) => {
        for (const part of unseen) part.remove();
        throw error;
      });
      if (!live) return (parts.forEach((part) => part.remove()), now);
      shown.current = version;
      // Those drawn stay where they are: a style put on the page again forgets what the light view made of its rules.
      for (const old of [...(stage.current?.children ?? [])]) if (!parts.includes(old as HTMLElement)) old.remove();
      for (const part of parts) part.classList.remove("published-unseen");
      flushSync(() => setDrawnOnce(true));
      setMissing(null);
      setFailed("");
      return now;
    };
    let timer = 0;
    const next = (now: Published | null) => {
      if (live && now?.publishAuto !== false) timer = window.setTimeout(() => void look().then(next, told), ASK_AGAIN_MS);
    };
    const told = (error: unknown) => {
      if (!live) return;
      const gone = missingOf(error);
      if (gone) {
        shown.current = "";
        stage.current?.replaceChildren();
        setDrawnOnce(false);
        setFile(null);
        setMissing(gone);
        return;
      }
      setFailed(saidOf(error));
      next(null);
    };
    void look().then(next, told);
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [token, language]);
  useEffect(() => {
    if (file) document.title = file.name;
  }, [file]);
  useEffect(() => {
    const box = stage.current;
    if (!box) return;
    const look = () => setSheet(box.querySelector('.sheets [role="tab"][aria-selected="true"]')?.textContent ?? "");
    const seen = new MutationObserver(look);
    seen.observe(box, { childList: true, subtree: true, attributeFilter: ["aria-selected"] });
    return () => seen.disconnect();
  }, [missing]);
  if (missing) {
    return (
      <main className="office-message">
        <p>{t(missing)}</p>
        {missing === "app.signInNeeded" && (
          <a className="pill primary" href={signInAddress(window.location.pathname + window.location.search)} target={embedded ? "_blank" : undefined}
            rel={embedded ? "noreferrer noopener" : undefined}>{t("app.signIn")}</a>
        )}
      </main>
    );
  }
  return (
    <div className={`published-page${embedded ? " embedded" : ""}`}>
      {!embedded && (
        <header className="published-banners">
          <div className="published-band">
            <span className="published-band-icon" aria-hidden>
              <svg viewBox="0 0 24 24" width="24" height="24">
                <path d="M11 7h2v2h-2zm0 4h2v6h-2zm1-9C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm0 18c-4.41 0-8-3.59-8-8s3.59-8 8-8 8 3.59 8 8-3.59 8-8 8z" />
              </svg>
            </span>
            <div className="published-band-text">{t("published.using")}</div>
            <div className="published-band-links">
              <span><button type="button" onClick={() => setReporting(true)}>{t("published.report")}</button></span>
              <span><a href={GUIDE} target="_blank" rel="noreferrer noopener" title={t("published.learnMore")}>{t("published.learnMore")}</a></span>
            </div>
          </div>
          <div className="published-title-band">
            <div className="published-title">{file ? (sheet ? t("published.nameAndSheet", { name: fileNameInLine(file.name), sheet }) : file.name) : ""}</div>
            {file?.publishAuto && <div className="published-interval"><span>{t("published.interval")}</span></div>}
          </div>
        </header>
      )}
      {!drawnOnce && !failed && <Opening of={token} />}
      {failed && <p className="published-wait" role="alert">{failed}</p>}
      <div className="published-stage" ref={stage} />
      {reporting && (
        <PublishedReport send={(what, init) => ask(`/drive/published/${encodeURIComponent(token)}/${what}`, init)}
          onClose={() => setReporting(false)} />
      )}
    </div>
  );
}
