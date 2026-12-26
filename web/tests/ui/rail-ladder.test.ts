// A rail card must stay the same size as a grid card — that is the entire reason Rail.module.css exists in the shape it
// does, and it is a property no screenshot can hold: a gallery baseline pins one width each and would happily accept
// both ladders drifting together, or one of them being edited alone.
//
// So this parses the two stylesheets and compares them: same breakpoints, same columns, same gaps, and a card width
// within a tolerance of the grid's at every step. Nothing here restates the CSS numbers on purpose — the expectation is
// derived from MediaGrid.module.css, so editing one file without the other is what fails this suite.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const ui = join(dirname(fileURLToPath(import.meta.url)), "..", "..", "src", "ui");
const gridCss = readFileSync(join(ui, "MediaGrid.module.css"), "utf8");
const railCss = readFileSync(join(ui, "Rail.module.css"), "utf8");

const space = { "4": 4, "8": 8, "12": 12, "16": 16, "24": 24, "32": 32 } as const;
type SpaceStep = keyof typeof space;

/** `var(--space-24)` -> 24. */
function tokenPx(token: string): number {
  const step = token.match(/--space-(\d+)/);
  if (!step?.[1]) throw new Error(`unexpected token ${token}`);
  return space[step[1] as SpaceStep];
}

interface Step {
  min: number;
  columns: number;
  gap: number;
}

interface Block {
  min: number;
  from: number;
  to: number;
}

/** Every `@container (min-width: Npx) { … }` block, with the source span it governs. */
function blocks(css: string): Block[] {
  const out: Block[] = [];
  for (const m of css.matchAll(/@container \(min-width: (\d+)px\) \{/g)) {
    let depth = 1;
    let i = (m.index ?? 0) + m[0].length;
    while (i < css.length && depth > 0) {
      if (css[i] === "{") depth++;
      else if (css[i] === "}") depth--;
      i++;
    }
    out.push({ min: Number(m[1]), from: m.index ?? 0, to: i });
  }
  return out;
}

/** The block governing a source offset, or undefined for the base rules. */
const blockAt = (list: Block[], at: number) => list.find((b) => at >= b.from && at < b.to);

/**
 * Walks a stylesheet in source order, emitting one step per card-width declaration with the gap in force at that step.
 *
 * Two traps here, both hit while writing this:
 *  - "the gap seen so far" is wrong: MediaGrid declares `grid-template-columns` and then `gap` inside the same 760px
 *    block, so the 760 step would read the previous step's gap and report drift that did not exist.
 *  - "the gap in this block" is also wrong: the rail only redeclares `gap` at 760, so its 1040+ steps inherit it from
 *    an ancestor block and would otherwise throw.
 * So a step takes the last gap declaration in its own block or any enclosing one — the cascade, in miniature.
 */
function steps(css: string, pattern: RegExp): Step[] {
  const scope = blocks(css);
  const gapAt: Array<{ at: number; block: Block | undefined; value: number }> = [
    // Grid declares the shorthand (`gap: row column`); the rail declares `column-gap`. In either case the
    // horizontal gap is the last value.
    ...css.matchAll(/(?<![a-z-])(?:column-gap|gap): var\(--space-(\d+)\)(?: var\(--space-(\d+)\))?/g),
  ].map((m) => {
    const key = (m[2] ?? m[1]) as SpaceStep;
    return { at: m.index ?? 0, block: blockAt(scope, m.index ?? 0), value: space[key] };
  });

  const out: Step[] = [];
  for (const match of css.matchAll(pattern)) {
    const at = match.index ?? 0;
    const own = blockAt(scope, at);
    const ownMin = own?.min ?? 0;
    // The cascade, in miniature: every gap declaration in a block whose container condition is met at this
    // step applies in source order, so the last one with min <= this step's min is in force. (The base rule is
    // min 0.) A declaration in a sibling @container block is not "enclosing" in braces but still cascades.
    const gap = gapAt.filter((g) => (g.block?.min ?? 0) <= ownMin).pop();
    if (!gap) throw new Error("a step has no gap in scope");
    out.push({ min: ownMin, columns: Number(match[1]), gap: gap.value });
  }
  return out;
}

/** Grid: `repeat(N, minmax(0, 1fr))` per breakpoint. */
const gridSteps = steps(gridCss, /repeat\((\d+), minmax\(0, 1fr\)\)/g);

/** Rail: `flex-basis: calc((100% - N * var(--space-S) - var(--rail-peek)) / N)` per breakpoint, plus the `flex:`
 *  shorthand base rule, which the pattern above does not see. */
const railSteps = steps(
  railCss,
  /flex-basis: calc\(\(100% - \d+ \* var\(--space-\d+\) - var\(--rail-peek\)\) \/ (\d+)\)/g,
);

// A pre-ladder rail is still a rail: it is described here as a fixed card width, which is exactly the bug this suite
// exists to catch, so the legacy shape must reach the width assertion and fail it loudly rather than blowing up at
// import ("no tests" is not a red, it is a broken suite).
const legacyWidth = Number(railCss.match(/\.rail > \* \{[^}]*?flex: 0 0 (\d+)px/)?.[1] ?? NaN);
{
  const base = railCss.match(
    /\.rail > \* \{[^}]*?flex: 0 0 calc\(\(100% - \d+ \* var\((--space-\d+)\) - var\(--rail-peek\)\) \/ (\d+)\)/,
  );
  if (base?.[1] && base[2]) railSteps.unshift({ min: 0, columns: Number(base[2]), gap: tokenPx(base[1]) });
}

const peek = tokenPx(railCss.match(/--rail-peek: var\((--space-\d+)\)/)?.[1] ?? "var(--space-16)");

const gridCard = (width: number, { columns, gap }: Step) => (width - (columns - 1) * gap) / columns;
/** N cards + N gutters — one more gutter than the grid, which is what makes the peek show without costing a card.
 *  A rail with no ladder at all still has a card width: the legacy fixed one, which fails the tolerance below. */
const railCard = (width: number, step: Step) =>
  railSteps.length ? (width - step.columns * step.gap - peek) / step.columns : legacyWidth;

const stepAt = (list: Step[], width: number) => list.filter((step) => width >= step.min).pop()!;

/** Selectors minted inside any `@container` block — i.e. rules that only apply to some other element's width. */
function queriedSelectors(css: string): string[] {
  return blocks(css).flatMap(({ from, to }) => [
    ...css.slice(from, to).matchAll(/(\.[A-Za-z][\w-]*)(?:\s|,|\{|:)/g),
  ]).map((m) => m[1] as string);
}

describe("rail cards match grid cards", () => {
  // The numbers below can all be right while the feature is broken, and that is exactly what happened: `.rail` held
  // `container-type` AND was the element the `@container` blocks styled. An element cannot query its own size, so
  // every step past the phone one was dead — cards were computed against 24px gutters while `gap` stayed 12px, and the
  // peek grew to 76px. The ladder parsed clean the whole time. So the structure is asserted, not just the arithmetic:
  // the query container must be a different element from the ones the queries size.
  it("puts the container query subject on a wrapper, not on the element it styles", () => {
    const containerSelectors = [...railCss.matchAll(/(\.[A-Za-z][\w-]*)\s*\{[^}]*container-type:\s*inline-size/g)]
      .map((m) => m[1] as string);
    expect(containerSelectors.length).toBeGreaterThan(0);

    const queried = queriedSelectors(railCss);
    for (const sel of containerSelectors) {
      expect(queried, `${sel} declares container-type and is also styled inside an @container block, so those rules can never match`).not.toContain(sel);
    }
  });

  it("parses the grid's ladder", () => {
    expect(gridSteps.length).toBeGreaterThan(8);
  });

  it("derives the rail from the grid's ladder instead of a fixed width", () => {
    expect(railSteps.length).toBe(gridSteps.length);
  });

  it("uses the grid's breakpoints, column counts and gaps", () => {
    expect(railSteps).toEqual(gridSteps);
  });

  // RED before the fix: the old rule was `flex: 0 0 128px`, which at a 1228px column rendered 120px cards against the
  // grid's 226px — a 47% difference. This is the assertion that failed on that code.
  it("renders a card within 10% of the grid's width from 320px to 2560px", () => {
    let worst = { delta: 0, width: 0 };
    for (let width = 320; width <= 2560; width += 2) {
      const delta = (railCard(width, stepAt(railSteps, width)) / gridCard(width, stepAt(gridSteps, width)) - 1) * 100;
      if (Math.abs(delta) > Math.abs(worst.delta)) worst = { delta, width };
    }
    // 9.1% at 320px, where the fixed peek is proportionally largest; ~3% at any desktop width.
    expect(Math.abs(worst.delta)).toBeLessThan(10);
  });

  it("always overflows by exactly the peek, so the next card shows", () => {
    for (const width of [320, 358, 390, 480, 760, 1024, 1228, 1440, 1920, 2560]) {
      const step = stepAt(railSteps, width);
      const card = railCard(width, step);
      // The (N+1)th card starts at N * card + N * gap.
      const nextStarts = step.columns * card + step.columns * step.gap;
      expect(nextStarts).toBeLessThan(width);
      expect(width - nextStarts).toBeCloseTo(peek, 5);
    }
  });
});

/** Row gap declarations, cascade-resolved the same way as the column gap. */
function rowGapAt(css: string, width: number): number {
  const scope = blocks(css);
  const gaps = [...css.matchAll(/(?<![a-z-])gap: var\(--space-(\d+)\) var\(--space-(\d+)\)/g)].map((m) => ({
    at: m.index ?? 0,
    block: blockAt(scope, m.index ?? 0),
    value: space[m[1] as SpaceStep],
  }));
  const stepMin = stepAt(gridSteps, width).min;
  let value = NaN;
  for (const gap of gaps) {
    const min = gap.block?.min ?? 0;
    if (min <= stepMin) value = gap.value;
  }
  return value;
}

describe("media grid ladder", () => {
  it("gives phones three columns from 340px and two below that", () => {
    expect(stepAt(gridSteps, 320).columns).toBe(2);
    expect(stepAt(gridSteps, 339).columns).toBe(2);
    expect(stepAt(gridSteps, 340).columns).toBe(3);
    expect(stepAt(gridSteps, 358).columns).toBe(3);
    expect(stepAt(gridSteps, 390).columns).toBe(3);
  });

  it("keeps the row gap larger than the column gap at every width", () => {
    for (const width of [320, 358, 520, 760, 1024, 1440, 1920]) {
      const columns = stepAt(gridSteps, width).columns;
      expect(columns, `width ${width}`).toBeGreaterThan(0);
      expect(rowGapAt(gridCss, width), `width ${width}`).toBeGreaterThan(stepAt(gridSteps, width).gap);
    }
  });

  it("keeps desktop posters about 160–190px wide", () => {
    for (const width of [1024, 1280, 1440, 1920]) {
      const card = gridCard(width, stepAt(gridSteps, width));
      expect(card, `width ${width}`).toBeGreaterThanOrEqual(158);
      expect(card, `width ${width}`).toBeLessThanOrEqual(193);
    }
  });

  it("sizes the wide rail variant for 16:9 cards (~250px phone, ~300px desktop)", () => {
    expect(railCss).toMatch(/\.wide \.rail > \* \{[^}]*flex: 0 0 250px/);
    expect(railCss).toMatch(/@container \(min-width: 760px\) \{[^}]*\.wide \.rail > \* \{[^}]*flex-basis: 300px/);
  });
});
