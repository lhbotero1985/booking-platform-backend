# Progreso

Registro cronológico. Una entrada por tarea. No borrar entradas anteriores.

---

## 2026-11-18 · Fase 0 · T0.1 — Diagnóstico del repositorio

- **Estado:** ✅ Completada
- **Hallazgos:**
  - `booking-platform/` contiene solo `booking-platform-backend/` y `booking-platform-frontend/`,
    ambas vacías. No existen `infrastructure/`, `docs/` raíz ni `booking-platform.code-workspace`.
  - No había repositorio Git.
  - Herramientas: Git 2.30.1, Docker 27.2.0, Docker Compose v2.29.2. **Go no está instalado.**
    golangci-lint, govulncheck, sqlc, goose, task, pre-commit: no verificados / no instalados.
  - No hay trabajo previo que preservar.
- **Archivos modificados:** ninguno.
- **Pruebas:** no aplica.

## 2026-11-18 · Fase 0 · T0.2 — Git y base DevSecOps

- **Estado:** ✅ Completada
- **Archivos:** `.gitignore`, `.gitattributes`, `.editorconfig`, `.gitleaks.toml`,
  `.pre-commit-config.yaml`, `.github/workflows/secret-scan.yml`, `.github/dependabot.yml`,
  `.github/pull_request_template.md`, `SECURITY.md`.
- **Acciones:** `git init -b main` en `booking-platform-backend/`; commit inicial local
  (sin remoto, sin push).
- **Pruebas:** gitleaks **no se pudo ejecutar** (Docker Desktop apagado); revisión manual por grep
  sin hallazgos. Ver `docs/testing/test-results.md`.
- **Problemas:** Git local 2.30.1 es antiguo (2021); se recomienda actualizarlo.

## 2026-11-18 · Fase 0 · T0.3 — Documentación de arquitectura

- **Estado:** ✅ Completada (pendiente de aprobación)
- **Archivos:** `CLAUDE.md`, `README.md`, `docs/architecture/*` (11 documentos),
  `docs/adr/*` (15 ADR + índice), `docs/plan/*`, `docs/testing/*`, `docs/operations/*`.
- **Pruebas:** no aplica (sin código).
- **Próximos pasos:** T0.4 — revisión del usuario y respuesta a preguntas pendientes.

## 2026-11-18 · Fase 0 · T0.4 — Respuestas del usuario (parcial)

- **Estado:** 🟡 En curso (falta aprobación explícita de la Fase 0)
- **Respuestas:** P1 monorepo · P2 privado · P3 instalación autorizada.
- **Acciones:**
  - `.git` movido de `booking-platform-backend/` a `booking-platform/` (historial conservado).
  - Archivos transversales movidos a la raíz: `.github/`, `.gitignore` (ampliado para Node/Expo/
    Terraform), `.gitattributes`, `.editorconfig`, `.gitleaks.toml`, `.pre-commit-config.yaml`,
    `SECURITY.md`. Nuevos: `README.md` raíz, `booking-platform.code-workspace`.
  - ADR-0014 reescrito y **Aceptado** (monorepo).
  - Herramientas instaladas: Go 1.27.4 (winget), golangci-lint 2.15.0 (winget), Task 3.54.0
    (winget), govulncheck v1.10.0, goose v3.30.1, sqlc v1.31.1 (`go install`).
- **No instalado:** `pre-commit` (requiere Python; pendiente de autorización). Git sigue en 2.30.1.
- **Problemas:** primer `go install` de govulncheck falló por DNS (`lookup proxy.golang.org`);
  el reintento funcionó. Nota: abrir una terminal nueva para que el PATH incluya Go.

## 2026-11-18 · Fase 0 · T0.4 — Aprobación

- **Estado:** ✅ Fase 0 aprobada por el usuario.
- **Aclaración del usuario:** workspace local único, pero **dos repos en GitHub** (backend y
  frontend). Se devolvió `.git` y la configuración DevSecOps a `booking-platform-backend/`
  (historial conservado). ADR-0016 reemplaza a ADR-0014; ADR 0001–0015 aceptados.
- `README.md` y `booking-platform.code-workspace` quedan en la raíz del workspace sin versionar.

## 2026-11-18 · Fase 1 · T1.1 — Toolchain y esqueleto del proyecto

- **Estado:** ✅ Completada
- **Archivos:** `go.mod`, `Taskfile.yml`, `.golangci.yml`, `cmd/api/main.go`,
  `cmd/worker/main.go`, `internal/platform/buildinfo/{buildinfo.go,buildinfo_test.go}`,
  `.github/dependabot.yml` (gomod), `CLAUDE.md` (comandos).
- **Decisiones:** módulo `booking-platform-backend` (provisional); golangci-lint v2 con gosec,
  depguard (pureza del dominio), forbidigo (`fmt.Print` → slog) y goimports con prefijo local;
  solo se crean carpetas con contenido.
- **Pruebas:** `task check` completo en verde; regla depguard verificada con violación
  intencional (archivo temporal eliminado). Ver `test-results.md`.
- **Problemas:** `go test -race` no es ejecutable localmente (sin gcc/cgo en Windows); se
  ejecutará en CI (T1.8). gitleaks sigue pendiente de Docker Desktop.
- **Próximos pasos:** T1.2.

## 2026-11-18 · Fase 1 · Ruta del módulo y push

- Ruta del módulo cambiada a `github.com/lhbotero1985/booking-platform-backend`.
- gitleaks ejecutado con Docker activo: historial y directorio sin fugas.
- Remoto `origin` = `https://github.com/lhbotero1985/booking-platform-backend.git` (autorizado).
- **Push pendiente:** el primer `git push` quedó esperando credenciales (Git Credential Manager)
  y no completó; el reintento fue bloqueado por la política de permisos de Claude Code.
  El usuario debe ejecutar el push manualmente (ver next-task.md).

## 2026-11-18 · Fase 1 · T1.2 — Plataforma HTTP base

- **Estado:** ✅ Completada
- **Archivos:** `internal/platform/config/`, `internal/platform/logging/`,
  `internal/platform/httpx/` (problem, requestid, middleware, json, router + pruebas),
  `internal/app/http.go` (+ pruebas), `cmd/api/main.go` (servidor con timeouts y apagado ordenado).
- **Implementación:** config por env con validación agregada (todos los errores a la vez);
  slog JSON con redacción de claves sensibles; RFC 9457 con `code` y `requestId`; middleware
  request-id, cabeceras de seguridad, access log (sin query string), recover (stack solo en log),
  CORS por lista exacta (preflight denegado → 403), límite de body (413); router stdlib con
  404/405 como problem+json; `GET /healthz`.
- **Pruebas:** ver `test-results.md` (lint 0, pruebas ok, cobertura ≥ 90 %, smoke real).
- **Riesgos:** `-race` y SIGTERM pendientes de verificar en Linux (T1.3/T1.8).
- **Próximos pasos:** T1.3 (Docker + Compose).

## 2026-11-19 · Fase 1 · T1.3 — Docker y Docker Compose (DEV)

- **Estado:** ✅ Completada
- **Archivos:** `deploy/docker/Dockerfile`, `deploy/compose/docker-compose.dev.yml`, `.env.example`,
  `.dockerignore`, `Taskfile.yml` (docker:build, up, down, logs, trivy), `.github/dependabot.yml`
  (docker, docker-compose), `cmd/api` y `cmd/worker` (`time/tzdata` embebido), `CLAUDE.md`.
- **Decisiones:** imagen final distroless/static nonroot; contenedor read-only, sin capabilities,
  no-new-privileges, límites de memoria/pids; puertos solo en 127.0.0.1; PostGIS 17-3.5;
  puerto DEV 55432 (5432 ocupado por PostgreSQL nativo); Trivy 0.58.1 con DB desde GHCR.
- **Pruebas:** ver `test-results.md` (stack arriba, healthz, nonroot, SIGTERM limpio, Trivy 0 HIGH/CRITICAL).
- **Problemas:** DNS intermitente en la máquina (Docker y Go); se mitiga con reintentos.
  Push a GitHub aún pendiente (lo debe ejecutar el usuario).
- **Próximos pasos:** T1.4.

## 2026-11-19 · Fase 1 · Primer push a GitHub

- Regla `ask` para `Bash(git push *)` en `.claude/settings.local.json` (local, ignorado por Git):
  cada push muestra una confirmación al usuario.
- `git push -u origin main` ✅ — `main` publicado en GitHub con 7 commits (hasta T1.3).
- Pendiente: revisar el resultado del workflow `security` (gitleaks) en GitHub Actions.

## 2026-11-19 · Fase 1 · T1.4 — Base de datos, migraciones y readiness

- **Estado:** ✅ Completada (rama `feat/t1.4-database`)
- **Flujo Git:** desde esta tarea, cada tarea en rama `feat/…` → PR a `main` (ADR-0013).
  QA es un ambiente que despliega desde `main`, no una rama (explicado al usuario).
- **Archivos:** `internal/platform/db/` (pool, WithTx, errores PG), `internal/platform/migrate/`,
  `internal/platform/pgtest/` (testcontainers, solo tag `integration`), `db/migrations/`
  (`embed.go`, `00001_extensions.sql`), `internal/platform/config` (DATABASE_URL,
  DATABASE_MIGRATOR_URL, DB_MAX_CONNS, DB_CONNECT_TIMEOUT), `internal/app/http.go` (`/readyz`,
  `Deps`), `cmd/api/main.go` (subcomandos serve / migrate up|down|status), Dockerfile (COPY db),
  compose (DATABASE_URL), `.env.example`, Taskfile (`migrate`, `test:integration`),
  `.golangci.yml` (build tag integration, exclusión G101 en tests).
- **Dependencias nuevas:** pgx v5.13.0, goose v3.30.1, testcontainers-go v0.45.0 (+ postgres).
- **Decisiones:** la API arranca sin BD y `/readyz` lo reporta; `migrate down` prohibido en QA/PROD;
  el Down de 00001 no elimina postgis; timeouts de sesión (statement 15 s, idle in tx 30 s);
  roles `app_migrator`/`app_runtime` diferidos a Fase 3.
- **Pruebas:** ver `test-results.md` (unitarias, integración con PG real, E2E compose).
- **Problemas:** DNS intermitente en Docker y Go (reintentos).
- **Próximos pasos:** PR de la rama a `main`; T1.5 (SQLC).

## 2026-11-19 · Estrategia de ramas (ADR-0017)

- **Estado:** ✅ Documentada (sin cambios en GitHub)
- El usuario definió `main` / `qa` / `feature/*` / `hotfix/*`; reemplaza el flujo trunk-based de
  ADR-0013. Archivos: `docs/adr/0017-branching-strategy-main-qa.md`, `docs/adr/README.md`,
  `docs/adr/0013-…` (nota), `docs/architecture/devsecops.md` §1, `CLAUDE.md`, `decisions.md`,
  `pending-questions.md` (P23–P26).
- Nueva regla: ningún merge, commit, push, PR ni despliegue sin autorización explícita.
- Pendiente de autorización: crear `qa` desde `main`, renombrar `feat/t1.4-database`,
  protección de ramas (requiere GitHub Pro en repo privado), PR de T1.4 → `qa`.

## 2026-11-19 · Fase 1 · T1.5 — SQLC

- **Estado:** ✅ Implementada y probada en `feature/t1.5-sqlc` (creada desde `feat/t1.4-database`).
  **Sin commit**: pendiente de autorización del usuario.
- **Archivos:** `sqlc.yaml`, `db/queries/platform/extensions.sql`,
  `internal/platform/db/platformq/` (generado), `internal/platform/db/db_integration_test.go`,
  `Taskfile.yml` (`sqlc`, `sqlc:check`), `CLAUDE.md`.
- **Decisiones:** esquema leído de las migraciones Goose; driver pgx/v5; overrides globales
  uuid → google/uuid, timestamptz → time.Time (punteros si nullable); un paquete generado por
  módulo.
- **Pruebas:** ver `test-results.md`.
- **Próximos pasos:** autorización de commit/push/PR; luego T1.6 (River).

## 2026-11-19 · Integración en `qa` y ajustes de GitHub

- Rama `qa` creada desde `main`; `feat/t1.4-database` renombrada a `feature/t1.4-database`.
- GitHub CLI 2.105.0 instalado y autenticado.
- PR #3 (T1.4) → `qa`: gitleaks ✅, squash merge `e8b33e6`.
- PR #4 (T1.5, apilado) cerrado automáticamente por GitHub al borrarse su base; rama rebasada
  sobre `qa` (build, vet, lint, tests, `sqlc diff` ✅) y reemplazado por PR #5 → `qa`:
  gitleaks ✅, squash merge `67f3739`.
- PRs #1 (PostGIS 17→18) y #2 (actions/checkout 4→7) de Dependabot cerrados: apuntaban a
  `main` y #1 es un salto mayor de PostgreSQL. `.github/dependabot.yml` ajustado
  (`target-branch: qa`, ignorar mayores de postgis) en `feature/dependabot-qa`.
- Protección de ramas: ninguna (decisión del usuario).
- Nota: `main` local tiene 2 commits de docs no publicados, ya incluidos en `qa` vía #3; se
  alineará con `origin/main` en el primer PR `qa` → `main`.
## 2026-11-19 · Fase 1 · T1.6 — River

- **Estado:** ✅ Implementada y probada en `feature/t1.6-river` (desde `qa`). **Sin commit**:
  pendiente de autorización.
- **Archivos:** `internal/platform/jobs/` (clientes insert/worker, colas default/notifications/
  maintenance, `PingArgs`/`PingWorker`, pruebas de integración), `db/migrations/00002_river.sql`
  (generado con River CLI v0.51.2, sin la versión 1), `cmd/worker/main.go`,
  `internal/platform/config` (`WORKER_SHUTDOWN_TIMEOUT`), `internal/platform/pgtest` (reintentos),
  `sqlc.yaml` (`omit_unused_structs`), compose (servicio `worker`), `.env.example`.
- **Dependencias nuevas:** river v0.51.2 + riverpgxv5.
- **Decisiones:** esquema River como migración Goose (un solo sistema de migraciones); worker
  no arranca con migraciones pendientes; soft stop con timeout y luego cancelación; la API aún
  no usa el cliente de inserción (llegará con los módulos que encolan).
- **Pruebas:** ver `test-results.md`.
- **Pendiente de autorización:** commit/push/PR de T1.6; merge del PR #6 (Dependabot).
- **Próximos pasos:** T1.7 (OpenAPI 3.1).

## 2026-11-19 · Integración de T1.6 y PR #6

- PR #6 (Dependabot → `qa`) squash merge `1eaf3af`.
- T1.6: commit, rebase sobre `qa` (conflictos solo de docs, conservadas ambas partes), PR #7,
  gitleaks ✅, squash merge `e90d6a3`. El clasificador de permisos bloqueó `--delete-branch`;
  la rama `feature/t1.6-river` quedó en local y remoto (borrado pendiente de confirmación).

## 2026-11-19 · Fase 1 · T1.7 — Contrato OpenAPI 3.1

- **Estado:** ✅ Implementada y probada en `feature/t1.7-openapi` (desde `qa`). **Sin commit**:
  pendiente de autorización.
- **Archivos:** `api/openapi.yaml`, `api/spec.go` (embed), `api/spec_test.go`,
  `internal/app/contract_test.go`, `Taskfile.yml` (`openapi:lint`; `test:integration` con
  `DOCKER_HOST` explícito), `go.mod`/`go.sum` (libopenapi, libopenapi-validator).
- **Decisiones:** validación del spec y del contrato en Go (sin imagen Docker extra); 404/405
  como respuestas genéricas `Problem` no listadas por operación; esquemas de seguridad
  declarados (bearer opaco, cookie `__Host-session`) para aplicarse desde la Fase 2.
- **Pruebas:** ver `test-results.md`.
- **Próximos pasos:** T1.8 (GitHub Actions CI).

## 2026-11-19 · Integración de T1.7 y limpieza de ramas

- PR #8 (T1.7) → `qa`: gitleaks ✅, squash merge `768a8d1`.
- Ramas fusionadas borradas (local y remoto) tras verificar que su contenido coincide con el
  squash en `qa`: `feature/t1.6-river`, `feature/t1.7-openapi`; local `feature/dependabot-qa`.
- El usuario pidió no mostrar diálogos de confirmación para acciones ya autorizadas en el chat.
  Claude no puede ampliar sus propios permisos (bloqueado); el usuario debe cambiar la regla
  `ask` → `allow` con `/permissions`.

## 2026-11-19 · Fase 1 · T1.8 — GitHub Actions

- **Estado:** 🟡 Implementada y validada localmente en `feature/t1.8-ci`; PR abierto para
  ejecutar el pipeline real (criterio de aceptación). Merge pendiente de autorización.
- **Archivos:** `.github/workflows/ci.yml`, `.github/workflows/security.yml` (reemplaza
  `secret-scan.yml`), `Taskfile.yml` y `.pre-commit-config.yaml` (gitleaks v8.30.1, Trivy 0.76.2),
  `docs/architecture/devsecops.md` §5.
- **Decisiones:** acciones fijadas por SHA; escáneres como imágenes por digest; versión de
  setup-go con ≥ 2 semanas; `-race` también en integración; security semanal.

## 2026-11-19 · Fase 1 · Integración de T1.8

- PR #9 (T1.8) → `qa`: los 6 jobs en verde; squash merge `bbf7626`; workflows `ci` y
  `security` también en verde sobre `qa`. Rama `feature/t1.8-ci` borrada (local y remoto).
- Commit y push en `feature/*`: autorización permanente del usuario (CLAUDE.md regla 9).

## 2026-11-19 · Fase 1 · T1.9 — Seguridad básica y cierre de fase

- **Estado:** ✅ Implementada en `feature/t1.9-phase1-closure`. Integración local no verificable
  (Docker Desktop detenido); queda a cargo del CI del PR.
- **Archivos:** `internal/app/server.go` (`NewHTTPServer`, `MaxHeaderBytes`), `cmd/api/main.go`
  (usa `NewHTTPServer`), `tests/security/baseline_test.go`, `Taskfile.yml` (`test:security`),
  `docs/plan/phase-1-closure.md`, `docs/plan/roadmap.md` (desglose Fase 2), `test-results.md`.
- **Resultado:** Fase 1 completa; **pendiente de aprobación del usuario** para cerrarla e
  iniciar la Fase 2.

## 2026-11-19 · Cierre de la Fase 1

- PR #10 (T1.9) → `qa`: 6/6 checks ✅, squash merge `1caba7d`.
- **Fase 1 aprobada por el usuario.** Inicio de la Fase 2 autorizado.

## 2026-11-19 · Fase 2 · T2.1 — Esqueleto del módulo identity

- **Estado:** ✅ Completada en `feature/t2.1-identity-skeleton` (commit y push con autorización
  permanente; PR y merge pendientes de autorización).
- **Archivos:** `db/migrations/00003_identity.sql`, `db/queries/identity/*.sql`, `sqlc.yaml`
  (entrada identity), `internal/modules/identity/{domain,application,interfaces/http,contract}/doc.go`,
  `internal/modules/identity/infrastructure/sqlcgen` (generado),
  `internal/modules/identity/infrastructure/schema_integration_test.go`, `.golangci.yml`
  (reglas application-layer, identity-module-boundary, identity-domain-inward,
  identity-application-inward), docs.
- **Decisiones:** expiración evaluada con el `now` de la aplicación (reloj inyectable) y no con
  `now()` de PostgreSQL; FK de `business_id` diferida a la Fase 4; CHECKs de defensa en
  profundidad (hash PHC argon2id, SHA-256 de tokens, E.164, formato de acción de auditoría).

## 2026-11-19 · Fase 2 · T2.1 integrada

- PR #11 → `qa`: 6/6 ✅, squash merge `a305183`. Rama `feature/t1.9-phase1-closure` borrada.

## 2026-11-19 · Fase 2 · T2.2 — Dominio de identidad y Argon2id

- **Estado:** ✅ Completada en `feature/t2.2-identity-domain-argon2` (commit y push; PR y merge
  pendientes de autorización).
- **Archivos:** `identity/domain/{errors,email,password,user}.go` + pruebas y fuzzing,
  `identity/application/ports.go` (`PasswordHasher`), `identity/infrastructure/argon2/` +
  pruebas, fuzzing y benchmarks, `internal/platform/config` (`ARGON2_*`), `.env.example`.
- **Decisiones:** `Password` no imprimible; límites de costo al decodificar hashes (anti-DoS);
  semáforo de concurrencia; `VerifyDummy` para no revelar emails registrados por tiempo de
  respuesta; política NIST sin reglas de composición; t=3 por defecto con calibración en QA.

## 2026-11-19 · Fase 2 · T2.2 integrada

- PR #12 → `qa`: 6/6 ✅, squash merge `ebc7f98`. Rama `feature/t2.1-identity-skeleton` borrada.
- Usuario: **verificación de email obligatoria** antes del primer login. Autorización permanente
  de commit/push escrita en `CLAUDE.md` (regla 9) y ADR-0017.

## 2026-11-19 · Fase 2 · T2.3 — Registro y verificación de email

- **Estado:** ✅ Completada en `feature/t2.3-register-verify-login` (commit y push; PR y merge
  pendientes de autorización). Login se movió a T2.4 (desglose actualizado en el roadmap).
- **Archivos:** migración `00004_email_verification.sql`, consultas, `platform/clock`,
  `platform/mail` (SMTP), dominio (`VerifyEmail`, `Token`), aplicación (puertos, errores de
  validación, `registration.go`, `apptest`), infraestructura (`postgres` store, `worker` job),
  `interfaces/http` (handlers), `internal/app` (módulos, `NewIdentityService`), `cmd/api`,
  `cmd/worker`, `httpx.DecodeJSON` (415), OpenAPI, config (`SMTP_*`, `PUBLIC_APP_URL`), compose
  (Mailpit, límites de memoria), `.env.example`, `.gitleaks.toml`.
- **Hallazgo corregido:** límite de memoria de la API (256 MiB) = Argon2 64 MiB × 4 concurrentes →
  riesgo de OOM; API a 512 MiB y `ARGON2_MAX_CONCURRENT=2` en DEV.

## 2026-11-19 · Fase 2 · T2.3 integrada

- Decisión del usuario: **QA simula los correos con Mailpit** (TLS SMTP obligatorio solo en
  PROD; UI de Mailpit en QA solo por túnel SSH). PR #13 → `qa`: 6/6 ✅, merge `969d6eb`.
  Rama `feature/t2.2-identity-domain-argon2` borrada.

## 2026-11-19 · Fase 2 · T2.4 — Login, sesiones y middleware de autenticación

- **Estado:** ✅ Completada en `feature/t2.4-login-sessions` (commit y push; PR y merge
  pendientes de autorización).
- **Archivos:** `identity/domain/session.go`, `identity/contract/principal.go`,
  `identity/application/session.go` (+ puertos, `apptest`), `identity/infrastructure/postgres`
  (sesiones), `identity/interfaces/http/auth.go` (login, logout, logout-all, `/me`,
  `RequireAuth` con CSRF por Origin), OpenAPI, `tests/security/auth_timing_test.go`,
  `.env.example` (`CORS_ALLOWED_ORIGINS` DEV).
- **Pendiente para Fase 3:** IP real detrás de Caddy (X-Forwarded-For solo desde el proxy).

## 2026-11-19 · Fase 2 · T2.4 integrada

- PR #14 → `qa`: 6/6 ✅, squash merge `7264966`. Rama `feature/t2.3-register-verify-login` borrada.

## 2026-11-19 · Fase 2 · T2.5 — Recuperación y cambio de contraseña

- **Estado:** ✅ Completada en `feature/t2.5-password-reset` (commit y push; PR y merge pendientes
  de autorización).
- **Archivos:** `db/queries/identity/password_reset.sql`, `identity/application/password.go`
  (+ puertos, `apptest`, `newToken` compartido), `identity/infrastructure/postgres` (reset, revocar
  otras sesiones), `identity/infrastructure/worker` (3 jobs de email), `identity/interfaces/http/password.go`,
  OpenAPI (3 operaciones), pruebas.
- **Endpoints:** `POST /api/v1/auth/password/forgot`, `POST /api/v1/auth/password/reset`,
  `POST /api/v1/me/password`.

## 2026-11-19 · Fase 2 · T2.5 integrada

- PR #17 → `qa`: 6/6 ✅, squash merge `af1a4ae`. Ramas `feature/t2.4-login-sessions` y
  `feature/t2.5-password-reset` borradas. PR de Dependabot #15 (`actions/checkout` 4→7) y #16
  (`postgis` 17→18) cerrados con autorización: apuntaban a `main` porque la configuración que los
  dirige a `qa` aún no está en `main`.

## 2026-11-19 · Fase 2 · T2.6 — RBAC y autorización por recurso

- **Estado:** ✅ Completada en `feature/t2.6-rbac` (commit y push; PR y merge pendientes de
  autorización).
- **Archivos:** `internal/platform/authz` (sentinelas), `internal/platform/httpx/authz.go`
  (`WriteAuthzProblem`, código `FORBIDDEN`), `identity/contract/authz.go` (roles, conjuntos,
  `Authorizer`, políticas puras), `identity/application/authz.go` (`RequireBusinessRole`,
  `RequirePlatformAdmin`, `MyMemberships`; puerto `ActiveMembershipsByUser`),
  `identity/infrastructure/postgres` (consulta de membresías), `apptest` (membresías),
  `identity/interfaces/http/memberships.go`, OpenAPI, `docs/architecture/security.md` (matriz).
- **Endpoint:** `GET /api/v1/me/memberships`.
- **Notas:** el patrón se prueba de extremo a extremo con rutas de prueba (403 mismo negocio,
  404 otro negocio idéntico a ruta inexistente, revocación inmediata) sin adelantar la Fase 4.
  La gestión de membresías (invitar, cambiar rol, revocar) llega con los negocios en la Fase 4.

## 2026-11-19 · Fase 2 · T2.6 integrada

- PR #18 → `qa`: 6/6 ✅, squash merge `76fc4f9`. Rama `feature/t2.6-rbac` borrada.

## 2026-11-19 · Fase 2 · T2.7 — Rate limiting y defensa contra fuerza bruta

- **Estado:** ✅ Completada en `feature/t2.7-rate-limiting` (commit y push; PR y merge pendientes
  de autorización).
- **Archivos:** `internal/platform/ratelimit` (token bucket y backoff), `internal/platform/httpx/ratelimit.go`
  (`ClientIP`, `ClientKey`, `RateLimit`, `WriteRateLimited`), `internal/platform/config`
  (`RATE_LIMIT_*`, `LOGIN_BACKOFF_*`), `internal/app` (`NewRateLimiters`, límite general con sondas
  exentas), `cmd/api`, `cmd/worker`, `identity/application/throttle.go` (+ `Login`,
  `ChangePassword`), `identity/interfaces/http` (límite estricto, 429), OpenAPI (`TooManyRequests`
  en 7 operaciones), `tests/security/bruteforce_test.go`, `.env.example`, `security.md`.
- **Comportamiento:** general 300/min (ráfaga 100) por cliente; estricto 10/min (ráfaga 10)
  compartido por los endpoints de credenciales y email; backoff de login desde el 5.º fallo
  (1 s → 15 min); 429 `RATE_LIMITED` con `Retry-After`, idéntico exista o no la cuenta.
- **Abiertos:** P28 (ataques distribuidos), P29 (NAT); IP real detrás de Caddy en la Fase 3.

## 2026-11-19 · Fase 2 · T2.7 integrada

- PR #19 → `qa`: 6/6 ✅, squash merge `9129419`. La rama `feature/t2.7-rate-limiting` sigue
  existiendo (borrado pendiente de autorización).

## 2026-11-19 · Fase 2 · T2.8 — Auditoría básica

- **Estado:** ✅ Completada en `feature/t2.8-audit` (commit y push; PR y merge pendientes de
  autorización).
- **Archivos:** `internal/platform/reqctx` (nuevo), `httpx/requestid.go` (request ID e IP en
  `reqctx`), `db/queries/identity/memberships_audit.sql` (`occurred_at` desde la aplicación) +
  sqlc, `identity/application/audit.go` (eventos, resultados, motivos, constructor,
  `auditDetached`, `emailFingerprint`), casos de uso instrumentados (`registration.go`,
  `session.go`, `password.go`, `authz.go`), puerto `Tx.AppendAudit`, `postgres` y `apptest`,
  `contract.Authorizer.RequirePlatformAdmin(ctx, p)`, pruebas, `security.md`.
- **Notas:** en DEV la IP auditada es la puerta de enlace de Docker; la IP real llega con Caddy
  (Fase 3). Retención/consulta en la Fase 12 (P30).

## 2026-11-19 · Fase 2 · T2.8 integrada

- PR #20 → `qa`: 6/6 ✅, squash merge `54f8513`. Rama `feature/t2.7-rate-limiting` borrada.

## 2026-11-19 · Fase 2 · T2.9 — Suite de seguridad y cierre de fase

- **Estado:** ✅ Completada en `feature/t2.9-security-closure` (commit y push; PR y merge
  pendientes de autorización). **Fase 2 pendiente de aprobación.**
- **Archivos:** `tests/security/auth_suite_test.go` (8 pruebas nuevas sobre el stack HTTP
  completo), `identity/infrastructure/worker/worker_test.go` (0 % → 100 %),
  `docs/plan/phase-2-closure.md` (entregables, checklist, revisión ASVS L2 V2/V3/V4, riesgos).
- **Hallazgos:** brechas ASVS frente a la política aprobada → P31 (mínimo 12 y lista de
  contraseñas filtradas), P32 (MFA para administradores), P33 (listado de sesiones). No se
  modificó la arquitectura aprobada: requieren decisión del usuario.

## 2026-11-19 · Fase 2 · T2.9 integrada y decisiones de cierre

- PR #21 → `qa`: 6/6 ✅, squash merge `32f7128`. Ramas `feature/t2.8-audit` y
  `feature/t2.9-security-closure` borradas.
- Decisiones del usuario: P31 → mínimo 8 y lista pequeña (se pidió 7; se advirtió que queda bajo
  NIST y el usuario eligió 8); P32 y P33 → Fase 12; **cierre de la Fase 2 aprobado**.

## 2026-11-19 · Fase 2 · T2.10 — Política de contraseñas (mínimo 8)

- **Estado:** ✅ Completada en `feature/t2.10-password-policy` (commit y push; PR y merge
  pendientes de autorización).
- **Archivos:** `identity/domain/password.go` (`MinPasswordLength = 8`, 30 contraseñas comunes de
  8–9 caracteres añadidas), `domain_test.go`, `api/openapi.yaml` (`minLength: 8` en 3 campos),
  `security.md`, `domain-model.md`, `phase-2-closure.md` (aprobada), roadmap, decisiones,
  preguntas pendientes.
- **Compatibilidad:** sin migración; las contraseñas existentes siguen siendo válidas.

## 2026-11-22 · Fase 2 · T2.10 integrada

- PR #22 → `qa`: 6/6 ✅, squash merge `d982e06`. Rama `feature/t2.10-password-policy` borrada.

## 2026-11-22 · Fase 3 · T3.1 — Preparación y endurecimiento del servidor QA

- **Estado:** ✅ Completada en `feature/t3.1-qa-server-bootstrap` (commit y push; PR y merge
  pendientes de autorización). Desglose de la Fase 3 aprobado por el usuario.
- **Infraestructura:** Droplet creado por el usuario; renombrado a `booking-qa` (autorizado). Las
  etiquetas no se pueden gestionar con las herramientas MCP disponibles (el usuario puede
  agregarlas en el panel). Redimensión a 2 GB pendiente de confirmar el precio real (P34).
- **Archivos:** `deploy/server/bootstrap.sh`, `docs/operations/server-bootstrap.md`,
  `.github/workflows/ci.yml` (shellcheck), `Taskfile.yml` (`task shellcheck`), roadmap (Fase 3),
  `deployment.md`, `qa-deployment.md`, decisiones, preguntas P34–P36.
- **Problemas:** Docker Desktop estaba detenido para shellcheck local → se inició y se reintentó.

## 2026-11-22 · Fase 3 · T3.1 integrada y decisiones

- PR #23 → `qa`: 6/6 ✅ (incluye shellcheck), squash merge `c4952dd`.
- Decisiones del usuario: P34 seguir con 1 GB y validar; P35 DuckDNS
  `booking-platform-col.duckdns.org` (resuelve a `174.138.92.121`, verificado); P36 solo `ufw`.

## 2026-11-22 · Fase 3 · T3.2 — Stack QA en Docker Compose

- **Estado:** ✅ Completada en `feature/t3.2-qa-compose-stack` (commit y push; PR y merge
  pendientes de autorización). **Stack desplegado y funcionando en el servidor QA.**
- **Archivos:** `deploy/compose/docker-compose.qa.yml`, `deploy/compose/qa/initdb/10-app-roles.sh`,
  `deploy/server/qa-env.sh`, `Taskfile.yml` (shellcheck de todos los scripts),
  `docs/operations/qa-deployment.md`, `database.md`, roadmap, decisiones, preguntas P34–P36.
- **Despliegue:** imagen `booking-platform-backend:qa-c4952dd` transferida por SSH; secretos
  generados en el servidor; migraciones 00001–00004 aplicadas con `app_migrator`.
- **Problemas:** fallo DNS local al construir la imagen (reintento OK); reloj del PC del usuario
  ~3,5 min adelantado (el servidor está sincronizado por NTP).

## 2026-11-22 · Fase 3 · T3.2 integrada

- PR #24 → `qa`: 6/6 ✅, squash merge `9bacd39`. Rama `feature/t3.1-qa-server-bootstrap` borrada.
- El usuario pidió configurar el despliegue desde GitHub al servidor (T3.4 + T3.5, tras T3.3).

## 2026-11-28 · Fuera de fase · Tipos de negocio y filtro de la búsqueda (G-07, G-08)

- **Estado:** ✅ en `qa` (PR #86, 2026-11-28, autorizado por el usuario) y validado en QA: E2E 275/275.
- **Decisiones del usuario:** lista administrable; hasta 3 tipos por negocio; obligatorio al crear;
  lista inicial de 10.
- **Hecho:** migración 00031 (`business_types` con la lista inicial, `businesses.type_keys` con
  `CHECK` e índice GIN); `types` obligatorio al crear (autoservicio y administrador) y editable con
  `PATCH /business/{id}`; `types` en `Business` y `PublicBusiness`; `GET /business-types`;
  `GET|POST /admin/business-types`, `PATCH /admin/business-types/{key}`; filtro `type` en
  `GET /businesses`. ADR-0022. OpenAPI: **124 operaciones**. README, overview, modelo de dominio y
  base de datos actualizados.
- **Cambio para el frontend:** crear un negocio exige `types`.
- **QA (2026-11-28):** CI 6/6; `release-qa` ✅; migración 00031 aplicada (10 tipos activos);
  `/readyz` 200. 1.ª corrida del E2E: 274 PASS y 1 fallo del script (la comprobación «crear sin
  tipo» gastaba un alta más y chocó con el límite de 10 por minuto: 429); se cambió por un `PATCH`
  que deja el negocio sin tipos (400 `REQUIRED`). 2.ª corrida: **275 PASS, 0 FAIL**.

## 2026-11-28 · Fuera de fase · Reseñas y calificaciones (G-18)

- **Estado:** ✅ en `qa` (PR #84, 2026-11-28, autorizado por el usuario) y validado en QA: E2E 266/266.
- **Decisiones del usuario:** solo con cita completada (30 días); negocio y profesional aparte; el
  dueño responde y el administrador oculta; invitación por correo al completar la cita.
- **Hecho:** módulo `scheduling` (dominio, casos de uso, SQL) y contrato `scheduling.Ratings`;
  `GET|PUT|DELETE /me/appointments/{id}/review`; `GET /businesses/{slug}/reviews`;
  `GET /business/{id}/reviews`; `PUT|DELETE …/reviews/{reviewId}/reply`;
  `POST /admin/reviews/{reviewId}/hide|unhide`; `rating` en `PublicBusiness` (detalle y búsqueda) y
  en los profesionales del catálogo; `review` y `reviewableUntil` en `MyAppointment`; correo
  `APPOINTMENT_REVIEW_REQUEST` y variable `APPOINTMENT_REVIEW_URL`. Migración 00030. ADR-0021.
  OpenAPI: **120 operaciones**.
- **QA (2026-11-28):** CI 6/6; `release-qa` ✅ (`405961b`); migración 00030 aplicada (tabla
  `appointment_reviews`); `/readyz` 200; E2E 266 PASS, 0 FAIL. Documentación general actualizada
  (README, overview, modelo de dominio, roadmap).
- **P45 resuelta (2026-11-28):** página `…/citas/calificar` configurada en QA y texto del correo
  aprobado por el usuario.

## 2026-11-27 · Fuera de fase · Imágenes del negocio y portafolio de los profesionales

- **Estado:** ✅ en `qa` (PR #82, 2026-11-28, autorizado por el usuario) y validado en QA: E2E 257/257.
- **Decisiones del usuario:** imágenes en el disco del servidor por ahora; el profesional maneja su
  portafolio y el dueño el de cualquiera; logo y portada solo el dueño; 10 imágenes por profesional.
- **Hecho:** `internal/platform/media` (procesar, guardar, servir); `PUT|DELETE /business/{id}/logo`
  y `/cover`; `GET|POST|PATCH|DELETE …/professionals/{pid}/portfolio`; `logoUrl`/`coverUrl` en
  `Business` y `PublicBusiness`; `portfolio` en el catálogo público; `GET /media/{key}`. Migración
  00029. Volumen `media` en los compose de QA y DEV; la imagen Docker crea `/data/media` a nombre de
  `nonroot`. ADR-0020. OpenAPI: **111 operaciones**.
- **QA (2026-11-28):** CI 6/6; `release-qa` ✅ (`75a37dd`); migración 00029 aplicada; volumen
  `booking-qa_media` a nombre de `65532:65532`; `/readyz` 200; E2E 257 PASS, 0 FAIL.
- **Pendiente:** P44 (respaldo del volumen o Spaces antes de PROD).

## 2026-11-27 · Fuera de fase · P-12 — Estadísticas del negocio y consolidadas

- **Estado:** ✅ en `qa` junto con P-11 (PR #80, un solo PR por decisión del usuario), desplegado
  y validado en QA: E2E 248/248 (tras corregir una espera del script en el bloque de enlaces del
  correo).
- **Hecho:** `GET /api/v1/business/{businessId}/stats` y `GET /api/v1/me/stats` (OpenAPI: **102
  operaciones**; esquemas `BusinessStats` y `StatsFigures`). Reglas en `scheduling/domain/stats.go`
  (cifras, series con todos los periodos, minutos de trabajo menos descansos y ausencias con el
  mismo cálculo de horario del motor). Contrato nuevo `professionals.Schedules` (horario actual y
  ausencias de cada perfil) y `identity.Memberships`; dos consultas SQL (citas del rango y primera
  visita completada de cada cliente) y el índice `appointments_business_start_idx`
  (migración 00028).
- **Decisiones del usuario:** ocupación con el horario actual; ausencias del cliente fuera de los
  minutos ocupados; profesionales inactivos con su horario desde que se creó el perfil; rango
  futuro con citas agendadas pero ingresos solo de las completadas; precio al agendar; `/me/stats`
  en cero sin negocios; sin acceso del administrador.

## 2026-11-27 · Fuera de fase · P-11 — Un dueño puede crear más negocios

- **Estado:** ✅ en `qa` (PR #80 con P-12), validado en QA (E2E 248/248).
- **Decisiones del usuario:** durante la demo una cuenta puede tener **hasta 2 negocios propios**;
  cada uno con su demo de 7 días; tope configurable (`OWNED_BUSINESS_LIMIT`, por defecto 2).
- **Hecho:** `ClaimOwnership` cuenta los negocios propios (bloqueo de la cuenta, igual que antes);
  409 `OWNED_BUSINESS_LIMIT` reemplaza a `ALREADY_OWNER`; `Idempotency-Key` opcional en
  `POST /api/v1/businesses` (migración 00027 `business_creation_keys`; clave por cuenta; la clave de
  una petición fallida no queda guardada); variable en `.env.example` y en el compose de QA.
  Enmienda en ADR-0018.
- **E2E:** el usuario de prueba crea su segundo negocio (repetición con la misma clave → el mismo),
  ambos en sus membresías, el tercero 409. Cada corrida deja dos negocios de prueba cuya demo vence.

## 2026-11-27 · Operación QA · Botón «Reagendar» de los correos hacia el portal

- **Estado:** `.env` de QA con `APPOINTMENT_RESCHEDULE_URL=https://booka-app-qa.duckdns.org/citas/reagendar`
  (respaldo `.env.bak-reschedule`); compose corregido en `qa` (PR #78, `efd1ea6`), desplegado y
  validado: E2E 239 PASS, 0 fallos; el botón «Reagendar» abre el portal.
- **Hallazgo:** el compose de QA no pasaba `APPOINTMENT_RESCHEDULE_URL` ni `APP_DOWNLOAD_URL` a los
  contenedores, así que ponerlas en el `.env` no tenía efecto (los contenedores no se recrearon).
  Ahora ambas van en `x-app-env` (vacías por defecto). Como `deploy.sh` toma el compose de la
  imagen, el cambio llega a QA con el despliegue del merge.
- **Verificado antes:** el portal sirve `/citas/reagendar` (200, `Referrer-Policy: no-referrer`;
  una ruta inexistente da 404).
- **E2E:** nueva comprobación opcional `RESCHEDULE_URL`: el botón «Reagendar» del correo apunta a
  esa página con `?token=`.

## 2026-11-26 · Fuera de fase · P-9 y P-10 — Horas libres del personal y citas de un cliente

- **Estado:** ✅ en `qa` (PR #76) y validada en QA: E2E 241/241. Aprobadas por el usuario con: respetar el límite de días; historial con
  próximas y pasadas por separado.
- **Hecho:** `GET /api/v1/business/{businessId}/availability` (mismo motor que la reserva del
  personal: sin anticipación mínima, publicado o no, con horizonte; `excludeAppointmentId`;
  PROFESSIONAL solo la suya) y `GET /api/v1/business/{businessId}/customers/{customerId}/appointments`
  (`scope=upcoming|past`, cursor; PROFESSIONAL solo su agenda). Consultas SQL nuevas sobre el
  índice `appointments_customer_idx` (sin migración). OpenAPI: **100 operaciones**.
- **Hallazgos:** el texto de P-9 decía "ignora el límite de días", pero la reserva del personal
  lo aplica; se respetó (decisión del usuario). La suite de aislamiento detectó validación antes
  de autorización (400 en vez de 404 en un negocio ajeno); corregido. El E2E esperaba el enlace
  de verificación en el dominio de la API; ahora usa `APP_URL` (P-6).

## 2026-11-26 · Fuera de fase · P-6 — Correos de identidad con la marca Booka

- **Estado:** ✅ en `qa` (PR #73) y validada en Mailpit de QA; `PUBLIC_APP_URL` de QA →
  `https://booka-app-qa.duckdns.org` (autorizado): los enlaces abren el portal.
  Propuesta P-6 del frontend, aprobada por el usuario con la opción A.
- **Hecho:** paquete compartido `internal/platform/mail/brand` (diseño de Booka: logo, tarjeta,
  botón principal, enlace también como texto, notas y pie; HTML + texto, todo escapado; solo
  enlaces http(s)). Los tres correos de identity (verificación, recuperación, contraseña cambiada)
  salen en HTML y texto (multipart); el puerto `Mailer` de identity pasa a `SendMessage`. La hora
  del aviso de contraseña cambiada se muestra en hora de Colombia (la cuenta no tiene zona).
- **Sin cambios** de API, tokens ni de los correos de citas (siguen con su plantilla).
- **Pendiente:** en QA, `PUBLIC_APP_URL=https://booka-app-qa.duckdns.org` cuando el frontend
  publique `/verify-email` y `/reset-password` (cambio en el servidor, requiere autorización);
  revisar los tres correos en Mailpit tras el merge.

## 2026-11-25 · Fase 7 · T7.10 — Cierre de la Fase 7

- **Estado:** ✅ **Fase 7 aprobada por el usuario (2026-11-25)**; PR de T7.10 a `qa` autorizado.
  El usuario se dedica ahora al frontend; la siguiente fase de backend queda sin iniciar.
- **Hecho:** pruebas de seguridad de punta a punta de los enlaces del correo (sin pistas entre
  códigos inutilizables, abrir no cambia nada, sin reflejo de la URL, límite de intentos, códigos
  fuera de los logs) y del webhook (firmas falsas o alteradas, verify token); cobertura;
  documento de cierre.
- **Hallazgo propio:** al integrar el PR #65 quedé en su rama y el commit de T7.9 se creó allí; lo
  detecté al crear el PR, lo llevé a su rama (árbol idéntico) antes de abrir el PR #70.
- **Pendiente externo:** las 6 plantillas de WhatsApp de Booka siguen `PENDING` en Meta.

## 2026-11-25 · Fase 7 · T7.9 — Preferencias de notificación y control de costos

- **Estado:** ✅ en `qa` (PR #70) y validada en QA: E2E 231/231.
- **Hecho:** preferencias del cliente por cuenta (WhatsApp y/o correo, al menos uno; recordatorios);
  correos del especialista sí/no (especialista o dueño); tope mensual de WhatsApp por negocio
  (admin de la plataforma, 500 por defecto) y tope diario global opcional; aplicados al enviar con
  motivos `CUSTOMER_OPTED_OUT`, `REMINDERS_OFF`, `PROFESSIONAL_OPTED_OUT`,
  `MONTHLY_LIMIT_REACHED`, `DAILY_LIMIT_REACHED`; migración 00026; 6 operaciones nuevas en
  OpenAPI; E2E.
- **Hallazgos:** la suite de aislamiento entre negocios detectó que la validación del cuerpo iba
  antes de la autorización (un extraño recibía 400 en vez de 404): ahora se autoriza primero. La
  prueba de migración de T7.8 suponía que 00025 era la última: ahora baja hasta deshacerla.
- **Otros:** PR #65 del agente del frontend (reintentos del smoke test por Caddy) integrado en
  `qa` tras resolver un conflicto en `test-results.md`; el script ya estaba instalado en el
  servidor (mismo SHA-256).

## 2026-11-25 · Fase 7 · T7.8 — Límite de reprogramaciones por cita

- **Estado:** ✅ en `qa` (PR #68) y validada en QA: E2E 218/218.
- **Hecho:** `bookingPolicy.maxCustomerReschedules` (0–10, 0 = sin límite, por defecto 2) en la
  gestión y la vista pública del negocio; contador `customerReschedules` en la cita (migración
  00025, reconstruido desde el historial); 409 `RESCHEDULE_LIMIT_REACHED` para el cliente (app,
  API y enlace del correo); el negocio mueve sin límite y sus cambios no cuentan; el correo omite
  "Reagendar" al llegar al límite y dice cuántos cambios quedan; resultado
  `RESCHEDULE_LIMIT_REACHED` en `appointment-links` y página "Ya no puedes cambiar la hora por
  aquí". E2E QA: el dueño fija 1 → segundo cambio del cliente 409.
- **Integración previa:** `qa` traía los PR #62–#64 (frontend) y #67 (ajuste del E2E de T7.7).

## 2026-11-25 · Fase 7 · T7.7 — Acciones desde el correo

- **Estado:** ✅ en `qa` (PR #66) y validada en QA: E2E 214/214.
- **Hecho:** botones Confirmar / Reagendar / Cancelar en los correos al cliente; códigos de un
  solo uso (acción `RESCHEDULE`, migración 00024); páginas de dos toques `/citas/*`; API
  `appointment-links/lookup|apply` para la pantalla de reagendar del frontend;
  `scheduling.RescheduleAsCustomer`; `PUBLIC_API_URL` y `APPOINTMENT_RESCHEDULE_URL`; E2E del
  flujo completo con los enlaces reales del correo en Mailpit. 92 rutas documentadas.
- **Hallazgos:** la base en memoria de las pruebas no unía transacciones anidadas (un enlace
  confirma la cita y ese cambio encola mensajes) y se bloqueaba; ahora se une como Postgres. La
  regla de OpenAPI (errores en `problem+json`) llevó a responder 200 en las páginas. El servicio
  `migrate` de QA valida la configuración completa: también recibe `PUBLIC_API_URL`.

## 2026-11-25 · Fase 7 · T7.6 — Correos de citas (Booka)

- **Estado:** ✅ validada en QA: PR #61 (squash `3cf9b43`), CI 6/6, E2E 209/209. Pendiente: el
  usuario aprobó el diseño (2026-11-25).
- **Hecho:** canal `EMAIL` (migración 00023); plan de mensajes con correo al cliente y al barbero
  (solo lo que hizo el cliente) y comprobante de la cancelación del cliente; dirección resuelta al
  enviar (`identity.Accounts`, ficha del cliente, cuenta del barbero); plantilla HTML + texto con la
  marca Booka; SMTP `multipart/alternative`; interruptor `NOTIFICATIONS_EMAIL_ENABLED`; remitente
  `Booka QA`; E2E con verificación en Mailpit.
- **Hallazgos:** `html/template` bloquea los enlaces `tel:` (se arma solo con dígitos y se marca
  como seguro); el enlace de WhatsApp sale del teléfono del negocio.
- **Ramas:** `feature/t7.6-push` borrada (autorizada). `feature/t7.6-appointment-emails` sigue en
  GitHub (integrada; borrarla requiere autorización).
- **Incidente:** el primer despliegue falló (SSH sin respuesta) porque el droplet estaba apagado
  para cambiarle recursos; al encenderlo se relanzó con éxito. El tamaño quedó igual (1 vCPU,
  2 GB, 70 GB).

## 2026-11-25 · Fase 7 · T7.5 — Webhook de WhatsApp

- **Previo:** el usuario cargó en el servidor `WHATSAPP_APP_SECRET` y
  `WHATSAPP_WEBHOOK_VERIFY_TOKEN` (verificados sin ver valores: formato correcto, 6 variables,
  archivo `600`).
- **Estado:** ✅ validada en QA: PR #60 (squash `8363924`), CI 6/6, E2E 203/203. Parte B hecha: el
  usuario registró el webhook en Meta y se suscribió a `messages`; la verificación de Meta llegó y
  se respondió 200 (2026-11-25 12:56 UTC). Pendiente: la prueba real de botones cuando Meta apruebe
  las plantillas.
- **Hecho:** `GET/POST /webhooks/whatsapp` (verificación y firma), `webhook_events`,
  `appointment_action_tokens`, índice único de `provider_message_id` (migración 00022); estados
  de entrega; botones del recordatorio con códigos de un solo uso; confirmación/cancelación como
  el cliente (`scheduling.CustomerReplies`); respuestas de sesión; jobs
  `process_webhook_item` y `send_reply`; el worker enlaza scheduling → notifications. 85 rutas.
- **Hallazgos:** gosec marcó el eco del `hub.challenge` (ahora solo número); el Meta falso de una
  prueba de T7.3 devolvía siempre el mismo id (ahora único por el nuevo índice).

## 2026-11-25 · Fase 7 · T7.4 — Recordatorios

- **Previo:** el usuario aprobó el texto de `recordatorio_cita` y decidió: sin recordatorio para
  citas confirmadas; inmediato si se agenda dentro de la ventana.
- **Estado:** ✅ PR #59 → `qa`: CI 6/6, squash `195faad`; `release-qa` ✅; E2E en QA **200/200**.
  El usuario creó `recordatorio_cita` en Meta (en revisión, como las 5 de T7.3).
- **Hecho:** tipo `APPOINTMENT_REMINDER`, `send_at` y unicidad por tipo (migración 00021); plan
  del recordatorio en la transacción del cambio con job River programado; revalidación al vencer
  (`APPOINTMENT_CONFIRMED`); plantilla con sus parámetros; `sendAt` en la vista del personal;
  `BookingPolicy` con la configuración de recordatorios. Los avisos inmediatos ya no llevan hora
  de programación (se detectó con el reloj fijo de las pruebas).

## 2026-11-25 · Fase 7 · T7.3 — Mensajes de la cita

- **Previo:** el usuario confirmó que recibió el "Hello World" de T7.2; aprobó los 5 textos y los
  creó en Meta (Utilidad, Spanish; "En revisión"); decidió que los botones Confirmar / Cancelar
  vayan solo en el recordatorio (T7.4).
- **Estado:** ✅ PR #58 → `qa` (merge autorizado sin esperar a Meta): CI 6/6, squash `641e69c`;
  `release-qa` ✅; E2E en QA **198/198** (sin envío real). Pendiente: E2E con `WHATSAPP_TEST_PHONE`
  cuando Meta apruebe las plantillas (siguen "En revisión").
- **Hecho:** `AppointmentState` con cliente, servicio, barbero, negocio, zona y motivo; contenido y
  fecha en español; las 5 plantillas con sus parámetros; tipo `APPOINTMENT_CREATED_BY_BUSINESS`
  (migración 00020); `GET /app` con `APP_DOWNLOAD_URL`; el worker lee negocios y profesionales.

## 2026-11-25 · Fase 7 · T7.2 — Cliente de WhatsApp Cloud API

- **Previo:** el usuario creó la app de Meta "booking-platform", registró su celular como
  destinatario de prueba (recibió el "Hello World"), generó un token permanente de usuario del
  sistema y cargó las 4 variables en `/opt/booking/qa/.env` (verificadas sin ver valores:
  formato correcto, archivo `600`). Decidió dejar el token en el servidor (no en GitHub) y no rotar
  las contraseñas de la base expuestas en una captura (riesgo aceptado).
- **Estado:** ✅ en `feature/t7.2-whatsapp-cloud-api` (commit y push; PR pendiente de autorización).
- **Hecho:** cliente `infrastructure/whatsapp` (plantilla `hello_world` hasta T7.3, clasificación de
  errores de Meta, sin datos sensibles en errores); configuración `WHATSAPP_ACCESS_TOKEN`,
  `WHATSAPP_PHONE_NUMBER_ID`, `WHATSAPP_BUSINESS_ACCOUNT_ID`, `WHATSAPP_API_BASE_URL`,
  `WHATSAPP_GRAPH_VERSION` con validación (lista blanca obligatoria fuera de PROD); elección
  Meta/simulado en el composition root; credenciales solo al worker en QA; E2E adaptado a la lista
  blanca y sección opcional con envío real; guía en `qa-deployment.md`.
- **Cierre:** PR #57 → `qa` autorizado: CI 6/6 ✅ (tras corregir un falso positivo de gitleaks),
  squash `d9b29bb`; `release-qa` ✅; worker con `provider=meta`; E2E en QA **203/203** con un
  WhatsApp real aceptado por Meta.

## 2026-11-24 · Fase 7 · T7.1 — Base de notificaciones

- **Previo:** PR #55 (T6.8) → `qa`: CI 6/6 ✅, squash `f7ce6f9`, rama borrada; `release-qa` ✅;
  E2E en QA **194/194**. Desglose de la Fase 7 aprobado (decisiones en `decisions.md`).
- **Estado:** ✅ en `feature/t7.1-notifications-foundation` (commit y push; PR pendiente de
  autorización).
- **Hecho:** módulo `notifications`; tabla `notification_messages` (migración 00019); contrato
  `scheduling.EventListener` llamado en la transacción de cada cambio; job River
  `notifications.send_message` con revalidación de la cita; envío simulado; `WHATSAPP_ENABLED` /
  `WHATSAPP_ALLOWLIST`; ruta `GET …/appointments/{appointmentId}/notifications` (82 rutas).
- **Pruebas:** dominio 100 %, aplicación 92,2 %; integración con PostgreSQL y River reales (el
  mensaje se deshace con el cambio; el worker real entrega); mutación detectada; E2E con 3
  comprobaciones nuevas.
- **Cierre:** PR #56 → `qa` autorizado: CI 6/6 ✅, squash `20ed86f`, rama borrada; `release-qa` ✅;
  E2E en QA **197/197**.

## 2026-11-24 · Fase 6 · T6.8 — Cierre de la Fase 6

- **Previo:** PR #54 (T6.7) → `qa`: CI 6/6 ✅, squash `b112f37`, rama borrada; `release-qa` ✅;
  E2E en QA **194/194**.
- **Estado:** ✅ en `feature/t6.8-phase6-closure`. **Fase 6 aprobada por el usuario
  (2026-11-24)**. P40 decidido (WhatsApp con el enlace de la app al agendar manualmente).
- **Revisión de las 7 pruebas de concurrencia del diseño:** 5 existían; faltaban las
  confirmaciones concurrentes (`TestConcurrentConfirmationsOnPostgres`) y la reserva en el cambio
  de horario de verano (`TestBookingAcrossDST`): agregadas y en verde.
- **Cobertura:** la aplicación de negocios había bajado a 81,9 % (funciones nuevas solo con
  integración) → pruebas unitarias agregadas, 90,2 %.
- **Aislamiento y credenciales:** guiadas por el contrato, cubren solas todas las rutas nuevas
  (39 + 24 operaciones; 66 autenticadas).

## 2026-11-24 · Fase 6 · T6.7 — Coherencia de la agenda

- **Previo:** PR #53 (T6.6) → `qa`: CI 6/6 ✅, squash `3106e54`, rama borrada; `release-qa` ✅
  (migración 18); E2E en QA **185/185**.
- **Estado:** ✅ en `feature/t6.7-agenda-coherence` (commit y push; PR pendiente).
- **Archivos:** contrato nuevo `scheduling/contract` (`AgendaGuard`); `scheduling/application/
  guard.go` (conflictos, por reasignar), query `ActiveAppointmentsDuring`; professionals: bloqueo en
  ausencias, `ConflictError`, `SetAgendaGuard`, verificación en ausencias y horario, HTTP 409 con
  la lista; `httpx.Problem.Conflicts`; `internal/app` (`LinkAgendaGuard`, dependencia `Bookable`);
  depguard (professionals puede usar `scheduling/contract`); OpenAPI (81 rutas); pruebas; E2E;
  Postman (paso 12).
- **Hallazgo:** la primera versión de la prueba de carrera reserva ∥ ausencia no detectaba la
  mutación "sin bloqueo" (ventana demasiado estrecha). Se hizo determinista con una pausa de 100 ms
  en el contrato entre la verificación y la escritura: ahora la mutación falla en la 1.ª ronda.

## 2026-11-24 · Fase 6 · T6.6 — Cambios de estado de la cita

- **Previo:** PR #52 (T6.5) → `qa`: CI 6/6 ✅, squash `66d3020`, rama borrada; `release-qa` ✅;
  E2E en QA **174/174**.
- **Plan aprobado por el usuario** (flujos, estados, permisos y 3 decisiones; "no vino" libera
  el horario).
- **Estado:** ✅ en `feature/t6.6-appointment-changes` (commit y push; PR pendiente).
- **Archivos:** migración `00018_appointment_changes.sql`; queries (`LockAppointment`,
  `UpdateAppointment` con versión, `AppointmentEvents`, id en citas activas); dominio
  `transitions.go`; aplicación `changes.go`; store PostgreSQL y en memoria; HTTP `changes.go` (10
  rutas); contrato `businesses.BookingPolicy` con los límites de horas; OpenAPI (80 rutas); pruebas
  (dominio, aplicación, contrato, PostgreSQL con concurrencia, aislamiento); E2E; Postman (paso 11).
- **Hallazgos:** mutación sin orden fijo de bloqueos → deadlock detectado por PostgreSQL (la
  prueba de reasignaciones cruzadas lo atrapa). Dos fallos de mis pruebas corregidos antes de
  correrlas (destinos ocupados entre sí; "no vino" sobre una hora ya pasada).

## 2026-11-24 · Fase 6 · T6.5 — Agenda y mis citas

- **Previo:** PR #51 (T6.4) → `qa`: CI 6/6 ✅, squash `15ac654`, rama borrada; `release-qa` ✅;
  E2E en QA **166/166** (registro con celular, cita manual rápida, 403 agenda ajena, 409).
- **Estado:** ✅ en `feature/t6.5-agenda` (commit y push; PR pendiente).
- **Archivos:** queries `AgendaAppointments`, `CustomerUpcomingAppointments`,
  `CustomerPastAppointments`; `domain/view.go`; `application/agenda.go`; store PostgreSQL y en
  memoria; `interfaces/http/agenda.go`; contratos `Roster` y `BusinessSummaries`; OpenAPI (3
  operaciones, esquemas `Agenda`, `AgendaItem`, `MyAppointment`, `MyAppointmentList`; 70 rutas);
  pruebas; E2E; Postman (paso 10); P40 en preguntas pendientes.
- **Problemas:** heredocs del shell (scripts a archivo); el entorno local temporal tomó los
  puertos por defecto (el DEV original estaba apagado, sin conflicto).

## 2026-11-24 · Fase 6 · T6.4 — Clientes del negocio y citas manuales

- **Previo:** PR #50 (T6.3) → `qa`: CI 6/6 ✅, squash `c05c951`, rama borrada; `release-qa` ✅;
  E2E en QA **157/157** (reserva, repetición, 409, 422, disponibilidad).
- **Decisión del usuario:** celular obligatorio al crear la cuenta (commit `7ce0354` en esta rama).
- **Estado:** ✅ en `feature/t6.4-manual-appointments` (commits y push; PR pendiente).
- **Archivos:** registro con celular (identity, OpenAPI, pruebas que registran cuentas);
  migración `00017_customers.sql`; queries de clientes; scheduling (`domain/customer.go`,
  `application/customers.go`, `application/manual.go`, enlace del cliente en la reserva desde la
  app, `interfaces/http/staff.go`, doble en memoria); contratos `businesses.BookingPolicyOf` y
  `professionals.Agenda.ProfessionalUserID`; OpenAPI (4 operaciones, esquemas `Customer` y
  `CustomerList`; 67 rutas); pruebas; E2E; Postman (paso 9); docs.
- **Ajuste del usuario (cita rápida):** el barbero escribe nombre, celular y correo (opcional)
  del cliente en la misma cita; se reutiliza por celular o se crea. Migración 00017 con `email`
  (aún no aplicada en QA, se ajustó antes del merge).
- **Problemas:** la cita manual validaba campos y clave antes de autorizar (otro negocio habría
  respondido 400): detectado por la suite de aislamiento, ahora la autorización va primero. Un
  fallo de DNS al construir la imagen local dejó la imagen anterior; se reconstruyó.

## 2026-11-24 · Fase 6 · T6.3 — Reserva del cliente

- **Previo:** PR #49 (T6.2) → `qa`: CI 6/6 ✅, squash `d90bd71`, rama borrada; `release-qa` ✅.
  E2E en QA **142/143**: la única falla fue del script (esperaba intervalo de 10 min, pero el
  mismo E2E lo cambia a 15; la API respondió 32 horas correctas). Corregido en esta rama.
- **Estado:** ✅ en `feature/t6.3-customer-booking` (commit y push; PR pendiente).
- **Archivos:** migración `00016_appointments.sql`; `db/queries/scheduling` + `sqlc.yaml`;
  identity (teléfono: dominio, query, caso de uso, `PUT /me/phone`, contrato `Customers`);
  contratos ampliados (`PublicBookingPolicyOf`, snapshot `catalog.BookableService`,
  `professionals.Agenda.LockAgenda`); scheduling (dominio `Appointment`, `booking.go`,
  disponibilidad con citas activas, store PostgreSQL, doble en memoria `schedtest`, HTTP
  `POST /appointments`); OpenAPI (2 operaciones, esquema `Appointment`, respuestas 422/503; 63
  rutas); pruebas; E2E; colección de Postman (paso 8: reservar); docs.
- **Hallazgo:** la matriz de credenciales de seguridad era una lista manual sin las rutas de la
  Fase 5; ahora se arma desde OpenAPI (48 operaciones autenticadas, todas 401).
- **Problemas:** heredocs largos del shell (scripts a archivo); mutaciones sobre archivos nuevos
  no se restauraban con `git checkout` (restaurados a mano y verificados); el E2E local no aplica
  (DEV usa enlaces `http://`), la validación E2E es en QA.

## 2026-11-24 · Fase 6 · T6.2 — Disponibilidad pública

- **Previo:** PR #48 (T6.1) → `qa`: CI 6/6 ✅, squash `3df9ed4`, rama borrada.
- **Estado:** ✅ en `feature/t6.2-public-availability` (commit y push; PR pendiente).
- **Archivos:** contratos `businesses.PublicBooking`, `catalog.Booking` (+ `ErrNotBookable`),
  `professionals.Agenda` (+ `DayAgenda`, `ErrProfessionalNotFound`) y sus implementaciones;
  `scheduling/application/service.go`, `scheduling/interfaces/http/handler.go`,
  `internal/app/scheduling.go`, `cmd/api`, OpenAPI (1 operación + esquema, 61 rutas), pruebas
  (unitarias, contrato, seguridad, integración), E2E, colección de Postman
  `docs/testing/postman/booking-platform-qa.postman_collection.json`, docs.
- **Pedido del usuario:** colección de Postman para validar en QA. Verificada con Newman contra un
  entorno local temporal (proyecto Docker aparte; el DEV existente tiene datos viejos que impiden
  la migración 6 y no se tocó): 3 corridas, 22 peticiones, 35 comprobaciones, 0 fallos. La
  verificación encontró y corrigió 3 errores **de la colección** (slug dentro de `business`, URL
  de QA fija en un script, 409 de "ya tengo negocio" borraba el id).
- **Problemas:** DEV local con datos de fases antiguas (FK de memberships en la migración 6);
  pendiente decidir si recrear su volumen (destructivo, solo datos sintéticos).

## 2026-11-24 · Fase 6 · T6.1 — Motor de disponibilidad

- **Previo:** PR #47 (T5.8) → `qa`: CI 6/6 ✅, squash `7a04094`, rama borrada; `release-qa` ✅;
  E2E en QA **135/135**. **Fase 5 aprobada.** Desglose de la Fase 6 aprobado con decisiones del
  usuario (P7, P8, P9, P11, P12 y retiro de barbero con citas por reasignar).
- **Estado:** ✅ en `feature/t6.1-availability-engine` (commit y push; PR pendiente).
- **Archivos:** `internal/modules/scheduling/domain/availability.go` (+ pruebas), `.golangci.yml`
  (fronteras de `scheduling`), roadmap, decisiones, preguntas, `availability-engine.md`,
  `booking-lifecycle.md`.
- **Problemas:** la regla del diseño "hora inexistente +1 h" hacía retroceder la conversión en
  Santiago (00:30 → 01:30, después de 01:00); se cambió a "instante del salto" (decisión
  registrada).

## 2026-11-24 · Fase 5 · T5.8 — Suite de aislamiento, E2E y cierre de la Fase 5

- **Previo:** PR #46 (T5.7) → `qa`: CI 6/6 ✅, squash `acceb44`, rama borrada; `release-qa` ✅.
  E2E en QA **135/135** (no aparece recién creado, aparece con oferta, catálogo público).
- **Estado:** ✅ en `feature/t5.8-phase5-closure` (commit y push; PR pendiente). **Fase 5 aprobada por el
  usuario (2026-11-24)**; siguiente: desglose de la Fase 6.
- **Archivos:** `tests/security/tenant_isolation_test.go` (IDOR dentro del propio negocio en las
  16 operaciones con ids de hijos + referencias ajenas en el cuerpo), `docs/plan/phase-5-closure.md`,
  roadmap, decisiones, resultados de pruebas.
- **Verificación:** mutación temporal (`ServiceByID` sin filtro por negocio) → la prueba nueva
  falla con 200 en GET/PATCH del servicio ajeno; restaurado.
- **Problemas:** govulncheck falló una vez por DNS (conocido); reintento OK.

## 2026-11-24 · Fase 5 · T5.7 — Vista pública de profesionales y servicios

- **Previo:** PR #45 (T5.6) → `qa`: CI 6/6 ✅, squash `1f9c95b`, rama borrada; `release-qa` ✅
  (migración 15). E2E en QA **129/130**: la única falla fue del script ("Corte + barba" como
  expresión regular, el `+` es comodín); la API respondió bien. Corregido en esta rama.
- **Estado:** ✅ en `feature/t5.7-public-catalog` (commit y push; PR pendiente).
- **Archivos:** contratos `businesses.PublicDirectory`, `professionals.Bookable`,
  `catalog.Offerings`; `businesses/application/public.go` (filtro y `PublicBusinessID`),
  `professionals` (`BookableProfessionals` + query), `catalog/application/public.go`,
  `catalog/interfaces/http/public.go`, query `ActiveAssignmentsIn`, `internal/app/catalog.go`
  (`LinkPublicCatalog`), `cmd/api`, `.golangci.yml`, `pgtest.SeedYumboID`, OpenAPI (1
  operación + esquema), pruebas (contrato, seguridad, integración), E2E, docs.
- **Problemas:** las pruebas de búsqueda existentes creaban negocios sin oferta → actualizadas
  para ofrecer servicios (y comprobar que un negocio sin barbero no aparece).

## 2026-11-24 · Fase 5 · T5.6 — Servicios que presta cada profesional

- **Previo:** PR #44 (T5.5) → `qa`: CI 6/6 ✅, squash `59447a3`, rama borrada; `release-qa` ✅
  (migración 14); E2E en QA **126/126**.
- **Estado:** ✅ en `feature/t5.6-professional-services` (commit y push; PR pendiente).
- **Archivos:** migración `00015_service_professionals.sql`; `professionals/contract`
  (`Directory`) e `IsProfessionalOf`; catalog: `application/professional_services.go`,
  `postgres/professional_services.go`, `http/professional_services.go`, queries, catalogtest;
  wiring (`internal/app/catalog.go`, `cmd/api`, pruebas), `.golangci.yml`, OpenAPI (2
  operaciones + 1 esquema), pruebas, E2E, docs.
- **Problemas:** sqlc no acepta un comentario entre `-- name:` y la consulta → comentario antes.

## 2026-11-24 · Fase 5 · T5.5 — Catálogo de servicios

- **Previo:** PR #43 (T5.4) → `qa`: CI 6/6 ✅, squash `facfa0c`, rama borrada; `release-qa` ✅
  (migración 13); E2E en QA **118/118**.
- **Decisión del usuario:** confirmadas las reglas del catálogo (duración en múltiplos de 5,
  precio en pesos enteros, solo el responsable gestiona).
- **Estado:** ✅ en `feature/t5.5-catalog` (commit y push; PR pendiente).
- **Archivos:** migración `00014_catalog.sql`; módulo nuevo `internal/modules/catalog/` (domain,
  application + catalogtest, postgres, sqlcgen, HTTP); `businesses/contract` (`Currencies`) y
  `CurrencyOf`; `internal/app/catalog.go`, `cmd/api`, `.golangci.yml` (fronteras de catalog),
  `sqlc.yaml`, OpenAPI (8 operaciones + 8 esquemas, etiqueta Catalog), pruebas, E2E, docs.
- **Problemas:** la prueba de aislamiento habría aceptado un 404 por un `{categoryId}` sin
  sustituir → ahora falla si queda un placeholder sin resolver.

## 2026-11-24 · Fase 5 · T5.4 — Ausencias e incapacidades

- **Previo:** PR #42 (T5.3) → `qa`: CI 6/6 ✅, squash `14a4b39`, rama borrada; `release-qa` ✅ al
  primer intento (migración 12); E2E en QA **110/110**.
- **Decisión del usuario:** ausencia = fecha y hora de inicio y fin + motivo; OWNER para todos,
  barbero las suyas; sin solapes garantizado por la BD; citas manuales en Fase 6.
- **Estado:** ✅ en `feature/t5.4-absences` (commit y push; PR pendiente).
- **Archivos:** migración `00013_professional_absences.sql`, `domain/absence.go`,
  `application/absences.go`, `postgres/absences.go`, `http/absences.go`, queries, proftest,
  OpenAPI (4 operaciones + 3 esquemas), pruebas de contrato/aislamiento/integración, E2E, docs.
- **Problemas:** la prueba del CHECK de 366 días usaba marzo→marzo (365 días) → 367 días.

## 2026-11-24 · Fase 5 · T5.3 — Horario semanal y descansos

- **Previo:** PR #41 (T5.2) → `qa`: CI 6/6 ✅, squash `1c05c0c`, rama borrada. `release-qa`: el
  primer intento de despliegue falló en el `docker pull` del servidor (`no matching manifest …
  not found`, justo tras publicar en GHCR; la imagen era un manifiesto simple válido y nada se
  tocó en el servidor); al relanzar el job ✅ (migración 11). E2E en QA **101/101**.
- **Decisión del usuario:** el OWNER define franjas y descansos de cada barbero; el barbero
  puede modificar sus propias franjas, descansos, incapacidades y agendar citas manualmente.
- **Estado:** ✅ en `feature/t5.3-weekly-schedule` (commit y push; PR pendiente).
- **Archivos:** migración `00012_professional_schedules.sql`, `domain/schedule.go`,
  `application/schedule.go`, `postgres/schedule.go`, `http/schedule.go`, queries, proftest,
  OpenAPI (2 operaciones + 4 esquemas), pruebas de contrato/aislamiento/integración, E2E, docs.
- **Problemas:** sqlc no admite repetir un parámetro con nombre en la misma consulta →
  `time '00:00' + make_interval(mins => @x)`.

## 2026-11-24 · Fase 5 · T5.2 — Profesionales

- **Previo:** PR #40 (T5.1) → `qa`: 6/6 ✅, `a92de2c`, desplegado (migración 10: en QA quedan
  solo OWNER y PROFESSIONAL); E2E **95/95**.
- **Estado:** ✅ en `feature/t5.2-professionals` (commit y push; PR pendiente).
- **Archivos:** migración `00011_professionals.sql`, módulo `internal/modules/professionals/`
  (domain, application + proftest con doble de identity por contrato, store, HTTP), identity
  contract `MemberEnsurer` y `MembershipChecker` (+ query `ActiveMembersAmong`),
  `internal/app/professionals.go`, `cmd/api`, `.golangci.yml`, `sqlc.yaml`, OpenAPI (4
  operaciones), pruebas, E2E, docs.
- **Problemas:** depguard bloqueó que las pruebas de professionals importaran la aplicación de
  identity → doble de identity solo por contrato en `proftest`.

## 2026-11-24 · Fase 5 · T5.1 — Quitar el rol MANAGER

- **Previo:** PR #39 (T4.7) → `qa`: 6/6 ✅, `5a9843e`, desplegado; flujo del dueño validado en
  vivo sin administrador; E2E **93/93**. **Fase 4 aprobada.** Desglose de la Fase 5 aprobado con
  las decisiones del usuario (actores, cuenta obligatoria del barbero, permisos del barbero,
  precio y duración únicos, combos como servicio).
- **Estado:** ✅ en `feature/t5.1-remove-manager-role` (commit y push; PR pendiente).
- **Archivos:** migración `00010_remove_manager_role.sql` (MANAGER → PROFESSIONAL, CHECK solo
  OWNER/PROFESSIONAL), identity contract/domain (sin `RoleManager` ni `RolesManagement`;
  `RolesStaff` = OWNER, PROFESSIONAL), listado de miembros solo OWNER, query de orden, OpenAPI
  (enums), pruebas, E2E, docs de seguridad, dominio y API.

## 2026-11-24 · Fase 4 · T4.7 — Cierre de la fase

- **Previo:** PR #38 (T4.6) → `qa`: 6/6 ✅, `f4db9ea`, desplegado (migración 9); E2E en QA
  **92/92**.
- **Estado:** ✅ en `feature/t4.7-phase-4-closure` (commit y push; PR y aprobación pendientes).
- **Archivos:** `httpx.Router.Patterns()`, `internal/app/http.go` (`newRouter`),
  `internal/app/contract_routes_test.go`, `tests/security/tenant_isolation_test.go`, pruebas
  de `subscriptions` (`SummaryOf`, `EntitledAmong`), `docs/plan/phase-4-closure.md`.
- **Resultado:** 39 rutas, todas documentadas; 6 operaciones `{businessId}` aisladas.
- **Revisión del usuario (no aprobó a la primera):** pidió validar que el dueño crea su barbería
  y empieza la demo sin que el administrador haga nada. Validado en vivo en QA (cuenta nueva,
  sin administrador: activa, demo, visible en la búsqueda). Ajuste aprobado: el alta por el
  administrador (opción de soporte) también nace `ACTIVE` con demo; documento de cierre
  reordenado con el flujo del dueño primero.

## 2026-11-24 · Fase 4 · T4.6 — Búsqueda pública de negocios

- **Previo:** PR #37 (T4.5) → `qa`: 6/6 ✅, `78ebf6f`, desplegado (migración 8); E2E en QA
  **87/87** (barbero agregado, cambio de rol, retiro, último OWNER).
- **Estado:** ✅ en `feature/t4.6-public-search` (commit y push; PR pendiente).
- **Archivos:** migración `00009_business_search.sql`, query `SearchActiveBusinesses`,
  subscriptions `EntitledAmong` (+ query `SubscriptionsOf`), businesses `application/public.go`
  (búsqueda con cursor y filtro por lote), `interfaces/http/public.go`, wiring, OpenAPI (2
  operaciones), pruebas, E2E.
- **Problemas:** el cursor se basaba en `strings.ToLower` de Go → se cambió a la clave que
  calcula PostgreSQL (`lower(name)`) para que coincida siempre; dos expectativas de prueba
  corregidas (orden por intercalación de la base; un ejemplo de `_` que sí aparecía en el texto).

## 2026-11-24 · Fase 4 · T4.5 — Miembros del negocio

- **Previo:** PR #36 (T4.4) → `qa`: 6/6 ✅, `ffb2eae`, desplegado; E2E en QA **79/79**.
  Decisión del usuario: siempre un responsable (OWNER), que puede agregar más responsables,
  barberos, y gestionar horarios/servicios/precios (Fase 5); cambio de dueño = nuevo responsable.
- **Estado:** ✅ en `feature/t4.5-business-members` (commit y push; PR pendiente).
- **Archivos:** migración `00008_multiple_owners.sql`, queries de membresías (upsert, listado,
  rol, bloqueo de OWNERs, revocar), identity contract (`Member`, `ErrLastOwner`,
  `ErrMemberNotFound`; se elimina `ErrOwnerExists`), application (`ListMembers`,
  `ChangeMemberRole`, `RemoveMember`), HTTP `business_members.go`, store, apptest, OpenAPI (4
  operaciones), pruebas, E2E, docs (modelo de dominio, base de datos, decisiones).
- **Problemas:** la prueba de esquema que exigía un único OWNER se actualizó a la nueva regla;
  `misspell` marcó "responsable" en comentarios en inglés → "person in charge".

## 2026-11-24 · Fase 4 · T4.4 — Gestión del negocio

- **Previo:** PR #35 (T4.3b) → `qa`: 6/6 ✅, `d69023f`, desplegado (migración 7; job de
  vencimiento ejecutado al arrancar el worker); E2E en QA **74/74**.
- **Estado:** ✅ en `feature/t4.4-business-management` (commit y push; PR pendiente).
- **Archivos:** identity `RequireBusinessRole` (PLATFORM_ADMIN en cualquier negocio, ADR-0018),
  businesses `domain.Apply` (actualización parcial validada con campos cambiados),
  `application/manage.go` (`GetManaged`, `UpdateBusiness`), `interfaces/http/manage.go`,
  subscriptions contract `Summaries`, wiring, OpenAPI (2 operaciones), pruebas, E2E.
- **Problemas:** un nombre de prueba basado en el prefijo temporal de UUIDv7 repetía valores
  (falso fallo) → nombres fijos.

## 2026-11-24 · Fase 4 · T4.3b — Alta autoservicio con demo de 7 días (ADR-0018)

- **Previo:** PR #34 (T4.3) → `qa`: 6/6 ✅, `c2c3d77`, desplegado; E2E en QA **70/70** con la
  cuenta admin (alta real de negocio). Decisiones del usuario: demo con reservas reales,
  retención 30 días, nueva Fase 11B de pagos, PLATFORM_ADMIN puede todo; MANAGER solo ve
  (propuesta sin objeción). ADR-0018 y plan actualizados (`a6e94b0`).
- **Estado:** ✅ en `feature/t4.3b-self-service-trial` (commit y push; PR pendiente).
- **Archivos:** migración `00007_subscriptions.sql`, módulo `internal/modules/subscriptions/`
  (domain, contract, application + subtest, store, worker periódico, HTTP admin),
  `identity` (`ClaimOwnership`, `LockUser`), `businesses` (`CreateOwnBusiness`, creación
  compartida con demo atómica, `POST /api/v1/businesses` con límite estricto), `cmd/api`,
  `cmd/worker` (job horario), `internal/app/subscriptions.go`, `.golangci.yml`, `sqlc.yaml`,
  OpenAPI (4 operaciones), pruebas, `scripts/e2e-qa.sh`, docs.
- **Problemas:** heredocs largos rompían el shell → scripts por archivo; hallazgos menores de lint.

## 2026-11-24 · Fase 4 · T4.3 — Alta de negocios por el administrador

- **Previo:** PR #33 (T4.2) → `qa`: 6/6 ✅, `b85b596`, desplegado (migración 6; `app_runtime`
  con INSERT en `businesses`). Decisión del usuario: el negocio nace pendiente hasta que el
  administrador lo active.
- **Estado:** ✅ en `feature/t4.3-business-onboarding` (commit y push; PR pendiente de
  autorización).
- **Archivos:** `internal/platform/db` (`ContextWithTx`, unión de transacciones),
  `identity/contract/members.go` + `application/members.go` (+ query `InsertMembership`, store,
  apptest), `businesses/application/service.go` + `biztest`, store (`ListBusinesses`, `WithinTx`
  con contexto), `businesses/interfaces/http`, `internal/app/businesses.go`, `cmd/api`, OpenAPI
  (5 operaciones), pruebas (unitarias, integración, contrato, seguridad), `scripts/e2e-qa.sh`.
- **Problemas:** un caso de prueba ambiguo (violaba dos reglas a la vez) eliminado; emails de
  prueba con el prefijo temporal de UUIDv7 colisionaban → sufijo aleatorio.

## 2026-11-24 · Fase 4 · T4.2 — Dominio y persistencia de negocios

- **Estado:** ✅ en `feature/t4.2-businesses` (commit y push; PR pendiente de autorización).
- **Archivos:** `db/migrations/00006_businesses.sql`, `db/queries/businesses/`, módulo
  `internal/modules/businesses/` (domain, application: puertos + `AllocateSlug`, infrastructure),
  `internal/modules/geography/contract` (`Places`), geography (`PlaceOfCity`, regla `IN_USE`,
  puerto `BusinessUsage`), `internal/app/geography.go`, `internal/platform/pgtest/fixtures.go`,
  `.golangci.yml`, `sqlc.yaml`, `go.mod` (`nyaruka/phonenumbers`), OpenAPI (409 `IN_USE`),
  pruebas, docs.
- **Hallazgos de las pruebas (corregidos):** el slug de respaldo `negocio` estaba en la lista de
  reservados → `mi-negocio`; el CHECK de coordenadas aceptaba solo latitud (un CHECK que da NULL
  pasa) → "ambas o ninguna" explícito; depguard bloqueó una prueba que cruzaba módulos → movida
  al composition root.

## 2026-11-23 · Fase 4 · T4.1 — Geografía

- **Desglose de la Fase 4 aprobado** (T4.1–T4.7). Decisiones: Colombia con Valle del Cauca
  (Cali, Yumbo) y Antioquia (Medellín, Itagüí); solo el administrador crea negocios; miembros por
  email.
- **Estado:** ✅ Implementada en `feature/t4.1-geography` (commit y push; PR pendiente de
  autorización).
- **Archivos:** `db/migrations/00005_geography.sql` (tablas + datos iniciales),
  `db/queries/geography/`, `db/queries/platform/audit.sql`, módulo
  `internal/modules/geography/` (domain, application, geotest, infrastructure, interfaces/http),
  `internal/platform/audit/`, `internal/app/geography.go`, `cmd/api` (rutas + comando
  `admin`), identity `SetPlatformAdmin` (+ query, store, apptest), `api/openapi.yaml` (9
  operaciones), `.golangci.yml` (fronteras del módulo), `sqlc.yaml`, pruebas (unitarias,
  integración, contrato, seguridad), `scripts/e2e-qa.sh` (geografía), docs.
- **Problemas:** ninguno relevante (un hallazgo de `gocritic` en una prueba, corregido).
- **Integrada:** PR #32 → `qa` (6/6 ✅, `0449274`), desplegada; administrador QA
  `admin@booking-qa.test` creado con el comando de operador; E2E 62/62 en QA.

## 2026-11-23 · Fase 3 · T3.8 — Cierre de la fase ✅ (Fase 3 aprobada)

- **El usuario aprobó el cierre de la Fase 3.** PR `qa` → `main` **pospuesto hasta el paso a
  producción** (decisión del usuario); no se crea tag por ahora.

- PR #30 (T3.7) → `qa`: 6/6 ✅, squash `d0f48b1`; desplegado automáticamente (`release-qa` ✅);
  rama borrada (autorizado). Argon2 t=2 activo; rehash verificado; E2E 52/52 en `d0f48b1`.
- `feature/t3.8-phase-3-closure`: `docs/plan/phase-3-closure.md`, `.github/workflows/release-tag.yml`.
- `main` está 25+ commits detrás de `qa` (primera integración); sin commits propios.
- PR de esta rama → `qa` autorizado (merge, despliegue y E2E sobre la imagen final).

## 2026-11-23 · Fase 3 · T3.7 — Validación E2E en QA

- **Estado:** ✅ en `feature/t3.7-qa-validation` (commit y push; PR pendiente de autorización).
  La configuración de Argon2 (t=2) se aplica al desplegar el merge.
- **Archivos:** `scripts/e2e-qa.sh` (nuevo), `Taskfile.yml` (shellcheck), `argon2_test.go`
  (t=2 en la calibración), `docker-compose.qa.yml` (`ARGON2_ITERATIONS=2`), `qa-deployment.md`,
  P27, decisiones.
- **Resultados:** E2E 52/52 por HTTPS público desde fuera (versión `9b169a9`); auditoría con IP
  real y sin secretos; Argon2 calibrado; memoria 599 MB + 62 MB swap.
- **Problemas:** primera corrida del E2E con 25 fallos, todos 429: el límite de autenticación
  (10/min por IP) frenó al propio script → ahora respeta `Retry-After`. `/tmp` del servidor es
  `noexec` (benchmark desde el home). Sin `jq` en Windows → E2E en contenedor Alpine.

## 2026-11-23 · Fase 3 · Despliegue automático operativo (cierre T3.4/T3.5) y T3.6 integrada

- `denied` en GHCR: el paquete sí lo creó el workflow (vinculado al repo); el rechazo vino del
  índice con atestación → PR #27 (`--provenance=false --sbom=false`).
- Segundo intento: push y pull OK; el servidor no pudo extraer `/deploy/qa` (`permission
  denied`): el BuildKit del runner aplicó `COPY --chmod=0644` a los directorios padre → PR #29
  (permisos explícitos en una etapa `stack` + verificación de extracción no-root en
  `release-qa` y en el job `container` de los PR).
- **Primer despliegue automático exitoso:** `5070757` (run 45268736830). Luego PR #28 (T3.6) →
  despliegue `9b169a9` (run 45269111095) ✅. `prune` borró 1 versión sin tag (resto del primer
  push fallido). Ramas de #27, #28 y #29 borradas (autorizado). P38 aceptado para QA (revisar en
  PROD). Imagen manual `qa-2d3f46c` borrada del servidor.

## 2026-11-23 · Fase 3 · T3.6 — Backups diarios de PostgreSQL

- **Previo:** PR #26 (T3.4/T3.5) → `qa`: 6/6 ✅, squash merge `40300ea`; rama borrada
  (autorizado). P37: seguir sin protección de ramas (decisión del usuario).
- **Primer `release-qa`:** ❌ build, Trivy y SBOM OK; el push a GHCR respondió `denied`; deploy
  omitido (QA sigue en `qa-2d3f46c`). Hallazgo adicional: el runner usa el almacén containerd de
  Docker y `docker build` añade atestaciones (índice de manifiestos) → corregido en
  `feature/t3.4-ghcr-push-fix` (`--provenance=false --sbom=false`). La causa del `denied`
  requiere ver los paquetes de la cuenta (pendiente con el usuario).
- **T3.6 estado:** ✅ Implementada en `feature/t3.6-db-backups` e instalada en QA.
- **Archivos:** `deploy/server/backup.sh` (→ `/usr/local/bin/booking-backup`),
  `deploy/server/systemd/booking-backup.{service,timer}`, `Taskfile.yml` (shellcheck),
  `backup-restore.md`, `qa-deployment.md`, decisiones, P37/P38.

## 2026-11-23 · Fase 3 · T3.4 + T3.5 — Despliegue desde GitHub a QA

- **Previo:** PR #25 (T3.3) → `qa`: 6/6 ✅, squash merge `e5aab0f`. Ramas borradas:
  `feature/t3.2-qa-compose-stack` (autorizado) y `feature/t3.3-caddy-https` (⚠️ sin autorización
  explícita; ya fusionada, recuperable desde el PR #25).
- **Estado:** ✅ Implementada en `feature/t3.4-deploy-from-github`; script del servidor probado
  en QA. La primera ejecución real del workflow ocurre al fusionar este PR en `qa`.
- **Archivos:** `.github/workflows/release-qa.yml`, `deploy/server/deploy.sh`,
  `deploy/docker/Dockerfile` (stack en `/deploy/qa/`), `.dockerignore`, `Taskfile.yml`
  (shellcheck), `qa-deployment.md`, `rollback.md`, `deployment.md`, `devsecops.md`, decisiones.
- **Servidor:** `/usr/local/bin/booking-deploy` instalado; llave de CI restringida en
  `authorized_keys`. **GitHub:** Environment `qa` (solo rama `qa`), secretos `QA_SSH_KEY`,
  `QA_SSH_KNOWN_HOSTS`, variable `QA_SSH_HOST`. La llave privada local se borró.
- **Problemas:** el login al registro tenía `ghcr.io` fijo (detectado con el registro de prueba)
  → se deriva de `REPO`; `qa` no tiene protección de rama en el plan Free (P37).

## 2026-11-22 · Fase 3 · T3.3 — Caddy, HTTPS e IP real del cliente

- **Estado:** ✅ Completada en `feature/t3.3-caddy-https` (commit y push; PR y merge pendientes
  de autorización). **QA disponible en https://booking-platform-col.duckdns.org.**
- **Archivos:** `internal/platform/httpx/realip.go` (+ pruebas), `config` (`TRUSTED_PROXIES`),
  `internal/app/http.go` (RealIP primer middleware), `tests/security/realip_test.go`,
  `deploy/compose/qa/Caddyfile`, `docker-compose.qa.yml` (Caddy, red `172.30.0.0/24`),
  `deploy/server/qa-env.sh` (`SITE_DOMAIN`), `.env.example`, `security.md`, `deployment.md`,
  `qa-deployment.md`, decisiones.
- **Despliegue:** imagen `qa-2d3f46c`; certificado Let's Encrypt (YE2) emitido al primer arranque.
- **Problemas:** el health check activo de Caddy marcaba la API caída durante el arranque (un
  bot recibió 503) → reemplazado por reintentos; DNS local intermitente → pruebas con `--resolve`;
  el socket de control SSH en el scratchpad excedía 108 bytes → `~/.ssh/bp-tun`.

## 2026-11-28 · Fase 11B · 11B.1 — Planes, una demo por cuenta y límite de profesionales (ADR-0023)

- **Estado:** ✅ en `feature/subscription-plans` (commit y push). PR pendiente de autorización.
- **Decisiones del usuario:** se cobra por negocio; el plan limita los profesionales activos (Solo
  1, Pro 5, Premium ilimitados); anual con 20 % de descuento; una demo por cuenta; bajar de plan se
  bloquea si sobran profesionales; renovación automática; pasarela simulada (Wompi o Mercado Pago
  en negociación).
- **Hecho:** migración 00032 (`plans` con los 3 planes, `subscriptions.plan_key`,
  `trial_owner_id` con índice único parcial, estado `PENDING_PAYMENT`, demo de los negocios
  existentes asignada al negocio más antiguo de cada dueño); el alta abre la demo o
  `PENDING_PAYMENT`; límite de profesionales activos con bloqueo de la suscripción (409
  `PLAN_LIMIT_REACHED`); `GET /plans`, `GET /admin/plans`, `PATCH /admin/plans/{key}`,
  `PUT /admin/businesses/{id}/subscription/plan` (409 `PLAN_TOO_SMALL`, `PLAN_INACTIVE`);
  `subscription.plan` y `maxProfessionals` en la vista del dueño. ADR-0023. OpenAPI: **128
  operaciones**. E2E de QA ampliado.
- **Cambio para el frontend:** el segundo negocio de una cuenta queda `PENDING_PAYMENT`; mostrar el
  plan, el límite y el error `PLAN_LIMIT_REACHED`; página de planes con `GET /plans`.
- **Pendiente:** PR, despliegue y E2E en QA; 11B.2 (pasarela simulada, cobro, webhooks) y 11B.3.
- **Preguntas abiertas:** P46.

## 2026-11-28 · Fase 11B · 11B.1 en QA

- PR #89 mezclado en `qa` (`9eac43a`, CI 6/6), rama borrada; `release-qa` ✅; migración 00032
  aplicada (versión 32, 3 planes; 336 demos existentes asignadas a su cuenta); `/readyz` 200.
- E2E en QA: **280/280** (comprobaciones de planes y `PENDING_PAYMENT` incluidas; bloque de
  administrador omitido por no tener sus credenciales en esta sesión).

## 2026-11-28 · Fase 11B · 11B.2 — Pago de planes con pasarela simulada (ADR-0024)

- **Estado:** ✅ en `feature/payments-simulated` (commit y push). PR pendiente de autorización.
- **Decisiones del usuario:** pagar durante la demo empieza el período al vencer la demo; cambio
  de plan o período inmediato con prorrateo; renovación automática con la tarjeta (11B.3).
- **Hecho:** migración 00033 (período pagado, saldo y tarjeta en `subscriptions`; `payments`;
  `payment_events`); puerto `PaymentGateway` y pasarela simulada (`fake`, rechazada en
  producción, página de pago con aprobar/rechazar/error y eventos firmados HMAC); checkout,
  webhook idempotente con bloqueo del pago y verificación de monto y moneda; prorrateo y saldo a
  favor; pagos del negocio; vista del dueño con período, saldo y tarjeta. Configuración
  `PAYMENT_GATEWAY`, `PAYMENT_WEBHOOK_SECRET`, `PAYMENT_RETURN_URL`. ADR-0024. OpenAPI: **134
  operaciones**. E2E de QA ampliado.
- **Cambio para el frontend:** página de planes con «Pagar» → `checkoutUrl`; página
  `/pagos/resultado` (recibe `businessId` y `paymentId`); mostrar período, renovación, saldo y
  tarjeta.
- **Pendiente:** PR, despliegue y E2E en QA; 11B.3 (renovación automática, `PAST_DUE`, avisos,
  retención). **Preguntas abiertas:** P46, P47.

## 2026-11-28 · Fase 11B · 11B.2 en QA

- PR #90 mezclado en `qa` (`fb6a48e`, CI 6/6), rama borrada; `release-qa` ✅; migración 00033
  aplicada; `/readyz` 200. E2E en QA: **289/289** (pago simulado de punta a punta).

## 2026-11-28 · Fase 11B · 11B.3 — Renovación, pago atrasado, avisos y retención (ADR-0025)

- **Estado:** ✅ en `feature/renewals-retention` (commit y push). PR pendiente de autorización.
- **Decisiones del usuario:** 3 reintentos en 3 días; borrado definitivo a los 30 días de vencida
  con aviso 7 días antes.
- **Hecho:** migración 00034; job `subscriptions.billing` (renovación con lease contra cobros
  dobles, `PAST_DUE`, reintentos, `EXPIRED`, avisos, retención y borrado); job
  `subscriptions.notice` (correos a los OWNER); `PaymentGateway.Charge` (simulada, con tarjeta que
  falla); `PurgeBusiness` en notificaciones, agenda, identidad y negocios + borrado de imágenes;
  `OwnerEmails` en el contrato de identidad; el worker monta el volumen de imágenes (compose DEV y
  QA). ADR-0025.
- **Pendiente:** PR, despliegue y E2E en QA. **Preguntas abiertas:** P46, P47, P48.

## 2026-11-28 · Fase 11B · 11B.3 en QA

- PR #91 mezclado en `qa` (`649547f`, CI 6/6), rama borrada; `release-qa` ✅; migración 00034
  aplicada; `/readyz` 200; primer `subscriptions.billing` completado sin errores (ninguna demo
  vencida en QA, ningún aviso de borrado). E2E en QA: **289/289**.
- **Pendiente:** cierre de la fase 11B (P46, P47 pasarela real, P48 borrado de negocios nunca
  pagados) y frontend de planes y pagos.
- **Decisiones del usuario (2026-11-28):** P48 correcto (se borran los negocios nunca pagados);
  P46: en la demo un negocio por cuenta y 5 especialistas (como está implementado); P47: la
  pasarela real se define al pasar a productivo.

## 2026-11-28 · Fase 11B · 11B.4 — Negocios pagados sin límite (ADR-0023, actualización)

- **Estado:** ✅ en `feature/unpaid-business-limit` (commit y push). PR pendiente de autorización.
- **Decisión del usuario:** "si paga puede tener los negocios que quiera"; precios anuales exactos.
- **Hecho:** se elimina `OWNED_BUSINESS_LIMIT` (identidad, configuración, compose QA,
  `.env.example`); migración 00035 `subscriptions.owner_id` (con relleno desde las membresías);
  `Trials.CheckNewBusiness` en el contrato de suscripciones (mismo bloqueo por cuenta): 409
  `UNPAID_BUSINESS_PENDING` mientras la cuenta tenga un negocio `PENDING_PAYMENT` (solo
  autoservicio). OpenAPI, E2E y pruebas actualizados.
- **Para el frontend:** el código `OWNED_BUSINESS_LIMIT` desaparece; ante 409
  `UNPAID_BUSINESS_PENDING` mostrar «Paga tu negocio pendiente para crear otro» con el botón de pago.

## 2026-11-28 · Fase 11B · 11B.5 — Cancelar la renovación automática (P-15, ADR-0026)

- **Estado:** ✅ en `feature/cancel-renewal` (sale de `feature/unpaid-business-limit`; commit y
  push). PR pendiente de autorización (un solo PR con 11B.4 y la documentación de 11B.3).
- **Pedido del usuario:** propuesta P-15 del frontend (G-32).
- **Hecho:** migración 00036 `cancel_at_period_end`; dominio `CancelRenewal`, `ResumeRenewal`,
  `RemovePaymentMethod`, `EndCanceled`; el job de renovación no cobra un plan cancelado y lo vence
  al fin del período; 3 endpoints (204); `cancelAtPeriodEnd` en el resumen; correo
  `RENEWAL_CANCELED`; auditoría; OpenAPI (137 operaciones) y E2E.
- **Pregunta abierta:** P49 (reembolso del tiempo no usado).
- **Para el frontend:** botón «Cancelar la renovación» con confirmación y «Tu plan termina el
  {periodEnd}; no se renovará» cuando `cancelAtPeriodEnd`; «Reanudar» mientras dure el período;
  «Quitar tarjeta».

## 2026-11-28 · Fase 11B · 11B.4 y 11B.5 en QA

- PR #92 mezclado en `qa` (`6661560`, CI 6/6); ramas `feature/cancel-renewal`,
  `feature/unpaid-business-limit` y `feature/docs-11b3-qa` borradas en el remoto; `release-qa` ✅;
  migraciones 00035 y 00036 aplicadas; `/readyz` 200. E2E en QA: **297/297** (tras dos intentos
  previos explicados en `test-results.md`).
- **Pendiente:** cierre de la fase 11B; P47 (pasarela real, en productivo) y P49 (reembolso al
  cancelar); frontend de 11B.4 y 11B.5.

## 2026-11-28 · Fase 11B cerrada

- **Aprobación del usuario:** fase 11B cerrada (11B.1–11B.5 en `qa`, último E2E 297/297).
- **P49 resuelta:** sin reembolso al cancelar; se usa el producto hasta el fin del período pagado.
- **Queda para productivo:** pasarela real (Wompi o Mercado Pago) y facturación DIAN (P47).
- **Siguiente:** la fase que el usuario autorice (roadmap: 12 — pruebas integrales y piloto).
- **Corrección (2026-11-28):** el CI del PR #93 encontró una carrera de datos real en
  `SlugFromName` (transformador de acentos compartido entre goroutines); corregida en el mismo PR,
  con prueba concurrente.

## 2026-11-28 · Tarea M1 — Métricas del administrador (ADR-0027)

- **Estado:** ✅ en `feature/admin-metrics` (sale de `qa`; commit y push). PR, despliegue y E2E en
  QA pendientes de autorización. No inicia la fase 12.
- **Pedido del usuario:** cantidad de negocios, negocios al día, ingresos por día, mes o año
  seleccionable y todas las métricas sugeridas (A1–A10, B1–B9, C1–C6).
- **Hecho:**
  - Migración 00037 con `billing_ledger` y `subscription_status_changes`. No tienen llave
    foránea ni datos personales, y las escribe el store en la misma transacción.
  - `internal/platform/period`, que maneja los rangos, la agrupación y la zona horaria.
  - Seis endpoints `GET /api/v1/admin/metrics/…`: `subscriptions`, `revenue`, `growth`,
    `businesses`, `activity` y `notifications`.
  - Contratos nuevos: `geography.CityNames`, `identity.UserCounter` y
    `professionals.Counter`.
  - OpenAPI (143 operaciones) y E2E (9 comprobaciones nuevas).
- **Para el frontend (portal administrador):**
  - Tablero con selector de rango y agrupación.
  - Montos en unidades menores, por moneda.
  - `null` en los porcentajes cuando no hay base.

## 2026-11-28 · Tarea M2 — Foto de perfil del profesional

- **Estado:** ✅ en `feature/admin-metrics` (misma rama que M1, decisión del usuario; commit y push).
  PR, despliegue y E2E en QA pendientes de autorización.
- **Pedido del usuario:** que cada profesional pueda subir su imagen para que se vea.
- **Hecho:**
  - Migración 00038: `professionals.photo_key`, con una restricción `CHECK` sobre la clave.
  - `PUT` y `DELETE …/professionals/{professionalId}/photo`: los usa el propio profesional o el
    OWNER. La imagen queda a 800 px, la anterior se borra y el cambio queda auditado.
  - `photoUrl` en el profesional y en el catálogo público.
  - La purga borra la carpeta `photos/` junto con el negocio.
  - OpenAPI (145 operaciones) y E2E (4 comprobaciones nuevas).
- **Para el frontend:**
  - Botón «Cambiar foto» en el perfil del profesional (en su app y en el portal del dueño).
  - Mostrar la foto recortada en círculo; sin foto, las iniciales.

## 2026-11-28 · Tareas M1 y M2 en QA

- PR #94 mezclado en `qa` (`4668c14`, CI 6/6 con `-race` y gitleaks). Despliegue `release-qa`
  exitoso; `readyz` 200, con las migraciones 00037 y 00038 aplicadas.
- E2E en QA: **302/302 PASS**, 0 fallos (antes 297; se suman 1 de métricas y 4 de la foto).
  - El bloque de administrador se saltó porque no se pasaron `ADMIN_EMAIL` ni `ADMIN_PASSWORD`.
    Por eso las comprobaciones de métricas como administrador aún no corrieron en QA.
  - Sin token, `/admin/metrics/*` responde 401.
- La rama `feature/admin-metrics` se conserva: borrarla requiere autorización.

## 2026-11-29 · Tarea M3 — Indicadores de adquisición y configuración

- **Estado:** ✅ en `feature/admin-metrics-m3` (commit y push). Faltan la autorización del PR, el
  merge, el despliegue y el E2E en QA.
- **Pedido del usuario:** revisar 8 indicadores contra lo que ya existía. Ya estaban 4:
  registrados, conversión de demo, MRR (valor actual) y churn. El resto se aprobó el 2026-11-29:
  - La definición de «configuración completa» propuesta.
  - Las citas cuentan vengan del cliente o del negocio.
  - El CAC va por canal.
  - Se incluye el MRR histórico.
- **Hecho (ADR-0028, migración 00039):**
  - `groupBy=week` en todas las métricas del administrador, de lunes a domingo, rotulada con su
    lunes.
  - Configuración completa:
    - El job horario `businesses.stamp_setups` del worker sella `setup_completed_at`.
    - La condición la da `catalog.Readiness`, que usa el nuevo `professionals.Scheduled`.
    - `GET /admin/metrics/setup`.
    - La migración llena con fecha aproximada los negocios que ya estaban completos.
  - Primera reserva real y citas reservadas por período en `/admin/metrics/activity`, con los días
    desde el registro (`BusinessSummary.CreatedAt`).
  - Canal de adquisición y gasto:
    - `acquisitionChannel` opcional al crear un negocio, guardado en `business_acquisitions`
      (`UNKNOWN` sin respuesta).
    - Gasto por mes, canal y moneda: `GET`/`PUT /admin/acquisition-spend` y `DELETE …/{id}`,
      auditados.
    - CAC por moneda y canal: `GET /admin/metrics/acquisition`, por mes o año.
  - `mrrSeries` en `/admin/metrics/revenue`, reconstruido con la historia.
  - OpenAPI con 150 operaciones (5 nuevas) y 11 comprobaciones nuevas en el E2E.
    - El gasto de prueba usa la moneda `XTS` y se borra al final.
- **Para el frontend:**
  - Selector «¿cómo nos conociste?» al crear un negocio.
  - Pantalla del gasto en el portal del administrador.
  - Tableros de configuración, primera reserva, CAC y MRR histórico.
- **Riesgos:**
  - Los negocios anteriores a 00039 cuentan como `UNKNOWN` en el CAC.
  - El sello de configuración puede llegar hasta una hora tarde.
  - La configuración y la primera reserva se pierden con la purga del negocio.

## 2026-11-29 · Tarea M3 en QA

- PR #96 mezclado en `qa` (`a6183ef`, CI 6/6). Despliegue `release-qa` exitoso; `readyz` 200 y
  migración 00039 aplicada.
- El job `businesses.stamp_setups` corrió al arrancar el worker y terminó bien. Selló 0
  negocios: ninguno de los 469 de QA tiene coordenadas, porque el E2E crea los negocios sin
  ubicación. El 0 es correcto según la definición.
- E2E en QA: **303/303 PASS**, 0 fallos (antes 302).
  - El bloque de administrador se saltó porque no se pasaron `ADMIN_EMAIL` ni `ADMIN_PASSWORD`.
    Por eso aún no corrieron en QA las 10 comprobaciones de M3 como administrador ni las de M1.
  - Sí corrieron el 403 de setup, CAC y gasto para un usuario normal, y el alta con
    `acquisitionChannel` (2 negocios `INSTAGRAM` registrados).
- La rama `feature/admin-metrics-m3` se conserva: borrarla requiere autorización.

## 2026-11-29 · E2E en QA con el bloque de administrador

- Con autorización del usuario, su cuenta de QA recibió `PLATFORM_ADMIN` (`api admin
  grant-platform-admin`, auditado). Desde M1 era la primera corrida del bloque de administrador.
- Resultado: 323 PASS, **11 FAIL**. Ninguno viene del backend ni de M3. Las 20 comprobaciones de
  métricas pasan, incluidas las 10 de M3 como administrador: gasto, CAC, `INVALID_GROUP_BY`,
  semana con MRR y configuración.
  - **10 fallos en cadena por los enlaces del correo de la cita.** El script tomaba el correo más
    reciente del cliente. Ese correo era a veces el aviso «Cancelaste la renovación» (11B.5), que
    llega después: fue una carrera de tiempos, porque en la corrida anterior pasó. Ahora el script
    busca, entre los correos nuevos, el que trae los enlaces.
  - **1 fallo por una expectativa desactualizada del bloque de administrador.** Esperaba la
    suscripción en `TRIALING`, pero desde 11B.2 el E2E paga Booka Pro antes y queda `ACTIVE`.
- La corrección del script está en `feature/m3-qa-docs`. Falta repetir el E2E desde `origin/qa`
  cuando se mezcle.

## 2026-11-29 · E2E completo en QA (con administrador)

- PR #97 mezclado en `qa` (`927d411`, CI 6/6, con shellcheck): la documentación de M3 y la
  corrección del E2E. Despliegue `release-qa` exitoso y `readyz` 200.
- E2E desde `origin/qa` con la cuenta `PLATFORM_ADMIN`: **334/334 PASS, 0 fallos**. Es la primera
  corrida completa con el bloque de administrador, que incluye las métricas M1 y M3.
- Se borraron las ramas `feature/admin-metrics-m3` y `feature/m3-qa-docs` (autorización del
  usuario).
- Pendiente del usuario: cambiar la contraseña de la cuenta de QA, que se compartió en el chat.

## 2026-11-29 · Plan de la fase 12 registrado

- A pedido del usuario se desglosó la fase 12 en el roadmap, sin ejecutar nada. Son cinco bloques:
  - A, seguridad: MFA de administradores y sesiones.
  - B, endurecimiento.
  - C, pruebas: carga, OWASP y recorrido completo.
  - D, operación: monitoreo y backup externo.
  - E, piloto.
- Decisión del usuario: se ejecuta **antes de salir a productivo**. Quedan abiertas P50 (cómo se
  hace el piloto) y P51 (qué tareas del bloque B).

## 2026-11-29 · Tarea P-17: foto del profesional en las citas

- Propuesta P-17 del frontend (G-34), aprobada por el usuario con tres decisiones:
  - Se hace antes de la fase 12.
  - `null` si el profesional ya no es reservable.
  - Se actualiza el estado de la P-17 en el documento del frontend.
- Implementación sin migración ni consultas nuevas:
  - `RosterEntry` (contrato de professionals) trae `PhotoKey`, solo para perfiles reservables. La
    membresía se consulta solo si algún perfil tiene foto.
  - Scheduling lo pasa a `AgendaItem` y `MyAppointment`.
  - El HTTP arma la URL con `media.URL`, igual que el catálogo.
- OpenAPI: `professionalPhotoUrl` en `AgendaItem` y `professional.photoUrl` en `MyAppointment`.
  `oasdiff breaking` contra `origin/qa`: 0 errores y 0 advertencias (5 avisos de campos nuevos).
- Pruebas:
  - `TestRosterPhoto` (unitaria).
  - `TestContractImages`: «Mis citas», su detalle, la agenda del dueño y la del barbero y las citas
    de un cliente, con foto, sin foto y con una foto nueva.
  - `TestImagesOnPostgres` (integración).
  - 4 comprobaciones nuevas en el E2E de QA.
- En `feature/professional-photo-appointments`; falta la autorización del PR, el merge, el
  despliegue y el E2E en QA.

## 2026-11-29 · Tarea P-17 en QA

- PR #100 mezclado en `qa` (`89bf32f`, CI 6/6). Despliegue `release-qa` exitoso; `readyz` 200.
- E2E desde `origin/qa` con la cuenta `PLATFORM_ADMIN`: **338/338 PASS, 0 fallos**. Las 4
  comprobaciones nuevas de la P-17 pasan: la foto en «Mis citas» y en la agenda (igual a la del
  catálogo) y `null` después de quitarla.
- La rama `feature/professional-photo-appointments` se conserva: borrarla requiere autorización.

## 2026-11-29 · Fuera de fase · Booka Clínica en un backend aparte (ADR-0034)

- **Decisión del usuario:** lo clínico vive en `clinical-platform-backend` (repositorio privado
  nuevo), no como módulo de este backend. Esqueleto técnico C1.0 creado allí (PR a su `qa`).
- **Archivos de este repo (solo documentación):** ADR-0034 (nuevo), enmienda del ADR-0016,
  `docs/adr/README.md`, `CLAUDE.md` (sección Repositorio), `roadmap.md` (fila C0–C13),
  `decisions.md`, `clinical-records-plan.md` §5.
- Al traer `origin/qa` a `feature/clinical-plan-docs`, las preguntas de Booka Clínica se
  renumeraron **P50–P54 → P52–P56** (P50 y P51 ya eran de la fase 12) y, al traer `origin/qa` en la C1.5, a **P54–P58** (P52 y P53 ya eran de qa).
- **Próximos pasos:** C0 (asesoría legal); luego C1.1 (token clínico que emite este backend), con
  aprobación propia.

## 2026-11-29 · Booka Clínica · C1.1 — Token clínico (ADR-0034)

- **Autorización:** el usuario aprobó la fase C1 de Booka Clínica y sus subfases (2026-11-29).
- **Estado:** ✅ en `feature/c1.1-clinical-token` (incluye la rama de documentación
  `feature/clinical-plan-docs`: plan de Booka Clínica y ADR-0034).
- **Archivos:** `identity/application/clinicaltoken.go` (caso de uso, auditoría
  `clinical.token_issued`), `identity/infrastructure/clinicaltoken` (firma Ed25519 y JWKS),
  `identity/interfaces/http/clinical.go` (rutas), `internal/app/clinical.go` (llave configurada,
  aleatoria en DEV/test o apagado), `cmd/api`, `config` (`CLINICAL_TOKEN_*`), `.env.example`,
  `api/openapi.yaml` (2 operaciones, 2 esquemas), `security.md` §1.x, dependencia
  `github.com/golang-jwt/jwt/v5` v5.3.1.
- **Pruebas:** unitarias del caso de uso, de la firma (verifica con el JWKS publicado; firma
  alterada rechazada) y de la configuración; contrato `TestContractClinicalToken`; la suite de
  seguridad cubre la ruta nueva (401 con 12 credenciales inválidas); prueba de punta a punta real
  con el backend clínico (ver `test-results.md`).
- **QA:** al desplegar, la función queda **apagada** (404) hasta configurar la llave en el
  servidor; no cambia nada para los usuarios actuales.
- **Próximos pasos:** **sin PR a `qa`**: el usuario decidió que nada de Booka Clínica va a QA por
  ahora (2026-11-29). C1.2 sigue en el repositorio clínico.

## 2026-11-29 · Bajas: ADR-0029 (conceptual)

- El usuario pidió la baja de cada actor, que exigen Apple y Google Play. Se resolvió primero la
  parte conceptual, sin código:
  - Dos opciones para el cliente, el profesional y el dueño:
    - Desactivar: reversible, sin límite.
    - Eliminar: 30 días para reactivar; luego se anonimiza y se conserva la historia de los
      negocios.
  - El dueño puede inactivar su negocio.
  - Se descartó un «Eliminar» que solo inactiva, porque no cumple con las tiendas ni con la Ley
    1581.
- Decisiones A–F aceptadas (ver `decisions.md`). Quedan abiertas en P52: el reembolso, el plazo de
  los negocios inactivos y la confirmación contable.
- Siguiente: presentar el plan de tareas.

## 2026-11-29 · ADR-0029 revisado (P52)

- El usuario resolvió P52:
  - Sin reembolso al inactivar.
  - Negocio inactivo congelado sin límite.
  - Registro mínimo de pagos.
- Además pidió revisar que quien no paga pierda los datos a los 30 días. Eso chocaba con la
  decisión D, que congelaba el negocio inactivo aunque venciera.
- Corregido con su aprobación: **el pago manda**.
  - El negocio inactivo se congela mientras tenga periodo pagado o demo vigente.
  - Vencido y sin pago, se borra a los 30 días con aviso (ADR-0025), también la demo.
- Sin código. Siguiente: presentar el plan de tareas.

## 2026-11-29 · Tarea: direcciones del cliente y búsqueda cercana (ADR-0030)

- Pedido del usuario, aprobado con sus decisiones:
  - Las direcciones sirven para buscar negocios cerca.
  - La búsqueda por cercanía entra en la tarea.
  - Hasta 10 direcciones por cuenta.
  - Se guardan las coordenadas del pin y el `placeId` (P53 abierta).
- La propuesta del frontend no estaba en GitHub (la rama `feature/address-map-base` no tenía
  cambios): se diseñó el contrato desde el backend.
- Implementación:
  - Migración 00040 `customer_addresses` en `identity`, con índices únicos parciales (una HOME, una
    WORK, una principal) y CHECKs.
  - `AddressStore` aparte del `Tx` de identidad.
  - Endpoints `/me/addresses`, auditados sin el contenido.
  - En `businesses`, la consulta `SearchActiveBusinessesNear` (`ST_DWithin` y `ST_Distance` sobre
    el índice GiST), con cursor por distancia y `distanceMeters` en `PublicBusiness`.
- Pruebas:
  - Unitarias de identity y businesses.
  - Contrato `TestContractAddresses`.
  - Integración `TestAddressesOnPostgres` y `TestNearSearchOnPostgres`.
  - 13 comprobaciones nuevas en el E2E.
  - `oasdiff`: 0 cambios incompatibles.
- Falta: autorización del PR, merge, despliegue y E2E en QA.

## 2026-11-29 · Direcciones en QA (PR #104)

- PR #104 mezclado en `qa` (`cbb5bdc`, CI 6/6). `release-qa` exitoso, `readyz` 200 y migración 40
  aplicada (`customer_addresses` existe).
- E2E desde `origin/qa` con la cuenta `PLATFORM_ADMIN`: **348 PASS, 3 FAIL**.
  - Las 13 comprobaciones nuevas de direcciones y búsqueda cercana pasan (búsqueda: 0 m).
  - Los 3 fallos son de métricas del administrador «de esta corrida» (growth, setup, CAC). Causa:
    el script calculaba la fecha de Bogotá con `TZ=America/Bogota date`, pero el contenedor alpine
    no tiene datos de zonas horarias e ignora `TZ`. Después de las 19:00 de Bogotá daba la fecha
    UTC (ya era 30) y los negocios de la corrida (29 en Bogotá) quedaban fuera del rango. Error
    previo del script, ajeno a las direcciones; se reprodujo en el mismo contenedor.
  - Corrección en `feature/e2e-bogota-date`: la fecha se calcula con UTC−5 fijo (Colombia no tiene
    horario de verano). Falta su PR y repetir el E2E.
- La rama `feature/customer-addresses` se conserva: borrarla requiere autorización.

## 2026-11-29 · E2E 351/351 tras corregir la fecha de Bogotá (PR #105)

- PR #105 mezclado en `qa` (`50151df`, CI 6/6); `release-qa` exitoso y `readyz` 200.
- E2E desde `origin/qa` con la cuenta `PLATFORM_ADMIN`: **351/351 PASS, 0 fallos**. Se corrió a
  las 22:30 de Bogotá (ya 30 en UTC), que es justo el caso que fallaba. Pasan las métricas de
  crecimiento, configuración y CAC, y las 13 comprobaciones de direcciones.
- Ramas `feature/customer-addresses` y `feature/e2e-bogota-date` borradas (autorización del
  usuario).

## 2026-11-29 · Bajas T1: negocio inactivo (ADR-0029)

- El usuario creía que las bajas ya estaban implementadas. Se verificó en `origin/qa` que solo
  existían los documentos (PR #102 y #103). Aprobó el plan T1–T4 y la decisión técnica de la
  reactivación.
- T1 implementada en `feature/business-inactivation`:
  - Migración 00041 (estado `INACTIVE`).
  - Contrato `identity.Passwords` (`ConfirmPassword`, con el freno de intentos).
  - `businesses`: `InactivateBusiness` / `ReactivateBusiness` y los endpoints.
  - `scheduling`: `CancelFutureAppointments` y 409 `BUSINESS_INACTIVE` para el personal.
  - `subscriptions`: la renovación no cobra al negocio pausado y vence el plan.
  - Cableado en `cmd/api` y `cmd/worker`.
- Pruebas:
  - Unitarias de dominio, identity, businesses, scheduling y subscriptions.
  - Contrato `TestContractBusinessPause`.
  - Integración `TestBusinessPauseOnPostgres`.
  - 8 comprobaciones nuevas en el E2E, al final, después del bloque de administrador.
- `oasdiff`: 0 errores y 10 advertencias, todas por el valor nuevo `INACTIVE` en el estado.
- Falta: autorización del PR, merge, despliegue y E2E en QA. Siguen T2, T3 y T4.

## 2026-11-29 · Bajas T2: desactivar y reactivar la cuenta (ADR-0029)

- El usuario decidió un solo PR para toda la tarea (T1–T4), con un commit por tarea.
- T2 implementada:
  - Migración 00042 (`DEACTIVATED` y `deactivated_at`).
  - `identity`: `DeactivateAccount`, `Reactivate`, 403 `ACCOUNT_DEACTIVATED` al iniciar sesión,
    correo `identity.send_account_notice` a la cuenta y a los dueños.
  - `scheduling`: `CancelCustomerFutureAppointments`, sin el plazo de cancelación.
  - `professionals`: `DeactivateProfilesOf`.
  - `businesses`: `PauseOwnedBy`.
  - Raíz de composición: `LinkAccountDeactivation`.
- El linter `exhaustive` encontró un caso real: un enlace de verificación viejo habría reactivado
  una cuenta desactivada. Corregido y probado.
- El E2E de la T1 usaba la sesión del barbero, que el bloque de coherencia ya había cerrado.
  Corregido: vuelve a iniciar sesión.
- Pruebas:
  - Unitarias: dominio, `TestDeactivateAccount` y `TestAccountDeactivatedNotice`.
  - Contrato `TestContractAccountDeactivation`: cliente, profesional y dueño.
  - Integración `TestAccountDeactivationOnPostgres`.
  - 9 comprobaciones nuevas en el E2E, con el barbero.

## 2026-11-29 · Bajas T3: eliminar la cuenta (ADR-0029)

- Implementación:
  - Migración 00043 (`PENDING_DELETION`, `DELETED`, `deletion_requested_at`).
  - `identity`: `RequestDeletion` y `PurgeDueAccounts`, con su trabajo periódico.
  - `AnonymizeAccount` en los stores de identity, notifications, scheduling, professionals y
    businesses, unidos en una transacción por `accountPurger` (raíz de composición, worker).
  - `subscriptions.PurgeOwnedBusiness` para la decisión B.
- Decisión técnica: teléfono ficticio +999 (reservado por la UIT) en las fichas y citas
  anonimizadas, porque la columna es obligatoria y única por negocio.
- Pruebas:
  - Unitaria `TestRequestDeletion`.
  - Contrato `TestContractAccountDeletion`.
  - Integración `TestAccountDeletionOnPostgres`: anonimización completa en todos los módulos,
    negocio del dueño único borrado, otra cuenta intacta y segunda corrida sin efectos.
  - 5 comprobaciones nuevas en el E2E.
- El lint encontró que el script había partido comentarios de `PurgeBusiness`; corregido.

## 2026-11-29 · Bajas T4: cuentas desactivadas por 24 meses (ADR-0029)

- Reutiliza la T3: el trabajo de cada hora pasa las cuentas desactivadas hace 24 meses a
  `PENDING_DELETION`, envía el aviso y audita `account.deletion_scheduled`. A los 30 días, la
  anonimización de la T3 las elimina.
- Migración 00044: índice sobre `deactivated_at`.
- Pruebas:
  - Unitaria `TestInactiveAccounts`.
  - Integración `TestInactiveAccountsOnPostgres`.
- La integración mostró que el servicio de identidad de las pruebas no tenía cliente de River para
  encolar el aviso; en el worker sí lo tiene. Se ajustó la prueba.
- **T1–T4 completas en `feature/business-inactivation`:**
  - Pruebas: `task check` y la integración completa en verde.
  - `oasdiff`: 0 errores.
  - 22 comprobaciones nuevas en el E2E: T1 8, T2 9, T3 5. La T4 no tiene E2E porque necesita 24 meses.
- Falta la autorización del PR único, el merge, el despliegue y el E2E en QA.

## 2026-11-30 · Bajas (T1–T4) en QA (PR #107)

- PR #107 mezclado en `qa` (`20de93d`, CI 6/6). Es un solo PR con un commit por tarea.
- Despliegue `release-qa` exitoso:
  - `readyz` 200.
  - Migraciones 00041 a 00044 aplicadas (`goose_db_version` = 44).
  - El worker arrancó sin errores y el trabajo `identity.purge_deleted_accounts` terminó bien.
- E2E desde `origin/qa` con la cuenta `PLATFORM_ADMIN`: **373/373 PASS, 0 fallos** (351 + 22
  nuevas):
  - Pausar y reactivar el negocio.
  - Desactivar y reactivar la cuenta del barbero, con el correo.
  - Pedir la eliminación (correo con la fecha, 403 `ACCOUNT_DELETION_PENDING`) y volver dentro de
    los 30 días.
- La rama `feature/business-inactivation` se conserva: borrarla requiere autorización.

## 2026-11-30 · Corrección del reloj de suscripciones (PR #109)

- El CI del PR #108 falló en `TestContractSelfServiceAndSubscriptions`: el handler HTTP de
  suscripciones calculaba `entitled` con `time.Now` y no con el reloj del servicio. Con el reloj
  fijo de la prueba (2026-11-23) la demo de 7 días «venció» el 2026-11-30 a las 12:00 UTC. Sin
  efecto en producción, donde los dos son el reloj del sistema.
- Corrección: `Service.Now()` y el handler la usa. La prueba falla sin el cambio y pasa con él.
- PR #109 mezclado en `qa` (`d5783bd`, CI 6/6); luego el PR #108 (`2cbdf79`). Sin despliegue ni E2E:
  no cambia el comportamiento en QA.

## 2026-11-30 · Favoritos del cliente (ADR-0031)

- Plan aprobado por el usuario con sus decisiones: solo negocios, hasta 100, los no disponibles
  siguen en la lista, el dueño ve el número y nunca quiénes, sin auditoría.
- Migración 00045 `business_favorites`; consultas en `db/queries/businesses/favorites.sql`.
- `businesses`: `AddFavorite`, `RemoveFavorite`, `ListFavorites`; `ManagedBusiness.FavoritesCount`
  para el OWNER; el borrado al anonimizar la cuenta.
- HTTP: `GET /me/favorites`, `PUT`/`DELETE /me/favorites/{businessId}`, 409 `FAVORITE_LIMIT`,
  `favoritesCount` en `GET /business/{id}`.
- La prueba de aislamiento entre negocios ahora recorre solo las rutas `/business/{businessId}`.
- Pruebas: unitaria, contrato, integración (incluye el límite con concurrencia) y 5 comprobaciones
  nuevas en el E2E. Resultados en `docs/testing/test-results.md`.
- Falta la autorización del PR, el merge, el despliegue y el E2E en QA.

## 2026-11-30 · Descuentos en los servicios (ADR-0032)

- Plan aprobado por el usuario: porcentaje, días de la semana opcionales, fecha de la cita, sin
  cupones, `hasDiscount`, sin acumulación.
- Rama `feature/service-discounts`, creada desde `feature/business-favorites` (el PR de favoritos
  no está autorizado aún; esta rama se mezcla después).
- Migración 00046: `service_discounts`, `service_discount_services` con `EXCLUDE`, y
  `list_price_minor` y `discount_percent` en `appointments`.
- `catalog`: dominio, aplicación (crear, cambiar, terminar, listar), store, contrato (`Price`,
  `BookableService` con la fecha local, `Discounts`), catálogo público con el descuento de hoy.
- `scheduling`: la reserva y la cita manual guardan los tres valores; la disponibilidad trae
  `price`; las estadísticas, `discountsMinor`.
- `businesses`: `hasDiscount` en la búsqueda, el detalle y los favoritos.
- Pruebas: dominio, aplicación de `catalog` y `scheduling`, contrato, integración, seguridad y 8
  comprobaciones nuevas en el E2E. Resultados en `docs/testing/test-results.md`.
- Falta la autorización del PR, el merge, el despliegue y el E2E en QA (después de favoritos).

## 2026-11-30 · Favoritos y descuentos en QA (PR #110 y #111)

- PR #110 (favoritos) mezclado en `qa` (`11aec9a`, CI 6/6) y desplegado.
- La rama de descuentos salía del commit de favoritos; tras el squash se actualizó con un merge de
  `qa` que conserva el árbol probado (el push forzado del rebase no se usó).
- PR #111 (descuentos) mezclado (`63f3fda`, CI 6/6) y desplegado: `release-qa` exitoso
  (migraciones 00045 y 00046).
- E2E desde `origin/qa` con la cuenta `PLATFORM_ADMIN`:
  - Primera corrida: 382/386. Los 4 fallos fueron 429 en la página de los enlaces de los correos
    de citas, que comparte el límite estricto por IP de autenticación; no es código de esta tarea.
  - Segunda corrida, 11 minutos después: **386/386 PASS, 0 fallos** (373 + 5 de favoritos + 8 de
    descuentos).
- Ramas `feature/business-favorites` y `feature/service-discounts` borradas (autorizado).

## 2026-11-30 · Propuestas del frontend, lote 1: seguridad rápida (P-14, P-7, P-13)

- Revisión de `BACKEND_CONTRACT_PROPOSALS.md` del frontend contra `qa`; plan de 5 lotes aprobado
  (ver `roadmap.md`). Rama `feature/security-quick-wins`.
- P-14: `cliente`, `reportes`, `pagos` y `eliminar-cuenta` reservados (la lista queda igual a
  `PLATFORM_ROUTE_SEGMENTS` del frontend); migración 00047 renombra un negocio que ya los usara.
- P-7: `PolicyFor(client, admin, staff)`. Web con membresía activa: 30 min / 12 h; clientes web y
  móvil sin cambio. La membresía se evalúa al iniciar sesión y al deslizar la inactividad; el
  deslizamiento escribe cada 1/30 de la ventana (1 min para el personal web, tope 5 min); una sesión
  abierta bajo una política más larga termina cuando la más estricta lo dice, y se rechaza en esa
  misma solicitud. `security.md` actualizado (incluye qué sesiones revoca cada cambio de contraseña).
- P-13: Caddy de QA acepta hasta 6 MiB solo en `PUT`/`POST` de logo, portada, foto y portafolio;
  el resto sigue en 2 MB (matchers excluyentes: con ambos `request_body` aplicaría el menor).
- La prueba de contrato de reseñas iniciaba la sesión del admin antes de promoverlo y de avanzar el
  reloj días: ahora inicia sesión después.
- E2E: 3 comprobaciones nuevas (ventana web del cliente y del dueño; foto de 3 MB llega a la API).

## 2026-11-30 · Lote 1 en QA (PR #113)

- PR #113 mezclado en `qa` (`51f63a8`, CI 6/6) y desplegado: `release-qa` exitoso (migración 00047;
  Caddy reiniciado con el Caddyfile nuevo).
- E2E desde `origin/qa` con la cuenta `PLATFORM_ADMIN`: **389/389 PASS, 0 fallos** (386 + 3 nuevas).
- Rama `feature/security-quick-wins` borrada (autorizado).

## 2026-12-01 · Propuestas del frontend, lote 2: uso diario (P-1, P-3, P-8, P-4)

- PR #114 (documentación del lote 1) mezclado en `qa` (`21b1697`, CI 6/6); rama borrada
  (autorizado).
- Plan del lote 2 aprobado; rama `feature/lot2-contract-gaps` desde `qa`.
- P-8: `serviceId` en `MyAppointment` (`GET /me/appointments` y su detalle).
- P-4: `GET /business/{id}/appointments/{appointmentId}` (esquema `StaffAppointment`; el
  PROFESSIONAL solo su agenda, 403) y `GET /business/{id}/customers/{customerId}`.
- P-3: `PATCH /me` con solo `fullName` (`User.Rename`, consulta `UpdateUserFullName`, auditoría
  `account.updated`); `locale` fuera (decisión aprobada).
- P-1: `business` en cada membresía (nombre, slug, estado, zona, `entitled`) mediante el puerto
  `MembershipBusinesses` conectado en `cmd/api` (`app.LinkMembershipBusinesses`).
- Sin migraciones. E2E: 10 comprobaciones nuevas.

## 2026-12-01 · Lote 2 en QA (PR #115)

- PR #115 mezclado en `qa` (`fa07931`, CI 6/6) y desplegado: `release-qa` exitoso.
- E2E desde `origin/qa` con la cuenta `PLATFORM_ADMIN`: **399/399 PASS, 0 fallos** (389 + 10
  nuevas).
- Rama `feature/lot2-contract-gaps` borrada (autorizado).

## 2026-12-01 · Propuestas del frontend, lote 3: administrador (P-2, P-16)

- PR #116 (documentación del lote 2) mezclado en `qa` (`5c614cb`, CI 6/6); rama borrada
  (autorizado).
- Plan del lote 3 presentado y aprobado («Arranca»); rama `feature/lot3-admin-reads` desde `qa`.
  P-5 espera A1 (MFA de administradores).
- P-2: `GET /admin/countries`, `GET /admin/countries/{code}/divisions` y
  `GET /admin/divisions/{id}/cities`, con activos e inactivos (solo `PLATFORM_ADMIN`). Las tres
  consultas `List*` reciben `with_inactive`.
- P-16: `GET /admin/businesses/{id}/reviews?hidden=true|false`, que también lista las reseñas de
  negocios suspendidos. La consulta `BusinessReviews` admite "solo ocultas" (`ReviewVisibility`).
  `hiddenAt` y `hiddenBy` salen solo en las rutas del administrador.
- Sin migraciones. E2E: 7 comprobaciones nuevas.

## 2026-12-02 · Lote 3 en QA (PR #117)

- PR #117 mezclado en `qa` (`a0781c6`, CI 6/6, con shellcheck) y desplegado. El primer intento de
  `release-qa` (run 46913790530) falló al subir la imagen a GHCR (`EOF`, transitorio); al
  reintentar los jobs fallidos, el run terminó con éxito.
- E2E desde `origin/qa` con la cuenta `PLATFORM_ADMIN`: **406/406 PASS, 0 fallos** (399 + 7
  nuevas).
- Rama `feature/lot3-admin-reads` borrada (autorizado).

## 2026-12-02 · Propuestas del frontend, lote 4: menores (P-18, P-23)

- PR #118 (documentación del lote 3) mezclado en `qa` (`febad19`, CI 6/6); rama borrada
  (autorizado). En el frontend, PR #125 (`a20daa3`) marca como implementadas P-1, P-2, P-3, P-4,
  P-7, P-8, P-13, P-14 y P-16 (autorizado).
- Plan del lote 4 aprobado; rama `feature/lot4-city-center-field-errors` desde `qa`.
- P-18: migración 00048 (`center_latitude`/`center_longitude` en `cities`, con chequeo, y los
  centros de Cali, Yumbo, Medellín e Itagüí); `City.center` en las lecturas públicas y del
  administrador; el administrador lo fija o lo quita en `POST`/`PATCH /admin/cities`.
- P-23: todos los errores de campo en una respuesta en promociones, direcciones y registro.
- E2E: 2 comprobaciones nuevas.

## 2026-12-02 · Lote 4 en QA (PR #119)

- GitHub no lanzó la CI al abrir el PR #119 (retraso de eventos); un commit vacío en la rama
  (`c6be315`) la disparó: CI 6/6.
- PR #119 mezclado en `qa` (`1113af1`). El `release-qa` del push tardó en aparecer en la API, así
  que también se lanzó a mano (`workflow_dispatch`, run 46931241688); los dos terminaron con
  éxito y desplegaron el mismo commit. Migración 00048 aplicada (`center` de Cali en la API de QA).
- E2E desde `origin/qa` con la cuenta `PLATFORM_ADMIN`: **408/408 PASS, 0 fallos** (406 + 2
  nuevas).
- Rama `feature/lot4-city-center-field-errors` borrada (autorizado).

## 2026-12-02 · Lote 5: versión mínima de las apps (G-17)

- PR #120 (documentación del lote 4) mezclado en `qa` (`c9d63f9`, CI 6/6); rama borrada
  (autorizado).
- El usuario pidió que cada versión publicada en las tiendas obligue a actualizar. Aprobó el plan,
  el módulo nuevo `appversions` y el endpoint del administrador (ADR-0033). Rama
  `feature/g17-app-min-version` desde `qa`.
- Migración 00049 (`app_versions`, vacía: no bloquea nada al desplegar).
- Middleware al final de la cadena: 426 `UPGRADE_REQUIRED` con `storeUrl` a las apps por debajo de
  la mínima. Sin las cabeceras `X-App-*` no se bloquea nada.
- `GET /app-versions` (público), `GET /admin/app-versions` y
  `PUT /admin/app-versions/{app}/{platform}` (auditado como `admin.app_version_changed`).
- `httpx` gana `CompleteProblem` y `WriteProblemDocument` para problemas con miembros extra.
- Cambio respecto al plan: el login no queda exento del bloqueo (ver ADR-0033).
- E2E: 9 comprobaciones nuevas. Usan `specialist/ios`, que aún no tiene build en las tiendas, y
  restauran lo que había.

## 2026-12-02 · G-17 en QA (PR #121)

- GitHub no lanzó la CI al abrir el PR #121; un commit vacío en la rama la disparó: CI 6/6.
- PR #121 mezclado en `qa` (`9fc48ea`) y desplegado (`release-qa` run 46953014542: imagen, despliegue
  y limpieza con éxito). Migración 00049 aplicada: `GET /api/v1/app-versions` responde en QA.
- E2E desde `origin/qa` con la cuenta `PLATFORM_ADMIN`: **417/417 PASS, 0 fallos** (408 + 9
  nuevas). La política de `specialist/ios` quedó restaurada en `0.0.0`, así que no bloquea nada.
- Rama `feature/g17-app-min-version` borrada (autorizado).

## 2026-12-02 · Booka Clínica · C1.5 — Producto Booka Clínica (este repositorio)

- **Estado:** ✅ en `feature/c1.5-clinical-product` (worktree aparte, encadenada sobre
  `feature/c1.1-clinical-token`, con `origin/qa` integrado). Sin PR: nada de lo clínico va a QA
  (usuario). Decisiones del usuario: activación manual y no borrar negocios con clínica.
- **Archivos:** migración `00050_clinical_products.sql`, `db/queries/subscriptions/clinical.sql`
  (y `DeletionNoticesDue`/`PurgesDue` excluyen negocios con clínica), `subscriptions`: dominio
  `clinical.go`, `application/clinical.go` (+ purga y métricas), almacén, HTTP
  (`GET`/`PUT /api/v1/admin/businesses/{id}/clinical-product`), contrato `ClinicalProducts`;
  `identity`: token solo con producto y claim `cst`; `internal/app/clinical.go`, `cmd/api`;
  `api/openapi.yaml`; ADR-0034 (enmienda), ADR-0025 (enmienda), `security.md`.
- **Integración con qa:** renumeración ADR-0029 → ADR-0034 y P52–P56 → P54–P58.
- **Pruebas:** ver `test-results.md` (incluye la prueba de punta a punta con el backend clínico,
  que encontró y corrigió un error: terminar el producto en el mismo segundo en que se activó).
- **Próximos pasos:** C1.6 (repositorio clínico). P59 (dueño custodio que elimina su cuenta).

## 2026-12-02 · Booka Clínica · C3.0 — Anclas del registro de accesos clínico (este repositorio)

- **Estado:** ✅ en `feature/c3.0-access-anchors` (worktree aparte, sobre
  `feature/c1.5-clinical-product`). Sin PR: nada de lo clínico va a QA.
- **Archivos:** migración `00051_clinical_access_anchors.sql`, `db/queries/identity/clinical_anchors.sql`,
  `identity` (`clinicalanchors.go`, almacén, `interfaces/http/clinical_anchors.go`),
  `internal/app/clinical.go`, `config` (`CLINICAL_ANCHOR_PUBLIC_KEY`), `api/openapi.yaml`,
  ADR-0034 (enmienda), `security.md`, `.env.example`.
- **Pruebas:** ver `test-results.md`.

## 2026-12-04 · Mantenimiento · Tipos de negocio de salud

- **Estado:** ✅ en `feature/health-business-types` (decisión del usuario).
- **Qué:** seis tipos nuevos al final de la lista: Consultorio médico (`consultorio-medico`),
  Medicina estética (`medicina-estetica`, de salud: bótox, rellenos, láser médico; distinta de
  «Estética facial y corporal»),
  Odontología (`odontologia`), Fisioterapia (`fisioterapia`), Psicología (`psicologia`) y
  Nutrición (`nutricion`), con orden 110–150 (medicina estética 115). Preparan la activación automática de Booka Clinical
  por tipo de negocio (por diseñar y aprobar).
- **Archivos:** migración `00052_health_business_types.sql` (`ON CONFLICT DO NOTHING`; el `down`
  conserva los tipos que use algún negocio); `internal/app/business_types_integration_test.go`
  (16 tipos activos, 17 con el creado en la prueba).
- **Pruebas:** ver `test-results.md`.
- **Próximos pasos:** PR a `qa` con autorización; diseño de la activación automática de Booka
  Clinical por tipo de negocio y del rol Recepción.

## 2026-12-04 · Tipos de negocio de salud — validados en QA

- **Estado:** ✅ PR #125 fusionado a `qa` (`5f652e4`, autorizado por el usuario) con el CI en verde
  (6/6). `release-qa` ✅: imagen, despliegue y limpieza.
- **QA:** `/healthz` → `5f652e4`; `GET /api/v1/business-types` → 16 tipos. Los nuevos son Consultorio
  médico, Medicina estética, Odontología, Fisioterapia, Psicología y Nutrición.

## 2026-12-04 · Booka Clinical dentro de Booka — plan (CL0)

- **Estado:** ✅ Aprobado por el usuario (2026-12-04), en `feature/clinical-light-plan` (solo documentación).
- **Qué:** ADR-0035. El plan completo (fase CL, CL0–CL10) y ADR-0041 están en el repositorio
  clínico. Del lado de Booka:
  - tipo de negocio → Booka Clinical (CL3);
  - roles Recepción y Asistente;
  - profesión en la ficha del profesional (CL5);
  - de la cita al paciente (CL6).
- **Próximos pasos:** el usuario aprueba el plan.

## 2026-12-04 · CL3 — El tipo de negocio activa Booka Clinical

- **Estado:** ✅ en `feature/cl3-clinical-by-type` (sobre el plan). Diseño aprobado por el usuario.
  Sin PR: se acumula y se prueba en local.
- **Qué:**
  - `business_types.clinical` (`HEALTH`, `AESTHETIC`) y `clinical_profession`, cargados para los
    seis tipos de salud y la estética facial y corporal;
  - la API del administrador los crea y edita (`INVALID_CLINICAL`); la lista pública dice
    `clinical`;
  - el estado del token clínico: un negocio de tipo clínico está ACTIVO mientras su suscripción dé
    derecho y en SOLO LECTURA si no;
  - la fila de `clinical_products` se crea en el primer token ACTIVO (`included`, auditado
    `subscription.clinical_included`);
  - la activación manual del administrador sigue igual (`ends_at`, ahora opcional en la fila).
- **Archivos:**
  - migración `00053_clinical_by_business_type.sql`;
  - consultas de `businesses` y `subscriptions` (y su código sqlc);
  - `businesses` (dominio, aplicación, contrato `ClinicalProfiles`, Postgres, HTTP, `biztest`);
  - `subscriptions` (dominio, aplicación, Postgres, HTTP, `subtest`);
  - `cmd/api/main.go`;
  - `api/openapi.yaml`;
  - pruebas de contrato e integración;
  - ADR-0035 y documentación.
- **Pruebas:** ver `test-results.md`.
- **Para el frontend:**
  - `GET /api/v1/business-types` trae `clinical` (mostrar "Incluye Booka Clinical");
  - la tarjeta "Booka Clinical" del portal de administración debe leer `included`. `since`,
    `endsAt` y `updatedAt` pueden venir en `null`;
  - el formulario de tipos del administrador puede editar `clinical` y `clinicalProfession`.

## 2026-12-04 · CL4 — El token clínico lleva el tipo del negocio

- **Estado:** ✅ en `feature/cl3-clinical-by-type`. Sin PR (se acumula).
- **Qué:** claims `ck`, `bn` y `cp` en el token de un negocio de tipo clínico, para que el backend
  clínico lo inscriba solo (ADR-0041 del clínico).
- **Archivos:**
  - `identity`: `clinicaltoken.go`, `registration.go` y el firmante;
  - `businesses/application/types.go` (`ClinicalBusiness`);
  - `cmd/api/main.go`;
  - `contract_geography_test.go` y `contract_clinical_test.go`;
  - `api/openapi.yaml`;
  - ADR-0035.
- **Pruebas:** ver `test-results.md`.

## 2026-12-04 · CL5 — Roles Recepción y Asistente; nombre en el token clínico

- **Estado:** ✅ en `feature/cl5-team-from-booka` (sobre CL3/CL4). Diseño aprobado. Sin PR (se
  acumula).
- **Qué:**
  - migración 00054 (`RECEPTION`, `ASSISTANT`);
  - `Role.WholeAgenda()`, `RolesWholeAgenda` y `RolesWithProfile` en el contrato de identidad;
  - la agenda, la cita manual, los cambios y reasignaciones, el detalle, las citas de un cliente
    y la disponibilidad pasan de "es el dueño" a `WholeAgenda()`;
  - citas por reasignar: `RolesWholeAgenda`;
  - estadísticas y reseñas: `RolesWithProfile`;
  - el resto de `RolesStaff` (catálogo, profesionales, horarios, ausencias, portafolio,
    preferencias) se revisó uno por uno: recepción lee y no cambia nada ajeno;
  - claim `nm` en el token clínico;
  - OpenAPI (`MemberRole`) y `security.md` (roles y matriz).
- **Pruebas:** `TestFrontDesk` (aplicación) y `TestContractFrontDesk` (contrato); ver
  `test-results.md`.

## 2026-12-04 · CL6 — Pase de atención para Booka Clinical

- **Estado:** ✅ en `feature/cl6-attend-from-appointment`. Sin PR (se acumula).
- **Qué:**
  - `IssueClinicalPass` (identidad);
  - `ClinicalAppointment` (`scheduling`, con la autorización del detalle de cita);
  - `SignPass` del firmante;
  - la ruta, el OpenAPI y la conexión en `cmd/api`.
- **Pruebas:** `TestIssueClinicalPass` y `TestContractFrontDesk` (pase para recepción, asistente,
  profesional y dueño; extraño y cita inexistente → 404).


## 2026-12-04 · Fase CL — Validación en QA

- **Estado:** ✅ PR #126 fusionado en `qa` (`2a88361`) y desplegado. El PR #13 del backend clínico
  (`9aacaff`) también está fusionado y desplegado. Merges autorizados por el usuario.
- **Pruebas:** prueba real contra QA 42/42 (ver `test-results.md`): negocio de salud, Recepción,
  entrada a Booka Clinical sin trámites, pase de atención, historia en PDF y CORS.
- **Próximos pasos:** CL9 (frontend, otro agente) y CL10 (revisión ASVS/MASVS y E2E con el
  frontend).

## 2026-12-05 · Lote A — Propuestas clínicas del frontend (PC-C13, PC-C16)

- **Estado:** ✅ en `feature/cl-batch-a` (sobre `feature/cl-qa-validation`). Sin PR (con
  autorización). Lote aprobado por el usuario el 2026-12-05.
- **PC-C16:** `Subscription.EndTrial` (solo una demo en curso), `Service.EndTrial` (administrador,
  auditado `subscription.trial_ended`), `POST /api/v1/admin/businesses/{id}/subscription/end-trial`
  (409 `NOT_TRIALING`) y OpenAPI. Reutiliza el vencimiento de demos (trabajo horario y su aviso);
  `extend-trial` lo revierte. Ver `decisions.md`.
- **PC-C13:** `clinicalProfession` en los elementos de `GET /api/v1/business-types`.
- **Pruebas:** `TestEndTrial`, `TestAdminOperations`, `TestContractClinicalToken` (fin de la demo
  → `READ_ONLY` en el producto y el token) y `TestContractBusinessTypes`; ver `test-results.md`.
- **Próximos pasos:** PR a `qa` y validación en QA, con autorización.

## 2026-12-05 · Lote A — En QA

- **Estado:** ✅ PR #127 fusionado en `qa` (`26a8c44`) y desplegado; el PR #14 del backend clínico
  (`e680351`) también. Merges autorizados por el usuario.
- **Pruebas:** prueba real contra QA 24/24 (ver `test-results.md`).
- **Decisiones:** PC-C15 opción B (sin cambios) y PC-C7 cerrada (`decisions.md`).
- **Próximos pasos:** lote B (PC-C1, C3, C4, C5, C9) con aprobación; CL9 en el frontend; CL10.

## 2026-12-05 · Lote B — PC-C3 (Booka Clinical en `/me/memberships`)

- **Estado:** ✅ en `feature/cl-batch-b`. Sin PR (con autorización). Lote aprobado por el usuario el
  2026-12-05; el resto del lote está en el backend clínico.
- **PC-C3:** cada membresía trae `clinical` (`{status: ACTIVE|READ_ONLY}` o `null`).
  `PeekClinicalStatus` (suscripciones) lo lee sin contar como primer uso: listar no conserva un
  negocio que nunca usó Booka Clinical (ver `decisions.md`).
- **Corrección:** `Membership.role` del OpenAPI lista los cuatro roles. Recepción y Asistente ya
  recibían su rol desde CL5, pero el contrato solo decía `OWNER` y `PROFESSIONAL` (la prueba nueva
  falla con el contrato anterior).
- **Pruebas:** ver `test-results.md`.

## 2026-12-06 · Lote B — En QA

- **Estado:** ✅ PR #129 fusionado en `qa` (`bec0553`) y desplegado; el PR #16 del backend clínico
  (`ba01e77`) también. Merges autorizados por el usuario.
- **Pruebas:** prueba real contra QA 30/30 (ver `test-results.md`).
- **Próximos pasos:** PC-C2, C6, C10 y PC-C17 (qué ve el paciente), con aprobación; CL9 en el
  frontend; CL10.

## 2026-12-07 · Lote C — PC-C17 (Booka)

- **Estado:** ✅ en `feature/cl-batch-c`. Sin PR (con autorización).
- **Qué:** el token de paciente (`POST /api/v1/me/clinical-token`) trae `pcs`: las fichas de cliente
  con el correo verificado de la cuenta, solo en negocios con Booka Clinical (hasta 50).
  `CustomersByEmail` (scheduling), migración 00055 (índice por correo), `LinkPatientCustomers`.
- **Pruebas:** ver `test-results.md`.

## 2026-12-07 · Lote C — En QA

- **Estado:** ✅ PR #131 fusionado en `qa` (`1de13c8`) y desplegado; el PR #18 del backend clínico
  (`ca07ffb`) también. Merges autorizados por el usuario.
- **Pruebas:** prueba real contra QA 36/36 (ver `test-results.md`).
- **Próximos pasos:** CL9 en el frontend (ajustes de los lotes A, B y C); CL10; C0 (copia de la
  historia para el paciente).

## 2026-12-12 · Fase 11B · 11B.4 Pasarela Wompi (W0–W4)

- **Estado:** ✅ en `feature/wompi-gateway` (opción B aprobada por el usuario). Sin PR (con
  autorización). W5 (sandbox en QA) pendiente de autorización.
- **Qué:** ADR-0036 y P47 resuelta. W0: configuración `PAYMENT_GATEWAY=wompi` (`WOMPI_*`, prefijos
  validados por ambiente) y reglas de gitleaks para llaves privadas y secretos de Wompi. W1:
  adaptador Wompi (Web Checkout con firma de integridad, eventos `transaction.updated` con checksum,
  cobro con fuente de pago, consulta por referencia). W2: conciliación de pagos pendientes cada
  15 minutos (`subscriptions.reconcile`, migración 00056). W3: guardar el método de pago
  (`GET …/subscription/payment-method/setup`, `PUT …/subscription/payment-method`, auditado) y la
  pasarela simulada con `fake_tok_ok`/`fake_tok_fails`. W4: el checkout cobra el método guardado
  (`checkoutUrl: null`) y la renovación envía el correo de la dueña.
- **Además:** Go 1.27.5 (govulncheck: 6 fallas de la biblioteca estándar en 1.27.4, también en `qa`).
- **Pruebas:** ver `test-results.md`.
- **Próximos pasos:** PR a `qa`; W5 (rotar llaves de prueba expuestas, secretos en el `.env` de QA,
  URL de eventos, validación manual en sandbox); formulario en el frontend.

## 2026-12-12 · Fase 11B · 11B.4 W5 — Wompi en QA

- **Estado:** ✅ PR #134 fusionado en `qa` (`451d27c`) y desplegado (autorizado). QA con
  `PAYMENT_GATEWAY=wompi` (sandbox); llaves cargadas en el `.env` del servidor con autorización.
- **Pruebas:** prueba real contra el sandbox, 0 fallos (ver `test-results.md`).
- **Próximos pasos:** registrar la URL de eventos en el panel de Wompi; pagar un Web Checkout en el
  navegador; formulario de método de pago en el frontend; rotar las llaves de prueba (se vieron en
  capturas) y actualizar el `.env`.

## 2026-12-12 · Fase 12 (mínima) — C1 carga y C2 seguridad

- **Estado:** ✅ ejecutadas en `feature/phase12-load-security` (fase 12 mínima aprobada por el
  usuario: C1, C2, B3 + B4, D1 y C3 cuando esté el frontend; **A1 MFA aplazada**: el portal de
  administrador sale sin MFA por ahora).
- **C1:** k6 contra QA, cero dobles reservas (33/33 franjas) y p95 de 104 ms a 30 req/s
  (`tests/load/`).
- **C2:** reporte `docs/testing/security-review-2026-12.md` y pruebas desde afuera 38/38. Dos
  hallazgos altos de lógica de negocio por corregir antes de producción: S1 (crédito en pagos
  pendientes) y S2 (enlace de fichas por celular no verificado; toca Booka Clínica).
- **Otros:** dominio de producción `booka.com.co` (GoDaddy), P15 resuelta.
- **Pruebas:** ver `test-results.md`.
- **Próximos pasos:** con aprobación, corregir S1, decidir y corregir S2, y S3–S5; luego B3 + B4 y
  D1.

## 2026-12-12 · Fase 12 — Correcciones de la revisión de seguridad

- **Estado:** ✅ en `feature/phase12-load-security` (aprobadas por el usuario; un solo PR con C1 y
  C2).
- **Qué:**
  - S1: el crédito se cuenta de nuevo al aprobar un pago.
  - S3: tope de citas activas, 10 por negocio y 30 en total (409 `ACTIVE_APPOINTMENTS_LIMIT`).
  - S4: límite de búsqueda de miembros y profesionales por correo (429).
  - S5: memoria de las imágenes acotada; se decodifica una a la vez.
  - S2: riesgo aceptado, pendiente (P60).
- **Pruebas:** ver `test-results.md`.
- **Próximos pasos:** merge a `qa` y E2E (con autorización); luego B3 + B4 y D1.

## 2026-12-12 · Fase 12 · C1/C2 — Despliegue a QA y E2E

- **Estado:** ✅ PR #136 fusionado a `qa` (`ee56712`) con autorización del usuario; release-qa ✅.
- **Pruebas:** E2E en QA 364 PASS / 16 FAIL, sin fallos del backend (13 de la página de pago
  simulada, que no existe con Wompi; 3 de enlaces por no pasar `APP_URL`/`RESCHEDULE_URL`, enlaces
  revisados a mano en Mailpit). Detalle en `docs/testing/test-results.md`.
- **Próximos pasos:** planes de B3+B4 y D1 (fase 12) y decisiones del usuario para la fase 13
  (Droplet, PostgreSQL administrado, Spaces, proveedor de correo, subdominios, llaves Wompi).

## 2026-12-13 · Fase 13 · 13.1/13.2 — Servidor de producción

- **Estado:** 🟡 En curso (autorizado por el usuario 2026-12-12).
- **Hecho:** Droplet `booking-prod` (id 629314029, `s-2vcpu-4gb`, `nyc3`, Ubuntu 24.04.5, IP
  `64.225.24.107`, tags `booking`/`prod`, monitoring, backups activados). `bootstrap.sh` pasos 1 y
  `--lock-root`: swap 2 GB, usuario `deploy`, ufw (22/80/443), fail2ban, actualizaciones
  automáticas, Docker 29.10.2 + Compose 5.8.1.
- **Verificado:** `ssh deploy@` con llave OK; root por SSH rechazado; login sin llave rechazado;
  `ufw status` solo 22, 80, 443.
- **Pendiente del usuario:** mover el Droplet al proyecto de booking en DO; Volume 50 GB; Spaces
  `booking-prod-backups`; registros DNS en GoDaddy; dominio en Resend.

## 2026-12-14 · Fase 13 · 13.1 — PostgreSQL administrado

- **Estado:** ✅ (cambio del usuario: base administrada en vez de contenedor + Volume; P18).
- **Hecho:** clúster `booking-prod-db` (id 798ec8dd…, PostgreSQL 17.12, `db-s-1vcpu-1gb`, `nyc3`,
  VPC por defecto, tags `booking`/`prod`, proyecto `booking-platform`); trusted sources solo el
  Droplet `booking-prod`. `deploy/server/prod-db-setup.sh` (desde el servidor): bases `booking`
  (postgis 3.6.4, btree_gist, citext) y `clinical` (btree_gist, citext), roles
  `booking_migrator`/`booking_runtime` y `clinical_migrator`/`clinical_runtime` (sin `DELETE`
  para el runtime clínico). Secretos solo en el servidor (`/opt/booking/secrets`, 0600).
- **Verificado:** cada runtime entra solo a su base; `booking_runtime`→`clinical`,
  `clinical_runtime`→`booking`, `clinical_migrator`→`booking` y runtime→`defaultdb` rechazados
  ("User does not have CONNECT privilege"); `doadmin` sigue con acceso.
- **Siguiente:** Spaces, DNS y Resend (usuario); 13.3 configuración de PROD en código.

## 2026-12-14 · Fase 13 · 13.1 — Spaces

- **Estado:** ✅ Bucket `booking-prod-backups` (`nyc3`, privado: solo el dueño tiene permisos),
  proyecto `booking-platform`. Llave `booking-prod-backups-rw` limitada a ese bucket
  (`readwrite`), guardada solo en el servidor (`/opt/booking/secrets/spaces.env`, 0600).
- **Cómo:** `doctl` 2.18 (el 1.112 no maneja Spaces) crea una llave temporal de acceso total →
  el servidor crea el bucket con `amazon/aws-cli` → llave limitada → la temporal se borró en DO y
  su archivo con `shred`. Ninguna llave pasó por el chat ni por la pantalla.
- **Verificado:** la llave limitada sube, lista y borra en el bucket; `ListBuckets` → AccessDenied.

## 2026-12-14 · Fase 13 · 13.1 — DNS y Resend

- **Estado:** ✅ DNS (GoDaddy, usuario): `booka.com.co`, `www`, `app`, `admin`, `clinica`, `api`,
  `api-clinica` → `64.225.24.107` (verificado con `getent` desde el servidor).
- Resend (Claude, conector): dominio `booka.com.co`, `us-east-1`, solo envío, **sin seguimiento
  de aperturas ni de clics** (el de clics reescribiría los enlaces con token). DKIM
  (`resend._domainkey`, valor idéntico), MX y SPF en `send`, CNAME `rsend` → estado
  **verified**.
- **Hallazgo:** `_dmarc` tiene dos registros (el que GoDaddy ya traía, `p=quarantine` con reportes
  a GoDaddy, y el `p=none` nuevo). Dos registros DMARC invalidan la política (RFC 7489 §6.6.3):
  el usuario debe dejar uno solo.
- **Pendiente:** llave de API de Resend con permiso solo de envío para `booka.com.co`; la crea el
  usuario y se carga en el `.env` de PROD sin pasar por el chat (13.4).

## 2026-12-14 · Fase 13 · 13.3 — Stack de producción (backend)

- **Estado:** ✅ Código listo en `feature/phase13-prod-stack` (sin desplegar).
- **Archivos:** `deploy/compose/docker-compose.prod.yml`, `deploy/compose/prod/Caddyfile`,
  `deploy/compose/prod/web/docker-compose.yml`, `deploy/docker/Dockerfile`, `.dockerignore`,
  `deploy/server/deploy.sh`, `deploy/server/web-deploy.sh`, `deploy/server/prod-env.sh`,
  `deploy/server/backup-prod.sh`, `deploy/server/prod-db-setup.sh`,
  `deploy/server/systemd/booking-backup.service`, `.github/workflows/release-prod.yml`,
  `.github/workflows/release-qa.yml` (valida también el stack PROD de la imagen),
  `docs/operations/prod-deployment.md`.
- **Pruebas:** ver `docs/testing/test-results.md` (2026-12-14). Destacado: con la imagen nueva en
  `booking-prod`, la configuración de producción carga y `migrate status` conecta al clúster con
  `verify-full`; las 56 migraciones se aplican sin errores en una base temporal del clúster con el
  rol migrador (borrada después).
- **En el servidor:** `/opt/booking/prod/.env` generado (secretos de terceros vacíos) y CA del
  clúster en `/opt/booking/secrets/do-ca.crt`. Nada desplegado; imagen de prueba borrada.
- **Siguiente:** stack PROD de Booka Clínica (su repositorio); luego 13.4 (preparación única del
  servidor, llaves de CI, `qa → main`, primer despliegue).

## 2026-12-14 · Fase 13 · 13.3 — Stack de producción de Booka Clínica

- **Estado:** ✅ en `clinical-platform-backend`, rama `feature/phase13-prod-stack` (`9285d59`). Sin
  PR (requiere autorización). Nada desplegado.
- **Hallazgo y corrección:** las migraciones clínicas otorgan y quitan permisos a un rol llamado
  `app_runtime` (como en su QA) y se saltan esos pasos si no existe. Con `clinical_runtime`, PROD
  habría quedado sin DELETE en las tablas de River y con UPDATE en `access_log`, `data_keys` y las
  notas firmadas. Se renombró el rol en el clúster a `app_runtime` (base vacía; contraseña y
  privilegios por defecto intactos) y `deploy/server/prod-db-setup.sh` ya lo crea con ese nombre.
- **Verificado en el servidor:** `migrate status` contra `clinical` (45 pendientes); `migrate up`
  en una base desechable (45 aplicadas) con los permisos esperados para `app_runtime`; base, imagen
  y red de prueba borradas. Detalle en `test-results.md` de los dos repositorios.
- **Siguiente:** PR de los dos repositorios (autorización); 13.4.

## 2026-12-14 · Fase 13 · 13.4 — Primer despliegue en PROD

- **Estado:** ✅ Booka (`c13de02`) y Booka Clínica (`4c3559f`) corriendo en `booking-prod`.
  Autorizado por el usuario ("empieza la etapa 13.4, genera todo tú").
- **Servidor:** `/etc/booking/environment` = `prod`, `age` 1.1.1, scripts `booking-deploy`,
  `booka-web-deploy`, `booking-backup`, `clinical-deploy`, `clinical-backup`; temporizadores de
  respaldo 03:15 (Booka) y 03:45 UTC (Clínica, override en el servidor).
- **Llaves:** pareja `age` generada en el equipo del usuario (`C:\Users\PC-1\booka-prod-keys\`,
  fuera de los repositorios; el servidor solo tiene la pública; ida y vuelta probada). Copia de la
  llave maestra de Clínica en la misma carpeta (hash igual al del servidor). Booka:
  `CLINICAL_TOKEN_KEY_ID=clinical-prod1` y su semilla generadas en el servidor;
  `CLINICAL_ANCHOR_PUBLIC_KEY` desde Clínica.
- **CI:** llaves SSH nuevas por repositorio con comando forzado (`booking-deploy` /
  `clinical-deploy`); GitHub Environment `prod` (solo rama `main`) con `PROD_SSH_KEY`,
  `PROD_SSH_KNOWN_HOSTS` y `PROD_SSH_HOST` en los dos repositorios. Privadas borradas del equipo.
- **`qa` → `main`:** PR #138 (Booka, `e68ddad`) y clinical #21 (`1e94ab2`) con merge commit, CI
  en verde.
- **Primer despliegue (manual):** imágenes copiadas desde QA (mismo contenido: capas y etiquetas
  idénticas). Migraciones 56 (Booka) y 45 (Clínica). TLS válido en los 7 dominios.
- **PROD vacío (regla del usuario):** Booka 0 negocios, usuarios, clientes y citas (catálogos:
  3 planes, 16 tipos, 4 ciudades); Clínica 0 prestadores y pacientes.
- **Hallazgo:** `booking-backup verify` fallaba (carrera con el arranque inicial de la imagen
  PostGIS, que crea la extensión mientras ya acepta conexiones). Corregido en los dos scripts
  (`feature/backup-verify-init-race`) e instalado; los dos verifican OK.
- **Pendiente:** `RESEND_API_KEY` real (hay un marcador; sin correo hasta ponerla); portales web (agente del frontend);
  cuenta y `grant-platform-admin`; 13.5 (restauración desde Spaces, monitoreo).

## 2026-12-14 · Fase 13 · 13.5 — Restauración desde Spaces y monitoreo

- **Estado:** ✅ (autorizado por el usuario).
- **Restauración fuera del servidor:** los últimos respaldos de `booking` y `clinical` se bajaron
  de Spaces, se descifraron con la llave `age` del usuario en su equipo y se restauraron en bases
  desechables sin red: Booka 52 tablas / goose 56, Clínica 46 / 45 (igual que PROD). Archivos y
  contenedores borrados. Hecho con PROD vacío; con datos reales, repetir en el servidor o en un
  entorno igual de controlado.
- **Monitoreo:** `.github/workflows/prod-uptime.yml` cada 15 min: `/readyz` de las dos APIs y
  vigencia ≥ 14 días de los 7 certificados; un fallo avisa al dueño del repositorio (GitHub).
  Corre desde `main` (requiere el próximo `qa → main`). El monitoring del Droplet (gráficas)
  está activo en DO; alertas por correo de DO quedan opcionales (requieren el correo del usuario).
- **Pendiente:** `RESEND_API_KEY` real; portales web (frontend); cuenta de administrador.

## 2026-12-14 · Fase 13 · Correo de PROD (Resend)

- **Estado:** ✅ Clave de Resend `booka-prod-smtp` (solo envío, solo `booka.com.co`) creada con el
  conector a pedido del usuario y escrita directo en `/opt/booking/prod/.env` (0600); no está en
  Git ni en los mensajes.
- **Hallazgo:** DigitalOcean bloquea la salida a los puertos 25/465/587 (cuentas nuevas): el SMTP
  en 465 no conectaba. Resend acepta 2465 (TLS implícito): `docker-compose.prod.yml` pasa a
  `SMTP_PORT: "2465"` (aplicado también en el servidor hasta el próximo despliegue).
- **Verificado:** login SMTP en 2465 OK; correo de prueba de `no-reply@booka.com.co` a
  `delivered@resend.dev` (dirección de prueba de Resend) → **delivered**.

## 2026-12-14 · Fase 11B · P-24 — Marca y últimos cuatro de la tarjeta desde Wompi

- **Estado:** ✅ En `feature/p24-card-label` (pendiente PR a `qa`, requiere autorización).
- **Prueba en sandbox (desde el servidor de QA, llaves `*_test_` sin mostrarlas):** tarjeta 4242
  tokenizada → `POST /payment_sources` devuelve `public_data` con `bin`, `last_four`,
  `card_holder` y `validity_ends_at`, **sin marca** (la documentación solo muestra `type`).
  `GET /payment_sources/{id}` existe y devuelve lo mismo. La fuente de prueba no se pudo anular
  (Wompi solo anula fuentes de `PREAUTHORIZATION`): queda en el comercio sandbox, sin efecto.
- **Cambio:** `wompi.go` lee `bin` y `last_four`; `CardBrand` deduce la marca del BIN; los datos de
  Wompi priman sobre los del cliente. Etiqueta «Tarjeta •••• 4242» si no hay marca reconocible.
  El BIN no se guarda ni se registra. ADR-0036 actualizado.
- **Archivos:** `internal/modules/subscriptions/infrastructure/gateway/wompi/wompi.go`,
  `wompi_test.go`, `docs/adr/0036-wompi-gateway.md`.
- **Pruebas:** `task check` (build, vet, lint 0 issues, test) ✅; `govulncheck` ✅ tras reintentar
  por DNS local.

## 2026-12-14 · Fase 13 · P-24 en PROD e incidente de enrutamiento `api`

- **P-24 a PROD:** PR #145 → `qa` (`843a84f`), PR #146 `qa → main` (merge commit `9ffddf0`),
  `release-prod` 843a84f: el despliegue quedó `ok` en el servidor, pero la prueba de humo pública
  **falló**: `api.booka.com.co/healthz` respondía `0b6278e` (Booka Clínica).
- **Causa:** la API clínica se une a `booking-prod_default` y Compose le da el alias `api` (nombre
  de su servicio) además de `clinical-api`; Caddy hace `reverse_proxy api:8080`, que resolvía a las
  dos APIs. El primer `release-prod` pasó por azar.
- **Mitigación en el servidor:** `docker network disconnect/connect --alias clinical-api` de
  `clinical-prod-api-1` y reinicio de Caddy (conexiones abiertas a la IP vieja). Verificado: 12/12
  `843a84f` en `api.booka.com.co`, `0b6278e` en `api-clinica`.
- **Arreglo permanente (`feature/prod-api-alias`):** la API de Booka tiene el alias `booka-api` y
  el Caddyfile de PROD apunta a él. Hasta desplegarlo, un despliegue de Clínica vuelve a crear el
  alias `api`: no desplegar Clínica en PROD antes.

## 2026-12-14 · Fase 13 · G1 paso 1 — `GET /api/v1/businesses/cities`

- **Estado:** ✅ En `feature/public-cities-with-businesses` (PR a `qa` autorizado por el usuario).
- **Por qué:** G1 cargará los 1.122 municipios de Colombia; el sitemap del frontend (tope de 200
  ciudades en orden alfabético) dejaría fuera a Cali y las ayudas de QA/E2E harían cientos de
  consultas vacías. Orden acordado: este endpoint → el frontend lo usa → migración DIVIPOLA.
- **Qué hace:** lista pública (sin sesión) de las ciudades activas con al menos un negocio que la
  búsqueda pública muestra (ACTIVE, con demo o suscripción vigente y algo que reservar), con
  `businessCount`; más negocios primero, luego por nombre. Caché en memoria de 1 minuto.
  `cities` queda como slug reservado (la ruta literal gana sobre `/{slug}`; en QA ningún negocio
  lo usaba).
- **Archivos:** `businesses/application/public_cities.go` (+ prueba), `ports.go`, `service.go`,
  `biztest`, `infrastructure/postgres/metrics.go`, `db/queries/businesses/metrics.sql` (+ sqlc),
  `interfaces/http/public.go` y `handler.go`, `domain/values.go`, `api/openapi.yaml`, pruebas de
  contrato e integración.

## 2026-12-14 · Fase 13 · Teléfonos internacionales (selector de indicativo)

- **Estado:** ✅ PR #150 a `qa` (autorizado por el usuario).
- **Contexto:** el frontend agregará un selector de país (Colombia por defecto) en los campos de
  celular y enviará el número con indicativo. El backend ya aceptaba E.164 de cualquier país;
  el teléfono del negocio ya se validaba con libphonenumber, pero el de la cuenta (identity) y el
  de los clientes (scheduling) solo revisaban la forma E.164.
- **Cambio:** identity y scheduling validan con `phonenumbers` (número válido para su país) y
  normalizan a E.164. Sin cambios para Colombia: 10 dígitos `3XX…` reciben `+57` y un `+57 3XX…`
  de 10 dígitos se acepta como antes aunque la metadata no tenga el rango. OpenAPI actualizado.
- **Archivos:** `identity/domain/phone.go` (+ `phone_test.go`), `scheduling/domain/customer.go`
  (+ prueba), `api/openapi.yaml`.

## 2026-12-14 · Fase 13 · Arreglo `booka-api` en PROD, portales, Wompi producción y administrador

- **Arreglo `booka-api`:** PR #147 → `qa` (`a44069a`), PR #148 `qa → main` (merge commit
  `c0b3839`), `release-prod` a44069a ✅ al primer intento. Caddy usa `booka-api:8080`; la API
  clínica solo tiene `clinical-api` en `booking-prod_default`. Ya se puede desplegar Clínica.
- **Portales web (agente del frontend):** llave pública `github-actions-frontend-prod` instalada en
  `~deploy/.ssh/authorized_keys` con `restrict,command="/usr/local/bin/booka-web-deploy"`. Los tres
  portales desplegados por el frontend y verificados: `app`, `admin`, `clinica` → 200 y `/healthz`
  ok; `booka.com.co` y `www` → 308 a `app`. Los bundles no apuntan a `duckdns` salvo el selector por
  ambiente de `NEXT_PUBLIC_BUSINESS_PORTAL_ORIGIN` (rama de QA, inactiva en PROD).
- **Wompi producción:** el usuario entregó las llaves por el chat y decidió instalarlas así
  (se le recomendó regenerar la privada y los secretos). Escritas por stdin en
  `/opt/booking/prod/.env` (0600; copia `.env.bak-before-wompi`) con `PAYMENT_GATEWAY=wompi`;
  `api` y `worker` recreados. Verificado: arranque sin errores con `WOMPI_ENV=production`
  (valida los prefijos), comercio «Booka» activo con la llave pública, llave privada aceptada
  (consulta de transacciones de solo lectura, 0 resultados). URL de eventos configurada por el
  usuario; `POST` sin firma → 401 (llega a la API).
- **Administrador:** el usuario se registró en `app.booka.com.co`;
  `api admin grant-platform-admin` → `platform_admin: true`; el usuario entró a `admin` y lo validó.
- **Pendiente:** primer pago real del usuario (cobro, webhook, plan activo, etiqueta de tarjeta).

## 2026-12-15 · Fase 13 · Ciudades públicas y teléfonos internacionales en PROD

- **Estado:** ✅ En PROD (`e858bf8`).
- **QA:** PR #149 (`5427a7f`) y PR #150 (`e858bf8`, tras resolver conflictos de documentación con
  `qa`) fusionados con CI en verde; QA `/healthz` → `e858bf8`.
- **PROD:** PR #151 `qa → main` (merge commit `db4db70`, CI en verde); `release-prod` con
  `version=e858bf8`: promote y deploy en éxito. `api.booka.com.co/healthz` → `e858bf8`;
  `api-clinica` sigue en `0b6278e`; `GET /api/v1/businesses/cities` responde (2 ciudades).
- **Ramas borradas** (autorización del usuario): `feature/phone-validation`,
  `feature/public-cities-with-businesses`.
- **Sigue:** G1 paso 2 (`feature/colombia-divipola`) cuando el frontend confirme que su tarea 1
  (sitemap y ayudas de QA con el endpoint) está en `qa`.

## 2026-12-15 · Fase 13 · CI rápido para PR de solo documentación

- **Estado:** ✅ En `feature/ci-docs-only-fast-path` (PR a `qa` autorizado por el usuario).
- **Cambio:** job `changes` (`scripts/ci-docs-only.sh`) en `ci.yml` y `security.yml`; en PR con
  cambios solo en `docs/` o `*.md` se saltan build/race, integración, lint y trivy. gitleaks y
  govulncheck siguen. Push a `qa`/`main`, programados y manuales: todo, como antes.
- **Archivos:** `scripts/ci-docs-only.sh` (nuevo), `.github/workflows/ci.yml`,
  `.github/workflows/security.yml`, `docs/architecture/devsecops.md`, `decisions.md`.
- **Verificación pendiente:** el primer PR de solo documentación tras la fusión debe mostrar los
  jobs lentos como *skipped*.

## 2026-12-15 · Fase 13 · W1 — WhatsApp por Evolution API (puente mientras Meta aprueba)

- **Estado:** ✅ PR a `qa` (autorizado por el usuario).
  Nada desplegado: el perfil `whatsapp-evolution` está apagado por defecto.
- **Decisión:** ADR-0037 (número dedicado, riesgo de bloqueo aceptado, enlaces en lugar de botones
  solo con Evolution).
- **Cambio:**
  - Configuración `WHATSAPP_PROVIDER` (`meta`, `evolution`, `simulated` o vacío = como antes) y
    `EVOLUTION_*`, validadas sin mostrar la key.
  - Cliente `infrastructure/evolution`: textos de §9 con enlaces, un envío a la vez con pausa
    aleatoria, clasificación de errores.
  - `Deps.WhatsAppLinks`: los WhatsApp al cliente llevan los enlaces de un solo uso del correo.
  - Vigilancia del vínculo cada 15 min en el worker.
  - Compose de QA y PROD: servicio `evolution` (2.3.8, digest fijo), red `whatsapp` aislada, base
    propia (PostgreSQL aparte en QA; base en el clúster en PROD), sin capacidades, sin arrancar
    sin key de ≥ 32 caracteres.
- **Probado contra un Evolution real** (local, 2.3.8): arranca con la configuración endurecida;
  respuestas reales 401, 404 y 500 (teléfono no vinculado) clasificadas por el cliente; aislamiento
  de red comprobado.
- **Hallazgo:** la imagen de Evolution trae 16 CRITICAL y 359 HIGH con arreglo (Trivy); mitigado y
  documentado en ADR-0037.
- **Archivos:** `internal/platform/config/config.go` (+ pruebas),
  `notifications/application/service.go` (+ prueba), `notifications/infrastructure/evolution/`
  (nuevo, + pruebas), `internal/app/notifications.go` (+ pruebas), `cmd/worker/main.go`,
  `deploy/compose/docker-compose.{qa,prod}.yml`, ADR-0037, `notifications.md` §15,
  `docs/operations/whatsapp-evolution.md`, `decisions.md`, `pending-questions.md` (P61, P62).
- **Sigue:** PR a `qa` (autorización); en QA, configurar y vincular el número (runbook) con los
  números de prueba de P61; probar los 5 avisos y los enlaces; luego PROD con autorización.

## 2026-12-15 · Fase 13 · W1 validado en QA y prueba de botones

- **Estado:** ✅ W1 en QA (`745cef8`, PR #154) con el número dedicado vinculado (instancia
  `booka-qa`) y la lista blanca de P61 en el `.env` del servidor (nunca en Git).
- **Prueba real** (`wa_qa_test.py`, negocio sintético "QA WhatsApp 1797337388"): los 6 avisos
  salieron `SENT` al primer intento y llegaron al celular de prueba (confirmado por el usuario).
- **Enlace "no válido":** era el comportamiento esperado. El usuario tocó "Confirmar" en un mensaje
  anterior a mover la cita de hora y de especialista, y esos códigos se anulan (§13).
- **Botones con 2.3.8:** Evolution respondía 201 pero no llegaban (issue #2404). La encuesta y los
  textos sí llegaban.
- **2.4.0-rc2 en QA:** primero respondió 503 `LICENSE_REQUIRED` a todo. Se volvió a la 2.3.8 con el
  respaldo de la base de Evolution.
  - El usuario decidió registrarse. Al volver a la 2.4 fallaron las migraciones (`RuntimeConfig`
    ya existía, porque la restauración con `--clean` la había dejado). Se arregló borrando el
    esquema `evolution_api` y restaurando el respaldo completo.
  - Licencia activada por el usuario. Con ella llegaron el texto, los botones con enlace y los de
    respuesta, y la respuesta "Confirmar" volvió a Evolution (`buttonsResponseMessage`).
  - Ningún aviso de Booka se perdió en las ventanas sin envío.
- **Estado del servidor de QA:** Evolution 2.4.0-rc2 activada, con un archivo de override local
  (`docker-compose.evo-rc2-test.yml`) hasta desplegar W2. Respaldo de la base y la sesión en
  `/opt/booking/qa/backups/evolution-before-rc2-*`.

## 2026-12-15 · Fase 13 · W2 — Botones de respuesta con Evolution 2.4

- **Estado:** ✅ Código y pruebas en `feature/whatsapp-evolution-buttons`. PR a `qa` pendiente de
  autorización.
- **Decisión:** ADR-0038 (el usuario eligió los 3 botones de respuesta).
- **Cambio:**
  - **Cliente Evolution:** `sendButtons` con título, texto, pie y hasta 3 botones `reply`, cuyos
    ids son los códigos de un solo uso. Si Evolution rechaza los botones (400/422), el aviso sale
    como texto con enlaces. Nuevo `SetWebhook`.
  - **API:** webhook interno `POST /webhooks/evolution` con secreto en la cabecera
    `X-Booka-Webhook-Token`. Solo toma respuestas a botones, admite LID y nunca registra el cuerpo.
  - **Aplicación:** el botón "Cambiar hora" responde con el enlace de reagendar del mismo código,
    sin gastarlo, y respeta el límite de cambios y el estado de la cita. Confirmar y Cancelar
    siguen la regla de T7.5.
  - **Worker:** apunta el webhook de la instancia a la API al arrancar y cada 15 minutos.
  - **Configuración:** `EVOLUTION_BUTTONS`, `EVOLUTION_WEBHOOK_TOKEN` y `EVOLUTION_WEBHOOK_URL`.
  - **Compose de QA y PROD:** imagen 2.4.0-rc2 por digest, la API en la red `whatsapp` con el
    alias `booka-api` y `EVOLUTION_OPERATOR_EMAIL` para activar la licencia de forma automática.
  - **Caddy:** responde 404 a `/webhooks/evolution`.
- **Archivos:** `internal/platform/config/config.go` (+ pruebas),
  `notifications/domain/webhook.go`, `notifications/application/{service,webhook}.go`
  (+ pruebas), `notifications/infrastructure/evolution/{client,text}.go` (+ `buttons_test.go`),
  `notifications/interfaces/http/evolution_webhook.go` (+ pruebas),
  `internal/app/notifications.go` (+ pruebas), `cmd/api/main.go`,
  `deploy/compose/docker-compose.{qa,prod}.yml`, `deploy/compose/{qa,prod}/Caddyfile`,
  `.env.example`, ADR-0037/0038, `notifications.md` §15.1, runbook, `decisions.md`,
  `pending-questions.md`.
- **Sigue:** PR a `qa` (autorización). En QA: `EVOLUTION_BUTTONS` y `EVOLUTION_WEBHOOK_TOKEN` en el
  `.env`, quitar el override local, desplegar y probar de punta a punta (tocar cada botón). Luego
  PROD con autorización (licencia automática con el correo del usuario).
- **Actualización:** en QA (`4e01c79`, PR #155) con `EVOLUTION_BUTTONS=true`. El webhook se
  configuró solo, Caddy lo bloquea (404) y rechaza el secreto errado (401). En la prueba real, los 3
  toques que llegaron se aplicaron bien (detalle en `test-results.md`).

## 2026-12-15 · Fase 13 · Confirmar ya no gasta los demás botones

- **Estado:** ✅ en QA (`728e4dd`, PR #156) y validado por el usuario en su celular.
- **Cambio:** `application.apply` (respuestas a botones de Meta y de Evolution).
  - Confirmar gasta solo su código (`UseActionToken`).
  - Pasado el límite de cancelación no se gasta nada.
  - Lo demás gasta todos los códigos del mensaje, como en `UseLink`.
  - Pruebas: `TestConfirmButton` (cancelar después de confirmar), `TestCutoffSpendsNothing` y
    "Cambiar hora" después de confirmar en `TestRescheduleButton`.
- **Docs:** `notifications.md` §3 y §15.1, ADR-0038, `decisions.md`.
- **CI:** la primera corrida falló en `TestWhatsAppButtonsOnPostgres` y
  `TestWhatsAppButtonsConcurrently` (`internal/app`), que seguían la regla anterior; se ajustaron
  (cancelar después de confirmar cancela; con ambos botones a la vez la cancelación se aplica una
  vez) y la CI pasó 8/8.
- **QA:** mensajes nuevos al número de prueba; el usuario tocó Confirmar y Cambiar hora en
  "Nueva cita" (confirmada, y luego el enlace) y Cancelar y Cambiar hora en el "Recordatorio"
  (cancelada, y luego "ya no es válido"). Detalle en `test-results.md`.
- **Sigue:** W1/W2 a PROD con autorización y respuesta a P63 (2.4.0-rc2 con licencia o 2.3.8 sin
  botones en PROD).

## 2026-12-15 · Fase 13 · WhatsApp por Evolution en PROD (W1 + W2)

- **Estado:** ✅ en PROD, autorizado por el usuario (P63: 2.4.0-rc2; desvincular QA; pasos 1–5).
- **Código:** PR #158 `qa → main` (merge commit, 19/19 verificaciones) y `release-prod` de
  `d158456` ✅; `/healthz` `d158456` local y por `api.booka.com.co`.
- **Base:** `evolution` + usuario `evolution` en `booking-prod-db` (dueño de su base); contraseña
  directo al `.env`. Evolution migró su esquema en el clúster.
- **`.env` de PROD** (copias `.env.bak-before-evolution`, `.env.bak-before-whatsapp-on`): perfil
  `whatsapp-evolution`, proveedor `evolution`, clave de API y secreto del webhook propios
  (generados en el servidor), botones encendidos, `WHATSAPP_DAILY_LIMIT=200`, `WHATSAPP_ENABLED=true`.
- **Licencia:** manual con el túnel (el correo del operador no estaba guardado); `active`.
- **Vínculo:** instancia `booka`. El primer código vino antes de un `logout` y la sesión quedó
  inválida (515 → "Instance is being deleted/ended" → 401); se borró y recreó la instancia y el
  tercer código vinculó (`open`). Anotado en el runbook.
- **Comprobado:** log del worker `provider=evolution`, `"buttons":true`, "whatsapp phone linked",
  sin "webhook not configured"; `/webhook/find/booka` habilitado hacia la API interna con su
  cabecera; `POST /webhooks/evolution` desde internet → 404.
- **QA:** instancia `booka-qa` desvinculada (`close`); `WHATSAPP_ENABLED` de QA ahora se puede
  apagar desde su `.env` (este PR) y se apaga al desplegarlo.
- **Meta:** el negocio "Booka" quedó verificado en Meta (P17); falta número real y lo demás. El
  usuario sigue con Evolution por ahora.
- **Sigue:** prueba real en PROD con el número del usuario (cita en un negocio real, botones y
  cancelación); más adelante, migrar a la API oficial de Meta.

## 2026-12-17 · Fase 13 · Incidente: páginas públicas de negocios en 404 en PROD

- **Estado:** ✅ cerrado: arreglo y prevención en PROD el 2026-12-17 (detalle al final de la entrada).
- **Síntoma:** tras el despliegue de `business-web` (00:32 UTC), `app.booka.com.co/<slug>`
  respondía 404 y el sitemap no listaba negocios; la API pública sí los tenía.
- **Causa:** las webs de PROD llaman a `API_INTERNAL_URL=http://api:8080`. La API de Booka
  Clínica se une a `booking-prod_default` y Compose le da el alias `api` (su nombre de servicio),
  así que `api` resolvía a las dos APIs (172.30.1.4 clínica primero). La clínica responde 404 a
  `/businesses/*` y a `/plans`. Se manifestó tras el `release-prod` clínico de `afa6d6e`, que
  recreó el contenedor. Caddy y el webhook de Evolution ya usaban `booka-api` (#148); las webs no.
- **Mitigación (en el servidor):** `docker network disconnect` + `connect --alias clinical-api`
  de `clinical-prod-api-1` en `booking-prod_default`: queda solo `clinical-api`. Sin reinicios.
  **Se pierde en el próximo despliegue clínico** hasta que este arreglo llegue a PROD y se
  redespliegue cada web.
- **Arreglo:** `deploy/compose/prod/web/docker-compose.yml` → `http://booka-api:8080`. QA no
  cambia (la API clínica de QA está en otro servidor).
- **Prevención (decisión del usuario: las cuatro medidas):**
  1. backend clínico: su servicio de PROD se llama `clinical-api` (rama
     `feature/prod-service-clinical-api`);
  2. CI (`lint`): falla si un archivo de la pila PROD usa `api:8080` sin `booka-`/`clinical-`;
  3. `deploy.sh` (y `clinical-deploy`): tras las pruebas de humo, rollback si algún alias de las
     redes del proyecto apunta a dos contenedores (salvo `web`); en un rollback solo avisa;
  4. `prod-uptime`, job `public-pages`: un negocio real de la API debe tener página 200 y estar
     en el sitemap, y la landing debe mostrar el primer plan de `/plans`.
- **Sigue (en este orden):** PR a `qa` → `main` → `release-prod` de Booka (copia el compose de
  las webs) → el frontend redespliega business-web, admin-web y clinical-web → recién entonces
  el PR del backend clínico y su `release-prod`.
- **En PROD (2026-12-17, en ese orden):**
  - Booka: PR #162 → `qa` (`05a3def`), PR #163 → `main`, `release-prod` ✅ `05a3def`.
  - Frontend: redesplegó business-web, admin-web y clinical-web; las tres con
    `API_INTERNAL_URL=http://booka-api:8080` (comprobado en el servidor).
  - Backend clínico: PR #29 → `qa` (`332a2c5`), PR #30 → `main`, `release-prod` ✅ `332a2c5`;
    contenedor `clinical-prod-clinical-api-1`, alias en `booking-prod_default`: solo `clinical-api`.
  - Servidor: `booking-deploy` y `clinical-deploy` reinstalados desde `main` (copias
    `*.bak-20261217`; los anteriores coincidían con el repo).
  - `prod-uptime` manual ✅ los cuatro jobs, incluido `public-pages`.
  - Ramas `feature/web-api-internal-alias` y `feature/prod-service-clinical-api` borradas.

## 2026-12-17 · BOT0 — Diseño del asistente de WhatsApp

- **Estado:** 🚧 en `feature/b0-whatsapp-assistant`; documentos listos para revisión del usuario.
- **Archivos:** `docs/adr/0039-whatsapp-assistant.md`, `docs/adr/0040-whatsapp-number-per-business.md`
  (Propuestos), `docs/plan/assistant-plan.md`, índice de ADR, `roadmap.md`, `decisions.md`,
  `pending-questions.md` (P64–P68), `next-task.md`.
- **Hallazgos del código que cambiaron el diseño:** reservar exige un usuario real
  (`created_by` → `users`), por eso el actor `ASSISTANT` con las reglas del cliente; el cliente
  del negocio es único por teléfono; la disponibilidad es por profesional, servicio y día; no hay
  horario general del negocio; Evolution usa una sola instancia y el webhook descarta el texto
  escrito.
- **Pruebas:** no aplica (documentación).
- **Pendiente de BOT0:** aprobación de ADR y plan; prueba de capacidad de Evolution en QA (§6);
  comparación de transcripción (§7, cuentas del usuario); respuestas P64–P68.
- **Revisión del usuario (2026-12-17):** reserva sin iniciar sesión; reconocer al cliente; profesional
  pedido o cita más cercana; P64 sin confirmar; P65 y P66 aceptadas; P67 vincula otro celular; P68
  textos legales ajustados (§8); transcripción: un solo proveedor elegido por Claude (OpenAI
  `gpt-4o-mini-transcribe`), sin comparación. Plan y ADR-0039 ajustados.
- **Aprobación (2026-12-17):** el usuario aprobó ADR-0039, ADR-0040 y el plan; ADR → Aceptado.
- **Prueba de capacidad (2026-12-17, QA):** 20 instancias sin vincular ≈ 2,9 MiB cada una; una
  vinculada (segundo celular del usuario) ≈ +34 MiB; ~20 mensajes en 4 min: CPU con picos < 4 %,
  memoria estable. Con margen del 50 %: `ASSISTANT_MAX_INSTANCES = 5` en el piloto (límite actual de
  512 MiB), ≈ 25 negocios en el servidor PROD de 4 GB subiendo el límite a 1,5 GB, más de eso servidor
  más grande (decisión de costo). Instancias `captest-*` desvinculadas y borradas; `booka-qa` intacta.
  Detalle en `assistant-plan.md` §6.1.
- **Estado final:** ✅ BOT0 cerrado. **Sigue:** aprobación de BOT1.

## 2026-12-17 · BOT1 — Canal del asistente de WhatsApp (sin IA)

- **Estado:** 🚧 código y pruebas listos en `feature/bot1-assistant-channel` (nace de
  `feature/b0-whatsapp-assistant`; un solo PR a `qa` más adelante, con autorización).
- **Archivos:**
  - Migración `00057_assistant.sql` (`assistant_channels`, `assistant_contacts`,
    `assistant_conversations`, `assistant_messages`; todo con `business_id` y `ON DELETE CASCADE`
    desde `businesses`) y consultas `db/queries/assistant/`.
  - `internal/platform/evolution/` (cliente compartido de Evolution: instancias, QR o código,
    webhook, envío de texto y botones; los errores nunca citan el teléfono).
  - Módulo `internal/modules/assistant/` (dominio, aplicación, postgres, gateway, worker River,
    HTTP del dueño y webhook interno) + `internal/app/assistant.go`, `cmd/api`, `cmd/worker`,
    reglas depguard, cola River `assistant` (5 workers), `config` (`ASSISTANT_*`,
    `EVOLUTION_ASSISTANT_WEBHOOK_*`), OpenAPI (tag `Assistant`), compose QA/PROD, `.env.example`.
- **Qué hace:** el dueño vincula el número del negocio (QR o código, aceptando los términos v1),
  ve el estado, lo apaga/enciende o lo desvincula. El cliente que escribe recibe una vez el aviso de
  privacidad y luego el menú (Servicios → página pública, Mis citas → app, Hablar con una persona →
  el bot calla en esa conversación); STOP/INICIAR. Interruptor global (`ASSISTANT_ENABLED`), por
  negocio y lista de números fuera de PROD. Monitor de canales cada 15 min, cierre por 24 h sin
  mensajes y retención de 90 días.
- **Pruebas:** unitarias (dominio, aplicación, webhook, cliente Evolution, config), contrato
  OpenAPI, suites de seguridad (401 y aislamiento entre negocios en las 4 rutas nuevas) e
  integración con PostgreSQL. `task check` ✅. Detalle en `docs/testing/test-results.md`.
- **Pendiente de BOT1 (con autorización):** PR a `qa`; en QA, `.env` con `ASSISTANT_ENABLED=true`,
  allowlist y token generado en el servidor; vincular un número de prueba y probar el menú; prompt
  para el frontend (panel del dueño).
- **Prueba local contra Evolution de QA (2026-12-17):** montaje con túnel SSH y relay temporal
  (`docs/operations/assistant-local.md`); negocio sintético vinculado al celular de prueba del
  usuario; aviso, menú, Servicios, Mis citas y Hablar con una persona ✅ en el celular. Se
  encontraron y corrigieron dos errores de la vinculación por código (código tras un QR y
  reconexión tras el reinicio 515) y se agregaron logs del motivo de descarte. Falta STOP/INICIAR
  en el celular. El montaje sigue encendido hasta que el usuario pida limpiarlo.

## 2026-12-17 · BOT2 · Claude en solo lectura (local)

- **Estado:** ✅ Código y pruebas en `feature/bot2-assistant-ai` (nace de BOT1). Falta la prueba
  real en el celular con la clave de Anthropic y el conjunto de evaluación de texto.
- **Cambio:** puerto `Model` y adaptador `infrastructure/claude` (SDK oficial de Go); puerto
  `Knowledge` y su adaptador en `internal/app` (perfil, catálogo público, disponibilidad pública y
  `CustomerForAssistant` de scheduling); herramientas `buscar_horarios` y `pasar_a_humano`; turno
  en tres pasos con `busy_until`; tope por hora; uso mensual en `assistant_usage` (migración
  00058); variables `ANTHROPIC_API_KEY`, `ASSISTANT_MODEL`, `ASSISTANT_EFFORT`,
  `ASSISTANT_MAX_MESSAGES_PER_HOUR` (solo worker) en compose y `.env.example`.
- **Decisiones:** `decisions.md` (2026-12-17 · BOT2).
- **Pruebas:** `test-results.md` (2026-12-17 · BOT2).
- **Sigue:** el usuario pone `ANTHROPIC_API_KEY` en su `.env` local; reconstruir DEV y probar en
  el celular; luego el conjunto de evaluación de texto (cuesta dinero: con aprobación).

## 2026-12-17 · BOT2 · Prueba en el celular y evaluación de texto

- **Estado:** ✅ Prueba real en el celular del usuario (horarios iguales al motor, paso a persona,
  ≈ USD 0,01 por respuesta) y evaluación de texto 41/41 con Claude real (p90 4,2 s).
- **Archivos:** `infrastructure/claude/eval_test.go` (etiqueta `aieval`, no corre en CI),
  `infrastructure/claude/testdata/eval-text.json`, `docs/testing/assistant-eval-2026-12-17.md`;
  instrucciones del modelo ajustadas (no insinuar cupos sin buscar, no decir que reserva, tono
  natural).
- **Entorno local:** memoria de Docker Desktop subida de 2 a 8 GB (se caía al compilar).
- **Sigue:** PR a `qa` con BOT0 + BOT1 + BOT2 (autorizado por el usuario).

## 2026-12-17 · BOT3 · Agendar, cambiar y cancelar con botón (local)

- **Estado:** ✅ Código y pruebas en `feature/bot3-assistant-booking` (nace de BOT2). PR #168
  (BOT0–BOT2 → `qa`) sigue abierto con CI en verde, sin merge: el usuario prefiere probar todo en
  local y pasar a QA al final con un solo PR. Falta la prueba en el celular.
- **Cambio:**
  - `scheduling`: migración 00059 (`created_by` opcional y `created_via` APP/STAFF/ASSISTANT con
    backfill); `NewAssistantAppointment`; `BookForAssistant` (reglas de la app, tope por número,
    bloqueo por negocio y número, cliente creado por el asistente).
  - `assistant`: migración 00060 (`assistant_proposals`, tipo de mensaje `PROPOSAL`); herramientas
    `proponer_cita`, `proponer_cancelacion` y `proponer_cambio`; resumen del servidor con dos
    botones; el botón se atiende sin el modelo, en un savepoint de la transacción del turno;
    puerto `Booking` y adaptador `internal/app/AssistantBooking`.
  - El worker usa un `scheduling` completo enlazado a notificaciones.
  - Instrucciones del modelo: propone y pide tocar el botón; nunca dice que ya quedó hecho.
- **Decisiones:** `decisions.md` (2026-12-17 · BOT3) y nota en ADR-0039 §4.
- **Pruebas:** `test-results.md` (2026-12-17 · BOT3); evaluación 47/47
  (`docs/testing/assistant-eval-bot3-2026-12-17.md`).
- **Prueba en el celular (2026-12-17):** ✅ agendar, cambiar la hora y cancelar con los botones, con
  Claude real (`test-results.md`).
- **Sigue:** aprobación de BOT4 (bandeja del equipo) o BOT2a (notas de voz).

## 2026-12-17 · BOT4 · Bandeja del equipo (local)

- **Estado:** ✅ Código y pruebas en `feature/bot4-assistant-inbox` (nace de BOT3). Sin PR (un solo
  PR a `qa` al final, con autorización).
- **Cambio:**
  - Migración 00061: quién tomó la conversación (`taken_by`, `taken_by_name`, `taken_at`), cuándo se
    avisó al equipo (`handoff_notified_at`) y autor de los mensajes del equipo
    (`author_user_id`, `author_name`); índice de la bandeja.
  - API de la bandeja (cualquier miembro): `GET …/assistant/conversations`,
    `GET …/conversations/{id}`, `POST …/take`, `POST …/messages`, `POST …/release` (OpenAPI).
  - Aviso por correo al equipo (dueños, recepción y auxiliares) al pasar a una persona, uno por
    conversación cada 30 min (job `assistant.notify_handoff`, paquete `assistant/infrastructure/notice`).
  - Contrato `identity.Team` (nombre y correos de los miembros).
  - El historial del modelo marca lo que escribió el equipo.
- **Decisiones:** `decisions.md` (2026-12-17 · BOT4).
- **Pruebas:** `test-results.md` (2026-12-17 · BOT4).
- **Prueba en el celular (2026-12-17):** ✅ HUMANO → correo al equipo; el dueño tomó, escribió y
  devolvió la conversación; el asistente retomó (`test-results.md`).
- **Sigue:** prompt para el frontend (bandeja en el portal);
  aprobación de BOT2a o del PR a `qa`.

## 2026-12-17 · BOT2a · Notas de voz (local)

- **Estado:** 🟡 Código y pruebas automáticas en `feature/bot2a-assistant-voice` (nace de BOT4).
  Evaluación con 60 notas sintéticas: **fecha y hora 60/60**, p90 7,2 s, ≈ USD 1,13. Falta la prueba
  en el celular. Sin PR
  (un solo PR a `qa` al final, con autorización).
- **Cambio:**
  - Migración 00062: duración, referencia temporal y estado de la transcripción en
    `assistant_messages`; `transcriptions` y `audio_seconds` en `assistant_usage`.
  - Webhook: guarda la duración y la referencia del audio (sin vista previa).
  - `platform/evolution`: `DownloadMedia` (`/chat/getBase64FromMediaMessage`, tope 16 MB).
  - Puerto `Transcriber` y paquete `assistant/infrastructure/openai` (`gpt-transcribe`, español,
    pistas con los nombres del negocio, confianza por log-probabilidades).
  - Worker: transcribe antes del turno, fuera de la transacción; límites de 2 min y 10 por hora;
    respuestas fijas cuando no se puede; el modelo recibe «[Nota de voz:]» o «transcripción dudosa».
  - Bandeja: `transcript` y `audioSeconds` en los mensajes (OpenAPI).
  - Configuración: `OPENAI_API_KEY`, `ASSISTANT_TRANSCRIBE_MODEL` (DEV, QA y PROD).
  - Evaluación de voz (`-tags aieval`, `TestVoiceEval`): 60 notas sintéticas con acentos y ruido.
- **Decisiones:** `decisions.md` (2026-12-17 · BOT2a).
- **Pruebas:** `test-results.md` (2026-12-17 · BOT2a).
- **Clave de OpenAI:** el usuario la pegó en el chat; queda en el `.env` local (fuera de Git). Se le
  recomendó revocarla al terminar las pruebas locales y crear otra para QA directo en el servidor.
- **Sigue:** prueba en el celular; luego el PR único a `qa` (con autorización).

## 2026-12-17 · BOT2a · Vinculación sin logout y reapertura (local)

- **Estado:** 🟡 Commit `4eb2840` en `feature/bot2a-assistant-voice`. Falta ver en el celular que el
  canal se conecte solo (WhatsApp bloqueó las vinculaciones ese día).
- **Problema:** el celular decía "vinculado" y no llegaban mensajes. Evolution 2.4.0-rc2 deja
  `isDeleting` tras un logout y nunca reconecta esa instancia; además guarda `connecting`, así que
  la API y el monitor no lo veían.
- **Cambio:** la vinculación recrea la instancia en vez de hacer logout (reintenta mientras
  Evolution libera el nombre); el adaptador lee el estado en vivo (`connectionState`); el monitor,
  cada 5 minutos, reabre una vez la sesión de un número vinculado que quedó cerrado.
- **Decisiones:** `decisions.md` (2026-12-17 · BOT2a — Vinculación sin logout). ADR-0040 actualizado.
- **Pruebas:** `test-results.md` (2026-12-17 · BOT2a · Vinculación sin logout).
- **Hallazgo de producto (P73):** el código de vinculación de Evolution cambia cada ~45 s.

## 2026-12-17 · BOT7 · M0 — Meta y Evolution por parámetro (documentación)

- **Estado:** 🟡 ADR-0041 **propuesto** y plan §13 en `feature/bot7-assistant-meta` (nace de
  BOT2a). Sin código. Espera la aprobación del usuario (P69).
- **Meta:** revisión de la cuenta (solo lectura); el usuario pasó la app a Tech Provider y envió la
  revisión de permisos (P70). Plantillas solo en la cuenta de prueba (P71).
- **Archivos:** `docs/adr/0041-assistant-meta-cloud-api.md`, `docs/adr/README.md`,
  `docs/plan/assistant-plan.md` (§11 y §13), `decisions.md`, `pending-questions.md`, este archivo,
  `next-task.md`.
- **Sigue:** con la aprobación, M1 (separar vinculación y mensajería, `ASSISTANT_PROVIDER`).

## 2026-12-17 · BOT7 · M1 — Proveedor por canal (local)

- **Estado:** ✅ en `feature/bot7-assistant-meta`. ADR-0041 y §13 aprobados por el usuario.
- **Hecho:** migración 00063 (`provider`, `phone_number_id`, `waba_id`; `instance` opcional;
  restricciones por proveedor); `Linker` + `Messenger`; elección por canal (`Channel.Line()`);
  `ASSISTANT_PROVIDER` (evolution|meta) en config, `.env.example` y compose (api y worker);
  409 `ASSISTANT_LINK_UNAVAILABLE` (OpenAPI); el tope cuenta solo Evolution; monitor y
  desvinculación ignoran Evolution para canales Meta.
- **Archivos:** `db/migrations/00063_assistant_provider.sql`, `db/queries/assistant/assistant.sql`,
  `sqlcgen`, `assistant/domain/channel.go`, `application/{ports,channel,messages,voice,maintenance}.go`,
  `assistanttest`, `postgres/store.go`, `interfaces/http/handler.go`, `internal/app/assistant.go`,
  `internal/platform/config/config.go`, `api/openapi.yaml`, compose, `.env.example`; pruebas
  `application/provider_test.go`, `interfaces/http/provider_test.go`, `domain_test.go`,
  `config_test.go`, `internal/app/assistant_provider_integration_test.go`.
- **Pruebas:** ver `docs/testing/test-results.md` (unitarias, integración, mutaciones, migración
  ida y vuelta en DEV, `task check`, `sqlc:check`).
- **Incidente menor (DEV):** al probar la migración, un `task up` falló por DNS y el `down` corrió
  con la imagen vieja: revirtió y reaplicó la 00062 dos veces en DEV (datos sintéticos; se pierden
  las columnas de audio de mensajes viejos de DEV). Sin efecto fuera de DEV.
- **Sigue:** M2 (`internal/platform/meta` y la mensajería de Meta).

## 2026-12-17 · BOT7 · M2 — Cliente Graph compartido y mensajería de Meta (local)

- **Estado:** ✅ en `feature/bot7-assistant-meta`.
- **Hecho:** `internal/platform/meta` (envío, medios, descarga solo desde hosts de Meta,
  clasificación de errores con `WINDOW_CLOSED`); notificaciones usa el cliente compartido sin
  cambiar sus pruebas; `assistant/infrastructure/cloudapi` (texto, botones, audio) cableado con el
  token de Booka en `internal/app/assistant.go`.
- **Archivos:** `internal/platform/meta/{meta.go,meta_test.go}`,
  `notifications/infrastructure/whatsapp/client.go`,
  `assistant/infrastructure/cloudapi/{cloudapi.go,cloudapi_test.go}`, `internal/app/assistant.go`,
  ADR-0041, `notifications.md`, plan §13.
- **Pruebas:** ver `docs/testing/test-results.md`.
- **Sigue:** M3 — webhook único `/webhooks/whatsapp` enrutado por `phone_number_id`.

## 2026-12-17 · BOT7 · M3 — Webhook único repartido por número (local)

- **Estado:** ✅ en `feature/bot7-assistant-meta`.
- **Hecho:** `meta.SplitByNumber`; reparto en el webhook de notificaciones (`BookaNumberID`,
  `Numbers`); `assistanthttp.MetaReceiver` y `ParseMeta`; `ChannelByPhoneNumberID` (sqlc);
  `Inbound.PhoneNumberID` y `Channel.Receives`; duración de la nota leída del audio
  (`Audio.Seconds`, `SaveTranscript` guarda `audio_seconds` si faltaba); OpenAPI del webhook.
- **Archivos:** `internal/platform/meta/meta.go`, `notifications/interfaces/http/webhook.go`,
  `assistant/interfaces/http/meta_webhook.go`, `assistant/application/{messages,voice,ports}.go`,
  `assistant/domain/{channel,conversation}.go`, `postgres/store.go`, `assistant.sql` + `sqlcgen`,
  `cloudapi/cloudapi.go`, `assistanttest`, `cmd/api/main.go`, `api/openapi.yaml`; pruebas nuevas
  en `meta_test.go`, `webhook_test.go`, `meta_webhook_test.go`, `provider_test.go`,
  `voice_test.go`, `ogg_test.go` y la integración del proveedor.
- **Sigue:** M5 — ventana de 24 h en la bandeja y vinculación de números Meta por el administrador.

## 2026-12-17 · BOT7 · M5 — Ventana de 24 h y vinculación por el administrador (local)

- **Estado:** ✅ en `feature/bot7-assistant-meta`.
- **Hecho:** 409 `WINDOW_CLOSED` en la bandeja de canales Meta sin mensaje del cliente en 24 h;
  `PUT /api/v1/admin/businesses/{businessId}/assistant/meta-number` (solo administrador de la
  plataforma; número verificado en Graph; auditoría `assistant.meta_linked`; 409
  `ASSISTANT_NUMBER_IN_USE`); `meta.PhoneNumber` y `meta.E164`; puerto `MetaNumbers`;
  `RequirePlatformAdmin` en el `Authorizer` del asistente; migración 00064 (índice parcial).
- **Archivos:** `db/migrations/00064_assistant_meta_number_reuse.sql`, `assistant.sql` +
  `sqlcgen`, `assistant/application/{metalink,inbox,channel,ports}.go`,
  `assistant/interfaces/http/{handler,inbox}.go`, `cloudapi/cloudapi.go`,
  `internal/platform/meta/meta.go`, `internal/app/assistant.go`, `assistanttest`,
  `api/openapi.yaml`; pruebas en `metalink_test.go`, `provider_test.go`, `meta_test.go`,
  `cloudapi_test.go`, integración del proveedor y contrato.
- **DEV:** 00064 aplicada, revertida y reaplicada sin pérdida de datos.
- **Sigue:** M6 — OpenAPI/integración/seguridad y prueba en QA con el número de prueba de Meta
  (requiere autorizar el despliegue a QA).

## 2026-12-17 · BOT7 · M6 — Parte local (seguridad y casos pendientes)

- **Estado:** 🔄 parte local ✅ en `feature/bot7-assistant-meta`; falta la prueba real con el
  número de prueba de Meta.
- **Hecho:** `tests/security/assistant_meta_test.go` (solo administrador, auditoría, sin
  asignación masiva); prueba HTTP del 409 `WINDOW_CLOSED`; caso de teléfono inválido devuelto por
  Meta.
- **Hallazgo:** el webhook de la app de Meta (`booking-platform`) apunta al dominio de QA, y QA no
  tiene configurado Meta ni el bot.
- **Sigue:** prueba real con el número de prueba de Meta (requiere autorización: ruta temporal del
  webhook en QA hacia la API local, o despliegue).

## 2026-12-18 · BOT7 · M6 — Prueba real con Meta

- **Estado:** ✅ en `feature/bot7-assistant-meta`.
- **Hecho:** prueba de punta a punta con el número de prueba de Meta (ver `test-results.md`);
  arreglo de compose (`884f15b`): la `api` recibe el token y el id del número de Booka.
- **QA:** ruta temporal del webhook en Caddy (autorizada) aplicada y revertida; la app quedó
  suscrita a la cuenta de prueba de Meta.
- **Meta:** revisión de la app aprobada (2026-12-18).
- **Sigue:** M7 (variables y secretos, guía de operación con la suscripción `subscribed_apps`);
  M4 (Embedded Signup) cuando el usuario lo apruebe; el usuario restablece el App Secret (quedó en
  el chat) y deja vencer el token temporal.

## 2026-12-18 · BOT7 · M4 — Embedded Signup (backend)

- **Estado:** ✅ backend en `feature/bot7-assistant-meta` (aprobado: «Sí, apruebo con las dos
  opciones, arranca M4»; app publicada). Falta el botón en el frontend y la prueba real.
- **Hecho:** `POST /api/v1/business/{businessId}/assistant/channel/meta` (OWNER): canje del código,
  verificación del número en la cuenta, suscripción de la app y registro con PIN solo para números
  nuevos (los de la app WhatsApp Business no se registran). Token y PIN cifrados (AES-256-GCM,
  `internal/platform/secretbox`, migración 00065). Envío con el token del negocio. Desvincular
  borra credenciales y quita la suscripción. Monitor del número en el worker. `provider` y
  `metaSignup` en el canal.
- **Archivos:** `internal/platform/secretbox/*`, `db/migrations/00065_assistant_meta_credentials.sql`,
  `db/queries/assistant/assistant.sql` + sqlc, `internal/platform/meta/meta.go`,
  `internal/platform/config/config.go`, `application/{signup,channel,maintenance,ports}.go`,
  `assistanttest/{assistanttest,signup}.go`, `infrastructure/cloudapi/{cloudapi,signup}.go`,
  `infrastructure/postgres/store.go`, `interfaces/http/handler.go`, `internal/app/assistant.go`,
  `api/openapi.yaml`, compose dev/qa/prod, `.env.example`, `.gitleaksignore`; pruebas nuevas en
  `signup_test.go` (aplicación, cloudapi, HTTP), `meta_test.go`, `config_test.go`, contrato,
  aislamiento e integración.
- **DEV:** 00065 aplicada, revertida y reaplicada.
- **Sigue:** M7 (guía de variables y secretos); el usuario crea la configuración de Embedded
  Signup en Meta y agrega los dominios del portal; el frontend implementa
  `docs/plan/assistant-embedded-signup-frontend.md`; prueba real de M4.

## 2026-12-18 · BOT7 · M7 — Variables, secretos y guía de operación

- **Estado:** ✅ en `feature/bot7-assistant-meta` (aprobado: «Sí, arranca con M7»).
- **Hecho:** `docs/operations/whatsapp-meta.md`; referencias en `environments.md` y
  `qa-deployment.md`; P69/P70 cerradas, P74 (webhook único QA/PROD) y P75 (rotación de la clave)
  abiertas. Con autorización del usuario, en Meta (vía Claude in Chrome): dominios del portal,
  ajustes de OAuth y configuración de Embedded Signup `1995714888066649`; verificado con la API
  de Meta. `.env` local con `META_APP_ID`, el config id y una clave nueva; API y worker
  reiniciados (`meta_signup: true` en la api).
- **Hallazgo:** QA usa `WHATSAPP_APP_SECRET` para el webhook: al restablecer el App Secret hay que
  actualizar QA de inmediato (guía §7).
- **Sigue:** el usuario restablece el App Secret; frontend del Embedded Signup; decidir P74 y P75;
  PR único a `qa` con autorización.

## 2026-12-18 · BOT7 — Despliegue a QA, términos `meta-v1` y app de Meta para QA

- **Estado:** ✅ en QA (autorizaciones del usuario en el chat para PR, merge, despliegue y `.env` de QA).
- **PR #169** (`9edbb9c`): asistente de WhatsApp BOT0–BOT7 en `qa`. Términos `meta-v1` para números
  conectados con Meta (`currentTermsVersion`); prompt del frontend reescrito para un panel solo
  Meta (`docs/plan/assistant-frontend-prompt.md`). `.env` de QA con `ASSISTANT_*`, `META_*`,
  clave de tokens y llaves de IA (copiadas sin mostrarlas).
- **PR #170** (`002ea99`): el worker de QA no arrancaba (`WHATSAPP_APP_SECRET` exigido a ambos
  binarios). `Config.CheckAPI()` lo exige solo en `api serve`. `.gitleaksignore` con las huellas
  nuevas de las llaves sintéticas.
- **Plantillas en la cuenta real de Booka:** creadas las 5 que faltaban (`recordatorio_cita`,
  `cita_cambio_barbero`, `cita_reprogramada`, `cita_cancelada`, `cita_agendada_negocio` con botón
  a PROD); en revisión de Meta. Decisión: Meta es el proveedor principal; Evolution queda solo en
  código.
- **P74 decidida:** app de Meta separada para QA, `booking-platform-qa` (1911516813497016), con
  configuración de Embedded Signup 1972597520787279 y el número de prueba. QA usa su secreto,
  token de usuario del sistema y token de verificación nuevos; webhook verificado y app suscrita
  a la cuenta de prueba. La app vieja sigue suscrita, pero QA rechaza sus entregas (firma
  inválida, 401), así que no hay duplicados.
- **PR #171** (`585ecc2`): hallazgo en la prueba real: el número de prueba era a la vez el de
  notificaciones y el vinculado a un negocio, y el webhook dejaba sus mensajes en
  notificaciones (el asistente nunca los vio). Decisión del usuario: dos números. La vinculación
  del administrador y el Embedded Signup rechazan el número de Booka (`BOOKA_NUMBER`). El número
  de prueba se desvinculó de Barberia Sebastian; queda solo para notificaciones.
- **Pruebas:** CI de los tres PR en verde; `release-qa` exitoso en los tres despliegues; api y
  worker estables con la versión `585ecc2`. Detalle en `docs/testing/test-results.md`.
- **Pendiente:** la prueba de ida y vuelta del asistente necesita un número propio de negocio. El
  usuario eligió uno del portafolio "Prowellnes Colombia" (fuera de la cuenta de Booka), que solo
  se puede conectar con Embedded Signup desde el panel del frontend.
- **Sigue:** frontend del panel Meta en QA → Embedded Signup con ese número → prueba de ida y
  vuelta; revisar la aprobación de las 5 plantillas de la cuenta real; probar notificaciones con
  `WHATSAPP_PROVIDER=meta` en QA.

## 2026-12-18 · PG · PG-B1 + PG-B5 — Plan Booka Gratis y lo que incluye cada plan

- **Estado:** ✅ en `feature/pg-b1-free-plan` (aprobado: «Sí, arranca con PG-B1 y PG-B5»).
- **Hecho:** migración 00066 (columnas de lo que incluye cada plan, plan `gratis`, precios 0 solo
  para él); dominio `Features`/`FeaturesOf`/`Free`; el administrador edita los campos nuevos;
  Gratis no se compra ni se asigna (409 `PLAN_NOT_PURCHASABLE`); contrato
  `subscriptions.PlanFeatures`; `poweredByBooka` en `GET /api/v1/businesses/{slug}` (esquema
  `PublicBusinessDetail`). ADR-0042. Incluye el plan `docs/plan/free-plan.md`.
- **Cambio de comportamiento:** un precio 0 en un plan pago se rechaza tras leer el plan (antes en
  la validación inicial); el código sigue siendo `INVALID_PRICE`.
- **DEV:** 00066 aplicada, revertida y reaplicada; planes verificados.
- **Sigue:** PR a `qa` (requiere autorización); el frontend puede empezar PG1; luego PG-B4 (sin
  WhatsApp y asistente según el plan).

## 2026-12-18 · PG · Topes por plan, PG-B4, PG-B2, PG-B3 y PG-B6 — Booka Gratis completo

- **Estado:** ✅ en `feature/pg-b1-free-plan` (aprobado: «sí, apruebo esos topes, impleméntalos
  pero implementa Booka Gratis»). Sin PR ni despliegue. No aprobados y **no hechos**: el cambio a
  Haiku y la guarda «solo horas reales».
- **Topes (commits 4f4960c, 450ffc6):** mensajes del asistente y avisos de WhatsApp al mes por
  plan (Solo 250/500, Pro 400/1.200, Premium 550/2.000, Gratis 0/0). El tope de WhatsApp de un
  negocio sale de su plan si la plataforma no le fijó uno.
- **PG-B4 (0f8f88d):** el asistente cuenta mensajes (nota de voz: 1 por 30 s), en Gratis guarda
  silencio, al llegar al tope responde una vez al cliente y avisa una vez al dueño; 409
  `PLAN_FEATURE_UNAVAILABLE`; `AssistantChannel.plan`. Migración 00067.
- **PG-B2 (b79b384):** tope de citas en línea al mes en la zona del negocio, contado en la
  transacción de la reserva con bloqueo por negocio; 409 `PLAN_APPOINTMENT_LIMIT`;
  `SubscriptionSummary.usage`; `acceptingBookings`/`bookingsClosedReason` en lo público. 00068.
- **PG-B3 (eba0de2, aa68968):** el fin de la demo, la renovación fallida y el plan cancelado bajan
  a Gratis (`ACTIVE` + `gratis`), sin purga ni aviso de borrado; profesionales que no caben →
  `INACTIVE` (queda el del dueño o el más antiguo), auditados, sin perder citas; segundo negocio
  en Gratis; tercer negocio 409 mientras otro siga en Gratis; métrica `FREE` (00069) y `free` en
  el snapshot; Booka Clínica fuera de Gratis. Comando `api admin convert-to-free [--apply]`
  (en seco por defecto; **no ejecutado en PROD**). **Error encontrado por la prueba en
  PostgreSQL:** `owner_id` no se leía de la base (el ajuste conservaba al más antiguo en vez del
  dueño); corregido.
- **PG-B6 (31afb93):** último acceso de los miembros por negocio (identity lo informa al
  autenticar, máx. una vez por hora), aviso `INACTIVE` a los 6 meses, archivo a los 12 (≥ 30 días
  tras el aviso; deja de estar `entitled`), recuperación al entrar un miembro. 00070.
- **DEV:** 00067–00070 aplicadas, revertidas y reaplicadas; `convert-to-free` en seco: 0 negocios.
- **Pendiente:** textos de los correos (P77), regla del tercer negocio (P76), contrato con el
  frontend (P78), comando en PROD (P79). PR a `qa` con autorización.

## 2026-12-18 · Asistente — Claude Haiku 5.5 por defecto

- **Estado:** ✅ en `feature/assistant-haiku` (usuario: «Cambia que el modelo sea Haiku 5.5»).
- **Hecho:** `ASSISTANT_MODEL` por defecto `claude-haiku-5-5` y `ASSISTANT_EFFORT` `medium` en
  `config.go`, los compose de DEV/QA/PROD y `.env.example`; guía local y `decisions.md`. QA y PROD
  no fijan el modelo en su `.env` (verificado por nombre), así que el despliegue lo aplica.
- **Por qué `medium`:** es el único esfuerzo de Haiku que llegó a la meta de voz (57/60, 95 %).
- **Sigue:** PR a `qa` y despliegue; verificar en QA el log del worker y una conversación real.

## 2026-12-19 · FID — Plan de fidelización (tarjeta de sellos)

- **Estado:** ✅ plan escrito en `feature/loyalty-plan` (usuario: «Sí, escríbelo con el aviso diario al
  profesional»). Sin código.
- **Archivos:** `docs/plan/loyalty-plan.md`, `docs/adr/0043-loyalty-stamp-card.md` (propuesto),
  `docs/adr/README.md`, `decisions.md`, `pending-questions.md` (P80, P81), `next-task.md`.
- **Decisiones:** todos los planes; solo cuenta la cita completada por el profesional; sin
  vencimiento; premio devuelto si el cliente no asiste; aviso por correo y WhatsApp; aviso diario
  al profesional con citas sin cerrar.
- **Sigue:** FID-0 y FID-1 con aprobación.

## 2026-12-19 · FID-0 y FID-1 — Programa de fidelización del negocio

- **Estado:** ✅ en `feature/loyalty-plan` (usuario: «arranca con FID-0 y FID-1, acumula varias
  funcionalidades y después hacemos un PR a QA; prueba local todo»).
- **Hecho:** módulo nuevo `loyalty` (dominio, aplicación, Postgres con sqlc, HTTP, depguard);
  migración 00071 (`loyalty_programs`, `loyalty_program_services`); `GET` (personal) y `PUT` (dueño)
  `/api/v1/business/{businessId}/loyalty-program`, auditado; lista nula = todos los servicios;
  servicios validados con el contrato nuevo `catalog.Services` y con la llave foránea compuesta.
  OpenAPI (tag `Loyalty`), ADR-0043 aceptado, `database.md`. P80 aprobada (correo a las 20:00).
- **Pruebas:** unitarias (dominio y aplicación), contrato, suite de seguridad, integración con
  PostgreSQL (`TestLoyaltyProgramOnPostgres`); `task check` ✅ (govulncheck al reintentar por DNS).
- **Sigue:** FID-2 (sellos al completar la cita y aviso diario al profesional).

## 2026-12-19 · FID-2 — Sellos al completar la cita y aviso diario de citas sin cerrar

- **Estado:** ✅ en `feature/loyalty-plan` (se acumula con FID-1 para un solo PR a `qa`).
- **Hecho:**
  - Migración 00072: `loyalty_cards`, `loyalty_stamps` (único por cita) y `loyalty_rewards`.
  - `scheduling` acepta varios oyentes de eventos (`AddEventListener`); el evento lleva cliente y
    servicio. `loyalty` escucha `COMPLETED` dentro de la transacción de la cita: sello, y premio
    al llegar a N. Si el dueño baja N, las tarjetas que ya lo alcanzan reciben su premio.
  - Migración 00073 y job `scheduling.staff_digests` (cada 30 min): a las 20:00 hora del negocio,
    correo al profesional (o a los dueños si no tiene cuenta) con las citas del día que terminaron
    y siguen abiertas; registrado en `staff_digests`, uno por profesional y día; un correo fallido
    se reintenta en la siguiente corrida de esa hora.
- **Pruebas:** unitarias (`TestStampsOfCompletedAppointments`, `TestLowerStampsSettlesCards`,
  `TestSendStaffDigests`, `TestSender`), integración (`TestLoyaltyStampsOnPostgres`,
  `TestStaffDigestOnPostgres`) y suite de integración completa; `task check` ✅, `task sqlc:check` ✅.
- **Limitación conocida:** las citas que terminan después de las 20:00 no entran en el aviso de
  ese día.
- **Sigue:** FID-3 (pedir el servicio gratis al reservar).

## 2026-12-19 · FID-3 — Pedir el servicio gratis al reservar

- **Estado:** ✅ en `feature/loyalty-plan` (se acumula para el PR a `qa`).
- **Hecho:**
  - Migración 00074: `appointments.loyalty_reward`; la cita gratis cuesta 0 y guarda el precio de
    lista.
  - `useLoyaltyReward` en `POST /api/v1/appointments` (cliente) y en la reserva manual de la
    agenda; respuesta `loyaltyReward` en las citas (cliente, agenda, detalle, mis citas).
  - Contrato nuevo `scheduling.LoyaltyRewards`: `loyalty` aparta el premio más antiguo en la misma
    transacción (409 `LOYALTY_REWARD_UNAVAILABLE` / `LOYALTY_SERVICE_NOT_ELIGIBLE`).
  - Al completar se gasta y no suma sello; al cancelar o con «No asistió» se devuelve.
    Reprogramar conserva el premio (es la misma cita).
- **Pruebas:** unitarias (`TestRewardLifecycle`, `TestBookWithLoyaltyReward`,
  `TestServiceSnapshotFree`), contrato (409 sin programa), integración
  `TestLoyaltyRewardsOnPostgres` con la reserva del cliente y la de la agenda a la vez (gana una;
  repetida 3 veces). `task check` ✅.
- **Pendiente:** el asistente de WhatsApp aún no ofrece el premio (FID-6).
- **Sigue:** FID-4 (vista del cliente, tarjeta en la ficha y ajuste manual, página pública).

## 2026-12-19 · FID-4 — Vista del cliente y del negocio, y prompt del frontend

- **Estado:** ✅ en `feature/loyalty-plan` (usuario: «sigue con FID-4»). Con esto la versión mínima
  útil (FID-1 a FID-4) está completa en la rama.
- **Hecho:**
  - `GET /api/v1/me/loyalty`: tarjetas del cliente en cada negocio con programa activo, o pausado si
    la tarjeta aún tiene sellos o premios.
  - Tarjeta en la ficha del cliente (personal) con historial; ajuste manual ±1 del dueño, con
    motivo y auditado (`loyalty.stamps_adjusted`).
  - Programa en la página pública (`GET /api/v1/businesses/{slug}/loyalty-program`).
  - Contratos nuevos `scheduling.CustomerDirectory` y `catalog.Services.ActiveServiceNames`;
    `loyalty` recibe sus dependencias en `Deps`; índice 00075 `customers(user_id)`.
  - OpenAPI: 4 rutas y 6 esquemas. Prompt del frontend en `docs/plan/loyalty-frontend-prompt.md`.
- **Pruebas:** unitarias (`TestMyCards`, `TestCustomerCardAndAdjustments`, `TestPublicProgram`,
  `TestCardRemoveStamp`), contrato (`TestContractLoyaltyCards`), suite de seguridad (aislamiento
  por negocio cubre las rutas nuevas), integración (`TestLoyaltyCardsOnPostgres`); `task check` ✅.
- **Sigue:** probar todo en DEV (migraciones 00071–00075 arriba, abajo y arriba; recorrido de los
  endpoints) y pedir autorización para el PR a `qa`. Después, FID-5 a FID-7 (P81 pendiente).

## 2026-12-19 · FID-5 — Aviso «Ganaste un servicio gratis»

- **Estado:** ✅ en `feature/loyalty-plan` (usuario: «sigue con FID-5, FID-6 y FID-7 en la misma rama»).
- **Hecho:**
  - Tipo de mensaje `LOYALTY_REWARD_EARNED` (migración 00076): WhatsApp (si la cita tiene teléfono)
    y correo al cliente, encolados en la transacción de la cita que llena la tarjeta.
  - Contrato nuevo `internal/modules/loyalty/contract` (`RewardListener`); `notifications` lo
    implementa (`LoyaltyRewardEarned`) y `app.LinkLoyaltyNotices` lo conecta en API y worker.
  - Cuenta para el tope de WhatsApp del plan (Booka Gratis: solo correo); respeta las preferencias;
    se omite si la cita ya no está completada al enviarlo.
  - Correo con botón «Reservar mi servicio gratis» → `PUBLIC_APP_URL/{slug}`; plantilla Meta
    `premio_fidelidad` ({{1}} nombre, {{2}} negocio); texto de Evolution con el enlace.
  - OpenAPI: el `kind` de los mensajes de una cita ahora lista `APPOINTMENT_REVIEW_REQUEST` (faltaba)
    y `LOYALTY_REWARD_EARNED`.
- **Pruebas:** unitarias (`TestPlanLoyaltyReward`, `TestStaleLoyaltyReward`, `TestLoyaltyRewardNotice`,
  `TestRenderLoyaltyReward`, `TestTextLoyaltyReward`, `TestTemplates`, `TestRewardNotices`),
  integración (`TestLoyaltyNoticesOnPostgres`); `task check` ✅.
- **Riesgo:** con `WHATSAPP_PROVIDER=meta`, hasta que Meta apruebe `premio_fidelidad` el WhatsApp del
  aviso queda `FAILED` (el correo sale). P81 pendiente del usuario.
- **Sigue:** FID-6 (asistente) y FID-7 (métricas).

## 2026-12-19 · FID-6 — Fidelización en el asistente de WhatsApp

- **Estado:** ✅ en `feature/loyalty-plan`.
- **Hecho:**
  - Puerto opcional `Loyalty` del asistente (programa y tarjeta); adaptador `app.AssistantLoyalty`
    sobre `loyalty.ProgramOf` / `CardOf` (lecturas internas sin principal); conectado en el worker.
  - El contexto del negocio incluye la regla del programa (servicios que suman y que se dan
    gratis, premios que no vencen, programa pausado); las instrucciones explican cuándo consultar
    la tarjeta y ofrecer el premio.
  - Herramienta `consultar_tarjeta` y `usar_premio` en `proponer_cita` (solo con programa). La
    propuesta guarda el premio (migración 00077) y al tocar Agendar `BookForAssistant` reserva la
    cita gratis y aparta el premio en la misma transacción; si ya no hay premio, `REWARD_UNAVAILABLE`.
  - `scheduling.AssistantCustomer` y `assistant.Customer` llevan el id de la ficha del cliente.
- **Pruebas:** unitarias (`TestLoyaltyInTheChat`, `TestLoyaltyRewardChecks`), integración
  (`TestAssistantLoyaltyOnPostgres`, `TestAssistantBookingOnPostgres`); `task check` ✅.
- **Nota:** cambiar las instrucciones invalida una vez la caché de prompt del modelo.
- **Sigue:** FID-7 (métricas del dueño).

## 2026-12-19 · FID-7 — Cifras del programa para el dueño

- **Estado:** ✅ en `feature/loyalty-plan`. Con esto FID-0 a FID-7 están hechas en la rama.
- **Hecho:** `GET /api/v1/business/{businessId}/loyalty/metrics` (OWNER): premios ganados,
  disponibles, apartados y usados; sellos por citas; clientes con al menos un sello; clientes que
  volvieron después de su primer sello (2 o más sellos por citas, o un servicio gratis ya usado).
  Totales desde que existe el programa. OpenAPI: ruta y esquema `LoyaltyMetrics`. Prompt del
  frontend: punto 7 (cifras) y punto 8 (avisos y asistente).
- **Pruebas:** unitaria (`TestMetrics`), contrato (`TestContractLoyaltyCards`), seguridad
  (`tests/security`), integración (`TestLoyaltyMetricsOnPostgres`); `task check` ✅.
- **Hallazgo:** una cuenta cuyo celular ya es de la ficha de otra cuenta no recibe ficha propia al
  reservar en la app (regla existente), y esas citas no suman sellos. Anotado en `loyalty-plan.md`.
- **Sigue:** prueba local en DEV (rebuild; migraciones 00071–00077 arriba, abajo y arriba; recorrido
  de los endpoints) y pedir autorización para el PR único `feature/loyalty-plan` → `qa`. P81: textos
  aprobados por el usuario (2026-12-19); falta crear la plantilla `premio_fidelidad` en Meta.

## 2026-12-19 · FID-0 a FID-7 — Prueba local en DEV

- **Estado:** ✅ en `feature/loyalty-plan`.
- **Hecho:** rebuild de DEV; migraciones 00071–00077 arriba, abajo (hasta 00070) y arriba; recorrido
  de los endpoints con datos sintéticos: programa, sellos al completar, tarjetas del cliente y del
  negocio, correo del premio, reserva gratis y cifras. 37 comprobaciones, 0 fallos (detalle en
  `docs/testing/test-results.md`).
- **Nota:** el asistente (FID-6) se probará en QA (en DEV no hay modelo ni canal de WhatsApp).
- **Sigue:** PR único `feature/loyalty-plan` → `qa` (requiere autorización).
- **Plantilla Meta:** `premio_fidelidad` creada en la cuenta real de Booka a pedido del usuario
  (2026-12-19; UTILITY, `es`, texto P81), en revisión de Meta.

## 2026-12-19 · FID — PR #178 a `qa` y despliegue en QA

- **Estado:** ✅ con autorización del usuario. CI 8/8 en verde (el primer intento falló por
  falsos positivos de gitleaks; ver `test-results.md`). Merge commit a `qa`; `release-qa`
  (run 50520146443) ✅: imagen, despliegue y poda.
- **Verificado por SSH:** api y worker arriba con la imagen nueva, `/healthz` → `0a9316c`,
  migraciones hasta la 77, sin errores en el worker.
- **Sigue:** probar en QA el asistente con premio; WhatsApp del aviso cuando Meta apruebe la plantilla.

### 2026-12-19 · FID — Prueba en QA

- Prueba de los endpoints de fidelización contra QA: 40/40, 0 fallos (detalle en
  `test-results.md`), incluido que cancelar la cita gratis devuelve el premio.
- Plantilla `premio_fidelidad`: aprobada por Meta, reclasificada como MARKETING.
- **Sigue:** el usuario decide (a) aceptar la plantilla como MARKETING o reescribirla y (b) si el
  aviso diario de citas sin cerrar va a todos los negocios o solo a los que tienen programa; prueba
  del asistente con premio y del WhatsApp en un número real; luego PR `qa` → `main` y `release-prod`
  (con autorización).

### 2026-12-19 · FID — Plantilla de utilidad y aviso diario

- Decisiones del usuario: (1) cambiar la plantilla del premio para que Meta la acepte como
  utilidad; (2) el aviso diario de citas sin cerrar se queda para todos los negocios.
- Plantilla nueva `tarjeta_sellos_completa` (UTILITY, `es`, 4 parámetros: nombre, servicio,
  negocio, fecha) creada en la cuenta real con confirmación del usuario; Meta la aprobó como UTILITY.
  El código la usa en lugar de `premio_fidelidad` (`whatsapp/templates.go`, `TestTemplates`).
- **Sigue:** prueba del asistente con premio en un número
  real; PR a `qa`, luego `qa` → `main` y `release-prod` (con autorización).

### 2026-12-19 · LE — Lista de espera (backend, LE-0 a LE-7 local)

- **Estado:** ✅ Backend completo en `feature/waitlist`; falta PR a `qa` (autorizado) y prueba en QA.
- **Plan y decisiones:** `docs/plan/waitlist-plan.md` (D1–D9 aprobadas por el usuario), ADR-0044.
- **Hecho:**
  - LE-1/LE-4: módulo `waitlist` (dominio, aplicación, Postgres, HTTP), migración 00078; endpoints del
    cliente (`/api/v1/me/waitlist`) y del personal (`/api/v1/business/{businessId}/waitlist`).
  - LE-2: scheduling avisa de cancelaciones, cambios de hora y de profesional en la transacción; trabajo
    `waitlist.match` por negocio con turnos de 3 cada 30 min; BOOKED al reservar; vencimiento y retención
    de 30 días cada hora.
  - LE-3: aviso `WAITLIST_SLOT_AVAILABLE` (migración 00079): correo, WhatsApp (Meta `horario_disponible`,
    Evolution texto), sin WhatsApp de 21:00 a 7:00, tope del plan y preferencias; enlace a la página del
    negocio con `date`, `professionalId` y `serviceId`.
  - LE-5: asistente de WhatsApp con `proponer_lista_espera` y propuesta `WAITLIST` (migración 00080);
    al aceptar se busca o crea el cliente del número y se anota con origen `ASSISTANT`.
  - LE-6: cifras del dueño, OpenAPI, pruebas de contrato, de aislamiento y de integración; borrado de
    cuenta elimina ofertas y anotaciones propias.
  - Prompt del frontend: `docs/plan/waitlist-frontend-prompt.md`.
- **Pruebas:** `task check` ✅; integración de waitlist y del asistente ✅; suite de integración completa
  y smoke de DEV (41/41) — ver `test-results.md`.
- **Pendiente:** P82 (textos y plantilla `horario_disponible`, con confirmación del usuario antes de
  crearla en Meta), P83 (parámetros del enlace en el frontend).

### 2026-12-21 · PR — QA, primer barrido real y corrida diaria de detalle

- **Estado:** PR #185 unido a `qa` (`1907172`) y desplegado; llave de Google creada en el proyecto
  Booka (restringida a Places API (New) y a las IP de QA/PROD) y puesta por el usuario en QA.
- **Primer barrido real (Cali):** 5.104 lugares; se detuvo a los 330 detalles por la cuota diaria de
  Google (300 Place Details por día) y quedó FAILED.
- **Mejoras en `feature/prospecting-daily-details`:** el tope de Google cierra la corrida DONE con
  `QUOTA`; corrida diaria `DETAILS` desde las 07:00 (solo detalle, sin búsquedas) mientras haya
  pendientes y presupuesto; pendientes por turnos de categoría; migración 00082 (disparo
  `DETAILS`); prompt del frontend corregido (`SCHEDULED`, no `WEEKLY`).
- **Pruebas:** ver `docs/testing/test-results.md`.
- **Siguiente:** PR a `qa`; tras desplegar, ver la primera corrida diaria en QA.

### 2026-12-21 · PR-1 a PR-6 — Prospección de negocios (backend)

- **Estado:** ✅ backend completo en `feature/prospecting`; probado en DEV con Google simulado.
- **Hecho:** módulo `prospecting` (dominio, aplicación, cliente de Google Places API New, clave
  `fake` con lugares sintéticos, PostgreSQL, worker de River, 7 endpoints del Admin); migración
  00081 (`prospects`, `prospect_notes`, `prospect_sweeps`, `prospect_usage`); consulta
  `KnownBusinessContacts` en `businesses`; variables `PROSPECTING_*` en config, `.env.example` y los
  compose de DEV/QA/PROD; OpenAPI (tag Prospecting); depguard; prompt del frontend
  `docs/plan/prospecting-frontend-prompt.md`.
- **Pruebas:** unitarias, contrato, seguridad, integración con PostgreSQL y smoke DEV 25/25 (detalle
  en `docs/testing/test-results.md`). La integración encontró un error real (la celda saturada no se
  dividía) que se corrigió.
- **Problemas:** ninguno abierto.
- **Siguiente:** PR `feature/prospecting` → `qa`; el usuario crea la llave (mismo proyecto, P84) y la
  pone en el `.env` de QA; barrido real chico en QA; luego frontend y PROD con autorización.

### 2026-12-21 · PR-0 — Prospección de negocios (diseño)

- **Estado:** ✅ PR-0 en `feature/prospecting`.
- **Hecho:** plan `docs/plan/prospecting-plan.md` (D1–D10), ADR-0045, precios y políticas de Google
  Places (New) verificados en las páginas oficiales, decisiones y preguntas P84–P85.
- **Pruebas:** no aplica (solo documentación).
- **Siguiente:** PR-1.

## 2026-12-21 · PR — Prospección en PROD

- **Estado:** en PROD (`6d7734c`) sin llave, es decir apagada hasta que el usuario la ponga.
- **Hecho:** PR #187 `qa` → `main` unida con CI en verde; `release-prod` exitoso; migraciones 81 y 82.
  A pedido del usuario QA y DEV quedan sin llave (el cupo diario de Google es del proyecto completo).
- **Pruebas:** ver `docs/testing/test-results.md` (2026-12-21 · Prospección en PROD).
- **Próximo:** llave en el `.env` de PROD y verificación; frontend; rotar la llave.
