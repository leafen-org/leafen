// An installed app's file in the preview: where a file's sharing stands, the
// way to the app, which alone says who sees it and changes it.
import type { AppPlace } from "../files/appPlaces";
import { t } from "../i18n";
import { Icon } from "../icons";
import { openPlace } from "../shell/openPlace";
import { Split } from "./Head";

export function AppPill({ place }: { place: AppPlace }) {
  const path = place.path;
  if (!path) return null;
  return <Split label={t("apps.files.open")} icon={<Icon name="apps" size={18} />} sign={<Icon name="apps" size={20} />} items={[]} moreLabel="" onClick={() => openPlace(path)} />;
}
