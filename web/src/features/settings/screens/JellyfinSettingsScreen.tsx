// features/settings/screens/JellyfinSettingsScreen.tsx — Settings → Sources → Jellyfin.
//
// Each Mochil account owns its own Jellyfin connections; there is no administrator gate. The server stores the
// Jellyfin access token and only returns summaries, so this screen never sees or displays a token. Quick Connect
// pairs with a code approved in an already-signed-in Jellyfin session (recommended); a server with Quick Connect
// disabled says so and falls back to the password fields. Movie and TV libraries from connected servers appear in
// the library rail through GET /api/libraries; unsupported Jellyfin libraries are counted on the connection row.
import { useEffect, useState } from "react";
import {
  Async,
  Button,
  FilterChips,
  IconButton,
  Inline,
  Page,
  PageTitle,
  Stack,
  Text,
  TextField,
} from "../../../ui";
import { Group, Row } from "../../../ui";
import {
  useJellyfinConnections,
  useJellyfinMutations,
  useJellyfinQuickConnect,
  type JellyfinMutations,
} from "../useJellyfin";
import { useModules } from "../useModules";
import { messageFromError } from "../api/accounts";
import {
  isQuickConnectDisabledError,
  type JellyfinConnection,
  type JellyfinConnectionStatus,
} from "../api/jellyfin";

const ADD_SERVER_TABS = [
  { id: "quick-connect", label: "Quick Connect (recommended)" },
  { id: "password", label: "Password" },
];

type AddServerTab = "quick-connect" | "password";

type FormTarget = { mode: "add" } | { mode: "reauth"; connection: JellyfinConnection };

function statusLabel(connectionStatus: JellyfinConnectionStatus): string {
  switch (connectionStatus) {
    case "connected":
      return "Connected";
    case "reauth":
      return "Sign-in needed";
    case "unreachable":
      return "Unreachable";
  }
}

function statusExplanation(connectionStatus: JellyfinConnectionStatus): string {
  switch (connectionStatus) {
    case "connected":
      return "";
    case "reauth":
      return "Your Jellyfin sign-in expired. Sign in again to keep using this server; its libraries stay in place.";
    case "unreachable":
      return "Could not reach this Jellyfin server. Check that it is running and that the address is right, then refresh the libraries.";
  }
}

function formatCountdown(expiresAt: string, nowMs: number): string {
  const expiresMs = Date.parse(expiresAt);
  if (!Number.isFinite(expiresMs)) return "0:00";
  const remaining = Math.max(0, Math.ceil((expiresMs - nowMs) / 1000));
  const minutes = Math.floor(remaining / 60);
  const seconds = remaining % 60;
  return `${minutes}:${seconds.toString().padStart(2, "0")}`;
}

export function JellyfinSettingsScreen() {
  const connections = useJellyfinConnections();
  const mutations = useJellyfinMutations();
  const modules = useModules();
  const [form, setForm] = useState<FormTarget | null>(null);
  const videoModule = modules.data?.find((module) => module.id === "video");
  const hasConnections = (connections.data?.length ?? 0) > 0;
  // Only explain hidden libraries when a connection exists: a books-only install with no Jellyfin server has
  // video off simply because nothing needs it yet, and adding the first connection turns it on automatically.
  const videoOff = hasConnections && videoModule !== undefined && !videoModule.enabled;

  function closeForm() {
    setForm(null);
    mutations.reset();
  }

  function openAddForm() {
    mutations.reset();
    setForm({ mode: "add" });
  }

  function openReauthForm(connection: JellyfinConnection) {
    mutations.reset();
    setForm({ mode: "reauth", connection });
  }

  return (
    <Page>
      <Stack gap={24}>
        <Stack gap={8}>
          <PageTitle>Jellyfin</PageTitle>
          <Text size="13" muted>
            Connect Mochil to a Jellyfin server you own. Quick Connect uses a code you approve in a Jellyfin session
            that is already signed in. Otherwise your Jellyfin username and password are sent once to that server to
            sign in and are never stored here.
          </Text>
        </Stack>

        {videoOff && (
          <Group title="Video is switched off">
            <Row>
              <Stack gap={8}>
                <Text size="13" tone="warning">
                  Jellyfin libraries stay hidden and cannot be opened until the Video module is on. Turn it on in
                  the <a href="/settings/modules">Modules</a> page.
                </Text>
              </Stack>
            </Row>
          </Group>
        )}

        {mutations.error !== null && mutations.error !== undefined && (
          <Text size="13" tone="error">
            {messageFromError(mutations.error)}
          </Text>
        )}

        {form !== null ? (
          <AddServerForm
            key={form.mode === "reauth" ? `${form.mode}-${form.connection.id}` : form.mode}
            reauth={form.mode === "reauth" ? form.connection : null}
            mutations={mutations}
            onClose={closeForm}
          />
        ) : (
          <Inline gap={8}>
            <IconButton
              icon="add"
              variant="filled"
              label="Add server"
              tooltip="Add server"
              onClick={openAddForm}
            />
          </Inline>
        )}

        <Async
          query={connections}
          empty={(items) => items.length === 0}
          emptyMessage="No Jellyfin servers are connected yet."
        >
          {(items) => (
            <Group>
              {items.map((connection) => (
                <ConnectionRow
                  key={connection.id}
                  connection={connection}
                  mutations={mutations}
                  onSignInAgain={openReauthForm}
                />
              ))}
            </Group>
          )}
        </Async>
      </Stack>
    </Page>
  );
}

function AddServerForm({
  reauth,
  mutations,
  onClose,
}: {
  reauth: JellyfinConnection | null;
  mutations: JellyfinMutations;
  onClose: () => void;
}) {
  const quickConnect = useJellyfinQuickConnect(onClose);
  const [tab, setTab] = useState<AddServerTab>("quick-connect");
  const [serverUrl, setServerUrl] = useState(reauth?.server_url ?? "");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [now, setNow] = useState(() => Date.now());

  const targetUrl = reauth !== null ? reauth.server_url : serverUrl.trim();
  const session = quickConnect.session;
  const waiting = session?.status === "pending";
  const disabledForServer = isQuickConnectDisabledError(quickConnect.startError);
  // A server that answered 401/403 for Quick Connect falls back to the password
  // tab with the server's sentence still above the tabs; clicking Quick Connect
  // clears that sentence and lets the user try again.
  const shownTab: AddServerTab = disabledForServer && tab === "quick-connect" ? "password" : tab;

  useEffect(() => {
    if (!waiting) return undefined;
    const interval = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(interval);
  }, [waiting]);

  function selectTab(next: string) {
    if (next !== "quick-connect" && next !== "password") return;
    if (next !== shownTab) {
      quickConnect.reset();
      mutations.reset();
    }
    setTab(next);
  }

  function startQuickConnect() {
    if (targetUrl === "") return;
    setNow(Date.now());
    if (reauth !== null) {
      quickConnect.start(reauth.server_url, reauth.id);
    } else {
      quickConnect.start(serverUrl.trim());
    }
  }

  const quickConnectTerminal = session !== null && !waiting;

  return (
    <Group title={reauth !== null ? "Sign in again" : "Add a Jellyfin server"}>
      <Row>
        <Stack gap={12}>
          {reauth !== null ? (
            <Text size="13" muted>
              Sign in again for {reauth.name} ({reauth.server_url})
            </Text>
          ) : (
            <TextField
              label="Server URL"
              value={serverUrl}
              placeholder="http://jellyfin.local:8096"
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              onChange={(event) => setServerUrl(event.target.value)}
            />
          )}

          {quickConnect.startError !== null && quickConnect.startError !== undefined && (
            <Text size="13" tone="error">
              {messageFromError(quickConnect.startError)}
            </Text>
          )}

          <FilterChips label="Sign-in method" items={ADD_SERVER_TABS} activeId={shownTab} onSelect={selectTab} />

          {shownTab === "quick-connect" ? (
            <Stack gap={12}>
              <Text size="13" muted>
                Start Quick Connect, then open Jellyfin on another screen where you are already signed in, enter the
                code, and approve this Mochil server. No password is sent for this way of signing in.
              </Text>

              {waiting && session !== null && (
                <Stack gap={8}>
                  <Text size="13" muted>
                    Enter this code in Jellyfin:
                  </Text>
                  <Text as="strong" size="30">
                    {session.code}
                  </Text>
                  <Text size="13">
                    In Jellyfin, open Quick Connect, enter the code and approve this device. Expires in{" "}
                    {formatCountdown(session.expiresAt, now)}.
                  </Text>
                  <Inline gap={8} wrap>
                    <Button variant="secondary" onClick={quickConnect.cancel}>
                      Cancel Quick Connect
                    </Button>
                  </Inline>
                </Stack>
              )}

              {quickConnectTerminal && session.status === "expired" && (
                <Text size="13" tone="warning">
                  That code expired. Start Quick Connect again or use your password.
                </Text>
              )}

              {quickConnectTerminal && session.status === "failed" && (
                <Text size="13" tone="error">
                  {session.error === undefined || session.error === ""
                    ? "Quick Connect failed. Start again or use your password."
                    : session.error}
                </Text>
              )}

              {!waiting && (
                <Inline gap={8} wrap>
                  <IconButton
                    icon="play"
                    variant="primary"
                    label="Start Quick Connect"
                    tooltip="Start Quick Connect"
                    disabled={targetUrl === "" || quickConnect.isStarting}
                    onClick={startQuickConnect}
                  />
                  <IconButton
                    icon="key"
                    variant="filled"
                    label="Use password instead"
                    tooltip="Use password instead"
                    onClick={() => selectTab("password")}
                  />
                </Inline>
              )}
            </Stack>
          ) : (
            <Stack gap={12}>
              <TextField
                label="Username"
                value={username}
                autoComplete="off"
                autoCapitalize="none"
                spellCheck={false}
                onChange={(event) => setUsername(event.target.value)}
              />
              <TextField
                label="Password"
                type="password"
                value={password}
                autoComplete="current-password"
                onChange={(event) => setPassword(event.target.value)}
              />
              <Text size="11" muted>
                Use the address of your Jellyfin server, including http:// or https://.
              </Text>
              <Inline gap={8} wrap>
                <Button
                  variant="primary"
                  disabled={targetUrl === "" || username.trim() === "" || password === "" || mutations.isPending}
                  onClick={() =>
                    mutations.add(
                      { serverUrl: targetUrl, username: username.trim(), password },
                      onClose,
                    )
                  }
                >
                  Connect
                </Button>
              </Inline>
            </Stack>
          )}

          <Inline gap={8} wrap>
            <Button
              variant="secondary"
              onClick={() => {
                quickConnect.reset();
                mutations.reset();
                onClose();
              }}
            >
              Cancel
            </Button>
          </Inline>
        </Stack>
      </Row>
    </Group>
  );
}

function ConnectionRow({
  connection,
  mutations,
  onSignInAgain,
}: {
  connection: JellyfinConnection;
  mutations: JellyfinMutations;
  onSignInAgain: (connection: JellyfinConnection) => void;
}) {
  const [renaming, setRenaming] = useState(false);
  const [draftName, setDraftName] = useState(connection.name);
  const [confirmingRemove, setConfirmingRemove] = useState(false);

  function startRenaming() {
    mutations.reset();
    setDraftName(connection.name);
    setRenaming(true);
  }

  const connected = connection.status === "connected";

  return (
    <Row>
      <Stack gap={12}>
        <Inline gap={12} align="center" wrap>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Stack gap={4}>
              <Text as="span" size="14">
                {connection.name}
              </Text>
              <Text size="11" muted>
                {connection.server_url}
              </Text>
              <Text size="11" muted>
                Jellyfin user: {connection.jellyfin_user_name === "" ? "—" : connection.jellyfin_user_name}
              </Text>
            </Stack>
          </div>
          <Text
            size="12"
            muted={connected}
            tone={connection.status === "reauth" ? "warning" : connection.status === "unreachable" ? "error" : "default"}
          >
            {statusLabel(connection.status)}
          </Text>
        </Inline>

        {statusExplanation(connection.status) !== "" && (
          <Text size="12" tone={connection.status === "reauth" ? "warning" : "error"}>
            {statusExplanation(connection.status)}
          </Text>
        )}

        {connection.unsupported_view_count > 0 && (
          <Text size="11" muted>
            {connection.unsupported_view_count === 1
              ? "1 library is not supported yet."
              : `${connection.unsupported_view_count} libraries not supported yet.`}
          </Text>
        )}

        <Inline gap={8} wrap>
          {connection.status === "reauth" && (
            <Button
              variant="primary"
              disabled={mutations.isPending}
              onClick={() => {
                mutations.reset();
                onSignInAgain(connection);
              }}
            >
              Sign in again
            </Button>
          )}
          <IconButton
            icon="refresh"
            label="Refresh libraries"
            tooltip="Refresh libraries"
            disabled={mutations.isPending}
            onClick={() => {
              mutations.reset();
              mutations.refresh(connection.id);
            }}
          />
          <IconButton
            icon="rename"
            label={`Rename ${connection.name}`}
            tooltip="Rename"
            disabled={mutations.isPending}
            onClick={startRenaming}
          />
          {confirmingRemove ? (
            <>
              <Button
                variant="primary"
                disabled={mutations.isPending}
                onClick={() => {
                  setConfirmingRemove(false);
                  mutations.reset();
                  mutations.remove(connection.id);
                }}
              >
                Remove
              </Button>
              <Button variant="secondary" onClick={() => setConfirmingRemove(false)}>
                Cancel
              </Button>
            </>
          ) : (
            <IconButton
              icon="delete"
              variant="danger"
              label={`Remove ${connection.name}`}
              tooltip="Remove"
              disabled={mutations.isPending}
              onClick={() => setConfirmingRemove(true)}
            />
          )}
        </Inline>

        {renaming && (
          <Stack gap={8}>
            <TextField
              label={`Name for ${connection.name}`}
              value={draftName}
              autoComplete="off"
              onChange={(event) => setDraftName(event.target.value)}
            />
            <Inline gap={8} wrap>
              <Button
                variant="primary"
                aria-label="Save name"
                disabled={draftName.trim() === "" || mutations.isPending}
                onClick={() => mutations.rename(connection.id, draftName.trim(), () => setRenaming(false))}
              >
                Save
              </Button>
              <Button variant="secondary" onClick={() => setRenaming(false)}>
                Cancel
              </Button>
            </Inline>
          </Stack>
        )}
      </Stack>
    </Row>
  );
}
