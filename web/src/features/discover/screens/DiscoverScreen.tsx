// features/discover/screens/DiscoverScreen.tsx — plan B3. Two rails, both from endpoints that already exist:
// "Continue reading" (/api/reading, the account's own in-progress books) and "Recently added"
// (/api/books?sort=recent). The point of the screen is that a reader who is mid-book never has to find where they
// were: it opens with what they are reading, not with the catalogue.
//
// A rail is skipped rather than shown empty when it has nothing in it, and a screen with neither rail gets one
// honest empty state with the action that resolves it — the plan's rule for empty/error states.
import { useNavigate } from "@tanstack/react-router";
import { Heading, Stack, Rail, BookCard, Async, EmptyState, Page } from "../../../ui";
import { useContinueReading, useRecentlyAdded } from "../useDiscover";
import { kindMeta } from "../../library/kinds";
import { displayTitle, displaySeriesIndex } from "../../library/titles";

export function DiscoverScreen() {
  const navigate = useNavigate();
  const continuing = useContinueReading();
  const recent = useRecentlyAdded();

  const nothingToContinue = continuing.data !== undefined && continuing.data.length === 0;
  const nothingRecent = recent.data !== undefined && recent.data.length === 0;
  const bothEmpty = nothingToContinue && nothingRecent;

  return (
    <Page wide>
      <Stack gap={24}>
        {bothEmpty ? (
          <EmptyState
            message="Nothing here yet — add some books to a library and they will show up."
            action={{ label: "Open the library", onClick: () => void navigate({ to: "/library" }) }}
          />
        ) : (
          <>
            <Stack gap={12}>
              <Heading size="16">Continue reading</Heading>
              <Async
                query={continuing}
                empty={(items) => items.length === 0}
                // No action here: "nothing in progress" isn't a failure, it's a reader who hasn't started anything.
                emptyMessage="Nothing in progress right now."
                skeleton={<Rail label="Continue reading"><div /></Rail>}
              >
                {(items) => (
                  <Rail label="Continue reading">
                    {items.map((item) => (
                      <BookCard
                        key={`${item.library_id}/${item.id}`}
                        title={displayTitle(item)}
                        author={item.authors.join(", ") || "Unknown author"}
                        coverUrl={item.cover_url}
                        kindIcon={kindMeta(item.library_kind).icon}
                        seriesIndex={displaySeriesIndex(item) || undefined}
                        progress={item.fraction}
                        onClick={() => void navigate({ to: "/library/book/$libraryId/$bookId", params: { libraryId: item.library_id, bookId: item.id } })}
                      />
                    ))}
                  </Rail>
                )}
              </Async>
            </Stack>

            <Stack gap={12}>
              <Heading size="16">Recently added</Heading>
              <Async
                query={recent}
                empty={(items) => items.length === 0}
                emptyMessage="No books have been added yet."
                skeleton={<Rail label="Recently added"><div /></Rail>}
              >
                {(items) => (
                  <Rail label="Recently added">
                    {items.map((book) => (
                      <BookCard
                        key={book.id}
                        title={displayTitle(book)}
                        author={book.authors.join(", ") || "Unknown author"}
                        coverUrl={book.cover_url}
                        kindIcon={kindMeta(book.library_kind).icon}
                        seriesIndex={displaySeriesIndex(book) || undefined}
                        progress={book.reading_progress?.finished ? undefined : book.reading_progress?.fraction}
                        finished={book.reading_progress?.finished}
                        onClick={() => void navigate({ to: "/library/book/$libraryId/$bookId", params: { libraryId: book.library_id, bookId: book.id } })}
                      />
                    ))}
                  </Rail>
                )}
              </Async>
            </Stack>
          </>
        )}
      </Stack>
    </Page>
  );
}
