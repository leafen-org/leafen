// A file published to the web, as the original's page of one (/office/p/<token>): over it a band that says
// it is published with Leafen Office, with Report abuse and Learn more, and under that its name and, where it follows the file
// as it changes, that it is brought up to date every five minutes — the page asks that often and draws it
// anew where it changed. ?embedded=true, the publish window's embed code, has the file alone, for another
// site's frame. The drive answers who may read it, each time (internal/drive/v3/publish.go): anyone with
// the address, or the organization's people alone, signed in; stopped, in the trash or no longer let by the
// organization's settings, it is no longer there.
import { useEffect, useRef, useState } from "react";
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { signInAddress } from "@leafen/shared-web/commonSignIn";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { t, type MessageKey } from "./i18n";
import { homeOf, kindInfo } from "./kinds";
import { publishedBase } from "./packages";
import { readInLight, readPages } from "./read";
import { Refusal, Said, refusalOf, saidOf } from "./refusals";
import { PublishedReport } from "./PublishedReport";
import "./published.css";

type Published = { name: string; mimeType: string; revisionId: string; modifiedTime: string; publishAuto: boolean };

/** How often a page of a file that follows its changes asks whether it changed, as the original says it does. */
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

/** The file's bytes and its version as published, drawn to read into a place of its own. */
async function drawn(token: string, file: Published, language: string): Promise<HTMLElement[]> {
  const answer = await ask(`/drive/published/${encodeURIComponent(token)}/content`);
  if (!answer.ok) throw await refusalOf(answer, "published content");
  const bytes = new Uint8Array(await answer.arrayBuffer());
  const kind = homeOf(file.mimeType);
  const engine = kind ? kindInfo[kind].engine : null;
  const base = await publishedBase(engine ? "office" : "hwp", token, ask);
  if (!base) throw new Said(t("published.noEditor"));
  const into = document.createElement("main");
  const sheets = document.createElement("nav");
  sheets.className = "sheets seen-tabs";
  sheets.hidden = true;
  if (!engine) {
    into.className = "hwp-pages";
    await readPages(base, bytes, into);
    return [into];
  }
  into.className = "light";
  // The light view reads the kind of a file by its name, as the drive's preview gives it.
  const name = file.name.toLowerCase().endsWith(`.${engine}`) ? file.name : `${file.name}.${engine}`;
  await readInLight(base, engine, bytes, name, language, into, sheets);
  return [into, sheets];
}

export function PublishedPage({ token, embedded, language }: { token: string; embedded: boolean; language: string }) {
  const [file, setFile] = useState<Published | null>(null);
  const [missing, setMissing] = useState<MessageKey | null>(null);
  const [failed, setFailed] = useState("");
  const [reporting, setReporting] = useState(false);
  const stage = useRef<HTMLDivElement>(null);
  // The version drawn: asked again, the same one is left as it is.
  const shown = useRef("");
  useEffect(() => {
    let live = true;
    const look = async () => {
      const answer = await ask(`/drive/published/${encodeURIComponent(token)}`);
      if (!answer.ok) throw await refusalOf(answer, "published file");
      const now = (await answer.json()) as Published;
      const version = `${now.revisionId}|${now.modifiedTime}`;
      if (!live) return now;
      setFile(now);
      if (version === shown.current) return now;
      const parts = await drawn(token, now, language);
      if (!live) return now;
      shown.current = version;
      stage.current?.replaceChildren(...parts);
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
            <div className="published-title">{file?.name ?? ""}</div>
            {file?.publishAuto && <div className="published-interval"><span>{t("published.interval")}</span></div>}
          </div>
        </header>
      )}
      {!file && !failed && <p className="published-wait">{t("app.loading")}</p>}
      {failed && <p className="published-wait" role="alert">{failed}</p>}
      <div className="published-stage" ref={stage} />
      {reporting && (
        <PublishedReport send={(what, init) => ask(`/drive/published/${encodeURIComponent(token)}/${what}`, init)}
          onClose={() => setReporting(false)} />
      )}
    </div>
  );
}
