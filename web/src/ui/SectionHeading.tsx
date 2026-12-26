// SectionHeading — the h2 above a Discover row. When `to` is given, the heading text itself is the link to the
// full list and carries a trailing chevron (Kevin, 24 Dec 2026: "the Recently added heading itself links to the
// full list, with a chevron"). The link keeps a visible focus ring and a 44px touch target without making the
// heading row taller (the same pseudo-element technique InlineLink uses).
import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { Heading } from "./Text";
import { Icon } from "./icons";
import styles from "./SectionHeading.module.css";

export interface SectionHeadingProps {
  children: ReactNode;
  /** Route the heading links to; omitted for a plain row heading. */
  to?: string | undefined;
  search?: Record<string, string | undefined> | undefined;
}

export function SectionHeading({ children, to, search }: SectionHeadingProps) {
  return (
    <Heading level={2}>
      {to === undefined ? (
        children
      ) : (
        <Link to={to} search={search as never} className={styles.link} data-section-heading-link>
          {children}
          <Icon name="disclosure" size="inline" className={styles.chevron} />
        </Link>
      )}
    </Heading>
  );
}
