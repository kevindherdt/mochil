// features/library/screens/BookDetailScreen.tsx — a book's detail page.
// `read_url` (`/api/books/{id}`'s own field) is a real, working, standalone reader page
// (`internal/web/static_http.go`'s `reader()` — confirmed live, serves `reader-readium.html` directly, not a raw
// file download), so the round Read / Continue reading action is genuine today, not a placeholder.
//
// 24 Dec 2026 redesign: the shared DetailHeader carries the backdrop (real backdrop, blurred poster fallback or
// theme gradient), cover, display title, one facts line (authors and series are navigation links, not chips),
// description with More when long, and one round primary action (book icon with the reading ring when in
// progress). No worded action buttons on the page.
import { useParams, useRouter } from "@tanstack/react-router";
import {
  Async,
  DetailHeader,
  DetailHeaderSkeleton,
  IconButton,
  InlineLink,
  Page,
} from "../../../ui";
import type { ReactElement, ReactNode } from "react";
import { useBookDetail } from "../useMediaDetail";
import { htmlToText } from "../html";

export function BookDetailScreen() {
  const { libraryId, bookId } = useParams({ strict: false }) as { libraryId?: string; bookId?: string };
  const router = useRouter();
  const query = useBookDetail(libraryId, bookId);

  return (
    <Page wide flush>
      <Async query={query} skeleton={<DetailHeaderSkeleton />}>
        {(book) => {
          const progress = book.reading_progress;
          const fraction = progress?.fraction ?? 0;
          const inProgress = fraction > 0.001 && progress?.finished !== true;
          const left = inProgress ? `${Math.max(0, Math.round((1 - fraction) * 100))}% left` : undefined;
          const meta = [
            book.format?.toUpperCase(),
            book.publisher,
            book.published?.slice(0, 4),
          ].filter((part): part is string => part !== undefined && part !== "");
          const authors =
            book.authors.length === 0 ? (
              <span>Unknown author</span>
            ) : (
              <>
                {book.authors.map((author, index) => (
                  <span key={author}>
                    {index > 0 ? ", " : ""}
                    <InlineLink
                      to="/library"
                      search={{ lib: libraryId, view: "authors", group: author, groupName: author }}
                    >
                      {author}
                    </InlineLink>
                  </span>
                ))}
              </>
            );
          const facts: ReactNode[] = [
            <span key="authors">{authors}</span>,
            book.series !== undefined ? (
              <span key="series">
                <InlineLink
                  to="/library"
                  search={{ lib: libraryId, view: "series", group: book.series, groupName: book.series }}
                >
                  {book.series}
                </InlineLink>
                {book.series_index !== undefined ? ` · Book ${book.series_index}` : ""}
              </span>
            ) : null,
            ...meta.map((part) => <span key={part}>{part}</span>),
            left !== undefined ? <span key="left">{left}</span> : null,
          ].filter((fact): fact is ReactElement => fact !== null);
          const returnTo = encodeURIComponent(window.location.pathname + window.location.search);
          const readHref = `${book.read_url}?return=${returnTo}`;
          const description = book.description === undefined ? undefined : htmlToText(book.description);
          return (
            <DetailHeader
              title={book.title}
              facts={facts}
              description={description}
              backdropUrl={book.backdrop_url}
              posterUrl={book.cover_url}
              posterAlt={book.title}
              onBack={() => router.history.back()}
              actions={
                <IconButton
                  icon="read"
                  variant="primary"
                  size="primary"
                  large
                  href={readHref}
                  label={inProgress ? "Continue reading" : "Read"}
                  progress={inProgress ? fraction : undefined}
                />
              }
            />
          );
        }}
      </Async>
    </Page>
  );
}
