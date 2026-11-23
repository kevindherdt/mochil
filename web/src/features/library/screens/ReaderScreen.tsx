// features/library/screens/ReaderScreen.tsx — reading a book inside /next.
//
// This is the piece that kept the legacy UI alive: `/next`'s Read button used to hand off to `reader-readium.html`, so
// "the old UI is still there" was true for exactly one thing — the book you were reading. The engine itself is fine and
// stays: the server already serves a Readium Web Publication Manifest at /api/readium/<lib>/<id>/ and the vendored
// Readium navigator at /assets/vendor/readium/readium.js. What was legacy was the *page* around it (its own header, TOC,
// settings sheet, sync code, all hand-written DOM). This mounts the same navigator inside the new shell instead.
//
// Deliberately stage 1, and it says so rather than pretending: page turning, resume, progress sync and "back" work.
// The table of contents, reader settings (fonts, themes, margins), search and narration are the next stages — the
// legacy reader keeps those until they are ported, so nothing is lost in the meantime.
//
// The Readium module is loaded at runtime with a `@vite-ignore` dynamic import: it is a vendored ES module the server
// serves, not an npm dependency, and bundling it into the entry chunk would blow the 170 kB budget on its own.
import { useEffect, useRef, useState } from "react";
import { useNavigate, useParams, useRouter, useSearch } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { Text } from "../../../ui";

/** The parts of the vendored Readium build this screen uses. Typed here rather than as `any` so a rename in the
 *  vendored bundle shows up as a type error instead of a blank page. */
interface ReadiumLocator {
  href?: string;
  locations?: {
    totalProgression?: number;
    progression?: number;
    /** Page number within the whole book, when the navigator knows it. */
    position?: number;
  };
}

interface ReadiumNavigator {
  load: () => Promise<void>;
  /** The vendored build calls these goForward/goBackward (and goLeft/goRight for paged spreads); there is no
   *  goNext/goPrevious, and calling those silently did nothing because they were optional. */
  goForward?: () => Promise<boolean | void> | void;
  goBackward?: () => Promise<boolean | void> | void;
  goLeft?: () => Promise<boolean | void> | void;
  goRight?: () => Promise<boolean | void> | void;
  go: (locator: ReadiumLocator, animated?: boolean) => Promise<boolean | void> | void;
  currentLocator?: ReadiumLocator;
}

interface ReadiumManifest {
  metadata?: { title?: unknown };
  readingOrder?: { links?: { href?: string }[] };
  setSelfLink?: (url: string) => void;
}

interface ReadiumPosition {
  serialize?: () => unknown;
  locations?: { totalProgression?: number };
}

interface ReadiumPublication {
  /** The reading order resolved into page-sized positions. The navigator needs these to page at all. */
  positionsFromManifest?: () => Promise<ReadiumPosition[]>;
}

interface ReadiumModule {
  /** Six arguments, and all of them matter: (element, publication, callbacks, positions, initial, options).
   *  Constructing with three — which this screen did at first — gives a navigator that renders the first page and
   *  then cannot turn it, because it has no positions to turn to. */
  EpubNavigator: new (
    element: HTMLElement,
    publication: unknown,
    callbacks: {
      positionChanged?: (locator: ReadiumLocator) => void;
      frameLoaded?: (frame: { document: Document }) => void;
      tap?: () => boolean;
      click?: () => boolean;
    },
    positions?: unknown[],
    initial?: unknown,
    options?: { preferences?: Record<string, unknown>; defaults?: Record<string, unknown> },
  ) => ReadiumNavigator;
  Manifest: { deserialize: (json: unknown) => ReadiumManifest | undefined };
  Publication: new (options: { manifest: ReadiumManifest; fetcher: unknown }) => ReadiumPublication;
  HttpFetcher: new (headers?: unknown, baseUrl?: string) => unknown;
}

const DEVICE_KEY = "mochil-device-id";

function deviceId(): string {
  try {
    const existing = localStorage.getItem(DEVICE_KEY);
    if (existing !== null && existing !== "") return existing;
    const created = crypto.randomUUID?.() ?? Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, "0")).join("");
    localStorage.setItem(DEVICE_KEY, created);
    return created;
  } catch {
    return "web-reader";
  }
}

function titleOf(manifest: ReadiumManifest): string {
  const raw = manifest.metadata?.title;
  if (typeof raw === "string") return raw;
  if (typeof raw === "object" && raw !== null && "getTranslation" in raw) {
    const translate = (raw as { getTranslation?: (language: string) => string }).getTranslation;
    if (typeof translate === "function") return translate.call(raw, "en");
  }
  return "Reading";
}

export function ReaderScreen() {
  const { libraryId, itemId } = useParams({ strict: false }) as { libraryId?: string; itemId?: string };
  const search = useSearch({ strict: false }) as { return?: string };
  const navigate = useNavigate();
  const router = useRouter();
  const host = useRef<HTMLDivElement | null>(null);
  const [title, setTitle] = useState("Reading");
  const [fraction, setFraction] = useState(0);
  const [error, setError] = useState<string | null>(null);

  // Where "back" goes: the caller passes ?return=<path> (the book's own detail page), which is what keeps a reader
  // from dropping someone into the library instead of back where they were.
  const returnTo = search.return;

  useEffect(() => {
    if (libraryId === undefined || itemId === undefined || host.current === null) return undefined;
    let navigator: ReadiumNavigator | undefined;
    // The manifest's reading order, kept for progress: a locator's own progression is relative to its chapter.
    let spineLinks: { href?: string }[] = [];
    let cancelled = false;
    let saveTimer: number | undefined;
    const device = deviceId();

    async function save(position: ReadiumLocator) {
      // Same derivation the positionChanged handler uses; a locator without a whole-book progression still has a
      // spine position, and reporting 0 for it is how the reader first shipped with progress that never moved.
      const within = position.locations?.progression;
      const index = spineLinks.findIndex(
        (link) => link.href !== undefined && position.href !== undefined && (position.href === link.href || position.href.endsWith(link.href)),
      );
      const value =
        typeof position.locations?.totalProgression === "number" && Number.isFinite(position.locations.totalProgression)
          ? position.locations.totalProgression
          : spineLinks.length === 0
            ? 0
            : ((index === -1 ? 0 : index) + (typeof within === "number" && Number.isFinite(within) ? within : 0)) / spineLinks.length;
      await fetch(`/api/reading/${encodeURIComponent(libraryId!)}/${encodeURIComponent(itemId!)}`, {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ cfi: "", fraction: value, device_id: device, device_name: navigator?.constructor?.name ?? "Web reader" }),
      }).catch(() => undefined);
    }

    async function boot() {
      try {
        const moduleUrl = "/assets/vendor/readium/readium.js?v=2";
        const readium = (await import(/* @vite-ignore */ moduleUrl)) as unknown as ReadiumModule;
        // The reader's own preferences decide whether the navigator paginates or scrolls; constructing it with an
        // empty preferences object is what left it unable to turn a page. Same source the legacy reader uses.
        const settingsUrl = "/assets/reader-settings.js?v=5";
        const readerSettings = (await import(/* @vite-ignore */ settingsUrl)) as unknown as {
          loadReaderSettings: () => unknown;
          readiumPreferences: (settings: unknown, appTheme: string) => Record<string, unknown>;
        };
        const preferences = readerSettings.readiumPreferences(readerSettings.loadReaderSettings(), "dark");
        const base = `${location.origin}/api/readium/${encodeURIComponent(libraryId!)}/${encodeURIComponent(itemId!)}/`;
        const response = await fetch(`${base}manifest.json`, { credentials: "include" });
        if (!response.ok) throw new Error("This book cannot be opened.");
        const json: unknown = await response.json();
        const manifest = readium.Manifest.deserialize(json);
        if (manifest === undefined) throw new Error("The book manifest is invalid.");
        manifest.setSelfLink?.(`${base}manifest.json`);
        if (cancelled || host.current === null) return;
        setTitle(titleOf(manifest));

        const publication = new readium.Publication({ manifest, fetcher: new readium.HttpFetcher(undefined, base) });

        // Pages the navigator can actually turn to. Computed from the manifest, which is what the legacy reader does;
        // without them `goForward` has nowhere to go and `positionChanged` never carries a progression.
        // The navigator is handed the position *objects* from positionsFromManifest, exactly as the legacy reader does.
        // Serialised copies were passed first, which looked equivalent and left the navigator without usable
        // positions: it pages by calling methods on them, not by reading their JSON.
        let positions: unknown[] = [];
        try {
          positions = (await publication.positionsFromManifest?.()) ?? [];
        } catch {
          positions = [];
        }
        // Page turning is ours to wire. The navigator renders the chapter; it does not install keys, and the frames
        // it creates swallow them, so the handler has to be attached to each frame as it loads as well as here.
        const turn = (delta: number) => {
          if (navigator === undefined) return;
          if (delta > 0) void (navigator.goForward ?? navigator.goRight)?.();
          else void (navigator.goBackward ?? navigator.goLeft)?.();
        };
        const onKey = (event: KeyboardEvent) => {
          if (event.key === "ArrowRight" || event.key === "PageDown" || event.key === " ") {
            event.preventDefault();
            turn(1);
          } else if (event.key === "ArrowLeft" || event.key === "PageUp") {
            event.preventDefault();
            turn(-1);
          }
        };
        window.addEventListener("keydown", onKey);

        // Book-length in spine items, so a position inside chapter 12 of 39 is not reported as "0%".
        const spine = manifest.readingOrder?.links ?? [];
        spineLinks = spine;
        // The navigator reports an absolute href while the manifest's reading order holds relative ones, so this
        // compares by suffix. Exact equality silently matched nothing, which is why progress read 0 on every page.
        const spineAt = (href: string | undefined) => {
          if (href === undefined) return 0;
          const index = spine.findIndex((link) => link.href !== undefined && (href === link.href || href.endsWith(link.href)));
          return index === -1 ? 0 : index;
        };
        const progressOf = (locator: ReadiumLocator) => {
          const whole = locator.locations?.totalProgression;
          if (typeof whole === "number" && Number.isFinite(whole)) return whole;
          const within = locator.locations?.progression;
          const part = typeof within === "number" && Number.isFinite(within) ? within : 0;
          return spine.length === 0 ? 0 : (spineAt(locator.href) + part) / spine.length;
        };

        // Where to open: the position nearest the stored fraction, handed to the navigator as `initial` rather than
        // navigating after the fact — that is the only resume the legacy reader uses, and it is what the positions
        // list is for.
        const storedFraction = await fetch(`/api/reading/${encodeURIComponent(libraryId!)}/${encodeURIComponent(itemId!)}`, {
          credentials: "include",
        })
          .then((result) => (result.ok ? (result.json() as Promise<{ fraction?: number }>) : undefined))
          .catch(() => undefined);
        const resumeAt = storedFraction?.fraction ?? 0;
        let initial: unknown;
        if (positions.length > 1 && resumeAt > 0.001) {
          const index = Math.min(positions.length - 1, Math.max(0, Math.round(resumeAt * (positions.length - 1))));
          initial = positions[index];
        }

        navigator = new readium.EpubNavigator(host.current, publication, {
          frameLoaded(frame) {
            frame.document.addEventListener("keydown", onKey);
          },
          // The navigator offers these before it pages by itself; returning true says "handled".
          tap: () => false,
          click: () => false,
          positionChanged(locator) {
            const value = progressOf(locator);
            setFraction(value);
            // Debounced: a page turn is not worth a request, but stopping mid-chapter must not lose the place either.
            window.clearTimeout(saveTimer);
            saveTimer = window.setTimeout(() => void save(locator), 1500);
          },
        }, positions, initial, { preferences, defaults: {} });
        await navigator.load();
        if (cancelled) return;

        // A click in the right third of the page turns forward, the left third back — the tap zone every reader has.
        // A click in the right third of the page turns forward, the left third back — the tap zone every reader has.
        host.current?.addEventListener("click", (event) => {
          const element = host.current;
          if (element === null) return;
          const box = element.getBoundingClientRect();
          const ratio = (event.clientX - box.left) / box.width;
          if (ratio > 0.66) turn(1);
          else if (ratio < 0.34) turn(-1);
        });
        if (resumeAt > 0.001) setFraction(resumeAt);
      } catch (caught) {
        if (cancelled) return;
        setError(caught instanceof Error ? caught.message : "This book cannot be opened.");
      }
    }

    void boot();
    return () => {
      cancelled = true;
      window.clearTimeout(saveTimer);
      // Leaving is the one save that must not be lost to a debounce.
      const position = navigator?.currentLocator;
      if (position !== undefined) void save(position);
    };
  }, [libraryId, itemId]);

  const goBack = () => {
    // `?return` is the book's own detail page; without it, the browser's own history is the honest answer.
    if (returnTo !== undefined && returnTo.startsWith("/")) void navigate({ to: returnTo });
    else router.history.back();
  };

  return (
    <div style={{ display: "flex", flexDirection: "column", height: "100%", minHeight: 0 }}>
      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: "var(--space-12)",
          padding: "10px 16px",
          borderBottom: "1px solid var(--color-line)",
          flexShrink: 0,
        }}
      >
        <button
          type="button"
          onClick={goBack}
          style={{
            display: "inline-flex",
            alignItems: "center",
            gap: "var(--space-4)",
            padding: "6px 12px",
            border: "1px solid var(--color-line)",
            borderRadius: "var(--radius-pill)",
            background: "var(--color-surface)",
            color: "var(--color-text)",
            font: "inherit",
            cursor: "pointer",
          }}
        >
          <ArrowLeft size={16} aria-hidden="true" />
          <span>Back</span>
        </button>
        <div style={{ flex: 1, minWidth: 0, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
          <Text size="14">{title}</Text>
        </div>
        <Text size="11" muted>
          {fraction > 0 ? `${Math.round(fraction * 100)}%` : ""}
        </Text>
      </div>

      {error !== null ? (
        <div style={{ padding: 24, display: "flex", flexDirection: "column", gap: "var(--space-8)" }}>
          <Text size="14">{error}</Text>
          <Text size="12" muted>
            The reading position and the file are untouched. Try again, or open it from the library.
          </Text>
        </div>
      ) : (
        <div ref={host} style={{ flex: 1, minHeight: 0, overflow: "hidden" }} />
      )}
    </div>
  );
}
