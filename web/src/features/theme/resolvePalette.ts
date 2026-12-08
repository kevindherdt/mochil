// features/theme/resolvePalette.ts — kept out of ThemeContext.tsx so that file exports only components (React fast
// refresh needs that), while the tests can still import the rule on its own.
import { paletteAliases, canonicalThemes, type CanonicalTheme } from "../../lib/tokenMeta";

/** Resolve a stored palette id to one the app still ships. A pick saved before a theme was retired (or renamed) is
    not a valid `[data-palette]`, and the failure is silent and total: every `var()` falls back, so the app renders
    with no colours rather than a wrong theme. `paletteAliases` is the generated list of retired ids; anything else
    unknown is treated as no pick at all and the default applies. */
export function resolvePalette(stored: string | undefined): CanonicalTheme | undefined {
  if (stored === undefined) return undefined;
  if ((canonicalThemes as readonly string[]).includes(stored)) return stored as CanonicalTheme;
  return paletteAliases[stored];
}
