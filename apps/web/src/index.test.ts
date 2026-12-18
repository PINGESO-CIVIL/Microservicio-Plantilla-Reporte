import { flushPromises, mount } from "@vue/test-utils"
import { afterEach, describe, expect, it, vi } from "vitest"
import { TemplatesList, type ApiContext } from "./index"

afterEach(() => vi.unstubAllGlobals())

const plantilla = {
  id: "11111111-1111-4111-8111-111111111111",
  propietario_id: "22222222-2222-4222-8222-222222222222",
  autor_id: "22222222-2222-4222-8222-222222222222",
  numero: 1,
  version_actual: 1,
  nombre: "Resumen de documentos",
  descripcion: "",
  contenido: { titulo: "Resumen" },
  activo: true,
  created_at: "2026-12-17T12:00:00Z",
  updated_at: "2026-12-17T12:00:00Z",
}

describe("@pingeso-civil/plantillas-ui", () => {
  it("monta el listado en un consumidor con su propia URL base y sin estado global", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(
      JSON.stringify({ data: [plantilla], pagination: { page: 1, limit: 10, total: 1 } }), { status: 200 }))
    vi.stubGlobal("fetch", fetchMock)
    const context: ApiContext = { baseUrl: "/plantillas-proxy" }

    const wrapper = mount(TemplatesList, { props: { context, canWrite: false } })
    await flushPromises()

    expect(fetchMock.mock.calls[0]?.[0]).toBe("/plantillas-proxy/api/v1/plantillas?page=1&limit=10")
    expect(wrapper.text()).toContain("Resumen de documentos")
  })

  it("avisa al consumidor cuando la sesión no es válida", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 401 })))
    const onUnauthorized = vi.fn()

    mount(TemplatesList, { props: { context: { baseUrl: "", onUnauthorized }, canWrite: false } })
    await flushPromises()

    expect(onUnauthorized).toHaveBeenCalledOnce()
  })
})
