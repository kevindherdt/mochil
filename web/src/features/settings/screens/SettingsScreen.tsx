// features/settings/screens/SettingsScreen.tsx — the Settings hub.
//
// Twelve panels in one unlabelled grid read as a pile of equal tiles: "Appearance" sat next to "Libraries",
// "Accounts" next to "Activity", with nothing saying which were personal preferences and which were server
// administration. Every tile carried the same weight, so the only grouping was accidental. They now sit in five
// named sections in the order a person actually needs them — what the app looks and reads like, where books come
// from, optional features, the server, then About — and the holiday between sections is wider than the gap
// between cards, which is what makes a section read as a section.
//
// The page is `wide` because <Page> caps at 960px: inside that cap GridList's 1120px container query could never
// fire, so the three-column rule was dead CSS and the grid stayed a 928px strip in a 1440px window. `wide` is what
// <Page> documents itself as being for — "the screens that are a grid, not a reading column".
import { Link } from "@tanstack/react-router";
import { ChevronRight, Palette, Puzzle, Info, Users, LibraryBig, MonitorPlay, Activity, Sparkles, RefreshCw, Volume2, ListChecks, Bot } from "lucide-react";
import { Page, Stack, Heading, Text, Card, GridList } from "../../../ui";

type Panel = {
  to: string;
  label: string;
  description: string;
  icon: typeof Palette;
};

type Section = {
  title: string;
  panels: Panel[];
  /** Cap for the widest layout. Only needed for a section that cannot fill a three-column row. */
  columns?: 2 | 3;
};

// Section titles deliberately avoid repeating a card name inside them: a "Library" section holding a "Libraries"
// card and an "About" section holding an "About" card said the same word twice and made the grouping look accidental.
const SECTIONS: Section[] = [
  {
    title: "Look and feel",
    panels: [
      { to: "/settings/appearance", label: "Appearance", description: "Theme and light or dark mode.", icon: Palette },
      { to: "/settings/playback", label: "Playback", description: "Streaming quality and default languages.", icon: MonitorPlay },
      { to: "/settings/narration", label: "Narration", description: "The voice that reads books aloud.", icon: Volume2 },
    ],
  },
  {
    title: "Books",
    panels: [
      { to: "/settings/libraries", label: "Libraries", description: "Folders of books, comics, audio and video.", icon: LibraryBig },
      { to: "/settings/metadata", label: "Metadata", description: "Hardcover and TMDB tokens for covers and details.", icon: Sparkles },
      { to: "/settings/sync", label: "Reading sync", description: "Progress between KOReader and this server.", icon: RefreshCw },
    ],
  },
  {
    // Two cards, so it asks for two columns: a hole in the row reads as unfinished, not as grouping.
    title: "Features",
    columns: 2,
    panels: [
      { to: "/settings/assistant", label: "Assistant", description: "The model endpoint the chat talks to. Optional.", icon: Bot },
      { to: "/settings/modules", label: "Modules", description: "Turn optional features on or off.", icon: Puzzle },
    ],
  },
  {
    title: "This server",
    panels: [
      { to: "/settings/accounts", label: "Accounts", description: "Everyone who can sign in, and their role.", icon: Users },
      { to: "/settings/activity", label: "Activity", description: "Scans, downloads and transcoding, live.", icon: ListChecks },
      { to: "/settings/diagnostics", label: "Diagnostics", description: "Uptime, memory and what has been failing.", icon: Activity },
    ],
  },
];

// About is not a peer of the sections above it: it is version and account information, the thing people look for
// once and never come back to. As a fourth card in "This server" it wrapped onto a row of its own and left two
// empty columns; as its own grid section it repeated the same orphan. It is a footer row instead — full width, the
// last thing on the page, where "about" belongs.
const ABOUT: Panel = { to: "/settings/about", label: "About", description: "Build, version and the signed-in account.", icon: Info };

export function SettingsScreen() {
  // One card renderer for both the grids and the footer row: the About tile must be the same object as its
  // neighbours, just wider, or the page ends on something that looks like a different component.
  const panelLink = ({ to, label, description, icon: Icon }: Panel) => (
    <Link key={to} to={to} style={{ textDecoration: "none", color: "inherit" }}>
      <Card>
        <div style={{ display: "flex", alignItems: "center", gap: "var(--space-12)" }}>
          <Icon size={18} aria-hidden="true" />
          <div style={{ flex: 1, minWidth: 0 }}>
            <Stack gap={4}>
              <Text as="span" size="14">{label}</Text>
              <Text size="12" muted>{description}</Text>
            </Stack>
          </div>
          <ChevronRight size={16} aria-hidden="true" />
        </div>
      </Card>
    </Link>
  );

  return (
    <Page wide>
      <Stack gap={48}>
        <Heading level={1}>Settings</Heading>

        {SECTIONS.map(({ title, panels, columns }) => (
          <Stack key={title} gap={12}>
            {/* h2 with real visual weight, not an 11px whisper: four groups need headings a person can skim by, and
                the old muted caption sat at the same weight and colour as the card descriptions it was grouping.
                Size 13 keeps it below the page h1 while the 600 weight carries the rank. */}
            <Heading level={2} size="13">
              {title}
            </Heading>
            <GridList columns={columns}>{panels.map(panelLink)}</GridList>
          </Stack>
        ))}

        {/* About used to be a fifth section with an "About" heading over an "About" card — the same word twice, and a
            wide card pretending to be a grid peer. As a footer it needs no heading: a hairline and the page's own
            bottom edge say "this is the end" better than another h2, and it stops competing with the sections above. */}
        <div style={{ borderTop: "var(--chrome-hairline) solid var(--color-line)", paddingTop: "var(--space-16)" }}>
          {panelLink(ABOUT)}
        </div>

        {/* This line used to say accounts/libraries/metadata/playback/narration "are still to come" — every one of
            those panels has since shipped, so it was telling a visitor the app was missing what it was showing.
            What is genuinely not here: the reader's own settings, which live inside the reader. At 11px it was the
            smallest thing on the page and the easiest to miss; 12px matches the card descriptions it explains. */}
        <Text size="12" muted>
          Reading settings (type, theme, narration while reading) live inside the reader itself, not here.
        </Text>
      </Stack>
    </Page>
  );
}
