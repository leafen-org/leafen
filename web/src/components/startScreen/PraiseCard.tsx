import { useState } from "react";
import { useTranslation } from "react-i18next";
import { markPraiseCardPressed, useDisplayPreferences } from "@/lib/displayPreferences";
import { DEFAULT_LEGAL_LINKS } from "@/lib/legalLinks";
import { fetchRuntimeConfig, keptRuntimeConfig } from "@/lib/runtimeConfigService";
import { useRuntimeConfig } from "@/lib/useRuntimeConfig";
import type { Session } from "@/types";
import type { StartCell } from "./StartCell";
import screen from "./StartScreen.module.css";
import css from "./PraiseCard.module.css";

const REPOSITORY = DEFAULT_LEGAL_LINKS.sourceUrl;
/** The discussion where people say a word about Leafen. */
const KIND_WORDS = `${REPOSITORY}/discussions/44`;

/**
 * Whether the start screen has the praise card: for the server's
 * administrators alone, unless the server turned it off — the administrator's
 * switch, or LEAFEN_SPONSOR_CREDIT=off over it (the runtime settings'
 * githubSupportLine). Till the settings are read it goes by what the server
 * last said here, so the places beside it stand still as they come.
 */
export function usePraiseCardShown(administrator: boolean): boolean {
  const [before] = useState(() => fetchRuntimeConfig.loaded() ?? keptRuntimeConfig());
  const config = useRuntimeConfig() ?? before;
  return administrator && Boolean(config?.githubSupportLine);
}

/**
 * "칭찬 한마디 남겨 주세요", Leafen's one ask in the app: a card in the last
 * cells of the grid's first line, which the places go around, so it covers
 * none of them. A thin line parts it in two, each pressed by itself: the words
 * open the discussion where people leave a kind word, the star Leafen's public
 * repository, each in a new tab with no referrer, and where a press went is
 * told to no one. It stays, with nothing to close it; once this administrator
 * pressed either — kept with their account, so on every device — it is a small
 * pill in one cell, still in two, as it is from the first in a narrower
 * window, and a phone has none. It is no place of the person's: it is neither
 * moved nor hidden and has no menu, and the search's keys light each half as
 * they do the places (StartScreen.tsx, by `litOf`).
 */
export function PraiseCard({ session, litOf }: { session: Session; litOf(key: string): NonNullable<Parameters<typeof StartCell>[0]["lit"]> }) {
  const { t } = useTranslation("desktopLanding");
  const { praiseCardPressed } = useDisplayPreferences();
  const pressed = () => markPraiseCardPressed(session);
  const half = (key: string, href: string) => {
    const lit = litOf(key);
    return {
      id: lit.id, href, target: "_blank", rel: "noopener noreferrer", referrerPolicy: "no-referrer", draggable: false, tabIndex: -1,
      "data-start-part": "", "data-start-key": lit.key, "data-start-press": "", "data-lit": lit.now ? "" : undefined, "data-tip-of": "[data-start-praise]",
      // The wheel's button opens it too, with no click of its own.
      onClick: pressed, onAuxClick: (event: { button: number }) => { if (event.button === 1) pressed(); },
    } as const;
  };
  const title = t("start.praise.title"), about = t("start.praise.about");
  return (
    <div className={`${screen.cell} ${css.place}`} role="listitem" data-start-apart="" data-small={praiseCardPressed ? "" : undefined}>
      <div className={css.card} data-start-praise="">
        <a className={`${css.half} ${css.word}`} {...half("start:praise", KIND_WORDS)} aria-label={t("start.praise.label", { title, about })}
          data-icon-tip={t("start.praise.opens")} data-tip-keys={t("start.praise.account")}>
          <GitHubMark />
          <span className={css.words}>
            <span className={css.title}>{title}</span>
            <span className={css.about}>{about}</span>
          </span>
        </a>
        <a className={`${css.half} ${css.give}`} {...half("start:star", REPOSITORY)} aria-label={t("start.star.label")}
          data-icon-tip={t("start.star.opens", { address: REPOSITORY.replace("https://", "") })} data-tip-keys={t("start.star.account")}>
          <Star />
        </a>
      </div>
    </div>
  );
}

function Star() {
  return (
    <svg className={css.star} viewBox="0 0 24 24" aria-hidden="true">
      <path d="M12 3.2l2.7 5.6 6.1.8-4.5 4.2 1.1 6.1L12 17l-5.4 2.9 1.1-6.1L3.2 9.6l6.1-.8z" strokeWidth="2" strokeLinejoin="round" />
    </svg>
  );
}

/** GitHub's own mark: @primer/octicons 19.44.0 mark-github-24 (https://github.com/primer/octicons, MIT License, Copyright (c) 2026 GitHub Inc.). */
function GitHubMark() {
  return (
    <svg className={css.mark} viewBox="0 0 24 24" aria-hidden="true">
      <path d="M10.226 17.284c-2.965-.36-5.054-2.493-5.054-5.256 0-1.123.404-2.336 1.078-3.144-.292-.741-.247-2.314.09-2.965.898-.112 2.111.36 2.83 1.01.853-.269 1.752-.404 2.853-.404 1.1 0 1.999.135 2.807.382.696-.629 1.932-1.1 2.83-.988.315.606.36 2.179.067 2.942.72.854 1.101 2 1.101 3.167 0 2.763-2.089 4.852-5.098 5.234.763.494 1.28 1.572 1.28 2.807v2.336c0 .674.561 1.056 1.235.786 4.066-1.55 7.255-5.615 7.255-10.646C23.5 6.188 18.334 1 11.978 1 5.62 1 .5 6.188.5 12.545c0 4.986 3.167 9.12 7.435 10.669.606.225 1.19-.18 1.19-.786V20.63a2.9 2.9 0 0 1-1.078.224c-1.483 0-2.359-.808-2.987-2.313-.247-.607-.517-.966-1.034-1.033-.27-.023-.359-.135-.359-.27 0-.27.45-.471.898-.471.652 0 1.213.404 1.797 1.235.45.651.921.943 1.483.943.561 0 .92-.202 1.437-.719.382-.381.674-.718.944-.943" />
    </svg>
  );
}
