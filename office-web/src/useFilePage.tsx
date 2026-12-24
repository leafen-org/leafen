// What an editor's menus do to the file itself — open another, make a copy,
// rename, move, name a version, put it in the trash — and the windows that
// takes, over the editor.
import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { ask as askOffline, isAsked, readOffline, useOffline } from "@leafen/shared-web/offlineMarks";
import { madeNew } from "@leafen/shared-web/madeNew";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { windowGoesItself } from "@leafen/shared-web/appWindow";
import { AccessRequest } from "./AccessRequest";
import { blankFile, newFrom, trash } from "./api";
import { CompareDocuments } from "./CompareDocuments";
import { CopyVersion } from "./CopyVersion";
import { Details } from "./Details";
import { DriveDialog, type DriveDialogKind } from "./DriveDialog";
import { trashedHere } from "./fileFate";
import { TRASH_GUIDE } from "./trashGuide";
import type { DrivePaneKind } from "./DrivePane";
import { signaturesAllowed } from "./signing";
import { t } from "./i18n";
import { editorAddress, homeAddress, homeOf, kindInfo, type HomeKind } from "./kinds";
import { toastFor } from "./motion";
import { AskWindow } from "./menus/AskWindow";
import { CopySlides } from "./CopySlides";
import { KeysWindow } from "./menus/KeysWindow";
import type { Page } from "./menus/types";
import { openOwnPlace, openOwnPlaceLater } from "@leafen/shared-web/ownPlaces";
import { PublishWindow } from "./PublishWindow";
import { FontsWindow } from "./FontsWindow";
import { GoingTo, useGoing } from "./going";
import { EditRules } from "./EditRules";
import { NotificationSettings } from "./NotificationSettings";
import { OpenFile } from "./OpenFile";
import { allVersions, nameVersion, versionNameLongest } from "./versions";
import type { DriveFacts } from "./wopi";
import { refusalOf, Said, saidOf } from "./refusals";
import { downloadedAs } from "./download";
import { engineBase } from "./packages";
import { officeFile } from "./shutFiles";
import { giveFileLocale } from "./sheetFileLocale";

/** The keys on a link as its window opens: React puts them only on a button or a field itself. */
const atOnce = (link: HTMLAnchorElement | null) => link?.focus();
type Over = DriveDialogKind | "details" | "copy" | "open" | "name" | "keys" | "trashed" | "compare" | "notices" | "rules" | "fonts" | "publish" | "access";

export function useFilePage({
  fileId, name, home, facts, session, language, settle, letGo, download, onRename, onVersions, onComment, onPresent, onFullScreen, onTemplates, onSign, onCitations,
  onAlternating, onPane, onShared,
}: {
  fileId: string;
  name: string;
  home: HomeKind | null;
  facts: DriveFacts | null;
  session: Session;
  language: string;
  /** Saves what the editor still has: whether the drive has it all. */
  settle: () => Promise<boolean>;
  /** Lets the file go, before it is put away. */
  letGo: () => Promise<void>;
  download: (bytes: Uint8Array, name: string) => void;
  onRename: () => void;
  onVersions: () => void;
  onComment: () => void;
  onPresent: () => void;
  onFullScreen: () => void;
  /** Opens the templates slides are put in from; null where there are none. */
  onTemplates: (() => void) | null;
  /** Makes the document a PDF to be signed and asks for the signatures; none where it can't be. */
  onSign?: () => Promise<void>;
  /** Shows the document's citations beside it; none where the kind has none. */
  onCitations?: () => void;
  onAlternating?: () => void;
  /** Opens one of the drive's panes for the file beside it (DrivePane.tsx). */
  onPane: (which: DrivePaneKind) => void;
  /** One of the drive's windows closed, which may have changed who opens the file and how. */
  onShared: () => void;
}): { page: Page; over: ReactNode } {
  const [over, setOver] = useState<Over | null>(null);
  // A presentation's selected slides being copied: how the engine makes them.
  const [slidesMade, setSlidesMade] = useState<(() => Promise<{ bytes: Uint8Array; keep: number[] }>) | null>(null);
  const [told, setTold] = useState("");
  useEffect(() => {
    if (!told) return;
    const timer = window.setTimeout(() => setTold(""), toastFor);
    return () => window.clearTimeout(timer);
  }, [told]);
  const close = useMemo(() => () => setOver(null), []);
  // A new file the app's window goes to itself: its page drawn at once while it is made (going.tsx).
  const { going, start: startGoing, stop: stopGoing } = useGoing();
  const closeShared = useCallback(() => (setOver(null), onShared()), [onShared]);
  // Asked for where the organization lets the person (signing.ts).
  const [maySign, setMaySign] = useState(false);
  const signs = Boolean(onSign);
  useEffect(() => {
    if (!signs) return;
    let live = true;
    signaturesAllowed(fileId).then((allowed) => live && setMaySign(allowed), () => undefined);
    return () => {
      live = false;
    };
  }, [signs, fileId]);
  // What this device keeps to open without the server (the drive's settings turn it on).
  const offline = useOffline();
  const asked = isAsked(fileId);
  useEffect(() => void readOffline(session.user.id).catch(() => undefined), [session.user.id]);
  const page = useMemo((): Page => {
    const failed = (error: unknown) => setTold(t("home.failed", { message: saidOf(error) }));
    const may = facts?.capabilities;
    return {
      newFile: (then) => {
        if (!home) return;
        const { blankExt, blankType, untitled } = kindInfo[home];
        const tab = openOwnPlaceLater();
        if (windowGoesItself()) startGoing();
        newFrom(blankFile(blankExt), blankExt, blankType, t(untitled))
          .then((made) => tab.to(madeNew(`${editorAddress(home, made.id)}${then ? `?then=${then}` : ""}`, made.version)), (error: unknown) => (tab.no(), stopGoing(), failed(error)));
      },
      gallery: () => home && openOwnPlace(`${homeAddress(home)}?ftv=1`),
      open: () => setOver("open"),
      copy: () => setOver("copy"),
      copySlides: home === "presentation" ? (make) => setSlidesMade(() => make) : null,
      share: () => setOver("share"),
      download: (as) => {
        void (async () => {
          if (!(await settle())) throw new Said(t("save.unsavedFirst"));
          const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?alt=media&supportsAllDrives=true`);
          if (!response.ok) throw await refusalOf(response);
          const bytes = new Uint8Array(await response.arrayBuffer());
          if (as !== "ods") return download(bytes, name);
          // Made here, of the file the drive has, as the workbook as it is would be kept (ods/odsOf.ts).
          const [{ odsOf }, { leftSaid }, base] = await Promise.all([import("./ods/odsOf"), import("./ods/odsSaid"), engineBase()]);
          // One a password keeps shut is made of what this page opened by it.
          const book = await officeFile(base ?? "", "xlsx", bytes).catch((error: unknown) => Promise.reject((error as Error).name === "FileShut" ? new Said(t("sealed.openFirst")) : error));
          const made = await odsOf(book.bytes);
          if (!made) throw new Said(t("ods.notMade"));
          download(made.bytes, downloadedAs(name, "ods"));
          const left = leftSaid(made.left, book.seal !== null);
          if (left) setTold(left);
        })().catch(failed);
      },
      rename: may?.canRename ? onRename : null,
      move: may?.canMoveItemWithinDrive ? () => setOver("move") : null,
      shortcut: () => setOver("shortcut"),
      activity: () => setOver("activity"),
      trash: may?.canTrash
        ? () => {
            void (async () => {
              if (!(await settle())) throw new Said(t("save.unsavedFirst"));
              await letGo();
              trashedHere.add(fileId);
              await trash(fileId, true).catch((error: unknown) => (trashedHere.delete(fileId), Promise.reject(error)));
              setOver("trashed");
            })().catch(failed);
          }
        : null,
      nameVersion: () => setOver("name"),
      versions: onVersions,
      offline: may?.canDownload !== false ? { on: asked, ready: offline.on, turn: () => void askOffline([fileId], !asked) } : null,
      details: () => setOver("details"),
      comment: onComment,
      present: onPresent,
      fullScreen: onFullScreen,
      keys: () => setOver("keys"),
      templates: onTemplates,
      compare: home === "document" ? () => setOver("compare") : null,
      citations: home === "document" && onCitations ? onCitations : null,
      alternating: home === "spreadsheets" && onAlternating ? onAlternating : null,
      notifications: (which) => setOver(which === "rules" ? "rules" : "notices"),
      pane: onPane,
      fonts: () => setOver("fonts"),
      publish: may?.leafenCanPublish ? () => setOver("publish") : null,
      sign: onSign && maySign ? () => (setTold(t("sign.making")), void onSign().catch((error: unknown) => setTold(saidOf(error)))) : null,
      askAccess: may && !may.canEdit ? () => setOver("access") : null,
      locale: home === "spreadsheets" && may?.canEdit ? giveFileLocale : null,
    };
  }, [fileId, name, home, facts, settle, letGo, download, onRename, onVersions, onComment, onPresent, onFullScreen, onTemplates, onSign, maySign, onCitations, onAlternating, onPane, offline.on, asked,
    startGoing, stopGoing]);
  const drives: DriveDialogKind[] = ["share", "move", "shortcut", "activity"];
  return {
    page,
    over: (
      <>
        {drives.map((which) => over === which && <DriveDialog key={which} fileId={fileId} which={which} onClose={closeShared} />)}
        <GoingTo to={going} />
        {over === "details" && <Details fileId={fileId} home={home} session={session} language={language} onClose={close} />}
        {over === "copy" && <CopyVersion fileId={fileId} name={name} kind={home} mayShare={facts?.capabilities?.canShare ?? false}
          parent={facts?.parents?.[0]} version={null} language={language} settle={settle} onClose={close}
          onFailed={(error) => setTold(t("home.failed", { message: saidOf(error) }))} />}
        {slidesMade && (
          <CopySlides fileId={fileId} name={name} mayShare={facts?.capabilities?.canShare ?? false} parent={facts?.parents?.[0]} make={slidesMade}
            onClose={() => setSlidesMade(null)} onFailed={(error) => setTold(t("home.failed", { message: saidOf(error) }))} />
        )}
        {over === "open" && home && (
          <OpenFile kind={home} language={language} onClose={close} onOpen={(file) => {
            const kind = homeOf(file.mimeType);
            close();
            openOwnPlace(kind ? editorAddress(kind, file.id) : `/drive/file/d/${encodeURIComponent(file.id)}/view`);
          }} />
        )}
        {over === "keys" && home && <KeysWindow kind={home} onClose={close} />}
        {over === "access" && (
          <AccessRequest fileId={fileId} owner={facts?.owners?.[0]?.emailAddress ?? facts?.owners?.[0]?.displayName}
            roles={facts?.capabilities?.canComment ? ["writer"] : ["commenter", "writer"]} onClose={close} onSent={(message) => (close(), setTold(message))} />
        )}
        {over === "fonts" && <FontsWindow onClose={close} />}
        {over === "publish" && <PublishWindow fileId={fileId} name={name} mimeType={facts?.mimeType} kind={home} onClose={close} />}
        {over === "notices" && <NotificationSettings fileId={fileId} edits={home === "document" || home === "hwp"} onClose={close}
          onFailed={(said) => setTold(t("home.failed", { message: said }))} />}
        {over === "rules" && <EditRules fileId={fileId} email={session.user.email ?? ""} onClose={close} onFailed={(said) => setTold(t("home.failed", { message: said }))} />}
        {over === "compare" && <CompareDocuments fileId={fileId} name={name} person={session.user.id} author={session.user.name} language={language} settle={settle} onClose={close} />}
        {over === "name" && (
          <AskWindow onClose={close} onFailed={(error) => setTold(t("home.failed", { message: saidOf(error) }))} ask={{
            title: "menu.nameVersion", fields: [{ name: "name", label: "versions.nameSaid", value: t("versions.untitled"), chosen: true, longest: versionNameLongest }], press: "versions.nameSave",
            then: async ({ name: given }) => {
              if (!(await settle())) throw new Said(t("save.unsavedFirst"));
              const newest = (await allVersions(fileId)).at(-1);
              if (!newest) return;
              await nameVersion(fileId, newest.id, given);
              setTold(t("menu.versionNamed", { name: given }));
            },
          }} />
        )}
        {over === "trashed" && (
          <div className="scrim">
            <div className="dialog" role="alertdialog" aria-modal="true" aria-labelledby="trashed-title">
              <h2 id="trashed-title">{t("menu.trashedTitle")}</h2>
              {/* When it goes for good, what sharing it means meanwhile, and how to have it back. */}
              <div className="fate-words">
                <p>{t("fate.inTrashSaid", { name })}</p>
                <p>{t("fate.takeOutToOpen")} <a href={TRASH_GUIDE} target="_blank" rel="noreferrer noopener">{t("fate.learnMore")}</a></p>
              </div>
              <div className="dialog-buttons">
                <button className="pill text" onClick={() => void trash(fileId, false).then(() => window.location.reload())}>{t("menu.takeOut")}</button>
                {home && <a className="pill primary" ref={atOnce} href={homeAddress(home)}>{t("menu.toKindHome", { kind: t(kindInfo[home].title) })}</a>}
              </div>
            </div>
          </div>
        )}
        {told && <div className="toast" role="status">{told}</div>}
      </>
    ),
  };
}
