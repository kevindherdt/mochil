// features/library/screens/BookDetailScreen.tsx — fixes the real gap this slice was for: a book card opened
// nothing. `read_url` (`/api/books/{id}`'s own field) is a real, working, standalone reader page
// (`internal/web/static_http.go`'s `reader()` — confirmed live, serves `reader-readium.html` directly, not a raw
// file download), so "Read" is a genuine action today, not a placeholder.
import { useParams, useRouter } from "@tanstack/react-router";
import { ArrowLeft, BookOpen } from "lucide-react";
import {
  Async,
  Button,
  CoverImage,
  Heading,
  IconButton,
  Inline,
  Page,
  Stack,
  Text,
} from "../../../ui";
import { useBookDetail } from "../useMediaDetail";
import { htmlToText } from "../html";

export function BookDetailScreen() {
  const { libraryId, bookId } = useParams({ strict: false }) as { libraryId?: string; bookId?: string };
  const router = useRouter();
  const query = useBookDetail(libraryId, bookId);

  return (
    <Page>
      <Stack gap={16}>
        <IconButton
          icon={ArrowLeft}
          label="Back"
          onClick={() => router.history.back()}
        />
        <Async query={query}>
          {(book) => (
            <Stack gap={16}>
              <Inline gap={16} align="start">
                <div style={{ width: 120, flexShrink: 0 }}>
                  <CoverImage
                    src={book.cover_url}
                    alt={book.title}
                    kindIcon={BookOpen}
                    radius="8"
                  />
                </div>
                <Stack gap={4}>
                  <Heading size="22">{book.title}</Heading>
                  <Text muted>
                    {book.authors.join(", ") || "Unknown author"}
                  </Text>
                  {book.series !== undefined && (
                    <Text size="13" muted>
                      {book.series}
                      {book.series_index !== undefined
                        ? ` · Book ${book.series_index}`
                        : ""}
                    </Text>
                  )}
                  <Text size="13" muted>
                    {[
                      book.format?.toUpperCase(),
                      book.publisher,
                      book.published?.slice(0, 4),
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </Text>
                </Stack>
              </Inline>
              <a
                href={`${book.read_url}?return=${encodeURIComponent(window.location.pathname + window.location.search)}`}
                target="_blank"
                rel="noreferrer"
              >
                <Button variant="primary">Read</Button>
              </a>
              {book.description !== undefined && (
                <Text size="14">{htmlToText(book.description)}</Text>
              )}
            </Stack>
          )}
        </Async>
      </Stack>
    </Page>
  );
}
