package samples

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFormats(t *testing.T) {
	dir := t.TempDir()
	w := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	hexf := w("s.hex", "# comentario\n0896 01\n\n120268 69\n")
	b64 := w("s.b64", "CJYB\nEgJoaQ==\n")
	delim := w("s.bin", "\x03\x08\x96\x01\x04\x12\x02hi")
	sub := filepath.Join(dir, "muestras")
	_ = os.Mkdir(sub, 0o755)
	_ = os.WriteFile(filepath.Join(sub, "b.pb"), []byte{0x12, 0x02, 'h', 'i'}, 0o644)
	_ = os.WriteFile(filepath.Join(sub, "a.pb"), []byte{0x08, 0x96, 0x01}, 0o644)
	_ = os.WriteFile(filepath.Join(sub, ".oculto"), []byte{0xff}, 0o644)
	for format, paths := range map[string][]string{"hex": {hexf}, "b64": {b64}, "delimited": {delim}, "dir": {sub}} {
		ss, err := Files{Format: format, Paths: paths}.Samples()
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if len(ss) != 2 || string(ss[0]) != "\x08\x96\x01" || string(ss[1]) != "\x12\x02hi" {
			t.Fatalf("%s: %q", format, ss)
		}
	}
}

func TestErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.hex")
	_ = os.WriteFile(bad, []byte("zz\n"), 0o644)
	trunc := filepath.Join(dir, "t.bin")
	_ = os.WriteFile(trunc, []byte{0x09, 0x01}, 0o644)
	empty := filepath.Join(dir, "vacio")
	_ = os.Mkdir(empty, 0o755)
	cases := []Files{{Format: "hex", Paths: []string{bad}}, {Format: "delimited", Paths: []string{trunc}}, {Paths: []string{empty}},
		{Paths: nil}, {Format: "xml", Paths: []string{bad}}, {Paths: []string{filepath.Join(dir, "no")}}}
	for _, c := range cases {
		if _, err := c.Samples(); err == nil {
			t.Fatalf("%+v debería fallar", c)
		}
	}
}
