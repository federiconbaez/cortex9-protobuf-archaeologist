#!/usr/bin/env bash
# Demo de aceptación: .proto inferido de 50 mensajes sin esquema y medición sobre 10 esquemas ocultos
# (criterio: ≥ 90 % de campos con el tipo correcto y re-decodificación sin pérdida).
set -euo pipefail
bin="$(realpath "${1:?uso: demo.sh BIN}")"
cd "$(dirname "$0")/.."
echo "## pbarch raw (primera muestra, sin esquema)"
"$bin" raw -in hex examples/pedido.hex | head -12
echo
echo "## pbarch infer -in hex -name Pedido examples/pedido.hex"
"$bin" infer -in hex -name Pedido examples/pedido.hex
echo
echo "## aceptación: 10 esquemas ocultos, 200 muestras cada uno"
go test -count=1 -v -run TestHiddenSchemas ./internal/acceptance/ | tee /tmp/pbarch-acceptance.txt | grep -E 'campos|diferencias|RESULTADO|^(--- |ok|FAIL)'
grep -q '^ok' /tmp/pbarch-acceptance.txt
