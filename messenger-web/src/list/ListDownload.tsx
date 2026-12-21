// A list's ⋮ › "다운로드", as Slack's window: its items put away taken too or
// not, its items' threads and their files too or not — which a CSV has no
// room for, so it waits for JSON then —, then JSON or CSV: the file the
// server writes, downloaded.
import { useState } from "react";
import { fileNameInLine } from "@leafen/shared-web/fileNames";

import { acted } from "../act";
import { Over } from "../Confirm";
import * as I from "../icons";
import { useList } from "./Cell";
import "./listDownload.css";

export function ListDownload(props: { id: string; title: string; onClose: () => void }) {
  const { t } = useList();
  const [archived, setArchived] = useState(false);
  const [threads, setThreads] = useState(false);
  const [files, setFiles] = useState(false);
  const [busy, setBusy] = useState(false);
  const get = async (format: "json" | "csv") => {
    setBusy(true);
    const asked = {
      list_id: props.id,
      format,
      ...(archived ? { include_archived: "true" } : {}),
      ...(threads && format === "json" ? { include_threads: "true" } : {}),
      ...(files && format === "json" ? { include_attachments: "true" } : {}),
    };
    const started = await acted("slackLists.download.start", asked);
    const ready = started.ok ? await acted("slackLists.download.get", { ...asked, job_id: String(started.job_id) }) : null;
    setBusy(false);
    if (!ready?.ok) return;
    props.onClose();
    window.location.assign(String(ready.download_url));
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-list-download" role="dialog" aria-label={t("listDownloadTitle", { name: props.title || t("untitledList") })} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("listDownloadTitle", { name: fileNameInLine(props.title ?? "") || t("untitledList") })}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
        </div>
        {([[archived, setArchived, "includeArchivedItems"], [threads, setThreads, "includeThreads"], [files, setFiles, "includeAttachments"]] as const).map(([on, set, words]) => (
          <label key={words} className="m-list-download-switch">
            <input type="checkbox" role="switch" checked={on} onChange={(event) => set(event.target.checked)} />
            <span>{t(words)}</span>
          </label>
        ))}
        <p className="m-list-download-note">{t("threadsNeedJson")}</p>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={busy} onClick={() => void get("json")}>{t("downloadJson")}</button>
          <button type="button" className="m-green" disabled={busy || threads || files} onClick={() => void get("csv")}>{t("downloadCsvButton")}</button>
        </div>
      </div>
    </Over>
  );
}
