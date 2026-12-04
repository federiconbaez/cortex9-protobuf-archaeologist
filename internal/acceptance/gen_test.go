package acceptance

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

var words = strings.Fields("mate yerba asado tango subte colectivo kiosco bondi factura medialuna dulce leche " +
	"alfajor empanada vereda esquina balcón patio terraza lluvia sol viento río puerto barrio plaza")

func mapValueKind(dist string) string {
	if dist == "count" {
		return "int32"
	}
	return "string"
}

var protoTypes = map[string]descriptorpb.FieldDescriptorProto_Type{
	"bool": descriptorpb.FieldDescriptorProto_TYPE_BOOL, "int32": descriptorpb.FieldDescriptorProto_TYPE_INT32,
	"int64": descriptorpb.FieldDescriptorProto_TYPE_INT64, "uint32": descriptorpb.FieldDescriptorProto_TYPE_UINT32,
	"uint64": descriptorpb.FieldDescriptorProto_TYPE_UINT64, "sint32": descriptorpb.FieldDescriptorProto_TYPE_SINT32,
	"sint64": descriptorpb.FieldDescriptorProto_TYPE_SINT64, "fixed32": descriptorpb.FieldDescriptorProto_TYPE_FIXED32,
	"fixed64": descriptorpb.FieldDescriptorProto_TYPE_FIXED64, "sfixed32": descriptorpb.FieldDescriptorProto_TYPE_SFIXED32,
	"sfixed64": descriptorpb.FieldDescriptorProto_TYPE_SFIXED64, "float": descriptorpb.FieldDescriptorProto_TYPE_FLOAT,
	"double": descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, "string": descriptorpb.FieldDescriptorProto_TYPE_STRING,
	"bytes": descriptorpb.FieldDescriptorProto_TYPE_BYTES, "message": descriptorpb.FieldDescriptorProto_TYPE_MESSAGE,
	"enum": descriptorpb.FieldDescriptorProto_TYPE_ENUM,
}

// descriptorOf compila un esquema oculto.
func descriptorOf(m *mspec) protoreflect.MessageDescriptor {
	const pkg = "oculto"
	fd := &descriptorpb.FileDescriptorProto{Name: proto.String(m.name + ".proto"), Package: proto.String(pkg), Syntax: proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{{Name: proto.String("Estado"), Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("E0"), Number: proto.Int32(0)}, {Name: proto.String("E1"), Number: proto.Int32(1)},
			{Name: proto.String("E2"), Number: proto.Int32(2)}, {Name: proto.String("E3"), Number: proto.Int32(3)},
			{Name: proto.String("E4"), Number: proto.Int32(4)}}}}}
	seen := map[string]bool{}
	var build func(x *mspec) *descriptorpb.DescriptorProto
	build = func(x *mspec) *descriptorpb.DescriptorProto {
		d := &descriptorpb.DescriptorProto{Name: proto.String(x.name)}
		for _, f := range x.fields {
			name := fmt.Sprintf("c%d", f.num)
			fp := &descriptorpb.FieldDescriptorProto{Name: proto.String(name), JsonName: proto.String(name), Number: proto.Int32(f.num),
				Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: protoTypes[f.kind].Enum()}
			switch f.kind {
			case "enum":
				fp.TypeName = proto.String("." + pkg + ".Estado")
			case "message":
				fp.TypeName = proto.String("." + pkg + "." + f.sub.name)
				if !seen[f.sub.name] {
					seen[f.sub.name] = true
					fd.MessageType = append(fd.MessageType, build(f.sub))
				}
			case "map":
				entry := fmt.Sprintf("C%dEntry", f.num)
				d.NestedType = append(d.NestedType, &descriptorpb.DescriptorProto{Name: proto.String(entry),
					Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
					Field: []*descriptorpb.FieldDescriptorProto{
						{Name: proto.String("key"), JsonName: proto.String("key"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: protoTypes[f.key].Enum()},
						{Name: proto.String("value"), JsonName: proto.String("value"), Number: proto.Int32(2), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: protoTypes[mapValueKind(f.dist)].Enum()},
					}})
				fp.Type = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
				fp.TypeName = proto.String("." + pkg + "." + x.name + "." + entry)
			}
			if f.label == "repeated" || f.label == "map" {
				fp.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
			}
			d.Field = append(d.Field, fp)
		}
		return d
	}
	fd.MessageType = append([]*descriptorpb.DescriptorProto{build(m)}, fd.MessageType...)
	file, err := protodesc.NewFile(fd, nil)
	if err != nil {
		panic(err)
	}
	return file.Messages().ByName(protoreflect.Name(m.name))
}

func between(r *rand.Rand, lo, hi float64) float64 { return lo + r.Float64()*(hi-lo) }

func text(r *rand.Rand, n int) string {
	ws := make([]string, n)
	for i := range ws {
		ws[i] = words[r.IntN(len(words))]
	}
	return strings.Join(ws, " ")
}

// value genera un valor según la distribución (fijada antes de medir).
func value(r *rand.Rand, kind, dist string) protoreflect.Value {
	switch dist {
	case "id64":
		return protoreflect.ValueOfInt64(int64(between(r, 1e6, 1e15)))
	case "ts_ms":
		return protoreflect.ValueOfInt64(int64(between(r, 1.6e12, 1.8e12)))
	case "ts_s":
		return protoreflect.ValueOfInt64(int64(between(r, 1.6e9, 1.8e9)))
	case "money":
		return protoreflect.ValueOfInt64(int64(between(r, -5e6, 5e7)))
	case "count":
		return protoreflect.ValueOfInt32(int32(r.ExpFloat64() * 20))
	case "offset":
		return protoreflect.ValueOfInt32(int32(between(r, -1000, 1000)))
	case "delta":
		return protoreflect.ValueOfInt32(int32(between(r, -500, 500)))
	case "delta64":
		return protoreflect.ValueOfInt64(int64(between(r, -1e9, 1e9)))
	case "u32small":
		return protoreflect.ValueOfUint32(uint32(r.IntN(100000)))
	case "u32big":
		return protoreflect.ValueOfUint32(r.Uint32())
	case "mode":
		return protoreflect.ValueOfUint32([]uint32{0o644, 0o755, 0o600, 0o700}[r.IntN(4)])
	case "size":
		return protoreflect.ValueOfUint64(uint64(math.Exp(between(r, 3, 25))))
	case "hash64":
		return protoreflect.ValueOfUint64(r.Uint64())
	case "hash32":
		return protoreflect.ValueOfUint32(r.Uint32())
	case "sfix":
		return protoreflect.ValueOfInt32(int32(between(r, -1e6, 1e6)))
	case "sfix64":
		return protoreflect.ValueOfInt64(int64(between(r, -1e12, 1e12)))
	case "flag":
		return protoreflect.ValueOfBool(r.IntN(2) == 1)
	case "enum":
		return protoreflect.ValueOfEnum(protoreflect.EnumNumber(r.IntN(5)))
	case "price":
		return protoreflect.ValueOfFloat64(math.Round(between(r, 0.5, 1e4)*100) / 100)
	case "lat":
		return protoreflect.ValueOfFloat64(between(r, -90, 90))
	case "lon":
		return protoreflect.ValueOfFloat64(between(r, -180, 180))
	case "ratio64":
		return protoreflect.ValueOfFloat64(r.Float64())
	case "temp":
		return protoreflect.ValueOfFloat32(float32(20 + r.NormFloat64()*10))
	case "ratio":
		return protoreflect.ValueOfFloat32(r.Float32())
	case "word", "sku", "currency", "mime":
		switch dist {
		case "sku":
			return protoreflect.ValueOfString(fmt.Sprintf("SKU-%05d", r.IntN(99999)))
		case "currency":
			return protoreflect.ValueOfString([]string{"ARS", "USD", "EUR", "UYU", "BRL"}[r.IntN(5)])
		case "mime":
			return protoreflect.ValueOfString([]string{"image/png", "image/jpeg", "application/pdf", "text/plain"}[r.IntN(4)])
		}
		return protoreflect.ValueOfString(words[r.IntN(len(words))])
	case "name":
		return protoreflect.ValueOfString(strings.ToUpper(text(r, 2)[:1]) + text(r, 2)[1:])
	case "text":
		return protoreflect.ValueOfString(text(r, 3+r.IntN(12)) + ".")
	case "email":
		return protoreflect.ValueOfString(fmt.Sprintf("%s%d@example.com", words[r.IntN(len(words))], r.IntN(1000)))
	case "url":
		return protoreflect.ValueOfString(fmt.Sprintf("https://cdn.example.com/%s/%d.png", words[r.IntN(len(words))], r.IntN(1e6)))
	case "path":
		return protoreflect.ValueOfString("/srv/" + strings.ReplaceAll(text(r, 1+r.IntN(4)), " ", "/") + ".dat")
	case "uuid":
		return protoreflect.ValueOfString(fmt.Sprintf("%08x-%04x-4%03x-a%03x-%012x", r.Uint32(), r.IntN(1<<16), r.IntN(1<<12), r.IntN(1<<12), r.Uint64()>>16))
	case "blob16", "blob32":
		n := 16
		if dist == "blob32" {
			n = 32
		}
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(r.IntN(256))
		}
		return protoreflect.ValueOfBytes(b)
	}
	panic("distribución desconocida " + dist + " para " + kind)
}

// fill completa un mensaje con valores aleatorios. Proto3 no codifica los valores por defecto.
func fill(r *rand.Rand, m protoreflect.Message, spec *mspec) {
	fields := m.Descriptor().Fields()
	for _, f := range spec.fields {
		fd := fields.ByNumber(protoreflect.FieldNumber(f.num))
		if r.Float64() < 0.15 {
			continue
		}
		switch {
		case f.label == "map":
			mp := m.Mutable(fd).Map()
			for i := r.IntN(5); i > 0; i-- {
				var k protoreflect.MapKey
				if f.key == "string" {
					k = protoreflect.ValueOfString(words[r.IntN(len(words))]).MapKey()
				} else {
					k = protoreflect.ValueOfInt64(int64(between(r, 1, 1e12))).MapKey()
				}
				mp.Set(k, value(r, mapValueKind(f.dist), f.dist))
			}
		case f.label == "repeated":
			l := m.Mutable(fd).List()
			for i := r.IntN(6); i > 0; i-- {
				if f.kind == "message" {
					e := l.NewElement()
					fill(r, e.Message(), f.sub)
					l.Append(e)
				} else {
					l.Append(value(r, f.kind, f.dist))
				}
			}
		case f.kind == "message":
			fill(r, m.Mutable(fd).Message(), f.sub)
		default:
			m.Set(fd, value(r, f.kind, f.dist))
		}
	}
}

// samples genera n mensajes codificados (deterministas) con una semilla fija.
func samples(spec *mspec, md protoreflect.MessageDescriptor, n int, seed uint64) [][]byte {
	r := rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))
	out := make([][]byte, 0, n)
	for len(out) < n {
		m := dynamicpb.NewMessage(md)
		fill(r, m, spec)
		b, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
		if err != nil {
			panic(err)
		}
		if len(b) > 0 {
			out = append(out, b)
		}
	}
	return out
}
