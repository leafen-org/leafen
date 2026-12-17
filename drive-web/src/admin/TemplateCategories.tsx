// The categories of the organization's template gallery, under its setting:
// added, renamed and taken away, a category's templates going to another.
import { useCallback, useEffect, useState } from "react";
import { t, type MessageKey } from "../i18n";
import { templateCategories, type TemplateCategory } from "./adminApi";
import { failed } from "./useAdmin";

/** A category as the screens say it: in their language while it has the name it came with. */
export const categoryName = ({ id, name, builtIn }: TemplateCategory) => (builtIn ? t(`templates.category.${id}` as MessageKey) : name);

export function TemplateCategories({ notify }: { notify: (text: string) => void }) {
  const [list, setList] = useState<TemplateCategory[]>([]);
  // The category being named anew ("" a new one), and the one being taken away.
  const [naming, setNaming] = useState<{ id: string; name: string } | null>(null);
  const [removing, setRemoving] = useState<{ id: string; moveTo: string } | null>(null);
  const load = useCallback(() => {
    void templateCategories.list().then(setList, () => undefined);
  }, []);
  useEffect(load, [load]);
  const run = async (change: Promise<unknown>) => {
    try {
      await change;
      setNaming(null);
      setRemoving(null);
      load();
    } catch (error) {
      failed(notify)(error);
    }
  };
  const nameEditor = naming && (
    <form className="ac-category" onSubmit={(event) => (event.preventDefault(), void run(naming.id ? templateCategories.rename(naming.id, naming.name) : templateCategories.create(naming.name)))}>
      <input autoFocus value={naming.name} maxLength={100} aria-label={t("admin.templates.newName")} placeholder={t("admin.templates.newName")}
        onChange={(event) => setNaming({ ...naming, name: event.target.value })} />
      <button type="button" className="pill-button" onClick={() => setNaming(null)}>{t("admin.cancel")}</button>
      <button className="pill-button primary" disabled={!naming.name.trim()}>{t(naming.id ? "admin.save" : "admin.templates.add")}</button>
    </form>
  );
  return (
    <div className="ac-field">
      {list.map((category) => naming?.id === category.id ? <div key={category.id}>{nameEditor}</div> : (
        <div key={category.id} className="ac-category">
          <span className="grow">{categoryName(category)}</span>
          {removing?.id === category.id ? (
            <>
              <select value={removing.moveTo} aria-label={t("admin.templates.moveTo")} onChange={(event) => setRemoving({ ...removing, moveTo: event.target.value })}>
                <option value="">{t("admin.templates.uncategorized")}</option>
                {list.filter(({ id }) => id !== category.id).map((other) => <option key={other.id} value={other.id}>{categoryName(other)}</option>)}
              </select>
              <button className="pill-button" onClick={() => setRemoving(null)}>{t("admin.cancel")}</button>
              <button className="pill-button primary" onClick={() => void run(templateCategories.remove(category.id, removing.moveTo))}>{t("admin.templates.remove")}</button>
            </>
          ) : (
            <>
              <button className="text-button" onClick={() => setNaming({ id: category.id, name: categoryName(category) })}>{t("admin.templates.rename")}</button>
              <button className="text-button" onClick={() => setRemoving({ id: category.id, moveTo: "" })}>{t("admin.templates.remove")}</button>
            </>
          )}
        </div>
      ))}
      {naming?.id === "" ? nameEditor : <button className="text-button" onClick={() => setNaming({ id: "", name: "" })}>{t("admin.templates.addCategory")}</button>}
    </div>
  );
}
