package protofile

import (
	"strings"
	"testing"

	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/domain/schema"
)

func sample() *schema.Msg {
	sub := &schema.Msg{Name: "MF3", Fields: []*schema.Field{{Num: 1, Name: "f1", Kind: schema.Double}}}
	return &schema.Msg{Name: "M", Fields: []*schema.Field{
		{Num: 1, Name: "f1", Kind: schema.Int64, Samples: 2},
		{Num: 2, Name: "f2", Kind: schema.String, Repeated: true},
		{Num: 3, Name: "f3", Kind: schema.Message, Message: sub},
		{Num: 4, Name: "f4", Kind: schema.Int32, MapKey: schema.String, Repeated: true},
		{Num: 5, Name: "f5", Kind: schema.Sint32, Repeated: true, Unpacked: true},
		{Num: 6, Name: "f6", Kind: schema.Bool, Optional: true, Notes: []string{"nota"}},
	}}
}

func TestProtoText(t *testing.T) {
	p := Emitter{}.Proto(sample(), "demo")
	for _, want := range []string{`syntax = "proto3";`, "package demo;", "message M {", "  int64 f1 = 1;", "  repeated string f2 = 2;",
		"  MF3 f3 = 3;", "  map<string, int32> f4 = 4;", "  repeated sint32 f5 = 5 [packed = false];", "  // nota\n", "  optional bool f6 = 6;",
		"message MF3 {\n", "  double f1 = 1;", "// presente en 2 mensajes"} {
		if !strings.Contains(p, want) {
			t.Fatalf("falta %q en\n%s", want, p)
		}
	}
}

func TestRoundtripDetectsLoss(t *testing.T) {
	m := sample()
	// f1 = 2^40 (int64), f6 = false explícito, f4 = {"a": 1}, f5 sin empaquetar [-1, 1]
	good := []byte{0x08, 0x80, 0x80, 0x80, 0x80, 0x80, 0x20, 0x22, 0x05, 0x0a, 0x01, 'a', 0x10, 0x01, 0x28, 0x01, 0x28, 0x02, 0x30, 0x00}
	if mm, err := (Emitter{}).Roundtrip(m, [][]byte{good}); err != nil || len(mm) != 0 {
		t.Fatal(mm, err)
	}
	m.Fields[0].Kind = schema.Int32 // trunca 2^40
	mm, err := Emitter{}.Roundtrip(m, [][]byte{good})
	if err != nil || len(mm) != 1 || !strings.Contains(mm[0].Reason, "difiere") {
		t.Fatal(mm, err)
	}
	m = sample()
	unknown := append(append([]byte{}, good...), 0x38, 0x01) // campo 7 que el esquema no tiene
	if mm, _ := (Emitter{}).Roundtrip(m, [][]byte{unknown}); len(mm) != 1 || !strings.Contains(mm[0].Reason, "desconocidos en 7") {
		t.Fatal(mm)
	}
	if mm, _ := (Emitter{}).Roundtrip(m, [][]byte{{0x12, 0x02, 0xff, 0xfe}}); len(mm) != 1 || !strings.Contains(mm[0].Reason, "no decodifica") {
		t.Fatal("string con UTF-8 inválido:", mm)
	}
}

func TestDescriptorRejectsInvalidSchema(t *testing.T) {
	m := &schema.Msg{Name: "M", Fields: []*schema.Field{{Num: 1, Name: "f1", Kind: schema.Int32}, {Num: 1, Name: "f1b", Kind: schema.Int32}}}
	if _, err := Descriptor(m); err == nil {
		t.Fatal("número de campo duplicado")
	}
}
