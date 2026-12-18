// Reemplaza el alias "@/..." por rutas relativas en las declaraciones de dist-lib/types,
// para que el consumidor de @pingeso-civil/plantillas-ui no necesite configurar el alias.
import { readdir, readFile, writeFile } from "node:fs/promises"
import { dirname, join, relative } from "node:path"
import { fileURLToPath } from "node:url"

const root = fileURLToPath(new URL("../dist-lib/types/", import.meta.url))

async function* files(dir) {
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) yield* files(path)
    else if (entry.name.endsWith(".d.ts")) yield path
  }
}

let changed = 0
for await (const file of files(root)) {
  const text = await readFile(file, "utf8")
  const fixed = text.replace(/(["'])@\/([^"']+)\1/g, (_, quote, target) => {
    let path = relative(dirname(file), join(root, target)).replaceAll("\\", "/")
    if (!path.startsWith(".")) path = "./" + path
    return quote + path + quote
  })
  if (fixed !== text) {
    await writeFile(file, fixed)
    changed++
  }
}
console.log(`Declaraciones con alias resueltos: ${changed}`)
