package engine

import (
	"strings"
	"testing"

	"joanofarc/internal/rendering"
	"joanofarc/internal/rules"
)

// TestMissionLightsFromWorldDay: mission 1 is lit from the world's
// S1L1w.day (Normal_06 .. Normal_Night; 0x4A5020 loads MAP\<world>.day and
// the M1 save's light record is "Normal_12"), not from the stage's S1L1.day
// (Special_Night_1..3), which kept the mission dark at every hour.
func TestMissionLightsFromWorldDay(t *testing.T) {
	t.Parallel()
	eng, _ := bootPlay(t, 1, true)
	pv := eng.preview
	sc := pv.stage.Scene
	if sc.Lights == nil || sc.Lights.Schedule == nil {
		t.Fatal("no light schedule")
	}
	for _, st := range sc.Lights.Schedule.Stages {
		if strings.HasPrefix(st.Name, "Special_Night") {
			t.Fatalf("stage schedule %q comes from S1L1.day", st.Name)
		}
	}
	if got := sc.Lights.Evaluate(720, rendering.WeatherNone, rules.Rules{}).StageName; !strings.HasPrefix(got, "Normal_") {
		t.Fatalf("noon light stage %q, want a Normal_ stage", got)
	}
	if got := pv.mission.env.Day.StageName(); !strings.HasPrefix(got, "Normal_") {
		t.Fatalf("mission environment stage %q, want a Normal_ stage", got)
	}
}
