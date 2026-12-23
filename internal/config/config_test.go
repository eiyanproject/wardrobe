package config

import "testing"

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDefaults(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":8080" || c.DataDir != "/data" || c.TaggerURL != "" || c.SentryDSN != "" || c.Location.String() != "Asia/Tokyo" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestValuesFromEnvironment(t *testing.T) {
	c, err := Load(env(map[string]string{
		"WARDROBE_ADDR": ":9", "WARDROBE_DATA_DIR": "/d", "TAGGER_URL": "http://tagger:8081",
		"SENTRY_DSN": "http://k@h/1", "TZ": "Europe/Paris",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":9" || c.DataDir != "/d" || c.TaggerURL != "http://tagger:8081" || c.SentryDSN != "http://k@h/1" || c.Location.String() != "Europe/Paris" {
		t.Fatalf("not read: %+v", c)
	}
}

func TestUnknownTimeZoneIsAnError(t *testing.T) {
	if _, err := Load(env(map[string]string{"TZ": "Mars/Base"})); err == nil {
		t.Fatal("want an error")
	}
}
