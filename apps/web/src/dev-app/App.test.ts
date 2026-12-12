import { flushPromises, mount } from "@vue/test-utils"
import { afterEach, describe, expect, it, vi } from "vitest"
import App from "./App.vue"
import * as sessions from "@/shared/session.api"
import { ApiError } from "@/shared/http-client.api"

vi.mock("@/shared/session.api", { spy: true })

const session = () => ({
  correo: "lector@example.test",
  estado: "activo" as const,
  expira_en: new Date(Date.now() + 900_000).toISOString(),
  permisos: ["plantillas:leer"],
})
const view = () => mount(App, { global: { stubs: {
  TemplatesList: { props: ["canWrite"], methods: { refresh() {} }, template: '<section data-testid="list"><button v-if="canWrite">Editar</button></section>' },
  TemplateVersions: true, TemplateEditor: true,
} } })
afterEach(() => vi.resetAllMocks())

describe("entrada del navegador", () => {
  it("shows login on 401 and a successful read-only view until permissions are renewed", async () => {
    vi.mocked(sessions.current).mockRejectedValueOnce(new ApiError(401, "", ""))
    vi.mocked(sessions.login).mockResolvedValue(session())
    vi.mocked(sessions.renew).mockResolvedValue({ ...session(), permisos: ["plantillas:leer", "plantillas:operar"] })
    const app = view()
    await flushPromises()
    expect(app.get("form").text()).toContain("Iniciar sesión")
    await app.get("#correo").setValue("lector@example.test")
    await app.get("#contrasena").setValue("synthetic-input")
    await app.get("form").trigger("submit.prevent")
    await flushPromises()
    expect(app.find('[data-testid="list"]').exists()).toBe(true)
    expect(app.text()).not.toContain("Nueva plantilla")
    expect(app.text()).not.toContain("Editar")
    const renew = app.findAll("button").find((b) => b.text() === "Renovar sesión")!
    await renew.trigger("click")
    await flushPromises()
    expect(app.text()).toContain("Nueva plantilla")
    expect(app.text()).toContain("Editar")
    app.unmount()
  })

  it("applies denial for missing permission or inactive account even when logged in", async () => {
    vi.mocked(sessions.current).mockResolvedValue({ ...session(), permisos: [] })
    const app = view()
    await flushPromises()
    expect(app.text()).toContain("Acceso denegado")
    expect(app.find('[data-testid="list"]').exists()).toBe(false)
    const leave = app.findAll("button").find((b) => b.text() === "Cerrar sesión")!
    vi.mocked(sessions.logout).mockResolvedValue(undefined)
    await leave.trigger("click")
    await flushPromises()
    expect(app.get('[role="status"]').text()).toBe("Sesión cerrada.")
    expect(app.find("form").exists()).toBe(true)
    app.unmount()
  })

  it("clears the submitted password and displays a 429 without internal details", async () => {
    vi.mocked(sessions.current).mockRejectedValueOnce(new ApiError(401, "", ""))
    vi.mocked(sessions.login).mockRejectedValue(new ApiError(429, "", "ignored"))
    const app = view()
    await flushPromises()
    await app.get("#correo").setValue("lector@example.test")
    await app.get("#contrasena").setValue("synthetic-input")
    await app.get("form").trigger("submit.prevent")
    await flushPromises()
    expect(app.get('[role="alert"]').text()).toContain("15 minutos")
    expect(app.text()).not.toContain("ignored")
    expect(app.get<HTMLInputElement>("#contrasena").element.value).toBe("")
    app.unmount()
  })

  it("hides stale permissions when renewal cannot verify the new session", async () => {
    vi.mocked(sessions.current).mockResolvedValue({ ...session(), permisos: ["plantillas:leer", "plantillas:operar"] })
    vi.mocked(sessions.renew).mockRejectedValue(new ApiError(503, "", ""))
    const app = view()
    await flushPromises()
    expect(app.text()).toContain("Nueva plantilla")
    await app.findAll("button").find((b) => b.text() === "Renovar sesión")!.trigger("click")
    await flushPromises()
    expect(app.text()).not.toContain("Nueva plantilla")
    expect(app.get('[role="alert"]').text()).toContain("no está disponible")
    app.unmount()
  })

  it("offers recovery when Usuarios answers 503", async () => {
    vi.mocked(sessions.current).mockRejectedValueOnce(new ApiError(503, "", ""))
    const app = view()
    await flushPromises()
    expect(app.get('[role="alert"]').text()).toContain("no está disponible")
    expect(app.get("button").text()).toBe("Reintentar")
    app.unmount()
  })
})
