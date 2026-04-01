package handoff

import (
	"testing"

	"github.com/fitloop/api/internal/convo"
	"github.com/fitloop/api/internal/lead"
)

func TestShouldEscalate_StageRisk(t *testing.T) {
	sig := lead.Signal{Stage: lead.StageRisk, EscalateFlag: false}
	if !ShouldEscalate(sig, &convo.Thread{}) {
		t.Fatal("expected risk stage alone to require escalation")
	}
}
