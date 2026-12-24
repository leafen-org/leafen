// Leafen's icons for files and what is done to them, and what a field holds
// — part of the services' one set (icons.tsx), drawn by its rule.
import {
  CloudArrowUp,
  Archive,
  ArrowsDownUp,
  BookmarkSimple,
  Broom,
  CheckSquare,
  Copy,
  DownloadSimple,
  Eraser,
  Eye,
  EyeClosed,
  EyeSlash,
  File,
  FilePdf,
  Files,
  FolderOpen,
  FolderSimple,
  FolderSimplePlus,
  FunnelSimple,
  HardDrive,
  HardDrives,
  Hash,
  Kanban,
  LinkSimple,
  ListBullets,
  ListChecks,
  ListMagnifyingGlass,
  LockSimple,
  MagnifyingGlass,
  MagnifyingGlassMinus,
  MagnifyingGlassPlus,
  NotePencil,
  Notepad,
  Pause,
  PencilSimple,
  Play,
  Printer,
  Prohibit,
  PushPin,
  RadioButton,
  SelectionPlus,
  SquaresFour,
  Star,
  Stop,
  Table,
  TagSimple,
  TextAlignLeft,
  Trash,
  UploadSimple,
  XCircle,
} from "@phosphor-icons/react";
import { draw, drawnOver, lineMark, type LeafenIcon } from "./iconRule";

// Files and folders.
export const DriveIcon: LeafenIcon = (props) => draw(HardDrive, "drive", props);
/** A drive shared by a team. */
export const SharedDriveIcon: LeafenIcon = (props) => draw(HardDrives, "shared-drive", props);
export const FileIcon: LeafenIcon = (props) => draw(File, "file", props);
export const FilesIcon: LeafenIcon = (props) => draw(Files, "files", props);
/** A PDF, on its file's mark. */
export const PdfIcon: LeafenIcon = (props) => draw(FilePdf, "pdf", props);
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
/** Sends files up: an arrow up out of a cloud. */
export const CloudUploadIcon: LeafenIcon = (props) => draw(CloudArrowUp, "cloud-upload", props);
export const DownloadIcon: LeafenIcon = (props) => draw(DownloadSimple, "download", props);
export const PrintIcon: LeafenIcon = (props) => draw(Printer, "print", props);
export const ZoomInIcon: LeafenIcon = (props) => draw(MagnifyingGlassPlus, "zoom-in", props);
export const ZoomOutIcon: LeafenIcon = (props) => draw(MagnifyingGlassMinus, "zoom-out", props);
/** Back to its own size, one to one: a one in the glass. */
export const ZoomResetIcon: LeafenIcon = (props) => drawnOver(MagnifyingGlass, "zoom-reset", "M100 92l16-12v64", props);
/** Previews, an eye. */
export const EyeIcon: LeafenIcon = (props) => draw(Eye, "eye", props);
/** Not seen now, as a control that shows it again says: an eye shut. */
export const EyeClosedIcon: LeafenIcon = (props) => draw(EyeClosed, "eye-closed", props);
/** Hidden, or to hide: an eye struck through. */
export const EyeSlashIcon: LeafenIcon = (props) => draw(EyeSlash, "eye-slash", props);
/** A list, as a list view or a bulleted list. */
export const BulletListIcon: LeafenIcon = (props) => lineMark(ListBullets, "bullet-list", props);
/** Looks through a list: its lines and a glass over them. */
export const ListSearchIcon: LeafenIcon = (props) => draw(ListMagnifyingGlass, "list-search", props);
/** Many things of a list taken at once: its lines, each with a check. */
export const ManyChecksIcon: LeafenIcon = (props) => lineMark(ListChecks, "many-checks", props);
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
/** A place kept for something to come: a dashed square with a plus in it. */
export const PlaceholderIcon: LeafenIcon = (props) => lineMark(SelectionPlus, "placeholder", props);
/** A document written beside a conversation, a notepad. */
export const CanvasIcon: LeafenIcon = (props) => draw(Notepad, "canvas", props);
/** A label put on files: a tag lying flat, its end to the right. */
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
/** Empties a field at once: an ✕ in a ring. */
export const ClearIcon: LeafenIcon = (props) => draw(XCircle, "clear", props);
/** Clears formatting or a field. */
export const EraserIcon: LeafenIcon = (props) => draw(Eraser, "eraser", props);
/** Clears what is done, a broom. */
export const BroomIcon: LeafenIcon = (props) => draw(Broom, "broom", props);
/** Plays or presents. */
export const PlayIcon: LeafenIcon = (props) => draw(Play, "play", props);
export const PauseIcon: LeafenIcon = (props) => draw(Pause, "pause", props);
/** Stops a recording or what plays. */
export const StopIcon: LeafenIcon = (props) => draw(Stop, "stop", props);
