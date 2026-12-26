// features/library/useLibraries.test.ts — the shared shelf-row derivation: Jellyfin views from one server connection
// collapse into a single row while every other shelf stays a row of its own.
import { describe, expect, it } from "vitest";
import { shelfGroups, shelfGroupForLibrary, connectionHubSections } from "../../src/features/library/useLibraries";
import type { LibraryInfo } from "../../src/features/library/api/libraries";

function jellyfinView(
  connectionId: string,
  viewId: string,
  name: string,
  kind: string,
  count: number,
  connectionName = "AIOStreams",
): LibraryInfo {
  return {
    id: `jellyfin-srv:${connectionId}:${viewId}`,
    name,
    kind,
    count,
    jellyfin_connection_id: connectionId,
    jellyfin_connection_name: connectionName,
  };
}

describe("shelfGroups", () => {
  it("collapses Jellyfin views sharing a connection into one row in server order", () => {
    const books: LibraryInfo = { id: "books", name: "Books", kind: "books", count: 4 };
    const movies = jellyfinView("conn-1", "view-movies", "Movies", "movies", 3);
    const music: LibraryInfo = { id: "music", name: "Music", kind: "music", count: 10 };
    const tv = jellyfinView("conn-1", "view-tv", "TV", "tv", 2);
    const den = jellyfinView("conn-2", "view-films", "Films", "movies", 5, "Den");
    const vault: LibraryInfo = { id: "notes", name: "Notes", kind: "vault", count: 1 };

    const groups = shelfGroups([books, movies, music, tv, den, vault]);

    expect(groups.map((group) => group.label)).toEqual(["Books", "AIOStreams", "Music", "Den"]);
    expect(groups[0]).toMatchObject({
      key: "books",
      libraryId: "books",
      label: "Books",
      kind: "books",
      libraries: [books],
      count: 4,
    });
    expect(groups[0]?.jellyfinConnectionId).toBeUndefined();

    const connection = groups[1];
    expect(connection).toBeDefined();
    expect(connection?.key).toBe("jellyfin-connection:conn-1");
    expect(connection?.libraryId).toBe(movies.id);
    expect(connection?.libraryId).not.toContain("connection:");
    expect(connection?.label).toBe("AIOStreams");
    expect(connection?.kind).toBe("movies");
    expect(connection?.libraries.map((library) => library.id)).toEqual([movies.id, tv.id]);
    expect(connection?.count).toBe(5);
    expect(connection?.jellyfinConnectionId).toBe("conn-1");

    expect(groups[2]).toMatchObject({ key: "music", libraryId: "music", count: 10 });
    expect(groups[2]?.jellyfinConnectionId).toBeUndefined();

    const secondConnection = groups[3];
    expect(secondConnection?.key).toBe("jellyfin-connection:conn-2");
    expect(secondConnection?.libraryId).toBe(den.id);
    expect(secondConnection?.label).toBe("Den");
    expect(secondConnection?.count).toBe(5);
  });

  it("falls back to the Jellyfin label when a connection name is blank or missing", () => {
    const unnamed: LibraryInfo = {
      id: "jellyfin-srv:conn-x:view-movies",
      name: "Movies",
      kind: "movies",
      count: 1,
      jellyfin_connection_id: "conn-x",
      jellyfin_connection_name: "   ",
    };
    const missing: LibraryInfo = {
      id: "jellyfin-srv:conn-y:view-tv",
      name: "TV",
      kind: "tv",
      count: 2,
      jellyfin_connection_id: "conn-y",
    };

    const groups = shelfGroups([unnamed, missing]);

    expect(groups.map((group) => group.label)).toEqual(["Jellyfin", "Jellyfin"]);
    expect(groups[0]?.key).toBe("jellyfin-connection:conn-x");
    expect(groups[1]?.key).toBe("jellyfin-connection:conn-y");
  });

  it("leaves plain libraries as one row each", () => {
    const libraries: LibraryInfo[] = [
      { id: "books", name: "Books", kind: "books", count: 4 },
      { id: "music", name: "Music", kind: "music", count: 10 },
    ];

    const groups = shelfGroups(libraries);

    expect(groups).toHaveLength(2);
    expect(groups[0]).toMatchObject({ key: "books", libraryId: "books", label: "Books", count: 4, libraries: [libraries[0]] });
    expect(groups[1]).toMatchObject({ key: "music", libraryId: "music", label: "Music", count: 10, libraries: [libraries[1]] });
    expect(groups.every((group) => group.jellyfinConnectionId === undefined)).toBe(true);
    expect(shelfGroups(undefined)).toEqual([]);
  });
});

describe("connectionHubSections", () => {
  it("groups a mixed connection into Favorites, Movies, Shows and Files in fixed order", () => {
    const popularMovies = jellyfinView("conn-1", "popular-movies", " Popular ", "movies", 3);
    const yearMovies = jellyfinView("conn-1", "year-movies", "Year", "movies", 1);
    const popularTv = jellyfinView("conn-1", "popular-tv", "Popular", "tv", 2);
    const yearTv = jellyfinView("conn-1", "year-tv", "Year", "tv", 4);
    const torbox = { ...jellyfinView("conn-1", "torbox", "TorBox", "tv", 5), jellyfin_inferred_kind: true };
    const favoriteMovies = { ...jellyfinView("conn-1", "favorite-movies", "Favorite movies", "movies", 9), jellyfin_favorite: true };
    const favoriteShows = { ...jellyfinView("conn-1", "favorite-shows", "Favorite shows", "tv", 8), jellyfin_favorite: true };

    const sections = connectionHubSections([
      popularMovies,
      favoriteMovies,
      yearMovies,
      popularTv,
      torbox,
      favoriteShows,
      yearTv,
    ]);

    expect(sections.map((section) => section.title)).toEqual(["Favorites", "Movies", "Shows", "Files"]);
    expect(sections[0]?.libraries.map((library) => library.id)).toEqual([favoriteMovies.id, favoriteShows.id]);
    expect(sections[1]?.libraries.map((library) => library.id)).toEqual([popularMovies.id, yearMovies.id]);
    expect(sections[2]?.libraries.map((library) => library.id)).toEqual([popularTv.id, yearTv.id]);
    expect(sections[3]?.libraries.map((library) => library.id)).toEqual([torbox.id]);
  });

  it("omits empty sections and never lists an inferred view as Movies or Shows", () => {
    const movies = jellyfinView("conn-1", "a-movies", "Collection", "movies", 1);
    const inferredMovies = { ...jellyfinView("conn-1", "b-movies", "Loose", "movies", 2), jellyfin_inferred_kind: true };
    const inferredTv = { ...jellyfinView("conn-1", "c-tv", "TorBox", "tv", 3), jellyfin_inferred_kind: true };
    const solo = jellyfinView("conn-1", "solo", "TorBox", "movies", 4);

    expect(connectionHubSections([movies, solo]).map((section) => section.title)).toEqual(["Movies"]);
    expect(connectionHubSections([movies, inferredMovies, inferredTv]).map((section) => section.title)).toEqual([
      "Movies",
      "Files",
    ]);
    expect(
      connectionHubSections([movies, inferredMovies, inferredTv]).find((section) => section.id === "files")?.libraries.map(
        (library) => library.id,
      ),
    ).toEqual([inferredMovies.id, inferredTv.id]);
    expect(connectionHubSections([])).toEqual([]);
  });
});

describe("shelfGroupForLibrary", () => {
  it("finds the connection row for any of its views and the own row for a plain shelf", () => {
    const books: LibraryInfo = { id: "books", name: "Books", kind: "books", count: 4 };
    const movies = jellyfinView("conn-1", "view-movies", "Movies", "movies", 3);
    const tv = jellyfinView("conn-1", "view-tv", "TV", "tv", 2);
    const groups = shelfGroups([books, movies, tv]);

    expect(shelfGroupForLibrary(groups, movies.id)?.key).toBe("jellyfin-connection:conn-1");
    expect(shelfGroupForLibrary(groups, tv.id)?.key).toBe("jellyfin-connection:conn-1");
    expect(shelfGroupForLibrary(groups, "books")?.key).toBe("books");
    expect(shelfGroupForLibrary(groups, "missing")).toBeUndefined();
    expect(shelfGroupForLibrary(groups, undefined)).toBeUndefined();
  });
});
