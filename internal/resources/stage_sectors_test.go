package resources

import "testing"

// The scene sectors of a stage file in creation order (0x551440, 0x4F5210)
// and the object keys the sector code reads (0x4F3DF0).
func TestParseStageSceneCells(t *testing.T) {
	src := "CreateSceneSector\r\n{\r\n\tscene_id:a;\r\n\tX1:0;\r\n\tX2:1024;\r\n\tY1:2048;\r\n\tY2:3072;\r\n\tZ1:-1000;\r\n\tZ2:2000;\r\n}\r\n" +
		"CreateObject\r\n{\r\n\tObjectName:sw;\r\n\tObjectFile:switch;\r\n\tWIDTH:11;\r\n\tLENGTH:301;\r\n\tHEIGHT:134;\r\n\tTriggerType:TRIGGER_GATE;\r\n\tTriggerItemName:door;\r\n}\r\n" +
		"CreateWater\r\n{\r\n\tWaterName:w;\r\n\tX:100.5;\r\n\tY:200;\r\n\tZ:7.25;\r\n\tWIDTH:50;\r\n\tLENGTH:20;\r\n}\r\n" +
		"CreateObject\r\n{\r\n\tObjectName:b;\r\n\tObjectFile:gate;\r\n}\r\n" +
		"CreateSceneSector\r\n{\r\n\tscene_id:b;\r\n\tX1:1024;\r\n\tX2:2048;\r\n\tY1:0;\r\n\tY2:1024;\r\n\tZ1:-1000;\r\n\tZ2:2000;\r\n}\r\n"
	cells, err := ParseStageSceneCells([]byte(src))
	if err != nil || len(cells) != 3 {
		t.Fatalf("parse: %v, %d cells", err, len(cells))
	}
	want := []StageSceneCell{
		{Name: "a", Member: [6]float32{0, 2048, -1000, 1024, 3072, 2000}, Bounds: [6]float32{-128, 1920, -1000, 1152, 3200, 2000}},
		{Water: true, Bounds: [6]float32{75.5, 190, 7.25, 125.5, 210, 7.25}, Objects: 1},
		{Name: "b", Member: [6]float32{1024, 0, -1000, 2048, 1024, 2000}, Bounds: [6]float32{896, -128, -1000, 2176, 1152, 2000}, Objects: 2},
	}
	for i := range want {
		if cells[i] != want[i] {
			t.Fatalf("cell %d = %+v, want %+v", i, cells[i], want[i])
		}
	}
	objs, err := ParseStageObjects([]byte(src))
	if err != nil || len(objs) != 2 {
		t.Fatalf("objects: %v, %d", err, len(objs))
	}
	if o := objs[0]; o.TriggerItemName != "door" || o.Width != 11 || o.Length != 301 || o.Height != 134 || StageTriggerBit(o.TriggerType) != TriggerGate {
		t.Fatalf("object keys: %+v", o)
	}
	if o := objs[1]; o.TriggerItemName != "" || o.Width != 0 {
		t.Fatalf("object without keys: %+v", o)
	}
}
