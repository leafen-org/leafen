// The labels put on new files by themselves, as a setting's field: which, and
// the options each one's lists start with (internal/drive/v3/labels_default.go
// keeps them as "<label>?<field>=<option>&…"). Only a published label with a
// list of options may be one.
import { useEffect, useState, useSyncExternalStore } from "react";
import { startOf } from "@leafen/shared-web/readingSides";
import { t } from "../../i18n";
import { Icon } from "../../icons";
import { PickBox } from "../../labels/Picks";
import { Menu } from "../../Menu";
import { failed, type Notify } from "../useAdmin";
import { inDrive, labelAdminApi, type AdminLabel } from "./labelAdminApi";
import "../../labels/labels.css";
import "./labelAdmin.css";
import { listed } from "../../i18n/joined";

type Default = { label: string; values: Record<string, string[]> };

function read(word: string): Default {
  const at = word.indexOf("?");
  const values: Record<string, string[]> = {};
  if (at >= 0) for (const [field, option] of new URLSearchParams(word.slice(at + 1))) (values[field] ??= []).push(option);
  return { label: at < 0 ? word : word.slice(0, at), values };
}
function write({ label, values }: Default): string {
  const said = new URLSearchParams(Object.entries(values).flatMap(([field, options]) => options.map((option) => [field, option]))).toString();
  return said ? `${label}?${said}` : label;
}
const wordsOf = (value: unknown): string[] => (Array.isArray(value) ? value.map(String) : []);
export const defaultsOf = (value: unknown): Default[] => wordsOf(value).map(read);

/** The names of the options a label's lists start with. */
export const optionNames = (label: AdminLabel | undefined, values: Record<string, string[]>): string =>
  listed((label?.fields ?? []).flatMap((field) => (field.selectionOptions?.choices ?? []).filter((choice) => values[field.id]?.includes(choice.id)).map((choice) => choice.properties.displayName)));

// What the labels are called, read once and again as the field opens.
let known: AdminLabel[] = [];
const listeners = new Set<() => void>();
const reread = () => labelAdminApi.published().then((labels) => {
  known = labels;
  for (const listener of listeners) listener();
});
const useKnown = () => useSyncExternalStore((listener) => (listeners.add(listener), () => listeners.delete(listener)), () => known);
/** Has a page that says what default labels are (defaultLabelsSaid) drawn again once they are read. */
export function useDefaultLabelsSaid(notify: Notify): void {
  useKnown();
  useEffect(() => void reread().catch(failed(notify)), []);
}

/** What the field says, a line a label: its name, and the options its lists start with. */
export function defaultLabelsSaid(value: unknown): { name: string; value: string }[] {
  return defaultsOf(value).map(({ label, values }) => {
    const found = known.find((each) => each.id === label);
    return { name: found?.properties.title ?? t("admin.classification.gone"), value: optionNames(found, values) || t("admin.classification.noValue") };
  });
}

const lists = (label: AdminLabel) => label.fields.filter((field) => field.selectionOptions && field.lifecycle.state === "PUBLISHED");

export function DefaultLabels({ value, off = false, change, notify }: { value: unknown; off?: boolean; change: (words: string[]) => void; notify: Notify }) {
  useDefaultLabelsSaid(notify);
  const labels = known;
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const chosen = defaultsOf(value);
  const put = (next: Default[]) => change(next.map(write));
  const left = labels.filter((label) => label.lifecycle.state === "PUBLISHED" && inDrive(label) && lists(label).length && !chosen.some((each) => each.label === label.id));
  return (
    <div className="label-defaults">
      {chosen.map((each, at) => {
        const label = labels.find((one) => one.id === each.label);
        const set = (field: string, options: string[]) => put(chosen.map((one, index) => (index === at ? { ...one, values: { ...one.values, [field]: options } } : one)));
        return (
          <section key={each.label} className="label-default">
            <header>
              <Icon name="tag" size={20} />
              <strong className="grow">{label?.properties.title ?? t("admin.classification.gone")}</strong>
              <button className="icon-button small" disabled={off} aria-label={t("admin.classification.remove", { name: label?.properties.title ?? "" })} onClick={() => put(chosen.filter((_, index) => index !== at))}>
                <Icon name="close" size={18} />
              </button>
            </header>
            {label && lists(label).map((field) => {
              const options = field.selectionOptions!.choices.filter((choice) => choice.lifecycle.state === "PUBLISHED").map((choice) => ({ id: choice.id, name: choice.properties.displayName }));
              const picked = each.values[field.id] ?? [];
              const most = field.selectionOptions!.listOptions?.maxEntries ?? 1;
              return (
                <PickBox key={field.id} label={field.properties.displayName} options={options} picked={options.filter((option) => picked.includes(option.id))} most={most}
                  hint={t("admin.classification.optional")}
                  onPick={(id) => set(field.id, most > 1 ? [...picked.filter((one) => one !== id), id].slice(0, most) : [id])}
                  onDrop={(id) => set(field.id, picked.filter((one) => one !== id))} onClear={() => set(field.id, [])} />
              );
            })}
          </section>
        );
      })}
      {!chosen.length && <p className="muted">{t("admin.classification.none")}</p>}
      <button className="text-button" disabled={off || !left.length} aria-haspopup="menu" onClick={(event) => {
        const at = event.currentTarget.getBoundingClientRect();
        setMenu({ x: startOf(at), y: at.bottom + 4 });
      }}>
        <Icon name="plus" size={18} /> {t("admin.classification.add")}
      </button>
      {menu && (
        <Menu x={menu.x} y={menu.y} onClose={() => setMenu(null)}
          items={left.map((label) => ({ label: label.properties.title, onSelect: () => put([...chosen, { label: label.id, values: {} }]) }))} />
      )}
    </div>
  );
}
