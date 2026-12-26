// features/library/ConnectionHub.tsx — the screen for one Jellyfin connection: the connection's name as the page
// title, then Favorites as artwork cards, followed by Movies, Shows and Files as clear destination groups.
// Favorites are the two virtual libraries the server marks `jellyfin_favorite`; they come first and are drawn
// with the shared artwork card (the same boxless shell every media card uses), never as boxed rows. Every other
// catalog is a shared CatalogRow under its own section label, so the hub reads as groups rather than a chip wall.
// Choosing a row pushes the catalog (`?lib=<view>`) so Back returns to the hub, and the catalog's back bar returns
// to the hub. Tokens only through ui/ primitives (L2/L3).
import { useNavigate } from "@tanstack/react-router";
import { CatalogRow, CoverImage, EmptyState, Heading, MediaCard, MediaGrid, Menu, Page, PageHeader, Stack } from "../../ui";
import { ScreenHeader } from "../../shell/ScreenHeader";
import { useShellVariant } from "../../shell/ShellVariant";
import { libraryIcon } from "./kinds";
import { connectionHubSections, type ShelfGroup } from "./useLibraries";

export interface ConnectionHubProps {
  /** The Jellyfin connection row (name, views in server order). */
  group: ShelfGroup;
  /** Every shelf group the phone picker can switch to, in sidebar order. */
  groups: ShelfGroup[];
}

export function ConnectionHub({ group, groups }: ConnectionHubProps) {
  const navigate = useNavigate();
  const variant = useShellVariant();
  const sections = connectionHubSections(group.libraries);

  function openCatalog(libraryId: string): void {
    // No `replace`: opening a catalog is a deeper page, so the browser's Back returns to the hub.
    void navigate({ to: "/library", search: { lib: libraryId } });
  }

  function selectShelf(id: string): void {
    const target = groups.find((candidate) => candidate.libraryId === id);
    if (target === undefined) return;
    if (target.jellyfinConnectionId !== undefined) {
      void navigate({ to: "/library", search: { conn: target.jellyfinConnectionId } });
    } else {
      void navigate({ to: "/library", search: { lib: target.libraryId } });
    }
  }

  return (
    <>
      <ScreenHeader>
        <PageHeader
          title={group.label}
          truncate
          phone={variant === "phone"}
          titleTrailing={
            variant === "phone" && groups.length > 0 ? (
              <Menu
                label="Switch shelf"
                icon="expanded"
                variant="filled"
                items={groups.map((candidate) => ({ id: candidate.libraryId, label: candidate.label, section: "Shelves" }))}
                activeIds={[group.libraryId]}
                onSelect={selectShelf}
              />
            ) : undefined
          }
        />
      </ScreenHeader>
      <Page wide>
        <Stack gap={24}>
          {sections.length === 0 ? (
            <EmptyState message="No catalogs on this connection yet." />
          ) : (
            sections.map((section) => (
              <Stack key={section.id} gap={8}>
                <Heading level={2} variant="eyebrow">
                  {section.title}
                </Heading>
                {section.id === "favorites" ? (
                  <MediaGrid>
                    {section.libraries.map((library) => (
                      <MediaCard
                        key={library.id}
                        title={library.name}
                        // The count is the card's second line, hidden from the accessible name so the card is
                        // announced as its own title ("Favorite movies") rather than title + a bare number.
                        subtitle={<span aria-hidden="true">{library.count.toLocaleString()}</span>}
                        artwork={
                          <CoverImage
                            src=""
                            alt=""
                            ratio="2x3"
                            radius="12"
                            fallbackTitle={library.name}
                            kindIcon={libraryIcon(library.kind, library.id)}
                          />
                        }
                        onClick={() => openCatalog(library.id)}
                      />
                    ))}
                  </MediaGrid>
                ) : (
                  <Stack gap={4}>
                    {section.libraries.map((library) => (
                      <CatalogRow
                        key={library.id}
                        label={library.name}
                        count={library.count}
                        onClick={() => openCatalog(library.id)}
                      />
                    ))}
                  </Stack>
                )}
              </Stack>
            ))
          )}
        </Stack>
      </Page>
    </>
  );
}
