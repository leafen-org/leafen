// The exports made of the workspace, the latest first: when each was asked for,
// by whom, of which days, how far one being made is, and its file while it is
// kept.
import { useEffect, useRef } from "react";

import { callMethod, list } from "./adminCalls";
import { useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { sizeWords } from "../sizeWords";
import { unheard } from "../unheard";
import { useRead } from "../useRead";
import type { AdminShared } from "./AdminPage";

type Made = {
  id: string; status: "running" | "ready" | "failed" | "expired"; scheduled: boolean; user: string; from: number; to: number;
  messages: number; size: number; date_created: number; download_url: string;
};

/** The list; `asked` counts the exports asked for on this page, each read at
 * once, and `onRunning` hears whether one is being made. */
export function ExportsMade(props: AdminShared & { asked: number; onRunning: (running: boolean) => void }) {
  const { t, names } = props;
  const read = useRead<Made>("exports", async () => {
    const answer = await callMethod("admin.export.list");
    return answer.ok ? { items: list<Made>(answer, "exports") ?? [], next: "" } : { why: answer.error };
  });
  const reload = useRef(read.reload);
  reload.current = read.reload;
  useEffect(() => void (props.asked > 0 && reload.current()), [props.asked]);
  useLive((event) => {
    if (event.type === "export_changed" || unheard(event, /^export_changed$/)) read.reload();
  });
  const running = read.items.some((one) => one.status === "running");
  useEffect(() => props.onRunning(running), [running]);
  const at = (seconds: number, how: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(props.language, how).format(new Date(seconds * 1000));
  const day = (seconds: number) => at(seconds, { dateStyle: "medium" });
  // The last day it covers, where it ends at a day's start.
  const span = (one: Made) => (one.from || one.to ? `${one.from ? day(one.from) : ""} – ${day((one.to || one.date_created) - (one.to ? 1 : 0))}` : t("exportAll"));
  if (read.known && read.items.length === 0 && !read.why) return null;
  return (
    <section className="m-app-part m-exports-made">
      <h2>{t("exportsMade")}</h2>
      <p className="m-dim">{t("exportsMadeHelp")}</p>
      <div className="m-admin-table">
        <table>
          <thead><tr><th>{t("exportBegun")}</th><th>{t("exportKind")}</th><th>{t("exportRange")}</th><th>{t("exportState")}</th></tr></thead>
          <tbody>
            {read.items.map((one) => (
              <tr key={one.id}>
                <td>{at(one.date_created, { dateStyle: "medium", timeStyle: "short" })}</td>
                <td>{t(one.scheduled ? "exportKindScheduled" : "exportKindAsked", { name: names[one.user] ?? "" })}</td>
                <td>{span(one)}</td>
                <td aria-live="polite">
                  {one.status === "running" ? t("exportMaking", { count: one.messages })
                    : one.status === "ready" ? <a className="m-outline m-small" href={one.download_url} download>{t("exportDownload", { size: sizeWords(one.size) })}</a>
                      : t(one.status === "failed" ? "exportFailed" : "exportExpired")}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        <ReadEnd t={t} read={read} words={t("exportsMadeFailed")} />
      </div>
    </section>
  );
}
