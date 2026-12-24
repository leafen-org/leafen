import type { TFunction } from "i18next";

/** An installed app keeps its data in a file of its own, as the service "platform-app-<its address's word>". */
export const APP_SERVICE = "platform-app-";

/** A service that keeps its data in a file of its own, in the screens' words where they have one, and an app by its address's word. */
export function serviceDataName(service: string, t: TFunction): string {
  if (service.startsWith(APP_SERVICE)) return t("serverConsole:serviceData.names.app", { app: service.slice(APP_SERVICE.length) });
  return (t as (key: string, options: Record<string, unknown>) => string)(`serverConsole:serviceData.names.${service}`, { defaultValue: service });
}
