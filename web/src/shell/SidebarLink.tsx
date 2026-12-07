// SidebarLink — a router link whose "you are here" comes from the sidebar, not from the router.
//
// TanStack's <Link> decides `active` by matching its own route and then writes aria-current="page", data-status and an
// `active` class after the caller's props are merged, so they cannot be overridden. On /library?lib=music that made
// both the Library place and the Music shelf "the current page" for a screen reader, while only Music was painted.
// `useLinkProps` keeps everything a router link does (href, client-side navigation, preloading) and lets the sidebar's
// single highlight (places.ts → sidebarHighlight) be the only answer.
import type { ReactNode } from "react";
import { useLinkProps } from "@tanstack/react-router";

export interface SidebarLinkProps {
  to: string;
  search?: Record<string, string> | undefined;
  active: boolean;
  /** CSS-module classes, which the project types as possibly undefined. */
  className: string | undefined;
  activeClassName: string | undefined;
  children: ReactNode;
}

export function SidebarLink({ to, search, active, className, activeClassName, children }: SidebarLinkProps) {
  // The route tree is typed, but the sidebar's destinations come from data (places.ts and the library list), so the
  // options are built loosely here; a bad `to` still fails loudly in the router. `className` and `aria-current` are
  // overridden below (a later prop wins even when it is undefined); `data-status` has no later prop, so it goes.
  const { "data-status": _routerStatus, ...linkProps } = useLinkProps({
    to,
    search,
  } as unknown as Parameters<typeof useLinkProps>[0]) as Record<string, unknown>;
  void _routerStatus;
  return (
    <a {...linkProps} className={[className, active ? activeClassName : undefined].filter(Boolean).join(" ")} aria-current={active ? "page" : undefined}>
      {children}
    </a>
  );
}
