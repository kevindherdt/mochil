// /__gallery — the design system contract (plan §4.4). Renders every primitive at both viewports in every
// theme; Playwright screenshots this page so a token or primitive edit shows its diff on every surface at once,
// and Kevin approves the diff before it ships. Every primitive is added here in the same commit that builds it.
import { useState } from "react";
import { canonicalThemes, fontSizeKeys, radiusKeys, spaceKeys } from "../lib/tokenMeta";
import { useTheme } from "../lib/useTheme";
import { Page, Stack, Inline, Text, Heading, Button, Card, Skeleton, EmptyState, ErrorState, Async, type AsyncQueryLike } from "../ui";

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
  "bg", "surface", "raised", "line", "text", "muted", "accent", "accentInk", "wash", "error",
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

  return (
    <div style={{ minHeight: "100vh", background: "var(--color-bg)" }}>
      <Page>
        <Stack gap={24}>
          <Heading level={1} size="26">Gallery</Heading>
          <Text muted>
            Every primitive, every theme, both viewports (plan §4.4). This is the living contract — a design
            change shows its diff here before it ships anywhere else.
          </Text>

          <Inline gap={8} wrap>
            {canonicalThemes.map((id) => (
              <Button key={id} variant={id === palette ? "primary" : "secondary"} onClick={() => setPalette(id)}>
                {id}
              </Button>
            ))}
            <Button variant="secondary" onClick={() => setMode(mode === "dark" ? "light" : "dark")}>{mode}</Button>
          </Inline>

          <section data-gallery-section="colors">
            <Heading size="18">Colour roles</Heading>
            <Inline gap={16} wrap>
              {ROLES.map((role) => (
                <Swatch key={role} role={role} />
              ))}
            </Inline>
          </section>

          <section data-gallery-section="scale">
            <Heading size="18">Type scale</Heading>
            <Stack gap={4}>
              {fontSizeKeys.map((size) => (
                <Text key={size} size={size}>{size}px — The quick brown fox jumps over the lazy dog</Text>
              ))}
            </Stack>
          </section>

          <section data-gallery-section="radius">
            <Heading size="18">Radius scale</Heading>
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
            <Heading size="18">Space scale</Heading>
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
            <Heading size="18">Button</Heading>
            <Inline gap={8}>
              <Button variant="primary">Primary</Button>
              <Button variant="secondary">Secondary</Button>
              <Button variant="primary" disabled>Disabled</Button>
            </Inline>
          </section>

          <section data-gallery-section="card">
            <Heading size="18">Card</Heading>
            <Card>
              <Text>A card is the surface container — background, hairline border, radius and a shadow step,
                all from tokens.</Text>
            </Card>
          </section>

          <section data-gallery-section="skeleton">
            <Heading size="18">Skeleton</Heading>
            <Stack gap={8}>
              <Skeleton />
              <Skeleton width="60%" />
            </Stack>
          </section>

          <section data-gallery-section="states">
            <Heading size="18">Empty / error state</Heading>
            <Stack gap={12}>
              <EmptyState message="No books in this library yet." action={{ label: "Add a library", onClick: () => {} }} />
              <ErrorState onRetry={() => {}} />
            </Stack>
          </section>

          <section data-gallery-section="async">
            <Heading size="18">Async (loading / error / empty / loaded)</Heading>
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
        </Stack>
      </Page>
    </div>
  );
}
