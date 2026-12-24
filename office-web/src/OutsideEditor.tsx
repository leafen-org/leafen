// A file in an editor outside Leafen, /office/outside/<editor>/d/<file>/edit:
// the page an administrator's WOPI editor serves, in a frame under the
// office's head. The file's access token is posted to it, as WOPI has it,
// never written in an address; the editor's server then reaches the file by
// itself, so the lock, the saves and the versions are its and the drive's.
// What the two pages tell each other is outsideTalk.ts.
import { useCallback, useEffect, useRef, useState } from "react";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { leaveForSignIn } from "@leafen/shared-web/commonSignIn";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { shownFileName } from "@leafen/shared-web/fileNames";
import type { Leaving } from "./AccountMenu";
import { Band } from "./Band";
import { EditorHead } from "./EditorHead";
import { CommentsPanel } from "./CommentsPanel";
import { t, type MessageKey } from "./i18n";
import { editorAddress, homeOf, kindInfo, outsideAddress } from "./kinds";
import { talk, type Talk } from "./outsideTalk";
import { watchHolder, type Holder } from "./presence";
import { SaveAs } from "./SaveAs";
import type { SaveState } from "./saves";
import { SignedOut } from "./SignedOut";
import { tellUnsaved } from "./unsaved";
import { askForAccess, driveFacts, host, openForEditing, type DriveFacts, type Opened } from "./wopi";
import { saidOf } from "./refusals";
import type { FileResource } from "./filesWire.generated";
import { losesTab } from "@leafen/shared-web/tabRest";

/** How long the editor's page may say nothing before its being away is told of. */
const silentFor = 15_000;
/** How long before a token runs out the editor is given another: it warns its person in the last quarter of an hour. */
const before = 30 * 60_000;


/** The file beside this one an editor just saved it as. */
async function besideNamed(name: string, parent?: string): Promise<string | null> {
  const quoted = (text: string) => `'${text.replaceAll("\\", "\\\\").replaceAll("'", "\\'")}'`;
  const query = new URLSearchParams({
    q: `name = ${quoted(name)} and trashed = false${parent ? ` and ${quoted(parent)} in parents` : ""}`,
    orderBy: "createdTime desc", pageSize: "1", fields: "files(id)", supportsAllDrives: "true", includeItemsFromAllDrives: "true",
  });
  const response = await fetchSignedIn(`/drive/v3/files?${query}`);
  return response.ok ? (((await response.json()) as { files: Pick<FileResource, "id">[] }).files[0]?.id ?? null) : null;
}

export function OutsideEditor({ editorId, fileId, session, language }: { editorId: string; fileId: string; session: Session; language: string }) {
  const [opened, setOpened] = useState<(Opened & { actionUrl: string }) | null>(null);
  const [facts, setFacts] = useState<DriveFacts | null>(null);
  const [name, setName] = useState("");
  const [failed, setFailed] = useState("");
  const [commenting, setCommenting] = useState(false);
  const [state, setState] = useState<SaveState | null>(null);
  // Who has the file in another editor: it opens here to read.
  const [holder, setHolder] = useState<Holder | null>(null);
  const [free, setFree] = useState(false);
  const [silent, setSilent] = useState(false);
  // The drive takes nothing from this person any more.
  const [shut, setShut] = useState(false);
  // The person's sign-in ended with something the editor hasn't saved.
  const [out, setOut] = useState(false);
  const unsaved = state !== null && state !== "saved";
  const unsavedNow = useRef(unsaved);
  unsavedNow.current = unsaved;
  const here = useRef({});
  useEffect(() => {
    const who = here.current;
    tellUnsaved(who, unsaved);
    return () => tellUnsaved(who, false);
  }, [unsaved]);
  const [saveAs, setSaveAs] = useState<string | null>(null);
  const form = useRef<HTMLFormElement>(null);
  const frame = useRef<HTMLIFrameElement>(null);
  const line = useRef<Talk | null>(null);
  const shown = useRef("");
  const called = useCallback((next: string) => {
    shown.current = next;
    setName(next);
    document.title = `${next} — ${t("app.name")}`;
  }, []);
  // The language the outside editor opens in: one read later takes effect at its next opening,
  // as in the office's own editors (Editor.tsx), rather than closing the open session.
  const languageAtOpen = useRef(language);
  languageAtOpen.current = language;
  useEffect(() => {
    const language = languageAtOpen.current;
    let live = true;
    (async () => {
      const known = await driveFacts(fileId);
      const named = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=name`);
      if (!live) return;
      if (named.status === 404) return askForAccess(fileId);
      if (!named.ok) return setFailed(t("editor.notFound"));
      setFacts(known);
      called(shownFileName(((await named.json()) as Pick<FileResource, "name">).name));
      const answer = await openForEditing(fileId, { outside: editorId, language });
      if (!live) return;
      if (!answer.actionUrl) return setFailed(t("outside.failed", { message: "" }));
      if (answer.canWrite && answer.editing && answer.editing.outsideEditor?.id !== editorId) setHolder(answer.editing);
      setOpened({ ...answer, actionUrl: answer.actionUrl });
    })().catch((error: unknown) => {
      if (!live) return;
      const status = (error as { status?: number }).status;
      setFailed(status === 502 ? t("outside.away") : status === 403 ? t("outside.notThisKind") : t("outside.failed", { message: saidOf(error) }));
    });
    return () => {
      live = false;
    };
  }, [editorId, fileId, called]);
  useEffect(() => {
    if (!holder) return;
    // Held by those who edit in this same editor, it is free to join them in.
    return watchHolder(fileId, (now) => (setFree(!now || now.outsideEditor?.id === editorId), now && setHolder(now)));
  }, [editorId, fileId, holder !== null]);
  useEffect(() => {
    if (!opened) return;
    let moving = false;
    let renewal = 0;
    // Refused for a sign-in that ended: asked for again as the person signs in, in another tab, or comes back to this one.
    let refused = false;
    const back = () => void (refused && document.visibilityState === "visible" && renew());
    const signedIn = () => void (refused && renew());
    const quiet = window.setTimeout(() => setSilent(true), silentFor);
    const renew = async () => {
      window.clearTimeout(renewal);
      const next = await openForEditing(fileId, { outside: editorId, language }).catch((error: { status?: number }) => error.status ?? 0);
      if (typeof next === "number") {
        // Away a moment, the server is asked again; a refusal is the drive's answer.
        if (next === 403 || next === 404) setShut(true);
        else if (next === 401 && !unsavedNow.current) leaveForSignIn();
        else if (next === 401) setOut(refused = true);
        else renewal = window.setTimeout(() => void renew(), 60_000);
        return;
      }
      setOut(refused = false);
      setShut(opened.canWrite && !next.canWrite);
      spoken.token(next.accessToken, next.accessTokenTtl ?? 0);
      again(next.accessTokenTtl);
    };
    const again = (until?: number) => {
      if (until) renewal = window.setTimeout(() => void renew(), Math.max(60_000, until - Date.now() - before));
    };
    const spoken = talk(() => frame.current?.contentWindow ?? null, new URL(opened.actionUrl).origin, {
      there: () => {
        window.clearTimeout(quiet);
        setSilent(false);
      },
      saved: (next) => {
        if (!opened.canWrite) return;
        setState(next);
        // A save the drive took no more may be the sign-in's end, which asking for a token tells.
        if (next === "failed") void renew();
      },
      named: (next) => !moving && next !== shown.current && called(next),
      token: () => void renew(),
      saveAs: setSaveAs,
      movedTo: (next) => {
        // The editor goes on with the file it saved; so does the page around it.
        moving = true;
        void besideNamed(next, facts?.parents?.[0]).then((id) => id && window.location.assign(outsideAddress(editorId, id)));
      },
    });
    line.current = spoken;
    again(opened.accessTokenTtl);
    // The editor's page is asked for once, by the form that carries the token.
    form.current?.submit();
    window.addEventListener("storage", signedIn);
    document.addEventListener("visibilitychange", back);
    return () => {
      window.removeEventListener("storage", signedIn);
      document.removeEventListener("visibilitychange", back);
      window.clearTimeout(quiet);
      window.clearTimeout(renewal);
      spoken.stop();
    };
  }, [opened]);
  // Closed, the editor saves what it has by itself; what it couldn't save is asked about.
  useEffect(() => {
    if (state !== "failed" && !shut) return;
    const ask = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", ask);
    const known = losesTab(() => true);
    return () => {
      window.removeEventListener("beforeunload", ask);
      known();
    };
  }, [state, shut]);
  // The outside editor keeps what it hasn't saved itself: none of it is here.
  const leaving = useCallback((): Leaving | null =>
    line.current && { settle: line.current.settle, finish: line.current.settle, letGo: async () => undefined, unsaved: async () => null }, []);
  const kind = facts ? homeOf(facts.mimeType) : null;
  const ending = /\.([a-z0-9]{1,5})$/iu.exec(name)?.[1] ?? "";
  const own = kind ? editorAddress(kind, fileId) : `/drive/file/d/${encodeURIComponent(fileId)}/view`;
  const openOwn = <a className="pill" href={own}>{t(kind ? "outside.openHere" : "outside.openInDrive")}</a>;
  const note: MessageKey | null = shut ? "outside.shut" : silent ? "outside.silent" : null;
  return (
    <div className="office">
      <EditorHead fileId={fileId} name={name} format={kind ? { mark: kindInfo[kind].mark, kindClass: `kind-${kind}`, ext: ending, home: kind } : null}
        facts={facts} state={shut ? "failed" : state ?? (opened && !opened.canWrite ? "readOnly" : null)} session={session} leaving={leaving} onComments={() => setCommenting(!commenting)} />
      {note ? <div className="office-banner" role="alert">{t(note)} {openOwn}</div> : (
        <Band fileId={fileId} free={free} banner={holder ? "editor.lockedElsewhere" : null} holder={holder} keptApart={false}
          onHere={() => (opened ? host(opened).letGo() : Promise.resolve(false))} onClose={() => undefined} />
      )}
      {out && <SignedOut email={session.user.email} />}
      <div className={`office-body${commenting ? " with-comments" : ""}`}>
        <div className="office-stage">
          {failed ? <main className="office-message"><p>{failed}</p>{facts && openOwn}</main> : (
            <iframe ref={frame} name="outside-editor" className="outside-frame" data-work-frame="" title={name} allow="clipboard-read *; clipboard-write *; fullscreen *" />
          )}
          {opened && (
            <form ref={form} action={opened.actionUrl} method="post" target="outside-editor" hidden>
              <input name="access_token" defaultValue={opened.accessToken} />
              <input name="access_token_ttl" defaultValue={opened.accessTokenTtl} />
            </form>
          )}
        </div>
        {commenting && <CommentsPanel fileId={fileId} mayComment={facts?.capabilities?.canComment !== false} onClose={() => setCommenting(false)} />}
      </div>
      {saveAs !== null && (
        <SaveAs name={ending ? name.slice(0, -ending.length - 1) : name} ending={saveAs || ending ? `.${saveAs || ending}` : ""} onClose={() => setSaveAs(null)}
          onSave={(next) => (setSaveAs(null), line.current?.saveAs(next))} />
      )}
    </div>
  );
}
