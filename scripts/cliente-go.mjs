// Genera un cliente Go mínimo desde el OpenAPI de un proveedor: los tipos y una función que arma
// cada petición (método, ruta, parámetros y cuerpo). Lo usa scripts/codegen.mjs.
// La autenticación, los plazos y los reintentos no son parte del contrato: los agrega quien llama.

const INITIALISMS = { id: "ID", url: "URL", api: "API", http: "HTTP" };
const goName = name => name.replace(/([a-z0-9])([A-Z])/g, "$1_$2").split(/[^A-Za-z0-9]+/).filter(Boolean)
  .map(word => INITIALISMS[word.toLowerCase()] ?? word[0].toUpperCase() + word.slice(1)).join("");

/** Alinea columnas como gofmt, para que el archivo generado no cambie al formatearlo. */
const align = rows => rows.map(row => "\t" + row.map((cell, i) => i === row.length - 1 ? cell
  : cell.padEnd(Math.max(...rows.map(other => other[i].length)))).join(" "));

export function goClient(spec, { packageName, source, operations }) {
  const types = new Map();
  const imports = new Set(["context", "net/http", "strings"]);
  const resolve = ref => ref.split("/").slice(1).reduce((node, key) => node[key.replaceAll("~1", "/").replaceAll("~0", "~")], spec);
  const deref = node => node?.$ref ? resolve(node.$ref) : node;

  function goType(schema, name) {
    if (schema.$ref) {
      const target = goName(schema.$ref.split("/").pop());
      declare(target, resolve(schema.$ref));
      return target;
    }
    const kinds = [schema.type].flat();
    const kind = kinds.find(k => k !== "null");
    const nullable = kinds.includes("null") ? "*" : "";
    if (kind === "array") return "[]" + goType(schema.items, name + "Item");
    if (kind === "object" || schema.allOf) {
      if (!schema.properties && !schema.allOf) return "map[string]any";
      declare(name, schema);
      return nullable + name;
    }
    const scalar = { string: "string", integer: "int", number: "float64", boolean: "bool" }[kind];
    if (!scalar) throw new Error("Tipo sin soporte en " + name + ": " + JSON.stringify(schema));
    return nullable + scalar;
  }

  function fields(schema, name) {
    const merged = new Map();
    for (const part of (schema.allOf ?? [schema]).map(deref)) {
      if (part.allOf) for (const [key, field] of fields(part, name)) merged.set(key, field);
      for (const [key, property] of Object.entries(part.properties ?? {})) {
        merged.set(key, { type: goType(property, name + goName(key)), required: part.required?.includes(key) ?? false });
      }
    }
    return merged;
  }

  function declare(name, schema) {
    if (types.has(name)) return;
    types.set(name, null); // reserva el orden y corta referencias circulares
    if (schema.enum) {
      const rows = schema.enum.map(value => [name + goName(value), name, "= " + JSON.stringify(value)]);
      types.set(name, `type ${name} = string\n\nconst (\n${align(rows).join("\n")}\n)`);
      return;
    }
    const rows = [...fields(schema, name)].map(([key, field]) =>
      [goName(key), field.type, "`json:\"" + key + (field.required ? "" : ",omitempty") + "\"`"]);
    types.set(name, `type ${name} struct {\n${align(rows).join("\n")}\n}`);
  }

  const functions = operations.map(id => {
    const [path, method, operation] = Object.entries(spec.paths)
      .flatMap(([route, item]) => Object.entries(item).map(([verb, op]) => [route, verb.toUpperCase(), op]))
      .find(([, , op]) => op?.operationId === id) ?? [];
    if (!operation) throw new Error("El contrato ya no tiene la operación " + id);
    if (path.includes("{")) throw new Error("Parámetros de ruta sin soporte: " + path);
    const name = goName(id);
    const args = ["ctx context.Context", "server string"];
    const lines = [];
    const url = suffix => `strings.TrimRight(server, "/")+${JSON.stringify(path + suffix)}`;
    const body = deref(operation.requestBody)?.content["application/json"].schema;
    const query = (operation.parameters ?? []).map(deref).filter(parameter => parameter.in === "query");
    if (query.length) {
      imports.add("net/url");
      const rows = query.map(parameter => [goName(parameter.name), goType(parameter.schema, name + goName(parameter.name))]);
      types.set(name + "Params", `type ${name}Params struct {\n${align(rows).join("\n")}\n}`);
      args.push(`params ${name}Params`);
      lines.push("query := url.Values{}");
      query.forEach((parameter, i) => {
        const [field, type] = rows[i];
        if (type === "int") imports.add("strconv");
        const [empty, value] = type === "int" ? ["0", `strconv.Itoa(params.${field})`] : ['""', `params.${field}`];
        lines.push(`if params.${field} != ${empty} {`, `\tquery.Set(${JSON.stringify(parameter.name)}, ${value})`, "}");
      });
    }
    if (body) {
      imports.add("bytes").add("encoding/json");
      args.push("body " + goType(body, name + "Body"));
      lines.push("data, err := json.Marshal(body)", "if err != nil {", "\treturn nil, err", "}",
        `req, err := http.NewRequestWithContext(ctx, ${JSON.stringify(method)}, ${url("")}, bytes.NewReader(data))`,
        "if err != nil {", "\treturn nil, err", "}",
        'req.Header.Set("Content-Type", "application/json")', "return req, nil");
    } else {
      lines.push(`return http.NewRequestWithContext(ctx, ${JSON.stringify(method)}, ${query.length ? url("?") + "+query.Encode()" : url("")}, nil)`);
    }
    const success = Object.entries(operation.responses).find(([status]) => status.startsWith("2"));
    const answer = deref(success?.[1])?.content?.["application/json"]?.schema;
    const returns = answer ? `, que responde ${success[0]} con ${goType(answer, name + "Response")}` : "";
    return `// New${name}Request arma ${method} ${path}${returns}.\n` +
      `func New${name}Request(${args.join(", ")}) (*http.Request, error) {\n${lines.map(line => "\t" + line).join("\n")}\n}`;
  });

  return [
    `// Code generated by pnpm codegen. DO NOT EDIT.\n// Origen: ${source} (${spec.info.title} ${spec.info.version}).`,
    `package ${packageName}`,
    `import (\n${[...imports].sort().map(path => `\t"${path}"`).join("\n")}\n)`,
    ...types.values(),
    ...functions,
  ].join("\n\n") + "\n";
}
