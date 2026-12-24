import { useTranslation } from "react-i18next";
import type { AdministratorServiceList } from "@/administratorWire.generated";
import { serverServiceLine } from "@/components/serverAdmin/serverServices";
import css from "./ManageApps.module.css";

/**
 * Over the installed apps of a server whose LEAFEN_SERVICES holds a name that
 * turned nothing on: which, why, and the names it takes. The server came up
 * without those services, which else look turned off on purpose. Its words
 * stand as long as the setting says so; nothing here changes the setting.
 */
export function ServicesSettingMistakes({ list }: { list: AdministratorServiceList | null }) {
  const { t } = useTranslation(["serverConsole", "desktopLanding"]);
  const mistakes = list?.settingMistakes ?? [];
  if (!list || !mistakes.length) return null;
  const nameOf = (id: string) => {
    const service = list.items.find((each) => each.id === id);
    return service ? serverServiceLine(service, t)?.name ?? service.name ?? id : id;
  };
  return (
    <div className={css.asked} role="status" data-services-setting-mistakes="">
      <span className={css.askedWords}>
        <strong>{t("services.setting.title")}</strong>
        {mistakes.map((mistake) => (
          <span key={mistake.name} data-services-setting-mistake={mistake.name}>
            {mistake.needs ? t("services.setting.needs", { name: nameOf(mistake.name), needed: nameOf(mistake.needs), value: mistake.needs })
              : mistake.meant ? t("services.setting.meant", { value: mistake.name, meant: mistake.meant })
                : t("services.setting.unknown", { value: mistake.name })}
          </span>
        ))}
        <span>{t("services.setting.names", { names: (list.settingNames ?? []).join(", ") })}</span>
      </span>
    </div>
  );
}
