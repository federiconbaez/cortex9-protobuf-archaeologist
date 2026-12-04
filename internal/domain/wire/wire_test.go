package wire

import (
	"errors"
	"testing"
)

func TestParseAllWireTypes(t *testing.T) {
	// 1: varint 150; 2: "hi"; 3: fixed64 1; 4: fixed32 0xdeadbeef
	b := []byte{0x08, 0x96, 0x01, 0x12, 0x02, 'h', 'i', 0x19, 1, 0, 0, 0, 0, 0, 0, 0, 0x25, 0xef, 0xbe, 0xad, 0xde}
	fs, err := Parse(b)
	if err != nil || len(fs) != 4 {
		t.Fatal(fs, err)
	}
	if fs[0].Value != 150 || string(fs[1].Bytes) != "hi" || fs[2].Value != 1 || fs[3].Value != 0xdeadbeef || fs[3].Wire != I32 {
		t.Fatalf("%+v", fs)
	}
}

func TestParseRejectsMalformed(t *testing.T) {
	cases := map[string][]byte{
		"truncado varint":    {0x08, 0x96},
		"len excede":         {0x12, 0x05, 'a'},
		"i64 corto":          {0x19, 1, 2},
		"i32 corto":          {0x25, 1},
		"campo 0":            {0x00, 0x01},
		"grupo":              {0x0b},
		"tipo 6":             {0x0e},
		"varint de 11 bytes": {0x08, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01},
	}
	for name, b := range cases {
		if _, err := Parse(b); err == nil {
			t.Fatalf("%s: debería fallar", name)
		}
	}
	if _, _, err := Uvarint([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02}); !errors.Is(err, ErrOverflow) {
		t.Fatal("el décimo byte solo puede ser 0 o 1")
	}
}

func TestMaxUint64AndPacked(t *testing.T) {
	v, n, err := Uvarint([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01})
	if err != nil || n != 10 || v != ^uint64(0) {
		t.Fatal(v, n, err)
	}
	vs, err := Varints([]byte{0x03, 0x8e, 0x02, 0x9e, 0xa7, 0x05})
	if err != nil || len(vs) != 3 || vs[0] != 3 || vs[1] != 270 || vs[2] != 86942 {
		t.Fatal(vs, err)
	}
	if _, err := Varints([]byte{0x80}); err == nil {
		t.Fatal("truncado")
	}
	fx, ok := Fixed([]byte{1, 0, 0, 0, 2, 0, 0, 0}, 4)
	if !ok || fx[1] != 2 {
		t.Fatal(fx)
	}
	if _, ok := Fixed([]byte{1, 2, 3}, 4); ok {
		t.Fatal("longitud no múltiplo")
	}
}
