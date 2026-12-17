import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppCatalogScreenshot } from "@/appPlatformWire.generated";
import type { Session } from "@/types";
import { fetchSignedIn } from "../../../../shared-web/src/signedInRequests";
import type { MarketDevice } from "./appMarketModel";
import page from "./AppMarketPage.module.css";

/**
 * One device's screenshots on an app's page, in a row under the device's
 * name: the server keeps each picture a catalog lists once it matches the
 * catalog's checksum, and gives it to the server's administrator signed in,
 * so each is read with the session and drawn from what came. A picture that
 * doesn't come leaves its place empty.
 */
export function AppMarketShots({ session, device, shots, name }: {
  session: Session;
  device: MarketDevice;
  shots: readonly AppCatalogScreenshot[];
  /** The app's name, which each picture's words say it shows. */
  name: string;
}) {
  const { t } = useTranslation("serverConsole");
  const [pictures, setPictures] = useState<(string | null)[]>(() => shots.map(() => null));
  useEffect(() => {
    const controller = new AbortController();
    const made: string[] = [];
    void Promise.all(shots.map((shot) => fetchSignedIn(shot.url, { signal: controller.signal }, session)
      .then((response) => (response.ok ? response.blob() : null))
      .then((blob) => {
        if (!blob || controller.signal.aborted) return null;
        const address = URL.createObjectURL(blob);
        made.push(address);
        return address;
      }, () => null))).then((addresses) => { if (!controller.signal.aborted) setPictures(addresses); });
    return () => {
      controller.abort();
      for (const address of made) URL.revokeObjectURL(address);
    };
  }, [session, shots]);
  return (
    <section className={page.shots} aria-label={t(`apps.market.devices.${device}`)} data-market-shots={device}>
      <h3>{t(`apps.market.devices.${device}`)}</h3>
      <div className={device === "mobile" ? page.mobileShots : page.desktopShots}>
        {shots.map((shot, index) => (
          <span key={shot.url} className={device === "mobile" ? page.mobileShot : page.desktopShot}>
            {pictures[index] ? (
              <img src={pictures[index] ?? undefined} alt={t("apps.market.detail.shot", { name, count: index + 1 })} width={shot.width} height={shot.height} />
            ) : null}
          </span>
        ))}
      </div>
    </section>
  );
}
