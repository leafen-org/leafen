// Roles and permissions › Account types, as Slack's table: what each kind of
// account may do, a row a permission in its name's order, a column a kind
// (single-channel guest to primary owner) and a ✓ where it may, found by its
// name or a word of it. A row an administrator changes has ⋯ › Edit
// permissions: its kinds' boxes (the primary owner's always on), saved as
// the workspace's rule or setting it is (admin.rules.set, admin.settings.set)
// or as the permission alone (admin.accountTypes.set) — the server's table
// (admin.accountTypes.list) says which.
import { useEffect, useState } from "react";

import { callMethod } from "./adminCalls";
import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { Catch } from "../Under";
import type { Word, Words } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import "./accountTypes.css";

type Row = { key: string; allowed: string[]; rule?: string; setting?: string; editable?: string[] };

const KIND_WORDS: Record<string, Word> = {
  single_channel_guest: "atSingleGuest", multi_channel_guest: "atMultiGuest", member: "atMember",
  admin: "atAdmin", owner: "atOwner", primary_owner: "atPrimaryOwner",
};

/** A permission's name, as Slack's table says it ("at_" and its key). */
const rowWord = (t: Words, key: string) => t(`at_${key}` as Word);

export default function AccountTypes({ t, language, say }: AdminShared) {
  const [rows, setRows] = useState<Row[] | null>(null);
  const [kinds, setKinds] = useState<string[]>([]);
  const [why, setWhy] = useState("");
  const [find, setFind] = useState("");
  const [menu, setMenu] = useState("");
  const [editing, setEditing] = useState<Row | null>(null);
  const read = () =>
    void callMethod("admin.accountTypes.list").then((answer) => {
      if (!answer.ok) return setWhy(answer.error);
      setKinds(answer.kinds as string[]);
      setRows(answer.permissions as Row[]);
    });
  useEffect(read, []);
  const wanted = find.trim().toLocaleLowerCase(language);
  const shown = (rows ?? [])
    .filter((row) => !wanted || rowWord(t, row.key).toLocaleLowerCase(language).includes(wanted))
    .sort((a, b) => rowWord(t, a.key).localeCompare(rowWord(t, b.key), language));
  return (
    <>
      <AdminHead title={t("atTitle")} help={t("atHelp")} />
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
      {rows && (
        <div className="m-at">
          <div className="m-at-band">
            <span>{t("atCount", { count: rows.length })}</span>
            <label className="m-at-find">
              <I.Search size={14} />
              <input value={find} placeholder={t("atFind")} aria-label={t("atFind")} onChange={(event) => setFind(event.target.value)} />
            </label>
          </div>
          <table className="m-at-table">
            <thead>
              <tr>
                <th scope="col">{t("atPermission")}</th>
                {kinds.map((kind) => <th key={kind} scope="col">{t(KIND_WORDS[kind] ?? "atMember")}</th>)}
              </tr>
            </thead>
            <tbody>
              {shown.map((row) => (
                <tr key={row.key}>
                  <th scope="row">
                    <span>{rowWord(t, row.key)}</span>
                    {row.editable?.length ? (
                      <span className="m-at-more">
                        <button type="button" className="m-icon-button" aria-label={t("moreActions")} aria-expanded={menu === row.key} onClick={() => setMenu(menu === row.key ? "" : row.key)}>
                          <I.Dots size={16} />
                        </button>
                        {menu === row.key && <Catch onClose={() => setMenu("")} />}
                        {menu === row.key && (
                          <div className="m-menu m-at-menu" role="menu">
                            <button type="button" role="menuitem" onClick={() => (setMenu(""), setEditing(row))}><span>{t("atEdit")}</span></button>
                          </div>
                        )}
                      </span>
                    ) : null}
                  </th>
                  {kinds.map((kind) => (
                    <td key={kind}>{row.allowed.includes(kind) && <span className="m-at-yes" role="img" aria-label={t("atAllowed")}><I.CheckCircle size={18} filled /></span>}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {editing && <EditKinds t={t} row={editing} kinds={kinds} onClose={() => setEditing(null)} onSaved={() => (setEditing(null), read(), say(t("adminSaved")))} />}
    </>
  );
}

/** ⋯ › Edit permissions: who may, its kinds' boxes. */
function EditKinds(props: { t: Words; row: Row; kinds: string[]; onClose: () => void; onSaved: () => void }) {
  const { t, row } = props;
  const [on, setOn] = useState(row.allowed);
  const [why, setWhy] = useState("");
  // The kinds the row is for: a single-channel guest only where it may.
  const listed = props.kinds.filter((kind) => kind !== "single_channel_guest" || row.allowed.includes(kind) || row.editable?.includes(kind));
  async function save() {
    const may = (kind: string) => on.includes(kind);
    const answer = row.rule
      ? await callMethod("admin.rules.set", { rules: JSON.stringify({ [row.rule]: may("member") ? "all" : "admins" }) })
      : row.setting
        ? await callMethod("admin.settings.set", { settings: JSON.stringify({ [row.setting]: may("multi_channel_guest") }) })
        : await callMethod("admin.accountTypes.set", { permission: row.key, kinds: on.join(",") });
    if (!answer.ok) return setWhy(whyWords(t, answer.error));
    props.onSaved();
  }
  return (
    <Over onClose={props.onClose}>
      <form className="m-modal m-channel-rules" role="dialog" aria-label={rowWord(t, row.key)} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => (event.preventDefault(), void save())}>
        <div className="m-dialog-head">
          <h2>{rowWord(t, row.key)}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <strong>{t("atWho")}</strong>
        <div className="m-at-boxes">
          {listed.map((kind) => (
            <label key={kind}>
              <input type="checkbox" checked={on.includes(kind)} disabled={!row.editable?.includes(kind)}
                onChange={(event) => setOn(event.target.checked ? [...on, kind] : on.filter((one) => one !== kind))} />
              <span>{t(KIND_WORDS[kind] ?? "atMember")}</span>
            </label>
          ))}
        </div>
        <p className="m-dim">{t("atMissing")}</p>
        {why && <p className="m-start-error" role="alert">{why}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green">{t("save")}</button>
        </div>
      </form>
    </Over>
  );
}
