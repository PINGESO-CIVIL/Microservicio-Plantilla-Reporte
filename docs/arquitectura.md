# Arquitectura y propiedad de datos

`cmd/api` ensambla el router, la autenticación y el repositorio. La petición sigue Handler → Service → Repository. Los handlers sólo llaman al service. `internal/api` contiene los DTOs y la política de rutas generada. El almacenamiento se inyecta mediante la interfaz Repository.

Plantillas es dueño de las plantillas y sus versiones. Las identidades pertenecen al proveedor de identidad, y Plantillas guarda referencias UUID del propietario y autor. El servicio accede exclusivamente a su propio almacenamiento.

El Hito 1 usa identidades y almacenamiento simulados localmente. La guía de integración identifica al Motor de Reportes (PT1) como consumidor previsto de las plantillas versionadas. La lista oficial de consumidores y proveedores, el nombre del servicio y el número de puerto se confirman con el documento de componentes de la sección.

La estructura actual separa `apps/api` y `apps/web`. El cotejo con la plantilla oficial del curso está pendiente.
