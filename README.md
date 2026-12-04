# pbarch — arqueología de protobuf: un `.proto` a partir de bytes

Tenés bytes protobuf (una captura de red, un blob en una base, un mensaje en Kafka) y no tenés el `.proto`.
`protoc --decode_raw` te muestra números de campo y valores crudos, pero no te dice si el varint es `int64`,
`bool` o `uint32`, si un bloque es un string, un submensaje o un `repeated double` empaquetado, ni te da algo que
puedas compilar. `pbarch` mira **muchas muestras a la vez**, decide el tipo de cada campo con la evidencia que
deja el cable y te devuelve un `.proto` que compila y **re-decodifica tus muestras byte por byte**.

```
$ pbarch infer -in hex -name Pedido examples/pedido.hex
syntax = "proto3";

message Pedido {
  // presente en 43 mensajes
  int64 f1 = 1;
  // presente en 35 mensajes
  repeated PedidoF3 f3 = 3;
  // presente en 46 mensajes
  double f4 = 4;
  // posible enum: valores 1, 2, 3, 4
  // presente en 32 mensajes
  int32 f5 = 5;
  string f6 = 6;
  PedidoF7 f7 = 7;
  ...
}

message PedidoF3 {
  string f1 = 1;
  int32 f2 = 2;
  double f3 = 3;
  bool f4 = 4;
}
re-decodificación sin pérdida: 50 de 50 muestras
```

## Instalación

```
go install github.com/federiconbaez/cortex9-protobuf-archaeologist/cmd/pbarch@latest
```

## Uso

```
pbarch infer [-in dir|hex|b64|delimited] [-name Mensaje] [-package pkg] [-json] [-o salida.proto] RUTA...
pbarch check [-in ...] [-name Mensaje] RUTA...     solo verifica la re-decodificación
pbarch raw   [-in ...] RUTA                         la primera muestra, sin esquema
```

Entradas: un mensaje por archivo (`dir`, el valor por defecto: RUTA puede ser un directorio), una muestra por
línea en hex o base64, o un stream con prefijo de longitud varint (`writeDelimitedTo`). `-json` devuelve el
esquema inferido como árbol, el `.proto` y las muestras que no re-decodifican.

Códigos: **0** ok, **1** alguna muestra no re-decodifica igual con el esquema inferido, **2** error.

## Cómo decide

Cada camino de campo (`3.2` = campo 2 del submensaje en el campo 3) junta sus observaciones de **todas** las
muestras:

| cable | decisión |
|---|---|
| varint | negativo con extensión de signo a 10 bytes que entra en 32 bits → `int32`; si no entra → `int64`; valores ≥ 2⁶³ repartidos en los 64 bits → `uint64` (hash); solo {0, 1} → `bool`; ≥ 2³² → `int64`; en [2³¹, 2³²) sin negativos → `uint32`; si no, `int32` (con nota de posible enum si hay pocos valores chicos) |
| I64 / I32 | ≥ 90 % de los valores plausibles como flotante (0 o magnitud entre 1e-12 y 1e15 para `double`, 1e-6 y 1e9 para `float`) → flotante. Si no, entero fijo: con signo si los negativos son chicos (`sfixed`), sin signo si no (`fixed`) |
| LEN | UTF-8 válido e imprimible en todas → `string`; si todas parsean como mensaje con estructura consistente (cada número de campo con un único tipo de cable, números plausibles) → submensaje, inferido recursivamente; longitudes múltiplo de 8/4 con flotantes plausibles → `repeated double/float` empaquetado; secuencia de varints que consume todo → `repeated` entero empaquetado; si no, `bytes` |

Además: un campo que aparece más de una vez en un mensaje es `repeated` (`[packed = false]` si los escalares
vienen sueltos); un submensaje repetido con solo los campos 1 (clave escalar o string) y 2 es un `map<k, v>`; un
valor por defecto explícito en el cable (un 0 o un string vacío, que proto3 no escribe) vuelve el campo
`optional` para que la re-codificación lo conserve.

**Verificación.** El esquema se compila a un descriptor (`protodesc`), cada muestra se decodifica con
`dynamicpb`, se exige que no quede ningún campo desconocido (a ninguna profundidad) y que la re-codificación
determinista dé exactamente los mismos bytes. Si el tipo inferido truncara un valor (`int32` donde hacía falta
`int64`) o leyera mal un string, la muestra no pasa.

## Resultados medidos (`make demo`, en cada CI)

10 esquemas ocultos, definidos solo en el test de aceptación con distribuciones de valores fijadas antes de medir
(ids y timestamps, conteos, deltas con signo, hashes, precios, coordenadas, lecturas de sensores, textos, UUIDs,
blobs, enums, submensajes, repetidos, empaquetados y maps): 93 campos en total. La inferencia usa 200 muestras
por esquema; **el tipo se evalúa sobre otras 200 muestras que la inferencia no vio**.

| | resultado |
|---|---|
| **tipo correcto** (decodifica los mismos valores que el tipo real en las muestras nuevas) | **91 de 93 (97,8 %)** |
| tipo exacto (el mismo nombre de tipo) | 84 de 93 (90,3 %) |
| re-decodificación sin pérdida, muestras usadas | **2000 de 2000** |
| re-decodificación sin pérdida, muestras nuevas | 2000 de 2000 |

Los dos campos mal tipados son los dos `sint32`/`sint64` (zigzag): `sint` y `int` positivos chicos son
**indistinguibles en el cable** (un delta de −3 se ve igual que un conteo de 5), así que `pbarch` elige `int32` y
los valores salen distintos. Las otras 7 diferencias de nombre son equivalentes en valor: `uint32` chico como
`int32`, `int64` cuyos valores entran en 32 bits, `uint64` por debajo de 2⁶³ como `int64`. Los enums se cuentan
como `int32` (los nombres no viajan en el cable).

Sensibilidad a la cantidad de muestras (mismo criterio, tipo evaluado en 200 muestras nuevas):

| muestras por esquema | tipo correcto | sin pérdida en muestras nuevas |
|---|---|---|
| 3 | 84,9 % | 1611 de 2000 |
| 10 | 97,8 % | 2000 de 2000 |
| 30 | 97,8 % | 2000 de 2000 |
| 100 | 97,8 % | 2000 de 2000 |

Con 3 muestras faltan campos (no aparecieron) y algunos rangos no se ven (un `int64` que en esas tres muestras
entraba en 32 bits).

## Límites

- `sint32`/`sint64` no se detectan (ver arriba). Si sabés que un campo es zigzag, cambialo a mano.
- Los nombres son `f<N>` y los enums quedan como `int32` con una nota.
- Un `repeated` entero empaquetado cuyos valores son todos ASCII imprimible (32–126) se confunde con un string.
- Un `bytes` cuyo contenido casualmente es un mensaje protobuf válido y consistente en todas las muestras se
  infiere como submensaje (y re-decodifica bien, que es lo que importa para leerlo).
- Grupos (proto2, deprecados) no se soportan. Las extensiones aparecen como campos comunes.
- El orden de los campos en la re-codificación es por número: muestras escritas por codificadores que no ordenan
  pueden dar otros bytes aunque el contenido sea el mismo.

## Arquitectura

```
                     ┌────────────── internal/domain (puro) ──────────────┐
 muestras ──────────▶│ wire.Parse → schema.Infer (estadística por camino) │──▶ esquema
 ports.SampleSource  └─────────────────────────────────────────────────────┘
 adapters/samples                                   ports.ProtoEmitter
 (dir, hex, b64, delimited)                         adapters/protofile (.proto, descriptor, dynamicpb)
 internal/app: Run        cmd/pbarch: infer, check, raw, -json, códigos 0/1/2
```

`scripts/check-hexagonal.sh` verifica en CI que el dominio no importe E/S, puertos ni adaptadores.

## Desarrollo

```
make lint   # gofmt, go vet, capas, golangci-lint
make test   # go test -race -short ./...
make demo   # raw, infer sobre examples/pedido.hex y la aceptación con la tabla por esquema
```
