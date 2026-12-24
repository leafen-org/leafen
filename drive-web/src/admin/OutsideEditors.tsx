// The editors outside Leafen: a WOPI editor's server the company runs, such
// as Collabora Online, added by its address for the kinds of files it opens.
// Files go on opening in Leafen's own editors; these stand under Open with.
import { useCallback, useEffect, useState } from "react";
import { Dialog } from "../dialogs/Dialog";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { outsideEditors, type OutsideEditorSetting } from "./adminApi";
import { Crumbs } from "./parts";
import { SideCard } from "./SideCard";
import { failed, type ScreenProps } from "./useAdmin";
import { listed } from "../i18n/joined";

const kinds: { kind: string; label: MessageKey }[] = [
  { kind: "document", label: "kind.word" },
  { kind: "spreadsheets", label: "kind.excel" },
  { kind: "presentation", label: "kind.powerpoint" },
  { kind: "hwp", label: "kind.hangul" },
];
const fresh: OutsideEditorSetting = { id: "", name: "", address: "", serverAddress: "", kinds: ["document", "spreadsheets", "presentation"], fileExtensions: [], reachable: true };

export function OutsideEditors({ notify }: ScreenProps) {
  const [list, setList] = useState<OutsideEditorSetting[] | null>(null);
  const [editing, setEditing] = useState<OutsideEditorSetting | null>(null);
  const [busy, setBusy] = useState(false);
  const load = useCallback((check = false) => {
    void outsideEditors.list(check).then(setList, () => setList([]));
  }, []);
  useEffect(() => load(), [load]);
  const run = async (change: Promise<unknown>) => {
    setBusy(true);
    try {
      await change;
      setEditing(null);
      load();
    } catch (error) {
      failed(notify, { invalid: "admin.outside.noAnswer" })(error);
    } finally {
      setBusy(false);
    }
  };
  const change = (part: Partial<OutsideEditorSetting>) => setEditing((now) => now && { ...now, ...part });
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.apps") }, { path: "managedsettings", name: t("admin.nav.driveDocs") }, { name: t("admin.outside.title") }]} />
      <div className="ac-columns">
        <SideCard subject={{ name: t("admin.nav.driveDocs"), icon: "drive" }} />
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("admin.outside.title")}</h2>
            <button className="ac-link" onClick={() => setEditing(fresh)}>{t("admin.outside.add")}</button>
            {Boolean(list?.length) && <button className="ac-link" onClick={() => load(true)}>{t("admin.outside.check")}</button>}
          </header>
          <p className="ac-hint"><Icon name="info" size={18} />{t("admin.outside.body")}</p>
          <table className="ac-table">
            <tbody>
              {list?.length === 0 && <tr><td className="muted">{t("admin.outside.none")}</td></tr>}
              {list?.map((editor) => (
                <tr key={editor.id}>
                  <td>{editor.name}<div className="muted small">{editor.address}</div></td>
                  <td>{editor.reachable ? t("admin.outside.opens", { endings: listed(editor.fileExtensions) }) : t("admin.outside.unreachable", { problem: editor.problem ?? "" })}</td>
                  <td className="ac-row-acts">
                    <button className="text-button" onClick={() => setEditing(editor)}>{t("admin.outside.edit")}</button>
                    <button className="text-button" onClick={() => void run(outsideEditors.remove(editor.id))}>{t("admin.templates.remove")}</button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      </div>
      {editing && (
        <Dialog title={t(editing.id ? "admin.outside.edit" : "admin.outside.add")} onClose={() => setEditing(null)} actions={
          <>
            <button type="button" className="text-button" onClick={() => setEditing(null)}>{t("admin.cancel")}</button>
            <button form="ac-outside" className="text-button primary" disabled={busy || !editing.kinds.length}>{t(busy ? "admin.outside.checking" : "admin.save")}</button>
          </>
        }>
          <form id="ac-outside" className="ac-form" onSubmit={(event) => (event.preventDefault(), void run(outsideEditors.save(editing)))}>
            <label>{t("admin.outside.name")}<input required maxLength={100} value={editing.name} onChange={(event) => change({ name: event.target.value })} /></label>
            <label>
              {t("admin.outside.address")}
              <input required type="url" placeholder="https://office.example.com" value={editing.address} onChange={(event) => change({ address: event.target.value })} />
            </label>
            <label>
              {t("admin.outside.serverAddress")}
              <input type="url" placeholder={window.location.origin} value={editing.serverAddress} onChange={(event) => change({ serverAddress: event.target.value })} />
              <span className="ac-choice-body">{t("admin.outside.serverAddressBody")}</span>
            </label>
            <fieldset className="ac-field">
              <legend>{t("admin.outside.kinds")}</legend>
              {kinds.map(({ kind, label }) => (
                <label key={kind} className="ac-choice">
                  <input type="checkbox" checked={editing.kinds.includes(kind)} onChange={(event) =>
                    change({ kinds: event.target.checked ? [...editing.kinds, kind] : editing.kinds.filter((one) => one !== kind) })} />
                  {t(label)}
                </label>
              ))}
            </fieldset>
          </form>
        </Dialog>
      )}
    </>
  );
}
