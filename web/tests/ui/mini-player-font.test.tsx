// The mini player's open button is a native <button>: without `font-family: inherit` the title and artist fall
// back to the browser's system face (Arial) while everything around them is Source Sans. The global reset also
// catches every other native button, input, select and textarea that does not set its own family.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { MiniPlayerBar } from "../../src/ui/MiniPlayerBar";

afterEach(cleanup);

describe("MiniPlayerBar font inheritance", () => {
  it("draws the title and subtitle with the inherited app face", () => {
    const css = readFileSync(join(process.cwd(), "src/ui/MiniPlayerBar.module.css"), "utf8");
    expect(css).toMatch(/\.open\s*\{[^}]*font-family:\s*inherit/s);
    expect(css).toMatch(/\.volume\s*\{[^}]*font-family:\s*inherit/s);

    render(
      <MiniPlayerBar
        title="Cutting"
        subtitle="Ada Ferreira"
        coverUrl="/cover.jpg"
        fraction={0.4}
        isPlaying={false}
        onOpen={() => {}}
        onTogglePlay={() => {}}
        onStop={() => {}}
      />,
    );
    expect(screen.getByText("Cutting").closest("button")?.className).toMatch(/_open_/);
  });

  it("resets native button/input/select/textarea controls to the document font globally", () => {
    const css = readFileSync(join(process.cwd(), "src/styles/global.css"), "utf8");
    expect(css).toMatch(/button,\s*input,\s*select,\s*textarea\s*\{[^}]*font-family:\s*inherit/s);
  });
});
