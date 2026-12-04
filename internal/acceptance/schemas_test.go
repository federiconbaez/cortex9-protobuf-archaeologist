package acceptance

// Los 10 esquemas ocultos y las distribuciones de valores. Se fijaron antes de medir y la inferencia no los ve:
// solo recibe los bytes codificados.

type fspec struct {
	num   int32
	kind  string // tipo proto, "message" o "enum"
	label string // "", "repeated" o "map"
	key   string // tipo de la clave si es map
	dist  string // distribución de valores (ver gen.go)
	sub   *mspec
}

type mspec struct {
	name   string
	fields []fspec
}

var item = &mspec{"Item", []fspec{
	{num: 1, kind: "string", dist: "sku"},
	{num: 2, kind: "int32", dist: "count"},
	{num: 3, kind: "double", dist: "price"},
	{num: 4, kind: "bool", dist: "flag"},
}}

var geo = &mspec{"Geo", []fspec{
	{num: 1, kind: "double", dist: "lat"},
	{num: 2, kind: "double", dist: "lon"},
	{num: 3, kind: "float", dist: "ratio"},
}}

var schemas = []*mspec{
	{"Usuario", []fspec{
		{num: 1, kind: "int64", dist: "id64"},
		{num: 2, kind: "string", dist: "email"},
		{num: 3, kind: "string", dist: "name"},
		{num: 4, kind: "bool", dist: "flag"},
		{num: 5, kind: "enum", dist: "enum"},
		{num: 6, kind: "int64", dist: "ts_ms"},
		{num: 7, kind: "string", label: "repeated", dist: "word"},
		{num: 9, kind: "bytes", dist: "blob32"},
	}},
	{"Pedido", []fspec{
		{num: 1, kind: "int64", dist: "id64"},
		{num: 2, kind: "int64", dist: "id64"},
		{num: 3, kind: "message", label: "repeated", sub: item},
		{num: 4, kind: "double", dist: "price"},
		{num: 5, kind: "enum", dist: "enum"},
		{num: 6, kind: "string", dist: "text"},
		{num: 7, kind: "message", sub: geo},
		{num: 8, kind: "uint32", dist: "u32small"},
	}},
	{"LecturaSensor", []fspec{
		{num: 1, kind: "fixed32", dist: "hash32"},
		{num: 2, kind: "float", dist: "temp"},
		{num: 3, kind: "float", dist: "ratio"},
		{num: 4, kind: "sint32", dist: "delta"},
		{num: 5, kind: "int64", dist: "ts_ms"},
		{num: 6, kind: "float", label: "repeated", dist: "temp"},
		{num: 7, kind: "int32", dist: "offset"},
	}},
	{"EventoLog", []fspec{
		{num: 1, kind: "int64", dist: "ts_ms"},
		{num: 2, kind: "enum", dist: "enum"},
		{num: 3, kind: "string", dist: "text"},
		{num: 4, kind: "string", dist: "word"},
		{num: 5, kind: "map", key: "string", label: "map", dist: "word"},
		{num: 6, kind: "bytes", dist: "blob16"},
		{num: 7, kind: "uint64", dist: "hash64"},
		{num: 8, kind: "int32", dist: "count"},
	}},
	{"Transaccion", []fspec{
		{num: 1, kind: "string", dist: "uuid"},
		{num: 2, kind: "int64", dist: "money"},
		{num: 3, kind: "string", dist: "currency"},
		{num: 4, kind: "fixed64", dist: "hash64"},
		{num: 5, kind: "bool", dist: "flag"},
		{num: 6, kind: "sfixed64", dist: "sfix64"},
		{num: 7, kind: "int64", dist: "ts_ms"},
		{num: 8, kind: "string", dist: "name"},
	}},
	{"MensajeChat", []fspec{
		{num: 1, kind: "int64", dist: "id64"},
		{num: 2, kind: "int64", dist: "id64"},
		{num: 3, kind: "string", dist: "text"},
		{num: 4, kind: "int64", label: "repeated", dist: "id64"},
		{num: 5, kind: "bool", dist: "flag"},
		{num: 6, kind: "message", sub: &mspec{"Adjunto", []fspec{
			{num: 1, kind: "string", dist: "url"},
			{num: 2, kind: "uint64", dist: "size"},
			{num: 3, kind: "string", dist: "mime"},
		}}},
		{num: 7, kind: "enum", dist: "enum"},
	}},
	{"Archivo", []fspec{
		{num: 1, kind: "string", dist: "path"},
		{num: 2, kind: "uint64", dist: "size"},
		{num: 3, kind: "bytes", dist: "blob32"},
		{num: 4, kind: "int64", dist: "ts_s"},
		{num: 5, kind: "uint32", dist: "mode"},
		{num: 6, kind: "string", label: "repeated", dist: "word"},
		{num: 7, kind: "bool", dist: "flag"},
	}},
	{"Metricas", []fspec{
		{num: 1, kind: "string", dist: "word"},
		{num: 2, kind: "int32", label: "repeated", dist: "count"},
		{num: 3, kind: "double", label: "repeated", dist: "price"},
		{num: 4, kind: "int64", dist: "ts_ms"},
		{num: 5, kind: "sint64", dist: "delta64"},
		{num: 6, kind: "map", key: "string", label: "map", dist: "count", sub: nil},
		{num: 7, kind: "uint32", dist: "u32big"},
	}},
	{"Ubicacion", []fspec{
		{num: 1, kind: "message", sub: geo},
		{num: 2, kind: "message", label: "repeated", sub: geo},
		{num: 3, kind: "float", dist: "ratio"},
		{num: 4, kind: "int64", dist: "ts_ms"},
		{num: 5, kind: "string", dist: "name"},
		{num: 6, kind: "sfixed32", dist: "sfix"},
		{num: 7, kind: "int32", dist: "offset"},
	}},
	{"Config", []fspec{
		{num: 1, kind: "string", dist: "word"},
		{num: 2, kind: "map", key: "string", label: "map", dist: "text"},
		{num: 3, kind: "map", key: "int64", label: "map", dist: "word"},
		{num: 4, kind: "int32", dist: "count"},
		{num: 5, kind: "bool", dist: "flag"},
		{num: 6, kind: "enum", dist: "enum"},
		{num: 7, kind: "message", sub: &mspec{"Limites", []fspec{
			{num: 1, kind: "int32", dist: "count"},
			{num: 2, kind: "double", dist: "ratio64"},
			{num: 3, kind: "uint64", dist: "size"},
		}}},
	}},
}
