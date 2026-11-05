package settings

import "strings"

// The Hermes key never leaves the server: Read replaces it with key_configured and an
// update that leaves the field blank keeps the saved key.
func redactHermesKey(document map[string]any) {
	hermes, ok := document["hermes"].(map[string]any)
	if !ok {
		return
	}
	if key, _ := hermes["key"].(string); key != "" {
		hermes["key_configured"] = true
	}
	delete(hermes, "key")
	if key, _ := hermes["speech_key"].(string); key != "" {
		hermes["speech_key_configured"] = true
	}
	delete(hermes, "speech_key")
}

func preserveHermesKey(incoming map[string]any, readSource func() ([]byte, error)) {
	hermes, ok := incoming["hermes"].(map[string]any)
	if !ok {
		return
	}
	delete(hermes, "key_configured")
	delete(hermes, "speech_key_configured")
	keepKey := strings.TrimSpace(stringField(hermes, "key")) != ""
	keepSpeech := strings.TrimSpace(stringField(hermes, "speech_key")) != ""
	if !keepKey {
		delete(hermes, "key")
	}
	if !keepSpeech {
		delete(hermes, "speech_key")
	}
	if keepKey && keepSpeech || readSource == nil {
		return
	}
	data, err := readSource()
	if err != nil {
		return
	}
	current, err := decode(data)
	if err != nil {
		return
	}
	saved, _ := current["hermes"].(map[string]any)
	if key, _ := saved["key"].(string); key != "" && !keepKey {
		hermes["key"] = key
	}
	if key, _ := saved["speech_key"].(string); key != "" && !keepSpeech {
		hermes["speech_key"] = key
	}
}

func stringField(document map[string]any, name string) string {
	value, _ := document[name].(string)
	return value
}
