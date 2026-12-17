// The tab's title, as the original's: the place shown, then the service
// ("내 드라이브 - 드라이브"). A view that knows its place names it; undefined
// leaves the title to a view below that knows better (a folder's name).
import { useEffect } from "react";
import { t } from "../i18n";

export const tabTitle = (place: string) => `${place} - ${t("app.name")}`;

export function useTabTitle(place: string | undefined): void {
  useEffect(() => {
    if (place !== undefined) document.title = tabTitle(place);
  }, [place]);
}

/** The tab's title where no place of the drive is shown: the service alone. */
export function useServiceTitle(): void {
  useEffect(() => {
    document.title = t("app.name");
  }, []);
}
