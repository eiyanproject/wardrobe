package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestErrorListKeepsNewest500(t *testing.T) {
	s, ctx := open(t), context.Background()
	at := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	for i := range 501 {
		if err := s.AddError(ctx, ErrorRow{At: at.Add(time.Duration(i) * time.Second), Kind: "job", Message: fmt.Sprint(i)}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.Errors(ctx, 1000)
	if err != nil || len(rows) != 500 {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	if rows[0].Message != "500" || rows[499].Message != "1" {
		t.Fatalf("first %q last %q", rows[0].Message, rows[499].Message)
	}
	n, err := s.ErrorsSince(ctx, at.Add(491*time.Second))
	if err != nil || n != 10 {
		t.Fatalf("since: %d %v", n, err)
	}
}

func TestErrorByRequest(t *testing.T) {
	s, ctx := open(t), context.Background()
	want := ErrorRow{At: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Kind: "panic", Message: "m", Stack: "st", Route: "/r", RequestID: "abc", Version: "v"}
	if err := s.AddError(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, err := s.ErrorByRequest(ctx, "abc")
	want.ID = got.ID
	if err != nil || got != want {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := s.ErrorByRequest(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}
