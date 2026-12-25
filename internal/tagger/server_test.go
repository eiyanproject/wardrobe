package tagger

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

func serve(t *testing.T, w *Worker, ocr func([]byte) (string, error), cut func([]byte) ([]byte, error)) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(NewServer(w, ocr, cut, slog.New(slog.DiscardHandler)))
	t.Cleanup(s.Close)
	return s
}

func post(t *testing.T, url, body string) (int, domain.Tags) {
	t.Helper()
	res, err := http.Post(url, "image/jpeg", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var tags domain.Tags
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode == http.StatusOK {
		if err := json.Unmarshal(b, &tags); err != nil {
			t.Fatal(err)
		}
	}
	return res.StatusCode, tags
}

func TestServer(t *testing.T) {
	w := worker(t)
	running := false
	s := serve(t, w, func(b []byte) (string, error) {
		running = w.Running()
		if string(b) == "blank" {
			return "", errors.New("tesseract failed")
		}
		return "SIZE M\n100% COTTON", nil
	}, nil)
	if code, tags := post(t, s.URL+"/tag?kind=garment", "photo"); code != 200 || tags.Types[0].ID != "shirt" {
		t.Errorf("%d %+v", code, tags)
	}
	code, tags := post(t, s.URL+"/tag?kind=label", "photo")
	if code != 200 || tags.Size != "M" || tags.Material != "cotton" || tags.Text == "" || len(tags.Types) != 0 {
		t.Errorf("%d %+v", code, tags)
	}
	if running {
		t.Error("the model was in memory while the label was read")
	}
	for name, c := range map[string]struct {
		path, body string
		want       int
	}{
		"a photo it cannot read": {"/tag?kind=garment", "bad", 422},
		"a crash":                {"/tag?kind=garment", "crash", 500},
		"failed reading":         {"/tag?kind=label", "blank", 500},
		"over 1 MB":              {"/tag?kind=garment", string(make([]byte, 1_000_001)), 413},
		"nothing":                {"/tag?kind=garment", "", 422},
		"another kind":           {"/tag?kind=cat", "photo", 400},
	} {
		if code, _ := post(t, s.URL+c.path, c.body); code != c.want {
			t.Errorf("%s: %d, want %d", name, code, c.want)
		}
	}
	res, err := http.Get(s.URL + "/healthz")
	if err != nil || res.StatusCode != 200 {
		t.Errorf("%v %v", res, err)
	}
	res.Body.Close()
}
