// /__gallery — the design system contract (plan §4.4). Renders every primitive at both viewports in every
// theme; Playwright screenshots this page so a token or primitive edit shows its diff on every surface at once,
// and Kevin approves the diff before it ships. Every primitive is added here in the same commit that builds it.
import { useState } from "react";
import { canonicalThemes, fontSizeKeys, radiusKeys, spaceKeys, themeLabels, themeModes } from "../lib/tokenMeta";
import { useTheme } from "../lib/useTheme";
import { Page, Stack, Inline, Text, Heading, Button, Card, Skeleton, EmptyState, ErrorState, Async, MediaGrid, BookCard, VideoCard, MusicCard, TextField, PillRow, FilterChips, PageTitle, Menu, GroupCard, Switch, Icon, IconButton, DetailHeader, DetailHeaderSkeleton, EpisodeList, SectionHeading, ICON_NAMES, ICON_SIZES, ICON_STROKE_WIDTH, type AsyncQueryLike } from "../ui";

/** A deterministic, offline placeholder cover — no network dependency, no asset pipeline needed yet, same output
    every render so Playwright screenshots of /__gallery don't flake on a CDN. Real screens read real cover URLs
    from the API once that's wired (Phase 2). */
function placeholderCover(label: string, hue: number): string {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="240" height="360">
    <rect width="240" height="360" fill="hsl(${hue} 45% 28%)" />
    <text x="120" y="190" font-family="sans-serif" font-size="22" fill="hsl(${hue} 60% 85%)" text-anchor="middle">${label}</text>
  </svg>`;
  return `data:image/svg+xml;utf8,${encodeURIComponent(svg)}`;
}

function Swatch({ role }: { role: string }) {
  const kebab = role.replace(/[A-Z]/g, (ch) => "-" + ch.toLowerCase());
  return (
    <Stack gap={4} align="center">
      <div
        style={{
          width: 48,
          height: 48,
          borderRadius: "var(--radius-8)",
          border: "1px solid var(--color-line)",
          background: `var(--color-${kebab})`,
        }}
      />
      <Text size="11" muted>{role}</Text>
    </Stack>
  );
}

const ROLES = [
  "bg", "surface", "raised", "line", "text", "muted", "accent", "accentInk", "wash", "error", "success",
  "accentVideo", "accentMusic", "accentPodcast", "accentComics",
];

/** A hand-built AsyncQueryLike, so the gallery can show <Async>'s loading/error/empty/loaded states on demand
    without a real network request (plan §4.4: the gallery proves the primitive, not a live data source). */
function demoQuery(state: "loading" | "error" | "empty" | "loaded"): AsyncQueryLike<string[]> {
  if (state === "loading") return { data: undefined, isLoading: true, isError: false };
  if (state === "error") return { data: undefined, isLoading: false, isError: true, refetch: () => {} };
  if (state === "empty") return { data: [], isLoading: false, isError: false };
  return { data: ["The Bellwether Line", "A Quiet Harbor"], isLoading: false, isError: false };
}

export function GalleryPage() {
  const { palette, mode, setPalette, setMode } = useTheme();
  const [asyncState, setAsyncState] = useState<"loading" | "error" | "empty" | "loaded">("loading");
  const [activePill, setActivePill] = useState("books");
  const [activeChip, setActiveChip] = useState("all");
  const [menuView, setMenuView] = useState("books");
  const [switchOn, setSwitchOn] = useState(true);

  const VIEW_OPTIONS = [
    { id: "books", label: "All books" },
    { id: "series", label: "Series" },
    { id: "authors", label: "Authors" },
  ];

  const pillItems = [
    { id: "books", label: "Books", icon: "book" as const },
    { id: "audiobooks", label: "Audiobooks", icon: "audiobook" as const },
    { id: "video", label: "TV & Movies", icon: "video" as const },
    { id: "music", label: "Music", icon: "music" as const },
    { id: "manga", label: "Manga", icon: "comics" as const },
  ];
  const chipItems = [
    { id: "all", label: "All" },
    { id: "in_progress", label: "In Progress" },
    { id: "unread", label: "Unread" },
  ];

  return (
    <div style={{ minHeight: "100vh", background: "var(--color-bg)" }}>
      <Page>
        <Stack gap={24}>
          <Heading level={1}>Gallery</Heading>
          <Text muted>
            Every primitive, every theme, both viewports (plan §4.4). This is the living contract — a design
            change shows its diff here before it ships anywhere else.
          </Text>

          <Inline gap={8} wrap>
            {canonicalThemes.map((id) => (
              <Button key={id} variant={id === palette ? "primary" : "secondary"} onClick={() => setPalette(id)}>
                {themeLabels[id]}
              </Button>
            ))}
            {/* Modes are per-palette: a dark-only flavour has no Light to toggle to, so the control cycles through
                the modes this palette actually defines rather than assuming a dark/light pair exists. */}
            <Button
              variant="secondary"
              onClick={() => {
                const available = themeModes[palette] ?? ["dark", "light"];
                const next = available[(available.indexOf(mode) + 1) % available.length] ?? "dark";
                setMode(next);
              }}
            >
              {mode}
            </Button>
          </Inline>

          <section data-gallery-section="colors">
            <Heading level={2}>Colour roles</Heading>
            <Inline gap={16} wrap>
              {ROLES.map((role) => (
                <Swatch key={role} role={role} />
              ))}
            </Inline>
          </section>

          <section data-gallery-section="scale">
            <Heading level={2}>Type scale</Heading>
            <Stack gap={4}>
              {fontSizeKeys.map((size) => (
                <Text key={size} size={size}>{size}px — The quick brown fox jumps over the lazy dog</Text>
              ))}
            </Stack>
          </section>

          <section data-gallery-section="radius">
            <Heading level={2}>Radius scale</Heading>
            <Inline gap={12} wrap>
              {radiusKeys.map((r) => (
                <div
                  key={r}
                  style={{
                    width: 64,
                    height: 64,
                    background: "var(--color-surface)",
                    border: "1px solid var(--color-line)",
                    borderRadius: `var(--radius-${r})`,
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                  }}
                >
                  <Text size="11" muted>{r}</Text>
                </div>
              ))}
            </Inline>
          </section>

          <section data-gallery-section="space">
            <Heading level={2}>Space scale</Heading>
            <Stack gap={8}>
              {spaceKeys.map((s) => (
                <Inline key={s} gap={8}>
                  <Text size="11" muted>{s}</Text>
                  <div style={{ background: "var(--color-accent)", height: 12, width: `var(--space-${s})` }} />
                </Inline>
              ))}
            </Stack>
          </section>

          <section data-gallery-section="buttons">
            <Heading level={2}>Button</Heading>
            <Inline gap={8}>
              <Button variant="primary">Primary</Button>
              <Button variant="secondary">Secondary</Button>
              <Button variant="primary" disabled>Disabled</Button>
            </Inline>
          </section>

          <section data-gallery-section="icons">
            <Heading level={2}>Icons — one meaning, one glyph</Heading>
            <Text size="12" muted>
              Sizes: inline {ICON_SIZES.inline}, controls {ICON_SIZES.control}, primary {ICON_SIZES.primary},
              dock {ICON_SIZES.dock}; one stroke width ({ICON_STROKE_WIDTH}) everywhere.
            </Text>
            <Inline gap={16} align="center">
              <Inline gap={8} align="center"><Icon name="play" size="inline" /><Text size="11">inline</Text></Inline>
              <Inline gap={8} align="center"><Icon name="play" size="control" /><Text size="11">control</Text></Inline>
              <Inline gap={8} align="center"><Icon name="play" size="primary" /><Text size="11">primary</Text></Inline>
              <Inline gap={8} align="center"><Icon name="play" size="dock" /><Text size="11">dock</Text></Inline>
            </Inline>
            <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(118px, 1fr))", gap: "var(--space-8)" }}>
              {ICON_NAMES.map((name) => (
                <Inline key={name} gap={8} align="center">
                  <Icon name={name} size="control" />
                  <Text size="11" muted>{name}</Text>
                </Inline>
              ))}
            </div>
          </section>

          <section data-gallery-section="icon-buttons">
            <Heading level={2}>IconButton — states and looks</Heading>
            <Inline gap={12} wrap align="center">
              <IconButton icon="search" label="Search" />
              <IconButton icon="bookmark" label="Save bookmark" variant="filled" />
              <IconButton icon="favourite" label="Favourite" variant="filled" filled active pressed />
              <IconButton icon="delete" label="Delete" variant="danger" />
              <IconButton icon="play" label="Play" variant="primary" size="primary" progress={0.65} />
              <IconButton icon="download" label="Download" variant="filled" disabled />
              <IconButton icon="refresh" label="Refresh" variant="filled" busy />
              <IconButton icon="more" label="More" size="inline" compact />
            </Inline>
          </section>

          <section data-gallery-section="textfield">
            <Heading level={2}>TextField</Heading>
            <div style={{ maxWidth: "280px" }}>
              <Stack gap={12}>
                <TextField label="Username" autoComplete="username" />
                <TextField label="Password" type="password" autoComplete="current-password" />
              </Stack>
            </div>
          </section>

          <section data-gallery-section="pillrow">
            <Heading level={2}>PillRow — library switcher (ui-overhaul-plan.md §4)</Heading>
            <PillRow
              items={pillItems}
              activeId={activePill}
              onSelect={setActivePill}
              trailing={<IconButton icon="more" label="More libraries" compact />}
            />
          </section>

          <section data-gallery-section="filterchips">
            <Heading level={2}>FilterChips — underlined text tabs with quiet counts</Heading>
            <FilterChips label="Status filter" items={chipItems} activeId={activeChip} onSelect={setActiveChip} />
          </section>

          <section data-gallery-section="select">
            <Heading level={2}>Menu — compact icon trigger for browse-by (pinned at the pill row's end)</Heading>
            <PillRow
              items={pillItems}
              activeId={activePill}
              onSelect={setActivePill}
              trailing={<Menu label="Browse by" icon="layout" items={VIEW_OPTIONS} activeIds={[menuView]} onSelect={setMenuView} />}
            />
          </section>

          <section data-gallery-section="switch">
            <Heading level={2}>Switch — Settings → Modules (one switch per module, options inside a card)</Heading>
            <Inline gap={16} wrap>
              <Switch checked={switchOn} onChange={setSwitchOn} label="Example module" />
              <Switch checked={false} onChange={() => {}} label="Example module, off" />
              <Switch checked onChange={() => {}} label="Example module, disabled while saving" disabled />
            </Inline>
          </section>

          <section data-gallery-section="groupcard">
            <Heading level={2}>GroupCard — Series / Authors browse lists</Heading>
            <MediaGrid>
              <GroupCard name="Ancient Egypt" count={7} coverUrl={placeholderCover("Ancient Egypt", 35)} kindIcon="collections" />
              <GroupCard name="Arcane Ascension" count={3} coverUrl={placeholderCover("Arcane Ascension", 265)} kindIcon="collections" />
              <GroupCard name="Adam Nevill" count={1} coverUrl={placeholderCover("Adam Nevill", 130)} kindIcon="author" />
            </MediaGrid>
          </section>

          <section data-gallery-section="card">
            <Heading level={2}>Card</Heading>
            <Card>
              <Text>A card is the surface container — background, hairline border, radius and a shadow step,
                all from tokens.</Text>
            </Card>
          </section>

          <section data-gallery-section="skeleton">
            <Heading level={2}>Skeleton</Heading>
            <Stack gap={8}>
              <Skeleton />
              <Skeleton width="60%" />
            </Stack>
          </section>

          <section data-gallery-section="states">
            <Heading level={2}>Empty / error state</Heading>
            <Stack gap={12}>
              <EmptyState message="No books in this library yet." action={{ label: "Add a library", onClick: () => {} }} />
              <ErrorState onRetry={() => {}} />
            </Stack>
          </section>

          <section data-gallery-section="async">
            <Heading level={2}>Async (loading / error / empty / loaded)</Heading>
            <Stack gap={8}>
              <Inline gap={8}>
                {(["loading", "error", "empty", "loaded"] as const).map((s) => (
                  <Button key={s} variant={s === asyncState ? "primary" : "secondary"} onClick={() => setAsyncState(s)}>
                    {s}
                  </Button>
                ))}
              </Inline>
              <Card>
                <Async query={demoQuery(asyncState)} empty={(items) => items.length === 0}>
                  {(items) => (
                    <Stack gap={4}>
                      {items.map((title) => <Text key={title}>{title}</Text>)}
                    </Stack>
                  )}
                </Async>
              </Card>
            </Stack>
          </section>

          <section data-gallery-section="media-grid-books">
            <Heading level={2}>MediaGrid — BookCard (shared by books/audiobooks/light novels/Storyteller)</Heading>
            <Text size="12" muted>No tag pill — the kind is a glyph on the cover (Kevin, 22 Nov).</Text>
            <MediaGrid>
              <BookCard
                title="Neuromancer"
                author="William Gibson"
                coverUrl={placeholderCover("Neuromancer", 200)}
                kindIcon="book"
                progress={0.72}
                hasAudio
                saved
                onToggleSave={() => {}}
              />
              <BookCard
                title="Count Zero"
                author="William Gibson"
                coverUrl={placeholderCover("Count Zero", 280)}
                kindIcon="audiobook"
                onToggleSave={() => {}}
              />
              <BookCard
                title="Mona Lisa Overdrive"
                author="William Gibson"
                coverUrl={placeholderCover("Mona Lisa Overdrive", 20)}
                kindIcon="book"
                finished
                onToggleSave={() => {}}
              />
              <BookCard
                title="7th Time Loop: The Villainess Enjoys a Carefree Married Life"
                author="Touko Amekawa"
                coverUrl={placeholderCover("7th Time Loop", 320)}
                kindIcon="comics"
                seriesIndex={1}
                onToggleSave={() => {}}
              />
              <BookCard
                title="No Artwork Yet"
                author="Unknown author"
                coverUrl=""
                kindIcon="book"
                onToggleSave={() => {}}
              />
            </MediaGrid>
          </section>

          <section data-gallery-section="media-grid-video">
            <Heading level={2}>MediaGrid — VideoCard (shared by Movies/TV)</Heading>
            <MediaGrid>
              <VideoCard
                title="Blade Runner 2049"
                meta="Movie · Sci-Fi"
                coverUrl={placeholderCover("Blade Runner 2049", 15)}
                formatLabel="4K HDR"
                onToggleSave={() => {}}
              />
              <VideoCard
                title="The Matrix"
                meta="Movie · Sci-Fi"
                coverUrl={placeholderCover("The Matrix", 120)}
                formatLabel="4K HDR · Direct Play"
                progress={0.35}
                saved
                onToggleSave={() => {}}
              />
              <VideoCard
                title="Cyberpunk: Edgerunners"
                meta="TV Series · 1 Season"
                coverUrl={placeholderCover("Edgerunners", 70)}
                formatLabel="4K HDR"
                onToggleSave={() => {}}
              />
            </MediaGrid>
          </section>

          <section data-gallery-section="media-grid-music">
            <Heading level={2}>MediaGrid — MusicCard (deliberately different: square, no progress chrome)</Heading>
            <MediaGrid>
              <MusicCard title="Oh!" artist="Girls' Generation" coverUrl={placeholderCover("Oh!", 330)} />
              <MusicCard title="Mega Drive" artist="Lazerhawk" coverUrl={placeholderCover("Mega Drive", 290)} />
              <MusicCard title="Kavinsky" artist="Kavinsky" coverUrl="" />
            </MediaGrid>
          </section>

          <section data-gallery-section="detail">
            <Heading level={2}>DetailHeader — artwork is the interface</Heading>
            <DetailHeader
              title="Winter Grammar"
              facts={[<span key="year">2026</span>, <span key="season">Season 1</span>, <span key="eps">8 episodes</span>, <span key="left">24 min left</span>]}
              description="A translator returns to the island where she learned to speak, and finds that nobody there will say her name. The harbour freezes, the phones go quiet, and every letter that arrives seems addressed to somebody else."
              posterUrl={placeholderCover("Winter Grammar", 20)}
              onBack={() => {}}
              actions={
                <>
                  <IconButton icon="play" variant="primary" size="primary" large label="Resume at 12:40" progress={0.42} />
                  <IconButton icon="restart" label="Start from the beginning" />
                  <IconButton icon="favourite" label="Add to favorites" />
                  <IconButton icon="watched" label="Mark as watched" />
                  <Menu icon="more" label="More actions" items={[{ id: "match", label: "Fix the TMDB match" }]} onSelect={() => {}} />
                </>
              }
              options={
                <>
                  <Menu variant="option" prefix="Version" label="Version" icon="version" text="1080p WEB-DL" items={[{ id: "1080", label: "1080p WEB-DL" }]} onSelect={() => {}} />
                  <Menu variant="option" prefix="Audio" label="Audio" icon="audioTrack" text="Japanese" items={[{ id: "jpn", label: "Japanese" }]} onSelect={() => {}} />
                  <Menu variant="option" prefix="Subtitles" label="Subtitles" icon="subtitles" text="English" items={[{ id: "eng", label: "English" }]} onSelect={() => {}} />
                </>
              }
            />
            <Stack gap={8}>
              <Heading level={2}>EpisodeList — wide-thumbnail episode rows</Heading>
              <EpisodeList
                episodes={[
                  {
                    id: "ep-1",
                    number: 1,
                    title: "The Island",
                    description: "She takes the last ferry of the year.",
                    coverUrl: placeholderCover("The Island", 200),
                    finished: true,
                    timeLabel: "Watched",
                    watched: true,
                    watchedLabel: "Mark The Island as unwatched",
                    onToggleWatched: () => {},
                    onOpen: () => {},
                  },
                  {
                    id: "ep-2",
                    number: 2,
                    title: "Verbs of Motion",
                    description: "An old neighbour offers her a room.",
                    coverUrl: placeholderCover("Verbs of Motion", 280),
                    progress: 0.42,
                    timeLabel: "24 min left",
                    watched: false,
                    watchedLabel: "Mark Verbs of Motion as watched",
                    onToggleWatched: () => {},
                    onOpen: () => {},
                  },
                ]}
              />
            </Stack>
            <Stack gap={8}>
              <Heading level={2}>DetailHeaderSkeleton — same shape while loading</Heading>
              <DetailHeaderSkeleton options />
            </Stack>
          </section>

          <section data-gallery-section="page-title">
            <Heading level={2}>PageTitle — large display-face title</Heading>
            <PageTitle>Books</PageTitle>
            <PageTitle label="Shows">Popular</PageTitle>
          </section>

          <section data-gallery-section="discover">
            <Heading level={2}>Discover — hero and linked heading</Heading>
            <DetailHeader
              showPoster={false}
              title="Winter Grammar"
              facts={[<span key="ep">S1E4 · The Unsaid</span>, <span key="left">24 min left</span>]}
              posterUrl={placeholderCover("Winter Grammar", 20)}
              actions={
                <IconButton icon="play" variant="primary" size="primary" large label="Resume at 12:40" progress={0.42} />
              }
            />
            <SectionHeading to="/library">Recently added</SectionHeading>
            <SectionHeading>Pick up where you left off</SectionHeading>
          </section>
        </Stack>
      </Page>
    </div>
  );
}
