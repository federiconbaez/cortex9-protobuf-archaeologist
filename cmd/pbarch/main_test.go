package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cli(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

const example = "../../examples/pedido.hex"

func TestInferExample(t *testing.T) {
	code, out, errs := cli("infer", "-in", "hex", "-name", "Pedido", example)
	if code != 0 || !strings.Contains(out, "message Pedido {") || !strings.Contains(errs, "sin pérdida: 50 de 50") {
		t.Fatalf("%d\n%s\n%s", code, out, errs)
	}
	for _, want := range []string{"int64 f1 = 1;", "repeated PedidoF3 f3 = 3;", "message PedidoF3 {", "double f3 = 3;", "posible enum"} {
		if !strings.Contains(out, want) {
			t.Fatalf("falta %q en\n%s", want, out)
		}
	}
	path := filepath.Join(t.TempDir(), "p.proto")
	if code, out, _ := cli("infer", "-in", "hex", "-o", path, example); code != 0 || !strings.Contains(out, "escrito") {
		t.Fatal(code, out)
	}
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), "syntax") {
		t.Fatal("archivo")
	}
	code, out, _ = cli("check", "-in", "hex", "-json", example)
	var r struct{ Samples int }
	if err := json.Unmarshal([]byte(out), &r); err != nil || code != 0 || r.Samples != 50 {
		t.Fatal(code, err)
	}
}

func TestRawAndErrors(t *testing.T) {
	code, out, _ := cli("raw", "-in", "hex", example)
	if code != 0 || !strings.Contains(out, "1: ") || !strings.Contains(out, "3: {") {
		t.Fatalf("%d %s", code, out)
	}
	for _, args := range [][]string{{}, {"nada"}, {"infer"}, {"raw"}, {"infer", "-in", "xml", example}, {"infer", "/no/existe"}} {
		if code, _, _ := cli(args...); code != 2 {
			t.Fatalf("%v: %d", args, code)
		}
	}
	if code, out, _ := cli("--help"); code != 0 || !strings.Contains(out, "pbarch check") {
		t.Fatal("ayuda")
	}
}

func TestCheckFailsOnLossyInput(t *testing.T) {
	// campo 1 como varint en una muestra y como string en otra: el esquema elige uno y la otra pierde.
	p := filepath.Join(t.TempDir(), "mix.hex")
	_ = os.WriteFile(p, []byte("0801\n0a0161\n0a0162\n"), 0o644)
	if code, _, errs := cli("check", "-in", "hex", p); code != 1 || !strings.Contains(errs, "muestra 1") {
		t.Fatal(code, errs)
	}
}
