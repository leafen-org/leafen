// The imports from other drives, at the page's foot beside the uploads: how
// far each is, stopping it and letting it go on, and at its end what came and
// what didn't, with why. It shows an import whichever window started it.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useEffect, useRef, useState } from "react";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answer } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { importSources } from "../dialogs/ImportDialog";
import { saveBlob } from "../files/keeping";
import {
  continueImport, dismissImport, failures, failuresFile, resumeImport, shareAgain, sourcePeople, stopImport, useImports, watchImports,
  type Import, type ImportFailure, type Sending, type SourcePerson,
} from "../files/imports";
import { formatSize } from "../format";
import { language, t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { folderPath, go } from "../router";
import { useDrive } from "../state";

const number = (value: number) => value.toLocaleString(language());

const reasons: Record<string, MessageKey> = {
  storageQuotaExceeded: "import.why.storageQuotaExceeded", serverFull: "import.why.serverFull", backendError: "import.why.backendError",
  accountEnded: "import.why.accountEnded", noAccess: "import.why.noAccess", folderGone: "import.why.folderGone", archivesGone: "import.why.archivesGone",
  notZip: "import.why.notZip", unreadable: "import.why.unreadable", encrypted: "import.why.encrypted", unsupported: "import.why.unsupported",
  notWanted: "import.why.notWanted",
  deletedHere: "import.why.deletedHere", changedHere: "import.why.changedHere", openHere: "import.why.openHere", otherProduct: "import.why.otherProduct", tooDeep: "import.why.tooDeep",
  refused: "import.why.refused", lapsed: "import.why.lapsed", notSent: "import.why.notSent", unlike: "import.why.unlike", notShared: "import.why.notShared",
};

export function why(code: string): string {
  return t(reasons[code] ?? "import.why.refused");
}

export function Imports() {
  const { refresh } = useDrive();
  const { imports, sending } = useImports();
  const [small, setSmall] = useState(false);
  useEffect(() => watchImports(refresh), [refresh]);
  if (!imports.length) return null;
  const going = imports.filter((one) => one.state !== "done" && one.state !== "stopped");
  const title = t(going.length ? "import.title.running" : imports.some((one) => one.state === "stopped") ? "import.title.stopped" : "import.title.done");
  return (
    <section className="uploads imports" aria-label={title} role="dialog">
      <div className="uploads-head">
        <span className="grow">{title}</span>
        <button className="icon-button small light" aria-label={small ? t("upload.maximize") : t("upload.minimize")} onClick={() => setSmall(!small)}>
          <Icon name={small ? "up" : "down"} size={18} />
        </button>
        {going.length < imports.length && (
          <button className="icon-button small light" aria-label={going.length ? t("import.clearEnded") : t("upload.close")}
            onClick={() => imports.forEach((one) => going.includes(one) || void dismissImport(one.id))}>
            <Icon name="close" size={18} />
          </button>
        )}
      </div>
      {!small && (
        <div className="uploads-list">
          {imports.map((one) => <ImportRow key={one.id} one={one} sending={sending.get(one.id)} />)}
        </div>
      )}
    </section>
  );
}

/** What an import is doing, in a line, and how much of it is done (0 to 1) where that is known. */
function progress(one: Import, sending: Sending | undefined): { line: string; part: number | null } {
  if (one.state === "receiving" && !one.archives.length) {
    // Sent one by one, by an agent on the person's computer.
    const line = one.files ? t("import.progress", { done: number(one.filesDone), of: number(one.files) }) : t("import.awaitsList");
    return { line, part: one.bytes ? one.bytesDone / one.bytes : null };
  }
  if (one.state === "receiving") {
    const all = one.archives.reduce((sum, archive) => sum + archive.size, 0);
    const now = sending && one.archives.find((archive) => archive.name === sending.archive && !archive.done);
    const sent = one.archives.reduce((sum, archive) => sum + (archive === now && sending ? sending.sent : archive.done ? archive.size : archive.received ?? 0), 0);
    const line = !sending ? t("import.uploadCut") : sending.waiting ? t("import.uploadWaits")
      : t("import.uploading", { name: fileNameInLine(sending.archive), sent: formatSize(sent), size: formatSize(all) });
    return { line, part: all ? sent / all : 0 };
  }
  if (one.state === "waiting") return { line: t("import.waiting"), part: null };
  if (!one.counted) return { line: t("import.reading"), part: null };
  return { line: t("import.progress", { done: number(one.filesDone), of: number(one.files) }), part: one.bytes ? one.bytesDone / one.bytes : 1 };
}

function ImportRow({ one, sending }: { one: Import; sending: Sending | undefined }) {
  const { about, fail, openDialog, notify } = useDrive();
  const picker = useRef<HTMLInputElement>(null);
  const label = importSources.find((entry) => entry.source === one.source)?.label ?? "import.fromGoogleDrive";
  const ended = one.state === "done" || one.state === "stopped";
  const { line, part } = progress(one, sending);
  const cut = one.archives.some((archive) => archive.uploadPath) || (one.state === "stopped" && one.archives.some((archive) => !archive.done && (archive.received ?? 0) < archive.size));
  const run = (work: Promise<unknown>) => void work.catch(fail);
  const counts = t("import.report", { imported: number(one.imported), updated: number(one.updated), unchanged: number(one.unchanged) });
  return (
    <div className="import-row" role="group" aria-label={t(label)}>
      <div className="file-name">{t(label)}</div>
      <div className="import-line" role="status">
        {one.state === "done" ? counts : one.state === "stopped" ? (one.reason ? why(one.reason.code) : t("import.stopped")) : line}
      </div>
      {!ended && part !== null && (
        <div className="import-bar" aria-hidden><span style={{ ["--part" as string]: `${Math.min(100, Math.round(part * 1000) / 10)}%` }} /></div>
      )}
      {(one.state === "stopped" || one.state === "receiving") && one.filesDone > 0 && <div className="import-line">{counts}</div>}
      <div className="import-buttons">
        {one.failed > 0 && (
          <button className="text-button" onClick={() => openDialog(<FailuresDialog one={one} />)}>{t("import.failedCount", { count: number(one.failed) })}</button>
        )}
        {one.folderId && <button className="text-button" onClick={() => go(folderPath(one.folderId ?? "", about.rootFolderId))}>{t("import.openFolder")}</button>}
        {one.state === "done" && one.sharedAtSource && !one.shared && (
          <button className="text-button" onClick={() => openDialog(<SharesDialog one={one} />)}>{t("import.shares")}</button>
        )}
        {!ended && (sending || one.state !== "receiving" || !one.archives.length) && <button className="text-button" onClick={() => run(stopImport(one.id))}>{t("import.stop")}</button>}
        {cut && !sending && <button className="text-button" onClick={() => picker.current?.click()}>{t("import.chooseAgain")}</button>}
        {one.state === "stopped" && !cut && one.reason?.code !== "archivesGone" && one.reason?.code !== "accountEnded" && (
          <button className="text-button" onClick={() => run(resumeImport(one.id))}>{t("import.resume")}</button>
        )}
        {(ended || (cut && !sending)) && <button className="text-button" onClick={() => run(dismissImport(one.id))}>{one.state === "done" ? t("import.done") : t("import.giveUp")}</button>}
      </div>
      {cut && (
        <input ref={picker} type="file" accept=".zip,application/zip" multiple hidden aria-label={t("import.chooseAgain")}
          onChange={(event) => {
            const files = Array.from(event.target.files ?? []);
            event.target.value = "";
            if (files.length) run(continueImport(one.id, files).then((missing) => missing.length && notify(t("import.notChosen", { names: missing.join(", ") }))));
          }} />
      )}
    </div>
  );
}

/**
 * Whom the items were shared with at the source: the people with the same
 * address here are offered, and nothing is shared until the person says so.
 */
function SharesDialog({ one }: { one: Import }) {
  const { closeDialog, fail } = useDrive();
  const [people, setPeople] = useState<SourcePerson[] | null>(null);
  const [left, setLeft] = useState<ReadonlySet<string>>(new Set());
  useEffect(
    () =>
      void sourcePeople(one.id).then((found) => {
        // Someone who only gave the address is the person's to recognize: not picked for them.
        setLeft(new Set(found.filter((each) => each.match && !each.match.proven).map((each) => each.address ?? "")));
        setPeople(found);
      }, fail),
    [one.id, fail],
  );
  const here = (people ?? []).filter((each) => each.match && !each.match.me && each.address);
  const others = (people ?? []).filter((each) => !each.match);
  const chosen = here.filter((each) => !left.has(each.address ?? ""));
  const name = (each: SourcePerson) =>
    each.type === "anyone" ? t("import.sharedByLink") : each.name && each.address ? `${each.name} (${each.address})` : each.address || t("import.sharedByDomain");
  const share = () => {
    const wanted = Object.fromEntries(chosen.map((each) => [each.address ?? "", each.match?.permissionId ?? ""]));
    shareAgain(one.id, wanted).then(closeDialog, fail);
  };
  return (
    <Dialog
      wide
      title={t("import.sharesTitle")}
      actions={
        <>
          <button className="pill-button" onClick={closeDialog}>{t("dialog.close")}</button>
          <button className="pill-button primary" disabled={!chosen.length} onClick={share}>{t("import.shareAgain")}</button>
        </>
      }
    >
      <p className="dialog-text">{t("import.sharesBody")}</p>
      <ul className="import-failed">
        {here.map((each) => (
          <li key={each.address}>
            <label className="import-person">
              <input type="checkbox" checked={!left.has(each.address ?? "")} onChange={(event) => {
                const next = new Set(left);
                if (event.target.checked) next.delete(each.address ?? "");
                else next.add(each.address ?? "");
                setLeft(next);
              }} />
              <span className="grow">
                {name(each)}
                {each.match && !each.match.proven && <small className="muted">{t("import.unproven", { name: each.match.displayName })}</small>}
              </span>
              <span className="muted">{t("import.sharedItems", { count: number(each.items) })}</span>
            </label>
          </li>
        ))}
      </ul>
      {others.length > 0 && (
        <>
          <p className="dialog-text">{t("import.notHere")}</p>
          <ul className="import-failed">
            {others.map((each) => (
              <li key={`${each.type}:${each.address}`} className="import-person">
                <span className="grow">{name(each)}</span>
                <span className="muted">{t("import.sharedItems", { count: number(each.items) })}</span>
              </li>
            ))}
          </ul>
        </>
      )}
    </Dialog>
  );
}

/** What an import left out, each with why; the whole list saves as a file. */
export function FailuresDialog({ one }: { one: Import }) {
  const { closeDialog, fail } = useDrive();
  const [lines, setLines] = useState<ImportFailure[]>([]);
  const [next, setNext] = useState<string | undefined>("");
  const more = (token: string | undefined) =>
    failures(one.id, token).then((page) => (setLines((now) => [...now, ...page.failures]), setNext(page.nextPageToken)), fail);
  // eslint-disable-next-line react-hooks/exhaustive-deps -- the first page, once
  useEffect(() => void more(undefined), []);
  const save = async () => {
    const response = await fetchSignedIn(failuresFile(one.id));
    if (!response.ok) await answer(response);
    saveBlob(await response.blob(), t("import.failuresFile"));
  };
  return (
    <Dialog
      wide
      title={t("import.failedTitle", { count: number(one.failed) })}
      actions={
        <>
          <button className="pill-button" onClick={() => void save().catch(fail)}>{t("import.saveFailures")}</button>
          <button className="pill-button primary" onClick={closeDialog}>{t("dialog.close")}</button>
        </>
      }
    >
      <ul className="import-failed">
        {lines.map((line) => (
          <li key={`${line.path}:${line.reason}`}>
            <div className="import-path">{line.path}{line.count > 1 && <span className="muted"> · {t("import.files", { count: number(line.count) })}</span>}</div>
            <div className="muted">{why(line.reason)}</div>
          </li>
        ))}
      </ul>
      {next && <button className="text-button" onClick={() => void more(next)}>{t("import.more")}</button>}
    </Dialog>
  );
}
