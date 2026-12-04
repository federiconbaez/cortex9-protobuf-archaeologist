# CONTRATO — cortex9-protobuf-archaeologist (`pbarch`)

## Dolor
Tenés bytes protobuf (una captura de red, un blob en una base, un mensaje en una cola) y no tenés el `.proto`.
`protoc --decode_raw` muestra números de campo y valores crudos, pero no dice si un varint es `int64`, `bool`
o `sint32`, si un bloque LEN es un string, un submensaje o un `repeated int32` empaquetado, ni te da algo que
puedas compilar.

## Mecanismo
1. **Decodificación sin esquema (dominio):** parser del formato de cable (varint, I64, LEN, I32; los grupos
   deprecados se rechazan) que devuelve campos con número, tipo de cable y valor crudo.
2. **Inferencia estadística entre muestras (dominio):** para cada camino de campo se juntan las observaciones de
   todas las muestras y se elige el tipo con evidencia:
   - varint: extensión de signo de 10 bytes (int32/int64 negativos), rango (≥ 2³² → 64 bits, [2³¹, 2³²) sin
     negativos → uint32), {0, 1} → bool, valores ≥ 2⁶³ repartidos en todo el rango → uint64;
   - I64/I32: plausibilidad como `double`/`float` (exponente razonable) contra entero fijo, y signo;
   - LEN: string (UTF-8 válido e imprimible), submensaje (todas las muestras parsean y la estructura es
     consistente), empaquetado (longitudes múltiplo de 4/8 con floats plausibles, o secuencia de varints que
     consume todo), y si no, bytes;
   - repetición (el campo aparece más de una vez en una muestra), `map<k, v>` (submensaje repetido con solo los
     campos 1 y 2), `[packed = false]` y `optional` cuando aparecen valores por defecto explícitos.
3. **Emisión:** `.proto` (proto3) con nombres `f<N>` y notas (posible enum, ambigüedades).
4. **Re-decodificación:** se compila el `.proto` inferido a un descriptor, se decodifica cada muestra, se verifica
   que no queden campos desconocidos y se re-codifica: tiene que dar los mismos bytes.

## Puertos
- `SampleSource`: muestras desde archivos binarios, líneas hex/base64 o un stream con prefijo de longitud.
- `Inferer`: el dominio.
- `ProtoEmitter`: `.proto` de texto y descriptor compilado (para la re-decodificación).

## CLI
```
pbarch infer [-in dir|hex|b64|delimited] [-name Mensaje] [-json] [-o salida.proto] RUTA...
pbarch check [-in ...] [-name Mensaje] RUTA...       infiere y verifica la re-decodificación sin pérdida
pbarch raw   ARCHIVO                                  decodificación sin esquema de una muestra
```
Códigos: 0 ok; 1 `check` encontró muestras que no re-decodifican igual; 2 error de uso o de entrada.

## Aceptación
10 esquemas ocultos (definidos solo en el test de aceptación, con distribuciones de valores fijadas antes de
medir), 200 muestras cada uno: **≥ 90 % de los campos con el tipo correcto** (mismo valor decodificado en todas
las muestras que con el tipo real; se informa también la coincidencia exacta de tipo) y **re-decodificación sin
pérdida** en todas las muestras.
