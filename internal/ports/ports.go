// Package ports define de dónde salen las muestras y cómo se emite y verifica el esquema inferido.
package ports

import "github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/domain/schema"

// SampleSource lee muestras: cada una, los bytes de un mensaje completo.
type SampleSource interface {
	Samples() ([][]byte, error)
}

// Inferer deduce un esquema a partir de muestras.
type Inferer interface {
	Infer(name string, samples [][]byte) (*schema.Msg, error)
}

// Mismatch es una muestra que no re-decodifica igual con el esquema inferido.
type Mismatch struct {
	Sample int    `json:"sample"` // desde 1
	Reason string `json:"reason"`
}

// ProtoEmitter escribe el esquema como .proto y lo compila para verificar la re-decodificación.
type ProtoEmitter interface {
	Proto(m *schema.Msg, pkg string) string
	Roundtrip(m *schema.Msg, samples [][]byte) ([]Mismatch, error)
}
