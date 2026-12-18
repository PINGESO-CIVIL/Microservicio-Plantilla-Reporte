# Integración con Usuarios y Roles · Hito 2

## Contrato de referencia

[Usuarios y Roles](https://github.com/PINGESO-CIVIL/usuarios-roles) es el proveedor de identidad. Su
[OpenAPI 3.1, versión 0.2.0](https://github.com/PINGESO-CIVIL/usuarios-roles/blob/cc3715d4c3d4ddc38ae3b56e46293edcdd858606/contracts/openapi.yaml)
se conserva **sin editar** en [`contracts/externos/usuarios-roles.yaml`](../contracts/externos/usuarios-roles.yaml),
fijado al commit `cc3715d4c3d4ddc38ae3b56e46293edcdd858606`. El contrato de nuestra API sigue
en [`contracts/openapi.yaml`](../contracts/openapi.yaml); el externo no genera rutas de Plantillas.

Para actualizar el contrato, revisar primero el cambio del proveedor y actualizar esta referencia,
la copia y las pruebas de contrato en el mismo PR de Plantillas. Para comprobar la copia actual
desde la raíz del repositorio:

```sh
git hash-object contracts/externos/usuarios-roles.yaml
# 75107f6b6e56ab00504e8fbad5ee2b7c773306d6
```

## Límites y rutas consumidas

Usuarios emite los JWT y es dueño de las cuentas, roles, permisos y perfiles. Plantillas es dueño
de las plantillas y versiones; los eventos de auditoría se envían a MS Auditoría. Para identificar creador/propietario usa solo el UUID
validado de `sub`; no accede a la base de Usuarios ni guarda contraseñas, JWT o copias de perfiles.

| Ruta en Usuarios | Uso en la integración |
| --- | --- |
| `GET /.well-known/jwks.json` | Lectura pública de llaves RSA por `kid`. Caché publicada: 300 s. Plantillas valida localmente; no consulta Usuarios por cada operación de negocio. |
| `POST /api/sesiones` | Login de Usuarios. Responde `UsuarioActual` y emite el JWT solo en la cookie `sesion` (`HttpOnly`, `Secure`, `SameSite=Lax`, `Path=/`, sin `Domain`); el token no va en el JSON. |
| `GET /api/sesiones/actual` | Sesión de navegador; puede confirmar ID, estado, vencimiento y permisos para la UI. Los permisos de la respuesta vienen del JWT presentado, no de una reevaluación de los permisos actuales. No es introspección de revocación inmediata. |
| `POST /api/sesiones/actual/renovacion` | Usuarios vuelve a leer estado y permisos y emite cookie nueva. Si la cuenta ya no está activa o no existe, devuelve 401. |
| `DELETE /api/sesiones/actual` | Borra la cookie y devuelve 204. El JWT que ya se emitió puede seguir siendo válido hasta vencer (por defecto 15 min; depende de la configuración efectiva). |
| `GET /api/usuarios/{id}/perfil` | **Fuera del flujo mínimo**. Si llegara a ser necesario para mostrar un nombre, el propio sujeto puede leer su perfil; leer el de otro requiere `perfiles:operar`. Un perfil ausente da 404. No pedir permisos de administración de Usuarios solo para mostrar nombres. |

Las respuestas de error de Usuarios usan `application/problem+json`; conservar el identificador
`X-Request-Id` al cruzar servicios sin registrar cookies, tokens, contraseñas ni cuerpos de sesión.
En login, respetar 401 de credenciales inválidas, 403 de cuenta no activa y 429 de límite de
intentos; no reintentar el 429 automáticamente. Las rutas de administración de Usuarios no
son dependencias de la aplicación en ejecución.

## Política de Plantillas

El objetivo del Hito 2 es autorizar con el permiso exacto en `permisos[]` según el
`x-permiso` de la operación. Las etiquetas de perfiles del Hito 1 (`x-roles`) no conceden acceso.
La autenticación requiere JWT RS256 firmado por una llave pública de confianza, `kid` conocido,
emisor y audiencia configurados, `exp` y `sub` UUID válidos, y validación temporal de `nbf`/`iat`
cuando estén presentes. La tolerancia de referencia del proveedor es 30 s. Una lista de permisos
vacía no convierte un JWT válido en inválido: las operaciones protegidas se rechazan con 403.

| Operación | Permiso de operación | Alcance de datos |
| --- | --- | --- |
| Listar/ver plantillas o consultar historial/detalle de versión | `plantillas:leer` | Recursos propios; todos solo si también tiene `plantillas:administrar`. |
| Crear plantilla | `plantillas:operar` | El propietario y autor se obtienen de `sub`, no del cuerpo. |
| Editar o dar de baja plantilla | `plantillas:operar` | Recursos propios; todos solo si también tiene `plantillas:administrar`. |
| Intercambio local heredado: `POST /api/v1/sesiones` | `sesiones:crear` | Solo para clientes compatibles con intercambio de Bearer explícito; no concede acceso a plantillas ni forma parte del login web canónico. |
| Salud y disponibilidad | Público | No exige token. |

`plantillas:administrar` es un permiso **complementario de alcance**, no reemplaza el de lectura
u operación. No se heredan permisos por nombre del rol ni por tener `usuarios:administrar`.
Propuesta para aprovisionar: rol lector con `plantillas:leer`, editor con lectura y operación,
administrador de Plantillas con lectura, operación y alcance global. Reservar `sesiones:crear` para
los clientes heredados que lo necesiten. Esto mantiene separadas las administraciones de Usuarios
y Plantillas. El proveedor permite
[crear roles con permisos de otros servicios](https://github.com/PINGESO-CIVIL/usuarios-roles/blob/cc3715d4c3d4ddc38ae3b56e46293edcdd858606/apps/api/internal/api/roles.go#L110-L123);
el catálogo propio de Usuarios no es una lista cerrada para roles. El encargado de identidad
confirma y asigna esos permisos en el entorno acordado, sin cambiar el repositorio de Usuarios.

## Sesión web y configuración

- Para navegador, usar un origen HTTPS compartido (gateway o proxy que enrute las rutas de sesión
  a Usuarios y las rutas de dominio a Plantillas). Fijar el origen público exacto en
  `FRONTEND_URL` del proveedor según el despliegue y conservar la validación de origen en
  escrituras con cookie. Una cookie sin `Domain` no se comparte entre hosts por habilitar CORS.
- La cookie de Usuarios es la canónica. No emitir una segunda cookie desde el flujo normal
  ni copiar el JWT a JavaScript, `localStorage` o `sessionStorage`. El intercambio heredado
  usa el mismo nombre con `Path=/api`: no mezclarlo con el login canónico, pues una cookie
  anterior de ruta más específica puede interferir con renovación y cierre. Verificar esa
  transición explícitamente en el entorno con el proxy.
- Para API, `Authorization: Bearer` tiene precedencia; si está presente pero es inválido no
  volver silenciosamente a la cookie. Para llamadas legítimas autenticadas a Usuarios, reenviar
  solo a su URL configurada y no a destinos controlables por la petición.
- Referencia local: API de Usuarios en `http://localhost:5161`; en red Compose común, su
  servicio `backend` escucha en `:8080`, usar un alias inequívoco si ambas aplicaciones llaman
  a su servicio `backend`. `AUTH_JWKS_URL` apunta a la URL completa de JWKS accesible desde
  **el proceso de Plantillas**, no desde el navegador. `AUTH_ISSUER=pingeso-identidad` y
  `AUTH_AUDIENCE=pingeso` son los valores de referencia, no suposiciones para producción.
  Acordar con el coordinador el hostname público, alias de red, valores efectivos y roles.
- Token ausente/inválido o vencido: 401. Token válido sin permiso: 403. Recurso no visible por
  alcance: 404, sin confirmar que existe. Si no hay llaves confiables disponibles por falla
  del proveedor: 503, sin permitir el acceso ni volver al modo simulado del Hito 1.

## Evidencia de cierre

Probar permisos y propiedad en la API, incluidos lector, editor, identidad sin permisos y
administración de Plantillas con y sin permiso de operación; comprobar que el actor de los eventos enviados a Auditoría
es el `sub`. Cubrir vencimiento, emisor/audiencia incorrectos, rotación y caída de JWKS, y
correlación de petición. En E2E, arrancar **Usuarios real** al SHA fijado, con base y llave
exclusivas del test. Usar la API para preparar roles/cuentas de prueba e iniciar una sesión
real; `/api/dev/tokens` no existe en `API_ENV=test` ni en producción. Validar login,
renovación, cierre y escrituras de mismo origen desde el navegador, incluyendo la coexistencia
con cookies heredadas si corresponde. La copia del contrato no valida por sí sola el
despliegue ni significa que el flujo ya esté conectado.
