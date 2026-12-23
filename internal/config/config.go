// Package config reads the settings from the environment.
package config

import (
	"fmt"
	"time"
)

type Config struct {
	Addr      string
	DataDir   string
	TaggerURL string // empty: no automatic tagging
	SentryDSN string // empty: errors stay local
	Location  *time.Location
	// DebugPanic adds an address that fails on purpose, to test the reports.
	DebugPanic bool
}

func Load(getenv func(string) string) (Config, error) {
	or := func(key, fallback string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return fallback
	}
	loc, err := time.LoadLocation(or("TZ", "Asia/Tokyo"))
	if err != nil {
		return Config{}, fmt.Errorf("TZ: %w", err)
	}
	return Config{
		Addr:       or("WARDROBE_ADDR", ":8080"),
		DataDir:    or("WARDROBE_DATA_DIR", "/data"),
		TaggerURL:  getenv("TAGGER_URL"),
		SentryDSN:  getenv("SENTRY_DSN"),
		Location:   loc,
		DebugPanic: getenv("WARDROBE_DEBUG_PANIC") == "1",
	}, nil
}
