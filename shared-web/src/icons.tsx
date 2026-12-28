// Leafen's one set of icons for the services' screens — the drive's, the
// office's and the messenger's. Each service keeps its own icon places and
// their sizes, and draws every one of them from here, so an icon means and
// looks the same in every service and alongside the documents'
// (web/src/icons/leafen, drawn by the same rule on the same Phosphor release).
// A service never imports Phosphor itself
// (scripts/check-web-app-boundaries.mjs).
//
// The rule, one for every icon:
//   - size: its box in px, the place's size in its service, 20 by default;
//   - weight: Phosphor's regular, and its fill for a chosen or on state only
//     (the chosen row of a sidebar, a starred star, a pinned pin) — no other
//     weight; a mark of lines alone (a check, an ✕, a letter, a list) has no
//     filled form and stays as it is (lineMark);
//   - lines: Phosphor's own from 18px (1.25px at 20); below 18px they are
//     drawn heavier, 1.3px at 16 scaling with the size, as small marks are,
//     so a 14px caret does not fade beside its words;
//   - colour: the text's (currentColor) — a screen colours an icon with CSS;
//   - a screen reader passes it over unless it is given a label, for an icon
//     that stands alone where no labelled control names it.
//
// The rule is drawn in iconRule.tsx; the icons of files, of talk and of work
// stand in iconsFiles.tsx, iconsTalk.tsx and iconsWork.tsx, the groups of emoji's in iconsEmoji.tsx, all of them named
// from here.
//
// An icon is named for what it shows or means, not for the place it stands:
// a drive's Share and a messenger's "add people" are both AddPersonIcon. The
// few marks Phosphor has no glyph for are drawn here on its grid, lines and
// corners as its own (drawnOver). A drive's coloured kind tiles are its own.
import {
  AddressBook,
  ArrowBendUpRight,
  ArrowCircleDown,
  ArrowDown,
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  ArrowSquareOut,
  ArrowUpRight,
  ArrowUUpLeft,
  Bell,
  BellRinging,
  Buildings,
  CalendarBlank,
  CaretDown,
  CaretLeft,
  CaretRight,
  CaretUp,
  CaretUpDown,
  ChartBar,
  Check,
  CheckCircle,
  Circle,
  CirclesThree,
  Clock,
  ClockCounterClockwise,
  Cloud,
  CloudSlash,
  CornersIn,
  CornersOut,
  DotsThree,
  DotsThreeVertical,
  EnvelopeSimple,
  GearSix,
  Gift,
  Globe,
  HourglassSimple,
  House,
  Info,
  Key,
  Keyboard,
  Lightning,
  List,
  MagnifyingGlass,
  Moon,
  Phone,
  Plus,
  Question,
  Robot,
  ShareNetwork,
  Shield,
  ShieldCheck,
  SlidersHorizontal,
  Sparkle,
  SquaresFour,
  TrendUp,
  User,
  UserMinus,
  UserPlus,
  Users,
  UsersThree,
  Warning,
  Wrench,
  WarningOctagon,
  X,
} from "@phosphor-icons/react";
import { draw, lineMark, type LeafenIcon } from "./iconRule";

export type { LeafenIcon, LeafenIconProps } from "./iconRule";
// The rest of the set, by what they are of.
export * from "./iconsFiles";
export * from "./iconsEmoji";
export * from "./iconsTalk";
export * from "./iconsWork";

// Every icon is a function of its own, so a service's build carries only the
// icons it draws.

// Directions and small marks.
/** Back: a history's, a page's. */
export const ArrowLeftIcon: LeafenIcon = (props) => draw(ArrowLeft, "arrow-left", props);
/** Forward in a history. */
export const ArrowRightIcon: LeafenIcon = (props) => draw(ArrowRight, "arrow-right", props);
/** Moving something up, or down, a list. */
export const ArrowUpIcon: LeafenIcon = (props) => draw(ArrowUp, "arrow-up", props);
export const ArrowDownIcon: LeafenIcon = (props) => draw(ArrowDown, "arrow-down", props);
export const CaretDownIcon: LeafenIcon = (props) => draw(CaretDown, "caret-down", props);
export const CaretUpIcon: LeafenIcon = (props) => draw(CaretUp, "caret-up", props);
export const CaretUpDownIcon: LeafenIcon = (props) => draw(CaretUpDown, "caret-up-down", props);
export const CaretLeftIcon: LeafenIcon = (props) => draw(CaretLeft, "caret-left", props);
export const CaretRightIcon: LeafenIcon = (props) => draw(CaretRight, "caret-right", props);
export const CloseIcon: LeafenIcon = (props) => lineMark(X, "close", props);
export const CheckIcon: LeafenIcon = (props) => lineMark(Check, "check", props);
/** Done, as a to-do's: a check in a circle. */
export const CircleIcon: LeafenIcon = (props) => draw(Circle, "circle", props);
export const CheckCircleIcon: LeafenIcon = (props) => draw(CheckCircle, "check-circle", props);
export const PlusIcon: LeafenIcon = (props) => lineMark(Plus, "plus", props);
/** More, three dots across. */
export const MoreIcon: LeafenIcon = (props) => lineMark(DotsThree, "more", props);
/** More, three dots down. */
export const MoreVerticalIcon: LeafenIcon = (props) => lineMark(DotsThreeVertical, "more-vertical", props);
/** Opens in a new tab or window. */
export const OpenInNewIcon: LeafenIcon = (props) => draw(ArrowSquareOut, "open-in-new", props);
/** A shortcut to a file or a folder, an arrow up and out. */
export const ShortcutIcon: LeafenIcon = (props) => draw(ArrowUpRight, "shortcut", props);
/** Passes a message or a file on, a bent arrow. */
export const ForwardIcon: LeafenIcon = (props) => draw(ArrowBendUpRight, "forward", props);
/** Puts back what went: a deleted canvas or list. */
export const UndoIcon: LeafenIcon = (props) => draw(ArrowUUpLeft, "undo", props);

// A screen's frame.
/** The main menu, three lines. */
export const MenuIcon: LeafenIcon = (props) => lineMark(List, "menu", props);
export const SearchIcon: LeafenIcon = (props) => draw(MagnifyingGlass, "search", props);
/** A search's options, sliders. */
export const SearchOptionsIcon: LeafenIcon = (props) => draw(SlidersHorizontal, "search-options", props);
export const HelpIcon: LeafenIcon = (props) => draw(Question, "help", props);
export const InfoIcon: LeafenIcon = (props) => draw(Info, "info", props);
export const SettingsIcon: LeafenIcon = (props) => draw(GearSix, "settings", props);
export const HomeIcon: LeafenIcon = (props) => draw(House, "home", props);
/** Notifications and activity, a bell. */
export const NotificationsIcon: LeafenIcon = (props) => draw(Bell, "notifications", props);
/** Notified of everything there, a bell that rings. */
export const NotifyAllIcon: LeafenIcon = (props) => draw(BellRinging, "notify-all", props);
/** Notifications paused, a moon. */
export const DoNotDisturbIcon: LeafenIcon = (props) => draw(Moon, "do-not-disturb", props);
/** Recent, a later time, a schedule. */
export const ClockIcon: LeafenIcon = (props) => draw(Clock, "clock", props);
/** A day, or picking one. */
export const CalendarIcon: LeafenIcon = (props) => draw(CalendarBlank, "calendar", props);
/** For a while only, an hourglass: a channel that ends on its own. */
export const HourglassIcon: LeafenIcon = (props) => draw(HourglassSimple, "hourglass", props);
/** Versions and restoring an earlier one, a clock turned back. */
export const HistoryIcon: LeafenIcon = (props) => draw(ClockCounterClockwise, "history", props);
export const KeyboardIcon: LeafenIcon = (props) => draw(Keyboard, "keyboard", props);
/** Administration, a shield. */
export const AdminIcon: LeafenIcon = (props) => draw(Shield, "admin", props);
/** Security, a shield with a check. */
export const ShieldIcon: LeafenIcon = (props) => draw(ShieldCheck, "shield", props);
/** A file's sharing history (the activity dashboard's), and its viewers over the days. */
export const ShareHistoryIcon: LeafenIcon = (props) => draw(ShareNetwork, "share-history", props);
export const TrendIcon: LeafenIcon = (props) => draw(TrendUp, "trend", props);
/** Usage in numbers, a bar chart. */
export const ChartIcon: LeafenIcon = (props) => draw(ChartBar, "chart", props);
/** A key a program signs in with. */
export const KeyIcon: LeafenIcon = (props) => draw(Key, "key", props);
/** Apps, four squares. */
export const AppsIcon: LeafenIcon = (props) => draw(SquaresFour, "apps", props);
/** An app's or a bot's own account, a robot. */
export const RobotIcon: LeafenIcon = (props) => draw(Robot, "robot", props);
/** Steps that run by themselves, a bolt. */
export const WorkflowIcon: LeafenIcon = (props) => draw(Lightning, "workflow", props);
/** Workspaces, three circles. */
export const WorkspacesIcon: LeafenIcon = (props) => draw(CirclesThree, "workspaces", props);
/** Storage, a cloud. */
export const StorageIcon: LeafenIcon = (props) => draw(Cloud, "storage", props);
/** Spam, a warning octagon. */
export const SpamIcon: LeafenIcon = (props) => draw(WarningOctagon, "spam", props);
/** A warning before something goes wrong or is lost, a triangle. */
export const WrenchIcon: LeafenIcon = (props) => draw(Wrench, "wrench", props);
export const WarningIcon: LeafenIcon = (props) => draw(Warning, "warning", props);
/** The server doesn't answer, or this device has no connection: a cloud struck out. */
export const OfflineIcon: LeafenIcon = (props) => draw(CloudSlash, "offline", props);
/** Kept on this device, to open without the server: an arrow down in a circle, filled where all is here. */
export const OnDeviceIcon: LeafenIcon = (props) => draw(ArrowCircleDown, "on-device", props);
/** Fills the screen. */
export const FullScreenIcon: LeafenIcon = (props) => lineMark(CornersOut, "full-screen", props);
/** Leaves the filled screen. */
export const ExitFullScreenIcon: LeafenIcon = (props) => lineMark(CornersIn, "exit-full-screen", props);

// People.
export const PersonIcon: LeafenIcon = (props) => draw(User, "person", props);
/** People, shared with someone. */
export const PeopleIcon: LeafenIcon = (props) => draw(Users, "people", props);
/** Adds people, shares with them. */
export const AddPersonIcon: LeafenIcon = (props) => draw(UserPlus, "add-person", props);
/** Takes someone off a list they are on. */
export const RemovePersonIcon: LeafenIcon = (props) => draw(UserMinus, "remove-person", props);
/** A directory of people. */
export const DirectoryIcon: LeafenIcon = (props) => draw(AddressBook, "directory", props);
/** A named group of people, three of them. */
export const UserGroupIcon: LeafenIcon = (props) => draw(UsersThree, "user-group", props);
/** People or places of another organization, its buildings. */
export const ExternalIcon: LeafenIcon = (props) => draw(Buildings, "external", props);
/** Anyone, inside or out: whoever has the link, the web. */
export const GlobeIcon: LeafenIcon = (props) => draw(Globe, "globe", props);
/** An email address, or mail to someone. */
export const EnvelopeIcon: LeafenIcon = (props) => draw(EnvelopeSimple, "envelope", props);
/** A phone number. */
export const PhoneIcon: LeafenIcon = (props) => draw(Phone, "phone", props);
/** A day to celebrate, a gift. */
export const GiftIcon: LeafenIcon = (props) => draw(Gift, "gift", props);
/** Someone or something new, sparkles. */
export const SparkleIcon: LeafenIcon = (props) => draw(Sparkle, "sparkle", props);
