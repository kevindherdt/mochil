// app/App.tsx — the one place QueryClient, router and theme providers are wired (plan §5.2).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { ShellVariantProvider } from "../shell/ShellVariant";
import { useTheme } from "../lib/useTheme";
import { PlayerProvider } from "../features/player/PlayerContext";
import { router } from "./router";
import "../styles/tokens.css";
import "../styles/global.css";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: 1,
      staleTime: 30_000,
    },
  },
});

export function App() {
  // Applies [data-palette]/[data-theme] to <html> so every real screen is themed by default, not just
  // /__gallery (found missing while verifying the Dock in a real browser: the app rendered unthemed
  // black-on-white because nothing outside the gallery ever called this hook). A real theme picker (reading a
  // saved preference, writing it back) is Phase 2 settings work — this hook is the same one that screen will
  // use, so there's no second theme-switching code path to keep in sync.
  useTheme();

  return (
    <QueryClientProvider client={queryClient}>
      <PlayerProvider>
        <ShellVariantProvider>
          <RouterProvider router={router} />
        </ShellVariantProvider>
      </PlayerProvider>
    </QueryClientProvider>
  );
}
