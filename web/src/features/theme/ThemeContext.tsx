// features/theme/ThemeContext.tsx — lifts `lib/useTheme` into a context so a Settings screen (a different
// component subtree than App.tsx's root) can read and change the active theme, and persists the pick to
// localStorage so it survives a reload — previously every visit reset silently to Tide/dark regardless of what
// had been picked, because `useTheme` was only ever called once at the app root with no storage underneath it.
import { createContext, useContext, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { defaultTheme, paletteAliases, canonicalThemes, type CanonicalTheme } from "../../lib/tokenMeta";
import { resolveMode, type ThemeMode } from "../../lib/useTheme";

const STORAGE_KEY = "mochil:theme";

interface StoredTheme {
  palette: CanonicalTheme;
  mode: ThemeMode;
}

/** Resolve a stored palette id to one the app still ships. A pick saved before a theme was retired (or renamed) is
    not a valid `[data-palette]`, and the failure is silent and total: every `var()` falls back, so the app renders
    with no colours rather than a wrong theme. `paletteAliases` is the generated list of retired ids; anything else
    unknown is treated as no pick at all and the default applies. */
export function resolvePalette(stored: string | undefined): CanonicalTheme | undefined {
  if (stored === undefined) return undefined;
  if ((canonicalThemes as readonly string[]).includes(stored)) return stored as CanonicalTheme;
  return paletteAliases[stored];
}

function readStored(): StoredTheme | undefined {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    return raw ? (JSON.parse(raw) as StoredTheme) : undefined;
  } catch {
    return undefined;
  }
}

export interface ThemeContextValue {
  palette: CanonicalTheme;
  mode: ThemeMode;
  setPalette: (palette: CanonicalTheme) => void;
  setMode: (mode: ThemeMode) => void;
}

const ThemeContext = createContext<ThemeContextValue | undefined>(undefined);

export function ThemeProvider({ children }: { children: ReactNode }) {
  const stored = readStored();
  const [palette, setPalette] = useState<CanonicalTheme>(resolvePalette(stored?.palette) ?? defaultTheme);
  const [mode, setMode] = useState<ThemeMode>(stored?.mode ?? "dark");

  // Derived, not corrected afterwards in an effect. A flavour that lacks the current mode (Latte ships light only,
  // Mocha dark only) would otherwise be rendered in a mode it has no colours for, and the picker would show a mode
  // the page was not using. Resolving it during render keeps the two in step by construction — the effect that called
  // setMode did the same job one frame late, and React rejects that shape outright now.
  const mounted = resolveMode(palette, mode);

  useEffect(() => {
    document.documentElement.dataset.palette = palette;
    document.documentElement.dataset.theme = mounted;
    try {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify({ palette, mode: mounted }));
    } catch {
      // A fresh visitor with no storage (or a full quota) just gets the default every time — not worth failing
      // the whole app over.
    }
  }, [palette, mounted]);

  return <ThemeContext.Provider value={{ palette, mode: mounted, setPalette, setMode }}>{children}</ThemeContext.Provider>;
}

// react-refresh/only-export-components would rather this hook lived in its own file; co-locating a context's
// provider and consumer hook is worth the HMR cost (matches features/player/PlayerContext.tsx's own precedent).
// eslint-disable-next-line react-refresh/only-export-components
export function useThemeContext(): ThemeContextValue {
  const value = useContext(ThemeContext);
  if (value === undefined) throw new Error("useThemeContext must be used inside <ThemeProvider>");
  return value;
}
