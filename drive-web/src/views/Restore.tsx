// Restoring file versions across the drive: the last 25 days with how many
// changes each had that the person may take back — theirs, and others' to
// their own files —, opened to the changes one by one — to a
// file's content, or its name, the name before struck through; a day or a
// change picked draws the line the drive goes back to, all above it covered
// as what will be undone. Restoring asks first, with how many files go back
// (RestoreDialog.tsx); while one is under way the page says so in the list's
// place, in every window of the person's, and the list is back once it ends.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { openPlace } from "../shell/openPlace";
import { useEffect, useMemo, useState } from "react";
import { api, ApiError, type Change } from "../api";
import { ListEnd, usePages } from "../files/pages";
import { formatDate, formatSeconds, formatTime, kindOf } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { go } from "../router";
import { guideUrl } from "../shell/guide";
import { useTabTitle } from "../shell/tabTitle";
import { useDrive } from "../state";
import { RestoreDialog } from "./RestoreDialog";
import { restoredSaid } from "./restoredSaid";

const DAYS = 25;
/** How often a page that shows a restore under way asks whether it ended. */
const ASK_AGAIN = 2000;
/** The restore under way was asked for in this window, on whatever page it is since: its answer says what came of it. */
let askedHere = false;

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
  // When the restore under way was asked for, here or in another window.
  const [going, setGoing] = useState<string | null>(null);
  useTabTitle(t("gear.restore"));
  useEffect(() => {
    let live = true;
    api.changeCounts([days[0].until, ...days.map((day) => day.from)]).then((answer) => {
      if (!live) return;
      setCounts(answer.counts);
      setGoing(answer.restoring ?? null);
    }, fail);
    return () => {
      live = false;
    };
  }, [days, fail]);
  // While one is under way, only whether it still is: a span of no length counts nothing. As it ends the list is read
  // again, and a window that only watched it says so, with what came of it on the Activity page.
  useEffect(() => {
    if (!going) return;
    const now = new Date().toISOString();
    const ask = () => api.changeCounts([now, now]).then((answer) => {
      if (answer.restoring || !asking) return;
      window.clearInterval(asking);
      asking = 0;
      refresh();
      if (!askedHere) notify(t("rewind.ended"), [{ label: t("nav.activity"), run: () => go("/drive/activity") }]);
    }, () => undefined);
    let asking = window.setInterval(() => void ask(), ASK_AGAIN);
    return () => {
      window.clearInterval(asking);
      asking = 0;
    };
  }, [going, refresh, notify]);
  const toggle = (day: Day) => {
    const next = new Set(open);
    if (next.has(day.from)) next.delete(day.from);
    else next.add(day.from);
    setOpen(next);
  };
  const restore = (time: string) => {
    setGoing(new Date().toISOString());
    askedHere = true;
    // Its end is told wherever the person is by then; the page reads its list again with it.
    api.restoreTo(time).then(
      (answer) => {
        askedHere = false;
        setCut(null);
        setGoing(null);
        refresh();
        notify(
          restoredSaid(answer),
          answer.restored ? [{ label: t("toast.undo"), run: () => void api.restoreTo(answer.undoTime).then(refresh, fail) }] : undefined,
        );
      },
      (error: unknown) => {
        askedHere = false;
        // One is under way from another window: what the page shows is read again, and says so.
        if (!(error instanceof ApiError && error.reason === "restoreUnderWay")) setGoing(null);
        refresh();
        fail(error);
      },
    );
  };
  if (going) return <UnderWay since={going} onLeave={() => go("/drive/home")} />;
  return (
    <main className="rewind">
      <div className="rewind-body">
        <h1>{t("rewind.driveTitle")}</h1>
        {/* A way to read about restoring, and the page on getting deleted files back. */}
        <p>
          {t("rewind.about")}{" "}
          <a href={guideUrl("going-back-to-an-earlier-time")} target="_blank" rel="noreferrer">{t("rewind.learnMore")}</a>
          <br />
          {sentencePlaces({ page: <a href={guideUrl("trash")} target="_blank" rel="noreferrer">{t("rewind.recoverPage")}</a> }, (at) => t("rewind.deletedGuide", at))}
        </p>
        <h2>{t("rewind.pick")}</h2>
        <p>{t("rewind.pickSince")}</p>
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
        <div key={`${change.time}|${change.file.id}|${change.revisionId}`}>
          <div className={`rewind-change${cut !== null && change.time >= cut ? " undone" : ""}`}>
            <button className="rewind-pick" aria-pressed={cut === change.time} onClick={() => onCut(change.time)}>
              <span className="rewind-time">{formatSeconds(change.time)}</span>
              <span className="rewind-file">
                <KindIcon kind={kindOf(change.file.mimeType)} size={16} />
                <ChangeWords change={change} />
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

/** What a change was: the file under its name then, and who changed it — or renamed it, the name before struck through. */
function ChangeWords({ change }: { change: Change }) {
  const { me } = change.user, who = change.user.displayName || change.user.emailAddress;
  if (!change.renamedFrom) return <span className="file-name">{t(me ? "rewind.changeMine" : "rewind.change", { file: fileNameInLine(change.file.name), who })}</span>;
  return (
    <span className="file-name">
      {fileNameInLine(change.file.name)} <s className="rewind-was">{fileNameInLine(change.renamedFrom)}</s> {t(me ? "rewind.renamedMine" : "rewind.renamed", { who })}
    </span>
  );
}

/** In the list's place while files go back: since when, and the way on to the drive, which doesn't stop it. */
function UnderWay({ since, onLeave }: { since: string; onLeave: () => void }) {
  return (
    <main className="rewind rewind-going" role="status">
      <h1>{t("rewind.underWay")}</h1>
      <p className="rewind-going-about">{t("rewind.underWayNote")}</p>
      <p>{t("rewind.leaveAlone")}</p>
      <p>{t("rewind.startedAt", { time: `${formatDate(since)} ${formatTime(since)}` })}</p>
      <button autoFocus className="pill-button primary" onClick={onLeave}>
        {t("rewind.toDrive")}
      </button>
    </main>
  );
}
