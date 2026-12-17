// Leafen's one set of icons for the services' screens — the drive's, the
// office's and the messenger's. Each service keeps the original service's
// icon places and their sizes, and draws every one of them from here, so an
// icon means and looks the same in every service and alongside the
// documents' (web/src/icons/leafen, drawn by the same rule on the same
// Phosphor release). A service never imports Phosphor itself
// (scripts/check-web-app-boundaries.mjs).
//
// The rule, one for every icon:
//   - size: its box in px, the place's size in the original service, 20 by
//     default;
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
// An icon is named for what it shows or means, not for the place it stands:
// a drive's Share and a messenger's "add people" are both AddPersonIcon. The
// few marks Phosphor has no glyph for are drawn here on its grid, lines and
// corners as its own (drawnOver). A drive's coloured kind tiles stay the
// drive's own.
import {
  AddressBook,
  Archive,
  ArrowBendUpRight,
  ArrowCircleDown,
  ArrowClockwise,
  ArrowCounterClockwise,
  ArrowDown,
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  ArrowSquareOut,
  ArrowUpRight,
  ArrowsClockwise,
  ArrowsDownUp,
  At,
  Bell,
  BookmarkSimple,
  Broom,
  Buildings,
  CalendarBlank,
  CaretDown,
  CaretLeft,
  CaretRight,
  CaretUp,
  ChartBar,
  ChatCenteredText,
  ChatText,
  Chats,
  Check,
  CheckCircle,
  CheckSquare,
  CirclesThree,
  Clock,
  ClockCounterClockwise,
  ClosedCaptioning,
  Cloud,
  CloudSlash,
  Code,
  CodeBlock,
  Copy,
  CornersIn,
  CornersOut,
  DotsThree,
  DotsThreeVertical,
  DownloadSimple,
  EnvelopeSimple,
  Eraser,
  Eye,
  EyeSlash,
  File,
  Files,
  FolderOpen,
  FolderSimple,
  FolderSimplePlus,
  FunnelSimple,
  GearSix,
  Gift,
  Globe,
  HardDrive,
  HardDrives,
  Hash,
  Headphones,
  HourglassSimple,
  House,
  IdentificationCard,
  Info,
  Kanban,
  Key,
  Keyboard,
  Laptop,
  Lightning,
  LinkSimple,
  List,
  ListBullets,
  ListNumbers,
  LockSimple,
  MagnifyingGlass,
  MagnifyingGlassMinus,
  MagnifyingGlassPlus,
  Microphone,
  MicrophoneSlash,
  Minus,
  MonitorArrowUp,
  Moon,
  NotePencil,
  Notepad,
  PaintBrush,
  PaperPlaneRight,
  Paragraph,
  Pause,
  PencilSimple,
  Phone,
  PhoneDisconnect,
  Play,
  Plus,
  Printer,
  Prohibit,
  PushPin,
  Question,
  Quotes,
  RadioButton,
  Robot,
  ShareNetwork,
  Shield,
  ShieldCheck,
  SlidersHorizontal,
  Smiley,
  Sparkle,
  SpeakerHigh,
  SpeakerSlash,
  Square,
  SquaresFour,
  Star,
  Stop,
  Sun,
  Table,
  TagSimple,
  TextAa,
  TextAlignLeft,
  TextB,
  TextItalic,
  TextStrikethrough,
  TextUnderline,
  Trash,
  TrendUp,
  UploadSimple,
  User,
  UserPlus,
  Users,
  UsersThree,
  VideoCamera,
  VideoCameraSlash,
  Warning,
  WarningOctagon,
  X,
  type Icon as PhosphorGlyph,
} from "@phosphor-icons/react";
import type { ComponentPropsWithoutRef, ReactNode } from "react";

export type LeafenIconProps = Omit<ComponentPropsWithoutRef<"svg">, "children" | "color"> & {
  /** Its box in px: the place's size in the original service. 20 by default. */
  size?: number;
  /** A chosen or on state's glyph — the chosen row of a sidebar, a starred star: Phosphor's fill. */
  filled?: boolean;
  /** Words for a screen reader, for an icon no labelled control names; without them it is passed over. */
  label?: string;
};

export type LeafenIcon = (props: LeafenIconProps) => ReactNode;

/** Phosphor draws on a 256-unit view, its regular lines 16 units wide. */
const REGULAR_LINE = 16;

/** Below this many px an icon's lines are drawn heavier (smallMarkOutline). */
const SMALL_MARK = 18;

/**
 * The outline, in Phosphor's units, that takes a regular glyph's lines to
 * the small marks' 1.3px at 16 (20.8 of 256 units) below 18px, scaling with
 * the size: drawn round every line of the glyph in its own colour, it widens
 * each by itself. Nothing at 18px and above, and nothing for a filled glyph,
 * which has no lines to widen.
 */
function smallMarkOutline(size: number, filled: boolean): number {
  if (filled || size >= SMALL_MARK) return 0;
  return Math.round(((1.3 / 16) * 256 - REGULAR_LINE) * 100) / 100;
}

/** A Phosphor glyph drawn by the rule above, and any `lines` drawn over it (drawnOver). */
function draw(
  Glyph: PhosphorGlyph,
  glyph: string,
  { size = 20, filled = false, label, ...rest }: LeafenIconProps,
  lines?: string,
) {
  const outline = smallMarkOutline(size, filled);
  const weight = filled ? "fill" : "regular";
  return (
    <Glyph
      {...rest}
      size={size}
      weight={weight}
      {...(outline
        ? ({ stroke: "currentColor", strokeWidth: outline, strokeLinecap: "round", strokeLinejoin: "round" } as const)
        : {})}
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
      data-leafen-icon="true"
      data-leafen-icon-source={lines ? "leafen" : "phosphor"}
      data-leafen-icon-weight={weight}
      data-leafen-icon-size={size}
      data-leafen-icon-glyph={glyph}
    >
      {lines && (
        <path d={lines} fill="none" stroke="currentColor" strokeWidth={REGULAR_LINE + outline} strokeLinecap="round" strokeLinejoin="round" />
      )}
    </Glyph>
  );
}

/**
 * A mark Phosphor has no glyph for: one of its glyphs with lines drawn over
 * it on its 256-unit grid, as wide as its own and with its round ends and
 * corners. Such a mark is an action, never a chosen state, so it has no
 * filled form: it is drawn the same with `filled`.
 */
const drawnOver = (Glyph: PhosphorGlyph, glyph: string, lines: string, { filled: _filled, ...props }: LeafenIconProps) =>
  draw(Glyph, glyph, props, lines);

/**
 * A mark of lines alone — a check, an ✕, a hash, a letter, a list. Phosphor's
 * fill for it is the mark cut out of a filled square, no chosen state of the
 * mark, so it is drawn the same with `filled`.
 */
const lineMark = (Glyph: PhosphorGlyph, glyph: string, { filled: _filled, ...props }: LeafenIconProps) => draw(Glyph, glyph, props);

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
export const CaretLeftIcon: LeafenIcon = (props) => draw(CaretLeft, "caret-left", props);
export const CaretRightIcon: LeafenIcon = (props) => draw(CaretRight, "caret-right", props);
export const CloseIcon: LeafenIcon = (props) => lineMark(X, "close", props);
export const CheckIcon: LeafenIcon = (props) => lineMark(Check, "check", props);
/** Done, as a to-do's: a check in a circle. */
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

// Files and folders.
export const DriveIcon: LeafenIcon = (props) => draw(HardDrive, "drive", props);
/** A drive shared by a team. */
export const SharedDriveIcon: LeafenIcon = (props) => draw(HardDrives, "shared-drive", props);
export const FileIcon: LeafenIcon = (props) => draw(File, "file", props);
export const FilesIcon: LeafenIcon = (props) => draw(Files, "files", props);
export const FolderIcon: LeafenIcon = (props) => draw(FolderSimple, "folder", props);
/** Opens a file from a folder. */
export const FolderOpenIcon: LeafenIcon = (props) => draw(FolderOpen, "folder-open", props);
export const NewFolderIcon: LeafenIcon = (props) => draw(FolderSimplePlus, "new-folder", props);
/** Moves to a folder: a folder with an arrow across it. */
export const MoveIcon: LeafenIcon = (props) => drawnOver(FolderSimple, "move", "M100 144h56M132 120l24 24-24 24", props);
/** Uploads a folder: a folder with an arrow up it. */
export const FolderUploadIcon: LeafenIcon = (props) => drawnOver(FolderSimple, "folder-upload", "M128 172v-56M104 140l24-24 24 24", props);
/** A folder only those added to it open: a folder with a no-entry mark on it. */
export const LimitedFolderIcon: LeafenIcon = (props) =>
  drawnOver(FolderSimple, "limited-folder", "M164 148a36 36 0 1 1-72 0 36 36 0 0 1 72 0ZM112 148h32", props);
export const UploadIcon: LeafenIcon = (props) => draw(UploadSimple, "upload", props);
export const DownloadIcon: LeafenIcon = (props) => draw(DownloadSimple, "download", props);
export const PrintIcon: LeafenIcon = (props) => draw(Printer, "print", props);
export const ZoomInIcon: LeafenIcon = (props) => draw(MagnifyingGlassPlus, "zoom-in", props);
export const ZoomOutIcon: LeafenIcon = (props) => draw(MagnifyingGlassMinus, "zoom-out", props);
/** Back to its own size, one to one: a one in the glass. */
export const ZoomResetIcon: LeafenIcon = (props) => drawnOver(MagnifyingGlass, "zoom-reset", "M100 92l16-12v64", props);
/** Previews, an eye. */
export const EyeIcon: LeafenIcon = (props) => draw(Eye, "eye", props);
/** Hidden, or to hide: an eye struck through. */
export const EyeSlashIcon: LeafenIcon = (props) => draw(EyeSlash, "eye-slash", props);
/** A list, as a list view or a bulleted list. */
export const BulletListIcon: LeafenIcon = (props) => lineMark(ListBullets, "bullet-list", props);
/** A grid view, four squares. */
export const GridIcon: LeafenIcon = (props) => draw(SquaresFour, "grid", props);
export const SortIcon: LeafenIcon = (props) => draw(ArrowsDownUp, "sort", props);
export const FilterIcon: LeafenIcon = (props) => lineMark(FunnelSimple, "filter", props);
/** A list's rows and columns, a table. */
export const ListTableIcon: LeafenIcon = (props) => draw(Table, "list-table", props);
/** A list as columns of cards, a board. */
export const BoardIcon: LeafenIcon = (props) => draw(Kanban, "board", props);
/** Things to tick off: a check in a square. */
export const ChecklistIcon: LeafenIcon = (props) => draw(CheckSquare, "checklist", props);
/** A document written beside a conversation, a notepad. */
export const CanvasIcon: LeafenIcon = (props) => draw(Notepad, "canvas", props);
/** A label put on files: a tag lying flat, its end to the right, as the original services draw one. */
export const LabelIcon: LeafenIcon = (props) => draw(TagSimple, "label", props);

// What a field holds — a label's, a list's. A day is CalendarIcon, several of
// a list's options ChecklistIcon, a person PersonIcon, a link LinkIcon.
/** Words. */
export const TextFieldIcon: LeafenIcon = (props) => lineMark(TextAlignLeft, "text-field", props);
/** A number. */
export const NumberFieldIcon: LeafenIcon = (props) => lineMark(Hash, "number-field", props);
/** One of a list's options, a button picked. */
export const PickOneIcon: LeafenIcon = (props) => draw(RadioButton, "pick-one", props);

// Actions on a thing.
export const EditIcon: LeafenIcon = (props) => draw(PencilSimple, "edit", props);
/** Writes a new message or document, a pencil on a page. */
export const ComposeIcon: LeafenIcon = (props) => draw(NotePencil, "compose", props);
export const LinkIcon: LeafenIcon = (props) => lineMark(LinkSimple, "link", props);
export const CopyIcon: LeafenIcon = (props) => draw(Copy, "copy", props);
export const TrashIcon: LeafenIcon = (props) => draw(Trash, "trash", props);
export const ArchiveIcon: LeafenIcon = (props) => draw(Archive, "archive", props);
export const StarIcon: LeafenIcon = (props) => draw(Star, "star", props);
export const LockIcon: LeafenIcon = (props) => draw(LockSimple, "lock", props);
export const ProhibitIcon: LeafenIcon = (props) => draw(Prohibit, "prohibit", props);
/** Saved for later. */
export const BookmarkIcon: LeafenIcon = (props) => draw(BookmarkSimple, "bookmark", props);
export const PinIcon: LeafenIcon = (props) => draw(PushPin, "pin", props);
/** Clears formatting or a field. */
export const EraserIcon: LeafenIcon = (props) => draw(Eraser, "eraser", props);
/** Clears what is done, a broom. */
export const BroomIcon: LeafenIcon = (props) => draw(Broom, "broom", props);
/** Plays or presents. */
export const PlayIcon: LeafenIcon = (props) => draw(Play, "play", props);
export const PauseIcon: LeafenIcon = (props) => draw(Pause, "pause", props);
/** Stops a recording or what plays. */
export const StopIcon: LeafenIcon = (props) => draw(Stop, "stop", props);

// Messages and talk.
/** A channel, a hash. */
export const ChannelIcon: LeafenIcon = (props) => lineMark(Hash, "channel", props);
/** Direct messages, two speech bubbles. */
export const DirectMessagesIcon: LeafenIcon = (props) => draw(Chats, "direct-messages", props);
/** A thread of replies. */
export const ThreadIcon: LeafenIcon = (props) => draw(ChatText, "thread", props);
/** Comments on a document. */
export const CommentIcon: LeafenIcon = (props) => draw(ChatCenteredText, "comment", props);
export const SendIcon: LeafenIcon = (props) => draw(PaperPlaneRight, "send", props);
/** A call by voice, headphones. */
export const HuddleIcon: LeafenIcon = (props) => draw(Headphones, "huddle", props);
export const VideoIcon: LeafenIcon = (props) => draw(VideoCamera, "video", props);
export const VideoOffIcon: LeafenIcon = (props) => draw(VideoCameraSlash, "video-off", props);
export const MicrophoneIcon: LeafenIcon = (props) => draw(Microphone, "microphone", props);
export const MicrophoneOffIcon: LeafenIcon = (props) => draw(MicrophoneSlash, "microphone-off", props);
/** Shows one's screen to the others, an arrow up a monitor. */
export const ScreenShareIcon: LeafenIcon = (props) => draw(MonitorArrowUp, "screen-share", props);
/** What is said, written as it is said. */
export const CaptionsIcon: LeafenIcon = (props) => draw(ClosedCaptioning, "captions", props);
/** Sound, a speaker. */
export const SpeakerIcon: LeafenIcon = (props) => draw(SpeakerHigh, "speaker", props);
export const SpeakerOffIcon: LeafenIcon = (props) => draw(SpeakerSlash, "speaker-off", props);
/** Leaves a call, a phone hung up. */
export const LeaveCallIcon: LeafenIcon = (props) => draw(PhoneDisconnect, "leave-call", props);
/** How the screens look, a paint brush. */
export const AppearanceIcon: LeafenIcon = (props) => draw(PaintBrush, "appearance", props);
/** The light look, a sun. */
export const LightIcon: LeafenIcon = (props) => draw(Sun, "light", props);
/** The computer's own look, or the computer itself. */
export const ComputerIcon: LeafenIcon = (props) => draw(Laptop, "computer", props);
/** A person whose messages always come through, an identification card. */
export const VipIcon: LeafenIcon = (props) => draw(IdentificationCard, "vip", props);
/** Reads again, two arrows round. */
export const RefreshIcon: LeafenIcon = (props) => draw(ArrowsClockwise, "refresh", props);
/** Turns a picture a quarter to the right, one arrow round. */
export const RotateIcon: LeafenIcon = (props) => draw(ArrowClockwise, "rotate", props);
/** Goes back in a film, one arrow round the other way (the player writes its seconds inside). */
export const SkipBackIcon: LeafenIcon = (props) => draw(ArrowCounterClockwise, "skip back", props);
export const EmojiIcon: LeafenIcon = (props) => draw(Smiley, "emoji", props);
/** Mentions someone, an at sign. */
export const MentionIcon: LeafenIcon = (props) => draw(At, "mention", props);
/** Commands typed after a slash: a slash in a square. */
export const SlashCommandIcon: LeafenIcon = (props) => drawnOver(Square, "slash-command", "M152 84 104 172", props);

// Text formatting.
export const BoldIcon: LeafenIcon = (props) => lineMark(TextB, "bold", props);
export const ItalicIcon: LeafenIcon = (props) => lineMark(TextItalic, "italic", props);
export const UnderlineIcon: LeafenIcon = (props) => lineMark(TextUnderline, "underline", props);
export const StrikethroughIcon: LeafenIcon = (props) => lineMark(TextStrikethrough, "strikethrough", props);
export const ParagraphIcon: LeafenIcon = (props) => draw(Paragraph, "paragraph", props);
export const NumberedListIcon: LeafenIcon = (props) => lineMark(ListNumbers, "numbered-list", props);
export const QuoteIcon: LeafenIcon = (props) => draw(Quotes, "quote", props);
export const CodeIcon: LeafenIcon = (props) => lineMark(Code, "code", props);
export const CodeBlockIcon: LeafenIcon = (props) => lineMark(CodeBlock, "code-block", props);
/** A divider line. */
export const DividerIcon: LeafenIcon = (props) => lineMark(Minus, "divider", props);
/** The formatting tools, "Aa". */
export const FormattingIcon: LeafenIcon = (props) => lineMark(TextAa, "formatting", props);
