// The default template a unit's or a group's presentations have: a file the
// administrator chooses, of which people see a copy — shown here with the
// file itself, and synced once the file has changed since.
import { useMemo, useState } from "react";
import { api, quoted, type DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { openEditor } from "../files/editors";
import { ListEnd, usePages } from "../files/pages";
import { t } from "../i18n";
import { KindIcon } from "../icons";
import { defaultTemplates, type DefaultTemplate } from "./adminApi";
import { failed, type AdminData, type Notify, type Reload } from "./useAdmin";

const presentationType = "application/vnd.openxmlformats-officedocument.presentationml.presentation";

const show = (id: string, name: string) => openEditor({ id, name, mimeType: presentationType } as DriveFile);

export function DefaultTemplateField({ data, value, off, change, reload, notify }: {
  data: AdminData; value: string; off?: boolean; change: (id: string) => void; reload: Reload; notify: Notify;
}) {
  const [picking, setPicking] = useState(false);
  const [busy, setBusy] = useState(false);
  const chosen = data.defaultTemplates.find((template) => template.id === value);
  const run = (work: Promise<DefaultTemplate>, then: (template: DefaultTemplate) => void) => {
    setBusy(true);
    void work.then((template) => (then(template), reload("defaultTemplates")), failed(notify)).finally(() => setBusy(false));
  };
  return (
    <div className="ac-field">
      {chosen ? (
        <>
          <span className="ac-template"><KindIcon kind="powerpoint" size={20} /><span className="grow">{chosen.name}</span></span>
          {chosen.changedSince && <p className="ac-choice-body">{t("admin.defaultTemplate.changed")}</p>}
          {!chosen.source && <p className="ac-choice-body">{t("admin.defaultTemplate.sourceGone")}</p>}
          <span>
            {chosen.source && <button className="text-button" onClick={() => show(chosen.source!.id, chosen.source!.name)}>{t("admin.defaultTemplate.source")}</button>}
            <button className="text-button" onClick={() => show(chosen.fileId, chosen.name)}>{t("admin.defaultTemplate.published")}</button>
            {chosen.changedSince && (
              <button className="text-button" disabled={off || busy} onClick={() => run(defaultTemplates.sync(chosen.id), () => notify(t("admin.defaultTemplate.synced")))}>{t("admin.defaultTemplate.sync")}</button>
            )}
            <button className="text-button" disabled={off || busy} onClick={() => setPicking(true)}>{t("admin.defaultTemplate.replace")}</button>
            <button className="text-button" disabled={off || busy} onClick={() => change("")}>{t("admin.templates.remove")}</button>
          </span>
        </>
      ) : (
        <span><button className="text-button" disabled={off || busy} onClick={() => setPicking(true)}>{t("admin.defaultTemplate.add")}</button></span>
      )}
      {picking && (
        <PickPresentation close={() => setPicking(false)} notify={notify} onPick={(file) => {
          setPicking(false);
          run(defaultTemplates.publish(file.id), (template) => change(template.id));
        }} />
      )}
    </div>
  );
}

/** The PowerPoint files the administrator may change, the last worked on first, or those a word is in the name of. */
function PickPresentation({ close, onPick, notify }: { close: () => void; onPick: (file: DriveFile) => void; notify: Notify }) {
  const [word, setWord] = useState("");
  const [picked, setPicked] = useState<DriveFile | null>(null);
  const named = word.trim();
  const fail = useMemo(() => failed(notify), [notify]);
  const q = `mimeType = ${quoted(presentationType)} and trashed = false${named ? ` and name contains ${quoted(named)}` : ""}`;
  const { items, more } = usePages((token) => api.list(q, named ? "name" : "modifiedByMeTime desc", token).then((answer) => ({ items: answer.files, next: answer.nextPageToken })), q, 0, fail);
  const files = items?.filter((file) => file.capabilities?.canEdit) ?? null;
  return (
    <Dialog wide title={t("admin.defaultTemplate.add")} onClose={close} actions={
      <>
        <span className="grow" />
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!picked} onClick={() => picked && onPick(picked)}>{t("admin.templates.add")}</button>
      </>
    }>
      <p className="muted">{t("admin.defaultTemplate.pickBody")}</p>
      <input autoFocus className="ac-template-search" type="search" value={word} onChange={(event) => (setWord(event.target.value), setPicked(null))}
        aria-label={t("admin.defaultTemplate.search")} placeholder={t("admin.defaultTemplate.search")} />
      <div className="picker-list" role="listbox" aria-label={t("admin.defaultTemplate.add")}>
        {files === null && <div className="muted pad">{t("app.loading")}</div>}
        {files?.length === 0 && <div className="muted pad">{t("admin.defaultTemplate.noFiles")}</div>}
        {files?.map((file) => (
          <button key={file.id} role="option" aria-selected={picked?.id === file.id} className={`picker-row${picked?.id === file.id ? " selected" : ""}`}
            onClick={() => setPicked(file)} onDoubleClick={() => onPick(file)}>
            <KindIcon kind="powerpoint" />
            <span className="grow">{file.name}</span>
          </button>
        ))}
        {files && <ListEnd more={more} />}
      </div>
    </Dialog>
  );
}
