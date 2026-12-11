package resources

import (
	"testing"

	res "joanofarc/internal/format/res"
)

// i33 1: TL, DL, MXD, MND and TR are atoi; M, FC, AV, GL and ZE are atof.
func TestThrowiIntegerKeys(t *testing.T) {
	payload := "{STM}\r\n[TL]8000.9\r\n[DL]4000.7\r\n[M]1.5\r\n[MXD]200.9\r\n[MND]20.5\r\n" +
		"[FC]15000\r\n[TR]100.8\r\n[AV]750\r\n[GL]3.5\r\n[ZE]20.5\r\n"
	raw, err := res.Marshal(res.RES13, []res.RawEntry{{Name: "THROWI", Payload: []byte(payload)}})
	if err != nil {
		t.Fatal(err)
	}
	gp, err := ParseGameplay(raw, false)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := gp.Projectiles["STM"]
	want := ProjectileParams{TL: 8000, DL: 4000, M: 1.5, MXD: 200, MND: 20, FC: 15000, TR: 100, AV: 750, GL: 3.5, ZE: 20.5}
	if !ok || p != want {
		t.Fatalf("STM = %+v (ok %v), want %+v", p, ok, want)
	}
}
