// A message's buttons ("대화식 버튼"): each with its words and color, and what
// pressing it does — the workflow goes on, or an address opens.
import * as I from "../icons";
import { useKnown } from "./context";
import { newID, type Button } from "./model";
import { VarText } from "./Variables";

const MOST = 5;

export function ButtonsField(props: { buttons: Button[]; onChange: (buttons: Button[]) => void }) {
  const { t } = useKnown();
  const { buttons } = props;
  const set = (at: number, next: Partial<Button>) => props.onChange(buttons.map((one, index) => (index === at ? { ...one, ...next } : one)));
  return (
    <fieldset className="m-wf-buttons">
      <legend>{t("wfButtons")}</legend>
      {buttons.length === 0 && <p className="m-dim">{t("wfButtonsHelp")}</p>}
      {buttons.map((button, at) => (
        <div key={button.id}>
          <label className="m-wf-field">
            <span>{t("wfButtonLabel")}</span>
            <input value={button.label} maxLength={75} onChange={(event) => set(at, { label: event.target.value })} />
          </label>
          <label className="m-wf-field">
            <span>{t("colorWord")}</span>
            <select value={button.style ?? ""} onChange={(event) => set(at, { style: event.target.value || undefined })}>
              <option value="">{t("wfButtonPlain")}</option>
              <option value="primary">{t("wfButtonGreen")}</option>
              <option value="danger">{t("wfButtonRed")}</option>
            </select>
          </label>
          <label className="m-wf-field">
            <span>{t("wfButtonDoes")}</span>
            <select value={button.url === undefined ? "on" : "open"} onChange={(event) => set(at, { url: event.target.value === "open" ? "" : undefined })}>
              <option value="on">{t("wfButtonGoOn")}</option>
              <option value="open">{t("wfButtonOpen")}</option>
            </select>
          </label>
          <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={() => props.onChange(buttons.filter((_, index) => index !== at))}>
            <I.Trash size={16} />
          </button>
          {button.url !== undefined && <VarText label={t("wfAddress")} placeholder="https://" value={button.url} onChange={(url) => set(at, { url })} />}
        </div>
      ))}
      <button type="button" className="m-plain m-small" disabled={buttons.length >= MOST} onClick={() => props.onChange([...buttons, { id: newID("k"), label: t("wfContinue") }])}>
        <I.Plus size={14} /> {t("wfAddButton")}
      </button>
    </fieldset>
  );
}
