// Package protofile emite el esquema inferido como .proto (proto3) y como descriptor compilado, y verifica que
// cada muestra se decodifique sin campos desconocidos y se vuelva a codificar en los mismos bytes.
package protofile

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/domain/schema"
	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/ports"
)

// Emitter implementa ports.ProtoEmitter.
type Emitter struct{}

var _ ports.ProtoEmitter = Emitter{}

func scalarType(k schema.Kind) string {
	if k == schema.Message {
		return ""
	}
	return string(k)
}

// Proto escribe el .proto, con mensajes anidados declarados en el nivel superior y las notas como comentarios.
func (Emitter) Proto(m *schema.Msg, pkg string) string {
	var b strings.Builder
	b.WriteString("// Esquema inferido por pbarch a partir de muestras. Los nombres son f<número>.\n")
	b.WriteString("syntax = \"proto3\";\n\n")
	if pkg != "" {
		fmt.Fprintf(&b, "package %s;\n\n", pkg)
	}
	var msgs []*schema.Msg
	var collect func(*schema.Msg)
	collect = func(x *schema.Msg) {
		msgs = append(msgs, x)
		for _, f := range x.Fields {
			if f.Message != nil {
				collect(f.Message)
			}
		}
	}
	collect(m)
	for i, x := range msgs {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "message %s {\n", x.Name)
		for _, f := range x.Fields {
			for _, n := range f.Notes {
				fmt.Fprintf(&b, "  // %s\n", n)
			}
			typ := scalarType(f.Kind)
			if f.Message != nil {
				typ = f.Message.Name
			}
			opts := ""
			if f.Unpacked && f.Kind.Scalar() {
				opts = " [packed = false]"
			}
			fmt.Fprintf(&b, "  // presente en %d mensajes\n", f.Samples)
			switch {
			case f.IsMap():
				fmt.Fprintf(&b, "  map<%s, %s> %s = %d;\n", f.MapKey, typ, f.Name, f.Num)
			case f.Repeated:
				fmt.Fprintf(&b, "  repeated %s %s = %d%s;\n", typ, f.Name, f.Num, opts)
			case f.Optional:
				fmt.Fprintf(&b, "  optional %s %s = %d;\n", typ, f.Name, f.Num)
			default:
				fmt.Fprintf(&b, "  %s %s = %d;\n", typ, f.Name, f.Num)
			}
		}
		b.WriteString("}\n")
	}
	return b.String()
}

var kinds = map[schema.Kind]descriptorpb.FieldDescriptorProto_Type{
	schema.Bool: descriptorpb.FieldDescriptorProto_TYPE_BOOL, schema.Int32: descriptorpb.FieldDescriptorProto_TYPE_INT32,
	schema.Int64: descriptorpb.FieldDescriptorProto_TYPE_INT64, schema.Uint32: descriptorpb.FieldDescriptorProto_TYPE_UINT32,
	schema.Uint64: descriptorpb.FieldDescriptorProto_TYPE_UINT64, schema.Sint32: descriptorpb.FieldDescriptorProto_TYPE_SINT32,
	schema.Sint64: descriptorpb.FieldDescriptorProto_TYPE_SINT64, schema.Fixed32: descriptorpb.FieldDescriptorProto_TYPE_FIXED32,
	schema.Fixed64: descriptorpb.FieldDescriptorProto_TYPE_FIXED64, schema.Sfixed32: descriptorpb.FieldDescriptorProto_TYPE_SFIXED32,
	schema.Sfixed64: descriptorpb.FieldDescriptorProto_TYPE_SFIXED64, schema.Float: descriptorpb.FieldDescriptorProto_TYPE_FLOAT,
	schema.Double: descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, schema.String: descriptorpb.FieldDescriptorProto_TYPE_STRING,
	schema.Bytes: descriptorpb.FieldDescriptorProto_TYPE_BYTES, schema.Message: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE,
}

// Descriptor compila el esquema a un descriptor de mensaje (paquete "pbarch").
func Descriptor(m *schema.Msg) (protoreflect.MessageDescriptor, error) {
	const pkg = "pbarch"
	fd := &descriptorpb.FileDescriptorProto{Name: proto.String("pbarch_inferido.proto"), Package: proto.String(pkg), Syntax: proto.String("proto3")}
	var build func(x *schema.Msg) *descriptorpb.DescriptorProto
	build = func(x *schema.Msg) *descriptorpb.DescriptorProto {
		d := &descriptorpb.DescriptorProto{Name: proto.String(x.Name)}
		for _, f := range x.Fields {
			typ, ok := kinds[f.Kind]
			if !ok {
				typ = descriptorpb.FieldDescriptorProto_TYPE_INT32
			}
			fp := &descriptorpb.FieldDescriptorProto{Name: proto.String(f.Name), Number: proto.Int32(f.Num), Type: typ.Enum(),
				JsonName: proto.String(f.Name), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()}
			if f.Message != nil {
				fd.MessageType = append(fd.MessageType, build(f.Message))
				fp.TypeName = proto.String("." + pkg + "." + f.Message.Name)
			}
			switch {
			case f.IsMap():
				entry := &descriptorpb.DescriptorProto{
					Name:    proto.String(mapEntryName(f.Name)),
					Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
					Field: []*descriptorpb.FieldDescriptorProto{
						{Name: proto.String("key"), JsonName: proto.String("key"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: kinds[f.MapKey].Enum()},
						{Name: proto.String("value"), JsonName: proto.String("value"), Number: proto.Int32(2), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: typ.Enum(), TypeName: fp.TypeName},
					},
				}
				d.NestedType = append(d.NestedType, entry)
				fp.Type = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
				fp.TypeName = proto.String("." + pkg + "." + x.Name + "." + entry.GetName())
				fp.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
			case f.Repeated:
				fp.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
				if f.Unpacked && f.Kind.Scalar() {
					fp.Options = &descriptorpb.FieldOptions{Packed: proto.Bool(false)}
				}
			case f.Optional:
				fp.Proto3Optional = proto.Bool(true)
				fp.OneofIndex = proto.Int32(int32(len(d.OneofDecl)))
				d.OneofDecl = append(d.OneofDecl, &descriptorpb.OneofDescriptorProto{Name: proto.String("_" + f.Name)})
			}
			d.Field = append(d.Field, fp)
		}
		return d
	}
	fd.MessageType = append([]*descriptorpb.DescriptorProto{build(m)}, fd.MessageType...)
	file, err := protodesc.NewFile(fd, nil)
	if err != nil {
		return nil, fmt.Errorf("el esquema inferido no compila: %w", err)
	}
	return file.Messages().ByName(protoreflect.Name(m.Name)), nil
}

func mapEntryName(field string) string {
	return strings.ToUpper(field[:1]) + field[1:] + "Entry"
}

// Roundtrip decodifica cada muestra con el esquema, exige que no queden campos desconocidos y que al volver a
// codificar (determinista) salgan los mismos bytes.
func (Emitter) Roundtrip(m *schema.Msg, samples [][]byte) ([]ports.Mismatch, error) {
	md, err := Descriptor(m)
	if err != nil {
		return nil, err
	}
	var out []ports.Mismatch
	for i, s := range samples {
		msg := dynamicpb.NewMessage(md)
		if err := (proto.UnmarshalOptions{}).Unmarshal(s, msg); err != nil {
			out = append(out, ports.Mismatch{Sample: i + 1, Reason: "no decodifica: " + err.Error()})
			continue
		}
		if u := unknown(msg.ProtoReflect(), ""); len(u) > 0 {
			out = append(out, ports.Mismatch{Sample: i + 1, Reason: "campos desconocidos en " + strings.Join(u, ", ")})
			continue
		}
		re, err := proto.MarshalOptions{Deterministic: true}.Marshal(msg)
		if err != nil {
			out = append(out, ports.Mismatch{Sample: i + 1, Reason: "no re-codifica: " + err.Error()})
			continue
		}
		if !bytes.Equal(re, s) {
			out = append(out, ports.Mismatch{Sample: i + 1, Reason: fmt.Sprintf("re-codificada difiere (%d bytes contra %d)", len(re), len(s))})
		}
	}
	return out, nil
}

func unknown(m protoreflect.Message, path string) []string {
	var out []string
	if raw := m.GetUnknown(); len(raw) > 0 {
		for len(raw) > 0 {
			num, _, n := protowire.ConsumeField(raw)
			if n < 0 {
				break
			}
			out = append(out, strings.TrimPrefix(fmt.Sprintf("%s.%d", path, num), "."))
			raw = raw[n:]
		}
	}
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		p := strings.TrimPrefix(fmt.Sprintf("%s.%d", path, fd.Number()), ".")
		switch {
		case fd.IsMap():
			if fd.MapValue().Kind() == protoreflect.MessageKind {
				v.Map().Range(func(_ protoreflect.MapKey, mv protoreflect.Value) bool {
					out = append(out, unknown(mv.Message(), p)...)
					return true
				})
			}
		case fd.IsList() && fd.Kind() == protoreflect.MessageKind:
			for i := 0; i < v.List().Len(); i++ {
				out = append(out, unknown(v.List().Get(i).Message(), p)...)
			}
		case fd.Kind() == protoreflect.MessageKind:
			out = append(out, unknown(v.Message(), p)...)
		}
		return true
	})
	sort.Strings(out)
	return out
}
