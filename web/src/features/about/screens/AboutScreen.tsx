// features/about/screens/AboutScreen.tsx — Settings → About (plan: proves auth, theme, shell and data end to
// end). No layout rules here (law L2 — no CSS module import in a screen); composes ui/ primitives only.
import { Async, Page, PageTitle, Stack, Text } from "../../../ui";
import { Group, Row } from "../../../ui";
import { useVersion } from "../useVersion";
import { useSession } from "../../auth/useSession";

export function AboutScreen() {
  const version = useVersion();
  const session = useSession();

  return (
    <Page>
      <Stack gap={24}>
        <PageTitle>About</PageTitle>

        <Group title="Build">
          <Row>
            <Async query={version} skeleton={<Text muted>Checking build…</Text>}>
              {(info) => (
                <Stack gap={8}>
                  <Text as="span">
                    {info.product} {info.version}
                    {info.commit ? ` (${info.commit})` : ""}
                  </Text>
                  <Text size="12" muted>
                    Started {info.started} · up {info.uptime}
                    {info.go ? ` · ${info.go}` : ""}
                  </Text>
                </Stack>
              )}
            </Async>
          </Row>
        </Group>

        <Group title="Account">
          <Row>
            <Async query={session} skeleton={<Text muted>Checking session…</Text>}>
              {(account) => (
                <Text as="span">
                  Signed in as <strong>{account.username}</strong> ({account.role})
                </Text>
              )}
            </Async>
          </Row>
        </Group>
      </Stack>
    </Page>
  );
}
