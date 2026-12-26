// features/settings/screens/DiagnosticsScreen.tsx — Settings → Diagnostics, the administrator's read-only view.
//
// The server keeps this snapshot itself (internal/web/diagnostics.go): counts, memory, goroutines, the slowest recent
// requests, the recent failures, and any background task that has been failing (internal/safely records those per
// task with a restart count). Nothing here changes anything — the endpoint is GET-only — so the panel's job is to
// present it honestly: a failing background task and a slow request are different problems and are shown separately
// rather than averaged into a single "health" number nothing can act on.
import { Async, EmptyState, IconButton, Inline, Page, PageTitle, Stack, Text } from "../../../ui";
import { Group, Row } from "../../../ui";
import { useSession } from "../../auth/useSession";
import { useDiagnostics } from "../usePlayback";
import { formatUptime, type DiagnosticsRecord } from "../api/diagnostics";

export function DiagnosticsScreen() {
  const session = useSession();
  return (
    <Page>
      <Stack gap={24}>
        <PageTitle>Diagnostics</PageTitle>
        <Async query={session}>{(me) => <DiagnosticsBody isAdministrator={me.role === "administrator"} />}</Async>
      </Stack>
    </Page>
  );
}

function DiagnosticsBody({ isAdministrator }: { isAdministrator: boolean }) {
  const diagnostics = useDiagnostics(isAdministrator);

  if (!isAdministrator) {
    return <EmptyState message="Only an administrator can see this server's diagnostics." />;
  }

  return (
    <Stack gap={24}>
      <Inline gap={8}>
        <IconButton icon="refresh" variant="filled" label="Refresh" tooltip="Refresh" onClick={diagnostics.refetch} />
        <Text size="11" muted>Counts are since the server started; nothing here is cached.</Text>
      </Inline>

      <Async query={diagnostics}>
        {(data) => (
          <Stack gap={24}>
            <Group title="Server">
              <Row><Fact label="Up" value={formatUptime(data.uptime_seconds)} /></Row>
              <Row><Fact label="Requests" value={data.requests.toLocaleString()} /></Row>
              <Row><Fact label="Failed requests" value={data.failures.toLocaleString()} /></Row>
              <Row><Fact label="Libraries" value={String(data.libraries)} /></Row>
              <Row><Fact label="Memory" value={`${data.heap_mb.toFixed(0)} MB heap · ${data.system_mb.toFixed(0)} MB reserved`} /></Row>
              <Row><Fact label="Goroutines" value={`${data.goroutines} · ${data.gc_cycles} GC cycles`} /></Row>
            </Group>

            <Group title="Background tasks">
              <Row>
                {data.background.length === 0 ? (
                  <Text size="13" muted>Nothing has failed in the background.</Text>
                ) : (
                  <Stack gap={12}>
                    {data.background.map((failure) => (
                      <Stack key={failure.what} gap={4}>
                        <Text size="13">{failure.what}</Text>
                        <Text size="11" muted>
                          {failure.count} failure{failure.count === 1 ? "" : "s"}
                          {failure.restarts > 0 ? ` · restarted ${failure.restarts}×` : ""} · {new Date(failure.at).toLocaleString()}
                        </Text>
                        <Text size="11" tone="error">{failure.message}</Text>
                      </Stack>
                    ))}
                  </Stack>
                )}
              </Row>
            </Group>

            <SlowestSection title="Slowest recent requests" records={data.slow} empty="No request took longer than 0.7 s." />
            <SlowestSection title="Recent failures" records={data.errors} empty="No request failed." />
          </Stack>
        )}
      </Async>
    </Stack>
  );
}

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <Inline gap={8} align="center">
      <div style={{ flex: 1, minWidth: 0 }}>
        <Text size="13" muted>{label}</Text>
      </div>
      <Text size="13">{value}</Text>
    </Inline>
  );
}

function SlowestSection({ title, records, empty }: { title: string; records: DiagnosticsRecord[]; empty: string }) {
  return (
    <Group title={title}>
      <Row>
        {records.length === 0 ? (
          <Text size="13" muted>{empty}</Text>
        ) : (
          <Stack gap={8}>
            {records.map((record) => (
              <Inline key={`${record.at}-${record.path}`} gap={8} align="center">
                <div style={{ flex: 1, minWidth: 0 }}>
                  <Text size="12" as="span">
                    {record.path}
                    <Text as="span" size="11" muted>{` · ${record.method} ${record.status}`}</Text>
                  </Text>
                </div>
                <Text size="11" muted>{record.duration_ms} ms</Text>
              </Inline>
            ))}
          </Stack>
        )}
      </Row>
    </Group>
  );
}
