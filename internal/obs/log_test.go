package obs

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestLogLineHasTheContractKeys(t *testing.T) {
	var b bytes.Buffer
	NewLogger(&b).Error("upstream timeout", "dur_ms", 3)
	var m map[string]any
	if err := json.Unmarshal(b.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m["ts"] == nil || m["level"] != "error" || m["msg"] != "upstream timeout" || m["svc"] != "wardrobe" {
		t.Fatalf("%v", m)
	}
}
