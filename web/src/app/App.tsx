// app/App.tsx — the one place QueryClient, router and theme providers are wired (plan §5.2).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { ShellVariantProvider } from "../shell/ShellVariant";
import { router } from "./router";
import "../styles/tokens.css";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: 1,
      staleTime: 30_000,
    },
  },
});

export function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <ShellVariantProvider>
        <RouterProvider router={router} />
      </ShellVariantProvider>
    </QueryClientProvider>
  );
}
