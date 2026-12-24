// One of the organization's moves from another drive: its lines, each with
// how far it is and the press that brings it — its ZIPs, sent from this
// window, or by an administrator's agent —, what was left out and why, the
// sharing made again by who is who, and the report to keep.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useCallback, useEffect, useRef, useState } from "react";
import { Dialog } from "../dialogs/Dialog";
import { continueImport, resumeImport, sendArchives, stopImport, useImports } from "../files/imports";
import { saveBlob } from "../files/keeping";
import { formatSize } from "../format";
import { t, type MessageKey } from "../i18n";
import { go } from "../router";
import { FailuresDialog, why } from "../shell/Imports";
import { useDrive } from "../state";
import { migrationsApi, pairsOf, type MigrationDetail, type MigrationLine } from "./migrationsApi";
import { counted, PairTable, sourceNames, stateWords, tableOf } from "./Migrations";
import { SettingsForm } from "./MigrationSteps";
import { addressOf, Crumbs } from "./parts";
import { failed, type ScreenProps } from "./useAdmin";
import { listed } from "../i18n/joined";

const lineStates: Record<MigrationLine["state"], MessageKey> = {
  notStarted: "migration.state.notStarted", receiving: "migration.line.receiving", waiting: "migration.line.waiting", running: "migration.state.running",
  stopped: "migration.line.stopped", done: "migration.state.done",
};
const goes = (line: MigrationLine) => line.state === "receiving" || line.state === "waiting" || line.state === "running";

export function MigrationPage({ id, notify }: ScreenProps & { id: string }) {
  const { openDialog } = useDrive();
  const [one, setOne] = useState<MigrationDetail | null>(null);
  const [asking, setAsking] = useState<"share" | "people" | "settings" | "remove" | null>(null);
  const load = useCallback(() => migrationsApi.get(id).then(setOne, failed(notify)), [id, notify]);
  useEffect(() => void load(), [load]);
  const going = one?.lines.some(goes) ?? false;
  useEffect(() => {
    if (!going) return;
    const turn = window.setInterval(() => void load(), 2000);
    return () => window.clearInterval(turn);
  }, [going, load]);
  const run = (work: Promise<unknown>) => void work.then(() => (setAsking(null), load()), failed(notify));
  if (!one) return <Crumbs steps={[{ name: t("admin.nav.data") }, { name: t("admin.nav.importExport") }, { path: "data/migration", name: t("migration.title") }]} />;
  const report = () => void migrationsApi.report(id).then((file) => saveBlob(file, `${one.name}.csv`), failed(notify));
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.data") }, { name: t("admin.nav.importExport") }, { path: "data/migration", name: t("migration.title") }, { name: one.name }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{one.name}</h2>
            <button className="ac-link" onClick={report}>{t("migration.report")}</button>
            {one.sharedAtSource && <button className="ac-link" onClick={() => setAsking("share")}>{t("migration.share")}</button>}
            <button className="ac-link" onClick={() => setAsking("people")}>{t("migration.people")}</button>
            <button className="ac-link" onClick={() => setAsking("settings")}>{t("migration.settings")}</button>
            <button className="ac-link" onClick={() => setAsking("remove")}>{t("migration.remove")}</button>
          </header>
          <p className="ac-migration-about">
            {[
              sourceNames[one.source], t(stateWords[one.state]), t("migration.made.lines", { done: one.lineCount.done, count: one.lineCount.all }),
              t("migration.made.files", { count: one.filesDone, size: formatSize(one.bytes) }), t("migration.made.left", { count: one.failed }),
            ].join(" · ")}
          </p>
          <table className="ac-table">
            <thead><tr><th className="number">{t("migration.number")}</th><th>{t("migration.from")}</th><th>{t("migration.to")}</th><th>{t("migration.state")}</th>
              <th className="number">{t("migration.files")}</th><th className="number">{t("migration.leftOut")}</th><th /></tr></thead>
            <tbody>
              {one.lines.map((line) => (
                <Line key={line.line} migration={id} line={line} notify={notify} changed={load}
                  showLeft={() => line.import && openDialog(<FailuresDialog one={line.import} />)} />
              ))}
            </tbody>
          </table>
        </section>
      </div>
      {asking === "people" && <People one={one} onClose={() => setAsking(null)} onSave={(people) => run(migrationsApi.setPeople(id, people))} />}
      {asking === "settings" && (
        <Dialog wide title={t("migration.step4.title")} onClose={() => setAsking(null)}>
          <SettingsForm value={one.settings ?? {}} onSave={(settings) => run(migrationsApi.setSettings(id, settings))} onClose={() => setAsking(null)} />
        </Dialog>
      )}
      {asking === "share" && <ShareAgain one={one} onClose={() => setAsking(null)} onPeople={() => setAsking("people")} onShare={(links, all) => run(migrationsApi.share(id, links, all))} />}
      {asking === "remove" && (
        <Dialog title={t("migration.removeTitle")} onClose={() => setAsking(null)} actions={
          <>
            <button className="text-button" onClick={() => setAsking(null)}>{t("admin.cancel")}</button>
            <button className="text-button primary" onClick={() => void migrationsApi.remove(id).then(() => go(addressOf("data/migration"), true), failed(notify))}>{t("migration.remove")}</button>
          </>
        }>
          <p>{t("migration.removeBody")}</p>
        </Dialog>
      )}
    </>
  );
}

function Line({ migration, line, notify, changed, showLeft }: {
  migration: string; line: MigrationLine; notify: ScreenProps["notify"]; changed: () => Promise<unknown>; showLeft: () => void;
}) {
  const { sending } = useImports();
  const picker = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const brought = line.import;
  const now = brought && sending.get(brought.id);
  // Its window was closed while it sent: the same ZIPs are chosen again.
  const cut = line.state === "receiving" && !now && Boolean(brought?.archives.some((archive) => archive.uploadPath));
  const run = (work: Promise<unknown>) => {
    setBusy(true);
    void work.then(changed, failed(notify)).finally(() => setBusy(false));
  };
  const chosen = (files: File[]) => {
    if (!files.length) return;
    run(cut && brought
      ? continueImport(brought.id, files).then((missing) => missing.length && notify(t("import.notChosen", { names: listed(missing) })))
      : migrationsApi.start(migration, line.line, files).then((started) => void sendArchives(started, files).then(changed)));
  };
  const said = brought?.state === "stopped" && brought.reason ? why(brought.reason.code)
    : now ? t(now.waiting ? "import.uploadWaits" : "import.uploading", { name: fileNameInLine(now.archive), sent: formatSize(now.sent), size: formatSize(brought.archives.find((each) => each.name === now.archive)?.size) })
    : cut ? t("import.uploadCut")
    : brought && goes(line) && brought.files > 0 ? t("import.progress", { done: brought.filesDone, of: brought.files, count: brought.files }) : "";
  return (
    <tr>
      <td className="number">{counted(line.line)}</td>
      <td>{line.source}</td>
      <td>{line.target}<div className="muted small">{t(line.targetType === "user" ? "migration.toMyDrive" : "migration.toSharedDrive")}</div></td>
      <td>{t(lineStates[line.state])}{said && <div className="muted small ac-wrap">{said}</div>}</td>
      <td className="number">{brought ? `${counted(brought.filesDone)} · ${formatSize(brought.bytesDone)}` : ""}</td>
      <td className="number">{brought && brought.failed > 0 ? <button className="ac-link" onClick={showLeft}>{counted(brought.failed)}</button> : brought ? "0" : ""}</td>
      <td className="ac-row-acts">
        <input ref={picker} type="file" accept=".zip,application/zip" multiple hidden onChange={(event) => {
          const files = [...(event.target.files ?? [])];
          event.target.value = "";
          chosen(files);
        }} />
        {(!goes(line) || cut) && (
          <button className="text-button" disabled={busy} onClick={() => picker.current?.click()}>
            {t(cut ? "import.chooseAgain" : line.state === "done" ? "migration.bringAgain" : "migration.bring")}
          </button>
        )}
        {brought && goes(line) && <button className="text-button" disabled={busy} onClick={() => run(stopImport(brought.id))}>{t("import.stop")}</button>}
        {brought?.state === "stopped" && <button className="text-button" disabled={busy} onClick={() => run(resumeImport(brought.id))}>{t("import.resume")}</button>}
      </td>
    </tr>
  );
}

/** Who the people at the source are here. */
function People({ one, onClose, onSave }: { one: MigrationDetail; onClose: () => void; onSave: (people: Record<string, string>) => void }) {
  // The lines say it of those whose files move.
  const known = Object.entries(one.people).length
    ? Object.entries(one.people).map(([source, target]) => ({ source, target }))
    : one.lines.filter((line) => line.targetType === "user" && line.source.includes("@")).map(({ source, target }) => ({ source, target }));
  const [table, setTable] = useState(() => tableOf(known));
  return (
    <Dialog wide title={t("migration.people")} onClose={onClose} actions={
      <>
        <button className="text-button" onClick={onClose}>{t("admin.cancel")}</button>
        <button className="text-button primary" onClick={() => onSave(Object.fromEntries(pairsOf(table).filter((pair) => pair.target).map((pair) => [pair.source, pair.target])))}>{t("admin.save")}</button>
      </>
    }>
      <PairTable label={t("migration.peopleTable")} body={t("migration.peopleBody")} value={table} onChange={setTable} />
    </Dialog>
  );
}

/** Sharing the items that came again as they were, by who is who; links and the whole organization only where asked. */
function ShareAgain({ one, onClose, onPeople, onShare }: { one: MigrationDetail; onClose: () => void; onPeople: () => void; onShare: (links: boolean, organization: boolean) => void }) {
  const [links, setLinks] = useState(false);
  const [organization, setOrganization] = useState(false);
  return (
    <Dialog title={t("migration.share")} onClose={onClose} actions={
      <>
        <button className="text-button" onClick={onClose}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!one.peopleKnown && !links && !organization} onClick={() => onShare(links, organization)}>{t("migration.shareNow")}</button>
      </>
    }>
      <div className="ac-form">
        <p>{t("migration.shareBody", { count: one.peopleKnown })} <button className="ac-link" onClick={onPeople}>{t("migration.people")}</button></p>
        <label className="ac-choice"><input type="checkbox" checked={links} onChange={(event) => setLinks(event.target.checked)} />{t("migration.shareLinks")}</label>
        <label className="ac-choice"><input type="checkbox" checked={organization} onChange={(event) => setOrganization(event.target.checked)} />{t("migration.shareAll")}</label>
      </div>
    </Dialog>
  );
}
