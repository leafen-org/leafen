// Slack's older windows its apps still open (dialog.open): a title, up to
// ten fields — a line, a paragraph or a choice (its options, or the
// workspace's people, channels or conversations) — each with its label,
// hint and "optional", and Cancel · its submit label; the app's errors stay
// under their fields with the window open.
import { useContext, useState } from "react";

import { acted } from "../act";
import { Over } from "../Confirm";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { ScreenBoundary } from "../ScreenBoundary";
import { PeopleContext } from "../usePeople";
import type { Words } from "../words";

type Option = { label: string; value: string };
type Element = {
  type: "text" | "textarea" | "select"; label: string; name: string; optional?: boolean; placeholder?: string; value?: string; hint?: string;
  subtype?: "email" | "number" | "tel" | "url"; max_length?: number; min_length?: number; options?: Option[]; option_groups?: { label: string; options: Option[] }[];
  data_source?: "static" | "users" | "channels" | "conversations" | "external";
};
type Opened = { dialog_id: string; dialog: { title: string; submit_label?: string; elements: Element[] } };

export function Dialogs({ t, channels }: { t: Words; channels: { id: string; name: string }[] }) {
  const [open, setOpen] = useState<Opened | null>(null);
  useLive((event) => {
    if (event.type === "dialog_open") setOpen({ dialog_id: String(event.dialog_id), dialog: event.dialog as Opened["dialog"] });
  });
  if (!open) return null;
  return (
    <ScreenBoundary key={open.dialog_id} t={t} card>
      <DialogWindow t={t} opened={open} channels={channels} onClose={() => setOpen(null)} />
    </ScreenBoundary>
  );
}

function DialogWindow({ t, opened, channels, onClose }: { t: Words; opened: Opened; channels: { id: string; name: string }[]; onClose: () => void }) {
  const { users } = useContext(PeopleContext);
  const { dialog } = opened;
  const [values, setValues] = useState<Record<string, string>>(() => Object.fromEntries(dialog.elements.map((one) => [one.name, one.value ?? ""])));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [going, setGoing] = useState(false);
  const cancel = () => (void acted("apps.dialogs.cancel", { dialog_id: opened.dialog_id }), onClose());
  const submit = async () => {
    const missing = Object.fromEntries(dialog.elements.filter((one) => !one.optional && !values[one.name]?.trim()).map((one) => [one.name, t("dialogRequired")]));
    setErrors(missing);
    if (Object.keys(missing).length) return;
    setGoing(true);
    const answer = await acted("apps.dialogs.submit", { dialog_id: opened.dialog_id, submission: JSON.stringify(values) });
    setGoing(false);
    const said = (answer.errors as { name: string; error: string }[] | undefined) ?? [];
    if (said.length) setErrors(Object.fromEntries(said.map((one) => [one.name, one.error])));
    else if (answer.ok) onClose();
  };
  const choices = (one: Element): Option[] => {
    if (one.data_source === "users") return Object.values(users).filter((user) => !user.deleted && !user.is_bot).map((user) => ({ label: user.real_name || user.name || user.id, value: user.id }));
    if (one.data_source === "channels" || one.data_source === "conversations") return channels.map((channel) => ({ label: `#${channel.name}`, value: channel.id }));
    return [...(one.options ?? []), ...(one.option_groups ?? []).flatMap((group) => group.options)];
  };
  const field = (one: Element) => {
    const change = (value: string) => setValues((now) => ({ ...now, [one.name]: value }));
    if (one.type === "textarea") return <textarea value={values[one.name]} placeholder={one.placeholder} maxLength={one.max_length ?? 3000} onChange={(event) => change(event.target.value)} />;
    if (one.type === "select") {
      return (
        <select value={values[one.name]} onChange={(event) => change(event.target.value)}>
          <option value="">{one.placeholder ?? t("dialogChoose")}</option>
          {choices(one).map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
        </select>
      );
    }
    const kind = one.subtype ?? "text";
    return <input type={kind} value={values[one.name]} placeholder={one.placeholder} maxLength={one.max_length ?? 150} onChange={(event) => change(event.target.value)} />;
  };
  return (
    <Over onClose={cancel}>
      <div className="m-modal m-kit-dialog" role="dialog" aria-label={dialog.title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{dialog.title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={cancel}><I.Close size={18} /></button>
        </div>
        {dialog.elements.map((one) => (
          <label key={one.name} className="m-kit-dialog-field">
            <span><strong>{one.label}</strong>{one.optional && <span className="m-dim"> {t("dialogOptional")}</span>}</span>
            {field(one)}
            {errors[one.name] ? <small className="m-kit-wrong" role="alert">{errors[one.name]}</small> : one.hint && <small className="m-dim">{one.hint}</small>}
          </label>
        ))}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={cancel}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={going} onClick={() => void submit()}>{dialog.submit_label || t("dialogSubmit")}</button>
        </div>
      </div>
    </Over>
  );
}
