// Command pbarch reconstruye un .proto aproximado a partir de muestras de bytes protobuf sin esquema.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/adapters/protofile"
	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/adapters/samples"
	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/app"
	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/domain/wire"
)

const usage = `uso:
  pbarch infer [-in dir|hex|b64|delimited] [-name Mensaje] [-package pkg] [-json] [-o salida.proto] RUTA...
  pbarch check [-in ...] [-name Mensaje] RUTA...
  pbarch raw   [-in ...] RUTA

infer escribe el .proto inferido (y avisa si alguna muestra no re-decodifica igual); check solo verifica;
raw muestra la primera muestra decodificada sin esquema.
RUTA es un archivo o un directorio (un mensaje por archivo con -in dir; una muestra por línea con hex o b64;
prefijo de longitud varint con delimited).
códigos: 0 ok, 1 hay muestras que no re-decodifican igual, 2 error de uso o de entrada
`

var errUsage = errors.New("uso")

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	var code int
	var err error
	switch args[0] {
	case "infer", "check":
		code, err = cmdInfer(args[0], args[1:], stdout, stderr)
	case "raw":
		err = cmdRaw(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	default:
		err = fmt.Errorf("subcomando desconocido %q", args[0])
	}
	if err != nil {
		if errors.Is(err, errUsage) {
			_, _ = fmt.Fprint(stderr, usage)
		} else {
			_, _ = fmt.Fprintln(stderr, "pbarch:", err)
		}
		return 2
	}
	return code
}

func cmdInfer(name string, args []string, stdout, stderr io.Writer) (int, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	in := fs.String("in", "dir", "formato de las muestras")
	msg := fs.String("name", "Mensaje", "nombre del mensaje raíz")
	pkg := fs.String("package", "", "package del .proto")
	asJSON := fs.Bool("json", false, "salida JSON (esquema, .proto y diferencias)")
	out := fs.String("o", "", "escribir el .proto en este archivo")
	if err := fs.Parse(args); err != nil || fs.NArg() == 0 {
		return 0, errUsage
	}
	r, err := app.Run(samples.Files{Format: *in, Paths: fs.Args()}, app.DomainInferer{}, protofile.Emitter{}, *msg, *pkg)
	if err != nil {
		return 0, err
	}
	switch {
	case *asJSON:
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(r)
	case name == "infer" && *out != "":
		if err := os.WriteFile(*out, []byte(r.Proto), 0o644); err != nil {
			return 0, err
		}
		_, _ = fmt.Fprintf(stdout, "%s escrito (%d muestras)\n", *out, r.Samples)
	case name == "infer":
		_, _ = fmt.Fprint(stdout, r.Proto)
	}
	if !*asJSON {
		ok := r.Samples - len(r.Mismatches)
		_, _ = fmt.Fprintf(stderr, "re-decodificación sin pérdida: %d de %d muestras\n", ok, r.Samples)
		for i, m := range r.Mismatches {
			if i == 5 {
				_, _ = fmt.Fprintf(stderr, "  … y %d más\n", len(r.Mismatches)-5)
				break
			}
			_, _ = fmt.Fprintf(stderr, "  muestra %d: %s\n", m.Sample, m.Reason)
		}
	}
	if len(r.Mismatches) > 0 {
		return 1, nil
	}
	return 0, nil
}

func cmdRaw(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("raw", flag.ContinueOnError)
	fs.SetOutput(stderr)
	in := fs.String("in", "dir", "formato de las muestras")
	if err := fs.Parse(args); err != nil || fs.NArg() != 1 {
		return errUsage
	}
	ss, err := samples.Files{Format: *in, Paths: fs.Args()}.Samples()
	if err != nil {
		return err
	}
	return dump(stdout, ss[0], 0)
}

func dump(w io.Writer, b []byte, depth int) error {
	fs, err := wire.Parse(b)
	if err != nil {
		return err
	}
	pad := strings.Repeat("  ", depth)
	for _, f := range fs {
		switch f.Wire {
		case wire.Len:
			if sub, err := wire.Parse(f.Bytes); err == nil && len(sub) > 0 && depth < 8 && !printable(f.Bytes) {
				_, _ = fmt.Fprintf(w, "%s%d: {\n", pad, f.Num)
				_ = dump(w, f.Bytes, depth+1)
				_, _ = fmt.Fprintf(w, "%s}\n", pad)
			} else if printable(f.Bytes) {
				_, _ = fmt.Fprintf(w, "%s%d: %q\n", pad, f.Num, f.Bytes)
			} else {
				_, _ = fmt.Fprintf(w, "%s%d: 0x%x (%d bytes)\n", pad, f.Num, f.Bytes, len(f.Bytes))
			}
		case wire.I32:
			_, _ = fmt.Fprintf(w, "%s%d: 0x%08x (i32)\n", pad, f.Num, f.Value)
		case wire.I64:
			_, _ = fmt.Fprintf(w, "%s%d: 0x%016x (i64)\n", pad, f.Num, f.Value)
		default:
			_, _ = fmt.Fprintf(w, "%s%d: %d\n", pad, f.Num, f.Value)
		}
	}
	return nil
}

func printable(b []byte) bool {
	for _, c := range b {
		if c < 0x20 && c != '\n' && c != '\t' || c == 0x7f {
			return false
		}
	}
	return len(b) > 0
}
