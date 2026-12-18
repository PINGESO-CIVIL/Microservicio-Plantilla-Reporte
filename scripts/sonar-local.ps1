<#
  SonarQube local para la entrega del Hito 3 (Plantillas de reporte).

  Requisitos: Docker Desktop abierto y git en el PATH. No toca tu working tree: exporta las ramas
  con `git archive` a %TEMP%\sonar-plantillas y analiza esa copia.

  Qué hace:
    1. Levanta SonarQube Community en http://localhost:9010 (contenedor "sonarqube-local").
    2. Crea el Quality Gate "PINGESO-Hito" con los umbrales del curso sobre código nuevo:
       0 bugs, 0 vulnerabilidades, 100 % de hotspots revisados, cobertura >= 60 %, duplicación < 3 %.
    3. Analiza la base (tag hito-2) para fijar la línea base de "código nuevo".
    4. Corre las pruebas con cobertura (Go unitarias + E2E con PostgreSQL, y vitest del frontend).
    5. Analiza la rama del Hito 3 y deja el resultado en coverage\sonar\ (resumen.md y JSON).

  Uso (desde la raíz del repositorio):
    powershell -ExecutionPolicy Bypass -File .\scripts\sonar-local.ps1
    powershell -ExecutionPolicy Bypass -File .\scripts\sonar-local.ps1 -Rama main      # otra rama o SHA
    powershell -ExecutionPolicy Bypass -File .\scripts\sonar-local.ps1 -Detener        # apaga todo
#>
param(
  [string]$Rama = 'hito-3/integracion',
  [string]$Base = 'hito-2',
  [int]$Puerto = 9010,
  [switch]$SinBase,
  [switch]$SoloReporte,
  [switch]$Detener
)
$ErrorActionPreference = 'Stop'
$Repo      = Split-Path -Parent $PSScriptRoot
$Proyecto  = 'plantillas-reporte'
$Gate      = 'PINGESO-Hito'
$Red       = 'sonar-plantillas'
$Sonar     = 'sonarqube-local'
$Pg        = 'sonar-plantillas-pg'
$Url       = "http://localhost:$Puerto"
$Trabajo   = Join-Path $env:TEMP 'sonar-plantillas'
$Salida    = Join-Path $Repo 'coverage\sonar'
$ClaveFile = Join-Path $Trabajo 'admin.txt'
$TestDb    = 'postgres://plantillas:local@' + $Pg + ':5432/plantillas_test?sslmode=disable'

function Paso($t) { Write-Host "`n==> $t" -ForegroundColor Cyan }
function Docker { & docker.exe @args; if ($LASTEXITCODE -ne 0) { throw "docker $($args -join ' ') falló ($LASTEXITCODE)" } }
function DockerQuieto {
  # Windows PowerShell 5.1 convierte el stderr redirigido en error; aquí solo importa el código de salida.
  $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
  try { & docker.exe @args 2>$null | Out-Null } finally { $ErrorActionPreference = $prev }
  return ($LASTEXITCODE -eq 0)
}

if ($Detener) {
  DockerQuieto rm -f $Sonar $Pg | Out-Null
  DockerQuieto network rm $Red | Out-Null
  Write-Host 'SonarQube local detenido y eliminado.'
  return
}

# ── 0. Requisitos ────────────────────────────────────────────────────────────────────────
Paso 'Comprobando Docker y git'
if (-not (DockerQuieto info)) { throw 'Docker no responde. Abre Docker Desktop y vuelve a ejecutar.' }
& git -C $Repo rev-parse --verify --quiet "$Rama^{commit}" | Out-Null
if ($LASTEXITCODE -ne 0) { throw "No existe la rama o commit '$Rama' en $Repo" }
$Sha = (& git -C $Repo rev-parse $Rama).Trim()
Write-Host "Analizando $Rama ($Sha)"
New-Item -ItemType Directory -Force $Trabajo, $Salida | Out-Null
if (-not (DockerQuieto network inspect $Red)) { Docker network create $Red | Out-Null }

# ── 1. SonarQube ─────────────────────────────────────────────────────────────────────────
Paso 'Levantando SonarQube (la primera vez descarga ~1 GB y tarda 1-3 minutos)'
if (DockerQuieto container inspect $Sonar) { Docker start $Sonar | Out-Null }
else {
  Docker run -d --name $Sonar --network $Red -p "127.0.0.1:${Puerto}:9000" `
    -e SONAR_ES_BOOTSTRAP_CHECKS_DISABLE=true sonarqube:community | Out-Null
}
$limite = (Get-Date).AddMinutes(6)
do {
  Start-Sleep 5
  try { $estado = (Invoke-RestMethod "$Url/api/system/status").status } catch { $estado = 'STARTING' }
  Write-Host "  estado: $estado"
} until ($estado -eq 'UP' -or (Get-Date) -gt $limite)
if ($estado -ne 'UP') { throw "SonarQube no quedó UP. Revisa: docker logs $Sonar" }

function Auth($clave) { @{ Authorization = 'Basic ' + [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes("admin:$clave")) } }
function Api($metodo, $ruta, $cuerpo = $null) {
  $p = @{ Method = $metodo; Uri = "$Url$ruta"; Headers = $script:H }
  if ($cuerpo) { $p.Body = $cuerpo }
  Invoke-RestMethod @p
}
function ApiTolerante($metodo, $ruta, $cuerpo) { try { Api $metodo $ruta $cuerpo | Out-Null } catch { } }

# Cambiar la clave por defecto de admin la primera vez y guardarla en %TEMP% (no en el repo).
if (Test-Path $ClaveFile) { $Clave = (Get-Content $ClaveFile -Raw).Trim() }
else {
  $Clave = 'Local-' + [guid]::NewGuid().ToString('N').Substring(0, 16) + '!9Aa'
  try {
    Invoke-RestMethod -Method Post -Uri "$Url/api/users/change_password" -Headers (Auth 'admin') `
      -Body @{ login = 'admin'; previousPassword = 'admin'; password = $Clave } | Out-Null
  } catch {
    # Instancia que ya existía: admin ya no usa la clave de fábrica.
    Write-Host '  Esta instancia de SonarQube ya tiene otra clave para admin.' -ForegroundColor Yellow
    $seg = Read-Host '  Clave de admin de tu SonarQube local' -AsSecureString
    $Clave = [System.Net.NetworkCredential]::new('', $seg).Password
    $ok = (Invoke-RestMethod "$Url/api/authentication/validate" -Headers (Auth $Clave)).valid
    if (-not $ok) { throw 'Clave de admin incorrecta.' }
  }
  Set-Content -Path $ClaveFile -Value $Clave -NoNewline
}
$script:H = Auth $Clave

Paso 'Configurando proyecto y Quality Gate'
# Standard Experience (bugs y vulnerabilidades), como pide el curso.
ApiTolerante Post '/api/settings/set' @{ key = 'sonar.multi-quality-mode.enabled'; value = 'false' }
ApiTolerante Post '/api/projects/create' @{ project = $Proyecto; name = 'Plantillas de reporte' }
ApiTolerante Post '/api/qualitygates/create' @{ name = $Gate }
$condiciones = @(
  @{ metric = 'new_bugs';                        op = 'GT'; error = '0' },
  @{ metric = 'new_vulnerabilities';             op = 'GT'; error = '0' },
  @{ metric = 'new_security_hotspots_reviewed';  op = 'LT'; error = '100' },
  @{ metric = 'new_coverage';                    op = 'LT'; error = '60' },
  @{ metric = 'new_duplicated_lines_density';    op = 'GT'; error = '2.99' }
)
$existentes = @((Api Get "/api/qualitygates/show?name=$Gate").conditions | ForEach-Object { $_.metric })
foreach ($c in $condiciones) {
  if ($existentes -notcontains $c.metric) { Api Post '/api/qualitygates/create_condition' ($c + @{ gateName = $Gate }) | Out-Null }
}
Api Post '/api/qualitygates/select' @{ gateName = $Gate; projectKey = $Proyecto } | Out-Null
ApiTolerante Post '/api/settings/set' @{ key = 'sonar.qualitygate.ignoreSmallChanges'; value = 'false'; component = $Proyecto }
Api Post '/api/new_code_periods/set' @{ project = $Proyecto; type = 'PREVIOUS_VERSION' } | Out-Null
$Token = (Api Post '/api/user_tokens/generate' @{ name = "local-$(Get-Date -Format yyyyMMddHHmmss)"; type = 'GLOBAL_ANALYSIS_TOKEN' }).token

function Exportar($ref, $dir) {
  if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }
  New-Item -ItemType Directory -Force $dir | Out-Null
  $tar = "$dir.tar"
  & git -C $Repo archive --format=tar -o $tar $ref
  if ($LASTEXITCODE -ne 0) { throw "git archive $ref falló" }
  & tar -xf $tar -C $dir
  if ($LASTEXITCODE -ne 0) { throw "tar falló al extraer $ref" }
  Remove-Item $tar
}
function Escanear($dir, $version, $extra = @()) {
  Docker run --rm --network $Red -v "${dir}:/usr/src" -w /usr/src sonarsource/sonar-scanner-cli `
    '-Dsonar.working.directory=/usr/src/.scannerwork' `
    "-Dsonar.host.url=http://${Sonar}:9000" "-Dsonar.token=$Token" "-Dsonar.projectKey=$Proyecto" `
    "-Dsonar.projectVersion=$version" '-Dsonar.scm.disabled=true' '-Dsonar.qualitygate.wait=false' @extra
}
function EsperarTarea($dir) {
  $task = (Get-Content (Join-Path $dir '.scannerwork\report-task.txt') | Where-Object { $_ -like 'ceTaskId=*' }) -replace '^ceTaskId=', ''
  do { Start-Sleep 3; $t = (Api Get "/api/ce/task?id=$task").task; Write-Host "  procesando: $($t.status)" }
  while ($t.status -in 'PENDING', 'IN_PROGRESS')
  if ($t.status -ne 'SUCCESS') { throw "El análisis terminó en $($t.status)" }
  return $t.analysisId
}

if (-not $SoloReporte) {
# ── 2. Línea base (código nuevo = cambios desde hito-2) ─────────────────────────────────
$tieneHistoria = @((Api Get "/api/project_analyses/search?project=$Proyecto").analyses).Count -gt 0
if (-not $SinBase -and -not $tieneHistoria) {
  Paso "Análisis base sobre $Base"
  $dirBase = Join-Path $Trabajo 'base'
  Exportar $Base $dirBase
  Escanear $dirBase $Base
  EsperarTarea $dirBase | Out-Null
}

# ── 3. Pruebas con cobertura de la rama a entregar ──────────────────────────────────────
$dir = Join-Path $Trabajo 'entrega'
Paso "Exportando $Rama"
Exportar $Rama $dir
New-Item -ItemType Directory -Force (Join-Path $dir 'coverage') | Out-Null

Paso 'PostgreSQL de pruebas y migraciones'
DockerQuieto rm -f $Pg | Out-Null
Docker run -d --name $Pg --network $Red -e POSTGRES_USER=plantillas -e POSTGRES_PASSWORD=local `
  -e POSTGRES_DB=plantillas_test postgres:16-alpine | Out-Null
$limite = (Get-Date).AddMinutes(2)
do { Start-Sleep 2 } until ((DockerQuieto exec $Pg pg_isready -U plantillas -d plantillas_test) -or (Get-Date) -gt $limite)
Docker build -q -f "$dir\db\migrate.Dockerfile" -t plantillas-migrate-sonar $dir | Out-Null
Docker run --rm --network $Red -e GOOSE_DRIVER=postgres -e "GOOSE_DBSTRING=$TestDb" plantillas-migrate-sonar

Paso 'Go: pruebas unitarias y E2E con cobertura (golang:1.26.12)'
$go = @'
set -euo pipefail
sed -i 's/\r$//' scripts/*.sh
mkdir -p coverage
(cd apps/api && go test -count=1 -covermode=atomic -coverprofile=/src/coverage/unit.cover ./cmd/... ./internal/...)
sed -i 's#^github.com/example/microservicio-plantilla-reporte/#apps/api/#' coverage/unit.cover
bash scripts/e2e.sh normal UTC
'@ -replace "`r", ''
Docker run --rm --network $Red -v "${dir}:/src" -w /src -e "TEST_DATABASE_URL=$TestDb" `
  golang:1.26.12-bookworm bash -c $go

Paso 'Frontend: vitest con cobertura (node:22.22.0)'
$web = @'
set -euo pipefail
npm ci --no-audit --no-fund
npm run test:cobertura
sed -i 's#^SF:src#SF:apps/web/src#' ../../coverage/web/lcov.info
'@ -replace "`r", ''
Docker run --rm -v "${dir}:/src" -w /src/apps/web node:22.22.0 bash -c $web

# ── 4. Análisis de la entrega ───────────────────────────────────────────────────────────
Paso "Análisis SonarQube de $Rama"
Escanear $dir 'hito-3' @('-Dsonar.go.coverage.reportPaths=coverage/e2e.cover,coverage/unit.cover')
$analisis = EsperarTarea $dir
DockerQuieto rm -f $Pg | Out-Null

} else {
  $analisis = (Api Get "/api/project_analyses/search?project=$Proyecto&ps=1").analyses[0].key
}

$qg = Api Get "/api/qualitygates/project_status?analysisId=$analisis"
$med = @()
foreach ($m in 'bugs','vulnerabilities','security_hotspots','security_hotspots_reviewed','coverage','duplicated_lines_density','code_smells','ncloc',
               'new_bugs','new_vulnerabilities','new_security_hotspots','new_security_hotspots_reviewed','new_coverage','new_duplicated_lines_density','new_lines',
               'reliability_issues','security_issues','new_reliability_issues','new_security_issues') {
  try { $med += (Api Get "/api/measures/component?component=$Proyecto&metricKeys=$m").component.measures } catch { }
}
$hot = $null; foreach ($q in "projectKey=$Proyecto", "project=$Proyecto") { if (-not $hot) { try { $hot = Api Get "/api/hotspots/search?$q&status=TO_REVIEW&ps=100" } catch { } } }
if (-not $hot) { $hot = [pscustomobject]@{ paging = [pscustomobject]@{ total = '?' } } }
$issues = $null; foreach ($q in "components=$Proyecto&types=BUG,VULNERABILITY", "componentKeys=$Proyecto&types=BUG,VULNERABILITY", "components=$Proyecto&impactSoftwareQualities=RELIABILITY,SECURITY") {
  if (-not $issues) { try { $issues = Api Get "/api/issues/search?$q&resolved=false&ps=100" } catch { } } }
if (-not $issues) { $issues = [pscustomobject]@{ total = '?' } }

$qg     | ConvertTo-Json -Depth 10 | Set-Content (Join-Path $Salida 'quality-gate.json') -Encoding UTF8
$med    | ConvertTo-Json -Depth 10 | Set-Content (Join-Path $Salida 'medidas.json') -Encoding UTF8
$hot    | ConvertTo-Json -Depth 10 | Set-Content (Join-Path $Salida 'hotspots-pendientes.json') -Encoding UTF8
$issues | ConvertTo-Json -Depth 10 | Set-Content (Join-Path $Salida 'bugs-vulnerabilidades.json') -Encoding UTF8

function Valor($m) { if ($null -ne $m.value) { $m.value } elseif ($m.period) { $m.period.value } elseif ($m.periods) { $m.periods[0].value } else { '—' } }
$filas = $med | Sort-Object metric | ForEach-Object { "| $($_.metric) | $(Valor $_) |" }
$conds = $qg.projectStatus.conditions | ForEach-Object { "| $($_.metricKey) | $($_.comparator) $($_.errorThreshold) | $($_.actualValue) | $($_.status) |" }
$resumen = @"
# SonarQube local · $Rama

- Commit: ``$Sha``
- Fecha: $(Get-Date -Format 'yyyy-MM-dd HH:mm')
- Quality Gate **$Gate**: **$($qg.projectStatus.status)**
- Panel: $Url/dashboard?id=$Proyecto

## Condiciones (código nuevo desde $Base)

| Métrica | Umbral | Valor | Estado |
| --- | --- | --- | --- |
$($conds -join "`n")

## Medidas

| Métrica | Valor |
| --- | --- |
$($filas -join "`n")

Hotspots pendientes de revisar: $($hot.paging.total). Bugs y vulnerabilidades abiertos: $($issues.total).
"@
Set-Content (Join-Path $Salida 'resumen.md') $resumen -Encoding UTF8

Write-Host ''
Write-Host "Quality Gate: $($qg.projectStatus.status)" -ForegroundColor ($(if ($qg.projectStatus.status -eq 'OK') { 'Green' } else { 'Red' }))
$qg.projectStatus.conditions | Format-Table metricKey, comparator, errorThreshold, actualValue, status -AutoSize
Write-Host "Hotspots por revisar: $($hot.paging.total)   Bugs/vulnerabilidades abiertos: $($issues.total)"
Write-Host "Resultado en $Salida\resumen.md"
Write-Host "Panel: $Url  (usuario admin, clave en $ClaveFile)"
Start-Process "$Url/dashboard?id=$Proyecto"
