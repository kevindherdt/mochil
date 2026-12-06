// features/theme/ThemeContext.tsx — lifts `lib/useTheme` into a context so a Settings screen (a different
// component subtree than App.tsx's root) can read and change the active theme.
//
// A pick has to survive three different things, and they need three different stores:
//   · a reload, in the same browser  → localStorage (synchronous, so the first paint is already right)
//   · a container rebuild            → the server, which keeps it on the data volume
//   · a different device or origin   → the server again; localStorage is per origin and never travels
// So localStorage wins when it holds a pick (the more recent local action), the server's answer is adopted when it
// does not, and every deliberate choice is mirrored back. `appearance.theme` in config is the floor under both.
import { createContext, useCallback, useContext, useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { defaultTheme, paletteAliases, canonicalThemes, type CanonicalTheme } from "../../lib/tokenMeta";
import { resolveMode, type ThemeMode } from "../../lib/useTheme";

const STORAGE_KEY = "mochil:theme";
const SERVER_PATH = "/api/theme";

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

function writeStored(palette: CanonicalTheme, mode: ThemeMode) {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify({ palette, mode }));
  } catch {
    // A fresh visitor with no storage (or a full quota) just gets the default every time — not worth failing
    // the whole app over.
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
  const [palette, setPaletteState] = useState<CanonicalTheme>(resolvePalette(stored?.palette) ?? defaultTheme);
  const [mode, setModeState] = useState<ThemeMode>(stored?.mode ?? "dark");
  // Whether this session made a deliberate choice. It gates the server write: mirroring the *starting* value would
  // record the default as the reader's preference on every page load, so the setting could never be left unset.
  const chosen = useRef(false);

  // Derived, not corrected afterwards in an effect. A flavour that lacks the current mode (Latte ships light only,
  // Mocha dark only) would otherwise be rendered in a mode it has no colours for, and the picker would show a mode
  // the page was not using. Resolving it during render keeps the two in step by construction — the effect that called
  // setMode did the same job one frame late, and React rejects that shape outright now.
  const mounted = resolveMode(palette, mode);

  const setPalette = useCallback((next: CanonicalTheme) => {
    chosen.current = true;
    setPaletteState(next);
  }, []);
  const setMode = useCallback((next: ThemeMode) => {
    chosen.current = true;
    setModeState(next);
  }, []);

  // Adopt the server's answer only when this browser has none. It is what makes a pick follow the reader to another
  // device, and what makes a rebuilt container open in the theme everyone was already using.
  useEffect(() => {
    if (stored !== undefined) return;
    let cancelled = false;
    fetch(SERVER_PATH, { headers: { Accept: "application/json" }, credentials: "same-origin" })
      .then((response) => (response.ok ? (response.json() as Promise<{ palette?: string; mode?: string }>) : undefined))
      .then((remote) => {
        if (cancelled || remote === undefined) return;
        const nextPalette = resolvePalette(remote.palette);
        if (nextPalette === undefined) return;
        setPaletteState(nextPalette);
        setModeState(remote.mode === "light" ? "light" : "dark");
      })
      // A server that does not answer (signed out, offline) leaves the shipped default in place: the picker still
      // works, and the next deliberate choice is retried when the server is reachable.
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
    // Deliberately mount-only: `stored` is read once, and re-running would re-adopt a theme the reader just changed.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    document.documentElement.dataset.palette = palette;
    document.documentElement.dataset.theme = mounted;
    writeStored(palette, mounted);
    if (!chosen.current) return;
    void fetch(SERVER_PATH, {
      method: "PUT",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      credentials: "same-origin",
      body: JSON.stringify({ palette, mode: mounted }),
    }).catch(() => undefined);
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
