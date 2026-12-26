package server

import (
	"testing"

	"github.com/Autumn-27/artex/db"
)

func TestLLMProfileDTOEmptyReasoningEffort(t *testing.T) {
	p := llmProfileDTO(&db.LLMProfile{ThinkingType: "disabled", ReasoningEffort: ""})
	if p.ReasoningEffort != "low" || p.ThinkingType != "disabled" {
		t.Fatalf("got effort %q, thinking type %q; want low, disabled", p.ReasoningEffort, p.ThinkingType)
	}
}
