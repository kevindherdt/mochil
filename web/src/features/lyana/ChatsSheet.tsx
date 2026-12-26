// features/lyana/ChatsSheet.tsx — the conversations that already exist, and a way into them.
//
// The API was there all along (`GET /api/hermes/chats`, see api/chats.ts) and nothing called it, so the AI screen could
// only ever show one conversation, which started over on every reload. This lists them newest-first, opens one, starts a
// new one, and deletes one — the four things a chat list is for, and nothing else.
//
// 24 Dec 2026 direction: the panel is the shared Card, the rows are the shared MediaList, and the empty state is the
// shared EmptyState — no inline border, fill or shadow of its own.
import { useCallback, useEffect, useState } from "react";
import { Card, Stack, Inline, Text, Heading, Button, IconButton, EmptyState, MediaList } from "../../ui";
import { deleteChat, listChats, type ChatSummary } from "./api/chats";

function when(updated: number): string {
  if (updated <= 0) return "";
  const date = new Date(updated * 1000);
  const minutes = Math.round((Date.now() - date.getTime()) / 60000);
  if (minutes < 1) return "just now";
  if (minutes < 60) return `${minutes} min ago`;
  const hours = Math.round(minutes / 60);
  if (hours < 24) return `${hours} h ago`;
  const days = Math.round(hours / 24);
  if (days < 30) return `${days} d ago`;
  return date.toLocaleDateString();
}

export function ChatsSheet({
  current,
  onOpen,
  onNew,
  onClose,
}: {
  current: string;
  onOpen: (id: string) => void;
  onNew: () => void;
  onClose: () => void;
}) {
  const [chats, setChats] = useState<ChatSummary[] | null>(null);
  const [problem, setProblem] = useState("");
  /** Which chat is awaiting the worded delete confirmation — a single tap on the icon never deletes. */
  const [confirming, setConfirming] = useState<string | null>(null);

  const refresh = useCallback(() => {
    listChats()
      .then((list) => {
        setChats(list);
        setProblem("");
      })
      .catch(() => {
        setChats([]);
        setProblem("Could not read your chats from the server.");
      });
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);

  return (
    <Card>
      <Stack gap={12}>
        <Inline justify="space-between" align="center">
          <Heading>Chats</Heading>
          <IconButton
            icon="add"
            label="New chat"
            variant="primary"
            onClick={() => {
              onNew();
              onClose();
            }}
          />
        </Inline>
        {problem !== "" && (
          <Text size="12" tone="error">
            {problem}
          </Text>
        )}
        {chats !== null && chats.length === 0 && problem === "" && (
          <EmptyState message="No earlier chats yet. Anything you say here is kept, so this list fills up as you use it." />
        )}
        {chats !== null && chats.length > 0 && (
          <MediaList
            items={chats.map((chat) => ({
              id: chat.id,
              title: chat.title,
              subtitle: [
                chat.id === current ? "Current chat" : "",
                when(chat.updated),
                chat.count > 0 ? `${chat.count} messages` : "",
              ]
                .filter((part) => part !== "")
                .join(" · "),
              coverUrl: "",
              leadingIcon: "history",
              onClick: () => {
                onOpen(chat.id);
                onClose();
              },
              action:
                confirming === chat.id ? (
                  <Inline gap={8} align="center">
                    <Text size="12">Delete this chat?</Text>
                    <Button
                      variant="primary"
                      onClick={() => {
                        setConfirming(null);
                        void deleteChat(chat.id)
                          .then(refresh)
                          .catch(() => setProblem("Could not delete that chat."));
                      }}
                    >
                      Delete
                    </Button>
                    <Button variant="secondary" onClick={() => setConfirming(null)}>
                      Cancel
                    </Button>
                  </Inline>
                ) : (
                  <IconButton
                    icon="delete"
                    variant="danger"
                    label={`Delete ${chat.title}`}
                    tooltip="Delete chat"
                    onClick={() => setConfirming(chat.id)}
                  />
                ),
            }))}
          />
        )}
      </Stack>
    </Card>
  );
}
