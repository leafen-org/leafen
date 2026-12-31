import { heldParens } from "@/lib/heldParens";
import { useTranslation } from "react-i18next";
import guide from "./SetupOutsideGuide.module.css";
import { useSetupStart } from "./SetupCodePlace";

const COMPOSE_COMMAND = "docker compose exec leafen leafen setup link";
const PROGRAM_COMMAND = "leafen setup link";

/** The command that names the server's owner again, run where the server is as the others are. */
export function ServerOwnerCommand() {
  const { t } = useTranslation("authGate");
  const command = t("setOwnerCommand");
  return (
    <ul className={guide.places} data-server-owner-command>
      <li>{t("setupLinkPlaceCompose")} <code className={guide.command}>{`docker compose exec leafen ${command}`}</code></li>
      <li>{t("setupLinkPlaceDocker")} <code className={guide.command}>{t("setOwnerDockerCommand", { command })}</code></li>
      <li>{t("setupLinkPlaceProgram")} <code className={guide.command}>{command}</code></li>
    </ul>
  );
}

/**
 * Where a server install shows again what lets a person in when the window
 * the install command ran in is gone (sending people to find a code in the
 * server's log loses nearly all of them): the first
 * setup's link from outside (SetupOutsideGuide, SetupCodeField) or an
 * administrator's one-time code (AdministratorWayBack). First the one
 * command that prints only that (`leafen setup link`), as Docker Compose,
 * any other Docker and the program alone run it; then where to click on a
 * NAS's or a desktop's container screen, which shows what the server
 * printed. A server on a hosting platform it knows names that platform's
 * place alone, in its words: Railway lists the template's setup link among
 * the service's variables (LEAFEN_SETUP_LINK), and a server deployed there
 * without one prints it in the deployment's own screen.
 */
export function SetupLinkPlaces({ what = "link" }: { what?: "link" | "code" }) {
  const { t } = useTranslation("authGate");
  const { codeGiven, platform } = useSetupStart();
  if (what === "link" && platform === "railway") {
    return (
      <ul className={guide.places} data-server-log-places="railway">
        <li>{heldParens(t(codeGiven ? "setupLinkPlaceRailwayVariable" : "setupLinkPlaceRailway"))}</li>
      </ul>
    );
  }
  const code = what === "code";
  return (
    <ul className={guide.places} data-server-log-places>
      <li>{t("setupLinkPlaceCompose")} <code className={guide.command}>{COMPOSE_COMMAND}</code></li>
      <li>{t("setupLinkPlaceDocker")} <code className={guide.command}>{t("setupLinkDockerCommand")}</code></li>
      <li>{t("setupLinkPlaceProgram")} <code className={guide.command}>{PROGRAM_COMMAND}</code></li>
      <li>{heldParens(t(code ? "administratorCodePlaceSynology" : "setupLinkPlaceSynology"))}</li>
      <li>{heldParens(t(code ? "administratorCodePlaceDockerDesktop" : "setupLinkPlaceDockerDesktop"))}</li>
    </ul>
  );
}
