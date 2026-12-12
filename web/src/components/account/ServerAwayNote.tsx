import { useTranslation } from "react-i18next";

import { CloudOffIcon } from "@/icons/leafen";
import { useConnectionKnownLost } from "@/lib/offlinePill";
import { useServerKnownAway } from "@/lib/serverAwayMemory";

import own from "./AccountServerProfiles.module.css";

/**
 * "서버 연결 없음" with the sidebar's struck-out cloud on a server account's
 * row while its server doesn't answer: the one in use as its top bar says
 * "오프라인", another as the server accounts' check last found it
 * (serverAwayMemory.ts) — before it is opened, not after a screen of what
 * this device kept looked live.
 */
export function ServerAwayNote({ server, active }: { server: string; active: boolean }) {
  const { t } = useTranslation("syncStatusBadge");
  const lost = useConnectionKnownLost();
  const known = useServerKnownAway(server);
  if (!(active ? lost : known)) return null;
  return (
    <span className={own.away} data-server-profile-away>
      <CloudOffIcon size="small" aria-hidden="true" />
      {t("offlineMark.title")}
    </span>
  );
}
