import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { PageHeader } from "../../src/ui/PageHeader";

function PhoneSearch({ onChange }: { onChange?: (value: string) => void }) {
  const [value, setValue] = useState("");
  return (
    <PageHeader
      title="Books"
      phone
      search={{
        value,
        onChange: (next) => {
          setValue(next);
          onChange?.(next);
        },
        placeholder: "Search this shelf",
      }}
    />
  );
}

afterEach(cleanup);

describe("PageHeader", () => {
  it("keeps the title as an h1 while attaching a control to it", () => {
    render(
      <PageHeader
        title="Popular"
        label="Movies"
        phone
        titleTrailing={<button type="button" aria-label="Switch shelf">v</button>}
      />,
    );
    const heading = screen.getByRole("heading", { level: 1, name: "Popular Movies" });
    expect(heading.textContent).toBe("Popular Movies");
    expect(screen.getByRole("button", { name: "Switch shelf" })).toBeTruthy();
  });

  it("shows the search field directly on desktop", () => {
    render(
      <PageHeader
        title="Books"
        phone={false}
        search={{ value: "dune", onChange: () => {}, placeholder: "Search this shelf" }}
      />,
    );
    expect(screen.getByLabelText("Search this shelf")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Search this shelf" })).toBeNull();
  });

  it("opens a full-width field on a phone, keeps the typed text, and closes with Escape", () => {
    const onChange = vi.fn();
    render(<PhoneSearch onChange={onChange} />);

    expect(screen.queryByRole("searchbox", { name: "Search this shelf" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Search this shelf" }));
    const field = screen.getByRole("searchbox", { name: "Search this shelf" }) as HTMLInputElement;
    expect(field.value).toBe("");

    fireEvent.change(field, { target: { value: "dune" } });
    expect(field.value).toBe("dune");
    expect(onChange).toHaveBeenLastCalledWith("dune");

    fireEvent.keyDown(field, { key: "Escape" });
    expect(screen.queryByRole("searchbox", { name: "Search this shelf" })).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Search this shelf" }));
    expect((screen.getByRole("searchbox", { name: "Search this shelf" }) as HTMLInputElement).value).toBe("dune");

    fireEvent.click(screen.getByRole("button", { name: "Close search" }));
    expect(screen.queryByRole("searchbox", { name: "Search this shelf" })).toBeNull();
  });

  it("draws the display-face title and a 44px search field", () => {
    const titleCss = readFileSync(join(process.cwd(), "src/ui/PageTitle.module.css"), "utf8");
    const searchCss = readFileSync(join(process.cwd(), "src/ui/SearchField.module.css"), "utf8");
    expect(titleCss).toMatch(/\.title\s*\{[^}]*font-family:\s*var\(--font-display\)/s);
    expect(titleCss).toContain("var(--font-size-36)");
    expect(titleCss).toContain("var(--font-size-44)");
    expect(searchCss).toMatch(/\.wrap\s*\{[^}]*height:\s*var\(--chrome-touch-min\)/s);
  });
});
