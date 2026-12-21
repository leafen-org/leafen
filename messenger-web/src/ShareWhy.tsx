// Why a channel wasn't shared with another organization or taken from one,
// or a file another organization's server keeps doesn't open, and, when this
// server has no outside access or only an address read on the way, the one
// press that opens it at an https address of Leafen's own: server
// administration › outside access.
import { ownPlaceLink } from "@leafen/shared-web/ownPlaces";
import { whyWords } from "./FailedLine";
import type { Words } from "./words";

export function ShareWhy({ t, why, className = "m-start-error" }: { t: Words; why: string; className?: string }) {
  return (
    <p className={className} role="alert">
      {whyWords(t, why)}
      {(why === "outside_access_off" || why === "plain_address") && (
        <>
          {" "}
          <a {...ownPlaceLink("/server/tunnel")}>{t("outsideAccessOpen")}</a>
        </>
      )}
    </p>
  );
}
