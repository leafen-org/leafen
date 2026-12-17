// Profile configuration's windows, as Slack's: "데이터 요소 추가" — the kind
// (short text, link text, date) and then its label, placeholder and who
// fills it (the person, the API, or one of a few choices) —, the people
// section's person added the same way, and a field's edit window (its
// source shown, not changed). Also the names and kinds a field goes by.
import { useState } from "react";

import { Over } from "../Confirm";
import * as I from "../icons";
import type { Word, Words } from "../words";
import { fieldName, kindWord, type Field, type Section } from "../profileLayout";

export { fieldName, kindWord, sectionID, SECTIONS } from "../profileLayout";

export type { Field, Section };

const KINDS: [string, Word, Word][] = [["text", "kindText", "kindTextAbout"], ["link", "kindLinkText", "kindLinkAbout"], ["date", "fieldDate", "kindDateAbout"]];

/** 데이터 요소 추가: its kind first, then what it is. */
export function AddField({ t, section, onClose, onAdd }: { t: Words; section: Section; onClose: () => void; onAdd: (field: Field) => void }) {
  const [kind, setKind] = useState(section === "people" ? "user" : "text");
  const [step, setStep] = useState(section === "people" ? 2 : 1);
  if (step === 1) {
    const where = t(({ org: "profileOrg", about: "aboutMe", other: "profileOther", people: "profilePeople" } as Record<string, Word>)[section] ?? "aboutMe");
    return (
      <Over onClose={onClose}>
        <div className="m-modal m-edit-dialog" role="dialog" aria-label={t("profileAddElementTitle")} onClick={(event) => event.stopPropagation()}>
          <div className="m-dialog-head"><h2>{t("profileAddElementTitle")}</h2></div>
          <p>{t("profileAddWhere", { section: where })}</p>
          <h4 className="m-profile-window-label">{t("profileCustomElement")}</h4>
          {KINDS.map(([value, word, about]) => (
            <label key={value} className="m-preferences-choice">
              <input type="radio" name="profile-kind" checked={kind === value} onChange={() => setKind(value)} />
              <span><strong>{t(word)}</strong><br />{t(about)}</span>
            </label>
          ))}
          <div className="m-modal-buttons">
            <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
            <button type="button" className="m-green" onClick={() => setStep(2)}>{t("next")}</button>
          </div>
        </div>
      </Over>
    );
  }
  return (
    <FieldWindow t={t} title={t("profileAddKind", { kind: t(kind === "link" ? "kindLinkText" : kindWord({ type: kind })) })} yes={t("profileCreate")} onClose={onClose}
      field={{ id: "", label: "", hint: "", type: kind, possible_values: [], is_hidden: false, source: "user" }} onSave={onAdd} />
  );
}

/** A field's edit window: who fills it is shown as it is. */
export function EditField({ t, field, onClose, onSave, onDelete }: { t: Words; field: Field; onClose: () => void; onSave: (field: Field) => void; onDelete: () => void }) {
  return (
    <FieldWindow t={t} title={t("profileEditKind", { kind: t(kindWord(field)) })} yes={t("saveChanges")} field={field} kept onClose={onClose} onSave={onSave}
      onDelete={field.standard ? undefined : onDelete} />
  );
}

function FieldWindow(o: { t: Words; title: string; yes: string; field: Field; kept?: boolean; onClose: () => void; onSave: (field: Field) => void; onDelete?: () => void }) {
  const { t } = o;
  const [label, setLabel] = useState(o.field.label || fieldName(t, o.field));
  const [hint, setHint] = useState(o.field.hint);
  const [source, setSource] = useState(o.field.source === "user" && o.field.type === "options_list" ? "options" : o.field.source ?? "user");
  const [options, setOptions] = useState((o.field.possible_values ?? []).join("\n"));
  // Whether what people write in it finds them (Slack's "검색에 표시"): a field of words, not a date's or a person's.
  const [searched, setSearched] = useState(Boolean(o.field.is_searchable));
  const words = o.field.type !== "date" && o.field.type !== "user";
  const sources: [string, Word, Word][] = o.field.source === "scim" ? [["scim", "sourceScim", "sourceScimAbout"]]
    : [["user", "sourceUserEdits", "sourceUserAbout"], ["api", "sourceApi", "sourceApiAbout"], ...(o.field.type === "text" || o.field.type === "options_list" ? [["options", "sourceOptions", "sourceOptionsAbout"]] as [string, Word, Word][] : [])];
  const choices = options.split("\n").map((one) => one.trim()).filter(Boolean);
  const ready = (label.trim() || o.field.standard) && (source !== "options" || choices.length > 0);
  const save = () => o.onSave({
    ...o.field,
    // A standard one named as the screens name it keeps no name of its own.
    label: o.field.standard && label.trim() === fieldName(t, { label: "", standard: o.field.standard }) ? "" : label.trim(),
    hint: hint.trim(), source: source === "options" ? "user" : source,
    type: source === "options" ? "options_list" : o.field.type === "options_list" ? "text" : o.field.type,
    possible_values: source === "options" ? choices : [],
    is_searchable: words && searched,
  });
  return (
    <Over onClose={o.onClose}>
      <div className="m-modal m-edit-dialog" role="dialog" aria-label={o.title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head"><h2>{o.title}</h2></div>
        <label className="m-profile-field">
          <span className="m-field-label">{t("profileLabel")}</span>
          <input autoFocus maxLength={50} value={label} placeholder={t("profileLabel")} onChange={(event) => setLabel(event.target.value)} />
        </label>
        <label className="m-profile-field">
          <span className="m-field-label">{t("profilePlaceholder")}</span>
          <input maxLength={150} value={hint} placeholder={t("profilePlaceholderWord")} onChange={(event) => setHint(event.target.value)} />
        </label>
        {words && (
          <div className="m-profile-searched">
            <span><strong>{t("profileShowInSearch")}</strong>{t("profileShowInSearchAbout")}</span>
            <label className="m-big-switch">
              <input type="checkbox" role="switch" aria-label={t("profileSearchIndexed")} checked={searched} onChange={() => setSearched(!searched)} />
            </label>
          </div>
        )}
        <hr className="m-preferences-line" />
        <h4 className="m-profile-window-label">{t("profileDataSource")}</h4>
        {sources.map(([value, word, about]) => (
          <label key={value} className="m-preferences-choice">
            <input type="radio" name="profile-source" checked={source === value} disabled={o.kept} onChange={() => setSource(value)} />
            <span><strong>{t(word)}</strong><br />{t(about)}</span>
          </label>
        ))}
        {source === "options" && (
          <textarea className="m-preferences-input m-preferences-words" rows={4} aria-label={t("fieldOptions")} placeholder={t("fieldOptions")}
            value={options} onChange={(event) => setOptions(event.target.value)} />
        )}
        <div className="m-modal-buttons">
          {o.onDelete && (
            <button type="button" className="m-plain m-danger-link m-profile-delete" onClick={o.onDelete}><I.Trash size={14} /> {t("delete")}</button>
          )}
          <button type="button" className="m-plain" onClick={o.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!ready} onClick={save}>{o.yes}</button>
        </div>
      </div>
    </Over>
  );
}
