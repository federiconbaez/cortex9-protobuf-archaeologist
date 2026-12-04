package acceptance

import (
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

// TestWriteExample regenera examples/pedido.hex (50 muestras del esquema oculto Pedido, semilla fija) cuando se
// corre con PBARCH_WRITE_EXAMPLE=1. Sin la variable, verifica que el archivo commiteado coincida.
func TestWriteExample(t *testing.T) {
	spec := schemas[1]
	ss := samples(spec, descriptorOf(spec), 50, 42)
	var b strings.Builder
	b.WriteString("# 50 mensajes Pedido codificados (uno por línea, hex). El esquema no está en este archivo.\n")
	for _, s := range ss {
		b.WriteString(hex.EncodeToString(s) + "\n")
	}
	const path = "../../examples/pedido.hex"
	if os.Getenv("PBARCH_WRITE_EXAMPLE") == "1" {
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != b.String() {
		t.Fatalf("examples/pedido.hex no coincide con el generador (PBARCH_WRITE_EXAMPLE=1 para regenerarlo): %v", err)
	}
}
