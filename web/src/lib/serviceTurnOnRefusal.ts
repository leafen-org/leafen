import { i18next } from "@/i18n";
import { administratorErrorCodes } from "@/administratorWire.generated";
import { errorField } from "@/lib/errorField";

// Why a service an administrator turned on stays off, said as the server
// classed it (internal/app/administrator_service_switches.go): beside the
// refusal itself, or in the service's line where it took long to come on.

const SAID: Readonly<Record<string, string>> = {
  "no-room": "noRoom", "no-write": "noWrite", "no-copy": "noCopy", newer: "newer", step: "step", accounts: "accounts", stopping: "stopping",
};

/** Why it stays off, by the server's name for the cause; one with none of its own says that it couldn't be turned on. */
export function serviceStaysOffText(cause: string): string {
  const why = Object.hasOwn(SAID, cause) ? i18next.t(`desktopLanding:start.on.failed.${SAID[cause]}`) : "";
  return [i18next.t("desktopLanding:start.on.failed.staysOff"), why].filter(Boolean).join(" ");
}

/** The same of a request the server refused so, null for any other failure. */
export function serviceTurnOnRefusalText(error: unknown): string | null {
  if (errorField(error, "code") !== administratorErrorCodes.serviceTurnOnFailed) return null;
  const cause = errorField(error, "causeKey");
  return serviceStaysOffText(typeof cause === "string" ? cause : "");
}
