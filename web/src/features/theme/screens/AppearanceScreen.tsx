// features/theme/screens/AppearanceScreen.tsx — Settings → Appearance: which palette the app is painted in, and
// which mode of that palette (features/theme/ThemeContext persists both to localStorage).
//
// Two things this screen has to get right that one flat row of eight pills would not:
//   1. Catppuccin is a *family* — four flavours of one scheme, not four unrelated themes. Listing them inline with
//      Ember and Tide makes the picker read as noise; a second labelled row says "these belong together".
//   2. Modes are per-palette. Catppuccin ships one light flavour (Latte) and three dark ones (Frappe, Macchiato,
//      Mocha), so on a dark-only flavour the Mode row must not offer a Light pill that paints identical pixels.
//      `themeModes` is the generated source of truth for which modes a palette defines.
import { canonicalThemes, themeLabels, themeModes, type CanonicalTheme } from "../../../lib/tokenMeta";
import { Page, Stack, Heading, Text, PillRow } from "../../../ui";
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
  const pillRow = (ids: readonly CanonicalTheme[]) => (
    <PillRow
      items={ids.map((id) => ({ id, label: themeLabels[id] }))}
      activeId={palette}
      onSelect={(id) => setPalette(id as CanonicalTheme)}
      wrap
    />
  );

  return (
    <Page>
      <Stack gap={24}>
        <Heading level={1}>Appearance</Heading>

        <Stack gap={8}>
          <Text size="13" muted>
            Built-in
          </Text>
          {pillRow(OWN_THEMES)}
        </Stack>

        {CATPPUCCIN_THEMES.length > 0 ? (
          <Stack gap={8}>
            <Text size="13" muted>
              Catppuccin
            </Text>
            {pillRow(CATPPUCCIN_THEMES)}
          </Stack>
        ) : null}

        <Stack gap={8}>
          <Text size="13" muted>
            Mode
          </Text>
          <PillRow
            items={modeItems}
            activeId={mode}
            onSelect={(id) => setMode(id as (typeof availableModes)[number])}
            wrap
          />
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
