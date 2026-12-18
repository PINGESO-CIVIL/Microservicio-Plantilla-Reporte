# Entrega

Los [comandos de entrega](entrega-comandos.md) usan PowerShell y GitHub CLI. El Hito 2 genera un borrador con OpenAPI, SBOM, comparación de contrato y evidencia de identidad cuando el run del tag pasa la matriz E2E, E2E con Usuarios real, SonarQube y los trabajos de seguridad e imagen.

1. Confirma nombre, N, consumidores y proveedores con el documento de componentes.
2. Acepta la invitación a PINGESO-CIVIL. Gitleaks detectó dos coincidencias en archivos de trabajo de `.opencode/` introducidos por el commit `6c840b7`. Confirma con el dueño si las credenciales siguen activas y rótalas si corresponde. Acuerda el saneamiento con los colaboradores. Sobre un clon de trabajo con respaldo, `git filter-repo --path .opencode/ --invert-paths` retira ese directorio de todo el historial y cambia los SHA afectados. Verifica ese clon con `gitleaks git --redact --log-opts="--all" .` y revisa los datos confidenciales antes de publicar. Usa los SHA del historial saneado en los pasos siguientes.
3. El dueño cambia el repositorio a público y lo transfiere a PINGESO-CIVIL con el nombre del servicio. Ajusta el remoto con `git remote set-url origin https://github.com/PINGESO-CIVIL/<servicio>.git`. Pide protección de main y permisos al ayudante.
4. Abre el PR del Hito 1 con el commit de mocks como punta y fusiónalo antes de incorporar el Hito 2. Confirma `calidad`, `seguridad` e `imagen` en verde para ese commit en main.
5. Crea `git tag -a hito-1 <SHA> -m "Entrega Hito 1"` y ejecuta `git push origin refs/tags/hito-1`. Comprueba el run del tag.
6. Publica la release desde `hito-1`, usa las [notas](releases/hito-1.md), enlaza el run y adjunta el `openapi.yaml` de ese tag. Comparte la release con los consumidores.
7. Abre el issue Entrega Hito 1 con la plantilla del repositorio y enlaza la release.

## Hito 2

Los PR hacia `develop` ejecutan las comprobaciones de calidad, E2E, seguridad e imagen sin necesitar credenciales de SonarQube. No se omite ningún otro control. Los tres pasos de Sonar (validar configuración, escanear y comprobar umbrales) corren únicamente en el push del tag de release `hito-2`; el borrador sigue bloqueado si falla un requisito.

1. En SonarQube, crea o pide al ayudante el proyecto y su Quality Gate. Usa Standard Experience y configura, para código nuevo, 0 bugs, 0 vulnerabilidades, 100% de hotspots revisados, duplicación estrictamente menor que 3% y cobertura de al menos 60%. CI exige las cinco condiciones con medidas para su análisis. En GitHub configura `SONAR_HOST_URL` y `SONAR_PROJECT_KEY` como variables y `SONAR_TOKEN` como secreto. Añade el enlace del proyecto al README. Si el análisis se hace en una instancia local (sin esas variables en GitHub), CI deja un aviso, la release lo indica en sus notas y la captura del Quality Gate del mismo SHA va en el issue de entrega.
2. Incorpora el Hito 2 a main después de publicar `hito-1`. Define los datos reales del proveedor de identidad, confirma los encabezados y la cookie de sesión, y revisa los proveedores que declare el documento de componentes. Si el Hito 1 se integró con un commit distinto, incorpora los cambios posteriores mediante un PR nuevo sobre main.
3. Verifica los tres jobs en verde sobre el SHA final. Descarga los artefactos `evidencia-calidad-hito-2` y `sbom-cyclonedx`. El primer artefacto incluye la comparación con `hito-1`, cobertura E2E y log de la mutación.
4. En Actions, ejecuta manualmente **E2E sin protección de versión** contra el mismo código de Hito 2. Verifica que el run rojo muestre específicamente `respuestas [200 200], esperadas [200 409]`. Guarda su enlace.
5. Ejecuta `git tag -a hito-2 <SHA> -m "Entrega Hito 2"` y `git push origin refs/tags/hito-2`. Verifica el run del tag y publica el borrador creado por CI con las [notas](releases/hito-2.md), `openapi.yaml`, `sbom.cdx.json`, `oasdiff-hito-1.txt` y `e2e-identidad.json`.
6. Abre el issue Entrega Hito 2. Enlaza la release, Quality Gate de ese SHA, oasdiff, golden y run rojo. Si se necesita una excepción de Trivy, incorpora CVE, justificación, responsable y fecha de revisión en `.trivyignore.yaml`, con aprobación del ayudante antes de configurarla en los escaneos.

## Hito 3

El trabajo del Hito 3 está en la rama `hito-3/integracion`, creada desde `develop`. Incluye la corrección de Go 1.26.12 que `main` todavía no tiene, y por eso Trivy de las imágenes de `main` ya falla. Todos los pasos siguientes requieren push o permisos en GitHub.

1. **Cerrar el Hito 2 primero.** Fusiona `develop` en `main` por PR. Ejecuta CI manualmente en `main` y «E2E sin protección de versión» sobre ese SHA. Crea `git tag -a hito-2 <SHA> -m "Entrega Hito 2"`, publica el borrador de release que genera CI y abre el issue «Entrega Hito 2». Sin `hito-2`, el job `calidad` del tag `hito-3` falla a propósito porque no puede comparar el contrato.
2. Abre el PR `hito-3/integracion` → `develop` y luego `develop` → `main`. Verifica en verde `calidad`, `seguridad`, `imagen` y `E2E del entorno integrado`.
3. **Imágenes públicas.** El primer push a `main` publica `plantillas-api` y `plantillas-migrate`. Un admin de la organización abre cada paquete en GitHub → *Package settings* → *Change visibility* → *Public*, y en *Manage Actions access* le da acceso de escritura a este repositorio. Comprueba sin sesión: `docker logout ghcr.io; docker pull ghcr.io/pingeso-civil/plantillas-api:latest`.
4. **Issues cruzados.** Crea la etiqueta `integracion` y abre los borradores A (Reportes) y B (Usuarios) de [integración del Hito 3](integracion-hito-3.md). Enlázalos desde el issue #20.
5. **SonarQube.** El análisis corre en cualquier tag `hito-*`. Si la presentación acepta la instancia local, guarda la captura del Quality Gate del SHA.
6. **Tag y release.** Crea `git tag -a hito-3 <SHA de main> -m "Entrega Hito 3"` y empújalo con `git push origin refs/tags/hito-3`. El run del tag publica las imágenes con el tag `hito-3`, publica `@pingeso-civil/plantillas-ui` (workflow «Publicar @pingeso-civil/plantillas-ui») y crea el borrador de release con los adjuntos de [las notas](releases/hito-3.md). Completa en las notas el SHA, los digests (`imagenes.txt`) y los enlaces a los runs.
7. **Issue «Entrega Hito 3».** Ábrelo con la plantilla del repositorio. Marca solo lo verificado y enlaza la release, los issues de integración, la captura de SonarQube, los reportes de Trivy y el run rojo del paso «El E2E falla sin Idempotency-Key».
