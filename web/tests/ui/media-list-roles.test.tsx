import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { MediaList } from "../../src/ui/MediaList";

afterEach(cleanup);

// role="listitem" on the button replaced its button role, so a screen reader announced a list of static items that
// could not be activated. The row is a listitem that contains a button.
it("keeps each row a button inside a list item", () => {
  render(
    <MediaList
      items={
        [
          { id: "1", title: "One", coverUrl: "/c.jpg", onClick: () => {} },
        ] as never
      }
    />,
  );
  const item = screen.getByRole("listitem");
  expect(within(item).getByRole("button", { name: /One/ })).toBeTruthy();
});
