// DataTable — a plain table for screens that are lists of facts (import, review, activity), so those screens stay free
// of layout of their own (lint law L2). Cells are data, not markup: a screen says what a cell says and how it should
// read, and this decides the type, the borders and the spacing.
import type { ReactNode } from "react";
import styles from "./DataTable.module.css";

export interface DataTableColumn {
  key: string;
  label: string;
  /** Numbers align right and get tabular figures, like every table that made it into a design review. */
  align?: "start" | "end";
}

export interface DataTableCell {
  text: ReactNode;
  /** `muted` for paths and asides, `warn` for a note that something needs a look, `pill` for a status word. */
  tone?: "default" | "muted" | "warn" | "pill";
  /** A status pill's own state, so "already in the library" can wear the accent and "new" cannot. */
  status?: string;
  title?: string;
}

export interface DataTableRow {
  key: string;
  cells: DataTableCell[];
}

export function DataTable({
  columns,
  rows,
  caption,
}: {
  columns: DataTableColumn[];
  rows: DataTableRow[];
  caption?: string;
}) {
  return (
    <table className={styles.table}>
      {caption ? <caption className={styles.caption}>{caption}</caption> : null}
      <thead>
        <tr>
          {columns.map((column) => (
            <th key={column.key} scope="col" data-align={column.align ?? "start"}>
              {column.label}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((row) => (
          <tr key={row.key}>
            {row.cells.map((cell, index) => (
              <td
                key={columns[index]?.key ?? index}
                data-align={columns[index]?.align ?? "start"}
                data-tone={cell.tone ?? "default"}
                title={cell.title}
              >
                {cell.tone === "pill" ? (
                  <span className={styles.pill} data-status={cell.status ?? ""}>
                    {cell.text}
                  </span>
                ) : (
                  cell.text
                )}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}
