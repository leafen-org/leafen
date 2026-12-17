// Default classification, as the original's page of it: whom for on the left,
// and the labels their new files get (DefaultLabels.tsx).
import { t } from "../../i18n";
import { classification } from "../schema";
import { SettingsSection } from "../SettingsSection";
import type { ScreenProps } from "../useAdmin";
import { useDefaultLabelsSaid } from "./DefaultLabels";

export function Classification(props: ScreenProps) {
  useDefaultLabelsSaid(props.notify);
  const place = { subject: { name: t("admin.nav.driveDocs"), icon: "drive" as const }, path: "dc/classification", steps: [{ name: t("admin.nav.security") }, { name: t("admin.labels.place") }] };
  return <SettingsSection {...props} section={classification} place={place} />;
}
