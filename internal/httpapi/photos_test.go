package httpapi

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

func jpg(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 500, 700)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func upload(t *testing.T, h http.Handler, item int64, kind, field, name string, b []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	p, _ := m.CreateFormFile(field, name)
	_, _ = p.Write(b)
	m.Close()
	r := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/items/%d/photos?kind=%s", item, kind), &body)
	r.Header.Set("Content-Type", m.FormDataContentType())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

type photoBody struct {
	ID int64 `json:"id"`
}

func names(t *testing.T, d Deps) []string {
	t.Helper()
	out := []string{}
	entries, err := os.ReadDir(d.Files.Dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestUploadAndServe(t *testing.T) {
	h := New(testDeps(t))
	i := create(t, h, `{"type":"coat","colours":["grey"]}`)
	w := upload(t, h, i.ID, "garment", "photo", "me.jpg", jpg(t))
	if w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	id := decode[photoBody](t, w).ID
	for path, side := range map[string]int{"": 700, "/thumb": 400} {
		w := do(t, h, "GET", fmt.Sprintf("/api/v1/photos/%d%s", id, path), "")
		c, err := jpeg.DecodeConfig(w.Body)
		if w.Code != 200 || err != nil || c.Height != side {
			t.Fatalf("%q: %d %v %d", path, w.Code, err, c.Height)
		}
		if w.Header().Get("Content-Type") != "image/jpeg" || w.Header().Get("X-Content-Type-Options") != "nosniff" ||
			w.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" {
			t.Errorf("%v", w.Header())
		}
	}
	got := decode[domain.Item](t, do(t, h, "GET", fmt.Sprintf("/api/v1/items/%d", i.ID), ""))
	if got.PhotoID == nil || *got.PhotoID != id {
		t.Fatalf("%+v", got)
	}
}

func TestFileNameIsGenerated(t *testing.T) {
	d := testDeps(t)
	h := New(d)
	i := create(t, h, `{"type":"coat","colours":["grey"]}`)
	if w := upload(t, h, i.ID, "garment", "photo", "../../passwords.jpg", jpg(t)); w.Code != 201 {
		t.Fatalf("%d", w.Code)
	}
	got := names(t, d)
	if len(got) != 2 || strings.Contains(strings.Join(got, " "), "passwords") {
		t.Fatalf("%v", got)
	}
}

func TestReplacingPhotoRemovesOldFiles(t *testing.T) {
	d := testDeps(t)
	h := New(d)
	i := create(t, h, `{"type":"coat","colours":["grey"]}`)
	first := decode[photoBody](t, upload(t, h, i.ID, "garment", "photo", "a.jpg", jpg(t))).ID
	second := decode[photoBody](t, upload(t, h, i.ID, "garment", "photo", "b.jpg", jpg(t))).ID
	if first == second || len(names(t, d)) != 2 {
		t.Fatalf("%d %d %v", first, second, names(t, d))
	}
	if w := do(t, h, "GET", fmt.Sprintf("/api/v1/photos/%d", first), ""); w.Code != 404 {
		t.Fatalf("old photo: %d", w.Code)
	}
	upload(t, h, i.ID, "label", "photo", "c.jpg", jpg(t))
	if len(names(t, d)) != 4 {
		t.Fatal("a label photo must not replace the garment")
	}
}

func TestDeletingItemRemovesFiles(t *testing.T) {
	d := testDeps(t)
	h := New(d)
	i := create(t, h, `{"type":"coat","colours":["grey"]}`)
	upload(t, h, i.ID, "garment", "photo", "a.jpg", jpg(t))
	upload(t, h, i.ID, "label", "photo", "b.jpg", jpg(t))
	do(t, h, "DELETE", fmt.Sprintf("/api/v1/items/%d", i.ID), "")
	if left := names(t, d); len(left) != 0 {
		t.Fatalf("%v", left)
	}
}

func TestUploadErrors(t *testing.T) {
	d := testDeps(t)
	full := false
	d.Files.Free = func(string) (float64, error) {
		if full {
			return 0.95, nil
		}
		return 0.1, nil
	}
	h := New(d)
	i := create(t, h, `{"type":"coat","colours":["grey"]}`)
	good := jpg(t)
	for name, c := range map[string]struct {
		item        int64
		kind, field string
		body        []byte
		status      int
		code, say   string
	}{
		"too large":  {i.ID, "garment", "photo", append(append([]byte{}, good...), make([]byte, 15_000_000)...), 413, "too_large", "That photo is too large. The limit is 15 MB."},
		"not photo":  {i.ID, "garment", "photo", []byte("hello"), 415, "unsupported_photo", "That is not a photo this app can read. Use a JPEG, PNG or WebP."},
		"damaged":    {i.ID, "garment", "photo", good[:len(good)/2], 415, "unsupported_photo", "That photo is damaged. Try another one."},
		"no item":    {99, "garment", "photo", good, 404, "not_found", ""},
		"wrong kind": {i.ID, "selfie", "photo", good, 400, "invalid", ""},
		"no photo":   {i.ID, "garment", "file", good, 400, "invalid", ""},
	} {
		w := upload(t, h, c.item, c.kind, c.field, "x.jpg", c.body)
		e := decode[errBody](t, w).Error
		if w.Code != c.status || e.Code != c.code || (c.say != "" && e.Message != c.say) {
			t.Errorf("%s: %d %+v", name, w.Code, e)
		}
	}
	full = true
	w := upload(t, h, i.ID, "garment", "photo", "x.jpg", good)
	if e := decode[errBody](t, w).Error; w.Code != 507 || e.Code != "disk_full" {
		t.Errorf("disk full: %d %+v", w.Code, e)
	}
	if left := names(t, d); len(left) != 0 {
		t.Errorf("files left behind: %v", left)
	}
	if w := do(t, h, "POST", fmt.Sprintf("/api/v1/items/%d/photos?kind=garment", i.ID), "{}"); w.Code != 400 {
		t.Errorf("not a form: %d", w.Code)
	}
}
