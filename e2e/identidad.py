"""Contrato en ejecución: proveedor real y Plantillas, solo en loopback."""
import base64
import http.client
from http.cookies import SimpleCookie
import json
import os
import re
from pathlib import Path
import secrets
import ssl
import time
from uuid import UUID

from playwright.sync_api import Error as PlaywrightError, expect, sync_playwright


COOKIES = "sesion"
BASE = "/api/v1/plantillas"
EVIDENCE = {}


def require(ok, info):
    if not ok:
        raise SystemExit(info)


def call(port, method, path, status, *, name, body=None, bearer=None, cookie=None):
    headers = {"Accept": "application/json"}
    payload = None
    if body is not None:
        payload = json.dumps(body)
        headers["Content-Type"] = "application/json"
    if bearer:
        headers["Authorization"] = "Bearer " + bearer
    if cookie:
        headers["Cookie"] = f"{COOKIES}={cookie}"
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
    try:
        conn.request(method, path, body=payload, headers=headers)
        res = conn.getresponse()
        data = res.read()
        response_headers = res.headers
        # Los cuerpos de error y los encabezados de sesión no se adjuntan a la evidencia.
        require(res.status == status, f"{name}: HTTP {res.status}, esperado {status}")
        require(response_headers.get("X-Request-Id"), f"{name}: falta X-Request-Id")
        if status >= 400:
            require(
                response_headers.get_content_type() == "application/problem+json",
                f"{name}: falta Problem Details",
            )
            require(json.loads(data).get("status") == status, f"{name}: Problem Details incoherente")
        EVIDENCE[name] = res.status
        return json.loads(data) if data else None, response_headers
    finally:
        conn.close()


def ready(port, path, name, *, tls=False):
    until = time.monotonic() + 45
    while time.monotonic() < until:
        conn = (
            http.client.HTTPSConnection("localhost", port, timeout=2, context=ssl.create_default_context(cafile=os.environ["WEB_TLS_CERT"]))
            if tls else http.client.HTTPConnection("127.0.0.1", port, timeout=2)
        )
        try:
            conn.request("GET", path)
            res = conn.getresponse()
            if res.status == 200:
                return
        except (OSError, http.client.HTTPException):
            pass
        finally:
            conn.close()
        time.sleep(0.3)
    raise SystemExit(f"{name}: no estuvo listo en 45 s")


def session_cookie(headers):
    cookie = SimpleCookie()
    for line in headers.get_all("Set-Cookie") or []:
        cookie.load(line)
    require(COOKIES in cookie, "falta cookie de sesión del proveedor")
    session = cookie[COOKIES]
    require(
        session["path"] == "/" and not session["domain"] and session["httponly"]
        and session["secure"] and session["samesite"].lower() == "lax",
        "atributos de cookie del proveedor incorrectos",
    )
    return session


def login(port, name, credentials):
    data, headers = call(port, "POST", "/api/sesiones", 200, name=name, body=credentials)
    require("token" not in data, "el login no debe devolver un token en el cuerpo")
    token = session_cookie(headers).value
    require(bool(token), "el proveedor no emitió cookie")
    return token


def fixture(port, admin, label, permissions):
    roles = []
    if permissions:
        role, _ = call(
            port, "POST", "/api/roles", 201, bearer=admin, name=f"crear_rol_{label}",
            body={"nombre": f"plantillas_e2e_{label}", "permisos": permissions},
        )
        roles.append(str(UUID(role["id"])))
    credentials = {"correo": f"{label}@fixture.invalid", "contrasena": secrets.token_urlsafe(32)}
    user, _ = call(
        port, "POST", "/api/usuarios", 201, bearer=admin, name=f"crear_usuario_{label}",
        body={**credentials, "roles": roles},
    )
    return str(UUID(user["id"])), credentials


def claims_for_test(token):
    # Solo se usa para contrastar sub y programar la prueba de vencimiento;
    # la comprobación criptográfica es responsabilidad de la API de Plantillas.
    segment = token.split(".")[1]
    return json.loads(base64.urlsafe_b64decode(segment + "=" * (-len(segment) % 4)))


def assert_audit(plantilla, owner):
    # Plantillas no guarda auditoría: la envía a MS Auditoría (aquí, un servicio simulado).
    port = int(os.environ["IDENTITY_E2E_AUDITORIA_PORT"])
    wanted = [
        ("plantilla.creada", 1),
        ("plantilla.actualizada", 2),
    ]
    until = time.monotonic() + 10
    while True:
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
        try:
            conn.request("GET", "/_recibidos")
            events = json.loads(conn.getresponse().read())
        finally:
            conn.close()
        mine = sorted(
            (e["event_type"], e["metadata"]["version"])
            for e in events
            if e.get("metadata", {}).get("plantilla_id") == plantilla
        )
        if mine == sorted(wanted) or time.monotonic() > until:
            break
        time.sleep(0.25)
    require(mine == sorted(wanted), "Auditoría no recibió los eventos creada y actualizada")
    require(
        all(e["metadata"]["actor_id"] == owner and set(e["metadata"]) == {"plantilla_id", "version", "actor_id"}
            for e in events if e["metadata"].get("plantilla_id") == plantilla),
        "actor o metadata de los eventos no coincide con el UUID de identidad",
    )
    EVIDENCE["eventos_auditoria_enviados"] = True


def browser_smoke(origin, credentials):
    phase = "iniciar Chromium"
    try:
        with sync_playwright() as playwright:
            # Compose publica la interfaz en 127.0.0.1, el certificado conserva localhost.
            browser = playwright.chromium.launch(args=["--host-resolver-rules=MAP localhost 127.0.0.1"])
            # El certificado solo existe para este entorno efímero, no para producción.
            context = browser.new_context(ignore_https_errors=True)
            page = context.new_page()
            page.set_default_timeout(10_000)
            phase = "abrir la interfaz HTTPS"
            # Chromium puede recibir un cambio de interfaz de red del runner.
            # Reintentar solo el GET inicial, nunca el login ni las aserciones.
            try:
                document = page.goto(origin, wait_until="domcontentloaded", timeout=15_000)
            except PlaywrightError as error:
                if "net::ERR_NETWORK_CHANGED" not in str(error):
                    raise
                time.sleep(0.5)
                document = page.goto(origin, wait_until="domcontentloaded", timeout=15_000)
            require(document is not None and document.status == 200, "no se pudo abrir la interfaz HTTPS")

            phase = "iniciar sesión desde la interfaz"
            page.get_by_label("Correo").fill(credentials["correo"])
            page.get_by_label("Contraseña", exact=True).fill(credentials["contrasena"])
            page.get_by_role("button", name="Iniciar sesión").click()
            expect(page.get_by_text("Plantilla de prueba", exact=True)).to_be_visible()
            expect(page.get_by_role("button", name="Nueva plantilla")).to_be_visible()
            active = [c for c in context.cookies(origin) if c["name"] == COOKIES]
            require(
                len(active) == 1 and active[0]["path"] == "/" and active[0]["secure"]
                and active[0]["httpOnly"] and active[0]["sameSite"] == "Lax",
                "la sesión web no es única o no conserva los atributos de seguridad",
            )
            EVIDENCE["navegador_login_y_listado"] = True
            phase = "verificar trazabilidad del proxy HTTPS"
            rid = "714e2f91-c728-4acd-8246-ee102e655649"
            for path in ("/api/sesiones/actual", BASE):
                reply = context.request.get(f"{origin}{path}", headers={"X-Request-Id": rid})
                require(reply.status == 200 and reply.headers.get("x-request-id") == rid,
                        "el servicio no devolvió el X-Request-Id de la solicitud")
                automatic_id = context.request.get(f"{origin}{path}").headers.get("x-request-id")
                require(automatic_id is not None and UUID(automatic_id).version == 4,
                        "el proxy no generó un UUID de trazabilidad")
            EVIDENCE["trazabilidad_https_usuarios_y_plantillas"] = True
            phase = "crear una plantilla desde la interfaz HTTPS"
            name = "Plantilla creada desde la web"
            page.get_by_role("button", name="Nueva plantilla", exact=True).click()
            page.get_by_label("Nombre", exact=True).fill(name)
            with page.expect_response(lambda r: r.url == f"{origin}{BASE}" and r.request.method == "POST") as reply:
                page.get_by_role("button", name="Crear", exact=True).click()
            require(reply.value.status == 201, "no se pudo crear la plantilla desde HTTPS")
            expect(page.get_by_text(name, exact=True)).to_be_visible()
            EVIDENCE["navegador_alta_https"] = True
            evidence_dir = Path("coverage/evidencia-web")
            evidence_dir.mkdir(parents=True, exist_ok=True)
            page.screenshot(path=str(evidence_dir / "01-sesion-y-plantillas.png"), full_page=True)

            phase = "renovar la sesión desde la interfaz"
            with page.expect_response(lambda r: r.url == f"{origin}/api/sesiones/actual/renovacion") as reply:
                page.get_by_role("button", name="Renovar sesión").click()
            require(reply.value.status == 200, "falló la renovación desde el navegador")
            require(
                context.request.get(f"{origin}{BASE}").status == 200,
                "Plantillas no acepta la cookie renovada en el navegador",
            )
            EVIDENCE["navegador_renovacion"] = True

            phase = "cerrar la sesión desde la interfaz"
            page.get_by_role("button", name="Cerrar sesión").click()
            expect(page.get_by_role("button", name="Iniciar sesión")).to_be_visible()
            require(not any(c["name"] == COOKIES for c in context.cookies(origin)), "cookie presente tras logout web")
            require(context.request.get(f"{origin}{BASE}").status == 401, "el navegador conserva acceso tras salir")
            EVIDENCE["navegador_logout_y_401"] = True
            page.screenshot(path=str(evidence_dir / "02-sesion-cerrada.png"), full_page=True)
    except (PlaywrightError, AssertionError) as exc:
        # No imprimir trazas ni formularios. Solo un código de red conocido, antes de introducir datos.
        error_code = re.search(r"\bnet::ERR_[A-Z0-9_]+\b", str(exc)) if phase == "abrir la interfaz HTTPS" else None
        suffix = f" ({error_code.group()})" if error_code else f" ({type(exc).__name__})"
        raise SystemExit(f"Falló el smoke web al {phase}{suffix}.") from None


def main():
    identity = int(os.environ["IDENTITY_E2E_PROVIDER_PORT"])
    templates = int(os.environ["IDENTITY_E2E_TEMPLATES_PORT"])
    web = int(os.environ["WEB_HTTPS_PORT"])
    origin = f"https://localhost:{web}"
    ready(identity, "/readyz", "Usuarios")
    ready(templates, "/readyz", "Plantillas")
    ready(web, "/", "Frontend HTTPS", tls=True)

    # El administrador inicial es el fixture público del modo test del proveedor fijado.
    admin = login(identity, "login_admin_proveedor",
                  {"correo": "admin@dev.local", "contrasena": "admin-dev-local"})
    call(templates, "GET", BASE, 403, name="admin_del_proveedor_sin_permiso_de_producto", bearer=admin)
    read = ["plantillas:leer", "sesiones:crear"]
    operate = read + ["plantillas:operar"]
    owner, owner_credentials = fixture(identity, admin, "propietario", operate)
    _, reader_credentials = fixture(identity, admin, "lector", read)
    _, other_credentials = fixture(identity, admin, "otro", operate)
    _, product_admin_credentials = fixture(identity, admin, "gestor", operate + ["plantillas:administrar"])

    call(templates, "GET", BASE, 401, name="sin_sesion")
    owner_token = login(identity, "login_propietario", owner_credentials)
    claims = claims_for_test(owner_token)
    require(claims["sub"] == owner, "JWT del proveedor no usa el UUID creado")
    call(templates, "GET", BASE, 200, name="listado_inicial", bearer=owner_token)
    reader_token = login(identity, "login_lector", reader_credentials)
    other_token = login(identity, "login_otro", other_credentials)
    product_admin_token = login(identity, "login_gestor", product_admin_credentials)

    initial = {"nombre": "Plantilla de prueba", "contenido": {"titulo": "Inicial"}}
    call(templates, "GET", BASE, 200, name="lector_puede_listar", bearer=reader_token)
    call(templates, "POST", BASE, 403, name="lector_no_puede_crear", bearer=reader_token, body=initial)
    created, _ = call(templates, "POST", BASE, 201, name="crear_plantilla", bearer=owner_token, body=initial)
    template_id = str(UUID(created["id"]))
    target = f"{BASE}/{template_id}"
    call(templates, "GET", target, 404, name="lectura_de_otro_propietario", bearer=other_token)
    change = {**initial, "contenido": {"titulo": "Actualizada"}, "activo": True, "version_esperada": 1}
    call(templates, "PUT", target, 404, name="edicion_de_otro_propietario", bearer=other_token, body=change)
    call(templates, "GET", target, 200, name="lectura_gestor_de_producto", bearer=product_admin_token)
    updated, _ = call(templates, "PUT", target, 200, name="editar_plantilla", bearer=owner_token, body=change)
    require(updated["version_actual"] == 2, "la edición no creó la versión 2")
    history, _ = call(templates, "GET", f"{target}/versiones", 200, name="consultar_historial", bearer=owner_token)
    require({row["numero"] for row in history["data"]} == {1, 2}, "historial incompleto")
    assert_audit(template_id, owner)

    _, renewal_headers = call(
        identity, "POST", "/api/sesiones/actual/renovacion", 200,
        name="renovar_sesion_real", bearer=owner_token,
    )
    renewed = session_cookie(renewal_headers).value
    require(
        renewed and claims_for_test(renewed)["jti"] != claims["jti"],
        "renovación no emitió un token nuevo",
    )
    call(templates, "GET", target, 200, name="plantillas_acepta_renovacion", bearer=renewed)
    _, logout_headers = call(identity, "DELETE", "/api/sesiones/actual", 204,
                             name="cerrar_sesion_real", cookie=renewed)
    deleted = session_cookie(logout_headers)
    require(deleted.value == "" and deleted["max-age"] == "0", "logout no elimina la cookie")

    browser_smoke(origin, owner_credentials)

    # Tokens reales con TTL mínimo de un minuto; no se falsifica el JWT ni el reloj.
    # Se espera solo el saldo hasta exp más la tolerancia documentada del consumidor.
    deadline = claims["exp"] + 32
    require(deadline - time.time() < 100, "TTL o reloj fuera del rango del entorno aislado")
    time.sleep(max(0, deadline - time.time()))
    call(templates, "GET", target, 401, name="jwt_real_vencido", bearer=owner_token)
    output = {
        "usuarios_roles_revision": os.environ["IDENTITY_E2E_REVISION"],
        "plantillas_revision": os.environ["IDENTITY_E2E_TEMPLATES_REVISION"],
        "verificaciones": EVIDENCE,
    }
    Path("coverage/e2e-identidad.json").write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print("E2E con identidad real: todas las verificaciones pasaron.")


if __name__ == "__main__":
    main()
