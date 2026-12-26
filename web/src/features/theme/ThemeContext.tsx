// features/theme/ThemeContext.tsx — lifts `lib/useTheme` into a context so a Settings screen (a different
// component subtree than App.tsx's root) can read and change the active theme.
//
// A pick has to survive three different things, and they need three different stores:
//   · a reload, in the same browser  → localStorage (synchronous, so the first paint is already right)
//   · a container rebuild            → the server, which keeps it on the data volume
//   · a different device or origin   → the server again; localStorage is per origin and never travels
// So localStorage wins when it holds a pick for THIS account (the more recent local action), the server's answer is
// adopted when it does not, and every deliberate choice is mirrored back. `appearance.theme` in config is the floor
// under both.
//
// "For this account" is the part that used to be missing: the key did not name a person, so a pick made by whoever
// signed in first on a shared browser outlived the sign-in and silently overrode every later account's own theme,
// forever. The stored pick now records whose it is, and a server answer for a different account wins.
import { createContext, useCallback, useContext, useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { defaultTheme, type CanonicalTheme } from "../../lib/tokenMeta";
import { resolvePalette } from "./resolvePalette";
import { resolveMode, type ThemeMode } from "../../lib/useTheme";
import { applyThemeColor } from "../../lib/themeColor";

const STORAGE_KEY = "mochil:theme";
const SERVER_PATH = "/api/theme";

interface StoredTheme {
  palette: CanonicalTheme;
  mode: ThemeMode;
  /** Which account made this pick. Absent on picks written before accounts were recorded. */
  account?: string;
}

function readStored(): StoredTheme | undefined {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    return raw ? (JSON.parse(raw) as StoredTheme) : undefined;
  } catch {
    return undefined;
  }
}

function writeStored(palette: CanonicalTheme, mode: ThemeMode, account: string) {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify({ palette, mode, account }));
  } catch {
    // A fresh visitor with no storage (or a full quota) just gets the default every time — not worth failing
    // the whole app over.
  }
}

interface ServerTheme {
  palette?: string;
  mode?: string;
  account?: string;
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
  // The account the stored pick belongs to, as far as this browser knows. It is what the PUT is addressed to.
  const account = useRef(stored?.account ?? "");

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

  // Ask the server which theme this account should wear, and adopt it when this browser has no pick of its own for
  // that same account. It is what makes a pick follow the reader to another device, and what makes a rebuilt
  // container open in the theme everyone was already using.
  useEffect(() => {
    let cancelled = false;
    fetch(SERVER_PATH, { headers: { Accept: "application/json" }, credentials: "same-origin" })
      .then((response) => (response.ok ? (response.json() as Promise<ServerTheme>) : undefined))
      .then((remote) => {
        if (cancelled || remote === undefined) return;
        // A deliberate pick made while this request was in flight is newer than the server's answer; adopting
        // the answer here would visibly undo the click and overwrite the pick localStorage just recorded.
        if (chosen.current) return;
        const remoteAccount = remote.account ?? "";
        const local = readStored();
        // A stored pick is this browser's most recent action — but only for the account that made it. Someone else
        // signing in must not inherit it, so a mismatch means the server's answer wins and the stale pick is replaced.
        if (local !== undefined && local.account === remoteAccount && remoteAccount !== "") return;
        const nextPalette = resolvePalette(remote.palette);
        if (nextPalette === undefined) return;
        const nextMode: ThemeMode = remote.mode === "light" ? "light" : "dark";
        account.current = remoteAccount;
        setPaletteState(nextPalette);
        setModeState(nextMode);
        writeStored(nextPalette, nextMode, remoteAccount);
      })
      // A server that does not answer (signed out, offline) leaves the shipped default in place: the picker still
      // works, and the next deliberate choice is retried when the server is reachable.
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
    // Deliberately mount-only: re-running would re-adopt a theme the reader just changed.
  }, []);

  // Rapid picks must land in the order they were made. Two PUTs in flight can finish out of order, and the slower one
  // then writes the earlier choice last — the setting silently reverts to the theme the reader moved away from. The
  // writes are chained instead, so each one leaves only after the previous response has arrived.
  const queue = useRef<Promise<void>>(Promise.resolve());
  useEffect(() => {
    document.documentElement.dataset.palette = palette;
    document.documentElement.dataset.theme = mounted;
    applyThemeColor(palette, mounted);
    writeStored(palette, mounted, account.current);
    if (!chosen.current) return;
    const body = JSON.stringify({ palette, mode: mounted });
    queue.current = queue.current.then(() =>
      fetch(SERVER_PATH, {
        method: "PUT",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        credentials: "same-origin",
        body,
      })
        .then(() => undefined)
        // A failed write is not retried here: the reader's next pick sends the current theme again, and a stale
        // failure must not stall every later write in the chain.
        .catch(() => undefined),
    );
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
