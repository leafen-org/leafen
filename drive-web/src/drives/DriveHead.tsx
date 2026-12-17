// The head of a shared drive's page, as the original's: its picture, its
// name with the drive's menu under it and how many members it has, and by
// the page's own buttons the one for its members.
import { useState } from "react";
import { createPortal } from "react-dom";
import type { SharedDrive } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { useDriveActions } from "./driveActions";
import { DriveFace } from "./DriveFace";
import "./drives.css";

export function DriveHead({ drive }: { drive: SharedDrive }) {
  const actions = useDriveActions();
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const count = drive.memberCount ?? 0;
  return (
    <span className="drive-head">
      <DriveFace drive={drive} size={56} />
      <span className="drive-titles">
        <button
          className="drive-name" aria-haspopup="menu"
          onClick={(event) => {
            const { left, bottom } = event.currentTarget.getBoundingClientRect();
            setMenu({ items: actions.menu(drive), x: left, y: bottom });
          }}
        >
          <span>{drive.name}</span> <Icon name="drop" size={24} />
        </button>
        <span className="drive-count">{count === 1 ? t("drives.memberOne") : t("drives.memberCount", { count })}</span>
      </span>
      {/* Over the page: its head stays over what scrolls, the list's chips with it. */}
      {/* As wide as the original's, 320, its keys at the right. */}
      {menu && createPortal(<Menu className="item-menu" items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} />, document.body)}
    </span>
  );
}

/** Opens a shared drive's members, from its page's head. */
export function MembersButton({ drive }: { drive: SharedDrive }) {
  const actions = useDriveActions();
  return (
    <button className="text-button members-link" onClick={() => actions.members(drive)}>
      {t(drive.capabilities.canManageMembers ? "drives.manageMembers" : "drives.viewMembers")}
    </button>
  );
}
