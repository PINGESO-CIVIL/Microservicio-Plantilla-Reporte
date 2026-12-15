import { afterEach, describe, expect, it, vi } from "vitest"
import { ApiError } from "./http-client.api"
import { current, login, logout, renew, sessionError } from "./session.api"

const expires = "2030-01-01T00:00:00Z"
const account = { correo: "lector@example.test", estado: "activo", expira_en: expires, permisos: ["plantillas:leer"] }
const json = (value: unknown, status = 200) => new Response(JSON.stringify(value), { status })

afterEach(() => vi.unstubAllGlobals())

describe("sesión canónica de Usuarios", () => {
  it("posts credentials to the exact route and keeps only non-token user fields", async () => {
    const f = vi.fn().mockResolvedValueOnce(json({ ...account, campo_inesperado: "ignorado" }))
    vi.stubGlobal("fetch", f)
    const session = await login(account.correo, "synthetic-input")
    expect(session).toEqual(account)
    const [path, options] = f.mock.calls[0]!
    expect(path).toBe("/api/sesiones")
    expect(options).toMatchObject({ method: "POST", credentials: "same-origin", cache: "no-store" })
    expect(JSON.parse(options.body)).toEqual({ correo: account.correo, contrasena: "synthetic-input" })
  })

  it("re-reads the account after renewal to refresh permissions and state", async () => {
    const changed = { ...account, permisos: ["plantillas:leer", "plantillas:operar"] }
    const f = vi.fn()
      .mockResolvedValueOnce(json({ expira_en: expires }))
      .mockResolvedValueOnce(json(changed))
    vi.stubGlobal("fetch", f)
    expect(await renew()).toEqual(changed)
    expect(f.mock.calls.map(([path, options]) => [path, options.method])).toEqual([
      ["/api/sesiones/actual/renovacion", "POST"],
      ["/api/sesiones/actual", "GET"],
    ])
  })

  it("does not fetch another user after a refused renewal", async () => {
    const f = vi.fn().mockResolvedValue(json({}, 401))
    vi.stubGlobal("fetch", f)
    await expect(renew()).rejects.toMatchObject({ status: 401 })
    expect(f).toHaveBeenCalledTimes(1)
  })

  it("asks the provider to clear the cookie and accepts an empty response", async () => {
    const f = vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
    vi.stubGlobal("fetch", f)
    await expect(logout()).resolves.toBeUndefined()
    expect(f).toHaveBeenCalledWith("/api/sesiones/actual", expect.objectContaining({ method: "DELETE" }))
  })

  it("represents null permissions as no access and does not trust roles", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json({ ...account, permisos: null, roles: ["administrador"] })))
    expect((await current()).permisos).toEqual([])
  })

  it("distinguishes missing, denied, throttled and unavailable without echoing provider details", () => {
    const error = (code: number) => new ApiError(code, "external", "detail-not-for-display")
    expect(sessionError(error(401))).toMatch(/sesión terminó/)
    expect(sessionError(error(401), true)).toMatch(/no coinciden/)
    expect(sessionError(error(403))).toMatch(/Acceso denegado/)
    expect(sessionError(error(429))).toMatch(/15 minutos/)
    expect(sessionError(error(503))).toMatch(/proveedor de identidad no está disponible/)
  })
})
