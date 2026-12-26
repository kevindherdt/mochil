// Group — the quiet grouped-row container (24 Dec 2026 direction): an optional eyebrow label, then rows separated
// by one hairline instead of a box around each one. Screens and feature components compose this with Stack and
// Inline; nothing here paints a fill, border-radius or shadow, so every theme and e-ink keep their flat look.
import { Children, Fragment, type ReactNode } from "react";
import { Heading } from "./Text";
import { Stack } from "./Stack";
import styles from "./Group.module.css";

export function Divider() {
  return <div role="separator" className={styles.divider} />;
}

export function Group({ title, children }: { title?: ReactNode | undefined; children: ReactNode }) {
  const items = Children.toArray(children);
  return (
    <Stack gap={8}>
      {title !== undefined && (
        <Heading level={2} variant="eyebrow">
          {title}
        </Heading>
      )}
      <div className={styles.group}>
        {items.map((child, index) => (
          <Fragment key={index}>
            {index > 0 && <Divider />}
            {child}
          </Fragment>
        ))}
      </div>
    </Stack>
  );
}

/** One row inside a Group: vertical breathing room only, no surface of its own. */
export function Row({ children }: { children: ReactNode }) {
  return <div className={styles.row}>{children}</div>;
}
