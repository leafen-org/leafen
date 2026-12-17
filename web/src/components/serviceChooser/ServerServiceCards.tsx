import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useKnownServices, useServiceTurnedOff } from "@/lib/serverServices";
import { EarlyAccessMark } from "../../../../shared-web/src/earlyAccess";
import { ServiceCard, type OpenPlace, type OtherWays } from "./ServiceAppCard";
import { ChooserCell, ServiceIcon } from "./ChooserCell";

/**
 * The services Leafen makes beside the pages, in the order the chooser shows
 * them: each by the name the server answers it under, where it starts, and
 * the chooser's words for its title and the tools of its kind. The office's
 * start is its documents' home, from which its other kinds are a press away.
 */
const SERVICE_CARDS = [
  { service: "messenger", path: "/messenger/", title: "messenger", kinds: "messengerKinds" },
  { service: "drive", path: "/drive/", title: "drive", kinds: "driveKinds" },
  { service: "office", path: "/office/", title: "office", kinds: "officeKinds" },
] as const;

/**
 * The chooser's places for the services beside the pages, from the one list
 * of those the server runs now (lib/serverServices.ts, the runtime settings'
 * services): a service there is a place that opens it through the chooser's
 * one way to a place (`open`); one not there has none — but the messenger,
 * which says it is being built where the server doesn't run it, with no
 * corner, unless its administrators turned it off there, which shows none. Until the server's list is known none shows, rather than that one
 * for a moment. Each one's corner is the pages' rule (ServiceCard): in the
 * app's window "앱 창에서 열기" (`ways`), in a browser none. The services beside the
 * pages are in early access, which each says under its name here, and once
 * more by a card the first time it is opened (shared-web/src/earlyAccess.tsx).
 */
export function ServerServiceCards({ inApp, open, ways }: {
  inApp: boolean;
  open: OpenPlace;
  ways: OtherWays;
}) {
  const { t, i18n } = useTranslation("desktopLanding");
  const answering = useKnownServices();
  const messengerOff = useServiceTurnedOff("messenger");
  if (answering === null) return null;
  return (
    <>
      {SERVICE_CARDS.map(({ service, path, title, kinds }) => answering.includes(service)
        ? <ServiceCard key={service} card={service} title={t(title)} icon={<ServiceIcon service={service} />} kinds={t(kinds)}
          mark={<EarlyAccessMark language={i18n.resolvedLanguage} />} path={path} inApp={inApp} open={open} ways={ways} />
        : service === "messenger" && !messengerOff ? <MessengerBuilding key={service} /> : null)}
    </>
  );
}

/** The messenger where the server doesn't run it: being built, which the line under its name says, and more once pressed. */
function MessengerBuilding() {
  const { t } = useTranslation("desktopLanding");
  const [pressed, setPressed] = useState(false);
  return (
    <ChooserCell name={t("messenger")} icon={<ServiceIcon service="messenger" />} about={t("messengerKinds")} building={t("building")}
      line={t(pressed ? "messengerBuilding" : "messengerSoon")} onPress={() => setPressed(true)}
      attributes={{ "data-desktop-landing-card": "messenger", "data-desktop-landing-building": true }} />
  );
}
