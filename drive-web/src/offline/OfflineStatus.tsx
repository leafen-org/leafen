// Offline in the head of every screen, where it is on: ready, getting files
// to this device, or without the server — and what that leaves one with.
import { useRef, useState } from "react";
import { madeHere } from "@leafen/shared-web/offlineKept";
import { endOf } from "@leafen/shared-web/readingSides";
import { FOLDER, type DriveFile } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { go } from "../router";
import { useOffline } from "./offline";
import "./offline.css";

export function OfflineStatus() {
  const { on, away, list, progress, waiting } = useOffline();
  const button = useRef<HTMLButtonElement>(null);
  const [menu, setMenu] = useState<{ end: number; y: number } | null>(null);
  if (!on) return null;
  const count = list?.files.length ?? 0;
  const reads = list?.files.filter((file) => file.reads).length ?? 0;
  const label = away ? t("offline.away") : progress ? t("offline.keeping", { done: progress.done, of: progress.of }) : t("offline.ready");
  const open = () => {
    const at = button.current!.getBoundingClientRect();
    setMenu({ end: endOf(at), y: at.bottom + 4 });
  };
  return (
    <>
      <button ref={button} className={away ? "offline-away" : "icon-button"} aria-label={label} title={label} aria-haspopup="menu" onClick={open}>
        <Icon name={away ? "offline" : "onDevice"} size={away ? 18 : undefined} filled={!away && !progress} />
        {away && t("offline.title")}
      </button>
      {menu && (
        <Menu
          items={[
            { label, heading: true },
            { label: t("offline.files", { count }), hint: reads ? t("offline.reads", { count: reads }) : t(away ? "offline.awayHint" : "offline.readyHint"), disabled: true },
            ...(waiting ? ([{ label: t("offline.waiting", { count: waiting }), hint: t("offline.waitingHint"), disabled: true }] as MenuItem[]) : []),
            "separator",
            { label: t("offline.settings"), icon: "settings", onSelect: () => go("/drive/settings") },
          ]}
          end={menu.end}
          y={menu.y}
          onClose={() => setMenu(null)}
        />
      )}
    </>
  );
}

/** The mark of a file that is on this device, beside its name; a folder opens without one (offline.css dims the rest). */
export function OnDevice({ file }: { file: DriveFile }) {
  const { on, list } = useOffline();
  if (!on) return null;
  if (file.mimeType === FOLDER) return <span hidden data-here />;
  return madeHere(file.id) || list?.files.some((each) => each.id === file.id) ? (
    <span className="on-device" data-here>
      <Icon name="onDevice" size={16} filled label={t("offline.mark")} />
    </span>
  ) : null;
}
