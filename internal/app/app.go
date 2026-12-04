// Package app compone fuente de muestras, inferencia y emisión.
package app

import (
	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/domain/schema"
	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/ports"
)

// DomainInferer adapta schema.Infer al puerto.
type DomainInferer struct{}

// Infer implementa ports.Inferer.
func (DomainInferer) Infer(name string, samples [][]byte) (*schema.Msg, error) {
	return schema.Infer(name, samples)
}

// Result es un esquema inferido con su verificación.
type Result struct {
	Samples    int              `json:"samples"`
	Schema     *schema.Msg      `json:"schema"`
	Proto      string           `json:"proto"`
	Mismatches []ports.Mismatch `json:"mismatches"`
}

// Run lee las muestras, infiere el esquema, lo emite y verifica la re-decodificación.
func Run(src ports.SampleSource, inf ports.Inferer, em ports.ProtoEmitter, name, pkg string) (*Result, error) {
	ss, err := src.Samples()
	if err != nil {
		return nil, err
	}
	m, err := inf.Infer(name, ss)
	if err != nil {
		return nil, err
	}
	mism, err := em.Roundtrip(m, ss)
	if err != nil {
		return nil, err
	}
	if mism == nil {
		mism = []ports.Mismatch{}
	}
	return &Result{Samples: len(ss), Schema: m, Proto: em.Proto(m, pkg), Mismatches: mism}, nil
}
