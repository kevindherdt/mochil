import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ContinueWatchingCard } from "../../src/features/discover/ContinueWatchingCard";
import { formatTimeLeft } from "../../src/ui/formatTime";
import type { ContinueVideo } from "../../src/features/discover/api/progress";

afterEach(cleanup);

function episode(overrides: Partial<ContinueVideo> = {}): ContinueVideo {
  return {
    id: "ep1",
    libraryId: "tv",
    title: "Moment of the Heat",
    subtitle: "Baki Hanma · S2E5",
    coverUrl: "/art/ep1.jpg",
    backdropUrl: "/backdrop/ep1.jpg",
    fraction: 0.4,
    positionSeconds: 1500,
    durationSeconds: 9000,
    episodeCode: "S2E5",
    episodeTitle: "Moment of the Heat",
    ...overrides,
  };
}

describe("ContinueWatchingCard", () => {
  it("shows the title, episode code + title, compact time left and a progress bar from the fraction", () => {
    render(<ContinueWatchingCard item={episode()} onClick={() => {}} />);

    expect(screen.getByText("Moment of the Heat")).toBeTruthy();
    expect(screen.getByText("S2E5 · Moment of the Heat")).toBeTruthy();
    expect(screen.getByText("2 h 5 min left")).toBeTruthy();

    const bar = screen.getByRole("progressbar");
    expect(bar.getAttribute("aria-valuenow")).toBe("40");
    const fill = bar.querySelector("div");
    expect(fill?.style.width).toBe("40%");
  });

  it("prefers the backdrop and falls back to the poster artwork", () => {
    const { container, rerender } = render(<ContinueWatchingCard item={episode()} onClick={() => {}} />);
    expect(container.querySelector("img")?.getAttribute("src")).toBe("/backdrop/ep1.jpg");

    rerender(<ContinueWatchingCard item={episode({ backdropUrl: "", coverUrl: "/poster/ep1.jpg" })} onClick={() => {}} />);
    expect(container.querySelector("img")?.getAttribute("src")).toBe("/poster/ep1.jpg");
  });

  it("speaks in the shared minutes/hours format and omits an unknown duration", () => {
    expect(formatTimeLeft(1500, 9000)).toBe("2 h 5 min left");
    expect(formatTimeLeft(3590, 3600)).toBe("<1 min left");
    expect(formatTimeLeft(0, 2700)).toBe("45 min left");
    expect(formatTimeLeft(0, 0)).toBeUndefined();

    render(<ContinueWatchingCard item={episode({ durationSeconds: 0, positionSeconds: 0 })} onClick={() => {}} />);
    expect(screen.queryByText(/left$/)).toBeNull();
    expect(screen.queryByRole("progressbar")).toBeNull();
  });

  it("keeps the time left right-aligned on the second line for a film with no episode line", () => {
    render(
      <ContinueWatchingCard
        item={episode({
          title: "Dune",
          subtitle: "",
          episodeCode: "",
          episodeTitle: "",
          positionSeconds: 1500,
          durationSeconds: 9000,
        })}
        onClick={() => {}}
      />,
    );

    expect(screen.getByText("Dune")).toBeTruthy();
    const timeLeft = screen.getByText("2 h 5 min left");
    expect(timeLeft.parentElement?.style.justifyContent).toBe("flex-end");
  });

  it("is one accessible button that opens the item", () => {
    const onClick = vi.fn();
    render(<ContinueWatchingCard item={episode()} onClick={onClick} />);
    const button = screen.getByRole("button", { name: /Moment of the Heat/ });
    expect(button.tagName).toBe("BUTTON");
    fireEvent.click(button);
    expect(onClick).toHaveBeenCalledTimes(1);
  });

  it("lets the left second line truncate without shortening the time left", () => {
    const { container } = render(
      <ContinueWatchingCard
        item={episode({ episodeTitle: "An Extremely Long Episode Title With No Loops Or Breaks" })}
        onClick={() => {}}
      />,
    );
    const timeLeft = screen.getByText("2 h 5 min left");
    const detail = screen.getByText("S2E5 · An Extremely Long Episode Title With No Loops Or Breaks");
    expect(timeLeft.className).toMatch(/_time_/);
    expect(detail.className).toMatch(/_detail_/);
    const css = readFileSync(join(process.cwd(), "src/ui/WideCard.module.css"), "utf8");
    expect(css).toMatch(/\.detail\s*\{[^}]*min-width:\s*0[^}]*overflow:\s*hidden[^}]*text-overflow:\s*ellipsis[^}]*white-space:\s*nowrap/s);
    expect(css).toMatch(/\.time\s*\{[^}]*flex:\s*0\s+0\s+auto[^}]*white-space:\s*nowrap/s);
    expect(container.querySelector("button")).not.toBeNull();
  });
});
