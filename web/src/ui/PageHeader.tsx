// PageHeader — the shared page title row: a large display title with its title-attached control on the left and
// the page's search and actions on the right. On phones the search collapses to an icon that opens a full-width
// field (and closes with Escape without clearing the typed text); on desktop the field is visible.
import { useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { IconButton } from "./IconButton";
import { PageTitle } from "./PageTitle";
import { SearchField } from "./SearchField";
import styles from "./PageHeader.module.css";

export interface PageHeaderSearch {
  value: string;
  onChange: (value: string) => void;
  placeholder?: string | undefined;
}

export interface PageHeaderProps {
  title: ReactNode;
  label?: string | undefined;
  truncate?: boolean;
  /** A control attached to the title (the phone shelf-switcher chevron). */
  titleTrailing?: ReactNode;
  /** Right-hand actions, e.g. the one sort/view menu. */
  actions?: ReactNode;
  /** The shelf search; omitted on views whose endpoint has no query parameter. */
  search?: PageHeaderSearch | undefined;
  /** Phone shell: search is an icon that opens a full-width field. Desktop: the field is visible. */
  phone?: boolean;
}

export function PageHeader({ title, label, truncate = false, titleTrailing, actions, search, phone = false }: PageHeaderProps) {
  const [searchOpen, setSearchOpen] = useState(false);
  const wasOpen = useRef(false);
  const searchButtonRef = useRef<HTMLElement>(null);
  const placeholder = search?.placeholder ?? "Search";

  // After Escape or the close button, put focus back on the icon that opened the field.
  useEffect(() => {
    if (wasOpen.current && !searchOpen) searchButtonRef.current?.focus();
    wasOpen.current = searchOpen;
  }, [searchOpen]);

  const closeSearch = () => setSearchOpen(false);

  return (
    <div className={styles.header}>
      <div className={styles.titleRow}>
        <PageTitle label={label} truncate={truncate} trailing={titleTrailing}>
          {title}
        </PageTitle>
        <div className={styles.tools}>
          {search !== undefined && !phone && (
            <div className={styles.searchBox}>
              <SearchField value={search.value} onChange={search.onChange} placeholder={placeholder} />
            </div>
          )}
          {search !== undefined && phone && !searchOpen && (
            <IconButton
              ref={searchButtonRef}
              icon="search"
              label={placeholder}
              variant="filled"
              onClick={() => setSearchOpen(true)}
            />
          )}
          {actions}
        </div>
      </div>
      {search !== undefined && phone && searchOpen && (
        <div className={styles.searchRow}>
          <div className={styles.searchGrow}>
            <SearchField
              value={search.value}
              onChange={search.onChange}
              placeholder={placeholder}
              autoFocus
              onEscape={closeSearch}
            />
          </div>
          <IconButton icon="close" label="Close search" variant="filled" onClick={closeSearch} />
        </div>
      )}
    </div>
  );
}
