// The two dialogs comments open: people named who can't open the file yet,
// and which comments on the file the person is told of.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { Fragment, useEffect, useState } from "react";
import { api, type DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { initials } from "../format";
import { t } from "../i18n";
import { openTo, useWider } from "../share/accessChecker";
import { roleName } from "../share/roles";
import { whoIs } from "../share/sharing";
import { useDrive } from "../state";
import { previewApi, type CommentLevel } from "./previewApi";

const roles = ["reader", "commenter", "writer"] as const;
type Role = (typeof roles)[number];

/** Asks how people a comment names get to the file: true once the comment may go, false to go back to it. */
export function AccessForNamed({ file, people, onAnswer }: { file: DriveFile; people: string[]; onAnswer: (go: boolean) => void }) {
  const { closeDialog, fail, refresh } = useDrive();
  const [choice, setChoice] = useState<"people" | "audience" | "anyone" | "none">("people");
  const wider = useWider(file);
  const [role, setRole] = useState<Role>("commenter");
  const [wide, setWide] = useState<Role>("commenter");
  const [busy, setBusy] = useState(false);
  const leave = (go: boolean) => {
    closeDialog();
    onAnswer(go);
  };
  const send = async () => {
    setBusy(true);
    try {
      if (choice === "people") {
        // The comment tells them itself.
        for (const address of people) await api.share(file.id, { type: "user", role, emailAddress: await whoIs(address) }, { sendNotificationEmail: false });
      } else if (choice !== "none") await openTo(file, choice === "audience" ? wider.audience : null, wide);
      if (choice !== "none") refresh();
      leave(true);
    } catch (error) {
      fail(error);
      setBusy(false);
    }
  };
  const pick = (value: Role, set: (role: Role) => void, on: boolean) => (
    <select className="text-field" value={value} disabled={!on} aria-label={t("comment.role")} onChange={(event) => set(event.target.value as Role)}>
      {roles.map((one) => (
        <option key={one} value={one}>
          {roleName(one)}
        </option>
      ))}
    </select>
  );
  return (
    <Dialog
      title={t("comment.accessTitle", { name: fileNameInLine(file.name) })}
      onClose={() => leave(false)}
      actions={
        <>
          <button className="text-button" onClick={() => leave(false)}>
            {t("dialog.cancel")}
          </button>
          <button className="text-button primary" disabled={busy} onClick={() => void send()}>
            {t("comment.comment")}
          </button>
        </>
      }
    >
      <div className="pv-access" role="radiogroup">
        <label>
          <input type="radio" name="access" autoFocus checked={choice === "people"} onChange={() => setChoice("people")} />
          {t("comment.shareWithOthers")}
        </label>
        <div className="pv-access-more">
          {people.map((person) => (
            <span key={person} className="person-chip">
              <span className="avatar">{initials(person)}</span>
              {person}
            </span>
          ))}
          {pick(role, setRole, choice === "people")}
        </div>
        {(["audience", "anyone"] as const).filter((way) => wider[way]).map((way) => (
          <Fragment key={way}>
            <label>
              <input type="radio" name="access" checked={choice === way} onChange={() => setChoice(way)} />
              {way === "audience" ? t("comment.shareWithOrganization", { name: wider.name }) : t("share.openToAnyone")}
            </label>
            <div className="pv-access-more">{pick(wide, setWide, choice === way)}</div>
          </Fragment>
        ))}
        <label>
          <input type="radio" name="access" checked={choice === "none"} onChange={() => setChoice("none")} />
          {t("comment.withoutAccess")}
        </label>
      </div>
    </Dialog>
  );
}

const levels: [CommentLevel, Parameters<typeof t>[0]][] = [
  ["all", "comment.levelAll"],
  ["mine", "comment.levelMine"],
  ["none", "comment.levelNone"],
];

export function CommentNotices({ file }: { file: DriveFile }) {
  const { closeDialog, fail } = useDrive();
  const [was, setWas] = useState<CommentLevel | null>(null);
  const [level, setLevel] = useState<CommentLevel | null>(null);
  useEffect(() => {
    let live = true;
    previewApi.commentLevel(file.id).then((answer) => live && (setWas(answer.level), setLevel(answer.level)), (error: unknown) => live && (fail(error), closeDialog()));
    return () => {
      live = false;
    };
  }, [file.id, fail, closeDialog]);
  return (
    <Dialog
      title={t("comment.noticesTitle")}
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className="text-button primary" disabled={!level || level === was} onClick={() => level && void previewApi.setCommentLevel(file.id, level).then(closeDialog, fail)}>
            {t("dialog.ok")}
          </button>
        </>
      }
    >
      <p>{t("comment.noticesWhich")}</p>
      <div className="pv-access" role="radiogroup">
        {levels.map(([value, label]) => (
          <label key={value}>
            <input type="radio" name="level" checked={level === value} disabled={!level} onChange={() => setLevel(value)} />
            {t(label)}
          </label>
        ))}
      </div>
    </Dialog>
  );
}
