// The console's search, in its head as the original's: people and groups by
// name or address, the settings by what they are called, each opening its
// page.
import { useEffect, useId, useRef, useState } from "react";
import { t } from "../i18n";
import { Icon, type IconName } from "../icons";
import { adminApi } from "./adminApi";
import { called } from "./parts";
import { useSettled } from "../shell/settled";
import { everySection } from "./schema";
import { unitName, type AdminData } from "./useAdmin";

type Found = { path: string; name: string; kind: string; icon: IconName };

/** The console's own places and settings whose names hold a text. */
function places(data: AdminData, text: string): Found[] {
  const settings = everySection.flatMap(({ section, path }) =>
    [section.title, ...section.groups.map((group) => group.title)].map((title): Found => ({ path, name: t(title), kind: t(section.title), icon: "settings" })));
  const rest: Found[] = ([["users", "admin.users", "people"], ["groups", "admin.groups", "people"], ["orgunits", "admin.units", "people"], ["targetaudiences", "admin.audiences.title", "people"],
    ["list/shareddrives", "admin.sharedDrives", "workspaces"], ["drive/transferownership", "admin.transfer.title", "drive"], ["managedsettings/outsideeditors", "admin.outside.title", "drive"],
    ["storage", "admin.section.storage", "cloud"], ["reporting/audit/admin", "admin.log.title", "list"], ["reporting/audit/drive", "admin.driveLog.title", "list"], ["reporting/audit/rules", "dlp.log.title", "list"],
    ["dataprotection", "dlp.title", "shield"], ["dataprotection/detectors", "dlp.detectors", "shield"], ["alertcenter", "dlp.alertCenter", "shield"], ["reports", "admin.reports.title", "shield"],
    ["guests", "admin.guests", "people"], ["trust", "trust.title", "shield"], ["retention", "vault.retention", "lock"], ["matters", "vault.matters", "lock"]] as const).map(([path, title, icon]) => ({ path, name: t(title), kind: "", icon }));
  const units = data.units.map((unit): Found => ({ path: "orgunits", name: unitName(data, unit), kind: t("admin.units"), icon: "people" }));
  const found = [...rest, ...settings, ...units].filter((each) => each.name.toLowerCase().includes(text));
  return found.filter((each, at) => found.findIndex((other) => other.path === each.path && other.name === each.name) === at).slice(0, 8);
}

export function ConsoleSearch({ data, open }: { data: AdminData; open: (path: string) => void }) {
  const [typed, setTyped] = useState("");
  const [found, setFound] = useState<Found[] | null>(null);
  const [at, setAt] = useState(0);
  const box = useRef<HTMLDivElement>(null);
  const list = useId();
  const text = useSettled(typed.trim().toLowerCase());
  useEffect(() => {
    if (!text) return setFound(null);
    let live = true;
    const here = places(data, text);
    setAt(0);
    setFound(here);
    Promise.all([adminApi.users({ text, most: 6 }), adminApi.groups({ text, most: 4 })]).then(([users, groups]) => live && setFound([
      ...users.users.map((user): Found => ({ path: `users/${user.id}`, name: called(user), kind: user.primaryEmail, icon: "people" })),
      ...groups.groups.map((group): Found => ({ path: `groups/${encodeURIComponent(group.id)}`, name: group.name, kind: t("admin.groups"), icon: "people" })), ...here,
    ]), () => undefined);
    return () => {
      live = false;
    };
  }, [text, data]);
  const choose = (each: Found) => {
    setTyped("");
    setFound(null);
    open(each.path);
  };
  return (
    <div className="ac-search" ref={box} role="search" onBlur={(event) => !box.current?.contains(event.relatedTarget) && setFound(null)}>
      <Icon name="search" size={20} />
      <input value={typed} role="combobox" aria-expanded={Boolean(found)} aria-controls={list} aria-label={t("admin.search")} placeholder={t("admin.search")} onChange={(event) => setTyped(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Escape") return setFound(null);
          if (!found?.length) return;
          if (event.key === "ArrowDown" || event.key === "ArrowUp") {
            event.preventDefault();
            setAt((at + (event.key === "ArrowDown" ? 1 : found.length - 1)) % found.length);
          } else if (event.key === "Enter") choose(found[at]);
        }} />
      {found && (
        <div className="ac-found" role="listbox" id={list}>
          {found.length === 0 && <p className="muted">{t("admin.search.none")}</p>}
          {found.map((each, index) => (
            <button key={`${each.path}${each.name}`} role="option" aria-selected={index === at} className={index === at ? "current" : ""} onClick={() => choose(each)}>
              <Icon name={each.icon} size={20} /><span>{each.name}<br /><span className="muted small">{each.kind}</span></span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
