// Package schema es el esquema inferido: mensajes, campos y tipos de protobuf, y la inferencia estadística a
// partir de muestras decodificadas sin esquema. Es puro.
package schema

import "fmt"

// Kind es un tipo de campo de protobuf.
type Kind string

// Tipos.
const (
	Bool     Kind = "bool"
	Int32    Kind = "int32"
	Int64    Kind = "int64"
	Uint32   Kind = "uint32"
	Uint64   Kind = "uint64"
	Sint32   Kind = "sint32"
	Sint64   Kind = "sint64"
	Fixed32  Kind = "fixed32"
	Fixed64  Kind = "fixed64"
	Sfixed32 Kind = "sfixed32"
	Sfixed64 Kind = "sfixed64"
	Float    Kind = "float"
	Double   Kind = "double"
	String   Kind = "string"
	Bytes    Kind = "bytes"
	Message  Kind = "message"
	Enum     Kind = "enum" // solo en esquemas reales; la inferencia emite int32 con una nota
)

// Scalar dice si el tipo se puede empaquetar.
func (k Kind) Scalar() bool { return k != String && k != Bytes && k != Message }

// Field es un campo del esquema.
type Field struct {
	Num      int32    `json:"num"`
	Name     string   `json:"name"`
	Kind     Kind     `json:"kind"`
	Repeated bool     `json:"repeated,omitempty"`
	Unpacked bool     `json:"unpacked,omitempty"` // repeated escalar sin empaquetar en el cable
	Optional bool     `json:"optional,omitempty"` // presencia explícita: se vieron valores por defecto en el cable
	Message  *Msg     `json:"message,omitempty"`
	MapKey   Kind     `json:"map_key,omitempty"` // si no está vacío, es map<MapKey, Kind|Message>
	Notes    []string `json:"notes,omitempty"`
	Samples  int      `json:"samples"` // mensajes (de este tipo) en los que apareció
}

// IsMap dice si el campo es un map.
func (f *Field) IsMap() bool { return f.MapKey != "" }

// Msg es un mensaje.
type Msg struct {
	Name   string   `json:"name"`
	Fields []*Field `json:"fields"`
}

// Field busca un campo por número.
func (m *Msg) Field(num int32) *Field {
	for _, f := range m.Fields {
		if f.Num == num {
			return f
		}
	}
	return nil
}

// Walk recorre campos en profundidad con su camino ("3.1.2").
func (m *Msg) Walk(fn func(path string, f *Field)) {
	var rec func(prefix string, m *Msg)
	rec = func(prefix string, m *Msg) {
		for _, f := range m.Fields {
			p := fmt.Sprint(f.Num)
			if prefix != "" {
				p = prefix + "." + p
			}
			fn(p, f)
			if f.Message != nil {
				rec(p, f.Message)
			}
		}
	}
	rec("", m)
}
