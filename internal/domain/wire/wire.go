// Package wire decodifica el formato de cable de protobuf sin esquema. Es puro.
package wire

import (
	"errors"
	"fmt"
)

// Type es el tipo de cable.
type Type uint8

// Tipos de cable (los grupos, 3 y 4, están deprecados y se rechazan).
const (
	Varint Type = 0
	I64    Type = 1
	Len    Type = 2
	I32    Type = 5
)

func (t Type) String() string {
	switch t {
	case Varint:
		return "varint"
	case I64:
		return "i64"
	case Len:
		return "len"
	case I32:
		return "i32"
	}
	return fmt.Sprintf("wire%d", uint8(t))
}

// Field es un campo decodificado sin esquema.
type Field struct {
	Num   int32
	Wire  Type
	Value uint64 // varint, i64 o i32
	Bytes []byte // len
}

// MaxField es el número de campo más alto permitido.
const MaxField = 1<<29 - 1

// Errores.
var (
	ErrTruncated = errors.New("mensaje truncado")
	ErrOverflow  = errors.New("varint de más de 10 bytes")
)

// Uvarint lee un varint y devuelve el valor y cuántos bytes ocupó.
func Uvarint(b []byte) (uint64, int, error) {
	var v uint64
	for i := 0; i < len(b); i++ {
		if i == 10 {
			return 0, 0, ErrOverflow
		}
		c := b[i]
		if i == 9 && c > 1 {
			return 0, 0, ErrOverflow
		}
		v |= uint64(c&0x7f) << (7 * uint(i))
		if c < 0x80 {
			return v, i + 1, nil
		}
	}
	return 0, 0, ErrTruncated
}

// Parse decodifica un mensaje completo. Falla si sobra o falta algún byte, si un número de campo es inválido o si
// aparece un tipo de cable desconocido o un grupo.
func Parse(b []byte) ([]Field, error) {
	var out []Field
	for len(b) > 0 {
		key, n, err := Uvarint(b)
		if err != nil {
			return nil, err
		}
		b = b[n:]
		num, wt := key>>3, Type(key&7)
		if num == 0 || num > MaxField {
			return nil, fmt.Errorf("número de campo inválido %d", num)
		}
		f := Field{Num: int32(num), Wire: wt}
		switch wt {
		case Varint:
			if f.Value, n, err = Uvarint(b); err != nil {
				return nil, err
			}
			b = b[n:]
		case I64:
			if len(b) < 8 {
				return nil, ErrTruncated
			}
			for i := 7; i >= 0; i-- {
				f.Value = f.Value<<8 | uint64(b[i])
			}
			b = b[8:]
		case I32:
			if len(b) < 4 {
				return nil, ErrTruncated
			}
			for i := 3; i >= 0; i-- {
				f.Value = f.Value<<8 | uint64(b[i])
			}
			b = b[4:]
		case Len:
			l, n, err := Uvarint(b)
			if err != nil {
				return nil, err
			}
			b = b[n:]
			if l > uint64(len(b)) {
				return nil, ErrTruncated
			}
			f.Bytes = b[:l]
			b = b[l:]
		default:
			return nil, fmt.Errorf("tipo de cable %d no soportado", wt)
		}
		out = append(out, f)
	}
	return out, nil
}

// Varints decodifica una secuencia empaquetada de varints; falla si no consume todo.
func Varints(b []byte) ([]uint64, error) {
	var out []uint64
	for len(b) > 0 {
		v, n, err := Uvarint(b)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		b = b[n:]
	}
	return out, nil
}

// Fixed decodifica una secuencia empaquetada de enteros little-endian de size bytes (4 u 8).
func Fixed(b []byte, size int) ([]uint64, bool) {
	if len(b)%size != 0 {
		return nil, false
	}
	out := make([]uint64, 0, len(b)/size)
	for i := 0; i < len(b); i += size {
		var v uint64
		for j := size - 1; j >= 0; j-- {
			v = v<<8 | uint64(b[i+j])
		}
		out = append(out, v)
	}
	return out, true
}
