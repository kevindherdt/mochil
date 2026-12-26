// features/settings/screens/SettingsScreen.tsx — the Settings hub.
//
// Twelve panels in one unlabelled grid read as a pile of equal tiles: "Appearance" sat next to "Libraries",
// "Accounts" next to "Activity", with nothing saying which were personal preferences and which were server
// administration. Every tile carried the same weight, so the only grouping was accidental. They now sit in five
// named sections in the order a person actually needs them — what the app looks and reads like, where books come
// from, optional features, the server, then About.
//
// The cards are rows now, not tiles. Twelve bordered cards on one page put twelve rectangles around twelve
// sentences and made the hub read as a dashboard of things happening; each panel is a place to go, so each one is a
// line — glyph, name, sentence, chevron — separated by the page's own gutters and a hairline inside a section. The
// border was carrying grouping that the section headings already carry.
//
// Rows stay in one column at every width. Two columns of a one-line row left a visible hole in every incomplete
// pair, and a row's job — be scanned top to bottom, in order — is what a single column does better than any grid.
import { Page, Stack, Text, DestinationRow, PageTitle } from "../../../ui";
import type { IconName } from "../../../ui/icons";
import { Divider, Group } from "../../../ui";

type Panel = {
  to: string;
  label: string;
  description: string;
  icon: IconName;
};

type Section = {
  title: string;
  panels: Panel[];
};

// Section titles deliberately avoid repeating a row name inside them: a "Library" section holding a "Libraries" row
// and an "About" section holding an "About" row said the same word twice and made the grouping look accidental.
const SECTIONS: Section[] = [
  {
    title: "Look and feel",
    panels: [
      { to: "/settings/appearance", label: "Appearance", description: "Theme and light or dark mode.", icon: "palette" },
      { to: "/settings/playback", label: "Playback", description: "Streaming quality and default languages.", icon: "playback" },
      { to: "/settings/narration", label: "Narration", description: "The voice that reads books aloud.", icon: "speaker" },
    ],
  },
  {
    title: "Sources",
    panels: [
      { to: "/settings/jellyfin", label: "Jellyfin", description: "Connect to a Jellyfin server you own.", icon: "server" },
    ],
  },
  {
    title: "Books",
    panels: [
      { to: "/settings/libraries", label: "Libraries", description: "Folders of books, comics, audio and video.", icon: "libraries" },
      { to: "/settings/metadata", label: "Metadata", description: "Tokens for covers and details.", icon: "key" },
      { to: "/settings/sync", label: "Reading sync", description: "Progress between KOReader and this server.", icon: "sync" },
    ],
  },
  {
    title: "Features",
    panels: [
      { to: "/settings/assistant", label: "Assistant", description: "The model endpoint the chat talks to. Optional.", icon: "assistant" },
      { to: "/settings/modules", label: "Modules", description: "Turn optional features on or off.", icon: "puzzle" },
    ],
  },
  {
    title: "This server",
    panels: [
      { to: "/settings/accounts", label: "Accounts", description: "Everyone who can sign in, and their role.", icon: "users" },
      { to: "/settings/activity", label: "Activity", description: "Scans, downloads and transcoding, live.", icon: "liveActivity" },
      { to: "/settings/diagnostics", label: "Diagnostics", description: "Uptime, memory and what has been failing.", icon: "activity" },
    ],
  },
];

// About is not a peer of the sections above it: it is version and account information, the thing people look for
// once and never come back to. As a fourth row in "This server" it belonged to the wrong group; as its own section
// it would be a heading over one line. It is a footer row instead — the last thing on the page, where "about"
// belongs, behind a hairline that says "this is the end" better than another h2.
const ABOUT: Panel = { to: "/settings/about", label: "About", description: "Build, version and the signed-in account.", icon: "info" };

export function SettingsScreen() {
  return (
    <Page>
      <Stack gap={32}>
        <PageTitle>Settings</PageTitle>

        {SECTIONS.map(({ title, panels }) => (
          <Group key={title} title={title}>
            {panels.map((panel) => (
              <DestinationRow
                key={panel.to}
                to={panel.to}
                title={panel.label}
                description={panel.description}
                icon={panel.icon}
              />
            ))}
          </Group>
        ))}

        <Stack gap={8}>
          <Divider />
          <DestinationRow to={ABOUT.to} title={ABOUT.label} description={ABOUT.description} icon={ABOUT.icon} />
        </Stack>

        {/* This line used to say accounts/libraries/metadata/playback/narration "are still to come" — every one of
            those panels has since shipped, so it was telling a visitor the app was missing what it was showing.
            What is genuinely not here: the reader's own settings, which live inside the reader. At 11px it was the
            smallest thing on the page and the easiest to miss; 12px matches the descriptions it explains. */}
        <Text size="12" muted>
          Reading settings (type, theme, narration while reading) live inside the reader itself, not here.
        </Text>
      </Stack>
    </Page>
  );
}
