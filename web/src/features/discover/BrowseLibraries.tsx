// BrowseLibraries — Discover's rail of shelves, one card per shelf group.
//
// One card per `shelfGroups` row (the same grouping the sidebar uses), so a Jellyfin connection with twenty views
// is one card labelled with its connection name, never twenty near-duplicates. Each card asks its shelf's own
// per-kind endpoint for a single item to use as the poster (limit=1) and falls back to its library glyph when the
// shelf is empty or the request fails; the card itself is one button that opens `/library?lib=…`.
import { useQueries } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { CoverImage, ErrorState, MediaCard, Rail, SectionHeading, Stack } from "../../ui";
import type { IconName } from "../../ui/icons";
import { fetchBooksPage } from "../library/api/books";
import { fetchAudioItems, fetchShows, fetchVideoItems } from "../library/api/media";
import { libraryIcon, cardFamily, shelfSource, videoShelfTypeLabel } from "../library/kinds";
import { shelfGroups, useLibraries, type ShelfGroup } from "../library/useLibraries";

/** One limit=1 request to the endpoint that actually holds this shelf's items. */
async function fetchShelfPoster(group: ShelfGroup): Promise<string> {
  switch (shelfSource(group.kind)) {
    case "videos": {
      const page = await fetchVideoItems(group.libraryId, { limit: 1 });
      return page.items[0]?.coverUrl ?? "";
    }
    case "shows": {
      const page = await fetchShows(group.libraryId, { limit: 1 });
      return page.items[0]?.coverUrl ?? "";
    }
    case "audio": {
      const page = await fetchAudioItems(group.libraryId, { limit: 1 });
      return page.items[0]?.coverUrl ?? "";
    }
    default: {
      const page = await fetchBooksPage(group.libraryId, {}, undefined, 1);
      return page.items[0]?.cover_url ?? "";
    }
  }
}

function cardIcon(group: ShelfGroup): IconName {
  return group.jellyfinConnectionId !== undefined ? "video" : libraryIcon(group.kind, group.libraryId);
}

export function BrowseLibraries() {
  const libraries = useLibraries();
  const navigate = useNavigate();
  const groups = shelfGroups(libraries.data);
  const posters = useQueries({
    queries: groups.map((group) => ({
      queryKey: ["discover", "library-poster", group.libraryId, group.kind],
      queryFn: () => fetchShelfPoster(group),
      enabled: group.count > 0,
      staleTime: 60_000,
    })),
  });

  if (groups.length === 0) {
    // A failed library list is a failed row, not an empty one: keep the other Discover rows and offer Retry.
    if (!libraries.isError) return null;
    return (
      <Stack gap={12}>
        <SectionHeading>Browse libraries</SectionHeading>
        <ErrorState onRetry={libraries.refetch} />
      </Stack>
    );
  }

  return (
    <Stack gap={12}>
      <SectionHeading>Browse libraries</SectionHeading>
      <Rail label="Browse libraries">
        {groups.map((group, index) => {
          // A collapsed connection card carries no single kind (its views may pair Movies with TV), so a
          // per-view type word would misrepresent the summed count.
          const typeLabel =
            group.jellyfinConnectionId === undefined ? videoShelfTypeLabel(group.label, group.kind) : undefined;
          const posterUrl = posters[index]?.data ?? "";
          const fallbackIcon = cardIcon(group);
          const countLabel = group.count === 1 ? "1 item" : `${group.count.toLocaleString()} items`;
          // A connection card opens its hub (`?conn=`), matching the sidebar; a plain shelf opens itself.
          const destination =
            group.jellyfinConnectionId !== undefined
              ? { to: "/library" as const, search: { conn: group.jellyfinConnectionId } }
              : { to: "/library" as const, search: { lib: group.libraryId } };
          const subtitle = typeLabel !== undefined ? `${typeLabel}, ${countLabel}` : countLabel;
          return (
            <MediaCard
              key={group.key}
              title={group.label}
              subtitle={subtitle}
              onClick={() => void navigate(destination)}
              artwork={
                <CoverImage
                  src={posterUrl}
                  alt=""
                  ratio="2x3"
                  radius="12"
                  // Podcast and music artwork is square; show the whole cover instead of cropping it into the
                  // portrait frame (the frame keeps its size so the row stays even). Video, book and manga
                  // libraries keep filling the frame.
                  whole={cardFamily(group.kind) === "music"}
                  fallbackTitle={group.label}
                  kindIcon={posterUrl === "" ? fallbackIcon : undefined}
                />
              }
            />
          );
        })}
      </Rail>
    </Stack>
  );
}
