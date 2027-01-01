"""E2E del entorno integrado del Hito 3 con los 5 servicios del laboratorio:
Usuarios y Roles → Reportes → Plantillas → Auditoría, y Reportes → Gestor de Información.

Uso (con compose.integracion.yaml levantado; lo orquesta scripts/e2e-integracion.sh):
    python3 e2e/integracion.py seed   # siembra roles, usuarios y una plantilla por las APIs
    python3 e2e/integracion.py e2e    # flujo, fallas de proveedor, trazabilidad y golden

Dependencias: e2e/requirements-integracion.txt (PyYAML y jsonschema, para validar las
respuestas reales contra los contratos). No lee ni escribe bases ajenas: todo pasa por las
APIs de cada dueño. La evidencia no guarda tokens, contraseñas ni cuerpos de error.
"""
import http.client
import json
import os
import subprocess
import sys
import time
from http.cookies import SimpleCookie
from pathlib import Path
from uuid import UUID

import jsonschema
import yaml

ROOT = Path(__file__).resolve().parent.parent
COMPOSE = ["docker", "compose", "-f", str(ROOT / "compose.integracion.yaml")]
GOLDEN = ROOT / "e2e" / "testdata" / "integracion" / "flujo.golden.json"
REPORT = ROOT / "coverage" / "e2e-integracion.json"

USUARIOS = int(os.environ.get("USUARIOS_PORT", "5161"))
PLANTILLAS = int(os.environ.get("PLANTILLAS_PORT", "5100"))
REPORTES = int(os.environ.get("REPORTES_PORT", "5111"))
GESTOR = int(os.environ.get("GESTOR_PORT", "5121"))
AUDITORIA = int(os.environ.get("AUDITORIA_PORT", "5180"))
MUTACION = os.environ.get("E2E_MUTACION", "")

# Cuentas del entorno integrado. Son datos de prueba del modo test de Usuarios, no secretos:
# solo existen en la base efímera (tmpfs) de compose.integracion.yaml.
ADMIN = {"correo": "admin@dev.local", "contrasena": "admin-dev-local"}
DEMO = {"correo": "demo-plantillas@integracion.invalid", "contrasena": "demo-plantillas-local"}
SIN_PERMISO = {"correo": "sin-plantillas@integracion.invalid", "contrasena": "sin-plantillas-local"}
ROL_DEMO = ("plantillas_reportes_demo", ["plantillas:leer", "plantillas:operar", "reportes:generar",
                                         "auditoria:operar", "auditoria:consultar", "lotes:leer", "lotes:operar", "registros:leer"])
ROL_SIN_PLANTILLAS = ("reportes_sin_plantillas", ["reportes:generar"])
CLAVE_IDEMPOTENCIA = "e2e-integracion-crear-0001"
CLAVE_ACTUALIZACION = "e2e-integracion-actualizar-0001"
TRAZA = "e2e-integracion-traza-0001"
PLANTILLA = {
    "nombre": "Resumen de documentos",
    "descripcion": "Plantilla sembrada por el E2E integrado",
    "contenido": {
        "titulo": "Resumen de documentos",
        "columnas": [
            {"campo": "folio", "encabezado": "Folio"},
            {"campo": "nombre", "encabezado": "Nombre"},
        ],
    },
}
FILAS = [{"folio": "DOC-001", "nombre": "Javiera Torres"}, {"folio": "DOC-002", "nombre": "Joaquín Castro"}]
CLAVE_LOTE = "e2e-integracion-lote-0001"
TRAZA_LOTE = "e2e-integracion-traza-lote-0001"
LOTE = {"origen": "E2E integración", "referencia_externa": "e2e-integracion-0001", "registros": [
    {"folio": "DOC-0001", "nombre": "Javiera Torres", "correo": "javiera@correo.cl"},
    {"folio": "DOC-0002", "nombre": "Joaquín Castro", "correo": "joaquin@correo.cl"},
]}


CONTRATOS = {
    "usuarios-roles": ROOT / "contracts" / "externos" / "usuarios-roles.yaml",
    "plantillas": ROOT / "contracts" / "openapi.yaml",
    "auditoria": ROOT / "contracts" / "externos" / "auditoria.yaml",
}


def conforms(contract, path, method, status, body):
    """Valida un cuerpo JSON real contra el schema de respuesta del contrato publicado."""
    spec = yaml.safe_load(CONTRATOS[contract].read_text(encoding="utf-8"))
    response = spec["paths"][path][method]["responses"][str(status)]
    if "$ref" in response:
        response = spec["components"]["responses"][response["$ref"].rsplit("/", 1)[-1]]
    schema = {**response["content"]["application/json"]["schema"], "components": spec["components"]}
    try:
        jsonschema.Draft202012Validator(schema, format_checker=jsonschema.FormatChecker()).validate(body)
    except jsonschema.ValidationError as error:
        path_text = "/".join(str(p) for p in error.absolute_path) or "(raíz)"
        fail(f"respuesta fuera de contrato ({contract} {method.upper()} {path} {status}) en {path_text}: {error.message}")
    return True


def fail(message):
    raise SystemExit(f"E2E integración: {message}")


def require(ok, message):
    if not ok:
        fail(message)


def request(port, method, path, *, body=None, bearer=None, headers=None, timeout=15):
    """Devuelve (estado, cabeceras, cuerpo, duracion_ms). Estado 0 si no hubo respuesta."""
    all_headers = {"Accept": "application/json, application/problem+json, application/pdf"}
    all_headers.update(headers or {})
    payload = None
    if body is not None:
        payload = json.dumps(body)
        all_headers["Content-Type"] = "application/json"
    if bearer:
        all_headers["Authorization"] = "Bearer " + bearer
    start = time.monotonic()
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=timeout)
    try:
        conn.request(method, path, body=payload, headers=all_headers)
        res = conn.getresponse()
        data = res.read()
        return res.status, res.headers, data, int((time.monotonic() - start) * 1000)
    except (OSError, http.client.HTTPException):
        return 0, None, b"", int((time.monotonic() - start) * 1000)
    finally:
        conn.close()


def as_json(data):
    return json.loads(data) if data else None


def content_type(headers):
    return headers.get_content_type() if headers is not None else None


def expect(port, method, path, status, name, **kwargs):
    code, headers, data, _ = request(port, method, path, **kwargs)
    require(code == status, f"{name}: HTTP {code}, esperado {status}")
    return headers, data


def wait_ready(port, name, seconds=90):
    until = time.monotonic() + seconds
    while time.monotonic() < until:
        if request(port, "GET", "/readyz", timeout=3)[0] == 200:
            return
        time.sleep(1)
    fail(f"{name} no quedó listo en {seconds} s")


def compose(*args):
    subprocess.run([*COMPOSE, *args], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def logs(service):
    out = subprocess.run([*COMPOSE, "logs", "--no-log-prefix", service], check=True,
                         capture_output=True, text=True, encoding="utf-8", errors="replace")
    return out.stdout


def json_lines(text):
    for line in text.splitlines():
        try:
            yield json.loads(line)
        except ValueError:
            continue


def login(credentials, name):
    code, headers, data, _ = request(USUARIOS, "POST", "/api/sesiones", body=credentials)
    require(code == 200, f"{name}: login HTTP {code}")
    conforms("usuarios-roles", "/api/sesiones", "post", 200, as_json(data))
    cookie = SimpleCookie()
    for line in headers.get_all("Set-Cookie") or []:
        cookie.load(line)
    require("sesion" in cookie and cookie["sesion"].value, f"{name}: Usuarios no emitió la cookie de sesión")
    require(b"token" not in data, f"{name}: el login no debe devolver el JWT en el cuerpo")
    return cookie["sesion"].value


# ── Seed por las APIs de cada dueño ─────────────────────────────────────────────────────

def ensure_role(admin, name, permissions):
    code, _, data, _ = request(USUARIOS, "POST", "/api/roles", bearer=admin,
                               body={"nombre": name, "permisos": permissions})
    if code == 201:
        return str(UUID(as_json(data)["id"]))
    require(code == 409, f"crear rol {name}: HTTP {code}")
    _, data = expect(USUARIOS, "GET", "/api/roles", 200, "listar roles", bearer=admin)
    listing = as_json(data)
    conforms("usuarios-roles", "/api/roles", "get", 200, listing)
    for role in listing.get("datos") or []:
        if role.get("nombre") == name:
            return str(UUID(role["id"]))
    fail(f"el rol {name} existe pero no aparece en el listado")


def ensure_user(admin, credentials, role_id):
    code, _, _, _ = request(USUARIOS, "POST", "/api/usuarios", bearer=admin,
                            body={**credentials, "roles": [role_id]})
    require(code in (201, 409), f"crear usuario {credentials['correo']}: HTTP {code}")


def seed():
    wait_ready(USUARIOS, "Usuarios y Roles")
    wait_ready(PLANTILLAS, "Plantillas")
    admin = login(ADMIN, "admin de Usuarios")
    ensure_user(admin, DEMO, ensure_role(admin, *ROL_DEMO))
    ensure_user(admin, SIN_PERMISO, ensure_role(admin, *ROL_SIN_PLANTILLAS))
    print("Seed listo: roles y usuarios creados por la API de Usuarios y Roles.")
    print(f"  Usuario con permisos: {DEMO['correo']}  (contraseña de prueba en e2e/integracion.py)")
    print(f"  Usuario sin plantillas:leer: {SIN_PERMISO['correo']}")


# ── E2E ─────────────────────────────────────────────────────────────────────────────────

def create_template(token, key):
    headers = {"Idempotency-Key": key} if key else {}
    code, _, data, _ = request(PLANTILLAS, "POST", "/api/v1/plantillas", bearer=token, body=PLANTILLA, headers=headers)
    require(code == 201, f"crear plantilla: HTTP {code}")
    return code, as_json(data)["id"]


def total_templates(token):
    _, data = expect(PLANTILLAS, "GET", "/api/v1/plantillas?limit=100", 200, "listar plantillas", bearer=token)
    return as_json(data)["pagination"]["total"]


def report(token, template_id, request_id=None, timeout=20, lote_id=None):
    headers = {"X-Request-Id": request_id} if request_id else {}
    if lote_id:
        body = {"formato": "pdf", "origen": {"plantilla_id": template_id, "lote_id": lote_id}}
    else:
        body = {"formato": "pdf", "origen": {"plantilla_id": template_id}, "datos": FILAS}
    return request(REPORTES, "POST", "/api/reportes", bearer=token, body=body, headers=headers, timeout=timeout)


def problem(code, headers, data):
    """Resumen determinista de una respuesta de error."""
    summary = {"estado": code, "content_type": content_type(headers)}
    if code and content_type(headers) == "application/problem+json":
        summary["problem_status_coherente"] = as_json(data).get("status") == code
    return summary


def trace_seen(service, request_id):
    return any(line.get("request_id") == request_id for line in json_lines(logs(service)))


def outbound_seen(request_id):
    return any(line.get("request_id") == request_id and line.get("servicio_destino") == "usuarios-roles"
               and {"ruta", "estado", "duracion_ms"} <= line.keys()
               for line in json_lines(logs("plantillas-api")))


def audit_events(token, event_type, request_id=None, seconds=10):
    """Eventos de Plantillas en Auditoría. Espera la entrega asíncrona hasta `seconds`."""
    query = f"/api/v1/events?service=plantilla-reporte&event_type={event_type}&limit=100"
    if request_id:
        query += f"&request_id={request_id}"
    until, count = time.monotonic() + seconds, -1
    while time.monotonic() < until:
        code, _, data, _ = request(AUDITORIA, "GET", query, bearer=token)
        if code == 200:
            body = as_json(data)
            conforms("auditoria", "/api/v1/events", "get", 200, body)
            items = body.get("data") or body.get("items") or body.get("events") or [] if isinstance(body, dict) else body
            count = len(items)
            if count:
                return count
        time.sleep(1)
    return count


def create_lote(token):
    code, _, data, _ = request(GESTOR, "POST", "/api/v1/lotes", bearer=token, body=LOTE,
                               headers={"Idempotency-Key": CLAVE_LOTE})
    require(code in (200, 201), f"crear lote en Gestor: HTTP {code}")
    body = as_json(data)
    return str(UUID((body.get("detalle") or body).get("id")))


def e2e():
    for port, name in ((USUARIOS, "Usuarios y Roles"), (PLANTILLAS, "Plantillas"), (REPORTES, "Reportes"),
                       (GESTOR, "Gestor de Información"), (AUDITORIA, "Auditoría")):
        wait_ready(port, name)
    result = {}

    # 1. Auth real: los JWT los emite Usuarios por login; nadie usa tokens de prueba.
    token = login(DEMO, "usuario demo")
    no_templates = login(SIN_PERMISO, "usuario sin plantillas:leer")
    result["auth"] = {
        "plantillas_sin_token": request(PLANTILLAS, "GET", "/api/v1/plantillas")[0],
        "plantillas_sin_permiso_directo": request(PLANTILLAS, "GET", "/api/v1/plantillas", bearer=no_templates)[0],
    }

    # 2. Escritura idempotente en Plantillas: el reintento con la misma clave no duplica.
    first_code, template_id = create_template(token, CLAVE_IDEMPOTENCIA)

    # Prueba de contrato: las respuestas reales cumplen los OpenAPI publicados. JWKS y login
    # son lo que Plantillas consume de Usuarios; GET plantilla es lo que Reportes consume de nosotros.
    _, jwks = expect(USUARIOS, "GET", "/.well-known/jwks.json", 200, "JWKS de Usuarios")
    _, detail = expect(PLANTILLAS, "GET", f"/api/v1/plantillas/{template_id}", 200, "plantilla creada", bearer=token)
    result["contrato"] = {
        "usuarios_jwks": conforms("usuarios-roles", "/.well-known/jwks.json", "get", 200, as_json(jwks)),
        "usuarios_login": True,  # validado en cada login()
        "plantillas_obtener": conforms("plantillas", "/api/v1/plantillas/{id}", "get", 200, as_json(detail)),
    }
    retry_key = None if MUTACION == "sin-idempotencia" else CLAVE_IDEMPOTENCIA
    retry_code, retry_id = create_template(token, retry_key)
    total = total_templates(token)
    result["idempotencia"] = {"creacion": first_code, "reintento": retry_code,
                              "reintento_mismo_id": retry_id == template_id, "plantillas_totales": total}
    require(retry_id == template_id and total == 1,
            f"idempotencia: el reintento creó un duplicado ({total} plantillas, esperada 1)")

    # 2b. Auditoría recibe el evento de la creación; el reintento idempotente no lo duplica.
    result["auditoria"] = {"eventos_plantilla_creada": audit_events(token, "plantilla.creada")}

    # 3. Flujo de negocio de 3 servicios con un único X-Request-Id. Reiniciar Plantillas vacía
    #    su caché de JWKS, así la petición que llega desde Reportes también consulta a Usuarios.
    compose("restart", "plantillas-api")
    wait_ready(PLANTILLAS, "Plantillas tras reinicio")
    code, headers, data, _ = report(token, template_id, TRAZA)
    require(code == 200, f"reporte por el flujo integrado: HTTP {code}")
    result["flujo"] = {"estado": code, "content_type": content_type(headers), "es_pdf": data.startswith(b"%PDF-"),
                       "request_id_devuelto": headers.get("X-Request-Id") == TRAZA}
    time.sleep(1)
    result["trazabilidad"] = {
        "reportes": trace_seen("reportes-api", TRAZA),
        "plantillas": trace_seen("plantillas-api", TRAZA),
        "usuarios_roles": trace_seen("usuarios-roles-api", TRAZA),
        "log_saliente_plantillas_a_usuarios": outbound_seen(TRAZA),
    }

    # 3b. Flujo de 4 servicios: Reportes lee el lote en Gestor y la plantilla en Plantillas,
    #     con el JWT de Usuarios y un único X-Request-Id.
    lote_id = create_lote(token)
    code, headers, data, _ = report(token, template_id, TRAZA_LOTE, lote_id=lote_id)
    require(code == 200, f"reporte con lote de Gestor: HTTP {code}")
    time.sleep(1)
    result["flujo_lote"] = {"estado": code, "content_type": content_type(headers), "es_pdf": data.startswith(b"%PDF-"),
                            "request_id_devuelto": headers.get("X-Request-Id") == TRAZA_LOTE,
                            "traza_reportes": trace_seen("reportes-api", TRAZA_LOTE),
                            "traza_gestor": trace_seen("gestor-de-info-api", TRAZA_LOTE),
                            "traza_plantillas": trace_seen("plantillas-api", TRAZA_LOTE)}

    # 4. Permisos entre servicios: Reportes reenvía el JWT y Plantillas rechaza la lectura.
    code, headers, data, _ = report(no_templates, template_id)
    result["permisos"] = {"reporte_sin_plantillas_leer": problem(code, headers, data)}

    # 5. Proveedor detenido: Reportes responde un error controlado y no queda nada a medias.
    compose("stop", "plantillas-api")
    code, headers, data, ms = report(token, template_id)
    result["falla_plantillas_detenido"] = {**problem(code, headers, data), "respuesta_acotada": 0 < ms < 9000}
    compose("start", "plantillas-api")
    wait_ready(PLANTILLAS, "Plantillas tras detenerlo")

    # 6. Proveedor lento (contenedor en pausa): el timeout de Reportes corta la espera.
    compose("pause", "plantillas-api")
    try:
        code, headers, data, ms = report(token, template_id, timeout=30)
    finally:
        compose("unpause", "plantillas-api")
    result["falla_plantillas_lento"] = {**problem(code, headers, data), "respuesta_acotada": 0 < ms < 12000}

    # 6b. Auditoría detenida: la escritura en Plantillas no se bloquea ni se revierte. Su evento
    #     queda guardado y Plantillas lo reenvía sola cuando Auditoría vuelve.
    compose("stop", "auditoria-api")
    try:
        update = {"nombre": PLANTILLA["nombre"], "descripcion": "Actualizada con Auditoría caída",
                  "contenido": PLANTILLA["contenido"], "activo": True, "version_esperada": 1}
        code, _, data, ms = request(PLANTILLAS, "PUT", f"/api/v1/plantillas/{template_id}", bearer=token, body=update,
                                    headers={"Idempotency-Key": CLAVE_ACTUALIZACION})
        result["falla_auditoria_detenida"] = {"actualizacion": code, "respuesta_acotada": 0 < ms < 9000}
    finally:
        compose("start", "auditoria-api")
    wait_ready(AUDITORIA, "Auditoría tras detenerla")
    result["falla_auditoria_detenida"]["eventos_tras_recuperacion"] = audit_events(
        token, "plantilla.actualizada", seconds=40)

    # 7. Cae el proveedor de Plantillas (Usuarios). Con el JWKS en caché, Plantillas sigue
    #    validando los tokens vigentes; sin caché (Plantillas reiniciado) responde 503
    #    problem+json sin detalles. En ambos casos /readyz solo depende de la base propia.
    detail_path = f"/api/v1/plantillas/{template_id}"
    expect(PLANTILLAS, "GET", detail_path, 200, "calentar caché de JWKS", bearer=token)
    compose("stop", "usuarios-roles-api")
    try:
        warm = request(PLANTILLAS, "GET", detail_path, bearer=token)[0]
        compose("restart", "plantillas-api")
        wait_ready(PLANTILLAS, "Plantillas sin Usuarios")
        code, headers, data, _ = request(PLANTILLAS, "GET", detail_path, bearer=token)
        result["falla_usuarios_detenido"] = {
            "plantillas_lectura_con_jwks_en_cache": warm,
            "plantillas_lectura_sin_jwks_en_cache": problem(code, headers, data),
            "plantillas_readyz": request(PLANTILLAS, "GET", "/readyz")[0],
        }
    finally:
        compose("start", "usuarios-roles-api")
    wait_ready(USUARIOS, "Usuarios tras detenerlo")

    # 8. Recuperación y estado final explícito: una sola plantilla, un solo evento por escritura,
    #    y el flujo vuelve a funcionar.
    #    Plantillas reintenta el JWKS como máximo cada 5 s tras una falla, por eso se da un plazo.
    until = time.monotonic() + 20
    while (code := report(token, template_id)[0]) != 200 and time.monotonic() < until:
        time.sleep(2)
    _, detail = expect(PLANTILLAS, "GET", f"/api/v1/plantillas/{template_id}", 200, "plantilla final", bearer=token)
    result["estado_final"] = {"reporte_tras_recuperacion": code, "plantillas_totales": total_templates(token),
                              "version_actual": as_json(detail)["version_actual"],
                              "eventos_en_auditoria": {t: audit_events(token, f"plantilla.{t}")
                                                       for t in ("creada", "actualizada")}}

    REPORT.parent.mkdir(parents=True, exist_ok=True)
    evidence = {"metadatos": {k: os.environ.get(k, "") for k in (
        "PLANTILLAS_VERSION", "USUARIOS_ROLES_VERSION", "REPORTES_VERSION", "PLANTILLAS_REVISION",
        "GESTOR_VERSION", "AUDITORIA_VERSION", "REPORTES_MIGRATE_ORIGEN", "GESTOR_MIGRATE_ORIGEN",
        "GESTOR_API_ORIGEN", "AUDITORIA_MIGRATE_ORIGEN", "AUDITORIA_API_ORIGEN")}, "resultado": result}
    REPORT.write_text(json.dumps(evidence, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")

    if os.environ.get("E2E_ACTUALIZAR_GOLDEN") == "1":
        GOLDEN.parent.mkdir(parents=True, exist_ok=True)
        GOLDEN.write_text(json.dumps(result, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
        print(f"Golden actualizado: {GOLDEN.relative_to(ROOT)}")
        return
    golden = json.loads(GOLDEN.read_text(encoding="utf-8"))
    if result != golden:
        diff = {k: {"obtenido": result.get(k), "esperado": golden.get(k)}
                for k in sorted(set(result) | set(golden)) if result.get(k) != golden.get(k)}
        fail("el reporte no coincide con el golden:\n" + json.dumps(diff, indent=2, ensure_ascii=False))
    print(f"E2E integración OK: reporte igual al golden ({GOLDEN.relative_to(ROOT)}).")


if __name__ == "__main__":
    command = sys.argv[1] if len(sys.argv) > 1 else ""
    if command == "seed":
        seed()
    elif command == "e2e":
        e2e()
    else:
        sys.exit("uso: python3 e2e/integracion.py seed|e2e")
