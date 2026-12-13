import { ApiError, request } from "./http-client.api"
import { usuariosEndpoint, type paths } from "../types/usuarios-roles.gen"

const context = { baseUrl: "" }
const loginOp = usuariosEndpoint("/api/sesiones", "post")
const currentOp = usuariosEndpoint("/api/sesiones/actual", "get")
const renewOp = usuariosEndpoint("/api/sesiones/actual/renovacion", "post")
const logoutOp = usuariosEndpoint("/api/sesiones/actual", "delete")
type LoginBody = NonNullable<paths["/api/sesiones"]["post"]["requestBody"]>["content"]["application/json"]

type AccountState = "activo" | "bloqueado" | "inactivo"
export interface CurrentSession {
  correo: string
  estado: AccountState
  expira_en: string
  permisos: readonly string[]
}

// Solo los datos que consume la interfaz. La cookie queda fuera de JS.
function snapshot(input: unknown): CurrentSession {
  if (!input || typeof input !== "object") throw new Error("Respuesta de sesión inválida")
  const { correo, estado, expira_en, permisos } = input as Record<string, unknown>
  if (
    typeof correo !== "string" ||
    (estado !== "activo" && estado !== "bloqueado" && estado !== "inactivo") ||
    typeof expira_en !== "string" || !Number.isFinite(Date.parse(expira_en)) ||
    (permisos !== null && (!Array.isArray(permisos) || !permisos.every((name) => typeof name === "string")))
  ) throw new Error("Respuesta de sesión inválida")
  return { correo, estado, expira_en, permisos: permisos ?? [] }
}

export async function login(correo: string, contrasena: string): Promise<CurrentSession> {
  const body: LoginBody = { correo, contrasena }
  return snapshot(await request(context, loginOp.path, { method: loginOp.method, body }))
}

export async function current(): Promise<CurrentSession> {
  return snapshot(await request(context, currentOp.path, { method: currentOp.method }))
}

export async function renew(): Promise<CurrentSession> {
  await request(context, renewOp.path, { method: renewOp.method })
  return current()
}

export async function logout(): Promise<void> {
  await request(context, logoutOp.path, { method: logoutOp.method })
}

export function sessionError(error: unknown, loginAttempt = false): string {
  if (error instanceof ApiError) {
    if (error.status === 401) return loginAttempt
      ? "El correo o la contraseña no coinciden."
      : "Tu sesión terminó. Inicia sesión de nuevo."
    if (error.status === 403) return "Acceso denegado. Verifica que tu cuenta esté activa y que usas el sitio oficial."
    if (error.status === 429) return "Demasiados intentos. Espera 15 minutos antes de intentar otra vez."
    if (error.status === 400 || error.status === 422) return "Revisa el formato del correo y la contraseña."
  }
  // Nunca mostramos cuerpos de error del proveedor ni datos de credenciales.
  return "El proveedor de identidad no está disponible. Intenta más tarde."
}
