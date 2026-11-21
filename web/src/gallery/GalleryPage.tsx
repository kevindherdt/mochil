// /__gallery — the design system contract (plan §4.4). Renders every primitive at both viewports in every theme;
// Playwright screenshots this page so a token or primitive edit shows its diff on every surface at once, and
// Kevin approves the diff before it ships. v1 here is intentionally small (tokens only) — primitives land as
// they're built in Phase 1/2, each one gets added to this page in the same commit that adds it.
import { useState } from "react";
import { canonicalThemes, fontSizeKeys, type CanonicalTheme } from "../lib/tokenMeta";

function Swatch({ role }: { role: string }) {
  const kebab = role.replace(/[A-Z]/g, (ch) => "-" + ch.toLowerCase());
  return (
    <div style={{ display: "flex", flexDirection: "column", alignItems: "center", gap: "var(--space-4)" }}>
      <div
        style={{
          width: 48,
          height: 48,
          borderRadius: "var(--radius-8)",
          border: "1px solid var(--color-line)",
          background: `var(--color-${kebab})`,
        }}
      />
      <span style={{ fontSize: "var(--font-size-11)", color: "var(--color-muted)" }}>{role}</span>
    </div>
  );
}

const ROLES = [
  "bg", "surface", "raised", "line", "text", "muted", "accent", "accentInk", "wash", "error",
  "accentVideo", "accentMusic", "accentPodcast", "accentComics",
];

export function GalleryPage() {
  const [palette, setPalette] = useState<CanonicalTheme>(canonicalThemes[0]);
  const [mode, setMode] = useState<"dark" | "light">("dark");

  return (
    <div data-palette={palette} data-theme={mode} style={{ minHeight: "100vh", background: "var(--color-bg)", color: "var(--color-text)", padding: "var(--space-24)" }}>
      <h1 style={{ fontSize: "var(--font-size-26)" }}>Gallery</h1>
      <p style={{ color: "var(--color-muted)" }}>
        Every primitive, every theme, both viewports (plan §4.4). This is the living contract — a design change
        shows its diff here before it ships anywhere else.
      </p>

      <div style={{ display: "flex", gap: "var(--space-8)", margin: "var(--space-16) 0" }}>
        {canonicalThemes.map((id) => (
          <button
            key={id}
            onClick={() => setPalette(id)}
            style={{
              padding: "var(--space-8) var(--space-12)",
              borderRadius: "var(--radius-pill)",
              border: `1px solid var(--color-line)`,
              background: id === palette ? "var(--color-accent)" : "var(--color-surface)",
              color: id === palette ? "var(--color-accent-ink)" : "var(--color-text)",
            }}
          >
            {id}
          </button>
        ))}
        <button onClick={() => setMode(mode === "dark" ? "light" : "dark")}>{mode}</button>
      </div>

      <section data-gallery-section="colors">
        <h2 style={{ fontSize: "var(--font-size-18)" }}>Colour roles</h2>
        <div style={{ display: "flex", gap: "var(--space-16)", flexWrap: "wrap" }}>
          {ROLES.map((role) => (
            <Swatch key={role} role={role} />
          ))}
        </div>
      </section>

      <section data-gallery-section="scale" style={{ marginTop: "var(--space-24)" }}>
        <h2 style={{ fontSize: "var(--font-size-18)" }}>Type scale</h2>
        {fontSizeKeys.map((size) => (
          <p key={size} style={{ fontSize: `var(--font-size-${size})` }}>
            {size}px — The quick brown fox jumps over the lazy dog
          </p>
        ))}
      </section>
    </div>
  );
}
