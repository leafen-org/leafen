import {
  ArrowCircleUp as PhosphorArrowCircleUp,
  Buildings as PhosphorBuildings,
  UserSwitch as PhosphorUserSwitch,
  TreeStructure as PhosphorTreeStructure,
  ClipboardText as PhosphorClipboardText,
  HardDrives as PhosphorHardDrives,
  Swap as PhosphorSwap,
  ClockCounterClockwise as PhosphorClockCounterClockwise,
  SquaresFour as PhosphorSquaresFour,
  MapTrifold as PhosphorMapTrifold,
  SignIn as PhosphorSignIn,
  UsersThree as PhosphorUsersThree,
  HardDrive as PhosphorHardDrive,
} from "@phosphor-icons/react";
import { PhosphorIconSvg, type LeafenIconProps } from "./iconPrimitives";

// The server settings' section marks, of the same kind as the workspace
// settings' section marks.
export const ServerUpdatesIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorArrowCircleUp} />
);

export const ServerWorkspacesIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorBuildings} />
);

// The settings window's line to the server management page, and that page's
// own mark: one server.
export const ServerAdminIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorHardDrive} />
);

// Settings › 서버 계정 (the accounts this device holds on other servers) and
// › 조직 (an organization's policies and domains), in the same kind of mark.
export const ServerAccountsIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorUserSwitch} />
);

export const OrganizationIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorTreeStructure} />
);

export const ServerAuditIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorClipboardText} />
);

export const ServerDataIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorHardDrives} />
);

export const ServerStandbyIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorSwap} />
);

export const ServerRestoreIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorClockCounterClockwise} />
);

// An archived teamspace comes back with a clock turning back (the settings
// table's "팀스페이스 복원"), 14 wide in a 16 box beside a button's words.
export const TeamspaceRestoreIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorClockCounterClockwise} glyphWidth={14} />
);

export const ServerAppsIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorSquaresFour} />
);

export const ServerMapIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorMapTrifold} />
);

export const ServerProvidersIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorSignIn} />
);

// Signing in from a published site's "⋯": an arrow into a door.
export const SignInIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorSignIn} />
);

export const ServerUsersIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorUsersThree} />
);
