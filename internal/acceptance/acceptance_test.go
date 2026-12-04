// Package acceptance mide la inferencia sobre 10 esquemas ocultos: tipo correcto por campo (mismo valor
// decodificado que con el tipo real en 200 muestras nuevas, que la inferencia no vio) y re-decodificación sin
// pérdida de las muestras usadas.
package acceptance

import (
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/adapters/protofile"
	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/domain/schema"
)

const perSchema = 200

func canon(fd protoreflect.FieldDescriptor, v protoreflect.Value) string {
	switch fd.Kind() {
	case protoreflect.BoolKind:
		if v.Bool() {
			return "1"
		}
		return "0"
	case protoreflect.EnumKind:
		return fmt.Sprint(int64(v.Enum()))
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind, protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return fmt.Sprint(v.Int())
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return fmt.Sprint(v.Uint())
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		return fmt.Sprint(v.Float())
	case protoreflect.StringKind:
		return hex.EncodeToString([]byte(v.String()))
	case protoreflect.BytesKind:
		return hex.EncodeToString(v.Bytes())
	}
	return "?"
}

// flatten junta los valores hoja por camino de números de campo.
func flatten(m protoreflect.Message, prefix string, out map[string][]string) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		p := fmt.Sprint(fd.Number())
		if prefix != "" {
			p = prefix + "." + p
		}
		switch {
		case fd.IsMap():
			var kv []string
			v.Map().Range(func(k protoreflect.MapKey, mv protoreflect.Value) bool {
				kv = append(kv, canon(fd.MapKey(), k.Value())+"="+canon(fd.MapValue(), mv))
				return true
			})
			sort.Strings(kv)
			out[p+"{}"] = append(out[p+"{}"], kv...)
		case fd.IsList():
			for i := 0; i < v.List().Len(); i++ {
				if fd.Kind() == protoreflect.MessageKind {
					flatten(v.List().Get(i).Message(), p, out)
					out[p+"#"] = append(out[p+"#"], "m")
				} else {
					out[p] = append(out[p], canon(fd, v.List().Get(i)))
				}
			}
		case fd.Kind() == protoreflect.MessageKind:
			out[p+"#"] = append(out[p+"#"], "m")
			flatten(v.Message(), p, out)
		default:
			out[p] = append(out[p], canon(fd, v))
		}
		return true
	})
}

type truthField struct {
	path, kind string
	repeated   bool
	isMap      bool
	key        string
	leaf       string // clave en flatten
}

func truthFields(m *mspec, prefix string) []truthField {
	var out []truthField
	for _, f := range m.fields {
		p := fmt.Sprint(f.num)
		if prefix != "" {
			p = prefix + "." + p
		}
		tf := truthField{path: p, kind: f.kind, repeated: f.label != "", isMap: f.label == "map", key: f.key, leaf: p}
		switch {
		case tf.isMap:
			tf.kind, tf.leaf = mapValueKind(f.dist), p+"{}"
		case f.kind == "message":
			tf.leaf = p + "#"
		}
		out = append(out, tf)
		if f.kind == "message" {
			out = append(out, truthFields(f.sub, p)...)
		}
	}
	return out
}

func inferredAt(m *schema.Msg, path string) *schema.Field {
	var found *schema.Field
	m.Walk(func(p string, f *schema.Field) {
		if p == path {
			found = f
		}
	})
	return found
}

func strictMatch(t truthField, f *schema.Field) bool {
	if f == nil || f.Repeated != t.repeated && !f.IsMap() || f.IsMap() != t.isMap {
		return false
	}
	if t.isMap && string(f.MapKey) != t.key {
		return false
	}
	want := t.kind
	if want == "enum" {
		want = "int32" // los nombres del enum no están en el cable
	}
	return string(f.Kind) == want
}

type score struct{ fields, value, strict, lossless, samples, heldLossless, held int }

func measure(t *testing.T, n int, verbose bool) score {
	t.Helper()
	totalFields, valueOK, strictOK, lossless, totalSamples, heldOK, held := 0, 0, 0, 0, 0, 0, 0
	confusion := map[string]int{}
	for i, spec := range schemas {
		truth := descriptorOf(spec)
		ss := samples(spec, truth, n, uint64(1000+i))
		inferred, err := schema.Infer(spec.name, ss)
		if err != nil {
			t.Fatalf("%s: %v", spec.name, err)
		}
		mism, err := protofile.Emitter{}.Roundtrip(inferred, ss)
		if err != nil {
			t.Fatalf("%s: %v\n%s", spec.name, err, protofile.Emitter{}.Proto(inferred, ""))
		}
		lossless += len(ss) - len(mism)
		totalSamples += len(ss)
		for _, m := range mism[:min(3, len(mism))] {
			t.Logf("%s: muestra %d: %s", spec.name, m.Sample, m.Reason)
		}
		// Los tipos se evalúan sobre muestras nuevas, que la inferencia no vio.
		ev := samples(spec, truth, perSchema, uint64(9000+i))
		heldMism, err := protofile.Emitter{}.Roundtrip(inferred, ev)
		if err != nil {
			t.Fatal(err)
		}
		heldOK += len(ev) - len(heldMism)
		held += len(ev)
		md, err := protofile.Descriptor(inferred)
		if err != nil {
			t.Fatal(err)
		}
		truthVals := make([]map[string][]string, len(ev))
		infVals := make([]map[string][]string, len(ev))
		for j, s := range ev {
			a, b := dynamicpb.NewMessage(truth), dynamicpb.NewMessage(md)
			if err := proto.Unmarshal(s, a); err != nil {
				t.Fatal(err)
			}
			_ = proto.Unmarshal(s, b)
			truthVals[j], infVals[j] = map[string][]string{}, map[string][]string{}
			flatten(a, "", truthVals[j])
			flatten(b, "", infVals[j])
		}
		okS, okV := 0, 0
		var wrong []string
		fields := truthFields(spec, "")
		for _, tf := range fields {
			f := inferredAt(inferred, tf.path)
			strict := strictMatch(tf, f)
			equal := f != nil && (f.Repeated || f.IsMap()) == tf.repeated
			for j := range ev {
				if strings.Join(truthVals[j][tf.leaf], ",") != strings.Join(infVals[j][tf.leaf], ",") {
					equal = false
					break
				}
			}
			if strict {
				okS++
			}
			if equal {
				okV++
			}
			got := "ausente"
			if f != nil {
				got = string(f.Kind)
				if f.IsMap() {
					got = "map<" + string(f.MapKey) + "," + got + ">"
				} else if f.Repeated {
					got = "repeated " + got
				}
			}
			want := tf.kind
			if tf.isMap {
				want = "map<" + tf.key + "," + want + ">"
			} else if tf.repeated {
				want = "repeated " + want
			}
			if !strict {
				confusion[want+" → "+got]++
			}
			if !equal {
				wrong = append(wrong, fmt.Sprintf("%s (%s → %s)", tf.path, want, got))
			}
		}
		totalFields += len(fields)
		valueOK += okV
		strictOK += okS
		if !verbose {
			continue
		}
		t.Logf("%-14s campos %2d  tipo correcto %2d  tipo exacto %2d  sin pérdida %d/%d  %s", spec.name, len(fields), okV, okS,
			len(ss)-len(mism), len(ss), strings.Join(wrong, "; "))
	}
	if verbose {
		var conf []string
		for k, v := range confusion {
			conf = append(conf, fmt.Sprintf("%s ×%d", k, v))
		}
		sort.Strings(conf)
		t.Logf("diferencias de tipo exacto: %s", strings.Join(conf, "; "))
	}
	return score{totalFields, valueOK, strictOK, lossless, totalSamples, heldOK, held}
}

func pct(a, b int) float64 { return 100 * float64(a) / float64(b) }

func TestHiddenSchemas(t *testing.T) {
	s := measure(t, perSchema, true)
	t.Logf("RESULTADO tipo correcto %d/%d (%.1f %%), tipo exacto %d/%d (%.1f %%), sin pérdida %d/%d; en muestras nuevas sin pérdida %d/%d",
		s.value, s.fields, pct(s.value, s.fields), s.strict, s.fields, pct(s.strict, s.fields), s.lossless, s.samples, s.heldLossless, s.held)
	if pct(s.value, s.fields) < 90 {
		t.Errorf("tipo correcto %.1f %% < 90 %%", pct(s.value, s.fields))
	}
	if s.lossless != s.samples {
		t.Errorf("re-decodificación con pérdida en %d muestras", s.samples-s.lossless)
	}
}

// TestSampleSizeSensitivity informa (sin criterio) cómo cae la precisión con menos muestras por esquema.
func TestSampleSizeSensitivity(t *testing.T) {
	for _, n := range []int{3, 10, 30, 100} {
		s := measure(t, n, false)
		t.Logf("SENSIBILIDAD %3d muestras: tipo correcto %.1f %%, exacto %.1f %%, sin pérdida %d/%d, en muestras nuevas %d/%d", n,
			pct(s.value, s.fields), pct(s.strict, s.fields), s.lossless, s.samples, s.heldLossless, s.held)
	}
}
