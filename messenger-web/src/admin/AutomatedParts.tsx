// The customize page's automated messages and channel prefixes: the keywords
// people say and the workspace's answers, found, added, changed and taken away;
// the prefixes channel names take, with who added each (the messenger's own
// first three), added and taken away.
import { useEffect, useState } from "react";

import { callMethod, list } from "./adminCalls";
import { type Prefix } from "../channelPrefixes";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import type { AutoReply } from "../teamWire.generated";
import { WorkspaceIcon } from "../ui";
import type { AdminShared } from "./AdminPage";
import { listed } from "../namesSaid";

const MOST_PREFIX = 10;
const MOST_DESCRIPTION = 80;

function AutoReplyWindow({ t, one, workspace, onClose, onSaved }: { t: AdminShared["t"]; one: AutoReply | null; workspace: string; onClose: () => void; onSaved: () => void }) {
  const [keywords, setKeywords] = useState(one?.keywords.join(", ") ?? "");
  const [replies, setReplies] = useState(one?.replies.join("\n") ?? "");
  const [why, setWhy] = useState("");
  const save = async () => {
    const answer = await callMethod("team.autoReplies.save", { keywords, replies, ...(one ? { id: one.id } : {}) });
    if (!answer.ok) return setWhy(whyWords(t, answer.error));
    onSaved();
  };
  return (
    <div className="m-modal-back" role="presentation" onClick={onClose}>
      <form className="m-modal m-auto-window" role="dialog" aria-label={t(one ? "autoEditTitle" : "autoAddTitle")} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => (event.preventDefault(), void save())}>
        <div className="m-dialog-head">
          <h2>{t(one ? "autoEditTitle" : "autoAddTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <label className="m-field-label" htmlFor="m-auto-keywords">{t("autoKeywords")}</label>
        <textarea id="m-auto-keywords" value={keywords} rows={3} autoFocus onChange={(event) => setKeywords(event.target.value)} />
        <p className="m-field-help">{t("autoKeywordsHelp")}</p>
        <label className="m-field-label" htmlFor="m-auto-replies">{t("autoReplies")}</label>
        <div className="m-auto-answer">
          <span className="m-auto-icon m-auto-icon-big"><WorkspaceIcon workspace={workspace} /></span>
          <textarea id="m-auto-replies" value={replies} rows={3} onChange={(event) => setReplies(event.target.value)} />
        </div>
        <p className="m-field-help">{t("autoRepliesHelp")}</p>
        {why && <p className="m-start-error" role="alert">{why}</p>}
        <div className="m-dialog-foot">
          <span />
          <span className="m-dialog-buttons">
            <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
            <button type="submit" className="m-green" disabled={!keywords.trim() || !replies.trim()}>{t("save")}</button>
          </span>
        </div>
      </form>
    </div>
  );
}

function PrefixWindow({ t, onClose, onSaved }: { t: AdminShared["t"]; onClose: () => void; onSaved: () => void }) {
  const [prefix, setPrefix] = useState("");
  const [description, setDescription] = useState("");
  const [why, setWhy] = useState("");
  const save = async () => {
    const answer = await callMethod("team.channelPrefixes.add", { prefix, description });
    if (!answer.ok) return setWhy(answer.error === "already_exists" ? t("prefixTaken") : whyWords(t, answer.error));
    onSaved();
  };
  return (
    <div className="m-modal-back" role="presentation" onClick={onClose}>
      <form className="m-modal m-auto-window" role="dialog" aria-label={t("prefixAddTitle")} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => (event.preventDefault(), void save())}>
        <div className="m-dialog-head">
          <h2>{t("prefixAddTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <label className="m-field-label" htmlFor="m-prefix">{t("prefixName")}</label>
        <div className="m-name-field">
          <input id="m-prefix" value={prefix} autoFocus maxLength={MOST_PREFIX} onChange={(event) => setPrefix(event.target.value.toLowerCase().replace(/[\s.#]/g, ""))} />
          <span className="m-name-left">{MOST_PREFIX - prefix.length}</span>
        </div>
        <label className="m-field-label" htmlFor="m-prefix-about">{t("prefixDescription")}</label>
        <input id="m-prefix-about" className="m-auto-line" value={description} maxLength={MOST_DESCRIPTION} onChange={(event) => setDescription(event.target.value)} />
        {why && <p className="m-start-error" role="alert">{why}</p>}
        <div className="m-dialog-foot">
          <span />
          <span className="m-dialog-buttons">
            <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
            <button type="submit" className="m-green" disabled={!prefix}>{t("save")}</button>
          </span>
        </div>
      </form>
    </div>
  );
}

/** One of the two, as the customize page's tab shows it. */
export function AutomatedParts({ t, workspace, names, say, only }: AdminShared & { only: "replies" | "prefixes" }) {
  const [replies, setReplies] = useState<AutoReply[] | null>(null);
  const [prefixes, setPrefixes] = useState<Prefix[] | null>(null);
  const [find, setFind] = useState("");
  const [editing, setEditing] = useState<AutoReply | "new" | null>(null);
  const [adding, setAdding] = useState(false);
  const [why, setWhy] = useState("");
  const read = () => {
    void callMethod("team.autoReplies.list").then((answer) => {
      const found = list(answer, "auto_replies");
      if (found) setReplies(found);
      else setWhy(whyWords(t, String((answer as { error?: string }).error)));
    });
    void callMethod("team.channelPrefixes.list").then((answer) => {
      const found = list(answer, "prefixes");
      if (found) setPrefixes(found);
      else setWhy(whyWords(t, String((answer as { error?: string }).error)));
    });
  };
  useEffect(read, []);
  const removeReply = async (id: string) => {
    const answer = await callMethod("team.autoReplies.remove", { id });
    if (!answer.ok) return setWhy(whyWords(t, answer.error));
    say(t("autoRemoved"));
    read();
  };
  const removePrefix = async (prefix: string) => {
    const answer = await callMethod("team.channelPrefixes.remove", { prefix });
    if (!answer.ok) return setWhy(whyWords(t, answer.error));
    read();
  };
  const wanted = find.trim().toLowerCase();
  const shown = (replies ?? []).filter((one) => [...one.keywords, ...one.replies].some((word) => word.toLowerCase().includes(wanted)));
  return (
    <>
      {why && <p className="m-kit-wrong" role="alert">{why}</p>}
      {only === "replies" && <section className="m-app-part">
        <h2>{t("autoReplies")}</h2>
        <p className="m-dim">{t("autoHelp")}</p>
        <div className="m-admin-bar">
          <input value={find} placeholder={t("autoFind")} aria-label={t("autoFind")} onChange={(event) => setFind(event.target.value)} />
          <button type="button" className="m-green" onClick={() => setEditing("new")}><I.Plus size={14} /> {t("autoAdd")}</button>
        </div>
        <div className="m-admin-table">
          <table>
            <thead><tr><th>{t("autoWhen")}</th><th>{t("autoReplies")}</th><th>{t("autoEditedBy")}</th><th /></tr></thead>
            <tbody>
              {shown.map((one) => (
                <tr key={one.id}>
                  <td>{listed(one.keywords)}</td>
                  <td><span className="m-auto-said"><span className="m-auto-icon"><WorkspaceIcon workspace={workspace} /></span> {one.replies.join(" / ")}</span></td>
                  <td>{one.edited_by ? names[one.edited_by] ?? one.edited_by : ""}</td>
                  <td className="m-auto-tools">
                    <button type="button" className="m-icon-button" aria-label={t("autoEdit")} title={t("autoEdit")} onClick={() => setEditing(one)}><I.Edit size={16} /></button>
                    <button type="button" className="m-icon-button" aria-label={t("autoRemove")} title={t("autoRemove")} onClick={() => void removeReply(one.id)}><I.Close size={16} /></button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>}
      {only === "prefixes" && <section className="m-app-part">
        <h2>{t("prefixTitle")}</h2>
        <p className="m-dim">{t("prefixHelp")}</p>
        <ul className="m-prefix-list">
          {(prefixes ?? []).map((one) => (
            <li key={one.prefix}>
              <span><strong># {one.prefix}</strong>{one.description && <span className="m-dim"> —{one.description}</span>}</span>
              <span className="m-dim">{t("prefixAddedBy", { name: one.added_by ? names[one.added_by] ?? one.added_by : t("systemName") })}</span>
              <button type="button" className="m-icon-button" aria-label={t("prefixRemove", { prefix: one.prefix })} onClick={() => void removePrefix(one.prefix)}><I.Close size={14} /></button>
            </li>
          ))}
        </ul>
        <button type="button" className="m-outline" onClick={() => setAdding(true)}>{t("prefixAdd")}</button>
      </section>}
      {editing && (
        <AutoReplyWindow t={t} one={editing === "new" ? null : editing} workspace={workspace} onClose={() => setEditing(null)}
          onSaved={() => (say(t(editing === "new" ? "autoAdded" : "adminSaved")), setEditing(null), read())} />
      )}
      {adding && <PrefixWindow t={t} onClose={() => setAdding(false)} onSaved={() => (setAdding(false), read())} />}
    </>
  );
}
