# Entrega

1. Confirma nombre, N, consumidores y proveedores con el documento de componentes. La guía de integración identifica al Motor de Reportes como consumidor previsto.
2. Verifica el historial con `gitleaks git --redact --log-opts="--all" .`. Los dos hallazgos identificados en `.opencode/index/` corresponden al UUID usado para coordinar un proceso local. Los archivos ya se retiraron de la rama de entrega. El escaneo del historial todavía detecta el commit de origen. Si su saneamiento requiere reescribir ramas compartidas, coordínalo con el equipo y el ayudante.
3. El repositorio ya está en PINGESO-CIVIL. Confirma con el ayudante la protección de `main` y los permisos del equipo.
4. Abre el PR del Hito 1 con el commit de mocks como punta y fusiónalo antes de incorporar el Hito 2. Confirma `calidad`, `seguridad` e `imagen` en verde para ese commit en main.
5. Crea `git tag -a hito-1 <SHA> -m "Entrega Hito 1"` y ejecuta `git push origin refs/tags/hito-1`. Comprueba el run del tag.
6. Publica la release desde `hito-1`, usa las [notas](releases/hito-1.md), enlaza el run y adjunta el `openapi.yaml` de ese tag. Comparte la release con los consumidores.
7. Abre el issue Entrega Hito 1 con la plantilla del repositorio y enlaza la release.
