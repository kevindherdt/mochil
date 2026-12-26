// InlineLink — a text link for facts lines (book author/series) that looks like the sentence around it, keeps a
// visible keyboard focus ring and reaches the 44px touch target without inflating the line height.
import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import styles from "./InlineLink.module.css";

export interface InlineLinkProps {
  to: string;
  search?: Record<string, string | undefined> | undefined;
  children: ReactNode;
}

export function InlineLink({ to, search, children }: InlineLinkProps) {
  return (
    <Link
      to={to}
      search={search as never}
      className={styles.link}
    >
      {children}
    </Link>
  );
}
