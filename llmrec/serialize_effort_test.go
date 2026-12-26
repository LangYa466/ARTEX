package llmrec

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

// The recorded effort must match what the provider puts on the wire.
func TestSerializeRequestEffortMatchesWire(t *testing.T) {
	for _, tc := range []struct {
		format   llm.Format
		thinking string
		want     string
	}{
		{llm.FormatAnthropic, "disabled", "low"},
		{llm.FormatOpenAI, "disabled", "low"},
		{llm.FormatOpenAIResponses, "", "low"},
		{llm.FormatOpenAIResponses, "disabled", ""},
	} {
		r := &Recorder{format: tc.format, reasoningEffort: "low"}
		raw := r.serializeRequest(llm.CompletionRequest{Thinking: tc.thinking})
		var body struct {
			Thinking struct {
				Effort string `json:"effort"`
			} `json:"thinking"`
		}
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			t.Fatalf("decode %s/%q: %v", tc.format, tc.thinking, err)
		}
		if body.Thinking.Effort != tc.want {
			t.Errorf("%s thinking=%q recorded effort %q, want %q; body=%s", tc.format, tc.thinking, body.Thinking.Effort, tc.want, strings.TrimSpace(raw))
		}
	}
}
