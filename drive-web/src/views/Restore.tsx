// Restoring file versions across My Drive, as the original's page: the last
// 25 days with how many changes each had, opened to the changes one by one;
// a day or a change picked draws the line the drive goes back to, all above
// it covered as what will be undone.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { openPlace } from "../shell/openPlace";
import { useEffect, useMemo, useState } from "react";
import { api, type Change } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { ListEnd, usePages } from "../files/pages";
import { formatDate, formatSeconds, kindOf } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { guideUrl } from "../shell/guide";
import { useDrive } from "../state";

const DAYS = 25;

type Day = { from: string; until: string };

/** The last days as the person's calendar cuts them, today first. */
function lastDays(now: Date): Day[] {
  const start = (back: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() - back);
  return Array.from({ length: DAYS }, (_, back) => ({ from: start(back).toISOString(), until: back ? start(back - 1).toISOString() : new Date(now.getTime() + 1).toISOString() }));
}

export function Restore() {
  const { tick, fail, openDialog, notify, refresh } = useDrive();
  const days = useMemo(() => lastDays(new Date()), [tick]); // eslint-disable-line react-hooks/exhaustive-deps
  const [counts, setCounts] = useState<number[] | null>(null);
  const [open, setOpen] = useState<Set<string>>(new Set());
  const [cut, setCut] = useState<string | null>(null);
  useEffect(() => {
    let live = true;
    api.changeCounts([days[0].until, ...days.map((day) => day.from)]).then((answer) => live && setCounts(answer.counts), fail);
    return () => {
      live = false;
    };
  }, [days, fail]);
  const toggle = (day: Day) => {
    const next = new Set(open);
    if (next.has(day.from)) next.delete(day.from);
    else next.add(day.from);
    setOpen(next);
  };
  const restore = (time: string) =>
    api.restoreTo(time).then((answer) => {
      setCut(null);
      refresh();
      notify(
        [t("rewind.done", { count: answer.restored }), answer.locked ? t("rewind.locked", { count: answer.locked }) : ""].filter(Boolean).join(" "),
        answer.restored ? [{ label: t("toast.undo"), run: () => void api.restoreTo(answer.undoTime).then(refresh, fail) }] : undefined,
      );
    }, fail);
  return (
    <main className="rewind">
      <div className="rewind-body">
        <h1>{t("rewind.title")}</h1>
        {/* As the original's: a way to read about restoring, and the page on getting deleted files back. */}
        <p>
          {t("rewind.about")}{" "}
          <a href={guideUrl("trash")} target="_blank" rel="noreferrer">{t("rewind.learnMore")}</a>
          <br />
          {t("rewind.deleted")}{" "}
          <a href={guideUrl("trash")} target="_blank" rel="noreferrer">{t("rewind.recoverPage")}</a>
          {t("rewind.recoverAfter")}
        </p>
        <h2>{t("rewind.pick")}</h2>
        <p>{t("rewind.pickAbout")}</p>
        <div className="rewind-days">
          {days.map((day, index) => {
            const shown = open.has(day.from);
            return (
              <section key={day.from}>
                <div className={`rewind-day${cut !== null && cut <= day.from ? " undone" : cut !== null && cut < day.until ? " begun" : ""}`}>
                  <button className={`icon-button small rewind-arrow${shown ? " open" : ""}`} aria-expanded={shown} aria-label={t(shown ? "nav.collapse" : "nav.expand", { name: formatDate(day.from) })} onClick={() => toggle(day)}>
                    <Icon name="right" size={20} />
                  </button>
                  <button className="rewind-pick" aria-pressed={cut === day.from} onClick={() => setCut(day.from)}>
                    {t("rewind.day", { day: formatDate(day.from), count: counts?.[index] ?? "…" })}
                  </button>
                </div>
                {shown && <Changes day={day} cut={cut} onCut={setCut} />}
                {cut === day.from && <CutLine time={cut} />}
              </section>
            );
          })}
        </div>
      </div>
      <div className="rewind-actions">
        <button className="text-button" onClick={() => window.history.back()}>
          {t("dialog.cancel")}
        </button>
        <button className="pill-button primary" disabled={cut === null} onClick={() => cut && openDialog(<RestoreDialog time={cut} onRestore={() => restore(cut)} />)}>
          {t("rewind.restore")}
        </button>
      </div>
    </main>
  );
}

const CutLine = ({ time }: { time: string }) => (
  <div className="rewind-line" role="status">
    <span>{`${formatSeconds(time)}, ${formatDate(time)}`}</span>
  </div>
);

/** A day's changes: each, pressed, is the first to be undone. */
function Changes({ day, cut, onCut }: { day: Day; cut: string | null; onCut: (time: string) => void }) {
  const { tick, fail } = useDrive();
  const { items, more } = usePages<Change>(
    (token) => api.changes(day.from, day.until, token).then((answer) => ({ items: answer.changes, next: answer.nextPageToken })),
    day.from, tick, fail,
  );
  if (items === null) return <p className="muted pad">{t("app.loading")}</p>;
  return (
    <>
      {items.map((change) => (
        <div key={change.revisionId}>
          <div className={`rewind-change${cut !== null && change.time >= cut ? " undone" : ""}`}>
            <button className="rewind-pick" aria-pressed={cut === change.time} onClick={() => onCut(change.time)}>
              <span className="rewind-time">{formatSeconds(change.time)}</span>
              <span className="rewind-file">
                <KindIcon kind={kindOf(change.file.mimeType)} size={16} />
                <span className="file-name">
                  {t("rewind.change", { file: fileNameInLine(change.file.name), who: change.user.me ? t("activity.you") : t("activity.someone", { name: change.user.displayName || change.user.emailAddress }) })}
                </span>
              </span>
            </button>
            <button className="icon-button small" aria-label={t("rewind.preview", { name: fileNameInLine(change.file.name) })} onClick={() => openPlace(`/drive/file/d/${change.file.id}/view`)}>
              <Icon name="eye" size={18} />
            </button>
          </div>
          {cut === change.time && cut !== day.from && <CutLine time={cut} />}
        </div>
      ))}
      <ListEnd more={more} />
    </>
  );
}

function RestoreDialog({ time, onRestore }: { time: string; onRestore: () => Promise<void> }) {
  const { closeDialog } = useDrive();
  const [busy, setBusy] = useState(false);
  return (
    <Dialog
      title={t("rewind.confirmTitle")}
      actions={
        <>
          <button className="text-button" disabled={busy} onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className="text-button primary" disabled={busy} onClick={() => (setBusy(true), void onRestore().finally(closeDialog))}>
            {t(busy ? "rewind.going" : "rewind.restore")}
          </button>
        </>
      }
    >
      <p className="dialog-text">{t("rewind.confirmBody", { time: `${formatDate(time)} ${formatSeconds(time)}` })}</p>
    </Dialog>
  );
}
