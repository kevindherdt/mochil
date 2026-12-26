// features/settings/screens/PlaybackScreen.tsx — Settings → Playback.
//
// Every signed-in account has its own "My languages" defaults and remembered show choices; administrators also
// see the server-wide starting defaults and the quality ceiling. Language fields are pick lists, never free
// text: the server matches codes, names and regions, and a list keeps a typo from silently doing nothing.
import { useState } from "react";
import {
  Async,
  Button,
  FilterChips,
  Group,
  IconButton,
  Inline,
  Page,
  PageTitle,
  Row,
  SelectField,
  Stack,
  Text,
} from "../../../ui";
import { useSession } from "../../auth/useSession";
import { usePlayback, usePlaybackPolicy, useSavePlayback } from "../usePlayback";
import {
  useAccountLanguages,
  useForgetRememberedShows,
  useSaveAccountLanguages,
} from "../useAccountLanguages";
import { PLAYBACK_QUALITIES, type PlaybackSettings } from "../api/playback";
import {
  canonicalLanguageChoice,
  languageOptions,
  rememberedChoiceSummary,
  rememberedChoiceTitle,
} from "../api/videoLanguages";
import { messageFromError } from "../api/accounts";

export function PlaybackScreen() {
  const session = useSession();
  return (
    <Page>
      <Stack gap={24}>
        <PageTitle>Playback</PageTitle>
        <Async query={session}>{(me) => <PlaybackBody isAdministrator={me.role === "administrator"} />}</Async>
      </Stack>
    </Page>
  );
}

function PlaybackBody({ isAdministrator }: { isAdministrator: boolean }) {
  return (
    <Stack gap={24}>
      <MyLanguages />
      {isAdministrator && <AdministratorPlayback />}
    </Stack>
  );
}

function MyLanguages() {
  const stored = useAccountLanguages();
  const saving = useSaveAccountLanguages();
  const forgetting = useForgetRememberedShows();
  const [draft, setDraft] = useState<{ audioLanguage: string; subtitleLanguage: string } | undefined>(undefined);
  const [saved, setSaved] = useState(false);

  return (
    <Async query={stored}>
      {(value) => {
        const current = draft ?? {
          audioLanguage: canonicalLanguageChoice("audio", value.audioLanguage),
          subtitleLanguage: canonicalLanguageChoice("subtitle", value.subtitleLanguage),
        };
        const patch = (next: Partial<{ audioLanguage: string; subtitleLanguage: string }>) => {
          setSaved(false);
          saving.reset();
          setDraft({ ...current, ...next });
        };
        return (
          <Stack gap={24}>
            <Text size="13" muted>
              These are your own choices. A pick made for one show or film overrides them, and the file&apos;s own
              default is used when no language is chosen.
            </Text>
            {saving.error !== null && saving.error !== undefined && (
              <Text size="13" tone="error">{messageFromError(saving.error)}</Text>
            )}
            {saved && <Text size="13">Saved.</Text>}
            <Group title="My languages">
              <Row>
                <Stack gap={12}>
                  <SelectField
                    label="Audio language"
                    value={current.audioLanguage}
                    onChange={(event) => patch({ audioLanguage: event.target.value })}
                  >
                    {languageOptions("audio", current.audioLanguage).map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </SelectField>
                  <SelectField
                    label="Subtitles"
                    value={current.subtitleLanguage}
                    onChange={(event) => patch({ subtitleLanguage: event.target.value })}
                  >
                    {languageOptions("subtitle", current.subtitleLanguage).map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </SelectField>
                  <Inline gap={8}>
                    <Button
                      variant="primary"
                      disabled={saving.isPending}
                      onClick={() =>
                        saving.save(current.audioLanguage, current.subtitleLanguage, () => {
                          setSaved(true);
                          setDraft(undefined);
                        })
                      }
                    >
                      Save
                    </Button>
                    <Button
                      variant="secondary"
                      disabled={saving.isPending}
                      onClick={() => {
                        setDraft(undefined);
                        setSaved(false);
                        saving.reset();
                      }}
                    >
                      Cancel
                    </Button>
                  </Inline>
                </Stack>
              </Row>
            </Group>

            <Group title="Remembered choices">
              <Stack gap={12}>
                {forgetting.error !== null && forgetting.error !== undefined && (
                  <Text size="13" tone="error">{messageFromError(forgetting.error)}</Text>
                )}
                {value.shows.length === 0 ? (
                  <Text size="13" muted>No choices are remembered for individual shows or films yet.</Text>
                ) : (
                  <>
                    {value.shows.map((choice) => {
                      const title = rememberedChoiceTitle(choice);
                      return (
                        <Row key={`${choice.library}\u0000${choice.show}`}>
                          <Inline gap={8} justify="space-between">
                            <Text size="13">{rememberedChoiceSummary(choice)}</Text>
                            <IconButton
                              icon="delete"
                              label={`Forget ${title}`}
                              tooltip="Forget this remembered choice"
                              disabled={forgetting.isPending}
                              onClick={() => forgetting.forget(choice.library, choice.show)}
                            />
                          </Inline>
                        </Row>
                      );
                    })}
                    <Inline gap={8}>
                      <Button
                        variant="secondary"
                        disabled={forgetting.isPending}
                        onClick={() => forgetting.forgetAll()}
                      >
                        Forget all
                      </Button>
                    </Inline>
                  </>
                )}
              </Stack>
            </Group>
          </Stack>
        );
      }}
    </Async>
  );
}

function AdministratorPlayback() {
  const stored = usePlayback();
  const policy = usePlaybackPolicy();
  const saving = useSavePlayback();
  const [draft, setDraft] = useState<PlaybackSettings | undefined>(undefined);
  const [saved, setSaved] = useState(false);

  return (
    <Stack gap={24}>
      <Text size="13" muted>
        These server-wide settings apply to every account until that account chooses its own languages. Quality
        is a ceiling a player stays under.
      </Text>

      {saving.error !== null && saving.error !== undefined && (
        <Text size="13" tone="error">{messageFromError(saving.error)}</Text>
      )}
      {saved && <Text size="13">Saved.</Text>}

      <Async query={stored}>
        {(value) => {
          const current = draft ?? value;
          // The draft starts from the *server's* values, never from the defaults: seeding it with
          // PLAYBACK_DEFAULTS meant the first edit silently dropped every field it didn't carry.
          const patch = (next: Partial<PlaybackSettings>) => {
            setSaved(false);
            saving.reset();
            setDraft({ ...current, ...next });
          };
          return (
            <Stack gap={24}>
              <Group title="Quality">
                <Row>
                  <Stack gap={16}>
                    <Stack gap={8}>
                      <Text size="13" muted>On Wi-Fi</Text>
                      <FilterChips
                        label="On Wi-Fi"
                        items={PLAYBACK_QUALITIES}
                        activeId={current.wifiQuality}
                        onSelect={(id) => patch({ wifiQuality: id as PlaybackSettings["wifiQuality"] })}
                      />
                    </Stack>
                    <Stack gap={8}>
                      <Text size="13" muted>On mobile data</Text>
                      <FilterChips
                        label="On mobile data"
                        items={PLAYBACK_QUALITIES}
                        activeId={current.mobileQuality}
                        onSelect={(id) => patch({ mobileQuality: id as PlaybackSettings["mobileQuality"] })}
                      />
                    </Stack>
                    <Async query={policy}>
                      {(answer) => (
                        <Text size="11" muted>
                          Players are currently told: Wi-Fi {answer.wifiQuality}, mobile {answer.mobileQuality}.
                        </Text>
                      )}
                    </Async>
                  </Stack>
                </Row>
              </Group>

              <Group title="Server default languages">
                <Row>
                  <Stack gap={12}>
                    <SelectField
                      label="Default audio language"
                      value={canonicalLanguageChoice("audio", current.audioLanguage)}
                      onChange={(event) => patch({ audioLanguage: event.target.value })}
                    >
                      {languageOptions("audio", current.audioLanguage).map((option) => (
                        <option key={option.value} value={option.value}>
                          {option.label}
                        </option>
                      ))}
                    </SelectField>
                    <SelectField
                      label="Default subtitle language"
                      value={canonicalLanguageChoice("subtitle", current.subtitleLanguage)}
                      onChange={(event) => patch({ subtitleLanguage: event.target.value })}
                    >
                      {languageOptions("subtitle", current.subtitleLanguage).map((option) => (
                        <option key={option.value} value={option.value}>
                          {option.label}
                        </option>
                      ))}
                    </SelectField>
                    <Text size="11" muted>
                      A language picked on a particular show, or an account&apos;s own default, overrides these.
                    </Text>
                  </Stack>
                </Row>
              </Group>

              <Inline gap={8}>
                <Button
                  variant="primary"
                  disabled={saving.isPending}
                  onClick={() =>
                    saving.save(current, () => {
                      setSaved(true);
                      setDraft(undefined);
                    })
                  }
                >
                  Save
                </Button>
                <Button
                  variant="secondary"
                  disabled={saving.isPending}
                  onClick={() => {
                    setDraft(value);
                    setSaved(false);
                    saving.reset();
                  }}
                >
                  Cancel
                </Button>
              </Inline>
            </Stack>
          );
        }}
      </Async>
    </Stack>
  );
}
