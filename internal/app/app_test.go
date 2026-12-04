package app

import (
	"errors"
	"testing"

	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/adapters/protofile"
)

type mem [][]byte

func (m mem) Samples() ([][]byte, error) {
	if m == nil {
		return nil, errors.New("vacío")
	}
	return m, nil
}

func TestRun(t *testing.T) {
	r, err := Run(mem{{0x08, 0x96, 0x01}, {0x08, 0x05, 0x12, 0x01, 'x'}}, DomainInferer{}, protofile.Emitter{}, "M", "")
	if err != nil || r.Samples != 2 || len(r.Mismatches) != 0 || len(r.Schema.Fields) != 2 || r.Proto == "" {
		t.Fatal(r, err)
	}
	if _, err := Run(mem(nil), DomainInferer{}, protofile.Emitter{}, "M", ""); err == nil {
		t.Fatal("fuente con error")
	}
	if _, err := Run(mem{{0x08}}, DomainInferer{}, protofile.Emitter{}, "M", ""); err == nil {
		t.Fatal("muestra rota")
	}
}
