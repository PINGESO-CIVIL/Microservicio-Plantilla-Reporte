<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue"
import TemplatesList from "@/components/templates-list/templates-list.vue"
import TemplateEditor from "@/components/template-editor/template-editor.vue"
import TemplateVersions from "@/components/template-versions/template-versions.vue"
import { ApiError } from "@/shared/http-client.api"
import * as sessions from "@/shared/session.api"
import type { ApiContext } from "@/types/template"

type View = "list" | "editor" | "versions"
type SessionState = "checking" | "anonymous" | "authenticated" | "unavailable"
type Activity = "login" | "renew" | "logout" | "check"

const state = ref<SessionState>("checking")
const activity = ref<Activity>()
const session = ref<sessions.CurrentSession>()
const correo = ref("")
const contrasena = ref("")
const error = ref("")
const notice = ref("")
let expiry: ReturnType<typeof setTimeout> | undefined

const canRead = computed(() => session.value?.estado === "activo" && session.value.permisos.includes("plantillas:leer"))
const canWrite = computed(() => canRead.value && session.value?.permisos.includes("plantillas:operar") === true)
const context: ApiContext = { baseUrl: "", onUnauthorized: expire }
const view = ref<View>("list")
const templateId = ref<string | undefined>()
const list = ref<InstanceType<typeof TemplatesList> | null>(null)

function expire() {
  session.value = undefined
  state.value = "anonymous"
  view.value = "list"
  contrasena.value = ""
  notice.value = ""
  error.value = "Tu sesión terminó. Inicia sesión de nuevo."
  clearTimeout(expiry)
}

function applySession(value: sessions.CurrentSession) {
  session.value = value
  state.value = "authenticated"
  clearTimeout(expiry)
  const remaining = Date.parse(value.expira_en) - Date.now()
  expiry = setTimeout(expire, Math.max(0, Math.min(remaining, 2_147_483_647)))
  if (view.value === "editor" && !canWrite.value) view.value = "list"
  if (!canRead.value) view.value = "list"
}

async function checkSession() {
  if (activity.value) return
  activity.value = "check"
  error.value = ""
  try {
    applySession(await sessions.current())
  } catch (e) {
    session.value = undefined
    if (e instanceof ApiError && e.status === 401) {
      state.value = "anonymous"
    } else {
      state.value = "unavailable"
      error.value = sessions.sessionError(e)
    }
  } finally {
    activity.value = undefined
  }
}

async function begin() {
  if (activity.value) return
  activity.value = "login"
  error.value = ""
  notice.value = ""
  const address = correo.value.trim()
  const password = contrasena.value
  contrasena.value = ""
  try {
    applySession(await sessions.login(address, password))
  } catch (e) {
    state.value = "anonymous"
    error.value = sessions.sessionError(e, true)
  } finally {
    activity.value = undefined
  }
}

async function refreshSession() {
  if (activity.value || !session.value) return
  activity.value = "renew"
  error.value = ""
  notice.value = ""
  try {
    applySession(await sessions.renew())
    notice.value = "Sesión renovada. Permisos actualizados."
    if (view.value === "list" && canRead.value) void list.value?.refresh()
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) expire()
    else {
      // Si Usuarios cambió la cookie pero no respondió al GET posterior,
      // los permisos locales anteriores ya no son fiables.
      session.value = undefined
      state.value = "unavailable"
      view.value = "list"
      clearTimeout(expiry)
      error.value = sessions.sessionError(e)
    }
  } finally {
    activity.value = undefined
  }
}

async function end() {
  if (activity.value || !session.value) return
  activity.value = "logout"
  error.value = ""
  notice.value = ""
  try {
    await sessions.logout()
    expire()
    error.value = ""
    notice.value = "Sesión cerrada."
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) expire()
    else error.value = "No se pudo cerrar la sesión. Intenta de nuevo."
  } finally {
    activity.value = undefined
  }
}

function openNew() {
  templateId.value = undefined
  view.value = "editor"
}
function openEditor(id: string) {
  templateId.value = id
  view.value = "editor"
}
function openVersions(id: string) {
  templateId.value = id
  view.value = "versions"
}
function backToList() {
  view.value = "list"
  void list.value?.refresh()
}

onMounted(checkSession)
onUnmounted(() => clearTimeout(expiry))
</script>

<template>
  <main class="app">
    <header class="toolbar">
      <h1>Plantillas de reporte</h1>
      <div v-if="session" class="session-bar">
        <span>Sesión de {{ session.correo }}</span>
        <button type="button" :disabled="!!activity" @click="refreshSession">Renovar sesión</button>
        <button type="button" :disabled="!!activity" @click="end">Cerrar sesión</button>
      </div>
    </header>

    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <p v-if="state === 'checking'" role="status">Verificando la sesión…</p>

    <section v-else-if="state === 'unavailable'" class="session-panel">
      <h2>No pudimos verificar tu sesión</h2>
      <button type="button" :disabled="!!activity" @click="checkSession">Reintentar</button>
    </section>

    <form v-else-if="state === 'anonymous'" class="session-panel login" method="post" @submit.prevent="begin">
      <h2>Iniciar sesión</h2>
      <p>Usa tu cuenta de Usuarios y Roles.</p>
      <label for="correo">Correo</label>
      <input id="correo" v-model="correo" name="correo" type="email" maxlength="254" autocomplete="username" required :disabled="!!activity">
      <label for="contrasena">Contraseña</label>
      <input id="contrasena" v-model="contrasena" name="contrasena" type="password" maxlength="72" autocomplete="current-password" required :disabled="!!activity">
      <button type="submit" :disabled="!!activity">{{ activity === "login" ? "Ingresando…" : "Iniciar sesión" }}</button>
    </form>

    <section v-else-if="!canRead" class="session-panel">
      <h2>Acceso denegado</h2>
      <p>{{ session?.estado === "activo" ? "Tu cuenta no tiene permiso para consultar plantillas." : "Tu cuenta no está activa." }}</p>
      <p>Si te asignaron nuevos permisos, renueva la sesión para aplicarlos.</p>
    </section>

    <template v-else>
      <div v-if="view === 'list' && canWrite">
        <button type="button" @click="openNew">Nueva plantilla</button>
      </div>
      <TemplatesList v-show="view === 'list'" ref="list" :context="context" :can-write="canWrite" @edit="openEditor" @versions="openVersions" />
      <TemplateEditor
        v-if="view === 'editor' && canWrite"
        :context="context"
        :template-id="templateId"
        @saved="backToList"
        @cancel="backToList"
      />
      <TemplateVersions
        v-if="view === 'versions' && templateId"
        :context="context"
        :template-id="templateId"
        @close="backToList"
      />
    </template>
  </main>
</template>

<style>
body { margin: 0; font-family: system-ui, sans-serif; color: #2f3640; }
button, input { font: inherit; padding: 0.35rem 0.75rem; }
button { cursor: pointer; }
button:disabled { cursor: wait; }
:focus-visible { outline: 2px solid #007268; outline-offset: 2px; }
</style>

<style scoped>
.app { max-width: 60rem; margin: 0 auto; padding: 1.5rem; display: grid; gap: 1.25rem; }
.toolbar, .session-panel { display: grid; gap: 0.65rem; }
.toolbar { border-bottom: 1px solid #d9e2e1; padding-bottom: 0.85rem; }
.session-bar { display: flex; gap: 0.65rem; flex-wrap: wrap; align-items: center; }
.session-panel { max-width: 28rem; }
.session-panel p, h2 { margin: 0; }
.login button { justify-self: start; margin-top: 0.5rem; }
h1 { margin: 0; font-size: 1.5rem; color: #007268; }
.error { color: #85231e; background: #fdf2ef; border: 1px solid #e6bcb8; padding: 0.85rem; margin: 0; }
</style>
