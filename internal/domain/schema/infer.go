package schema

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/domain/wire"
)

// Infer deduce el esquema de un mensaje a partir de muestras (cada una, un mensaje completo).
func Infer(name string, samples [][]byte) (*Msg, error) {
	if len(samples) == 0 {
		return nil, fmt.Errorf("no hay muestras")
	}
	parsed := make([][]wire.Field, len(samples))
	for i, s := range samples {
		fs, err := wire.Parse(s)
		if err != nil {
			return nil, fmt.Errorf("muestra %d: %w", i+1, err)
		}
		parsed[i] = fs
	}
	return inferMsg(name, parsed), nil
}

type obs struct {
	wires    map[wire.Type]int
	maxCount int // apariciones máximas en una muestra
	samples  int
	varints  []uint64
	i64      []uint64
	i32      []uint64
	lens     [][]byte
}

func inferMsg(name string, parsed [][]wire.Field) *Msg {
	by := map[int32]*obs{}
	for _, fs := range parsed {
		count := map[int32]int{}
		for _, f := range fs {
			o := by[f.Num]
			if o == nil {
				o = &obs{wires: map[wire.Type]int{}}
				by[f.Num] = o
			}
			o.wires[f.Wire]++
			count[f.Num]++
			switch f.Wire {
			case wire.Varint:
				o.varints = append(o.varints, f.Value)
			case wire.I64:
				o.i64 = append(o.i64, f.Value)
			case wire.I32:
				o.i32 = append(o.i32, f.Value)
			case wire.Len:
				o.lens = append(o.lens, f.Bytes)
			}
		}
		for num, c := range count {
			o := by[num]
			o.samples++
			if c > o.maxCount {
				o.maxCount = c
			}
		}
	}
	nums := make([]int32, 0, len(by))
	for n := range by {
		nums = append(nums, n)
	}
	sort.Slice(nums, func(i, j int) bool { return nums[i] < nums[j] })
	m := &Msg{Name: name}
	for _, n := range nums {
		m.Fields = append(m.Fields, inferField(name, n, by[n]))
	}
	return m
}

func dominant(o *obs) wire.Type {
	best, bestN := wire.Len, -1
	for _, t := range []wire.Type{wire.Len, wire.Varint, wire.I64, wire.I32} {
		if o.wires[t] > bestN {
			best, bestN = t, o.wires[t]
		}
	}
	return best
}

func inferField(parent string, num int32, o *obs) *Field {
	f := &Field{Num: num, Name: fmt.Sprintf("f%d", num), Samples: o.samples, Repeated: o.maxCount > 1}
	if len(o.wires) > 1 {
		var ws []string
		for t := range o.wires {
			ws = append(ws, t.String())
		}
		sort.Strings(ws)
		f.Notes = append(f.Notes, "tipos de cable mezclados: "+strings.Join(ws, ", "))
	}
	switch dominant(o) {
	case wire.Varint:
		f.Kind, f.Notes = classifyVarints(o.varints, f.Notes)
		f.Unpacked = f.Repeated
		f.Optional = !f.Repeated && hasZero(o.varints)
	case wire.I64:
		f.Kind = classifyFixed(o.i64, 8)
		f.Unpacked = f.Repeated
		f.Optional = !f.Repeated && hasZero(o.i64)
	case wire.I32:
		f.Kind = classifyFixed(o.i32, 4)
		f.Unpacked = f.Repeated
		f.Optional = !f.Repeated && hasZero(o.i32)
	case wire.Len:
		inferLen(parent, f, o.lens)
	}
	return f
}

func hasZero(vs []uint64) bool {
	for _, v := range vs {
		if v == 0 {
			return true
		}
	}
	return false
}

// classifyVarints elige el tipo entero que decodifica los valores observados sin perder información, con la
// evidencia que deja el cable: la extensión de signo de los negativos y el rango.
func classifyVarints(vs []uint64, notes []string) (Kind, []string) {
	var maxPos uint64
	neg, negMin := 0, int64(0)
	for _, v := range vs {
		if v >= 1<<63 {
			neg++
			if int64(v) < negMin {
				negMin = int64(v)
			}
		} else if v > maxPos {
			maxPos = v
		}
	}
	switch {
	case neg > 0 && negMin >= math.MinInt32 && maxPos <= math.MaxInt32:
		return Int32, notes
	case neg > 0 && negMin >= -(1<<53):
		return Int64, notes
	case neg > 0:
		return Uint64, append(notes, "valores repartidos en los 64 bits: uint64 (podría ser un hash)")
	case maxPos <= 1:
		return Bool, notes
	case maxPos >= 1<<32:
		return Int64, notes
	case maxPos >= 1<<31:
		return Uint32, notes
	}
	distinct := map[uint64]bool{}
	for _, v := range vs {
		distinct[v] = true
	}
	if len(vs) >= 10 && len(distinct) <= 8 && maxPos < 32 {
		var ds []string
		for v := range distinct {
			ds = append(ds, fmt.Sprint(v))
		}
		sort.Slice(ds, func(i, j int) bool { return len(ds[i]) < len(ds[j]) || len(ds[i]) == len(ds[j]) && ds[i] < ds[j] })
		notes = append(notes, "posible enum: valores "+strings.Join(ds, ", "))
	}
	return Int32, notes
}

func plausibleFloat(v uint64, size int) bool {
	var x float64
	lo, hi := 1e-12, 1e15
	if size == 4 {
		x = float64(math.Float32frombits(uint32(v)))
		lo, hi = 1e-6, 1e9
	} else {
		x = math.Float64frombits(v)
	}
	if x == 0 {
		return true
	}
	a := math.Abs(x)
	return !math.IsNaN(x) && a >= lo && a <= hi
}

// classifyFixed decide entre flotante y entero fijo (con o sin signo) por la plausibilidad de los valores.
func classifyFixed(vs []uint64, size int) Kind {
	ok := 0
	for _, v := range vs {
		if plausibleFloat(v, size) {
			ok++
		}
	}
	if float64(ok) >= 0.9*float64(len(vs)) {
		if size == 4 {
			return Float
		}
		return Double
	}
	signBit, smallNeg := uint64(1)<<(8*size-1), int64(1)<<(8*size-11)
	neg, allSmall := 0, true
	for _, v := range vs {
		if v&signBit != 0 {
			neg++
			s := int64(v)
			if size == 4 {
				s = int64(int32(uint32(v)))
			}
			if -s > smallNeg {
				allSmall = false
			}
		}
	}
	switch {
	case size == 4 && neg > 0 && allSmall:
		return Sfixed32
	case size == 4:
		return Fixed32
	case neg > 0 && allSmall:
		return Sfixed64
	}
	return Fixed64
}

func isText(b []byte) bool {
	if !utf8.Valid(b) {
		return false
	}
	total, good := 0, 0
	for _, r := range string(b) {
		total++
		if unicode.IsPrint(r) || r == '\n' || r == '\t' || r == '\r' {
			good++
		}
	}
	return float64(good) >= 0.97*float64(total)
}

// asMessages intenta leer cada bloque como un mensaje con estructura consistente: todos parsean, cada número de
// campo tiene un solo tipo de cable y los números son plausibles para un esquema escrito a mano.
func asMessages(lens [][]byte) ([][]wire.Field, bool) {
	out := make([][]wire.Field, 0, len(lens))
	wireOf := map[int32]wire.Type{}
	for _, b := range lens {
		fs, err := wire.Parse(b)
		if err != nil {
			return nil, false
		}
		for _, f := range fs {
			if f.Num > 10000 {
				return nil, false
			}
			if w, ok := wireOf[f.Num]; ok && w != f.Wire {
				return nil, false
			}
			wireOf[f.Num] = f.Wire
		}
		out = append(out, fs)
	}
	return out, true
}

func inferLen(parent string, f *Field, lens [][]byte) {
	var nonEmpty [][]byte
	for _, b := range lens {
		if len(b) > 0 {
			nonEmpty = append(nonEmpty, b)
		}
	}
	if len(nonEmpty) == 0 {
		f.Kind = String
		f.Notes = append(f.Notes, "siempre vacío: string o bytes")
		return
	}
	text := true
	for _, b := range nonEmpty {
		if !isText(b) {
			text = false
			break
		}
	}
	empties := len(lens) - len(nonEmpty)
	if text {
		f.Kind = String
		f.Optional = !f.Repeated && empties > 0
		return
	}
	if parsed, ok := asMessages(lens); ok {
		f.Kind = Message
		f.Message = inferMsg(parent+"F"+fmt.Sprint(f.Num), parsed)
		maybeMap(f)
		return
	}
	if !f.Repeated {
		if k, ok := packedFixed(nonEmpty); ok {
			f.Kind, f.Repeated = k, true
			return
		}
		if vs, ok := packedVarints(nonEmpty); ok {
			f.Kind, f.Notes = classifyVarints(vs, f.Notes)
			f.Repeated = true
			return
		}
	}
	f.Kind = Bytes
	f.Optional = !f.Repeated && empties > 0
}

func packedFixed(lens [][]byte) (Kind, bool) {
	for _, size := range []int{8, 4} {
		var all []uint64
		ok := true
		for _, b := range lens {
			vs, fits := wire.Fixed(b, size)
			if !fits {
				ok = false
				break
			}
			all = append(all, vs...)
		}
		if !ok {
			continue
		}
		if k := classifyFixed(all, size); k == Double || k == Float {
			return k, true
		}
	}
	return "", false
}

func packedVarints(lens [][]byte) ([]uint64, bool) {
	var all []uint64
	for _, b := range lens {
		vs, err := wire.Varints(b)
		if err != nil {
			return nil, false
		}
		all = append(all, vs...)
	}
	return all, true
}

// maybeMap convierte un submensaje repetido con solo los campos 1 (clave escalar o string) y 2 en un map.
func maybeMap(f *Field) {
	m := f.Message
	if !f.Repeated || len(m.Fields) == 0 || len(m.Fields) > 2 {
		return
	}
	key, val := m.Field(1), m.Field(2)
	if key == nil || val == nil || len(m.Fields) != 2 || key.Repeated || val.Repeated {
		return
	}
	switch key.Kind {
	case Float, Double, Bytes, Message:
		return
	}
	f.MapKey = key.Kind
	f.Kind = val.Kind
	f.Message = val.Message
	f.Notes = append(f.Notes, val.Notes...)
}
