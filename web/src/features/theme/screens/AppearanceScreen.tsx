// features/theme/screens/AppearanceScreen.tsx — Settings → Appearance: which palette the app is painted in, and
// which mode of that palette (features/theme/ThemeContext persists both to localStorage).
//
// 24 Dec 2026 direction: each theme is shown as a small real preview — page, navigation, artwork and accent drawn
// from that theme's tokens — through the shared ui/ThemePreview button (44px touch area, keyboard focus ring,
// aria-pressed, check glyph). Catppuccin stays a labelled family (Mocha/Latte), and Mode is the shared underlined
// tabs because a mode a flavour does not define is never offered.
import { canonicalThemes, themeLabels, themeModes, type CanonicalTheme } from "../../../lib/tokenMeta";
import { FilterChips, Heading, MediaGrid, Page, PageTitle, Stack, Text } from "../../../ui";
import { ThemePreview } from "../../../ui/ThemePreview";
import { useThemeContext } from "../ThemeContext";

const MODE_LABELS = { dark: "Dark", light: "Light" } as const;

// Split the generated canonical list into the app's own palettes and the Catppuccin family, preserving the order
// tokens.json declares (switcher order is a design decision, not an implementation detail).
const CATPPUCCIN_PREFIX = "catppuccin-";
const OWN_THEMES = canonicalThemes.filter((id) => !id.startsWith(CATPPUCCIN_PREFIX));
const CATPPUCCIN_THEMES = canonicalThemes.filter((id) => id.startsWith(CATPPUCCIN_PREFIX));

export function AppearanceScreen() {
  const { palette, mode, setPalette, setMode } = useThemeContext();

  const availableModes = themeModes[palette] ?? ["dark", "light"];
  const modeItems = availableModes.map((id) => ({ id, label: MODE_LABELS[id] }));
  const previewGrid = (ids: readonly CanonicalTheme[]) => (
    <MediaGrid>
      {ids.map((id) => (
        <ThemePreview key={id} id={id} selected={palette === id} mode={mode} onSelect={setPalette} />
      ))}
    </MediaGrid>
  );

  return (
    <Page>
      <Stack gap={24}>
        <Stack gap={8}>
          <PageTitle>Appearance</PageTitle>
          <Text size="13" muted>
            Pick the colours the whole app is painted in. Each preview shows the page, navigation, artwork and
            accent of that theme.
          </Text>
        </Stack>

        <Stack gap={8}>
          <Heading level={2} variant="eyebrow">
            Built-in
          </Heading>
          {previewGrid(OWN_THEMES)}
        </Stack>

        {CATPPUCCIN_THEMES.length > 0 ? (
          <Stack gap={8}>
            <Heading level={2} variant="eyebrow">
              Catppuccin
            </Heading>
            {previewGrid(CATPPUCCIN_THEMES)}
          </Stack>
        ) : null}

        <Stack gap={8}>
          <Heading level={2} variant="eyebrow">
            Mode
          </Heading>
          <FilterChips label="Mode" items={modeItems} activeId={mode} onSelect={(id) => setMode(id as "dark" | "light")} />
          {availableModes.length === 1 ? (
            <Text size="12" muted>
              {themeLabels[palette]} is a {MODE_LABELS[availableModes[0] ?? "dark"].toLowerCase()}-only flavour.
            </Text>
          ) : null}
        </Stack>
      </Stack>
    </Page>
  );
}
