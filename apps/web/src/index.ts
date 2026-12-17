// Punto de entrada de @pingeso-civil/plantillas-ui: microcomponentes de Plantillas para que
// otros servicios (por ejemplo, Reportes) los monten sin el layout, las rutas ni el estado
// global de la app de desarrollo. Cada componente recibe un ApiContext con la URL base de la
// API de Plantillas; la sesión viaja en la cookie del proveedor de identidad (mismo origen).
export { default as TemplatesList } from "./components/templates-list/templates-list.vue"
export { default as TemplateEditor } from "./components/template-editor/template-editor.vue"
export { default as TemplateVersions } from "./components/template-versions/template-versions.vue"

export { listTemplates, deleteTemplate } from "./components/templates-list/templates-list.api"
export { getTemplate, createTemplate, updateTemplate } from "./components/template-editor/template-editor.api"
export { listVersions, getVersion } from "./components/template-versions/template-versions.api"
export { ApiError, errorMessage } from "./shared/http-client.api"

export type {
  ApiContext,
  Content,
  CreateTemplate,
  Paginated,
  Pagination,
  Template,
  UpdateTemplate,
  Version,
} from "./types/template"
