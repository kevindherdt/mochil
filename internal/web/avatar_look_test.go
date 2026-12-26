package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

func avatarCall(m *multiServer, method, path, contentType string, body []byte) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	w := httptest.NewRecorder()
	m.apiAvatar(w, request)
	return w
}

func tinyPNG() []byte {
	picture := image.NewRGBA(image.Rect(0, 0, 2, 2))
	picture.Set(0, 0, color.RGBA{R: 255, A: 255})
	var out bytes.Buffer
	_ = png.Encode(&out, picture)
	return out.Bytes()
}

// patternedPNG makes a large, incompressible PNG so overlapping writes have a wide window to race in.
func patternedPNG(side int, seed uint8) []byte {
	picture := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			picture.SetRGBA(x, y, color.RGBA{
				R: uint8(x*7 + y*13 + int(seed)),
				G: uint8(x*17 + y*3 + int(seed)*5),
				B: uint8((x^y)*11 + int(seed)*7),
				A: 255,
			})
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, picture)
	return out.Bytes()
}

func TestAvatarSceneAndFrameAreSavedAndKeptWhenTheModelChanges(t *testing.T) {
	t.Parallel()
	m, _ := avatarFixture(t)
	model := "Ice Girl/Pack"
	if got := avatarCall(m, http.MethodPut, "/api/avatar/look", "application/json", []byte(`{"scene":"night","frame":{"model":"`+model+`","zoom":1.4,"x":0.1,"y":-0.2}}`)).Code; got != http.StatusOK {
		t.Fatalf("look: %d", got)
	}
	if got := avatarCall(m, http.MethodPut, "/api/avatar/select", "application/json", []byte(`{"model":"`+model+`"}`)).Code; got != http.StatusOK {
		t.Fatalf("select: %d", got)
	}
	var listed struct {
		Scene  string                 `json:"scene"`
		Frames map[string]avatarFrame `json:"frames"`
		Image  int64                  `json:"image"`
	}
	_ = json.Unmarshal(avatarCall(m, http.MethodGet, "/api/avatar/models", "", nil).Body.Bytes(), &listed)
	if listed.Scene != "night" || listed.Frames[model].Zoom != 1.4 || listed.Frames[model].Y != -0.2 || listed.Image != 0 {
		t.Fatalf("saved look: %+v", listed)
	}
	// The default frame is not stored, so a reset leaves nothing behind.
	avatarCall(m, http.MethodPut, "/api/avatar/look", "application/json", []byte(`{"frame":{"model":"`+model+`","zoom":1,"x":0,"y":0}}`))
	_ = json.Unmarshal(avatarCall(m, http.MethodGet, "/api/avatar/models", "", nil).Body.Bytes(), &listed)
	if len(listed.Frames) != 0 || listed.Scene != "night" {
		t.Fatalf("reset: %+v", listed)
	}
}

func TestAvatarLookRefusesWhatIsNotAllowed(t *testing.T) {
	t.Parallel()
	m, _ := avatarFixture(t)
	for name, body := range map[string]string{
		"unknown scene":         `{"scene":"volcano"}`,
		"image without picture": `{"scene":"image"}`,
		"too much zoom":         `{"frame":{"model":"Other","zoom":9,"x":0,"y":0}}`,
		"off the frame":         `{"frame":{"model":"Other","zoom":1,"x":3,"y":0}}`,
		"unknown model":         `{"frame":{"model":"Nope","zoom":1,"x":0,"y":0}}`,
		"nothing":               `{}`,
	} {
		if got := avatarCall(m, http.MethodPut, "/api/avatar/look", "application/json", []byte(body)).Code; got != http.StatusBadRequest {
			t.Errorf("%s: %d", name, got)
		}
	}
}

func TestAvatarBackgroundPictureIsCheckedStoredServedAndRemoved(t *testing.T) {
	t.Parallel()
	m, _ := avatarFixture(t)
	if got := avatarCall(m, http.MethodGet, "/api/avatar/background", "", nil).Code; got != http.StatusNotFound {
		t.Fatalf("none yet: %d", got)
	}
	if got := avatarCall(m, http.MethodPut, "/api/avatar/background", "image/png", []byte("<html>not a picture</html>")).Code; got != http.StatusUnsupportedMediaType {
		t.Fatalf("a page must be refused: %d", got)
	}
	if got := avatarCall(m, http.MethodPut, "/api/avatar/background", "image/png", append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte("x"), maxAvatarBackgroundBytes)...)).Code; got != http.StatusRequestEntityTooLarge {
		t.Fatalf("too large: %d", got)
	}
	if got := avatarCall(m, http.MethodPut, "/api/avatar/background", "image/png", tinyPNG()).Code; got != http.StatusOK {
		t.Fatalf("store: %d", got)
	}
	got := avatarCall(m, http.MethodGet, "/api/avatar/background", "", nil)
	if got.Code != http.StatusOK || got.Header().Get("Content-Type") != "image/png" || !bytes.Equal(got.Body.Bytes(), tinyPNG()) {
		t.Fatalf("serve: %d %s", got.Code, got.Header().Get("Content-Type"))
	}
	if code := avatarCall(m, http.MethodPut, "/api/avatar/look", "application/json", []byte(`{"scene":"image"}`)).Code; code != http.StatusOK {
		t.Fatalf("the picture can be the scene once it exists: %d", code)
	}
	if code := avatarCall(m, http.MethodDelete, "/api/avatar/background", "", nil).Code; code != http.StatusNoContent {
		t.Fatalf("delete: %d", code)
	}
	if code := avatarCall(m, http.MethodGet, "/api/avatar/background", "", nil).Code; code != http.StatusNotFound {
		t.Fatalf("gone: %d", code)
	}
	if !strings.Contains(avatarCall(m, http.MethodGet, "/api/avatar/models", "", nil).Body.String(), `"scene":""`) && strings.Contains(avatarCall(m, http.MethodGet, "/api/avatar/models", "", nil).Body.String(), `"scene":"image"`) {
		t.Fatal("removing the picture must also end the scene that showed it")
	}
}

func TestAvatarBackgroundConcurrentWritesNeverMix(t *testing.T) {
	t.Parallel()
	m, _ := avatarFixture(t)
	file := m.avatarBackgroundFile()
	pictures := [][]byte{patternedPNG(96, 1), patternedPNG(144, 2)}
	const workers = 8
	const rounds = 12
	for round := 0; round < rounds; round++ {
		var group sync.WaitGroup
		problems := make(chan string, workers)
		for worker := 0; worker < workers; worker++ {
			group.Add(1)
			go func(worker int) {
				defer group.Done()
				if worker == workers-1 && round%3 == 0 {
					response := avatarCall(m, http.MethodDelete, "/api/avatar/background", "", nil)
					if response.Code != http.StatusNoContent {
						problems <- fmt.Sprintf("delete returned %d", response.Code)
					}
					return
				}
				response := avatarCall(m, http.MethodPut, "/api/avatar/background", "image/png", pictures[worker%len(pictures)])
				if response.Code != http.StatusOK {
					problems <- fmt.Sprintf("put returned %d: %s", response.Code, response.Body.String())
				}
			}(worker)
		}
		group.Wait()
		close(problems)
		for problem := range problems {
			t.Fatalf("round %d: %s", round, problem)
		}
		data, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatalf("round %d: read background: %v", round, err)
		}
		if !bytes.Equal(data, pictures[0]) && !bytes.Equal(data, pictures[1]) {
			t.Fatalf("round %d: background (%d bytes) is not one of the uploaded pictures", round, len(data))
		}
	}
}
