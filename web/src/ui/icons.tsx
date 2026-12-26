// icons — the one place a meaning maps to a glyph.
//
// Screens and primitives name a meaning ("play", "delete", "collections"), never a
// lucide icon. That keeps one glyph for one meaning, stops the library leaking into
// screens (eslint blocks direct lucide imports), and leaves one place to audit sizes
// and stroke width.
//
// Three icon sizes only — 16 inline, 20 controls, 24 primary — plus the dock's 22.
// Every glyph uses the same stroke width so the set reads as one family at each size.
import {
  Activity,
  ArrowDown,
  ArrowLeft,
  ArrowUp,
  ArrowUpDown,
  AudioLines,
  BookImage,
  BookOpen,
  BookOpenText,
  Bookmark,
  Bot,
  Boxes,
  Check,
  ChevronDown,
  ChevronRight,
  ChevronsLeft,
  ChevronsRight,
  CirclePlay,
  CircleX,
  Clapperboard,
  Columns3,
  Compass,
  Download,
  FastForward,
  File,
  FilePlus,
  FileText,
  Folder,
  FolderOpen,
  FolderPlus,
  Headphones,
  History,
  Info,
  KeyRound,
  LayoutGrid,
  Library,
  LibraryBig,
  ListChecks,
  ListFilter,
  ListMusic,
  ListVideo,
  LoaderCircle,
  Maximize,
  Mic,
  Minimize,
  MonitorPlay,
  Moon,
  MoreHorizontal,
  Music2,
  NotebookText,
  Palette,
  Paperclip,
  Pause,
  Pencil,
  PenLine,
  Phone,
  PhoneOff,
  Play,
  Podcast,
  Puzzle,
  Radio,
  RefreshCcw,
  RefreshCw,
  Rewind,
  RotateCcw,
  RotateCw,
  Search,
  Send,
  Server,
  Settings,
  Share2,
  SkipBack,
  SkipForward,
  Square,
  Star,
  Subtitles,
  Sun,
  Table2,
  Trash2,
  Undo,
  Undo2,
  User,
  UserRound,
  Users,
  Volume2,
  Wrench,
  X,
  Plus,
  createLucideIcon,
} from "lucide-react";

// eslint-disable-next-line react-refresh/only-export-components
export const ICON_SIZES = {
  inline: 16,
  control: 20,
  primary: 24,
  dock: 22,
} as const;

export type IconSize = keyof typeof ICON_SIZES;

/** One stroke width across the whole set, so 16/20/22/24 read as the same pen. */
export const ICON_STROKE_WIDTH = 1.75;

// The watched toggle needs two shapes that differ without colour (e-ink): an outlined check while unwatched and a
// solid filled check once watched. Lucide ships only stroked glyphs, so the filled variant is a closed path drawn
// with the same 24px grid and pen family.
const CheckOutline = createLucideIcon({
  name: "check-outline",
  size: 24,
  node: [["path", { d: "M20 6 9 17l-5-5", key: "unwatched" }]],
});

const CheckFilled = createLucideIcon({
  name: "check-filled",
  size: 24,
  node: [
    [
      "path",
      {
        d: "M9.55 18.35 3.2 12l1.9-1.9 4.45 4.45L18.9 5.25 20.8 7.15 9.55 18.35Z",
        key: "watched",
        fill: "currentColor",
        stroke: "none",
      },
    ],
  ],
});

/**
 * Meaning → glyph. Keys are the vocabulary screens use. Every glyph appears once:
 * a glyph that stands for two meanings is the bug this table exists to prevent.
 */
export const ICONS = {
  activity: Activity,
  add: Plus,
  assistant: Bot,
  attach: Paperclip,
  audioTrack: AudioLines,
  audiobook: Headphones,
  author: UserRound,
  back: ArrowLeft,
  book: BookOpen,
  bookmark: Bookmark,
  busy: LoaderCircle,
  check: Check,
  close: X,
  collections: Boxes,
  columns: Columns3,
  comics: BookImage,
  delete: Trash2,
  discard: CircleX,
  discover: Compass,
  disclosure: ChevronRight,
  document: FileText,
  download: Download,
  edit: Pencil,
  editor: Table2,
  expanded: ChevronDown,
  favourite: Star,
  file: File,
  filter: ListFilter,
  folder: Folder,
  folderOpen: FolderOpen,
  fullscreen: Maximize,
  history: History,
  info: Info,
  key: KeyRound,
  layout: LayoutGrid,
  libraries: LibraryBig,
  library: Library,
  listChecks: ListChecks,
  liveActivity: Radio,
  more: MoreHorizontal,
  moveDown: ArrowDown,
  moveUp: ArrowUp,
  music: Music2,
  newFolder: FolderPlus,
  newNote: FilePlus,
  next: ChevronsRight,
  note: NotebookText,
  palette: Palette,
  pause: Pause,
  phone: Phone,
  phoneOff: PhoneOff,
  play: Play,
  playback: MonitorPlay,
  playlists: ListMusic,
  podcast: Podcast,
  previous: ChevronsLeft,
  puzzle: Puzzle,
  read: BookOpenText,
  refresh: RefreshCw,
  rename: PenLine,
  reset: Undo2,
  restart: RotateCcw,
  resume: CirclePlay,
  retry: RotateCw,
  search: Search,
  send: Send,
  server: Server,
  settings: Settings,
  share: Share2,
  skipBack: Rewind,
  skipForward: FastForward,
  sort: ArrowUpDown,
  speaker: Volume2,
  stop: Square,
  subtitles: Subtitles,
  sun: Sun,
  sync: RefreshCcw,
  themeDark: Moon,
  tools: Wrench,
  trackNext: SkipForward,
  trackPrevious: SkipBack,
  undo: Undo,
  unfullscreen: Minimize,
  user: User,
  users: Users,
  version: ListVideo,
  video: Clapperboard,
  voiceInput: Mic,
  watched: CheckFilled,
  unwatched: CheckOutline,
} as const;

export type IconName = keyof typeof ICONS;

// eslint-disable-next-line react-refresh/only-export-components
export const ICON_NAMES = Object.keys(ICONS) as IconName[];

export interface IconProps {
  name: IconName;
  /** inline = 16, control = 20, primary = 24, dock = 22. Nothing else is allowed. */
  size?: IconSize;
  className?: string | undefined;
  /** Solid fill for a state glyph such as a saved bookmark or star. */
  filled?: boolean;
}

export function Icon({ name, size = "control", className, filled = false }: IconProps) {
  const Glyph = ICONS[name];
  return (
    <Glyph
      size={ICON_SIZES[size]}
      strokeWidth={ICON_STROKE_WIDTH}
      className={className}
      fill={filled ? "currentColor" : "none"}
      aria-hidden="true"
      focusable="false"
    />
  );
}
