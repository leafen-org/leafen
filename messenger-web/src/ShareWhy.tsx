// Why a channel wasn't shared with another organization or taken from one,
// and, when this server has no outside access, the one press that opens it:
// server administration › outside access.
import { ownPlaceLink } from "@leafen/shared-web/ownPlaces";
import { whyWords } from "./FailedLine";
import type { Words } from "./words";

export function ShareWhy({ t, why }: { t: Words; why: string }) {
  return (
    <p className="m-start-error" role="alert">
      {whyWords(t, why)}
      {why === "outside_access_off" && (
        <>
          {" "}
          <a {...ownPlaceLink("/server/tunnel")}>{t("outsideAccessOpen")}</a>
        </>
      )}
    </p>
  );
}
