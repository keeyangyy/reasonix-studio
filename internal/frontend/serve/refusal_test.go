package serve

import (
	"encoding/json"
	"testing"
)

// reasonOf decodes a refusal body as the frontend sees it.
func reasonOf(t *testing.T, raw []byte) Reason {
	t.Helper()
	var r Reason
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatalf("not a refusal: %s", raw)
	}
	return r
}
