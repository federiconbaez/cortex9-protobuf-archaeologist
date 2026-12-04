package schema

import (
	"encoding/binary"
	"math"
	"testing"
)

// mini codificador para armar muestras a mano.
func key(num int, wt int) []byte   { return uv(uint64(num<<3 | wt)) }
func uv(v uint64) []byte           { return binary.AppendUvarint(nil, v) }
func vf(num int, v uint64) []byte  { return append(key(num, 0), uv(v)...) }
func lf(num int, b []byte) []byte  { return append(append(key(num, 2), uv(uint64(len(b)))...), b...) }
func f64(num int, v uint64) []byte { return binary.LittleEndian.AppendUint64(key(num, 1), v) }
func f32(num int, v uint32) []byte { return binary.LittleEndian.AppendUint32(key(num, 5), v) }
func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func neg(v int64) uint64 { return uint64(v) }

func TestVarintClassification(t *testing.T) {
	cases := []struct {
		vals []uint64
		want Kind
	}{
		{[]uint64{1, 0, 1}, Bool},
		{[]uint64{5, 300, 70000}, Int32},
		{[]uint64{5, neg(-3)}, Int32},                              // negativo de 32 bits con extensión de signo
		{[]uint64{5, neg(-5_000_000_000)}, Int64},                  // negativo que no entra en 32 bits
		{[]uint64{1 << 40, 7}, Int64},                              // rango de 64 bits
		{[]uint64{3_000_000_000, 7}, Uint32},                       // [2³¹, 2³²) sin negativos
		{[]uint64{0xfedcba9876543210, 0x0123456789abcdef}, Uint64}, // hash
	}
	for _, c := range cases {
		if got, _ := classifyVarints(c.vals, nil); got != c.want {
			t.Fatalf("%v: %s, quería %s", c.vals, got, c.want)
		}
	}
	_, notes := classifyVarints([]uint64{1, 2, 3, 1, 2, 3, 1, 2, 3, 4}, nil)
	if len(notes) != 1 || notes[0] != "posible enum: valores 1, 2, 3, 4" {
		t.Fatal(notes)
	}
}

func TestFixedClassification(t *testing.T) {
	d := func(x float64) uint64 { return math.Float64bits(x) }
	f := func(x float32) uint64 { return uint64(math.Float32bits(x)) }
	if k := classifyFixed([]uint64{d(3.14), d(-120.5), d(0)}, 8); k != Double {
		t.Fatal(k)
	}
	if k := classifyFixed([]uint64{0x9e3779b97f4a7c15, 0xc2b2ae3d27d4eb4f, 0x165667b19e3779f9}, 8); k != Fixed64 {
		t.Fatal(k)
	}
	if k := classifyFixed([]uint64{uint64(5), neg(-42), uint64(1 << 20)}, 8); k != Sfixed64 {
		t.Fatal(k)
	}
	if k := classifyFixed([]uint64{f(21.5), f(-3.25), f(0.001)}, 4); k != Float {
		t.Fatal(k)
	}
	if k := classifyFixed([]uint64{7, 1000, 123456}, 4); k != Fixed32 {
		t.Fatal("enteros chicos como float son denormales:", k)
	}
	if k := classifyFixed([]uint64{7, uint64(uint32(0xffffffd6))}, 4); k != Sfixed32 {
		t.Fatal(k)
	}
}

func TestInferLenKindsRepeatedAndMap(t *testing.T) {
	sub := cat(vf(1, 7), lf(2, []byte("x")))
	entry := func(k string, v uint64) []byte { return lf(5, cat(lf(1, []byte(k)), vf(2, v))) }
	packed := cat(uv(3), uv(270), uv(86942))
	samples := [][]byte{
		cat(lf(1, []byte("hola mundo")), lf(2, sub), lf(3, packed), lf(4, []byte{0xde, 0xad, 0xbe, 0xef, 0x80}), entry("a", 1), entry("b", 2), vf(6, 1), vf(6, 2)),
		cat(lf(1, []byte("chau")), lf(2, cat(vf(1, 9))), lf(3, cat(uv(1))), lf(4, []byte{0xff, 0xfe, 0x80}), entry("c", 3), vf(6, 5)),
	}
	m, err := Infer("M", samples)
	if err != nil {
		t.Fatal(err)
	}
	if f := m.Field(1); f.Kind != String || f.Repeated {
		t.Fatalf("1: %+v", f)
	}
	if f := m.Field(2); f.Kind != Message || f.Message.Name != "MF2" || f.Message.Field(1).Kind != Int32 || f.Message.Field(2).Kind != String {
		t.Fatalf("2: %+v", f)
	}
	if f := m.Field(3); f.Kind != Int32 || !f.Repeated || f.Unpacked {
		t.Fatalf("3 empaquetado: %+v", f)
	}
	if f := m.Field(4); f.Kind != Bytes {
		t.Fatalf("4: %+v", f)
	}
	if f := m.Field(5); !f.IsMap() || f.MapKey != String || f.Kind != Int32 {
		t.Fatalf("5 map: %+v", f)
	}
	if f := m.Field(6); !f.Repeated || !f.Unpacked || f.Kind != Int32 {
		t.Fatalf("6 sin empaquetar: %+v", f)
	}
	paths := 0
	m.Walk(func(string, *Field) { paths++ })
	if paths != 8 {
		t.Fatal("campos recorridos:", paths)
	}
}

func TestExplicitDefaultsBecomeOptional(t *testing.T) {
	m, err := Infer("M", [][]byte{cat(vf(1, 0), lf(2, nil), lf(3, []byte("a"))), cat(vf(1, 4), lf(3, []byte{}))})
	if err != nil {
		t.Fatal(err)
	}
	if !m.Field(1).Optional || !m.Field(3).Optional {
		t.Fatalf("%+v %+v", m.Field(1), m.Field(3))
	}
	if f := m.Field(2); f.Kind != String || len(f.Notes) == 0 {
		t.Fatalf("siempre vacío: %+v", f)
	}
}

func TestPackedDoublesAndMixedWire(t *testing.T) {
	pd := func(xs ...float64) []byte {
		var b []byte
		for _, x := range xs {
			b = binary.LittleEndian.AppendUint64(b, math.Float64bits(x))
		}
		return b
	}
	m, err := Infer("M", [][]byte{cat(lf(1, pd(1.5, 2.25)), vf(2, 1), f64(3, math.Float64bits(-34.6))), cat(lf(1, pd(99.99)), f32(2, 3), f64(3, math.Float64bits(-58.4)))})
	if err != nil {
		t.Fatal(err)
	}
	if f := m.Field(1); f.Kind != Double || !f.Repeated {
		t.Fatalf("%+v", f)
	}
	if f := m.Field(2); len(f.Notes) == 0 {
		t.Fatal("tipos de cable mezclados tienen que quedar anotados")
	}
	if f := m.Field(3); f.Kind != Double || f.Repeated {
		t.Fatalf("%+v", f)
	}
}

func TestInferErrors(t *testing.T) {
	if _, err := Infer("M", nil); err == nil {
		t.Fatal("sin muestras")
	}
	if _, err := Infer("M", [][]byte{{0x08}}); err == nil {
		t.Fatal("muestra rota")
	}
}
