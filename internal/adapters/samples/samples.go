// Package samples lee muestras de archivos: un mensaje por archivo, una muestra por línea (hex o base64) o un
// stream con prefijo de longitud varint (el formato de writeDelimitedTo).
package samples

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/domain/wire"
	"github.com/federiconbaez/cortex9-protobuf-archaeologist/internal/ports"
)

// Files es una fuente de muestras.
type Files struct {
	Format string // dir (por defecto), hex, b64 o delimited
	Paths  []string
}

var _ ports.SampleSource = Files{}

// Samples implementa ports.SampleSource.
func (s Files) Samples() ([][]byte, error) {
	if len(s.Paths) == 0 {
		return nil, fmt.Errorf("no hay rutas de muestras")
	}
	var files []string
	for _, p := range s.Paths {
		st, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !st.IsDir() {
			files = append(files, p)
			continue
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			return nil, err
		}
		var names []string
		for _, e := range entries {
			if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				names = append(names, filepath.Join(p, e.Name()))
			}
		}
		sort.Strings(names)
		files = append(files, names...)
	}
	var out [][]byte
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		got, err := s.decode(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		out = append(out, got...)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no se encontraron muestras")
	}
	return out, nil
}

func (s Files) decode(data []byte) ([][]byte, error) {
	switch s.Format {
	case "", "dir":
		return [][]byte{data}, nil
	case "hex", "b64":
		var out [][]byte
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
		line := 0
		for sc.Scan() {
			line++
			t := strings.TrimSpace(sc.Text())
			if t == "" || strings.HasPrefix(t, "#") {
				continue
			}
			var b []byte
			var err error
			if s.Format == "hex" {
				b, err = hex.DecodeString(strings.ReplaceAll(t, " ", ""))
			} else {
				b, err = base64.StdEncoding.DecodeString(t)
			}
			if err != nil {
				return nil, fmt.Errorf("línea %d: %w", line, err)
			}
			out = append(out, b)
		}
		return out, sc.Err()
	case "delimited":
		var out [][]byte
		for len(data) > 0 {
			l, n, err := wire.Uvarint(data)
			if err != nil {
				return nil, err
			}
			data = data[n:]
			if l > uint64(len(data)) {
				return nil, wire.ErrTruncated
			}
			out = append(out, data[:l])
			data = data[l:]
		}
		return out, nil
	}
	return nil, fmt.Errorf("formato desconocido %q (dir, hex, b64 o delimited)", s.Format)
}
