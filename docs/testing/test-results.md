## 2026-12-21 · PR — Prospección en PROD

- PR #187 (`qa` → `main`): CI completo en verde (race, integración, lint, trivy, gitleaks, govulncheck), 0 pendientes; unido.
- `release-prod` versión `6d7734c` (run 50877793346): promote ✅, deploy to PROD ✅.
- PROD: `/healthz` interno y público = `6d7734c`; migraciones 81 y 82 aplicadas; 0 líneas ERROR en `api`/`worker` tras arrancar.
- `.env` de PROD sin variables `PROSPECTING_*` → módulo no configurado (no hay barridos ni gasto).
- Llave en PROD (puesta por el usuario copiándola de QA): 1 línea, 39 caracteres; traía un `\r` final (fin de línea de Windows) que se quitó. `api` y `worker` recreados: la llave llega a ambos; `/healthz` = `6d7734c`; 0 ERROR. Text Search solo IDs desde PROD: HTTP 200, 20 lugares.
- Primer barrido en PROD (MANUAL, 15:36–15:38 Bogotá): DONE `QUOTA`; 787 búsquedas, 7.326 encontrados, 5.135 lugares nuevos, 0 detallados (el cupo diario de Place Details ya lo había gastado QA), costo 0. Siguen las corridas diarias `DETAILS` de las 07:00.
- QA y DEV: llave quitada (QA comentada en `.env`; DEV sin `fake`); `api` y `worker` recreados; `docker inspect` confirma 0 valores no vacíos de la llave en los cuatro contenedores; QA `/healthz` = `6d7734c`.

## 2026-12-21 · PR — Primer barrido real en QA y corrida diaria de detalle

| Comando | Resultado |
|---|---|
| Llave `PROSPECTING_GOOGLE_PLACES_KEY` en QA (verificada sin mostrarla) y Text Search solo IDs desde el servidor de QA | 1 línea, formato correcto; HTTP 200, 20 lugares |
| Despliegue de `1907172` (PR #185) en QA | `/healthz` = `1907172`; Goose en 81; variables `PROSPECTING_*` en API y worker |
| Primer barrido real (manual, Cali) con administrador sintético `@example.test` (rol retirado al terminar) | **FAILED `QUOTA`** en 3 min: 789 búsquedas, 7.308 resultados, **5.104 lugares nuevos**, 330 detallados (todos barberías), 4.774 pendientes, costo 0 USD. Causa: cuota de Google «GetPlaceRequest per day» = 300 en el proyecto |
| `go test ./internal/modules/prospecting/...` (nuevo `TestDailySlot`) | ok |
| `go test -tags integration -run TestProspecting ./internal/app/` (nuevo `TestProspectingDailyDetailsOnPostgres`: tope de Google → DONE `QUOTA`, categorías por turnos, corrida `DETAILS` desde las 07:00 sin búsquedas, una por día, sin presupuesto no corre) | ok |
| `task sqlc:check` | ok |
| `task check` | build, vet, lint 0 issues, test ok, vuln ok |
| `task migrate -- up / down / up` en DEV | 00082 aplicada, revertida y reaplicada |
| Smoke DEV con la clave `fake` (`prospecting_dev_smoke.py`) | 25/25, 0 fallos |

## 2026-12-21 · PR — Prospección de negocios (backend, prueba local)

| Comando | Resultado |
|---|---|
| `go test ./internal/modules/prospecting/...` (dominio: clase de web, puntaje, teléfonos y enlaces, nombre, cuadrícula —Cali 80 celdas—, tope, franja semanal; cliente de Google con httptest, errores sin filtrar la llave; `Fake`) | ok |
| `go test -tags integration -run TestProspectingOnPostgres ./internal/app/` — primera corrida **falló**: la celda con 60 resultados no se dividía (Google no trae `nextPageToken` en la página 3). Corregido; segunda corrida | ok (68 lugares; tope 0 / 0,20 / 10 USD → 0 / 10 / 58 detalles; lista 66 sin el de Booka ni el no encontrado; auditoría) |
| `go test -run TestContractProspecting ./internal/app/` (7 endpoints contra el OpenAPI; 403 sin rol, 401 sin sesión, 409 `SWEEP_RUNNING`, 400 de filtros, 404) | ok |
| `go test ./tests/security/` (rutas de prospección con sesión revocada, usuario suspendido y sesión vencida) | ok |
| `task sqlc:check` | ok |
| `task check` | build, vet, lint 0 issues (tras corregir gofmt y QF1001), test ok; `vuln` falló por DNS y pasó al reintentar |
| `task test:integration` | ok (73 paquetes, 0 fallos) |
| `task migrate -- up / down / up` en DEV | 00081 aplicada, revertida y reaplicada |
| Smoke DEV con `PROSPECTING_GOOGLE_PLACES_KEY=fake` (`prospecting_dev_smoke.py`, datos sintéticos `@example.test`) | **25/25, 0 fallos**: 403/401, resumen, barrido manual 202 → 409 el segundo → DONE en el worker (9 nuevos, 9 detallados), lista 8 ordenada sin el cerrado, filtros con enlaces wa.me, 400, ficha, cambio de estado y marca, nota 201; auditoría con las 4 acciones |

## 2026-12-19 · LE — Lista de espera en QA

- PR #182 unido a `qa` (merge `7becec0`); `release-qa` ✅ (imagen, Trivy, SBOM, despliegue).
  `/healthz` → `7becec0`; migración Goose en 80; worker sin errores.
- Smoke de la API en el host de QA (mismo script que DEV, datos sintéticos `@example.test`):
  **41/41, 0 fallos** — 409 `WAITLIST_SLOTS_AVAILABLE`, día lleno, duplicado, listas del cliente y del
  personal, cancelación → correo «Se liberó un horario» en Mailpit con enlace a
  `booka-app-qa.duckdns.org` (`date`/`professionalId`/`serviceId`), WhatsApp `SKIPPED
  CHANNEL_DISABLED`, una oferta, reserva → `BOOKED`, salir, personal con auditoría, cifras
  (3/0/1/1/1/0/2).
- PROD: PR #183 (`qa` → `main`, 19 checks ✅) unido; `release-prod` con `7becec0` ✅. `/healthz`
  público → `7becec0`; Goose en 80; `waitlist_entries` 0; API y worker sin errores.
- Plantilla Meta `horario_disponible` (UTILITY, `es`) creada el 2026-12-19, en revisión (P82).
- Pendiente: WhatsApp real del aviso (cuando Meta apruebe la plantilla) y el asistente con un
  número real.

## 2026-12-19 · LE — Lista de espera (backend, prueba local)

- `task check` ✅: build, vet, lint (0 issues), pruebas unitarias, `govulncheck` («No vulnerabilities
  found»). `task sqlc:check` ✅.
- Unitarias nuevas: dominio y aplicación de `waitlist`, avisos (`TestWaitlistNotice`,
  `TestAfterQuietHours`, `TestPlanWaitlistOffer`, `TestBookingPage`, correo, Evolution, plantilla
  `horario_disponible` en `TestTemplates`), asistente (`TestProposeWaitlistAndAccept`,
  `TestWaitlistProposalValidationAndRefusals`) ✅. Contrato `TestContractWaitlist` y
  `TestEveryRouteIsDocumented` ✅; `tests/security` (aislamiento por negocio e IDOR) ✅.
- Integración (`go test -tags integration ./...`): 70 paquetes ✅, incluido `internal/app` (409 s:
  `TestWaitlistOnPostgres`, `TestWaitlistLimitsOnPostgres`, `TestWaitlistWavesOnPostgres`,
  `TestAssistantWaitlistOnPostgres`, borrado de cuenta, avisos). `internal/platform/db` falló por el
  proveedor de Docker de testcontainers («rootless Docker is not supported on Windows», intermitente
  de esta máquina); al reintentarlo ✅.
- DEV: migraciones 00078, 00079 y 00080 arriba, abajo y arriba ✅. Smoke de la API
  (`waitlist_dev_smoke.py`, datos sintéticos `@example.test`): **41/41, 0 fallos** — anotarse (409
  con horas libres, 400, día lleno, duplicado), listas del cliente y del personal, cancelación del
  dueño → correo «Se liberó un horario» con enlace `date`/`professionalId`/`serviceId` y pie de la
  lista, WhatsApp `SKIPPED CHANNEL_DISABLED`, reserva → `BOOKED`, salir, anotar y quitar desde el
  personal con auditoría, cifras.
- No cubierto: WhatsApp real del aviso (falta crear la plantilla `horario_disponible`, P82) y el
  asistente contra un número real.

## 2026-12-19 · FID — Plantilla `tarjeta_sellos_completa`

- `go test ./internal/modules/notifications/...` ✅ (`TestTemplates` con 4 parámetros).
- `task check`: build, vet, lint (0 issues) y pruebas ✅; `govulncheck` falló por DNS
  (`vuln.go.dev: no such host`) y al reintentar `task vuln` → «No vulnerabilities found» ✅.

## 2026-12-19 · FID — Prueba en QA (versión `0a9316c`)

- Script de humo de DEV adaptado a QA (túnel SSH a la API y al Mailpit del servidor; datos
  sintéticos `@example.test`, teléfonos 555). Dos corridas: 37/37 y 40/40, **0 fallos**.
- Cubre: dueño y cliente registrados y verificados; negocio, profesional, horario y servicio;
  programa público `null` y luego con N=2; el cliente no puede editar el programa (404); dos citas
  pasadas a días anteriores por SQL, confirmadas y completadas → 2 sellos y 1 premio en
  `/me/loyalty` y en la ficha del cliente; correo «¡Ganaste un servicio gratis…» en Mailpit con el
  botón a `https://booka-app-qa.duckdns.org/{slug}`; reserva gratis (precio 0, `loyaltyReward`,
  precio de lista 2000000); segundo uso → 409 `LOYALTY_REWARD_UNAVAILABLE`; **el cliente cancela
  la cita gratis → premio disponible otra vez (1 disponible, 0 apartados) y se vuelve a usar (201)**;
  cifras: el cliente no las ve (404), el dueño sí.
- Avisos `LOYALTY_REWARD_EARNED` en QA: correo `SENT`; WhatsApp `SKIPPED` con `CHANNEL_DISABLED`
  (WhatsApp de notificaciones apagado en QA). Logs de api y worker: 0 errores en los 10 minutos de
  la prueba.
- **No cubierto:** entrega real del WhatsApp del premio y el asistente con premio (requieren un
  número real; prueba del usuario); el aviso diario de las 20:00 (aún no llegó la hora en QA).

## 2026-12-19 · PR #178 — gitleaks en CI

- CI del PR #178: el job `secrets (gitleaks)` falló con 3 hallazgos `generic-api-key`. Eran falsos
  positivos: llaves de idempotencia sintéticas («premio-agenda-000N») en
  `loyalty_rewards_integration_test.go`, del commit `a546d15`. Los demás jobs pasaron: race, integración,
  lint, trivy y govulncheck.
- Arreglo: las llaves quedan como `premio-a/b/c`, y el commit viejo se agrega a `.gitleaksignore`.
  `task secrets` → 309 commits, «no leaks found» ✅; `TestLoyaltyRewardsOnPostgres` ✅.

## 2026-12-19 · FID-0 a FID-7 — Prueba local en DEV (`feature/loyalty-plan`)

- `task up` reconstruyó api y worker; `api migrate up` aplicó 00071–00077; 7 × `down` dejó la base en
  00070 (`status`: 00071–00077 sin aplicar); `up` las volvió a aplicar. Worker reiniciado y arriba.
- Recorrido por la API contra `http://127.0.0.1:8080` con Mailpit (script Python de un solo uso, datos
  sintéticos `@example.test`): **37 comprobaciones, 0 fallos**.
  - Programa: público sin programa → 200 con `program: null`; el cliente no puede configurarlo (404);
    el dueño lo guarda con N=2 y el público lo muestra con el servicio «Corte».
  - Dos citas del cliente desde la app; en DEV se movieron 3 días atrás por SQL (`start_at`, `end_at`,
    `occupied_until`) para poder completarlas; confirmar y completar → 200 `COMPLETED`.
  - `GET /me/loyalty`: 0 sellos, 2 en total, 1 premio disponible. Tarjeta en la ficha del cliente:
    igual, con 2 movimientos +1 ligados a las citas.
  - Aviso FID-5: correo «¡Ganaste un servicio gratis en …!» en Mailpit con el texto aprobado (P81) y el
    enlace «Reservar tu servicio gratis» a `PUBLIC_APP_URL/slug`; filas `LOYALTY_REWARD_EARNED`
    EMAIL `SENT` y WHATSAPP `SKIPPED` (DEV sin proveedor de WhatsApp).
  - Reserva con `useLoyaltyReward` → 201, precio 0, `loyaltyReward: true`, `listPriceMinor` 2000000;
    un segundo uso → 409 `LOYALTY_REWARD_UNAVAILABLE`.
  - Cifras: el cliente no las ve (404); el dueño ve ganados 1, disponibles 0, apartados 1, usados 0,
    sellos por citas 2, clientes con sellos 1, clientes que volvieron 1.
- El asistente (FID-6) no se probó en DEV: necesita el modelo y un canal de WhatsApp; queda cubierto
  por `TestLoyaltyInTheChat` y `TestAssistantLoyaltyOnPostgres`, y se probará en QA.

## 2026-12-19 · FID-7 — Cifras del programa (`feature/loyalty-plan`)

- Unitaria ✅: `TestMetrics` (profesional y dueño de otro negocio sin acceso; ceros sin programa;
  premios, sellos por citas, clientes con sellos y clientes que volvieron).
- Contrato ✅: `TestContractLoyaltyCards` (profesional 403, ajeno 404, cifras del dueño contra
  `LoyaltyMetrics`). Seguridad ✅: `tests/security`.
- Integración ✅: `TestLoyaltyMetricsOnPostgres` (premio apartado y luego usado; la cita gratis no suma
  sello). Al escribirla, un segundo cliente con el mismo celular no sumó sellos: es la regla existente
  de fichas por celular (anotada en `loyalty-plan.md`); la prueba usa otro celular.
- Suite de integración completa tras FID-5, FID-6 y FID-7 ✅:
  `go test -tags=integration -count=1 -p 4 ./...` → 70 paquetes ok, código de salida 0.
- `task check` ✅ (lint 0 issues, sin vulnerabilidades); `task sqlc:check` ✅.

## 2026-12-19 · FID-6 — Fidelización en el asistente (`feature/loyalty-plan`)

- Unitarias ✅: `TestLoyaltyInTheChat` (sin puerto no hay sección ni herramienta; con programa: regla en
  el contexto, `consultar_tarjeta` con sellos y servicios gratis, propuesta «gratis con tu premio» y el
  botón reserva con `UseLoyaltyReward`; programa pausado), `TestLoyaltyRewardChecks` (servicio no
  elegible, cliente nuevo, sin premios disponibles → error de herramienta; premio gastado al tocar el
  botón → `REWARD_UNAVAILABLE` con su texto).
- Integración ✅: `TestAssistantLoyaltyOnPostgres` (programa y tarjeta leídos de Postgres; la reserva
  del asistente queda en precio 0 con `loyalty_reward` y aparta el premio; sin premio se rechaza sin
  escribir la cita), `TestAssistantBookingOnPostgres`.
- `task check` ✅ (lint 0 issues; govulncheck falló por DNS y pasó al reintentar); `task sqlc:check` ✅.

## 2026-12-19 · FID-5 — Aviso de premio (`feature/loyalty-plan`)

- Unitarias ✅: `TestPlanLoyaltyReward` (WhatsApp + correo con teléfono, solo correo sin él, nada si no
  es COMPLETED), `TestStaleLoyaltyReward`, `TestLoyaltyRewardNotice` (una vez por evento; Booka Gratis
  → WhatsApp `MONTHLY_LIMIT_REACHED` y correo enviado; correos apagados → `CUSTOMER_OPTED_OUT`),
  `TestRenderLoyaltyReward`, `TestTextLoyaltyReward`, `TestTemplates` (incluye `premio_fidelidad`),
  `TestRewardNotices` (solo la cita que llena la tarjeta; el error del oyente falla el cambio).
- Integración ✅: `TestLoyaltyNoticesOnPostgres` (la restricción de tipos admite el nuevo; 2 mensajes con
  su job; el WhatsApp se envía con el slug), junto con `TestLoyaltyRewardsOnPostgres` y
  `TestNotificationsOnPostgres`.
- `task check` ✅ (lint 0 issues tras marcar «completaste» como español para misspell; sin
  vulnerabilidades).

## 2026-12-19 · FID-4 — Vista del cliente y del negocio (`feature/loyalty-plan`)

- Unitarias ✅: `TestMyCards` (sin registros / sin programa / pausado oculto si la tarjeta está vacía y
  visible con sellos, orden por nombre, servicios gratis), `TestCustomerCardAndAdjustments` (otro
  negocio 404, cliente ajeno, profesional sin permiso para ajustar, validación, sin programa, quitar sin
  sellos, +1 completa el premio y no se deshace, historial con motivo normalizado, 3 auditorías),
  `TestPublicProgram`, `TestCardRemoveStamp`.
- Contrato ✅: `TestContractLoyaltyCards` contra `api/openapi.yaml` (las 4 rutas nuevas).
- Seguridad ✅: `tests/security`. El aislamiento por negocio falló al principio en el ajuste: con
  cuerpo `{}` respondía 400 antes de buscar al cliente. Se agregó un cuerpo válido a su tabla y ahora
  responde 404 igual que un id inexistente.
- Integración ✅: `TestLoyaltyCardsOnPostgres`; suite completa
  `go test -tags=integration -count=1 -p 4 ./...` (70 paquetes ok).
- `task check` ✅ (lint 0 issues, sin vulnerabilidades). La primera corrida dio «build failed» en 4
  paquetes ajenos al cambio; corridos solos pasaron y la segunda corrida completa pasó, así que parece
  un bloqueo de archivos de Windows al compilar en paralelo. `task sqlc:check` ✅.

## 2026-12-19 · FID-3 — Servicio gratis al reservar (`feature/loyalty-plan`)

- Unitarias ✅: `TestRewardLifecycle` (sin programa / servicio no elegible / sin premio, apartar,
  devolver al cancelar y con «No asistió», gastar al completar sin sello, programa pausado),
  `TestBookWithLoyaltyReward` (sin enlace, premio rechazado deshace la reserva, precio 0 con
  precio de lista, la llave de idempotencia distingue el premio), `TestServiceSnapshotFree`.
- Contrato ✅: reserva manual con `useLoyaltyReward` sin programa → 409 `LOYALTY_SERVICE_NOT_ELIGIBLE`.
- Integración ✅: `TestLoyaltyRewardsOnPostgres` (cliente y agenda piden el único premio a la vez:
  gana una, la otra 409 y se deshace; `-count=3` estable).
- Suite de integración completa ✅ (70 paquetes ok). `task check` ✅ (lint 0 issues; govulncheck
  falló por DNS y pasó al reintentar); `task sqlc:check` ✅.

## 2026-12-19 · FID-2 — Sellos y aviso diario (`feature/loyalty-plan`)

- Unitarias ✅: `TestCardAddStamp`/`Settle` (dominio), `TestStampsOfCompletedAppointments`,
  `TestLowerStampsSettlesCards` (loyalty), `TestSendStaffDigests` (hora 20 local, solo citas del
  día ya terminadas y abiertas, agrupadas por profesional, una vez por día, correo fallido sin
  registrar), `TestSender` (al profesional; sin cuenta a los dueños; HTML escapado; negocio borrado).
- Integración ✅: `TestLoyaltyStampsOnPostgres`, `TestStaffDigestOnPostgres`.
- Suite de integración completa `go test -tags=integration -count=1 -p 4 ./...` ✅ (70 paquetes ok;
  `internal/app` 368 s).
- `task check` ✅ (lint 0 issues, sin vulnerabilidades); `task sqlc:check` ✅.

## 2026-12-19 · FID-1 — Programa de fidelización (`feature/loyalty-plan`)

- `go test ./internal/modules/loyalty/...` ✅ (`TestValidateStamps`, `TestValidateServices`,
  `TestProgramEarnsAndRewards`, `TestPutProgram`, `TestPutProgramValidation`).
- `go test ./internal/app/ -run TestContractLoyaltyProgram` ✅ contra `api/openapi.yaml`.
- `go test ./tests/security/` ✅ (la suite de autenticación recorre las dos rutas nuevas; al
  principio falló porque su servidor no tenía el módulo: se agregó).
- `go test -tags integration -run TestLoyaltyProgramOnPostgres ./internal/app/` ✅ (la primera
  corrida falló por comparar nanosegundos de Go con microsegundos de PostgreSQL; se ajustó la prueba).
- `task check` ✅ (lint 0 issues); `govulncheck` falló por DNS y pasó al reintentar. `task sqlc:check` ✅.

## 2026-12-17 · BOT4 · Prueba en el celular (montaje local, bandeja por API)

| Paso | Resultado | Observaciones |
|---|---|---|
| Cliente escribe HUMANO | ✅ | Conversación `HUMAN`, `waiting: 1`; correo "Un cliente quiere hablar con una persona · Barbería Bot Local" en Mailpit en < 1 s, sin teléfono ni texto del cliente. |
| El dueño toma y escribe | ✅ | `takenBy` = el dueño; el mensaje llegó al celular desde el número del negocio (`SENT`, autor `STAFF` con nombre). El primer texto llegó con tildes dañadas por la codificación de la terminal de Windows al enviar la prueba (no del servidor: los textos del asistente estaban bien); reenviado desde un archivo UTF-8, llegó bien. |
| El cliente responde | ✅ | El mensaje queda en la bandeja; el asistente no contesta. |
| Devolver al asistente | ✅ | Al cliente le llegó "Te vuelve a atender el asistente…"; `status = BOT`, `takenBy = null`. |
| El asistente retoma | ✅ | "¿Qué horarios tienen mañana?" → horarios reales en 4 s. Detalle del modelo: dijo "cada 10 minutos" y listó horas cada 30 (se suma a los detalles de la evaluación). Sin errores en el log durante la prueba. |

# Resultados de pruebas

Solo resultados **reales** de comandos ejecutados. Formato: fecha · fase/tarea · comando ·
resultado · observaciones.

---

## 2026-11-18 · Fase 0 · T0.2

| Comando | Resultado | Observaciones |
|---|---|---|
| `docker run … gitleaks:v8.24.0 dir /repo` | ⚠️ **No ejecutado** | Docker Desktop no estaba en ejecución (`dockerDesktopLinuxEngine` no encontrado). Repetir con Docker activo o al primer push (workflow `security`). |
| `grep -rniE "(password\|secret\|token)\s*[:=]\s*['\"][^'\"]{8,}"` | ✅ Sin coincidencias | Revisión manual sustituta, no equivale a gitleaks. |

No existen pruebas de código: la Fase 0 no contiene código funcional.

## 2026-11-18 · Fase 0 · T0.4 — Verificación de toolchain

| Comando | Resultado |
|---|---|
| `go version` | ✅ go1.27.4 windows/amd64 |
| `govulncheck -version` | ✅ v1.10.0 |
| `goose --version` | ✅ v3.30.1 |
| `sqlc version` | ✅ v1.31.1 |
| `golangci-lint version` | ✅ 2.15.0 |
| `task --version` | ✅ 3.54.0 |
| gitleaks | ⚠️ Sigue sin ejecutarse (Docker Desktop apagado) |

## 2026-11-18 · Fase 1 · T1.1

| Comando | Resultado | Observaciones |
|---|---|---|
| `golangci-lint config verify` | ✅ exit 0 | |
| `task build` | ✅ | `bin/api.exe`, `bin/worker.exe` con versión inyectada (`999de2e-dirty`) |
| `go vet ./...` | ✅ | |
| `golangci-lint run` | ✅ 0 issues | |
| `go test -count=1 ./...` | ✅ ok `internal/platform/buildinfo` (2 pruebas) | `cmd/*` sin pruebas (solo arranque) |
| `govulncheck ./...` | ✅ No vulnerabilities found | |
| `bin/api.exe` | ✅ exit 0 | Log JSON con versión, commit y Go |
| depguard con import `net/http` en `internal/modules/probe/domain` | ✅ Detectado (`domain-purity`) | Archivo temporal eliminado |
| `go test -race` | ⚠️ No ejecutado | Sin gcc/cgo en Windows; se cubrirá en CI (T1.8) |

## 2026-11-18 · Fase 1 · Cambio de ruta del módulo + escaneo de secretos

| Comando | Resultado | Observaciones |
|---|---|---|
| `task check` (módulo `github.com/lhbotero1985/booking-platform-backend`) | ✅ 0 issues, pruebas ok, sin vulnerabilidades | |
| `gitleaks git` (historial, 4 commits) | ✅ no leaks found | Docker Desktop activo; resuelve el pendiente de T0.2 |
| `gitleaks dir` (directorio de trabajo) | ✅ no leaks found | |

## 2026-11-18 · Fase 1 · T1.2 — Plataforma HTTP base

| Comando | Resultado | Observaciones |
|---|---|---|
| `golangci-lint run` | ✅ 0 issues | 1ª ejecución: 7 hallazgos (noctx, errorlint) y luego 3 (bodyclose) en pruebas; corregidos |
| `go test -count=1 -cover ./...` | ✅ todos ok | Cobertura: app 100 %, buildinfo 100 %, config 98.4 %, httpx 92.9 %, logging 90.9 % |
| `go test` (1ª ejecución) | ❌ → ✅ | `IsSensitiveKey("X-Api-Key")` no se redactaba; se añadió `api-key` |
| `govulncheck ./...` | ✅ No vulnerabilities found | 1er intento falló por DNS (`lookup vuln.go.dev`); reintento ok |
| `APP_ENV=staging bin/api.exe` | ✅ exit 1 con error claro | Falla rápido con config inválida |
| Smoke: `GET /healthz` | ✅ 200 `application/json` `{"status":"ok",...}` | Binario real en 127.0.0.1:18080 |
| Smoke: `GET /nope` | ✅ 404 `application/problem+json` | Access log JSON con request_id, sin query string |
| `go test -race` | ⚠️ No ejecutado | Sin cgo en Windows; CI (T1.8) |
| Apagado ordenado (SIGTERM) | ⚠️ No verificado en Windows | Se verificará en contenedor Linux (T1.3) |

## 2026-11-19 · Fase 1 · T1.3 — Docker y Docker Compose (DEV)

| Comando | Resultado | Observaciones |
|---|---|---|
| `task up` (1er intento) | ❌ | DNS: `lookup gcr.io: no such host`; imágenes base descargadas con reintentos |
| `task up` (2º intento) | ❌ | Puerto 5432 ocupado por PostgreSQL nativo (pid 8052); DEV movido a 55432 |
| `task up` (3er intento) | ✅ exit 0 | postgres `healthy`, api `Started` |
| `GET http://127.0.0.1:8080/healthz` | ✅ 200 `{"status":"ok",...}` | Desde el host contra el contenedor |
| `docker inspect` api | ✅ `User=nonroot`, `ReadonlyRootfs=true`, `CapDrop=[ALL]`, `no-new-privileges` | |
| Tamaño de imagen | ✅ 12.4 MB | distroless/static-debian12 |
| PostGIS | ✅ PostgreSQL 17.5, PostGIS 3.5.2 | `create extension postgis` ok |
| `docker compose stop api` (SIGTERM) | ✅ "api shutting down" → "api stopped cleanly", ExitCode 0 | Verifica apagado ordenado en Linux |
| `trivy config /deploy` (HIGH,CRITICAL) | ✅ exit 0, sin hallazgos | Trivy 0.58.1 |
| `trivy image booking-platform-backend:dev` | ✅ Total: 0 (HIGH: 0, CRITICAL: 0) | 1er intento falló al bajar la DB (IPv6 inalcanzable a mirror.gcr.io); se usa `ghcr.io/aquasecurity/trivy-db` |
| `task check` | ✅ 0 issues, pruebas ok, sin vulnerabilidades | |
| `gitleaks dir` | ✅ no leaks found | Incluye `.env` local (ignorado por Git) |

## 2026-11-19 · Fase 1 · T1.4 — Base de datos, migraciones y readiness

| Comando | Resultado | Observaciones |
|---|---|---|
| `golangci-lint run` (incluye build tag `integration`) | ✅ 0 issues | 1ª ejecución: 3 × gosec G101 por URLs sintéticas en tests → exclusión acotada a `_test.go` |
| `go test -count=1 ./...` (unitarias) | ✅ todos ok | Nuevos: config de BD (incl. no filtrar credenciales), mapeo de errores PG, readyz (ok / 503 sin internals / timeout 2 s) |
| `govulncheck ./...` | ✅ No vulnerabilities found | 1er intento falló por DNS |
| `go test -tags=integration ./...` (1ª) | ❌ | `TestUpDownUp`: `cannot drop extension postgis because other objects depend on it` — la imagen postgis preinstala postgis_topology/tiger. Corregido: el Down no elimina postgis |
| `go test -tags=integration ./...` (2ª) | ✅ 7 paquetes ok | PostgreSQL/PostGIS real vía testcontainers |
| ↳ migrate `TestUpDownUp` | ✅ | pending → up → extensiones presentes → down total → pending → up |
| ↳ db `WithTx` commit / rollback por error / rollback por pánico | ✅ | |
| ↳ db exclusion constraint (btree_gist + tstzrange) | ✅ | Solape mismo profesional → 23P01; rangos contiguos y otro profesional → ok (mecanismo ADR-0004) |
| ↳ db unique con citext | ✅ | `Ana@Example.com` vs `ana@example.COM` → 23505 |
| ↳ db `statement_timeout` y `application_name` | ✅ | 15s / db-test |
| ↳ app `TestReadyzAgainstRealDatabase` | ✅ | 503 con migraciones pendientes → 200 tras `Up` → 503 con BD detenida |
| `docker build` | ✅ al 4º intento | DNS de Docker (`auth.docker.io`, `registry-1.docker.io`) |
| E2E compose: `GET /readyz` antes de migrar | ✅ 503 | log: `check=migrations error="migrate: pending migrations"` |
| E2E: `api migrate status` / `api migrate up` | ✅ | 00001 pending → applied |
| E2E: `GET /readyz` después de migrar | ✅ 200 `{"status":"ready"}` | |
| `APP_ENV=qa api migrate down` | ✅ rechazado | `migrate down is not allowed in qa`, exit 1 |
| Contraseña de BD en logs de la API | ✅ no aparece | |

## 2026-11-19 · Fase 1 · T1.5 — SQLC

| Comando | Resultado | Observaciones |
|---|---|---|
| `sqlc generate` (1ª) | ❌ | `field x-go-defaults not found`: sqlc no admite anclas YAML con claves propias → overrides globales |
| `sqlc generate` (2ª) | ✅ | Paquete `internal/platform/db/platformq` (sqlc v1.31.1, pgx/v5) |
| `task sqlc:check` (`sqlc vet` + `sqlc diff`) | ✅ exit 0 | |
| `sqlc diff` con consulta modificada a propósito | ✅ exit 1 | Detecta código generado desactualizado; consulta restaurada (sin diff) |
| `task check` | ✅ 0 issues, pruebas ok, sin vulnerabilidades | El código generado queda excluido del lint (cabecera "Code generated") |
| `go test -tags=integration ./...` | ✅ 7 paquetes ok | Nuevo `TestSQLCGeneratedQuery`: la consulta generada lista postgis, btree_gist y citext en PG real |

## 2026-11-19 · Fase 1 · T1.6 — River (jobs en segundo plano)

| Comando | Resultado | Observaciones |
|---|---|---|
| `sqlc diff` (1ª) | ❌ → ✅ | Detectó modelos River nuevos en `platformq` al entrar las tablas al esquema; solución `omit_unused_structs: true` |
| `golangci-lint run` (1ª) | ❌ → ✅ 0 issues | misspell: "cancelled" → "canceled" en comentarios/logs |
| `task check` | ✅ 0 issues, pruebas ok, sin vulnerabilidades | |
| `go test -tags=integration` jobs+migrate | ⚠️ intermitente | `failed to create Docker provider` (testcontainers + Docker Desktop en Windows con paquetes concurrentes). Mitigado con reintentos en `pgtest.Start` |
| `go test -tags=integration ./...` × 4 corridas | ✅ 4/4, 8 paquetes ok | Tras los reintentos |
| ↳ migrate `TestUpDownUp` con `00002_river.sql` | ✅ | Up/Down/Up de todo el esquema River |
| ↳ jobs `TestInsertTxCommittedJobIsProcessed` | ✅ | Job insertado con `InsertTx` + commit se procesa |
| ↳ jobs `TestInsertTxRolledBackJobIsNeverProcessed` | ✅ | Rollback → 0 filas en `river_job`, nunca procesado (outbox, ADR-0008) |
| ↳ jobs `TestUniqueByArgsSkipsDuplicates` | ✅ | 2º insert `UniqueSkippedAsDuplicate`, 1 fila |
| ↳ jobs `TestPingWorkerCompletes` | ✅ | Registro de workers de plataforma, cola `maintenance` |
| ↳ Stop graceful del cliente en cada prueba | ✅ | `client.Stop` sin error |
| `docker build` | ✅ 2º intento | DNS |
| E2E: worker con migración 00002 pendiente | ✅ | `pending migrations: run api migrate up…`, reinicios del contenedor |
| E2E: `api migrate up` | ✅ | `00002_river.sql` aplicada |
| E2E: worker tras migrar | ✅ `worker started`; `/readyz` 200 | |
| E2E: job `platform.ping` insertado por SQL | ✅ `completed`, attempt 1 | Log `ping job processed` |
| E2E: SIGTERM al worker | ✅ `worker shutting down` → `worker stopped cleanly`, exit 0 | |
| Contraseña de BD en logs (api + worker) | ✅ no aparece | |
| gitleaks | ✅ no leaks found | |

## 2026-11-19 · Fase 1 · T1.7 — Contrato OpenAPI 3.1

| Comando | Resultado | Observaciones |
|---|---|---|
| `TestSpecIsValidOpenAPI31` | ✅ | Spec 3.1.0 válido contra el esquema OpenAPI (libopenapi v0.43.1 / validator v0.16.3) |
| `TestSpecConventions` | ✅ | operationId único, tags, errores 4xx/5xx con `application/problem+json` |
| `TestContractOperations` (1ª) | ❌ → ✅ | `POST /healthz 405` no se puede declarar en la operación GET → 404/405 pasan a ser respuestas genéricas documentadas en `info.description` |
| `TestContractOperations` | ✅ | `GET /healthz` 200, `GET /readyz` 200 y 503 conformes (status, headers, content-type, body) |
| `TestContractGenericErrorsAreProblems` | ✅ | 404 y 405 (POST /healthz, DELETE /readyz) son `Problem` válidos con `application/problem+json` |
| `TestContractDetectsViolations` | ✅ | Verificación negativa: body inválido en /healthz y Problem inválido son rechazados |
| `task openapi:lint` | ✅ exit 0 | |
| `golangci-lint run` | ✅ 0 issues | |
| `govulncheck ./...` | ✅ No vulnerabilities found | 1er intento falló por DNS |
| `go test -tags=integration ./...` (sin DOCKER_HOST) | ⚠️ 1 fallo en 4 corridas | `failed to create Docker provider` (detección automática de testcontainers en Windows bajo concurrencia) |
| `task test:integration` (DOCKER_HOST explícito del contexto Docker) × 6 | ✅ 6/6, 9 paquetes ok | Causa raíz corregida |
| gitleaks | ✅ no leaks found | |

## 2026-11-19 · Fase 1 · T1.8 — GitHub Actions (validación local previa)

| Comando | Resultado | Observaciones |
|---|---|---|
| `actionlint` 1.7.7 (incluye shellcheck) sobre `.github/workflows/*` | ✅ exit 0 | |
| gitleaks v8.30.1 (digest fijado) sobre historial completo | ✅ no leaks found | Misma imagen que CI |
| Trivy 0.76.2 `config /deploy` | ✅ 0 misconfigurations | Misma imagen que CI |
| Trivy 0.76.2 `image` (build actual) | ✅ debian 0, `api` 0, `worker` 0 | HIGH/CRITICAL con fix |

## 2026-11-19 · Fase 1 · T1.8 — GitHub Actions (ejecución real)

PR #9 (`feature/t1.8-ci` → `qa`) y push a `qa` tras el merge (`bbf7626`).

| Workflow / job | PR #9 | `qa` (push) |
|---|---|---|
| ci / build + unit tests (race) | ✅ 3m31s | ✅ |
| ci / integration tests (PostgreSQL) | ✅ 3m03s | ✅ |
| ci / lint (golangci-lint, sqlc) | ✅ 3m52s | ✅ |
| security / secrets (gitleaks, historial completo) | ✅ | ✅ |
| security / dependencies (govulncheck) | ✅ | ✅ |
| security / container (trivy config + image) | ✅ | ✅ |

- Primera ejecución real de `-race` (unitarias e integración): sin carreras detectadas.
- Cobertura unitaria en CI: total 52.2 % (app 100 %, buildinfo 100 %, config 98.7 %, httpx 92.9 %,
  logging 90.9 %, db 38.3 % — el resto de db lo cubre integración).

## 2026-11-19 · Fase 1 · T1.9 — Seguridad básica y cierre

| Comando | Resultado | Observaciones |
|---|---|---|
| `task test:security` (1ª) | ❌ → ✅ | `TestOversizedHeadersRejected`: 64 KiB + 1 KiB devolvió 200 — net/http admite MaxHeaderBytes + 4096 de holgura; la prueba usa ahora +8 KiB y documenta el límite efectivo (~68 KiB) |
| `task test:security` | ✅ 7 pruebas | Cabeceras en 200/404/405/TRACE/413/503; sin fugas; CORS solo lista blanca exacta; body chunked; inyección vía X-Request-ID; 431; slowloris cortado en ~1 s |
| `golangci-lint run` (1ª) | ❌ → ✅ 0 issues | noctx: `net.Listen`/`net.Dial` → `ListenConfig`/`DialContext` |
| `task check` (unitarias + lint + build + vet) | ✅ | |
| `govulncheck ./...` | ✅ No vulnerabilities found | 1er intento falló por DNS |
| `task test:integration` | ⚠️ No verificable localmente | Docker Desktop detenido (`open //./pipe/dockerDesktopLinuxEngine`); se valida en el CI del PR |

## 2026-11-19 · Fase 1 · T1.9 — validación final

| Comando | Resultado |
|---|---|
| `task test:integration` (Docker Desktop reactivado) | ✅ 10 paquetes ok |
| gitleaks v8.30.1 (historial) | ✅ no leaks found |
| PR #10 — ci (test/race, integración, lint) + security (gitleaks, govulncheck, trivy) | ✅ 6/6; squash merge `1caba7d` |

## 2026-11-19 · Fase 2 · T2.1 — Esqueleto del módulo identity

| Comando | Resultado | Observaciones |
|---|---|---|
| `sqlc generate` / `sqlc diff` | ✅ | Paquete `identity/infrastructure/sqlcgen` (users, sessions, memberships, audit) |
| `go vet -tags=integration ./...` / `golangci-lint run` | ✅ 0 issues | |
| depguard con 4 violaciones intencionales | ✅ 4/4 detectadas | domain→net/http (`domain-purity`), domain→application (`identity-domain-inward`), application→pgx (`application-layer`), identity→otro módulo (`identity-module-boundary`); import válido interfaces→application no marcado. Archivos temporales eliminados |
| Integración identity (PostgreSQL real) | ✅ 7 pruebas | email citext único; CHECKs (status, E.164, hash PHC argon2id, nombre); token SHA-256 (32 bytes); sesión activa respeta expiración por inactividad y revocación; `TouchSession` no supera la expiración absoluta; cascada usuario→sesiones; un OWNER activo por negocio; membresía única; rol inválido; formato de acción de auditoría |
| `TestUpDownUp` con 00003 | ✅ | |
| `task test:integration` | ✅ 11 paquetes ok | |
| `govulncheck ./...` | ✅ No vulnerabilities found | 1er intento falló por DNS |

## 2026-11-19 · Fase 2 · T2.1 — CI

| Comando | Resultado |
|---|---|
| PR #11 — ci + security | ✅ 6/6; squash merge `a305183` |

## 2026-11-19 · Fase 2 · T2.2 — Dominio de identidad y Argon2id

| Comando | Resultado | Observaciones |
|---|---|---|
| `go test -cover ./internal/modules/identity/...` | ✅ domain 100 %, argon2 95.8 % | Meta del dominio ≥ 90 % cumplida |
| Pruebas del dominio | ✅ | Email (normalización, display names, dominios inválidos, longitudes), política de contraseña (runas, blocklist sin mayúsculas, carácter repetido), `Password` nunca se imprime (fmt `%v %+v %#v %s %q`, struct anidado, slog JSON, json.Marshal), invariantes de `User`, ciclo suspender/reactivar, estados y roles |
| Pruebas de Argon2id | ✅ | Formato PHC, sales únicas, verificación correcta/incorrecta, `needsRehash` al subir parámetros, 16 hashes malformados rechazados **sin ejecutar el KDF** (< 50 ms, incl. "memory bomb" de 4 GiB), parámetros fuera de rango, contraseña vacía, semáforo de concurrencia (máx. 2 observado), cancelación por contexto, `VerifyDummy` con tiempo comparable a `Verify` (ratio 0.5–2) |
| `go test -fuzz FuzzParseEmail -fuzztime 30s` | ✅ PASS | Emails aceptados siempre normalizados, acotados y estables al re-parsear |
| `go test -fuzz FuzzDecode -fuzztime 30s` | ✅ PASS | Ningún hash aceptado fuera de los límites de costo |
| Benchmark Argon2id, 64 MiB, p=2 (equipo de desarrollo, 16 CPU) | t=3: 71 ms · t=4: 88 ms · t=5: 108 ms · t=6: 129 ms | 67 MB/op. Default t=3; calibración final en el Droplet QA (Fase 3) vía `ARGON2_ITERATIONS` |
| `golangci-lint run` | ✅ 0 issues | 1ª: revive (comentarios en accesores), gosec G115 en prueba → corregidos |
| `govulncheck ./...` | ✅ No vulnerabilities found | 1er intento falló por DNS |

## 2026-11-19 · Fase 2 · T2.2 — CI

| Comando | Resultado |
|---|---|
| PR #12 — ci + security | ✅ 6/6; squash merge `ebc7f98` |

## 2026-11-19 · Fase 2 · T2.3 — Registro y verificación de email

| Comando | Resultado | Observaciones |
|---|---|---|
| Unitarias dominio | ✅ 100 % | `VerifyEmail` (idempotente, rechaza suspendidos), `Token` (forma, hash ≠ raw, prefijo de tipo, nunca impreso) |
| Unitarias aplicación (10 casos) | ✅ 76.4 % | Pendiente + job (sin envío inline); validación por campo; **sin enumeración** (mismo resultado, hash en ambos caminos, reenvío solo si pendiente); flujo completo; un solo uso; rotación invalida el token anterior; expiración 24 h; basura rechazada; suspendido no verifica; fallo SMTP reintentable; rollback |
| Handlers HTTP | ✅ 88.6 % | 202 idéntico para email nuevo/existente; 400 con `errors[]`; 415 para formularios; campo `isPlatformAdmin` rechazado (mass assignment); 500 sin internals; contraseña y token ausentes de logs |
| `httpx.DecodeJSON` exige `application/json` | ✅ | 6 Content-Type no JSON → 415 |
| Mailer SMTP | ✅ | Mensaje RFC 5322 UTF-8 QP; inyección de cabeceras (CRLF en asunto) rechazada |
| Config SMTP / PUBLIC_APP_URL | ✅ 98.9 % | QA/PROD exigen TLS y https; usuario sin contraseña rechazado |
| Contrato OpenAPI (peticiones y respuestas) | ✅ | register 202/400/415, resend 202, verify 200/400 |
| Integración PostgreSQL (`postgres` store) | ✅ 3 pruebas | Job encolado en la misma transacción; reenvío coalescido (1 job); args del job sin token; BD guarda solo el hash; verificación activa la cuenta; reuso y expiración rechazados; registro duplicado silencioso |
| E2E Docker Compose + Mailpit | ✅ | register 202 ×2 (idénticos) → 1 email en Mailpit (asunto en español, `bp_ev_`, 49 chars) → `PENDING_VERIFICATION` → verify 200 → `ACTIVE` + `email_verified_at`; reuso 400 `INVALID_TOKEN`; job `completed` en 1 intento; token y contraseña **0** veces en logs de api y worker |
| gitleaks: regla `bp_(s\|ev\|pr)_` | ✅ | Detecta un token falso de prueba (archivo temporal); repo sin fugas |
| `task test:integration` | ✅ 19 paquetes | |
| `golangci-lint` / govulncheck / `sqlc diff` | ✅ | govulncheck 1er intento falló por DNS |

## 2026-11-19 · Fase 2 · T2.3 — CI y ajuste QA

| Comando | Resultado |
|---|---|
| Config: `SMTP_TLS=none` aceptado en QA (Mailpit), rechazado en PROD | ✅ |
| PR #13 — ci + security | ✅ 6/6; squash merge `969d6eb` |

## 2026-11-19 · Fase 2 · T2.4 — Login, sesiones y autenticación

| Comando | Resultado | Observaciones |
|---|---|---|
| Unitarias dominio (`Session`, políticas) | ✅ 100 % | Móvil 30 d/90 d, web 12 h/7 d, admin 1 h/12 h; touch con throttling de 5 min; idle nunca supera el absoluto |
| Unitarias aplicación (10 casos de sesión) | ✅ 81.6 % | Login móvil/web/admin; email inexistente, contraseña incorrecta y cuenta suspendida → mismo error (+`VerifyDummy`); no verificada → `EMAIL_NOT_VERIFIED` solo con contraseña correcta; validación; rechazo de tokens vacíos/malformados/de otro tipo/desconocidos/expirados; sliding hasta el absoluto (1ª ejecución: error del propio test, 15×11 h < 7 días → corregido a 20); suspensión bloquea sesiones; logout solo la actual; logout-all todas |
| Handlers HTTP (8 pruebas) | ✅ 86.5 % | Token móvil en body; web solo en cookie `__Host-session` (HttpOnly, Secure, SameSite=Lax, Path=/, sin Domain); `/me` sin hash; 401 idénticos (salvo requestId); matriz 401 (6 casos, sin fallback a cookie con esquema no Bearer); CSRF (sin Origin, ajeno, look-alike → 403; permitido → 204 y cookie borrada); logout-all `{"revoked":2}`; tokens fuera de logs |
| Contrato OpenAPI | ✅ | login 200 (MOBILE/WEB)/401/403, `/me` 200/401, logout-all 200, logout 401 tras revocar |
| `TestLoginTimingDoesNotRevealAccounts` (Argon2id real) | ✅ ratio 0.99–1.02 aislado | 1ª corrida con la suite en paralelo falló por medir series secuenciales bajo carga → muestras intercaladas (n=15, medianas); 4/4 corridas de la suite completa en verde |
| Integración PostgreSQL (sesiones) | ✅ 5 pruebas | IP/UA guardados, token en claro no; throttling de `last_seen`; suspensión inmediata; logout-all; expiración por inactividad |
| E2E Docker Compose (17 pasos) | ✅ | 202 → 403 `EMAIL_NOT_VERIFIED` → verify 200 → 401 `INVALID_CREDENTIALS` → login MOBILE 200 (48 chars) → `/me` 200 → sin token 401 → login WEB (cookie endurecida, sin token en body) → `/me` cookie 200 → CSRF 403 ×2 → logout 204 → 401 → logout-all `{"revoked":1}` → 401; secretos en logs: 0; BD: 0 activas / 2 |
| `golangci-lint` | ✅ 0 issues | G101 falso positivo en `CodeInvalidCredentials` anotado |
| govulncheck / `sqlc diff` / gitleaks | ✅ | |

## 2026-11-19 · Fase 2 · T2.4 — CI

| Comando | Resultado |
|---|---|
| PR #14 — ci + security | ✅ 6/6; squash merge `7264966` |

## 2026-11-19 · Fase 2 · T2.5 — Recuperación y cambio de contraseña

| Comando | Resultado | Observaciones |
|---|---|---|
| Unitarias aplicación (6 casos nuevos) | ✅ 81.4 % | Forgot silencioso (solo cuentas activas reciben email); reset revoca todas las sesiones, invalida la clave vieja, un solo uso, aviso programado; política verificada **antes** de consumir el token; rotación, expiración 30 min, token de otro tipo rechazado; cuenta suspendida no restablece ni recibe email; cambio autenticado (clave actual incorrecta/vacía, débil, sin cambio) conserva la sesión actual y revoca las demás |
| Handlers HTTP | ✅ 85.5 % | forgot idéntico existente/inexistente; reset 400 débil → 200 + cookie borrada → sesión previa 401 → reuso `INVALID_TOKEN`; `/me/password` 401 sin auth, 400 `INVALID_CURRENT_PASSWORD`, 204; contraseñas y token fuera de logs |
| Contrato OpenAPI | ✅ | forgot 202/400, reset 400/200, `/me/password` 400/204 (`format: email` es anotación en JSON Schema 2020-12: el validador no la exige; el backend sí → 400) |
| Integración PostgreSQL | ✅ 7 pruebas | forgot coalescido (1 job), hash del token con expiración ≤ 30 min, hash de contraseña cambiado, sesión revocada, aviso encolado, reuso rechazado; cambio autenticado conserva la sesión actual |
| Hallazgo propio corregido | ✅ | Una directiva `//nolint` (falso positivo G101) quedó dentro del literal del cuerpo del email → movida fuera; nueva prueba que falla si una directiva aparece en el email |
| E2E Docker Compose + Mailpit (12 pasos) | ✅ | forgot 202 ×2 idénticos → 1 email "Restablece tu contraseña" (`bp_pr_`) → reset débil 400 → reset 200 → sesión previa 401 → clave vieja 401 / nueva 200 → reuso 400 → aviso "Tu contraseña fue cambiada" → cambio autenticado 204 y sesión actual 200; secretos en logs 0; 3 jobs `completed` |
| `task test:integration` | ✅ 18 paquetes | |
| `golangci-lint` / govulncheck / `sqlc diff` / gitleaks | ✅ | 4 falsos positivos G101 en plantillas de email anotados |

## 2026-11-19 · Fase 2 · T2.5 — CI

| Comando | Resultado |
|---|---|
| PR #17 — ci + security | ✅ 6/6 (unit+race 4m36s, integración 3m35s, lint 3m6s, Trivy, govulncheck, gitleaks); squash merge `af1a4ae` |

## 2026-11-19 · Fase 2 · T2.6 — RBAC y autorización por recurso

| Comando | Resultado | Observaciones |
|---|---|---|
| Unitarias `contract` (políticas puras) | ✅ 4 pruebas | Matriz 3 conjuntos × 3 roles × mismo/otro negocio + cliente sin membresía; falla cerrado (lista vacía, negocio nulo, rol desconocido); negocios independientes; admin sin rol implícito |
| Unitarias aplicación | ✅ 4 pruebas | Revocación pierde acceso en la siguiente llamada; anónimo → `ErrUnauthenticated`; fallo de BD se propaga (no se convierte en decisión de política); listado ordenado y acotado al usuario |
| `httpx.WriteAuthzProblem` | ✅ | 404/403 problem+json, errores envueltos, no mapea otros errores |
| Handlers HTTP | ✅ 2 pruebas | `/me/memberships` vacío/con rol/401; patrón E2E con rutas de prueba: 200 permitido, 403 `FORBIDDEN`, 404 otro negocio y UUID inválido **idénticos** al 404 de ruta inexistente, 404 tras revocar |
| Contrato OpenAPI | ✅ | `/me/memberships` 200 (vacío y con membresía) y 401 |
| Integración PostgreSQL | ✅ `TestAuthorizationOnPostgres` | 2 usuarios, 3 membresías; 200/403/404; `status='REVOKED'` excluida de inmediato; flag de admin leído de la fila del usuario al autenticar |
| `task test:integration` | ✅ | Todos los paquetes ok |
| `task check` | ✅ | lint 0 issues (2 comentarios revive corregidos); govulncheck: 1.er intento falló por DNS (`vuln.go.dev`), reintento sin vulnerabilidades |
| `task sqlc:check` / `openapi:lint` | ✅ | |
| E2E Docker Compose + Mailpit (6 pasos) | ✅ | 401 sin auth → verify 200 → `{"items":[]}` → membresía MANAGER insertada → listada → revocada → `{"items":[]}`; token en logs: 0 |

## 2026-11-19 · Fase 2 · T2.6 — CI

| Comando | Resultado |
|---|---|
| PR #18 — ci + security | ✅ 6/6 (unit+race 4m46s, integración 2m37s, lint 2m30s, Trivy 1m0s, govulncheck, gitleaks); squash merge `76fc4f9` |

## 2026-11-19 · Fase 2 · T2.7 — Rate limiting y fuerza bruta

| Comando | Resultado | Observaciones |
|---|---|---|
| Unitarias `ratelimit` | ✅ 6 pruebas | Ráfaga y recarga exactas con reloj fijo; tabla acotada (1000 claves → ≤ 100) y limpieza de inactivas; 200 goroutines → exactamente la ráfaga (50); backoff 1-2-4-8-8 s, expira, éxito reinicia, olvido tras `ForgetAfter`, valores por defecto. 1.ª corrida falló por error de coma flotante en la espera (999.999999 ms) → redondeo al ms hacia arriba y épsilon |
| `httpx` | ✅ 3 pruebas | `ClientKey` (IPv4, IPv4 mapeada, IPv6 /64, inválida); middleware 429 + `Retry-After` + problem+json; rotar direcciones dentro de un /64 comparte bucket; `Retry-After` mínimo 1 |
| Aplicación | ✅ 4 pruebas | Backoff idéntico para cuenta existente e inexistente; bloqueado **no** llama al hasher; otra IP no afectada; variantes de mayúsculas comparten clave; crece y expira; acierto reinicia; errores de validación no cuentan; cambio de contraseña con backoff por usuario |
| Handlers HTTP | ✅ 2 pruebas | Límite estricto compartido por 6 endpoints públicos + `/me/password` (`Retry-After: 15`); `/me` no afectado; recarga; 429 de backoff idéntico (cuerpo y `Retry-After`) para cuenta existente e inexistente |
| `internal/app` | ✅ | Límite general con `/healthz` y `/readyz` exentos; 429 conserva cabeceras de seguridad y `X-Request-ID` |
| Configuración | ✅ | Valores por defecto, sobrescrituras y 6 valores fuera de rango rechazados |
| Contrato OpenAPI | ✅ | 429 de backoff (cuenta inexistente) y de límite estricto (forgot, register) conformes |
| `tests/security` fuerza bruta (config por defecto) | ✅ | 200 intentos desde una IP en un minuto → 195 con 429 y solo **5** verificaciones de contraseña; otra IP no afectada; tras 10 min de pausa, ≤ 1 verificación |
| `task check` | ✅ | lint 0 issues, govulncheck sin vulnerabilidades |
| `task test:integration` | ✅ | Todos los paquetes ok |
| E2E Docker Compose | ✅ | 12 logins desde una IP → 10×401 + 2×429 (`Retry-After`, `RATE_LIMITED`); 25 `/healthz` → 200; tras recarga, misma cuenta 7 intentos → 5×401 + 2×429 (backoff); contraseñas en logs: 0 |

## 2026-11-19 · Fase 2 · T2.7 — CI

| Comando | Resultado |
|---|---|
| PR #19 — ci + security | ✅ 6/6 (unit+race 3m59s, integración 3m41s, lint 3m24s, Trivy 51s, govulncheck, gitleaks); squash merge `9129419` |

## 2026-11-19 · Fase 2 · T2.8 — Auditoría básica

| Comando | Resultado | Observaciones |
|---|---|---|
| Unitarias aplicación (`audit_test.go`) | ✅ 7 pruebas | Registro (éxito / `email_taken`), verificación (token inválido / éxito); login: éxito con sesión, `wrong_password`, `unknown_account` (sin actor, `email_fp` de 16 hex), `email_not_verified` (DENIED), `account_suspended`, `throttled`; cambio, olvido, restablecimiento, logout y logout-all con contadores; `authz.denied` (`insufficient_role`, `no_membership`, PLATFORM_ADMIN) y acceso permitido sin fila; **atomicidad** (fallo de auditoría → login falla y no se crea sesión; login fallido igual responde 401); **sin secretos** (contraseñas, tokens, emails, nombre, user agent) en todo un flujo |
| `reqctx` / HTTP | ✅ | Ida y vuelta del contexto; el `X-Request-ID` del cliente y la IP llegan a la fila de auditoría |
| Pruebas existentes | ✅ | Primera corrida: pánico en `newAuthzService` (sin reloj ni logger) → `NewService` con valores por defecto |
| Integración PostgreSQL | ✅ 2 pruebas | 4 filas reales (login FAILURE/SUCCESS, `authz.denied`, logout) con IP IPv6 `inet`, `occurred_at` = reloj de la aplicación, recurso `session`, JSON de metadatos; restricción CHECK temporal (`NOT VALID`) que rechaza la fila → el login hace rollback y no deja sesión |
| `task check` / `sqlc:check` / `test:integration` | ✅ | lint 0 issues, sin vulnerabilidades |
| E2E Docker Compose + Mailpit | ✅ | 1.er `task up` falló de forma transitoria (exit 17) y el reintento levantó todo. 6 filas: registered, email_verified, login FAILURE (`wrong_password`, `request_id` del cliente), login SUCCESS, password_changed, logout; filas con email, contraseña o token: 0 |

## 2026-11-19 · Fase 2 · T2.8 — CI

| Comando | Resultado |
|---|---|
| PR #20 — ci + security | ✅ 6/6 (unit+race 3m49s, integración 3m32s, lint 2m42s, Trivy 49s, govulncheck, gitleaks); squash merge `54f8513` |

## 2026-11-19 · Fase 2 · T2.9 — Suite de seguridad y cierre

| Comando | Resultado | Observaciones |
|---|---|---|
| `go test ./tests/security/` | ✅ 17 pruebas | 8 nuevas: matriz 5 rutas × 12 credenciales inválidas (401 + `WWW-Authenticate` + `no-store`), tokens nuevos y sin fijación, cookie endurecida, CSRF (4 Origin inválidos), asignación masiva (4 campos), anti-enumeración en 4 endpoints × 3 estados de cuenta, tokens ligados a su propósito, secretos fuera de logs y auditoría. 1.ª corrida: el caso "cookie inválida" en POST recibió 403 `CSRF_REJECTED` (correcto: CSRF se evalúa antes de autenticar) → el caso envía un Origin permitido |
| `go test -count=3 ./tests/security/` | ✅ | Sin inestabilidad (incluye la prueba de tiempos) |
| `worker_test.go` | ✅ 100 % | Registro único de workers, args solo con `user_id`, opciones (coalescido vs. no), delegación, timeout acotado, errores propagados para reintento |
| Cobertura (`go test -cover`) | ✅ | domain 100 %, worker 100 %, reqctx 100 %, ratelimit 98.8 %, argon2 95.8 %, httpx 93.7 %, http 85.2 %, application 84.6 %, contract 80 % |
| `task check` | ✅ | 1.ª corrida: gosec G124 en una cookie de petición simulada → atributos agregados; luego 0 issues, sin vulnerabilidades |
| `task test:integration` / `sqlc:check` | ✅ | |
| `task secrets` (gitleaks) | ✅ | 25 commits, sin fugas |

## 2026-11-19 · Fase 2 · T2.9 — CI

| Comando | Resultado |
|---|---|
| PR #21 — ci + security | ✅ 6/6 (unit+race 4m25s, integración 3m35s, lint 3m21s, Trivy 48s, govulncheck, gitleaks); squash merge `32f7128` |

## 2026-11-19 · Fase 2 · T2.10 — Política de contraseñas (mínimo 8)

| Comando | Resultado | Observaciones |
|---|---|---|
| Unitarias dominio | ✅ 100 % | 7 → corta, 7 runas (9 bytes) → corta, `12345678` / `Password1` / `aaaaaaaa` → comunes, `tijera78` y `ñandú123` (8 runas) → válidas |
| `go test ./...` (incl. contrato OpenAPI y `tests/security`) | ✅ | Spec con `minLength: 8` validada |
| `task check` | ✅ | lint 0 issues; govulncheck falló por DNS (`vuln.go.dev`) y el reintento: sin vulnerabilidades |
| `task test:integration` | ✅ | |

## 2026-11-22 · Fase 2 · T2.10 — CI

| Comando | Resultado |
|---|---|
| PR #22 — ci + security | ✅ 6/6 (unit+race 3m59s, integración 2m35s, lint 3m2s, Trivy 55s, govulncheck, gitleaks); squash merge `d982e06` |

## 2026-11-22 · Fase 3 · T3.1 — Servidor QA (`174.138.92.121`)

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `bash -n` + shellcheck v0.10.0 (`-S style`) | ✅ | 1 aviso informativo (SC1091 `/etc/os-release`) → directiva `source=/dev/null` |
| `ssh root@… 'bash -s' < bootstrap.sh` (paso 1) | ✅ exit 0 | Docker 29.10.0, Compose 5.8.0, swap 2 GB, ufw activo, fail2ban sin baneos |
| Segunda ejecución del paso 1 | ✅ exit 0 | Idempotente |
| `ssh deploy@…`: `id`, `sudo -n true`, `docker run hello-world` | ✅ | Grupo `docker`, sudo sin contraseña |
| Paso 2 `--lock-root` | ✅ | `sshd -T`: `permitrootlogin no`, `passwordauthentication no`, `kbdinteractiveauthentication no`, `allowusers deploy`, `maxauthtries 3` |
| `ssh root@…` tras el bloqueo | ✅ rechazado | `Permission denied (publickey)` |
| `ssh deploy@…` solo con contraseña | ✅ rechazado | `Permission denied (publickey)` |
| Puertos desde fuera (22, 80, 443, 5432, 8025) | ✅ | Solo 22 abierto; 80/443 permitidos en ufw pero sin servicio aún |
| Servicios escuchando (`ss -tln`) | ✅ | Solo `sshd` y el resolvedor local (127.0.0.53/54) |
| `unattended-upgrades`, swappiness, Docker, zona horaria | ✅ | Habilitado con reinicio 04:30; 10; `local` + `live-restore` + `no-new-privileges`; UTC |

## 2026-11-22 · Fase 3 · T3.1 — CI

| Comando | Resultado |
|---|---|
| PR #23 — ci + security | ✅ 6/6 (lint con shellcheck 3m13s); squash merge `c4952dd` |

## 2026-11-22 · Fase 3 · T3.2 — Stack QA

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| shellcheck (3 scripts) / `docker compose config --quiet` | ✅ | |
| `docker build` imagen `qa-c4952dd` | ✅ | 1.er intento falló por DNS (`production.cloudfront.docker.com`); reintento OK, 28.5 MB |
| Stack QA **en local** (Docker Desktop) | ✅ | Roles creados, 4 migraciones con `app_migrator`, `/readyz` 200, E2E 5 pasos verde |
| Stack QA **en el servidor** | ✅ | `app roles created`; migraciones al día; `/readyz` `{"status":"ready"}`; `/healthz` versión `qa-c4952dd` |
| E2E en el servidor (túnel SSH a 8080/8025) | ✅ | register 202 → email en Mailpit con enlace `https://booking-platform-col.duckdns.org/verify-email` → verify 200 → login MOBILE (token 48 caracteres) → `/me` 200 |
| Privilegios `app_runtime` (local y servidor) | ✅ | SELECT OK; CREATE TABLE → `permission denied for schema public`; DROP/ALTER → `must be owner`; TRUNCATE → `permission denied`; CREATE ROLE denegado; sin acceso a la base `postgres` |
| Privilegios `app_migrator` | ✅ | No superusuario, no crea roles; dueño de las tablas |
| Memoria en el servidor (1 GB) | ✅ | api 135 MiB, worker 68 MiB, postgres 89 MiB, mailpit 10 MiB; host 650 MB usados, swap 28 MB |
| Puertos desde fuera (22, 80, 443, 5432, 8080, 8025) | ✅ | Solo 22 abierto; 8080/8025 escuchan solo en `127.0.0.1` |

## 2026-11-22 · Fase 3 · T3.2 — CI

| Comando | Resultado |
|---|---|
| PR #24 — ci + security | ✅ 6/6; squash merge `9bacd39` |

## 2026-11-22 · Fase 3 · T3.3 — Caddy, HTTPS e IP real

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestRealIP` (12 casos) + `TestRealIPDisabledWithoutTrustedProxies` | ✅ | Cliente directo con cabecera falsa → IP TCP; proxy de confianza → IP del cliente (cadena, varias líneas, IPv6, IPv4 mapeada); entrada malformada o solo saltos de confianza → IP del proxy; misma subred pero otra IP → no confiable; la petición original no se muta |
| `TestTrustedProxiesConfig` | ✅ | Vacío por defecto; IPs → /32 y /128; `0.0.0.0/0`, `::/0`, basura y `/33` rechazados |
| `tests/security` `TestClientCannotSpoofItsIP` | ✅ | Cliente directo rotando `X-Forwarded-For` sigue en un bucket (429); detrás del proxy, buckets por cliente real; prefijos falsos en la cadena no evitan el límite |
| `caddy validate` / `caddy fmt` | ✅ | |
| Certificado | ✅ | `CN=booking-platform-col.duckdns.org`, emisor Let's Encrypt YE2, vence 2027-02-20; TLS 1.3 |
| HTTP → HTTPS | ✅ | 308 a `https://…` |
| Cabeceras | ✅ | HSTS `max-age=31536000`, `nosniff`, `no-referrer`, `no-store`, `X-Request-ID`, `alt-svc h3`; sin `Server` |
| TLS ≤ 1.1 / cuerpo 3 MB | ✅ | Conexión rechazada / 413 |
| IP real (login fallido con `X-Forwarded-For: 6.6.6.6`) | ✅ | Log de la API `remote_addr 181.54.0.95:0` y `audit_log.ip 181.54.0.95` = IP pública del cliente (la misma vista por SSH) |
| E2E por HTTPS público (Mailpit por túnel SSH) | ✅ | register 202 → email → verify 200 → login → `/me` 200 |
| Puertos desde fuera | ✅ | 22, 80, 443 abiertos; 5432, 8080, 8025 cerrados |
| Memoria con Caddy | ✅ | caddy 12 MiB; host 660 MB usados, swap 37 MB |
| `task check` / `task shellcheck` | ✅ | 0 issues, sin vulnerabilidades |
| Incidencias | ⚠️ resuelto | Health check activo → 503 en el arranque (cambiado a reintentos); DNS local intermitente (`--resolve`) |

## 2026-11-23 · Fase 3 · T3.3 — CI

| Comando | Resultado |
|---|---|
| PR #25 — ci + security | ✅ 6/6; squash merge `e5aab0f` |

## 2026-11-23 · Fase 3 · T3.4 + T3.5 — Despliegue desde GitHub

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `task check` / `task shellcheck` (incluye `deploy.sh`) / `task secrets` | ✅ | 0 issues, sin vulnerabilidades (govulncheck reintentado por DNS local), sin fugas |
| `actionlint 1.7.7` | ✅ `release-qa.yml` | Aviso previo SC2046 en `ci.yml` (división de palabras intencional en la lista de scripts) |
| `trivy config` `deploy/` | ✅ | 0 misconfiguraciones |
| `docker build` + extracción de `/deploy/qa/` | ✅ | Imagen 28,5 MB; compose, Caddyfile e initdb (0755) extraídos |
| Despliegue en QA con registro local temporal (`127.0.0.1:5000`, copia del script con `REPO` de prueba) | ✅ | pull → backup 37 KB → migraciones (0 pendientes) → recrea api/worker → smoke → `ok` en `deployments.log`, `API_IMAGE` actualizado; 1.ª ejecución falló por `ghcr.io` fijo en el login (corregido) |
| Rollback (versión esperada incorrecta) | ✅ | Smoke falla a los 60 s → restaura stack e imagen `qa-2d3f46c` → smoke OK → `rolled-back`, exit 1; `/healthz` = `qa-2d3f46c` |
| Validación de entrada | ✅ | Rechazados (exit 1): otro registro, tag sin digest, `;id`, `&& id`, versión `../etc`, `bash -i`, sin token |
| Llave de CI restringida | ✅ | Comando arbitrario → ejecuta solo `booking-deploy` (usage, exit 1); reenvío de puertos → `administratively prohibited`; token falso → `registry login failed` |
| Limpieza del servidor | ✅ | Registro de prueba, imágenes de prueba y `qa-c4952dd` borrados; script de prueba eliminado |
| Workflow `release-qa` en GitHub | ⏳ | Se ejecuta al fusionar en `qa` |

## 2026-11-23 · Fase 3 · T3.4/T3.5 — CI y primer release

| Comando | Resultado | Observaciones |
|---|---|---|
| PR #26 — ci + security | ✅ 6/6 | Squash merge `40300ea` |
| `release-qa` run 45261417122 | ❌ | build ✅, Trivy ✅, SBOM ✅; push GHCR `denied`; deploy y prune omitidos; QA intacto (`qa-2d3f46c`). El build generó índice + atestación (almacén containerd) → fix `--provenance=false --sbom=false` |

## 2026-11-23 · Fase 3 · T3.6 — Backups

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `task shellcheck` (incluye `backup.sh`) | ✅ | Sin hallazgos |
| `systemd-analyze verify` service + timer | ✅ | Sin avisos |
| `systemctl start booking-backup.service` | ✅ | `Result=success`; `daily-20261123T203457Z.dump` (37 KB) + `.sha256`; `last-backup` ok; timer próximo 2026-11-24 03:16 UTC |
| `booking-backup verify` | ✅ | Restaurado en `booking_verify`: 12 tablas, `goose_version 4`, mismos conteos; base temporal eliminada |
| Archivo truncado (20 KB, sin checksum) | ✅ rechazado | `pg_restore: could not read from input file` → exit 1 |
| Archivo alterado (1 byte) | ✅ rechazado | `checksum mismatch` → exit 1 |
| **Restauración en sitio** (`restore … --yes`) | ✅ | Usuarios 2 → registro marcador (3) → restore → 2 y marcador ausente; dump de seguridad `prerestore-*`; api/worker detenidos ≈5 s; `/readyz` OK por Caddy |
| Permisos tras restaurar | ✅ | Base y tablas de `app_migrator`; `app_runtime` INSERT ✅, CREATE en `public` ❌ (correcto), CONNECT ✅; ACL de la base sin PUBLIC; registro vía API 202 (escritura con `app_runtime`) |
| Copia semanal + verify del domingo | ⏳ | Misma ruta de código que `verify` (probado); primera ejecución automática el domingo 2026-11-29 |

## 2026-11-23 · Fase 3 · Despliegue automático a QA (correcciones y verificación)

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| PR #27 / #29 / #28 — ci + security | ✅ 6/6 cada uno | Squash merges `ab5b22a`, `5070757`, `9b169a9` |
| `release-qa` 45266135708 (`ab5b22a`) | ❌ | Push y pull OK; extracción de `/deploy/qa` → `permission denied` (directorios 0644); servidor sin cambios |
| `docker export` de la imagen corregida | ✅ | Directorios 0755, archivos 0644, `10-app-roles.sh` 0755 |
| `release-qa` 45268736830 (`5070757`) | ✅ | image ✅ (extracción no-root ✅), deploy ✅ (pull, backup, migraciones, smoke, HTTPS público), prune ✅ (1 versión sin tag borrada) |
| `release-qa` 45269111095 (`9b169a9`) | ✅ | Segundo despliegue; `deployments.log` `ok` × 2; `predeploy-*` por despliegue; servidor conserva solo imagen actual y anterior |
| `/healthz` público | ✅ | `{"status":"ok","version":"9b169a9"}` |

## 2026-11-23 · Fase 3 · T3.7 — Validación E2E en QA

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `scripts/e2e-qa.sh` (1.ª corrida) | ❌ 25 fallos | Todos 429 del límite de autenticación (10/min por IP) contra el propio script; el API se comportó correctamente → el script ahora respeta `Retry-After` |
| `scripts/e2e-qa.sh` contra https://booking-platform-col.duckdns.org (contenedor Alpine, IP pública del cliente, Mailpit por túnel SSH) | ✅ **52/52** | 1 min 51 s; versión `9b169a9`. Plataforma, registro + verificación, anti-enumeración (registro y forgot 202, login 401 igual), login antes de verificar 403, tokens de un solo uso, `/me` sin hash, token falso 401, cambio de contraseña (sesión actual sí, otras revocadas), reset (todas revocadas), logout/logout-all, 429 con `Retry-After` y `RATE_LIMITED` |
| `audit_log` de la corrida | ✅ | 15 combinaciones acción/resultado (SUCCESS/FAILURE/DENIED), todas con IP `181.54.0.95` = IP pública del cliente (ipify); 0 filas con contraseñas o tokens en `metadata` |
| `BenchmarkHashCalibration` en el Droplet (1 vCPU DO-Premium-Intel) | ✅ | 64 MiB p=2: t=2 222–262 ms, t=3 330–347 ms, t=4 437 ms, t=5 541 ms, t=6 735 ms; 64 MiB por hash |
| Recursos tras el E2E | ✅ | 599 MB usados, swap 62 MB; api 132/256 MiB; disco 18 % |
| `task check` / `task shellcheck` | ✅ | Ver commit de T3.7 |

## 2026-11-23 · Fase 3 · T3.7 — Tras el despliegue

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| PR #30 — ci + security | ✅ 6/6 | Squash `d0f48b1` |
| `release-qa` (`d0f48b1`) | ✅ | image, deploy, prune; contenedor api con `ARGON2_ITERATIONS=2` |
| Rehash automático | ✅ | Usuario E2E: `m=65536,t=3,p=2` → `t=2` tras el primer login; los otros 4 usuarios siguen en t=3 hasta su próximo login |
| Latencia de login (localhost del servidor, 6 muestras) | ✅ | 1.º 737 ms (verifica t=3 + rehash t=2), luego 206–405 ms |
| `scripts/e2e-qa.sh` en `d0f48b1` | ✅ 52/52 | 1 min 27 s (antes 1 min 51 s) |

## 2026-11-23 · Fase 3 · T3.8 — Cierre

| Comando | Resultado | Observaciones |
|---|---|---|
| `actionlint` `release-tag.yml` | ✅ | |
| `release-tag.yml` en GitHub | ⏳ | Se ejecuta al crear el tag `v0.3.0` |

## 2026-11-23 · Fase 3 · T3.8 — Despliegue final

| Comando | Resultado | Observaciones |
|---|---|---|
| PR #31 — ci + security | ✅ 6/6 | Squash `f861fb1`; `release-qa` ✅ |
| `scripts/e2e-qa.sh` en `f861fb1` | ✅ 52/52 | Imagen final de la Fase 3 |

## 2026-11-23 · Fase 4 · T4.1 — Geografía

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/geography/...` | ✅ | domain **100 %**, application **91 %** (lecturas solo activas y ocultamiento en cascada, 6 escrituras × no admin → 403 sin cambios, creación/edición con auditoría y campos cambiados, validación por campo, duplicados → conflicto, PATCH sin cambios = no-op) |
| `TestSetPlatformAdmin` / `platform/audit` | ✅ | Cuenta no verificada rechazada, idempotente, auditoría `source=cli` sin actor; constructor de auditoría con IP y request ID |
| `TestContractGeographyEndpoints` | ✅ | 9 operaciones nuevas validadas contra OpenAPI: 200/201/400/401/403/404/409 |
| Integración PostgreSQL (`-tags=integration`) | ✅ | Datos iniciales (CO, CO-VAC/CO-ANT, 4 ciudades en America/Bogota); nombres únicos sin distinguir mayúsculas y códigos ISO → conflicto; auditoría con campos cambiados; **rollback si la auditoría falla**; CHECK del esquema rechazan 6 casos inválidos; `SetPlatformAdmin` en BD |
| `tests/security` | ✅ | 6 rutas admin en la matriz de 12 credenciales inválidas (401); no admin → 403 + `authz.denied` × 6; revocación de `PLATFORM_ADMIN` inmediata con la misma sesión; asignación masiva (id, createdAt, code, countryCode, divisionId) → 400; rutas malformadas/inyección → 404 genérico; país público sin campos internos |
| `task check` / `task sqlc:check` / `task shellcheck` | ✅ | 0 issues, sin vulnerabilidades |
| Suite completa `go test -tags=integration ./...` | ✅ | Todos los paquetes |
| PR #32 — ci + security | ✅ 6/6 | Squash `0449274`; `release-qa` ✅ (migración 5 aplicada en QA, 4 ciudades) |
| `api admin grant-platform-admin admin@booking-qa.test` en QA | ✅ | Cuenta sintética (Mailpit) verificada; `is_platform_admin=t`; auditoría `admin.platform_admin_granted` `source=cli` |
| Escrituras admin en QA | ✅ | Ciudad duplicada → 409; zona inválida → 400; desactivar Yumbo → desaparece de la lista pública; reactivar → vuelve; 2 entradas `geography.city_updated` con IP real |
| `scripts/e2e-qa.sh` en `0449274` | ✅ **62/62** | 1.ª corrida 61/62: la comparación por regex del script no escapaba `+57` (error del script, no del API) → corregido |

## 2026-11-24 · Fase 4 · T4.2 — Dominio y persistencia de negocios

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/businesses/...` | ✅ | domain **93,9 %** (nombres, descripción, dirección, slug y derivación con tildes/ñ/reservados/longitud, teléfonos CO móvil y fijo y E.164 internacional, coordenadas, zona horaria, moneda, rangos de política, recordatorios, invariantes del agregado, suspender/activar idempotente); application **100 %** (`AllocateSlug`: libre, `-3` tras colisiones, agotado, error del store) |
| Geografía: `TestDeactivationBlockedByActiveBusinesses`, `TestPlaceOfCity` | ✅ | País/división/ciudad con negocios activos → `ErrInUse`; renombrar sí; `PlaceOfCity` con padres inactivos → `Active=false` |
| Integración businesses (PostgreSQL) | ✅ | Ida y vuelta completa (coordenadas, `location` PostGIS derivada `POINT(-76.532 3.4516)`), actualización/traslado de ciudad; slug duplicado → `ErrSlugTaken`; slug en mayúsculas rechazado; `AllocateSlug` → `-2`; ciudad de otra división → FK; CHECK de teléfono, intervalo, coordenadas a medias, estado y `--`; membresía de negocio inexistente → FK; borrar negocio con miembros → RESTRICT; auditoría de negocio inexistente aceptada |
| `TestGeographyCannotDeactivateAreasInUse` (composition root, PostgreSQL) | ✅ | Ciudad/división/país con negocio activo → `IN_USE`; tras suspender el negocio se desactiva la ciudad |
| Contrato | ✅ | `PATCH` ciudad y país en uso → 409 `IN_USE` conforme a OpenAPI |
| Hallazgos corregidos | ⚠️→✅ | Slug de respaldo reservado; CHECK de coordenadas con NULL; prueba que cruzaba módulos (depguard) |
| `task check` / `sqlc:check` / `shellcheck` / `secrets` / integración completa (`-p 2`) | ✅ | govulncheck reintentado por DNS local; imagen 36,6 MB (antes 28,5 MB: metadatos de teléfonos) |

## 2026-11-24 · Fase 4 · T4.2 — CI y despliegue

| Comando | Resultado | Observaciones |
|---|---|---|
| PR #33 — ci + security | ✅ 6/6 | Squash `b85b596`; `release-qa` ✅; migración 6 en QA; `app_runtime` con INSERT en `businesses` |

## 2026-11-24 · Fase 4 · T4.3 — Alta de negocios

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestWithTxJoinsTheContextTransaction` (PostgreSQL) | ✅ | La transacción anidada con el contexto se une a la externa: error interno → ambas filas revertidas; éxito → ambas confirmadas |
| `TestAddMember` (identity) | ✅ | Admin agrega OWNER (auditoría `membership.granted`), OWNER agrega MANAGER; ya miembro, no verificado, inexistente, email malformado → errores del contract; MANAGER → 403; ajeno → 404; segundo OWNER → `ErrOwnerExists`; rol desconocido rechazado |
| `go test ./internal/modules/businesses/...` | ✅ | application **87,5 %**: alta (`PENDING_REVIEW`, slug, E.164, zona/moneda de la ciudad, valores por defecto, OWNER, auditoría), segundo con `-2`, **atomicidad** (fallo del OWNER → ni negocio ni auditoría), validación por campo, ciudad desconocida/inactiva, solo admin en 5 casos, activar/suspender idempotentes, ubicación inactiva → `ErrLocationInactive`, paginación y filtros |
| `TestBusinessOnboardingOnPostgres` (composition root) | ✅ | Negocio + membresía OWNER + 2 entradas de auditoría en BD; OWNER no verificado → **ninguna fila** del negocio ni de su auditoría; el autorizador de identity ve el rol; activar/suspender; ciudad inactiva → `LOCATION_INACTIVE`; listado filtrado |
| `TestContractBusinessEndpoints` | ✅ | 5 operaciones contra OpenAPI: 201/200/400/401/403/404/409, coordenadas `null`, `nextCursor` |
| `tests/security` | ✅ | 5 rutas en la matriz de credenciales inválidas; no admin → 403 + `authz.denied` ×5 sin cambios; 9 campos controlados por el servidor (status, slug, id, timeZone, currency, countryCode, divisionId, bookingPolicy, createdAt) → 400; OWNER no verificado → 400 `ACCOUNT_NOT_ELIGIBLE` sin crear negocio |
| `task check` / `sqlc:check` / `shellcheck` / `secrets` / unitarias + integración completas | ✅ | govulncheck reintentado por DNS local |
| Despliegue y E2E en QA | ⏳ | Tras el merge |

## 2026-11-24 · Fase 4 · T4.3 — CI, despliegue y E2E

| Comando | Resultado | Observaciones |
|---|---|---|
| PR #34 — ci + security | ✅ 6/6 | Squash `c2c3d77`; `release-qa` ✅ |
| `scripts/e2e-qa.sh` con `ADMIN_EMAIL`/`ADMIN_PASSWORD` en QA | ✅ **70/70** | Alta real por el admin: `PENDING_REVIEW`, COP, `America/Bogota`, `+573001234567`; el dueño ve su membresía OWNER; activar → `ACTIVE`; suspender → `SUSPENDED`; dueño no verificado → 400 |

## 2026-11-24 · Fase 4 · T4.3b — Alta autoservicio con demo de 7 días

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/subscriptions/...` | ✅ | domain **100 %** (demo de 7 días, `Entitled` al segundo exacto del fin, extender/reabrir, límites 1–90 días, cortesía idempotente, no extensible si ACTIVE); application **88,6 %** (inicio, vencimiento solo de las vencidas, extensión, auditoría con y sin actor, solo admin); worker **90,9 %** |
| `go test ./internal/modules/businesses/...` | ✅ | Autoservicio `ACTIVE` con demo y OWNER = quien llama (auditoría `via=self_service`); segunda → `ErrAlreadyOwner` sin persistir; ciudad inactiva; anónimo; **fallo de la demo → ni negocio ni auditoría** (autoservicio y admin); el alta admin también inicia demo |
| `TestSelfServiceOnboardingOnPostgres` | ✅ | **Dos solicitudes simultáneas del mismo usuario → exactamente 1 negocio** (la otra `ALREADY_OWNER`, sin filas huérfanas); suscripción `TRIALING` a 7 días; 3 entradas de auditoría; SQL real del job vence la demo (`EXPIRED`, auditoría `source=job` sin actor); negocio con OWNER no se puede borrar |
| `TestContractSelfServiceAndSubscriptions` | ✅ | 4 operaciones nuevas contra OpenAPI: 201/400/401/403/404/409 (`ALREADY_OWNER`, `NOT_EXTENDABLE`) |
| `tests/security` | ✅ | Autoservicio y 3 rutas admin de suscripción en la matriz de credenciales inválidas; no admin → 403; 6 campos controlados por el servidor (`ownerEmail`, status, slug, subscription, trialEndsAt, currency) → 400; quien llama queda OWNER de ese negocio; segunda → 409 |
| `task check` / `sqlc:check` / `shellcheck` / `secrets` / unitarias + integración completas | ✅ | govulncheck reintentado por DNS local |
| Despliegue y E2E en QA | ⏳ | Tras el merge |

## 2026-11-24 · Fase 4 · T4.3b — CI, despliegue y E2E

| Comando | Resultado | Observaciones |
|---|---|---|
| PR #35 — ci + security | ✅ 6/6 | Squash `d69023f`; `release-qa` ✅; migración 7 (1 suscripción `TRIALING` creada para el negocio existente) |
| Job `subscriptions.expire_trials` en QA | ✅ | `completed` al arrancar el worker (`RunOnStart`) |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **74/74** | Autoservicio 201 `ACTIVE`; segunda 409 `ALREADY_OWNER` |

## 2026-11-24 · Fase 4 · T4.4 — Gestión del negocio

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestPlatformAdminActsOnAnyBusiness` (identity) | ✅ | Admin pasa los 3 conjuntos de roles en cualquier negocio sin auditoría de denegación; sin la marca → 404 |
| `TestApplyUpdate` (domain) | ✅ | Cambios parciales con lista de campos; mismo valor = sin cambio ni nueva fecha; inválido no modifica; cambio de país rechazado; coordenadas iguales con otro puntero = sin cambio. Domain **95,1 %** |
| `manage_test.go` (application) | ✅ | Ver: OWNER/MANAGER/PROFESSIONAL/admin sí; otro negocio y sin membresía → 404. Editar: MANAGER/PROFESSIONAL → 403, ajenos → 404, OWNER y admin sí (auditoría con el admin como actor); teléfono, descripción, traslado Cali→Medellín (división y zona), quitar coordenadas, política y recordatorios parciales; no-op sin auditoría; 7 errores de campo a la vez; ciudad de otro país/inactiva/desconocida. Application **89 %** |
| `TestContractBusinessManagement` | ✅ | GET/PATCH contra OpenAPI: 200/400/401/403/404, `coordinates: null` |
| `tests/security` `TestBusinessManagementIsTenantScoped` | ✅ | Negocio ajeno (GET y PATCH) → 404 **idéntico** al de un negocio inexistente y sin cambios; MANAGER lee pero no edita; slug/status/currency/timeZone/countryCode/id → 400; admin edita cualquier negocio; 2 rutas nuevas en la matriz de credenciales inválidas |
| `TestSelfServiceOnboardingOnPostgres` (ampliada) | ✅ | Dueño traslada a Medellín → `division_id` de Antioquia en BD; vista con demo; extraño → 404; auditoría `business.updated` con `fields=location` |
| `task check` / `sqlc:check` / `shellcheck` / `secrets` / unitarias + integración completas | ✅ | govulncheck reintentado por DNS local |
| Despliegue y E2E en QA | ⏳ | Tras el merge |

## 2026-11-24 · Fase 4 · T4.4 — CI, despliegue y E2E

| Comando | Resultado | Observaciones |
|---|---|---|
| PR #36 — ci + security | ✅ 6/6 | Squash `ffb2eae`; `release-qa` ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **79/79** | Dueño ve su negocio con demo `TRIALING`, lo edita (descripción, intervalo 15), negocio ajeno → 404 |

## 2026-11-24 · Fase 4 · T4.5 — Miembros del negocio

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestManageMembers` / `TestAddMember` (identity) | ✅ | Listar: OWNER y MANAGER sí, PROFESSIONAL 403, ajeno 404; solo OWNER agrega/cambia; último OWNER no se degrada ni retira; **cambio de dueño** (nuevo OWNER → el anterior baja y sale); retirado pierde acceso; re-agregar reactiva; varios OWNER permitidos; mismo rol = sin auditoría; auditoría de cambios y revocaciones |
| `TestBusinessAlwaysKeepsAnOwner` (PostgreSQL) | ✅ | **Dos OWNER se retiran mutuamente a la vez → exactamente uno lo logra y queda 1 OWNER**; re-agregar reactiva la misma fila; miembro activo → `ErrAlreadyMember` |
| `TestMembershipConstraints` (esquema) | ✅ | Actualizada: segundo OWNER aceptado; duplicado usuario-negocio y rol desconocido rechazados |
| `TestContractBusinessMembers` | ✅ | 4 operaciones contra OpenAPI: 201/204/400/403/404/409 (`ALREADY_MEMBER`, `LAST_OWNER`) |
| `tests/security` `TestMembersAreTenantScoped` | ✅ | 4 operaciones sobre miembros de otro negocio → 404 idéntico a inexistente; barbero no se autopromueve (403); retiro inmediato (misma sesión → 404); último OWNER no sale; 4 rutas en la matriz de credenciales inválidas |
| `task check` / `sqlc:check` / `shellcheck` / `secrets` / unitarias + integración completas | ✅ | govulncheck reintentado por DNS local |
| Despliegue y E2E en QA | ⏳ | Tras el merge |

## 2026-11-24 · Fase 4 · T4.5 — CI, despliegue y E2E

| Comando | Resultado | Observaciones |
|---|---|---|
| PR #37 — ci + security | ✅ 6/6 | Squash `78ebf6f`; `release-qa` ✅ (migración 8) |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **87/87** | Barbero registrado y verificado; agregado como PROFESSIONAL, cambio a MANAGER, retirado; último OWNER no sale (409 `LAST_OWNER`) |

## 2026-11-24 · Fase 4 · T4.6 — Búsqueda pública

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `public_test.go` (application) | ✅ | Solo activos con demo válida, orden sin distinguir mayúsculas, filtro de texto, otra ciudad vacía, comodines literales; **paginación con un tercio de demos vencidas** (todas las visibles exactamente una vez, páginas ≤ límite); 7 validaciones (ciudad, texto, cursor inválido o falsificado, límites); detalle por slug: vencido, suspendido, inexistente, `../etc` → 404. Application **90,2 %** |
| `TestPublicSearchOnPostgres` | ✅ | SQL real + filtro de subscriptions: vencido y suspendido ocultos, paginado de a 2, orden por intercalación (ñ con n), `50%` literal, `_` no es comodín, búsqueda sin distinguir mayúsculas con tildes (`ÑANDÚ`), detalle por slug |
| `TestContractPublicBusinesses` | ✅ | 2 operaciones públicas contra OpenAPI: 200 (cursor), 400, 404 |
| `tests/security` | ✅ | Sin campos internos en la vista pública; suspendido → 404 idéntico a inexistente; `%%`, `_%`, `' OR 1=1--` no coinciden |
| `task check` / `sqlc:check` / `shellcheck` / `secrets` / unitarias + integración completas | ✅ | |
| Despliegue y E2E en QA | ⏳ | Tras el merge |

## 2026-11-24 · Fase 4 · T4.6 — CI, despliegue y E2E

| Comando | Resultado | Observaciones |
|---|---|---|
| PR #38 — ci + security | ✅ 6/6 | Squash `f4db9ea`; `release-qa` ✅ (migración 9) |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **92/92** | Búsqueda pública encuentra el negocio autoservicio, sin campos internos; detalle por slug; slug inexistente 404; sin ciudad 400 |

## 2026-11-24 · Fase 4 · T4.7 — Cierre

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestEveryRouteIsDocumented` | ✅ | 39 rutas registradas = 39 operaciones del contrato (ninguna sin documentar, ninguna documentada sin ruta) |
| `TestEveryBusinessRouteIsTenantIsolated` | ✅ | Las 6 operaciones `{businessId}` del contrato: usuario de otro negocio → 404 idéntico a negocio inexistente; datos y miembros del otro negocio sin cambios; ≥ 6 `authz.denied` auditados |
| `TestSummaryAndEntitledAmong` (subscriptions) | ✅ | Lote: solo la demo extendida habilitada; lote vacío; resumen con y sin suscripción. Application **89,2 %** |
| `task check` / `sqlc:check` / `secrets` / integración completa | ✅ | govulncheck reintentado por DNS local |

## 2026-11-24 · Fase 4 · T4.7 — Validación del flujo del dueño y ajuste

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| Flujo del dueño en vivo en QA (`f4db9ea`), **sin la cuenta administradora** | ✅ | Registro 202 → verificación 200 → login → crea barbería: `ACTIVE`, demo `TRIALING` hasta 2026-12-01, `entitled=true`, es OWNER → la búsqueda pública la encuentra sin login → detalle por slug 200 |
| Alta por el administrador nace `ACTIVE` (unitarias, contrato, seguridad, integración) | ✅ | Suspender → reactivar → idempotencias sin auditoría; reactivación con ubicación inactiva → `LOCATION_INACTIVE`; filtros por estado |
| `task check` / `shellcheck` / unitarias + integración completas | ✅ | |

## 2026-11-24 · Fase 4 · T4.7 — Despliegue final

| Comando | Resultado | Observaciones |
|---|---|---|
| PR #39 — ci + security | ✅ 6/6 | Squash `5a9843e`; `release-qa` ✅ |
| Flujo del dueño sin administrador en QA | ✅ | Registro → verificación → barbería `ACTIVE` → demo `TRIALING` → OWNER → visible en la búsqueda pública → detalle por slug |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **93/93** | Alta del administrador nace `ACTIVE`; suspender, reactivar, suspender |

## 2026-11-24 · Fase 5 · T5.1 — Quitar el rol MANAGER

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| Unitarias (identity, businesses, contrato, seguridad) | ✅ | Matriz de roles con OWNER y PROFESSIONAL; listado de miembros solo OWNER (PROFESSIONAL 403); revocación inmediata con `RolesStaff`; auditoría con `required_roles=OWNER` |
| Integración (PostgreSQL) | ✅ | Migración 00010 aplicada; `MANAGER` y roles desconocidos rechazados por el CHECK; autorización con profesional |
| `task check` / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | |
| Despliegue y E2E en QA | ⏳ | Tras el merge (incluye "MANAGER ya no existe" → 400) |

## 2026-11-24 · Fase 5 · T5.1 — CI, despliegue y E2E

| Comando | Resultado | Observaciones |
|---|---|---|
| PR #40 — ci + security | ✅ 6/6 | Squash `a92de2c`; `release-qa` ✅ (migración 10) |
| Membresías en QA tras la migración | ✅ | OWNER ACTIVE 13, PROFESSIONAL REVOKED 3 (los MANAGER de prueba convertidos) |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **95/95** | Barbero → OWNER → PROFESSIONAL; `MANAGER` → 400 |

## 2026-11-24 · Fase 5 · T5.2 — Profesionales

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/professionals/...` | ✅ | domain **100 %**; application **91,5 %**: barbero nuevo por email → miembro PROFESSIONAL + perfil; el OWNER también es profesional y conserva su rol; un perfil por cuenta; cuentas no verificadas/inexistentes/email inválido → `ACCOUNT_NOT_ELIGIBLE`; 4 errores de campo; barbero lee pero no crea ni edita; ajeno 404; admin edita; cambios auditados con campos; no-op sin auditoría; retirado del negocio → `bookable=false` |
| `TestEnsureMemberAndActiveMembersAmong` (identity) | ✅ | Nuevo miembro PROFESSIONAL, miembro existente conserva rol, idempotente, no elegibles, profesional no puede, lote de miembros activos y tras retiro |
| `TestProfessionalsOnPostgres` | ✅ | Membresía + perfil en BD; OWNER como profesional sin perder OWNER; duplicado → `ErrAlreadyExists`; el mismo barbero en un segundo negocio; retiro → no reservable; auditoría; sin lecturas cruzadas |
| `TestEveryRouteIsDocumented` / `TestEveryBusinessRouteIsTenantIsolated` | ✅ | **43 rutas documentadas**; **10 operaciones `{businessId}`** aisladas (incluye las 4 nuevas, sin escribir otra prueba) |
| `TestContractProfessionals` | ✅ | 4 operaciones contra OpenAPI: 200/201/400/401/403/404/409 |
| `task check` / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | |
| PR #41 — ci + security | ✅ 6/6 | Squash `1c05c0c` |
| `release-qa` (1.er intento) | ❌ | `docker pull` en el servidor: `no matching manifest for linux/amd64/v3 … not found` justo tras el push; imagen verificada como manifiesto simple; nada cambió en el servidor |
| `release-qa` (job relanzado) | ✅ | Migración 11 aplicada, smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **101/101** | Barbero y responsable como profesionales; 409 duplicado |

## 2026-11-24 · Fase 5 · T5.3 — Horario semanal y descansos

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/professionals/...` | ✅ | domain **99,1 %**: `HH:MM` (rechaza `9:30`, `24:00`, `12:60`), orden, rangos que se tocan permitidos, 11 violaciones con ruta (día inválido/duplicado, hora, rango invertido o vacío, >6 rangos, solapes de franjas y de descansos, descanso fuera de franja); application **92,4 %**: OWNER define, barbero edita el suyo y lee el de otros, 403 al editar el de un compañero, admin limpia la semana, no-op sin auditoría, auditoría con días y `self`, extraño/otro negocio 404, barbero retirado 404 |
| `TestProfessionalScheduleOnPostgres` | ✅ | Ida y vuelta con 00:00 y 23:59; filas en BD; barbero propio vs. ajeno; auditoría; FK compuesta rechaza fila con otro negocio (2 tablas); CHECK `start < end` (2 tablas); **8 reemplazos concurrentes → el resultado es exactamente una de las semanas (2 filas)** |
| Prueba de mutación del bloqueo | ✅ detecta | Sin `FOR UPDATE` la prueba falla 3/3 (14 filas mezcladas en vez de 2); restaurado |
| `TestEveryRouteIsDocumented` / `TestEveryBusinessRouteIsTenantIsolated` | ✅ | **45 rutas documentadas**; **12 operaciones `{businessId}`** aisladas (incluye las 2 nuevas); el horario de Bob no cambia |
| `TestContractProfessionals` | ✅ | `GET/PUT …/schedule` contra OpenAPI: 200/400/403/404 |
| `task check` (build, vet, lint 0, test, vuln) / `sqlc:check` / `shellcheck` / `secrets` | ✅ | govulncheck tras reintento por DNS local |
| Integración completa (`-tags integration -p 2 ./...`) | ✅ | |
| PR #42 — ci + security | ✅ 6/6 | Squash `14a4b39` |
| `release-qa` | ✅ | Migración 12 aplicada, smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **110/110** | Horario: OWNER define, 400 descanso fuera de franja, barbero edita el suyo, 403 el del responsable, lectura permitida |

## 2026-11-24 · Fase 5 · T5.4 — Ausencias e incapacidades

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/professionals/...` | ✅ | domain **99,2 %** (periodo: igual/invertido/sub-segundo/cero/>366 días; motivo ≤ 200 de una línea); application **94,0 %**: OWNER registra para el barbero, barbero las suyas con zona horaria → UTC, solape 409, contiguas permitidas, otro profesional mismo periodo OK, 403 sobre las del compañero, lectura del equipo, ventana `from/to` e invertida 400, edición con auditoría de campos y `self`, no-op sin auditoría, borrar dos veces 404, admin, extraños/otro negocio 404, barbero retirado 404 |
| `TestProfessionalAbsencesOnPostgres` | ✅ | UTC; solape rechazado por la **restricción de exclusión** (alta y edición); FK compuesta, `starts_at < ends_at`, máx. 366 días; auditoría; **8 altas simultáneas que se solapan → exactamente 1 guardada y 7 `ABSENCE_OVERLAP`** |
| Prueba de mutación de la exclusión | ✅ detecta | Sin `professional_absences_no_overlap` la prueba falla (solapes aceptados); restaurada |
| `TestEveryRouteIsDocumented` / `TestEveryBusinessRouteIsTenantIsolated` | ✅ | **49 rutas documentadas**; **16 operaciones `{businessId}`** aisladas; las ausencias de Bob no cambian |
| `TestContractProfessionals` | ✅ | Ausencias contra OpenAPI: 201/200/204/400/403/404/409 |
| `task check` (lint 0) / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | govulncheck tras reintento por DNS local |
| PR #43 — ci + security | ✅ 6/6 | Squash `facfa0c` |
| `release-qa` | ✅ | Migración 13 aplicada, smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **118/118** | Ausencia del barbero guardada en UTC, solape 409 `ABSENCE_OVERLAP`, 403 sobre las del responsable, edición y borrado |

## 2026-11-24 · Fase 5 · T5.5 — Catálogo de servicios

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/catalog/...` | ✅ | domain **100 %** (nombres, descripción, duración 5–480 ×5, precio sin centavos, estado, orden); application **96,0 %**: categorías (duplicado sin distinguir mayúsculas, edición con campos auditados, no-op, borrar deja servicios sin categoría), servicios ("Corte + barba" 45 min 35.000 COP, moneda del negocio, campos requeridos, categoría ajena → `CATEGORY_NOT_FOUND`, quitar categoría, no-op), barbero lee pero 403 al gestionar, extraño 404, admin, negocio inexistente |
| `TestCurrencyOf` (businesses) | ✅ | COP; negocio inexistente → `ErrBusinessNotFound` |
| `TestCatalogOnPostgres` | ✅ | Moneda COP desde el negocio; nombres únicos por negocio sin distinguir mayúsculas y reutilizables en otro negocio; categoría ajena rechazada (aplicación y **FK compuesta**); CHECK de duración y precio; borrar categoría → servicio sin categoría; **6 altas simultáneas del mismo nombre (mayúsculas mezcladas) → 1 servicio**; 5 entradas de auditoría |
| `TestEveryRouteIsDocumented` / `TestEveryBusinessRouteIsTenantIsolated` | ✅ | **57 rutas documentadas** (antes de documentar, la prueba detectó las 8 rutas nuevas); **24 operaciones `{businessId}`** aisladas con IDs reales de categoría y servicio; el catálogo de Bob no cambia; falla si queda un placeholder sin resolver |
| `TestContractCatalog` | ✅ | 8 operaciones contra OpenAPI: 200/201/204/400/401/403/404/409 |
| `task check` (lint 0, vuln) / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | |
| PR #44 — ci + security | ✅ 6/6 | Squash `59447a3` |
| `release-qa` | ✅ | Migración 14 aplicada, smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **126/126** | Categoría y duplicado 409; "Corte + barba" 45 min 35.000 COP; centavos 400; barbero 403 al crear y lista; cambio de precio |

## 2026-11-24 · Fase 5 · T5.6 — Servicios que presta cada profesional

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/catalog/...` | ✅ | application **94,6 %**: asignar "Corte" y "Corte + barba" (duplicados ignorados, orden del catálogo), no-op sin auditoría, barbero lee y 403 al asignar, servicio ajeno/inexistente → `SERVICE_NOT_FOUND` por posición, >200 → `TOO_MANY_SERVICES`, profesional inexistente o de otro negocio 404, extraño 404, lista vacía |
| `TestIsProfessionalOf` (professionals) | ✅ | Propio sí; otro negocio no |
| `TestProfessionalServicesOnPostgres` | ✅ | Asignación y lectura del barbero; servicio ajeno rechazado (aplicación y **FK compuestas** de servicio y profesional); **8 reemplazos concurrentes → el resultado es exactamente una de las listas** |
| Prueba de mutación del bloqueo | ✅ detecta | Sin `pg_advisory_xact_lock` la prueba falla 3/3 (`service_professionals_pkey` duplicada al mezclarse); restaurado |
| `TestEveryRouteIsDocumented` / `TestEveryBusinessRouteIsTenantIsolated` | ✅ | **59 rutas documentadas**; **26 operaciones `{businessId}`** aisladas; las asignaciones de Bob no cambian |
| `TestContractCatalog` | ✅ | `GET/PUT …/professionals/{id}/services`: 200/400/403/404 |
| `task check` (lint 0, vuln) / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | govulncheck tras reintento por DNS local |
| PR #45 — ci + security | ✅ 6/6 | Squash `1f9c95b` |
| `release-qa` | ✅ | Migración 15 aplicada, smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ⚠️ **129/130** | Falla del script, no de la API: `check` compara con expresión regular y el `+` de "Corte + barba" es comodín (got "Corte + barba", want "Corte + barba"). Corregido en T5.7 (`Corte \+ barba`) |

## 2026-11-24 · Fase 5 · T5.7 — Vista pública de profesionales y servicios

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestPublicCatalog` (catalog) | ✅ | Solo servicios activos prestados por profesionales reservables (excluye el que solo presta un no reservable, el que nadie presta y el inactivo); orden de profesionales; categoría inactiva → sin categoría; categorías en uso; slug desconocido 404; `BookableAmong` (con oferta / prestado solo por no reservable / vacío); falla explícita sin dependencias públicas |
| `TestBookableProfessionals` (professionals) | ✅ | Excluye perfil INACTIVE y barbero retirado; solo datos públicos |
| `TestSearchPublicRequiresSomethingToBook` / `TestPublicBusinessID` (businesses) | ✅ | Demo vigente **y** oferta; error del catálogo no se oculta; slug público / vencido / inexistente / inválido |
| `TestPublicCatalogOnPostgres` | ✅ | Módulos reales: sin oferta no aparece; servicio sin barbero no aparece; tras asignar aparece; catálogo público con precio y barbero; al retirarse el barbero desaparece de la búsqueda y del catálogo |
| `TestPublicSearchExposesOnlyBookableBusinesses` (seguridad) | ✅ | Negocio sin barberos oculto; catálogo público sin campos internos; suspendido → 404 idéntico a inexistente |
| `TestContractPublicBusinesses` / `TestEveryRouteIsDocumented` | ✅ | **60 rutas documentadas**; catálogo público contra OpenAPI 200/404 |
| `task check` (lint 0, vuln) / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | |
| PR #46 — ci + security | ✅ 6/6 | Squash `acceb44` |
| `release-qa` | ✅ | Smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **135/135** | Negocio nuevo no aparece en la búsqueda (0); tras asignar "Corte + barba" al barbero aparece (1), sin campos internos; catálogo público 200 con "Corte + barba 4000000 Barbero E2E" y sin campos internos; slug inexistente 404 |

## 2026-11-24 · Fase 5 · T5.8 — Suite de aislamiento y cierre de la Fase 5

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestEveryBusinessRouteIsTenantIsolated` | ✅ | **26** operaciones `{businessId}` contra otro negocio + **16** operaciones con ids de hijos de otro negocio usados en el propio (404 idéntico a inexistente); asignar un servicio ajeno → 400 `SERVICE_NOT_FOUND`; servicio bajo categoría ajena rechazado; nada cambió en el negocio ajeno |
| Mutación: `ServiceByID` sin filtro por negocio | ✅ detectada | La prueba falla con 200 en GET y PATCH del servicio ajeno; código restaurado |
| `task check` (build, vet, lint 0, test, vuln) | ✅ | govulncheck: un fallo DNS, reintento sin vulnerabilidades |
| `task test:integration` | ✅ | 36 paquetes, 0 fallos |
| Cobertura | ✅ | professionals domain 99,2 % / application 94,1 %; catalog domain 100 % / application 93,9 %; businesses domain 95,1 % / application 90,4 %; identity application 83,6 % |
| PR #47 — ci + security | ✅ 6/6 | Squash `7a04094` |
| `release-qa` | ✅ | Smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **135/135** | Flujo completo del responsable |

## 2026-11-24 · Fase 6 · T6.1 — Motor de disponibilidad

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestAvailable` (11 casos) | ✅ | Ejemplo del diseño; preparación nueva y existente; la preparación no necesita caber antes del cierre; descanso con rejilla anclada; ausencia parcial y total; antelación mínima; dos franjas sin cruzar el hueco; servicio más largo que el día; día sin horario |
| `TestAvailableBookingWindow` | ✅ | Ventana en el calendario local (23:30 en Bogotá ya es mañana en UTC); hoy y hoy+60 válidos; ayer y hoy+61 rechazados; entradas inválidas |
| `TestAvailableAcrossDST` | ✅ | Nueva York (marzo: 01:00–04:00 = 2 h reales; franja que empieza en el hueco arranca a las 03:00; noviembre: 01:00 ofrecida dos veces como instantes distintos) y Madrid (marzo y octubre) |
| `TestResolveLocal` | ✅ | Cada media hora de 2026 en Bogotá, Ciudad de México, Santiago, Nueva York y Madrid: nunca retrocede; hora ambigua → primera ocurrencia; hueco → salto (≤ 1 h); huecos solo en zonas con DST |
| `TestAvailableMatchesNaive` | ✅ | 3000 días aleatorios (semilla fija) idénticos a una referencia minuto a minuto |
| Mutaciones (ignorar la preparación de la cita existente; rejilla anclada al segmento) | ✅ detectadas | Ambas hacen fallar `TestAvailable` y `TestAvailableMatchesNaive`; código restaurado |
| Cobertura `scheduling/domain` | ✅ 100 % | |
| `task check` (lint 0, vuln) | ✅ | |

## 2026-11-24 · Fase 6 · T6.2 — Disponibilidad pública

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestPublicAvailability` (scheduling) | ✅ | Contratos llamados con los ids correctos; ausencias leídas del día local completo en un día de DST (Nueva York, 23 h); horas con ausencia descontada; 404 único para negocio, servicio y barbero; fuera de ventana; errores inesperados propagados; zona horaria inválida no se disfraza de 404. Cobertura 96,8 % |
| `TestBookableService` (catalog) | ✅ | Duración del servicio; 404 si no lo presta, inactivo, barbero no reservable, servicio inexistente u otro negocio; falla explícita sin dependencias |
| `TestDayAgenda` (professionals) | ✅ | Franjas y descansos del día en minutos; ausencias del periodo (excluye la de otro día); día libre vacío; otro negocio → `ErrProfessionalNotFound` |
| `TestPublicBookingPolicy` (businesses) | ✅ | Política y zona del negocio público; vencido / inexistente / inválido → `ErrBusinessNotFound` |
| `TestContractPublicAvailability` | ✅ | Contra OpenAPI: 09:00–09:30, 10:30, 11:30 (descanso y ausencia); día sin horario `[]`; ayer y hoy+61 → 400; 404 negocio / servicio no asignado / inexistente / barbero INACTIVE |
| `TestEveryRouteIsDocumented` | ✅ | **61 rutas documentadas** |
| `TestPublicSearchExposesOnlyBookableBusinesses` (seguridad) | ✅ | Disponibilidad solo con campos públicos; suspendido, y servicio o barbero de otro negocio bajo un slug visible → 404 idéntico a inexistente |
| `TestPublicAvailabilityOnPostgres` | ✅ | Módulos y SQL reales: no asignado → 404; tras asignar 08:00–08:30 y 09:20–09:30 (descanso; huecos cortos por la ausencia descartados); ausencia del día siguiente no cuenta; barbero retirado → 404 |
| Postman + Newman (entorno local temporal) | ✅ 3 corridas | 22 peticiones, 35 comprobaciones, 0 fallos (cuenta nueva y cuenta existente); horas 09:00–12:30, 14:00–14:30, 16:00–17:30 |
| `task check` (lint 0, vuln) / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | |
| PR #49 — ci + security | ✅ 6/6 | Squash `d90bd71` |
| `release-qa` | ✅ | Smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ⚠️ **142/143** | Falla del script, no de la API: esperaba 46 horas cada 10 min, pero el mismo E2E cambia el intervalo a 15; la API respondió 32 (10:00–12:15 y 14:00–19:15), correcto. Corregido en T6.3 |

## 2026-11-24 · Fase 6 · T6.3 — Reserva del cliente

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestBook` / `TestBookRejections` (scheduling, en memoria) | ✅ | Snapshot, evento CREATED, bloqueo tomado; misma clave → misma cita; clave con otro cuerpo → 422; la clave es por cuenta; preparación de la cita existente respetada; fuera de rejilla / horario / ventana; sin teléfono; clave inválida; 404 negocio / servicio / barbero; un intento fallido no consume la clave |
| `TestNewAppointment` (dominio) | ✅ | Fin y ocupación con preparación; validaciones; estados que ocupan agenda. Dominio 100 % |
| `TestPhoneAndCustomerProfile` (identity) | ✅ | Normalización (+57 para móvil colombiano, E.164 extranjero), inválidos, misma cifra sin nueva auditoría, perfil del cliente, suspendido |
| `TestContractBooking` (contra OpenAPI) | ✅ | 422 sin teléfono; teléfono 400/200; `/me.phone`; sin clave 400; 201; repetición; 422 clave reutilizada; 409 ocupado; 400 pasado; 404; 401; la disponibilidad ya no ofrece lo reservado. **63 rutas documentadas** |
| `TestBookingOnPostgres` | ✅ | Módulos y SQL reales: snapshot sobrevive a un cambio de precio; evento; repetición; disponibilidad sin el tramo reservado; 409 solapada |
| `TestNoDoubleBookingUnderConcurrency` | ✅ | **50 clientes, mismo horario → 1 éxito, 49 × 409**; 20 solapadas (10:00/10:20) → 1; misma clave ×10 en paralelo → 1 cita, todas las respuestas con su id |
| `TestExclusionConstraintIsTheSafetyNet` | ✅ | Insertando sin bloqueo ni motor: dentro de la preparación → rechazo; justo después → OK; una cancelada no ocupa |
| Mutación: sin bloqueo (solo constraint) | ✅ pasa | La restricción sola impide la doble reserva |
| Mutación: sin constraint (solo bloqueo) | ✅ concurrencia pasa | El bloqueo solo impide la doble reserva; la prueba directa de la restricción falla, como debe |
| Mutación: sin bloqueo ni constraint | ✅ detectada | 2 y 16 reservas dobles: la prueba falla |
| `TestAuthenticatedRoutesRejectInvalidCredentials` | ✅ | Ahora desde OpenAPI: **48 operaciones autenticadas** × 11 credenciales inválidas → 401 (antes la lista manual omitía la Fase 5) |
| `TestPublicSearchExposesOnlyBookableBusinesses` | ✅ | Reservar en negocio suspendido, o con servicio/barbero de otro negocio → 404 idéntico a inexistente; una reserva válida → 201 |
| Postman + Newman (entorno local temporal) | ✅ 2 corridas | 28 peticiones, 49 comprobaciones, 0 fallos (cuenta nueva y repetida; la 2.ª reservó 09:30 porque 09:00 estaba tomada) |
| `task check` (lint 0, vuln) / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | |
| PR #50 — ci + security | ✅ 6/6 | Squash `c05c951` |
| `release-qa` | ✅ | Migración 16 aplicada, smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **157/157** | Teléfono, reserva 201, repetición con la misma clave, 422 clave reutilizada, 409 hora tomada, 401 sin sesión, disponibilidad sin el tramo reservado |

## 2026-11-24 · Fase 6 · T6.4 — Clientes del negocio y citas manuales (y celular en el registro)

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestRegistrationRequiresPhone` (identity) | ✅ | Sin celular / vacío → `REQUIRED`; inválido → `INVALID_PHONE`; ninguna cuenta creada; guardado en E.164 |
| `TestPhoneAndCustomerProfile` (identity) | ✅ | El celular viene del registro; cuenta antigua sin celular → `ErrPhoneRequired` |
| `TestCustomers` (scheduling) | ✅ | Validaciones; el barbero crea; celular duplicado 409; ajeno → 404; búsqueda por nombre, apellido con tilde, celular con espacios o +57; `%` y `_` literales; edición; celular tomado; inexistente |
| `TestBookManual` (scheduling) | ✅ | OWNER confirmada sin antelación mínima; repetición; barbero en su agenda (pendiente); barbero en agenda ajena → 403; solapada / pasada → 409; cliente inexistente y campos faltantes → 400; clave inválida; ajeno → 404 |
| `TestAppBookingJoinsTheCustomerList` | ✅ | Reserva desde la app crea el cliente o enlaza el que tenía ese celular; sin duplicados |
| `TestParsePhoneAndName` (dominio) | ✅ | Dominio 100 % |
| `TestContractStaffBooking` / `TestContractIdentityEndpoints` | ✅ | Clientes y citas manuales contra OpenAPI (201/400/403/404/409); registro sin celular → 400. **67 rutas documentadas** |
| `TestManualBookingOnPostgres` | ✅ | SQL real: búsqueda con `%` literal, celular único; cita manual con su cliente; la reserva desde la app aparece en la lista; **cita manual + 10 reservas desde la app por la misma hora → 1** |
| `TestEveryBusinessRouteIsTenantIsolated` | ✅ | **30 operaciones** con otro negocio y **17** con ids de hijos ajenos (incluye `{customerId}`) → 404 idéntico; la lista de clientes de Bob no cambia |
| `TestAuthenticatedRoutesRejectInvalidCredentials` | ✅ | Desde OpenAPI (52 operaciones autenticadas) |
| `TestBookManualQuickWay` (scheduling) | ✅ | Cliente escrito en la cita: nombre normalizado, celular E.164, correo en minúsculas; celular existente reutilizado (correo completado solo si faltaba, nunca sobrescrito); sin duplicados; `customer` + `customerId` / sin cliente / sin celular / correo inválido / sin nombre → 400 con el campo `customer.*`; una cita fallida no deja cliente |
| `TestParsePhoneAndName` (dominio, con correo) | ✅ | Correo opcional, minúsculas, formas inválidas. Dominio 100 % |
| `TestContractStaffBooking` (forma rápida) / `TestManualBookingOnPostgres` (forma rápida) | ✅ | 201 con cliente escrito y búsqueda con su correo; 400 `customer.phone`; en PostgreSQL el cliente con correo se guarda y una cita solapada no deja cliente |
| Postman + Newman (entorno local temporal) | ✅ 2 corridas | 33 peticiones, 60 comprobaciones, 0 fallos (paso 9: cita manual rápida; la 2.ª corrida reutiliza el cliente); registro sin celular → 400 |
| `task check` (lint 0, vuln) / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | |
| PR #51 — ci + security | ✅ 6/6 | Squash `15ac654` |
| `release-qa` | ✅ | Migración 17 aplicada, smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **166/166** | Registro sin celular 400; cita manual rápida (nombre, celular, correo); cliente creado con correo; cliente de la app en la lista; 403 agenda ajena; 409; confirmada por defecto |

## 2026-11-24 · Fase 6 · T6.5 — Agenda y mis citas

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestViewRange` (dominio) | ✅ | Día, semana (lunes a domingo, cruzando año), mes, año; lunes y domingo. Dominio 100 % |
| `TestAgenda` (scheduling) | ✅ | Responsable ve todos / filtra uno; barbero ve la suya (o la pide); otra → 403; miembro sin perfil → vacía; ajeno → 404; semana / mes / año / otro día; barbero desconocido, cursor inválido, límite > 500 → 400; paginación de a 1 sin repetir; sin fecha → hoy del negocio |
| `TestMyAppointments` (scheduling) | ✅ | Próximas en orden, pasadas, con negocio y barbero; paginación; detalle propio; otro cliente / inexistente → no encontrado |
| `TestAgendaOnPostgres` | ✅ | SQL real: día / filtro / semana / mes / año (con una cita pasada) / día siguiente; paginación por cursor con nombres; "mis citas" próximas y pasadas con el nombre real del negocio; cita de otro cliente → no encontrada |
| `TestContractAgenda` (contra OpenAPI) | ✅ | Semana del responsable (2 barberos, `from`/`to`, hora local); su propia agenda; mes del barbero; 403 agenda ajena; cliente → 404; vista inválida 400; `nextCursor`; mis citas con negocio y barbero; `scope` inválido 400; cita de otro cliente → 404 idéntico a inexistente. **70 rutas documentadas** |
| `TestEveryBusinessRouteIsTenantIsolated` / credenciales | ✅ | La agenda entra sola a la suite de aislamiento; las rutas `/me/appointments` a la matriz de credenciales |
| Postman + Newman (entorno local temporal) | ✅ 2 corridas | 40 peticiones, 72 comprobaciones, 0 fallos; la consola muestra la agenda del día (hora, barbero, servicio, cliente, celular, estado) |
| `task check` (lint 0, vuln) / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | |
| PR #52 — ci + security | ✅ 6/6 | Squash `66d3020` |
| `release-qa` | ✅ | Smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **174/174** | Agenda del responsable y del barbero, 403 agenda ajena, paginación, mis citas con el negocio, detalle, 404 cita ajena |

## 2026-11-24 · Fase 6 · T6.6 — Cambios de estado de la cita

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestTransitions` (dominio) | ✅ | Cada acción desde cada uno de los 6 estados (permitidas y 409); 15 min para iniciar; completar y "no vino" desde la hora; cancelar en la hora → empezada; límite del cliente exacto; mover: cliente sin cambio de estado, negocio → pendiente con cuenta / confirmada sin cuenta; motivo normalizado e inválido. Dominio 99,4 % |
| `TestCustomerChanges` | ✅ | Confirmar (versión 2) y repetir sin cambio; cita ajena → no encontrada; el cliente no puede iniciar; mover sobre su propio horario (09:00 → 09:10); sobre otra cita → 409; límite de 2 h para cancelar y mover; cancelar con motivo y repetir |
| `TestStaffChanges` | ✅ | Cancelar sin motivo → 400; agenda ajena → 403; otro negocio → 404; mover cliente sin cuenta (confirmada) y con cuenta (pendiente); solo el responsable reasigna; historial CREATED → CONFIRMED → RESCHEDULED → REASSIGNED con hora y barbero anteriores; el barbero ya no ve el historial de una cita reasignada a otra agenda; iniciar 20 min antes → 409; "no vino" libera y se agenda otra a las 09:10; iniciar, completar; cancelar completada → 409 |
| `TestAppointmentChangesOnPostgres` | ✅ | 8 rondas cancelar ∥ reprogramar la misma cita: estado y versión coherentes, un evento por cambio; 5 rondas de reasignaciones cruzadas Juan ↔ Pedro en paralelo sin deadlock; reprogramación ∥ 6 reservas por las 10:00 → 1 gana; "no vino" libera el horario (10:50 rechazada antes, aceptada después) |
| Mutación: sin orden fijo de bloqueos al mover | ✅ detectada | `deadlock detected (SQLSTATE 40P01)` en la 1.ª ronda; código restaurado |
| `TestContractAppointmentChanges` (contra OpenAPI) | ✅ | Cliente: confirmar, ajena 404, reprogramar; personal: reprogramar → pendiente, cancelar sin motivo 400, agenda ajena 403, reasignar solo responsable, historial; `CUTOFF_PASSED`, `TOO_EARLY`, iniciar y completar, `INVALID_TRANSITION`, `APPOINTMENT_STARTED`, "no vino". **80 rutas documentadas** |
| `TestEveryBusinessRouteIsTenantIsolated` / credenciales | ✅ | **38 operaciones** con otro negocio y **24** con ids ajenos (incluye `{appointmentId}`); la agenda y el historial de Bob no cambian; **65 operaciones autenticadas** |
| Postman + Newman (entorno local temporal) | ✅ 2 corridas | 48 peticiones, 86 comprobaciones, 0 fallos |
| `task check` (lint 0, vuln) / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | |
| PR #53 — ci + security | ✅ 6/6 | Squash `3106e54` |
| `release-qa` | ✅ | Migración 18 aplicada, smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **185/185** | Confirmar y repetir, reprogramar cliente (sigue confirmada) y barbero (pendiente), historial, 400 sin motivo, 409 `TOO_EARLY`, cancelar con motivo y repetir, confirmar cancelada 409 |

## 2026-11-24 · Fase 6 · T6.7 — Coherencia de la agenda

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestAgendaChangesAgainstAppointments` (professionals) | ✅ | Ausencia sobre una cita → `ConflictError` con la lista y sin auditoría; justo después → OK; estirarla encima → rechazo; cambiar solo el motivo → OK; horario sin el martes → rechazo; horario que lo conserva → OK |
| `TestAgendaGuard` (scheduling) | ✅ | Cruce con el servicio (no con la preparación); fuera de horario: inicio tardío, descanso encima, día libre, franja partida; justo al borde → OK; una cancelada no cuenta |
| `TestToReassign` (scheduling) | ✅ | Vacía mientras el barbero es reservable; al irse, su cita aparece con `needsReassignment` (también en la agenda); barbero → 403, ajeno → 404; tras reasignar → vacía |
| `TestAgendaCoherenceOnPostgres` | ✅ | **Reserva ∥ ausencia sobre la misma hora, 10 rondas: exactamente una gana** (con pausa de 100 ms entre verificación y escritura); horario que deja una cita fuera → rechazo con la cita; barbero INACTIVE → por reasignar → reasignada a Pedro → vacía |
| Mutación: ausencias sin el bloqueo del profesional | ✅ detectada | "booking <nil>, absence <nil>" en la 1.ª ronda; código restaurado. (Sin la pausa la carrera no se reproducía: se corrigió la prueba) |
| `TestContractAgendaCoherence` (contra OpenAPI) | ✅ | 409 `AGENDA_CONFLICTS` con `conflicts`; ausencia sin cruce 201; horario 409; por reasignar vacío / con la cita tras desactivar; bandera en la agenda; no miembro 404. **81 rutas documentadas** |
| `TestEveryBusinessRouteIsTenantIsolated` / credenciales | ✅ | 39 operaciones con otro negocio y 24 con ids ajenos; 66 operaciones autenticadas |
| Postman + Newman (entorno local temporal) | ✅ 2 corridas | 53 peticiones, 93 comprobaciones, 0 fallos |
| `task check` (lint 0, vuln) / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | |
| PR #54 — ci + security | ✅ 6/6 | Squash `b112f37` |
| `release-qa` | ✅ | Smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **194/194** | Ausencia sobre una cita → 409 `AGENDA_CONFLICTS` con la cita; el barbero quita el martes → 409; desactivar → sus citas por reasignar; reactivar → vacío |

## 2026-11-24 · Fase 6 · T6.8 — Cierre de la Fase 6

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| Revisión de las 7 pruebas de concurrencia (`availability-engine.md` §7) | ✅ 7/7 | Ver la tabla en `docs/plan/phase-6-closure.md` §2; en CI la integración corre con `-race` |
| `TestConcurrentConfirmationsOnPostgres` (nueva) | ✅ | 12 confirmaciones simultáneas (cliente y personal): todas OK, versión 2, un solo evento CONFIRMED |
| `TestBookingAcrossDST` (nueva) | ✅ | Negocio en Nueva York: primavera 01:00–05:00 = 3 horas reales (sin 02:00), reserva 03:00 EDT; otoño 00:00–03:00 = 4 horas, las dos 01:00 (EDT y EST) son instantes distintos y ambas se reservan; sin horas duplicadas |
| `TestBookingPoliciesAndSummaries` (nueva, negocios) | ✅ | Política pública por id (vencido / inexistente → no encontrado), política del personal aunque no sea público, resúmenes sin duplicados. Aplicación de negocios 81,9 % → 90,2 % |
| Aislamiento / IDOR / credenciales | ✅ | 39 operaciones con otro negocio, 24 con ids ajenos, 66 autenticadas (guiadas por el contrato) |
| `task check` (lint 0, vuln) / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | |
| PR #55 — ci + security | ✅ 6/6 | Squash `f7ce6f9` |
| `release-qa` | ✅ | Smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **194/194** | |

## 2026-11-24 · Fase 7 · T7.1 — Base de notificaciones

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestPlan` / `TestStale` / `TestMaskPhone` (dominio) | ✅ 100 % | Mensaje solo para creada, reprogramada, reasignada y cancelada por el negocio; descarte por cita empezada, cancelada o movida (una confirmación no invalida); número enmascarado |
| Pruebas de aplicación (`notifications`) | ✅ 92,2 % | Un mensaje y un job por evento, evento repetido sin duplicar; envío y job repetido sin reenviar; descartes (canal apagado, fuera de lista blanca, cita inexistente, cancelada, movida); error temporal → reintento, permanente o último intento → `FAILED` |
| `TestEveryChangeTellsTheListener` / `TestAppointmentsContract` (scheduling) | ✅ | Reserva, cita manual (sin cuenta), reasignación y cancelación del negocio llegan al listener; un listener que falla deshace la reserva; estado de la cita y acceso como el historial |
| `TestNotificationsOnPostgres` | ✅ | Mensaje y job en la transacción de la reserva; enviado una sola vez; creada y luego movida → la primera `SKIPPED APPOINTMENT_CHANGED`, la nueva `SENT`; un cambio que falla después no deja mensajes ni jobs |
| `TestNotificationsWorkerOnPostgres` | ✅ | El worker River real entrega el mensaje (`SENT`) |
| Mutación: el store no se une a la transacción del cambio | ✅ detectada | Falla la inserción (no ve el evento); código restaurado |
| `TestContractAppointmentNotifications` (contra OpenAPI) | ✅ | Mensaje `PENDING` con número enmascarado; no miembro 404. **82 rutas documentadas** |
| Aislamiento / credenciales (guiadas por el contrato) | ✅ | 40 operaciones con otro negocio, 25 con ids ajenos; 67 autenticadas |
| `TestNotificationsConfig` | ✅ | Valores por defecto, lista E.164, booleano inválido y número inválido sin repetir el valor |
| `task check` (lint 0; `govulncheck` sin vulnerabilidades, tras reintentar por DNS) / `sqlc:check` / `shellcheck` / `secrets` / integración completa | ✅ | |
| PR #56 — ci + security | ✅ 6/6 | Squash `20ed86f`; `-race` en CI |
| `release-qa` | ✅ | Smoke test ✅ |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **197/197** | Mensajes de la cita: creada y las dos reprogramaciones (la cancelación del cliente no genera); WhatsApp al cliente con el número enmascarado; el worker los procesó y el último quedó `SENT` (envío simulado). Dos corridas previas tuvieron fallos `000` (DNS intermitente de la máquina local, la petición no salió); con `CURL_EXTRA=--resolve …` 0 fallos |

## 2026-11-25 · Fase 7 · T7.2 — Cliente de WhatsApp Cloud API

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestSendTemplate` (Meta falso) | ✅ | Ruta `/v23.0/{phone-number-id}/messages`, `Bearer`, plantilla `hello_world` `en_US`, número sin `+`; devuelve el wamid |
| `TestSendFailures` | ✅ | 11 respuestas de Meta → código y reintento esperados (token, límites, destinatario no permitido, no disponible, plantilla, caída, permiso, parámetro, 200 sin id); ningún error contiene el token ni el número aunque Meta lo cite |
| `TestSendUnreachable` | ✅ | Sin conexión y timeout → reintento, sin la URL en el error; endpoint inválido y tipo sin plantilla → permanentes. Cobertura 94,1 % |
| `TestWhatsAppCloudAPIConfig` | ✅ | Valores por defecto; QA con token sin lista blanca → error; PROD sin lista → OK; formatos inválidos reportados sin repetir el token; http solo fuera de QA/PROD |
| `TestWhatsAppSenderChoice` | ✅ | Sin credenciales → simulado; con credenciales → Meta; el log no tiene token ni número |
| `TestWhatsAppClientOnPostgres` | ✅ | Reserva → mensaje → cliente de Meta (falso) → `SENT` con el wamid; Meta rechaza al destinatario → `FAILED RECIPIENT_NOT_ALLOWED` en el primer intento |
| `docker compose config` (QA) | ✅ | Credenciales solo en el worker |
| `task check` (lint 0, sin vulnerabilidades) / `shellcheck` / integración completa | ✅ | |
| PR #57 — ci + security | ✅ 6/6 | 1.ª corrida: gitleaks marcó el token **falso** de una prueba (`AccessToken: "EAAtest…"`, regla genérica); corregido con una constante y la huella revisada en `.gitleaksignore`. Squash `d9b29bb` |
| `release-qa` | ✅ | El worker arranca con `whatsapp sender provider=meta allowlist=1` |
| `scripts/e2e-qa.sh` (admin, `WHATSAPP_TEST_PHONE`) en QA | ✅ **203/203** | Mensajes sintéticos → `SKIPPED NOT_ALLOWLISTED`; **cita con el celular de prueba → Meta aceptó el WhatsApp (`SENT`, 1 intento)**; la cancelación del cliente no envía un segundo mensaje. El número no aparece en el log |

## 2026-11-25 · Fase 7 · T7.3 — Mensajes de la cita

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestPlan` / `TestWhenES` (dominio) | ✅ 100 % | La cita del negocio es `APPOINTMENT_CREATED_BY_BUSINESS`; fecha en español con a. m./p. m., mediodía, medianoche, cambio de día por zona |
| `TestTemplates` / `TestParamsAreSafeForMeta` (cliente) | ✅ 94,4 % | Nombre, idioma `es` y orden de los 5 parámetros de cada plantilla; limpieza de parámetros; motivo vacío |
| `TestSendFillsTheContent` (aplicación) | ✅ 92,6 % | Nombres actuales y la hora en la zona del negocio; zona inválida → UTC |
| `TestAppointmentsContract` (scheduling) | ✅ | El estado trae cliente, servicio, negocio, zona y barbero |
| `TestWhatsAppClientOnPostgres` | ✅ | Con PostgreSQL real: `cita_agendada/es: … | Barbería Reservas | Corte | Juan | martes 5 de marzo, 9:00 a. m.`; cita manual → `cita_agendada_negocio` con el cliente escrito |
| `TestAppDownload` / `TestAppDownloadURLConfig` | ✅ | Aviso HTML sin URL; 302 con URL; solo https |
| Migración 00020 (up/down) / `sqlc:check` | ✅ | |
| `task check` (lint 0, sin vulnerabilidades) / `shellcheck` / integración completa | ✅ | 83 rutas documentadas |
| PR #58 — ci + security | ✅ 6/6 | Squash `641e69c` (merge autorizado sin esperar la aprobación de Meta) |
| `release-qa` | ✅ | Worker con `provider=meta` |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **198/198** | `/app` → 200 con el aviso "muy pronto"; mensajes sintéticos `SKIPPED NOT_ALLOWLISTED`. Sin la sección de envío real: las plantillas siguen "En revisión" en Meta |
| E2E con `WHATSAPP_TEST_PHONE` (plantilla real a tu celular) | ⏳ | Cuando Meta apruebe las plantillas |

## 2026-11-25 · Fase 7 · T7.4 — Recordatorios

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestPlanReminder` / `TestStaleReminder` (dominio) | ✅ 100 % | Pendiente → recordatorio 24 h antes; dentro de la ventana → inmediato; reprogramada/reasignada pendiente → nuevo; confirmada, desactivado, cancelación, confirmación o ya empezada → ninguno. Al vencer: confirmada → `APPOINTMENT_CONFIRMED`, cancelada, movida |
| `TestReminders` (aplicación) | ✅ 92,3 % | Mensaje y job del recordatorio; confirmada al vencer → descartado; cambios sin recordatorio no leen la configuración; configuración ilegible → el cambio falla |
| `TestTemplates` (cliente) | ✅ | `recordatorio_cita` con sus 5 parámetros (la prueba exige probar toda plantilla del mapa) |
| `TestRemindersOnPostgres` | ✅ | Job River `scheduled` exactamente 24 h antes del inicio; confirmada → `SKIPPED APPOINTMENT_CONFIRMED`; cita manual confirmada → sin recordatorio |
| Pruebas de T7.1/T7.2 con recordatorios | ✅ | Encontraron que los avisos inmediatos se programaban con la hora del cambio (reloj fijo de prueba → job en el futuro): ahora solo se programa lo que vence después |
| Expresión jq del E2E (vencimiento del recordatorio) | ✅ | Probada con datos de ejemplo: 24 h antes → `true`; inmediato dentro de la ventana → `true`; incoherente → `false` |
| `task check` (lint 0; `govulncheck` tras reintento por DNS) / `sqlc:check` / `shellcheck` / integración completa (migración 00021 up/down) | ✅ | |
| PR #59 — ci + security | ✅ 6/6 | Squash `195faad` |
| `release-qa` | ✅ | Migración 00021 aplicada |
| `scripts/e2e-qa.sh` (admin) en QA | ✅ **200/200** | 2 recordatorios (al reservar y al mover el barbero; ninguno con la cita confirmada); el último vence 24 h antes; avisos procesados |

## 2026-11-25 · Fase 7 · T7.5 — Webhook de WhatsApp

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestWebhookVerification` / `TestWebhookReceive` (HTTP) | ✅ | Desafío correcto → 200 (solo número); token, modo o desafío inválidos → 403/400; sin configurar → 404. Firma válida → elementos (delivered, read, failed con código, botón); `sent`, textos y otros campos ignorados. Firma ausente, de otro secreto, de otro cuerpo, no hex o sin prefijo → 401 sin llegar al servicio; no JSON → 400; error interno → 500; > 1 MiB → 413 |
| Pruebas de los botones (aplicación) | ✅ 90,5 % | Códigos de 43 caracteres, solo hash guardado, uno por botón, vencen al inicio; confirmar y cancelar con su respuesta; el otro botón y el mismo otra vez → inválido; límite de cancelación, cita inactiva o inexistente, otro número, después del inicio, cita movida → respuesta adecuada sin aplicar; falla temporal → reintento sin gastar el código; webhook repetido → una vez; estados solo hacia adelante; respuesta descartada si el canal está apagado o fuera de la lista |
| `TestActionTokens` / `TestReplyTexts` (dominio) | ✅ 100 % | |
| `TestRepliesAsCustomer` (scheduling) | ✅ | Otro negocio → no encontrada; confirma con el actor del cliente; límite de 2 h → `ErrCutoffPassed`; cancelada → `ErrNotActive` |
| `TestReminderButtonsAndTextReplies` (cliente) | ✅ 94,9 % | Botones `quick_reply` con índice y payload; respuesta de texto |
| `TestWhatsAppButtonsOnPostgres` | ✅ | Recordatorio con botones por el cliente de Meta (falso) → webhook dos veces → 2 jobs (sin duplicados) → "Confirmar cita" confirma la cita y encola la respuesta; recordatorio `READ`; "Cancelar cita" ya gastado; el código crudo no se guarda |
| `TestWhatsAppButtonsConcurrently` | ✅ | **Confirmar ∥ Cancelar del mismo recordatorio, 5 rondas: exactamente uno se aplica** |
| Mutación: sin el bloqueo de los códigos del recordatorio | ✅ detectada | Se aplicaron los dos (cancelada y luego "ya no está activa") en la 1.ª ronda; código restaurado |
| `TestContractWhatsAppWebhook` | ✅ | Contra OpenAPI; **85 rutas documentadas** |
| `task check` (lint 0 tras corregir G705, sin vulnerabilidades) / `sqlc:check` / `shellcheck` / integración completa (migración 00022) | ✅ | |
| Despliegue y E2E en QA (PR #60, `8363924`) | ✅ 203/203 | CI 6/6 (incl. `-race` e integración); release-qa ✅; `scripts/e2e-qa.sh` 203 PASS, 0 FAIL: webhook con token equivocado → 403, sin firma → 401 `INVALID_SIGNATURE`; recordatorios 2; worker: avisos SKIPPED `NOT_ALLOWLISTED` (cliente de prueba fuera de la lista blanca) |
| Registro del webhook en Meta (parte B) | ✅ | `GET /webhooks/whatsapp` desde Meta → 200 (12:56 UTC); suscripción a `messages` |

## 2026-11-25 · Fase 7 · T7.6 — Correos de citas (Booka)

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestPlan` / `TestPlanReminder` / `TestMaskEmail` / `TestDateAndTimeES` (dominio) | ✅ 100 % | Cada cambio: WhatsApp y correo al cliente; al barbero solo lo que hizo el cliente; la cancelación del cliente: comprobante por correo, sin WhatsApp; recordatorio por los dos canales |
| `TestEmailRecipients` / `TestEmailSwitchAndFailures` / `TestEmailReminderHasNoButtons` (aplicación) | ✅ 91,6 % | Correo de la ficha antes que el de la cuenta; barbero por su cuenta; sin dirección → `NO_RECIPIENT`; canal apagado → `CHANNEL_DISABLED`; fallas del directorio o de la política → reintento; el recordatorio por correo no emite códigos |
| `TestRenderEveryEmail` / `TestRenderEscapes` / `TestSender` (plantillas) | ✅ 95 % | Asuntos y textos aprobados; `<script>`, `<img onerror>` y saltos de línea en el asunto neutralizados; mapa por coordenadas o dirección; SMTP 5xx y dirección inválida → permanentes, el resto se reintenta |
| `TestBuildHTMLMessage` (SMTP) | ✅ | `multipart/alternative`: texto primero y HTML después, UTF-8 |
| `TestAccountEmail` (identity), `TestAppointmentsContract` (scheduling), `TestNotificationsConfig` | ✅ | Cuenta suspendida o inexistente → sin dirección; correo de la ficha de una cita manual |
| `TestAppointmentEmailsOnPostgres` | ✅ | Reserva del cliente → correo al cliente (dirección de su cuenta) y al barbero, direcciones guardadas, contenido real (estado, fecha, políticas, Booka); cancelación del cliente → correo a los dos, sin WhatsApp; recordatorio por correo de la cita cancelada → `SKIPPED` |
| Mutaciones: al barbero todo cambio / códigos también en el recordatorio por correo | ✅ detectadas | `TestPlan` y `TestEmailReminderHasNoButtons` fallaron; código restaurado |
| Vista previa en Chrome sin interfaz (correo del cliente y del barbero) | ✅ | Revisión visual del diseño |
| `task check` (lint 0, sin vulnerabilidades) / `sqlc:check` / `shellcheck` / integración completa (migración 00023) / gitleaks | ✅ | |
| Despliegue y E2E en QA (PR #61, `3cf9b43`) | ✅ 209/209 | CI 6/6; el primer despliegue falló por el droplet apagado (el usuario lo apagó para cambiar recursos), relanzado con éxito tras encenderlo; migración 00023 aplicada. Mailpit: al cliente "está agendada", dos "cambió de hora" y "fue cancelada"; al especialista "Nueva cita", "Cita reprogramada" y "Cita cancelada"; direcciones enmascaradas. Diseño aprobado por el usuario |

## 2026-11-25 · Integración frontend · portales web en QA

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `shellcheck -S style` (web-deploy.sh, qa-env.sh, deploy.sh) | ✅ | Tras corregir SC2015 en `env_value` |
| `caddy validate` (Caddyfile con los dos portales) | ✅ | "Valid configuration" |
| Compose web local con la imagen real de business-web en la red `booking-qa_default` | ✅ | `healthy`, raíz de solo lectura, caché en tmpfs escribible, `/healthz` por el alias `business-web:3000`, 116 MiB de 192 MiB |
| Despliegue real en QA | ⏳ | Droplet activo; tras el merge, pasos de operador (`qa-deployment.md` §3B) |

## 2026-11-25 · Integración frontend · slugs reservados (ADR-F006 del frontend)

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/businesses/...` | ✅ | Nuevos casos: rutas del portal → `ErrReservedSlug`; "Contacto" → `negocio-contacto`; toda palabra reservada tiene forma de slug |
| `task check` (build, vet, lint 0 issues, test, govulncheck) | ✅ | govulncheck falló una vez por DNS local (`vuln.go.dev: no such host`); reintento: sin vulnerabilidades |
| Verificar en QA que ningún slug existente quede reservado | ✅ | 4 ciudades, 0 negocios públicos: sin conflictos (los no públicos no son visibles por la API pública) |

## 2026-11-25 · Fase 7 · T7.7 — Acciones desde el correo

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestEmailLinksIssued` / `TestLinkTwoTaps` / `TestLinkRejections` / `TestLinkReschedule` (aplicación) | ✅ 91,0 % | 3 enlaces si está pendiente, 2 si confirmada, ninguno al especialista ni en cancelaciones; el primer toque no cambia nada; confirmar gasta solo su enlace (luego se puede cancelar); código desconocido, de otra acción, usado, vencido, cita movida o inexistente → inválido; horario tomado o límite → el enlace sigue válido; reagendar gasta todos |
| `TestRenderButtons` (correo) | ✅ 95,8 % | Enlaces a `/citas/*` con el código escapado; reagendar al frontend si está configurado; sin URL base no hay botones; texto plano con los enlaces |
| `TestLinkPages` / `TestLinkPageOutcomes` / `TestLinksAPI` (HTTP) | ✅ 83,9 % | CSP, `no-referrer`, `no-store`, `noindex`; nombre con `<script>` escapado; sin código o > 100 caracteres → página inválida sin consultar el servicio; falla interna sin filtrar el error; validación de la API (acción, código, `startAt`), 415 sin JSON, enlace inválido sin datos de la cita |
| `TestContractAppointmentLinks` | ✅ | Contra OpenAPI: primer toque, segundo toque, reuso, `lookup` y `apply` (mueve la cita e invalida el resto). **92 rutas documentadas** |
| `TestEmailLinksOnPostgres` | ✅ | Primer toque sin cambios; confirmar; horario tomado → `SLOT_UNAVAILABLE`; reagendar como el cliente (evento con su cuenta) y aviso al especialista; códigos crudos no guardados |
| `TestEmailLinksConcurrently` | ✅ | **Cancelar ∥ Reagendar del mismo correo, 4 rondas: exactamente uno se aplica** |
| Mutaciones: confirmar gasta todos los enlaces / sin el bloqueo de los enlaces | ✅ detectadas | `TestLinkTwoTaps` falló; sin bloqueo se aplicaron los dos (cancelada y movida) en la 1.ª ronda; código restaurado |
| `TestEmailLinksConfig`, `TestAppointmentsContract` | ✅ | `PUBLIC_API_URL` https fuera de DEV; `APPOINTMENT_RESCHEDULE_URL` https sin query |
| Vista previa en Chrome sin interfaz (recordatorio con botones, páginas de confirmar, cancelar e inválido) | ✅ | |
| `task check` (lint 0, sin vulnerabilidades) / `sqlc:check` / `shellcheck` / gitleaks | ✅ | |
| Integración completa (migración 00024) | ✅ | Una 1.ª corrida falló en `identity/infrastructure` bajo carga (Docker con 2 GB); pasó 4/4 aislado y la suite completa pasó al repetirla |
| Despliegue y E2E en QA (PR #66) | ✅ 214/214 | CI 6/6 tras integrar `qa` (portales web, slugs reservados); `release-qa` ✅. Enlaces reales del correo en Mailpit: primer toque sin cambios, cabeceras de seguridad, segundo toque confirma, reuso → "ya no es válido", `lookup`/`apply` mueve la cita como el cliente, el enlace de cancelar queda gastado. 1.ª corrida: el script contaba 2 líneas con "ya no es válido" (título y encabezado) → `grep -m1`; dos `000` por red local. 2.ª corrida: un `000` en el login del barbero arrastró 83 fallos en cascada. 3.ª corrida con `CURL_EXTRA=--resolve …` (DNS local): 0 fallos |

## 2026-11-25 · Fase 7 · T7.8 — Límite de reprogramaciones por cita

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestPolicies` (negocios) | ✅ | Por defecto 2; 0 y 10 válidos; −1 y 11 → `bookingPolicy.maxCustomerReschedules` |
| `TestRescheduleLimit` (dominio) | ✅ | Dos cambios del cliente cuentan, el tercero → `ErrRescheduleLimit`; subir el límite o 0 lo permite; el negocio mueve sin límite y no cuenta; dentro del límite de horas se informa `CUTOFF_PASSED` primero |
| `TestCustomerRescheduleLimit` (aplicación) | ✅ | Límite 1: segundo cambio rechazado, también tras un cambio del dueño; cancelar sigue permitido |
| `TestLinkRescheduleLimit` / `TestLinkPageOutcomes` / `TestLinkPages` / `TestLinksAPI` | ✅ | Al límite: `lookup` y `apply` → `RESCHEDULE_LIMIT_REACHED` sin mover ni gastar (luego cancela o confirma); rechazo de scheduling → mismo resultado; correo nuevo sin "Reagendar"; página y nota "Te queda 1 cambio…"; JSON con `maxCustomerReschedules`/`customerReschedules` |
| `TestRescheduleLimitOnPostgres` | ✅ | Por defecto 2 en la base; contador guardado y leído; cambio del dueño no cuenta; **límite 1 y dos cambios del cliente a la vez, 4 rondas: exactamente uno se aplica**; migración 00025 abajo y arriba: el contador se reconstruye desde el historial (2, sin el cambio del dueño) |
| Mutaciones: `>=` → `>` en el límite / contador no guardado | ✅ detectadas | Fallaron `TestCustomerRescheduleLimit` y `TestRescheduleLimitOnPostgres` ("third move: <nil>"; "move 2"); código restaurado |
| `task check` (lint 0, sin vulnerabilidades) / `sqlc:check` / `shellcheck` | ✅ | |
| Integración completa (`task test:integration`) | ✅ | 45 paquetes |
| Despliegue y E2E en QA (PR #68) | ✅ 218/218 | CI 6/6; `release-qa` ✅ (migración 00025 aplicada). Solo cuenta el cambio del cliente (1, no el del barbero); el dueño fija 1 → segundo cambio del cliente 409 `RESCHEDULE_LIMIT_REACHED`; vuelve a 2. Con `CURL_EXTRA=--resolve …` (DNS local), 1.ª corrida sin fallos |

## 2026-11-25 · Despliegue QA · carrera en el smoke test de Caddy

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| Despliegue de #63 (`86a4dad`) | ❌ → rollback ✅ | Caddy recreado/reiniciado por el Caddyfile nuevo; `curl` a 443 "Couldn't connect … after 0 ms" en el mismo instante; el rollback dejó QA sano (`4437175`) |
| Corrección: reintentos de la verificación por Caddy (60 s) en `deploy.sh` | ✅ `bash -n` | shellcheck en CI (el contenedor local se colgó) |

## 2026-11-25 · Fase 7 · T7.9 — Preferencias de notificación y control de costos

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestCustomerPreferences` / `TestMonthAndDayOf` (dominio) | ✅ | Al menos un canal; WhatsApp apagado → `CUSTOMER_OPTED_OUT`; recordatorio sin recordatorios → `REMINDERS_OFF`; mes y día en UTC (31-dic 21:00 Bogotá ya es enero) |
| `TestPreferencesAtSend` (aplicación) | ✅ | Cliente solo correo y sin recordatorios: WhatsApp y recordatorios omitidos, correo enviado; correos del especialista apagados → `PROFESSIONAL_OPTED_OUT`; cliente sin elegir o sin cuenta → todo enviado |
| `TestWhatsAppCaps` | ✅ | Tope por defecto 1: el 2.º WhatsApp → `MONTHLY_LIMIT_REACHED`, el correo sale; tope propio 5 gana; tope propio 0 → sin WhatsApp; por defecto 0 → sin tope; tope diario 1 → `DAILY_LIMIT_REACHED` |
| `TestPreferenceUseCases` | ✅ | Sin canal → `ErrNoChannel`; especialista: dueño y el propio sí, otro especialista 403, no miembro y perfil desconocido 404, sin cuerpo y extraño → 404 (autoriza antes de validar); tope: solo admin, 0–100000, negocio desconocido 404 |
| `TestContractNotificationPreferences` (OpenAPI) | ✅ | Las 6 operaciones; 400, 401, 403 y 404 |
| Suite de seguridad: aislamiento entre negocios | ✅ | Detectó 400 en vez de 404 para un extraño (validación antes de autorizar) y 500 sin autorizador en la suite; corregidos |
| `TestPreferencesOnPostgres` | ✅ | Con SQL real: tope por defecto 1 → 2.º WhatsApp omitido; consumo del mes 1; tope propio 10; cliente sin WhatsApp → `CUSTOMER_OPTED_OUT`; preferencia del especialista guardada; restricciones: sin canales, perfil inexistente y tope 100001 rechazados |
| Mutaciones: sin el filtro al enviar / `>=` → `>` en el tope | ✅ detectadas | Fallaron `TestPreferencesAtSend` y `TestWhatsAppCaps`; código restaurado |
| `TestWhatsAppLimitsConfig` | ✅ | 500 y 0 por defecto; −1, 100001 y texto rechazados |
| `task check` (lint 0, sin vulnerabilidades) / `sqlc:check` / `shellcheck` | ✅ | govulncheck falló una vez por DNS local; reintento OK |
| Integración completa | ✅ | 45 paquetes. 1.ª corrida: `TestRescheduleLimitOnPostgres` suponía 00025 como última migración → ahora baja hasta deshacerla |
| Despliegue y E2E en QA (PR #70) | ✅ 231/231 | CI 6/6; `release-qa` ✅ (migración 00026). Preferencias: todo activo por defecto, sin canal → 400 `AT_LEAST_ONE_CHANNEL`; correo del cliente `CUSTOMER_OPTED_OUT`, correo del barbero `PROFESSIONAL_OPTED_OUT`, su WhatsApp no bloqueado por las preferencias (`NOT_ALLOWLISTED` por la lista blanca de QA); el tope solo para el admin (403). Las comprobaciones del admin no corrieron (sin `ADMIN_EMAIL`); cubiertas por las pruebas de contrato |

## 2026-11-25 · Fase 7 · T7.10 — Cierre de la fase

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestEmailLinksGiveNothingAway` (seguridad, handler compuesto) | ✅ | Cinco aperturas de cada enlace sin cambios; código desconocido, de otra acción, gastado, de un correo gastado y vencido → misma página y mismo JSON; URL con `<script>` no reflejada; segundo toque de un código vencido igual; ningún código en los logs; CSP y `no-referrer` |
| Mutación: código vencido responde `NOT_ACTIVE` | ✅ detectada | "an expired code answers differently"; código restaurado |
| `TestEmailLinksAreRateLimited` | ✅ | Con el limitador de `cmd/api`: 429 con `Retry-After` antes de 60 intentos |
| `TestWebhookRejectsForgeries` | ✅ | Sin firma, otra clave, cuerpo cambiado tras firmar, cabecera sha1, firma mal formada → 4xx y nada encolado; firmado → 1 evento; verify token incorrecto → 403 sin el reto |
| Suite de seguridad completa | ✅ | Aislamiento en 42 operaciones (27 con ids ajenos); credenciales inválidas en 73 operaciones autenticadas |
| Cobertura | ✅ | notifications dominio 100 %, aplicación 90,9 %, correo 96,0 %, WhatsApp 94,9 %, worker 94,4 %, HTTP 59,3 %; scheduling dominio 100 %, aplicación 85,6 %; negocios aplicación 90,3 %, dominio 95,1 % |
| Plantillas de WhatsApp en Meta (consulta desde el servidor, sin mostrar el token) | ⏳ | Las 6 de Booka `PENDING`; la prueba con mensajes reales espera la aprobación |

## 2026-11-26 · Fuera de fase · P-6 — Correos de identidad con la marca Booka

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/platform/mail/brand` | ✅ | HTML y texto con título, saludo, botón, enlace como texto, notas y pie; marcado escapado (`<script>`, `<img onerror>`); sin botón no hay enlaces; `javascript:` y correo sin título rechazados. Cobertura 80,0 % |
| `TestAccountEmailsAreBranded` (identity) | ✅ | Verificación y recuperación: asunto sin token, HTML con botón y `href` al portal (`PUBLIC_APP_URL`), enlace completo en el texto, vigencia (24 horas / 30 minutos); contraseña cambiada: «19 de noviembre de 2026 a las 7:00 a. m. (hora de Colombia)» sin enlaces ni token. Cobertura de identity/application 84,0 % |
| Mutación: enviar sin HTML | ✅ detectada | 10 comprobaciones fallan; código restaurado |
| Pruebas existentes de identity, contrato, seguridad e integración (`-tags integration`, PostgreSQL real) | ✅ | Sin cambios de comportamiento |
| `task check` | ✅ | build, vet, golangci-lint, pruebas; govulncheck sin vulnerabilidades (reintento por DNS) |
| Despliegue y Mailpit de QA (PR #73) | ✅ | CI 6/6; `release-qa` ✅. Cuenta de prueba `p6-…@example.com`: registro 202 → «Confirma tu correo electrónico» en HTML + texto con la marca; verificar 200; olvido 202 → «Restablece tu contraseña» en HTML + texto; restablecer 200 → «Tu contraseña fue cambiada» sin enlaces, «26 de noviembre de 2026 a las 1:52 a. m. (hora de Colombia)». Token nunca en el asunto. Enlaces aún al dominio de la API: `/reset-password` del portal QA responde 404, `PUBLIC_APP_URL` sin cambiar |
| `PUBLIC_APP_URL` de QA → `https://booka-app-qa.duckdns.org` (autorizado por el usuario) | ✅ | `/verify-email` y `/reset-password` del portal → 200 («Crear una nueva contraseña · Booka»); `.env` con copia `.env.bak-p6`, `api` y `worker` recreados, `/readyz` ready. Repetido en Mailpit: los botones y el enlace en texto apuntan a `https://booka-app-qa.duckdns.org/verify-email` y `/reset-password`; verificar 200, restablecer 200. El token se usó contra la API, no desde la página del portal |

## 2026-11-26 · Fuera de fase · P-9 y P-10 — Horas libres del personal y citas de un cliente

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestStaffAvailability` | ✅ | Hoy con 60 min de anticipación: pública desde 13:00, personal desde 12:00 (6 horas más); el cliente no puede reservar "ahora" (409), la reserva manual de la primera hora del personal sí; la cita agendada bloquea su hora salvo con `excludeAppointmentId`; barbero con otro profesional → 403; ajeno → 404 también con parámetros inválidos; ayer y más allá del horizonte → `DATE_OUTSIDE_BOOKING_WINDOW`, último día del horizonte → 200; parámetros inválidos → 400; negocio sin publicar: pública 404, personal con las mismas horas |
| `TestCustomerAppointments` | ✅ | Dueño: 2 próximas / 2 pasadas; Juan: solo su agenda (1 / 2); Ana 1 / 0; miembro sin perfil 0; orden ascendente y descendente, nombres, cursor; otro negocio no aparece; cliente desconocido → 404; ajeno → 404; cursor y límite inválidos → 400. Cobertura scheduling/application 86,0 % |
| Mutaciones | ✅ detectadas | Mantener la anticipación mínima en la lista del personal; un PROFESSIONAL viendo las citas de otras agendas; código restaurado |
| `TestStaffViewsOnPostgres` (`-tags integration`, PostgreSQL real) | ✅ | Consultas SQL nuevas: filtros, orden, cursor; hora del personal "ahora" agendable; `excludeAppointmentId`; 403 a otro profesional |
| `TestContractAgenda` (contrato OpenAPI) | ✅ | Las 2 operaciones con respuestas reales validadas contra el esquema (200, 400, 403, 404); cobertura de `scheduling/interfaces/http` 83,9 % |
| Suite de seguridad | ✅ | Aislamiento en **44 operaciones** (28 con ids ajenos); primero falló (400 antes de autorizar) y se corrigió |
| `task check` | ✅ | build, vet, golangci-lint (0), pruebas; govulncheck sin vulnerabilidades (reintento por DNS); `sqlc vet/diff` al día; shellcheck del E2E |
| Despliegue y E2E en QA (PR #76) | ✅ **241/241** | CI 6/6; `release-qa` ✅ (`499e64f`). Con `APP_URL=https://booka-app-qa.duckdns.org`: enlaces de verificación y recuperación al portal; horas del personal = públicas para el martes (23), mover la cita de las 10:00 libera su hora, barbero con las horas del dueño → 403, sin sesión → 401; citas del cliente: 2 próximas (la primera pendiente), el barbero las ve (su agenda), 0 pasadas, cliente desconocido → 404. Una primera corrida falló en cascada (178) porque el túnel a Mailpit estaba cerrado; repetida con túnel propio |

## 2026-11-27 · Operación QA · `APPOINTMENT_RESCHEDULE_URL`

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `curl https://booka-app-qa.duckdns.org/citas/reagendar` | ✅ 200 | `Referrer-Policy: no-referrer`; una ruta inexistente da 404 (la página existe en el portal) |
| `docker compose up -d api worker` tras editar el `.env` | ❌ sin efecto | Los contenedores no se recrearon: el compose no pasaba la variable (hallazgo) |
| `docker compose config` con el compose corregido | ✅ | `APPOINTMENT_RESCHEDULE_URL` y `APP_DOWNLOAD_URL` llegan a `api` y `worker` (y vacías si faltan) |
| `task shellcheck` | ✅ | Con la nueva comprobación `RESCHEDULE_URL` del E2E |
| Despliegue y E2E en QA (PR #78) | ✅ **239 PASS, 0 fallos** | CI 6/6; `release-qa` ✅ (`efd1ea6`); el worker y la API tienen la variable (`docker inspect`). Nueva comprobación «Reagendar points to APPOINTMENT_RESCHEDULE_URL» ✅. Omitidos: alta de negocios por el admin (sin `ADMIN_EMAIL`) y límite de peticiones (`SKIP_RATE_LIMIT=1`) |

## 2026-11-27 · Fuera de fase · P-11 — Un dueño puede crear más negocios

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestSelfServiceOnboarding`, `TestSelfServiceIdempotency` | ✅ | Segundo negocio con su demo; el tercero → `ErrOwnedBusinessLimit` sin persistir nada; misma clave → el mismo negocio; otros datos → `ErrIdempotencyKeyReused`; la clave es por cuenta; una petición fallida no guarda la clave; claves inválidas |
| `TestOwnedBusinessLimitConfig` | ✅ | Por defecto 2; 5 aceptado; 0, -1 y texto rechazados |
| `TestContractBusinessEndpoints` (contrato OpenAPI) | ✅ | 201 con `Idempotency-Key`, repetición 201 con el mismo id, 422 `IDEMPOTENCY_KEY_REUSED`, 400 clave inválida, 409 `OWNED_BUSINESS_LIMIT` |
| Suite de seguridad (`TestSelfServiceOnboardingRules`) | ✅ | Segundo negocio 201; tercero 409 sin persistir |
| `TestSelfServiceOnboardingOnPostgres` (`-tags integration`) | ✅ | 3 peticiones simultáneas → 2 negocios con demo y 1 rechazo; 3 simultáneas con la misma clave → 1 negocio; otros datos con la clave → rechazo |
| Mutaciones | ✅ detectadas | Tope `>` en vez de `>=` (falla la suite de seguridad); repetición sin comparar los datos (falla `TestSelfServiceIdempotency`); código restaurado |
| `task check` | ✅ | build, vet, golangci-lint (0), pruebas; govulncheck sin vulnerabilidades (reintento por DNS); `sqlc vet/diff` al día; shellcheck del E2E |
| E2E en QA | ✅ | Ver P-12: mismo PR #80 |

## 2026-11-27 · Fuera de fase · P-12 — Estadísticas del negocio y consolidadas

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestGrouping`, `TestStatsFigures`, `TestWorkingMinutes` (dominio) | ✅ | Periodos por día, mes y año; cada regla de `StatsFigures` con citas conocidas; por profesional suman el total; ocupación redondeada, máximo 100, nula sin horario; consolidado sin mezclar clientes; horario menos descansos y ausencias; día de cambio de hora (Madrid) |
| `TestStats` (aplicación) | ✅ | Noviembre 2026: 3 citas, 1 cancelada, 1 ausencia del cliente, $45.000, 1 cliente nuevo, 810 min disponibles (ausencia del día 17, perfil creado el 15), ocupación 6 %; por día 30 periodos; filtro por profesional; el barbero solo lo suyo y sin `byProfessional`; 403, 404 antes de validar, rangos (367 días por día, más de 5 años, 366 en año bisiesto), parámetros inválidos; consolidado del dueño y en cero para el barbero |
| `TestContractAgenda` (contrato OpenAPI) | ✅ | Las 2 operaciones con respuestas reales validadas contra el esquema (200, 400 `INVALID_RANGE`, 403, 404); ocupación 17 % con 60 de 360 min |
| Suite de seguridad | ✅ | Aislamiento en **45 operaciones** (28 con ids ajenos): la ruta nueva entra sola desde el OpenAPI |
| `TestStatsOnPostgres` (`-tags integration`) | ✅ | SQL real, horarios y ausencias reales: marzo 2030, $5.000.000, 1 cliente nuevo (el otro vino en febrero), 1260 min disponibles, ocupación 6 %; Juan 540 min por su ausencia; serie diaria de 31 días |
| `task test:integration` | ✅ | Toda la suite de integración (con P-11) |
| Mutaciones | ✅ detectadas | Contar las ausencias del cliente como minutos ocupados; ignorar las ausencias del profesional; el barbero viendo todo el negocio; código restaurado |
| `task check` | ✅ | build, vet, golangci-lint (0), pruebas; govulncheck sin vulnerabilidades (reintento por DNS); `sqlc vet/diff` al día; shellcheck del E2E |
| Despliegue en QA (PR #80) | ✅ | CI 6/6; `release-qa` ✅ (`fef9221`); migraciones 00027 y 00028 aplicadas; `/readyz` listo |
| E2E en QA, 1.ª corrida | ❌ 238 PASS, 10 fallos | Todas las comprobaciones nuevas de P-11 y P-12 pasaron. Fallaron las del bloque de enlaces del correo: el script leyó el correo anterior (la cancelación del paso previo llegó tarde). Verificado en Mailpit que el correo de la reserva traía los tres enlaces y «Reagendar» hacia el portal: falla del script, no del backend |
| E2E en QA, 2.ª corrida (script corregido: espera el correo con los enlaces) | ✅ **248 PASS, 0 fallos** | Con `APP_URL` y `RESCHEDULE_URL`; omitidos el alta por el admin (sin `ADMIN_EMAIL`) y el límite de peticiones (`SKIP_RATE_LIMIT=1`) |

## 2026-11-27 · Fuera de fase · Imágenes del negocio y portafolio de los profesionales

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestProcess`, `TestLocalStore`, `TestFromRequest` (`internal/platform/media`) | ✅ | PNG con transparencia sigue PNG, opaco pasa a JPEG; reducción sin agrandar; orientación EXIF 6 corregida y sin metadatos en la salida; PDF, script, GIF, JPEG truncado y 12001 px rechazados; guardar, servir (tipo, `cross-origin`, `immutable`), claves inválidas y `../` no se sirven; borrar dos veces; lectura del formulario, campo faltante, 5 MiB + 1, cuerpo JSON |
| `TestBusinessImages` | ✅ | Solo el OWNER (PROFESSIONAL 403, ajeno 404) y **sin leer el archivo antes de autorizar**; reemplazar borra el archivo viejo; si la actualización falla no queda archivo; quitar; auditoría |
| `TestPortfolio` | ✅ | El barbero el suyo, no el de otro (403 sin leer el archivo); el dueño cualquiera; leyenda (recorte, 141 caracteres); PDF rechazado; **10 como máximo** y la 11.ª no deja archivo; orden; editar, validar `sortOrder`; borrar quita el archivo; auditoría |
| `TestContractImages` (contrato OpenAPI, HTTP real) | ✅ | Logo 1200×600 → JPEG 512×256 servido `cross-origin`; reemplazo borra el anterior; `logoUrl`/`coverUrl` en la vista pública y la administrada; 403/404 (también con cuerpo JSON en negocio ajeno); PDF y script → 400 `UNSUPPORTED_IMAGE`; JSON → 415; 5 MiB + 10 → 413; portafolio 3000×2000 → 1600×1066; 11.ª → 409 `PORTFOLIO_FULL`; catálogo público con las 10; borrar y `../` |
| `TestImagesOnPostgres` (`-tags integration`) | ✅ | Claves en todas las lecturas (por id, por slug y búsqueda pública); `CHECK` rechaza una clave inválida; **12 subidas simultáneas → 10 guardadas y 2 rechazadas**; orden y borrado |
| Suite de seguridad | ✅ | Aislamiento en las rutas nuevas (las de imágenes entran solas desde el OpenAPI); campos públicos permitidos actualizados (`logoUrl`, `coverUrl`, `portfolio`) |
| Mutaciones | ✅ detectadas | Sin el límite de 10; un barbero subiendo al portafolio de otro; sin borrar el archivo si falla la transacción; código restaurado |
| Imagen Docker | ✅ | `task docker:build`; un volumen nuevo montado en `/data/media` queda a nombre de `65532:65532` (nonroot) |
| `task check` | ✅ | build, vet, golangci-lint (0), pruebas; govulncheck sin vulnerabilidades (reintento por DNS); `sqlc vet/diff` al día; shellcheck del E2E |
| CI del PR #82 | ✅ 6/6 | Incluye `-race`, integración PostgreSQL, Trivy y gitleaks |
| Despliegue en QA (PR #82) | ✅ | `release-qa` ✅ (`75a37dd`); migración 00029 aplicada (`goose_db_version` = 29, tabla `professional_portfolio_images`); volumen `booking-qa_media` a nombre de `65532:65532`; `/readyz` 200 |
| E2E en QA | ✅ **257 PASS, 0 fallos** | 9 comprobaciones nuevas de imágenes: logo 200 y servido `cross-origin`; barbero 403 en el logo; PDF con nombre `.png` → 400 `UNSUPPORTED_IMAGE`; portafolio del barbero 201, el del dueño 403; el catálogo muestra la leyenda; borrar 204; quitar logo 204. Con `APP_URL` y `RESCHEDULE_URL`; omitidos el alta por el admin y el límite de peticiones (`SKIP_RATE_LIMIT=1`) |

## 2026-11-28 · Fuera de fase · Reseñas y calificaciones (ADR-0021)

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestCanReview`, `TestAuthorName`, `TestCleanText`, `TestRatingAverage` (dominio) | ✅ | Solo COMPLETED y de la misma cuenta; hasta 30 días exactos (un segundo después no); no asistida, cancelada y sin cuenta rechazadas; «Ana María Gómez» → «Ana M.»; largos en caracteres, no bytes; sin caracteres de control; promedio con un decimal (14/3 → 4,7) |
| `TestReviews`, `TestReviewPages` (casos de uso) | ✅ | Antes de completar → `NOT_REVIEWABLE`; otro cliente → 404 aunque el cuerpo sea inválido; validación; crear y luego cambiar (misma reseña, conserva la respuesta); `MyAppointment` con la reseña y el plazo; públicas y promedios del negocio y del profesional; solo el OWNER responde (barbero 403, ajeno 404 antes de validar); el barbero ve las suyas, otro barbero 403; solo el administrador oculta, con motivo; oculta sale de lo público y de los promedios, el dueño la ve marcada; mostrar de nuevo; pasados 30 días → `REVIEW_WINDOW_CLOSED`; borrar; páginas por cursor |
| `TestPlanReviewRequest`, `TestStaleReviewRequest`, `TestRenderReviewRequest` (notificaciones) | ✅ | Al completar, un correo al cliente con cuenta (sin WhatsApp, nada sin cuenta ni en no asistida); se omite si la cita dejó de estar completada; «Calificar» hacia `APPOINTMENT_REVIEW_URL?appointmentId=…`; sin la URL remite a «Mis citas»; sin políticas; nada al barbero |
| `TestContractReviews` (contrato OpenAPI, HTTP real) | ✅ | Todo el flujo validado contra el documento: 409, 400, 201/200, 404 de otra cuenta, `reviewableUntil`; correo de invitación en cola; lista pública sin id de la cita; `rating` en el detalle público, la búsqueda y el catálogo; personal, respuesta (403/400/404/200), ocultar (403/400/404/200), mostrar, borrar |
| `TestReviewsOnPostgres` (`-tags integration`) | ✅ | Mensaje `APPOINTMENT_REVIEW_REQUEST` con su job (restricción de tipos); **40 envíos simultáneos → 1 reseña creada, 0 errores**; todas las lecturas; promedios; respuesta y ocultamiento en la fila; los `CHECK` rechazan 6 estrellas, respuesta sin fecha, oculta sin autor, comentario de 1001; `UNIQUE` rechaza una segunda reseña; no asistida → `NOT_REVIEWABLE`. Estable con `-count=3` |
| Suite de seguridad | ✅ | Aislamiento en las rutas nuevas (entran solas desde el OpenAPI); campo público `rating` permitido |
| Mutaciones | ✅ detectadas | Otro cliente reseñando; reseñas ocultas en la lista pública; **sin el bloqueo de la cita** (16 reseñas creadas y errores `duplicate key`: hizo falta abrir todas las conexiones del pool antes de soltar los envíos para que de verdad se crucen). Código restaurado |
| `task check` | ✅ | build, vet, golangci-lint (0), pruebas, govulncheck sin vulnerabilidades |
| `task sqlc:check`, `task shellcheck` | ✅ | Código SQLC al día; script E2E sin hallazgos |
| `task test:integration` (completa) | ✅ | Toda la suite con PostgreSQL real |
| CI del PR #84 | ✅ 6/6 | Incluye `-race`, integración PostgreSQL, Trivy y gitleaks |
| Despliegue en QA (PR #84) | ✅ | `release-qa` ✅ (`405961b`); migración 00030 aplicada (`goose_db_version` = 30, tabla `appointment_reviews`); `/readyz` 200 |
| E2E en QA | ✅ **266 PASS, 0 fallos** | 9 comprobaciones nuevas de reseñas: cita pendiente → 409 `NOT_REVIEWABLE`; cita ajena → 404; `review` y `reviewableUntil` null; lista pública vacía con `rating` 0/null; `rating` en la página pública y en cada profesional del catálogo; listas del personal (dueño y barbero 200, barbero sobre el dueño 403); ocultar sin ser administrador → 403. El flujo completo necesita una cita completada: lo cubren el contrato y la integración. Omitidos el alta por el admin y el límite de peticiones (`SKIP_RATE_LIMIT=1`) |

## 2026-11-28 · Fuera de fase · Tipos de negocio y filtro de la búsqueda (ADR-0022)

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `TestParseTypeKey`, `TestParseTypeName` (dominio) | ✅ | Claves en minúsculas, dígitos y guiones (2–40; «Spa», «uñas», «spa-», «cejas--pestanas» rechazadas); nombres 2–60 caracteres (no bytes), espacios normalizados; orden 0–1000 |
| `TestBusinessTypesOnCreation` (casos de uso) | ✅ | Sin tipos → `REQUIRED` (autoservicio y administrador); 4 → `TOO_MANY_TYPES`; repetido → `DUPLICATE_TYPE`; desconocido o mal formado → `UNKNOWN_TYPE`; orden guardado con el principal primero y nombres; la misma `Idempotency-Key` con otros tipos → `IDEMPOTENCY_KEY_REUSED` |
| `TestBusinessTypesUpdateAndList` (casos de uso) | ✅ | Solo el OWNER los cambia (barbero 403); vaciarlos → `REQUIRED`, junto con otros errores del mismo PATCH; repetir los mismos no audita; filtro de la búsqueda (por tipo, desconocido vacío, sin filtro, mal formado → `INVALID_TYPE`); lista pública y del administrador; crear (validación, clave o nombre repetido sin importar mayúsculas → `ALREADY_EXISTS`); desactivar: no se elige, sale de la vista y del filtro, el negocio lo conserva y vuelve al reactivar; renombrar; auditoría |
| `TestContractBusinessTypes` (contrato OpenAPI, HTTP real) | ✅ | Lista pública de 10; crear sin tipos 400, con 4 400, con 2 → 201 con nombres; PATCH 200 y repetido 400; detalle público con `types`; administrador: 403 para el dueño, 400, 409, 201, desactivar, 404, nombre repetido 409; lista del admin con el inactivo; filtro `type` (lista bajo «spa» y «unas», no bajo «barberia» ni uno desconocido) y 400 `INVALID_TYPE` |
| `TestBusinessTypesOnPostgres` (`-tags integration`) | ✅ | Lista inicial de la migración (10, en orden); orden de los tipos del negocio; filtro con el índice GIN; desactivar oculta el tipo (la fila lo conserva) y reactivar lo devuelve; nombre repetido en otras mayúsculas rechazado; `CHECK` rechaza 4 tipos, clave mal formada y orden fuera de rango; un negocio sin tipos sale sin filtro y no con filtro |
| Mutaciones | ✅ detectadas | La búsqueda ignorando el filtro (integración); poder elegir un tipo inactivo (casos de uso). Código restaurado |
| Suite de seguridad | ✅ | Campo público `types` permitido; creaciones con tipo; aislamiento en las rutas nuevas |
| `task check` | ✅ | build, vet, golangci-lint (0) tras corregir formato y `nilerr`, pruebas; govulncheck sin vulnerabilidades (reintento por DNS) |
| `task sqlc:check`, `task shellcheck` | ✅ | SQLC al día; script E2E sin hallazgos |
| `task test:integration` (completa) | ✅ | 47 paquetes, salida 0 |
| CI del PR #86 | ✅ 6/6 | Incluye `-race`, integración PostgreSQL, Trivy y gitleaks |
| Despliegue en QA (PR #86) | ✅ | `release-qa` ✅; migración 00031 aplicada (`goose_db_version` = 31, 10 tipos activos); `/readyz` 200 |
| E2E en QA, 1.ª corrida | ❌ 274 PASS, 1 fallo | «Crear un negocio sin tipo» respondió 429: la comprobación gastaba un alta más y superó el límite de autenticación (10 por minuto). Falla del script, no del backend (la regla la cubren el contrato y la suite de seguridad) |
| E2E en QA, 2.ª corrida (script: `PATCH` con `types: []` → 400 `REQUIRED`) | ✅ **275 PASS, 0 fallos** | 9 comprobaciones de tipos: lista pública, tipos del negocio en orden, no se deja sin tipo, el dueño los cambia, barbero 403, filtro bajo «spa» y no bajo «barberia», `INVALID_TYPE`, solo el administrador gestiona la lista |

## 2026-11-28 · Operación QA · `APPOINTMENT_REVIEW_URL`

| Comando / verificación | Resultado | Observaciones |
|---|---|---|
| `.env` de QA | ✅ | `APPOINTMENT_REVIEW_URL=https://booka-app-qa.duckdns.org/citas/calificar` (copia previa `.env.bak-review-url`) |
| `docker compose up -d api worker` | ✅ | Los dos contenedores recreados y en ejecución; `/readyz` 200; worker sin errores al arrancar |
| Variable dentro de los contenedores (`docker inspect`) | ✅ | Presente en `api` y `worker` (el worker envía el correo) |
| Correo «Calificar» de punta a punta | ⏳ | Necesita una cita completada en QA (la hora de la cita debe llegar); el botón con `?appointmentId=` está cubierto por `TestRenderReviewRequest` |


## 2026-11-28 · Fase 11B · 11B.1 — Planes, una demo por cuenta y límite de profesionales (ADR-0023)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestPendingPayment`, `TestPlanRules`, `TestLimits` (dominio) | ✅ | `PENDING_PAYMENT` no visible; el administrador puede darle demo (no cuenta como la de la cuenta); claves, nombres, precios y límites; Pro admite 5 y rechaza el 6.º; Premium ilimitado |
| `TestOneDemoPerAccount`, `TestPlansCatalog`, `TestChangePlanAndLimits` (casos de uso) | ✅ | Primer negocio con demo, segundo `PENDING_PAYMENT`, otra cuenta con su demo; lista pública sin planes inactivos; edición validada, nombre repetido, sin cambios no audita; 3 activos no caben en Solo (`PlanTooSmallError`), sí en Pro; resumen con plan y límite; plan inactivo rechazado |
| `TestPlanLimit` (profesionales) | ✅ | Alta más allá del límite rechazada sin persistir; desactivar no consulta el plan; reactivar sí; ilimitado acepta |
| Alta de negocios (casos de uso) | ✅ | El segundo negocio de la cuenta queda pendiente de pago; auditoría `trial=true/false` |
| `TestContractPlans` (contrato OpenAPI, HTTP real) | ✅ | `GET /plans`; segundo negocio `PENDING_PAYMENT`; Solo → 409 `PLAN_LIMIT_REACHED`; Pro; bajar a Solo 409 `PLAN_TOO_SMALL`; reactivar 409; 400/404/403/401; administración de planes (ilimitado con `null`, 400, 409 `ALREADY_EXISTS`, 404, 403); plan inactivo fuera de la lista y 409 `PLAN_INACTIVE` |
| `TestPlansOnPostgres` (`-tags integration`) | ✅ | Planes de la migración 00032; índice único de una demo por cuenta; **12 altas simultáneas con límite 5 → exactamente 5**; cambios de plan guardados y auditados; nombre único sin mayúsculas; `NULL` = ilimitado |
| `TestSelfServiceOnboardingOnPostgres` (actualizada) | ✅ | 3 altas simultáneas de una cuenta: 2 negocios, **1 con demo y 1 `PENDING_PAYMENT`** |
| Mutación: sin bloqueo de la suscripción | ✅ detectada | 12 creados en vez de 5; código restaurado |
| Suite de seguridad | ✅ | Rutas nuevas documentadas y con autorización |
| `task check` | ✅ | build, vet, golangci-lint (0), pruebas; govulncheck sin vulnerabilidades (reintento por DNS) |
| `task sqlc:check`, `task shellcheck` | ✅ | SQLC al día; script E2E sin hallazgos |
| `task test:integration` (completa) | ✅ tras reintento | 46 paquetes OK; `internal/platform/db` falló al arrancar el contenedor (testcontainers: «rootless Docker is not supported on Windows», falla del entorno) y pasó al repetirlo junto con `migrate` (ida y vuelta de las migraciones, incluida la 00032) |
| CI del PR #89 | ✅ 6/6 | Incluye `-race`, integración PostgreSQL, Trivy y gitleaks |
| Despliegue en QA (PR #89) | ✅ | `release-qa` ✅; migración 00032 aplicada (`goose_db_version` = 32; 3 planes; 336 demos existentes asignadas a su cuenta); `/readyz` 200 |
| E2E en QA, 1.ª corrida | ❌ 274 PASS, 6 fallos | Todos en estadísticas (400): el contenedor Alpine sin `coreutils` no entiende `date -d '-1 day'` y el rango salía vacío. Falla del ejecutor, no del backend |
| E2E en QA, 2.ª corrida (con `coreutils`) | ✅ **280 PASS, 0 fallos** | Planes públicos con precios y límites, demo sin plan con límite 5, solo el administrador asigna y edita planes, segundo negocio `PENDING_PAYMENT` no visible. Bloque de administrador omitido (sin `ADMIN_EMAIL`/`ADMIN_PASSWORD` en esta sesión) |

## 2026-11-28 · Fase 11B · 11B.2 — Pago de planes con pasarela simulada (ADR-0024)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestPeriods`, `TestSubscribeDuringTheDemo`, `TestSubscribeAfterTheDemo`, `TestProratedChange`, `TestUnusedValue`, `TestPaymentDecide` (dominio) | ✅ | Fin de período mensual y anual; pagar en la demo empieza al vencer la demo; prorrateo al subir (mitad de Solo paga parte de Pro) y al bajar (sobra saldo, no se cobra); valor no usado redondeado a pesos; un pago decidido no cambia |
| `TestCheckoutAndApproval`, `TestDeclineMismatchAndUnknown`, `TestProratedChangeAndCredit`, `TestCheckoutRules` (casos de uso) | ✅ | URL de pago con la URL de regreso; evento falsificado y otra pasarela rechazados; la aprobación repetida se aplica una vez; tarjeta guardada; rechazo y monto distinto (ERROR, auditado) no activan; evento de referencia desconocida aceptado sin cambios; saldo que cubre todo sin pasarela; días exactos de prorrateo; dueño ajeno 404, validación, plan inexistente, inactivo, que no cabe, falla de la pasarela (pago ERROR), sin pasarela |
| `TestSignedEventsRoundTrip` (pasarela simulada) | ✅ | Firma HMAC válida; cuerpo alterado, otro secreto, sin firma, hex inválido, sin prefijo, evento incompleto y estado desconocido rechazados; el rechazo no trae tarjeta |
| `TestLoadPayments` (configuración) | ✅ | `fake` por defecto fuera de producción, prohibida en producción, vacía por defecto en producción; URL de regreso derivada de `PUBLIC_APP_URL`, con query o http en QA rechazada |
| `TestContractPayments` (contrato OpenAPI, HTTP real) | ✅ | Checkout 400/404/401 y de otro dueño 404; página simulada con el monto; webhook falsificado 401 y pasarela desconocida 404; aprobación por JSON; segunda decisión 409 `PAYMENT_NOT_PENDING`; vista del dueño `ACTIVE` con plan, período, tarjeta; pago y lista; mismo plan 409 `ALREADY_SUBSCRIBED`; cambio pagado con saldo (sin `checkoutUrl`); rechazo por formulario (página de resultado) deja el segundo negocio `PENDING_PAYMENT` |
| `TestPaymentsOnPostgres` (`-tags integration`) | ✅ | **La misma aprobación entregada 20 veces a la vez → 1 evento y 1 activación**; período desde el fin de la demo y tarjeta guardada; **aprobación y rechazo simultáneos → el pago se decide una vez** y coincide con el plan; `CHECK` de montos, fecha de decisión, período completo y saldo no negativo; evento falsificado rechazado |
| Mutación: sin bloqueo del pago al aplicar eventos | ✅ detectada (3 de 3 corridas) | 10 decisiones en vez de 1; código restaurado |
| Suite de seguridad | ✅ | Rutas nuevas con aislamiento por negocio (incluido el checkout con cuerpo válido) |
| `task check` | ✅ | build, vet, golangci-lint (0) tras corregir `misspell`, `nilerr`, `revive`, `staticcheck` y formato; pruebas; govulncheck sin vulnerabilidades |
| `task sqlc:check`, `task shellcheck` | ✅ | SQLC al día; script E2E sin hallazgos |
| `task test:integration` (completa) | ✅ | 48 paquetes, salida 0 |
| CI del PR #90 | ✅ 6/6 | Incluye `-race`, integración PostgreSQL, Trivy y gitleaks |
| Despliegue en QA (PR #90) | ✅ | `release-qa` ✅; migración 00033 aplicada (versión 33); `/readyz` 200 |
| E2E en QA | ✅ **289 PASS, 0 fallos** | 9 comprobaciones de pagos: checkout `PENDING` de Pro mensual, barbero 403, página simulada, evento falsificado 401, aprobación, segunda decisión 409, plan `ACTIVE` con tarjeta «VISA •••• 4242», el dueño lee el pago, mismo plan 409 `ALREADY_SUBSCRIBED`. Bloque de administrador omitido (sin credenciales) |

## 2026-11-28 · Fase 11B · 11B.3 — Renovación, pago atrasado, avisos y retención (ADR-0025)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestRenewalApproved`, `TestRenewalFailures`, `TestRetentionDeadline` (dominio) | ✅ | El período sigue al anterior (o empieza ahora si es muy tarde); el saldo paga primero; lease; `PAST_DUE` visible, reintento a las 24 h, `EXPIRED` al tercer reintento; pago manual en `PAST_DUE` reactiva; plazos de retención (vencida y pendiente de pago); cortesía sin período no renueva |
| `TestRenewalCharged`, `TestRenewalFailsAndExpires`, `TestRenewalCreditAndNoCard`, `TestNoticesAndRetention`, `TestRetentionSafety` (casos de uso) | ✅ | Un cobro por período aunque el job corra dos veces; tarjeta rechazada → 3 avisos de cobro fallido, vencimiento y su aviso (un error de red cuenta como fallo); renovación pagada con saldo sin cobro; sin tarjeta → `PAST_DUE`; aviso de demo 2 días antes (una vez); aviso de borrado a los 23 días con la fecha; borrado al día 30 auditado y con imágenes; un aviso tardío da 7 días completos; pagar evita el borrado; un borrado fallido no deja nada a medias |
| `TestNotices` (correos) | ✅ | Los 4 avisos a cada OWNER, fecha en la zona del negocio, nombre escapado en HTML, enlace al portal, «especialistas»; negocio borrado no envía; errores devueltos para que River reintente |
| `TestWorkers` | ✅ | Jobs de vencimiento, facturación (cada hora, únicos por hora) y avisos; errores propagados |
| `TestPurgeBusinessOnPostgres` (`-tags integration`) | ✅ | Negocio con citas completadas y reseñadas, mensajes, clientes, profesionales, catálogo y suscripción: **0 filas en las 20 tablas del negocio**, auditoría y cuentas conservadas, imágenes borradas, **otro negocio intacto**; un paso que falla revierte todo |
| `TestBillingOnPostgres` (`-tags integration`) | ✅ | **Dos ejecuciones simultáneas cobran la renovación una vez**; tarjeta que falla → `PAST_DUE`, 3 reintentos, `EXPIRED` con sus jobs de aviso en River; aviso de borrado y borrado real 7 días después, auditado |
| Mutación: sin lease del cobro en curso | ✅ detectada (3 de 3) | 2 cobros en vez de 1; código restaurado |
| `task check` | ✅ | build, vet, golangci-lint (0) tras permitir palabras en español en `misspell`; pruebas; govulncheck sin vulnerabilidades (reintento por DNS) |
| `task sqlc:check`, `task shellcheck` | ✅ | SQLC al día; scripts sin hallazgos |
| `task test:integration` (completa) | ✅ tras reintento | 48 paquetes OK; `internal/platform/jobs` falló al arrancar el contenedor (testcontainers: «rootless Docker is not supported on Windows», falla del entorno) y pasó al repetirlo |
| CI del PR #91 | ✅ 6/6 | Incluye `-race`, integración PostgreSQL, Trivy y gitleaks |
| Despliegue en QA (PR #91) | ✅ | `release-qa` ✅; migración 00034 aplicada (versión 34); `/readyz` 200; el worker corrió `subscriptions.billing` sin errores (ninguna demo vencida en QA: 0 avisos de borrado) |
| E2E en QA | ✅ **289 PASS, 0 fallos** | Sin regresiones (los ciclos de días se prueban con integración). Bloque de administrador omitido (sin credenciales) |

## 2026-11-28 · Fase 11B · 11B.4 — Negocios pagados sin límite

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestSelfServiceOnboarding` (casos de uso) | ✅ | Segundo negocio `PENDING_PAYMENT`; el tercero → `ErrUnpaidBusinessPending` sin persistir nada; tras pagar el pendiente se crean otros (3 más), siempre uno pendiente a la vez |
| `TestContractBusinessEndpoints` (contrato OpenAPI) | ✅ | 409 `UNPAID_BUSINESS_PENDING` |
| `tests/security` | ✅ | Tercer negocio con el segundo sin pagar → 409, nada persistido |
| `TestSelfServiceOnboardingOnPostgres` (`-tags integration`) | ✅ (3 de 3) | 3 peticiones simultáneas con nombres distintos → la demo, uno pendiente y uno rechazado; `owner_id` guardado; pagar el pendiente permite otro y el siguiente vuelve a rechazarse |
| Mutación: sin el bloqueo por cuenta en `CheckNewBusiness` | ✅ detectada (3 de 3) | 3 creados en vez de 2. Antes de cambiar la prueba a nombres distintos la mutación **no** se detectaba (el índice único del slug serializaba las peticiones); código restaurado |
| `task check` | ✅ | build, vet, golangci-lint (0), pruebas, govulncheck sin vulnerabilidades |
| `task sqlc:check` | ✅ | SQLC al día |
| `task test:integration` (completa) | ✅ | 49 paquetes OK |
| E2E en QA | ✅ (con 11B.5) | Ver la tabla de 11B.5 |

## 2026-11-28 · Fase 11B · 11B.5 — Cancelar la renovación (P-15, ADR-0026)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestCancelRenewalRules` (dominio) | ✅ | Cancelar en `ACTIVE` (repetir no cambia), termina justo al fin del período con `expired_at = period_end`; una renovación en curso y un cambio pagado con saldo conservan la cancelación, un pago con tarjeta la quita; reanudar tras el fin → `ErrNotResumable`; cortesía sin período → `ErrNotRenewing`; quitar la tarjeta cancela, sin tarjeta no cambia, reanudar sin tarjeta → `ErrPaymentMethodRequired`; quitar la tarjeta de una suscripción vencida no la toca |
| `TestCancelRenewal`, `TestResumeRenewal`, `TestRemovePaymentMethodAndPastDue` (casos de uso) | ✅ | Un extraño no puede; un aviso de cancelación con la fecha de fin y su auditoría; sigue visible; al fin del período **0 cobros**, `EXPIRED`, aviso de vencimiento y plazo de retención; reanudar → se cobra como siempre; `PAST_DUE` cancelado vence ya; una demo → `ErrNotRenewing` |
| `TestNotices` (correos) | ✅ | Aviso `RENEWAL_CANCELED` con la fecha de fin en la zona del negocio |
| `TestContractCancelRenewal` (contrato OpenAPI) | ✅ | Demo → 409 `NOT_RENEWING` / `NOT_RESUMABLE`; otro usuario 404, anónimo 401; cancelar (dos veces) 204 y `cancelAtPeriodEnd:true`; reanudar; quitar la tarjeta → `paymentMethod:null`; reanudar sin tarjeta 409 `PAYMENT_METHOD_REQUIRED`; pagar otro plan con tarjeta reanuda |
| `TestCancelRenewalOnPostgres` (`-tags integration`) | ✅ | SQL real: el job no cobra un plan cancelado, `EXPIRED` con `expired_at = period_end`, jobs de aviso en River; la tarjeta queda en NULL |
| Mutación: el job sin la comprobación de cancelación | ✅ detectada | Unitaria y de integración: 1 cobro en vez de 0; código restaurado |
| `task check` | ✅ | build, vet, golangci-lint (0), pruebas, govulncheck sin vulnerabilidades |
| `task sqlc:check`, `task shellcheck` | ✅ | SQLC al día; scripts sin hallazgos |
| `task test:integration` (completa) | ✅ | 49 paquetes OK |
| CI del PR #92 (11B.4 + 11B.5) | ✅ 6/6 | Incluye `-race`, integración PostgreSQL, Trivy y gitleaks |
| Despliegue en QA (PR #92) | ✅ | `release-qa` ✅; migraciones 00035 y 00036 aplicadas (versión 36); `owner_id` relleno en las 413 suscripciones; `/readyz` 200 |
| E2E en QA | ✅ **297 PASS, 0 fallos** | Tercer negocio con uno sin pagar → 409 `UNPAID_BUSINESS_PENDING`; cancelar (barbero 403, dueño 204, `ACTIVE true`), reanudar, quitar la tarjeta (`ACTIVE true null`), reanudar sin tarjeta 409 `PAYMENT_METHOD_REQUIRED`. **Intentos previos:** 1.º con el script de la copia local (otra rama, sin el script nuevo): 1 fallo esperado (`OWNED_BUSINESS_LIMIT` ya no existe); 2.º inmediatamente después: 14 fallos en el correo con enlaces de la reserva y el cambio de contraseña (429), por dos corridas seguidas contra los límites de peticiones; 3.º tras 10 minutos: 0 fallos. Bloque de administrador omitido (sin credenciales) |

## 2026-11-28 · Corrección · Carrera de datos en `SlugFromName`

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| CI del PR #93 (solo documentación), integración con `-race` | ❌ | `TestSelfServiceOnboardingOnPostgres`: **DATA RACE** en `golang.org/x/text/transform.(*chain).Transform` desde `businesses/domain.SlugFromName`: la cadena de transformación era una variable global compartida y no es segura entre goroutines. Defecto real de producción (dos negocios creados a la vez), anterior a 11B; lo hizo visible la prueba concurrente de 11B.4 con nombres distintos |
| Corrección | — | `stripMarks()` crea la cadena en cada llamada |
| `TestSlugFromNameConcurrent` (nueva) | ✅ local sin `-race` | 200 llamadas simultáneas con resultados correctos; con `-race` corre en CI (en este Windows no hay gcc) |
| `go test ./internal/modules/businesses/...`, golangci-lint | ✅ | 0 hallazgos |


## 2026-11-28 · Tarea M1 — Métricas del administrador (ADR-0027)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestParse`, `TestParseErrors`, `TestSeries` (`platform/period`) | ✅ | Zona por defecto Bogotá. Inicio y fin del rango en UTC. 23:30 local cuenta en su día. Meses y años. Errores de fecha, agrupación, zona y `Local`. Rango invertido o demasiado largo → `ErrInvalidRange` |
| `TestSnapshot` (dominio de suscripciones) | ✅ | Por estado. Al día y cortesía. Demos en 7 días. Cancelaciones. Retención y borrados próximos (fecha efectiva con el aviso). Por plan. MRR, ARR, ARPA, MRR en riesgo, esperado a 30 días y saldo por moneda |
| `TestMetricsRequireAdmin`, `TestSubscriptionsMetricsNames`, `TestRevenueMetrics`, `TestGrowthMetrics`, `TestPurgeIsRecorded` | ✅ | Solo `PLATFORM_ADMIN`, y el rango se valida después de autorizar. Nombres de los negocios a borrar. Ingresos por moneda, tipo y plan, con fallidos y tasa de renovación. Crecimiento, bajas, conversión y porcentajes `null` sin base. La purga queda en la historia |
| `TestBusinessesMetrics`, `TestPlatformActivity`, `TestMessagesMetrics` | ✅ | Negocios por estado, tipo, ciudad y país. Actividad con citas, canceladas, clientes, top y contadores de cuentas y profesionales. Mensajes por canal y estado |
| `TestContractMetrics` (contrato OpenAPI) | ✅ | Las 6 respuestas cumplen el esquema. 400 `INVALID_RANGE` y campos `from`, `groupBy`, `tz`. 403 para el dueño, 401 anónimo. Mutación de un campo del DTO → detectada |
| `TestSubscriptionMetricsOnPostgres` (`-tags integration`) | ✅ | SQL real con 3 negocios: demo pagada, pendiente rechazado y luego aprobado, y demo vencida y purgada. La historia del borrado tiene 3 filas. Ingresos = suma aprobada en `payments`. Crecimiento exacto. Al purgar un negocio pagado, el ingreso no cambia. Negocios por lugar con nombres de geografía |
| `TestActivityOnPostgres` (`-tags integration`) | ✅ | Citas por día local (23:30 cuenta en el día 4). Estados. Reseñas visibles con promedio (la oculta no cuenta). Top. Dueño y profesional. Nuevos de hoy. Mensajes por canal y estado; una cita a las 23:00 local cuenta en su día |
| Mutación: el pago decidido sin pasar al registro | ✅ detectada | Ingreso 0 en vez de 8 980 000; código restaurado |
| Mutación: `UpdateSubscription` sin registrar el cambio | ✅ detectada | 0 pagantes en vez de 2; código restaurado |
| `task check` | ✅ | Build, vet, golangci-lint (0), pruebas y govulncheck sin vulnerabilidades |
| `task sqlc:check`, `task shellcheck` | ✅ | SQLC al día; scripts sin hallazgos (incluye el E2E con 9 comprobaciones nuevas de métricas) |
| `task test:integration` (completa) | ✅ | 50 paquetes OK |
| E2E en QA | ⏳ | Tras el PR y el despliegue |

## 2026-11-28 · Tarea M2 — Foto de perfil del profesional

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestPhoto` (casos de uso) | ✅ | Sin almacén → `ErrMediaUnavailable`. El profesional pone la suya. Otro profesional → 403 antes de leer la subida. Un archivo que no es imagen no deja archivo. El dueño la reemplaza y se borra el archivo anterior. Quitarla borra el archivo, y quitarla otra vez no falla. Auditoría |
| `TestContractImages` (contrato, bloque nuevo) | ✅ | `PUT …/photo` devuelve 200 con `photoUrl` `/media/photos/…`, y la imagen se sirve. Sobre la del dueño → 403. Usuario externo → 404. JSON → 415. No es imagen → 400. Al reemplazarla, la anterior ya no se sirve. El catálogo público muestra `photoUrl`. `DELETE` → `photoUrl:null`. Anónimo → 401 |
| `TestImagesOnPostgres` (`-tags integration`, pasos nuevos) | ✅ | SQL real: la clave se guarda y la restricción `CHECK` rechaza una clave inválida. El catálogo público lleva la clave. Quitarla deja `NULL` |
| `TestPublicSearchExposesOnlyBookableBusinesses` (seguridad) | ✅ tras el ajuste | Primero falló: `photoUrl` no estaba en la lista de campos públicos del catálogo. Se agregó de forma deliberada (es pública, como `logoUrl`) |
| `task check` | ✅ | Build, vet, golangci-lint (0), pruebas y govulncheck sin vulnerabilidades |
| `task sqlc:check`, `task shellcheck` | ✅ | Sin hallazgos (E2E con 4 comprobaciones nuevas de la foto) |
| `task test:integration` (completa) | ✅ | 49 paquetes OK en la corrida completa. `tests/security` falló por el campo público y pasó al volver a correrlo tras el ajuste |
| E2E en QA | ⏳ | Tras el PR y el despliegue |

## 2026-11-28 · Tareas M1 y M2 en QA (PR #94)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| CI del PR #94 (6 jobs) | ✅ | Build y pruebas con `-race`, integración, lint (golangci-lint, sqlc, shellcheck), govulncheck, Trivy, gitleaks |
| `release-qa` (`4668c14`) | ✅ | Imagen, Trivy, SBOM, despliegue a QA y limpieza de imágenes |
| `GET /readyz` en QA | ✅ 200 | Base de datos y migraciones al día (00037, 00038) |
| E2E en QA (`scripts/e2e-qa.sh` de `origin/qa`) | ✅ 302/302 | 0 fallos. Foto del profesional: la pone, no puede poner la del dueño, se ve en el catálogo, el dueño la quita. Métricas: 403 para un usuario normal. Bloque de administrador saltado (sin `ADMIN_EMAIL`) |
| `/api/v1/admin/metrics/subscriptions` y `/revenue` sin token en QA | ✅ 401 | — |

## 2026-11-29 · Tarea M3 (`feature/admin-metrics-m3`)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `task build`, `go vet ./...` | ✅ | — |
| `golangci-lint run` | ✅ 0 issues | La primera corrida marcó un comentario (revive); se corrigió |
| `task test` (unitarias) | ✅ | Pruebas nuevas:<br>• Semana y `PeriodEnd` en `period`.<br>• Gasto, CAC por canal y serie del MRR.<br>• Canal al crear un negocio y sello de configuración con su métrica semanal.<br>• `ReadyAmong` del catálogo.<br>• Primera reserva y citas reservadas.<br>• Contrato OpenAPI de los 5 endpoints nuevos. |
| `task test:integration` | ✅ 50 paquetes ok, 0 fallos | `internal/app` 267 s. Incluye `TestAcquisitionAndSetupOnPostgres`, nueva:<br>• Canal `INSTAGRAM`/`UNKNOWN`.<br>• Sello solo con horario, y una sola vez.<br>• CAC por canal tras un pago real de la pasarela simulada.<br>• MRR 2.990.000.<br>Y `TestActivityOnPostgres` ampliada: primera reserva y semana. |
| `task sqlc:check` | ✅ | — |
| `task vuln` | ✅ | No vulnerabilities found |
| `bash -n scripts/e2e-qa.sh` | ✅ | Sintaxis; el E2E en QA, pendiente de despliegue |

## 2026-11-29 · Tarea M3 en QA (PR #96)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| CI del PR #96 (6 jobs) | ✅ | Build y pruebas con `-race`, integración, lint, govulncheck, Trivy, gitleaks |
| `release-qa` (`a6183ef`) | ✅ | Imagen, Trivy, SBOM, despliegue a QA y limpieza de imágenes |
| `GET /readyz` en QA | ✅ 200 | Migración 00039 aplicada (`goose_db_version` = 39) |
| Job `businesses.stamp_setups` en QA | ✅ completed | 0 sellados: 0 de 469 negocios con coordenadas |
| E2E en QA (`scripts/e2e-qa.sh` de `origin/qa`) | ✅ 303/303 | 0 fallos. Bloque de administrador saltado (sin `ADMIN_EMAIL`) |

## 2026-11-29 · E2E en QA con `ADMIN_EMAIL` (bloque de administrador)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| E2E en QA (`origin/qa`, `a6183ef`) con cuenta `PLATFORM_ADMIN` | ❌ 323 PASS / 11 FAIL | Métricas M1 y M3 como administrador: 20/20 PASS.<br>10 fallos en cadena de los enlaces del correo: el script tomaba el correo más reciente y un aviso de la suscripción llegó después.<br>1 expectativa desactualizada (`TRIALING`, la suscripción ya está `ACTIVE`).<br>Script corregido en `feature/m3-qa-docs`; repetir tras el merge. |

## 2026-11-29 · E2E completo en QA (PR #97)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| CI del PR #97 (6 jobs) | ✅ | Incluye shellcheck del script corregido |
| `release-qa` (`927d411`) | ✅ | `readyz` 200 |
| E2E en QA (`origin/qa`, `927d411`) con `ADMIN_EMAIL` | ✅ 334/334 | 0 fallos:<br>• Bloque de administrador completo.<br>• Métricas M1 y M3 como administrador.<br>• Enlaces del correo: 3/3.<br>• `set plan Booka Premium` `ACTIVE`. |

## 2026-11-29 · Tarea P-17: foto del profesional en las citas (rama)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `task check` | ✅ | build, vet, lint (0 issues), pruebas unitarias y govulncheck (sin vulnerabilidades) |
| `go test ./internal/modules/professionals/application -run TestRosterPhoto` | ✅ | Foto solo de perfiles reservables: sin foto, inactivo o ya no miembro → `""` |
| `TestContractImages` (contrato OpenAPI) | ✅ | «Mis citas», su detalle, la agenda del dueño y la del barbero: con foto (igual al catálogo), `null` tras quitarla y la URL nueva tras otra foto. Las citas de un cliente, con la primera foto |
| `TestImagesOnPostgres` (integración) | ✅ | `Roster` con PostgreSQL real: trae la foto y `""` tras quitarla |
| `task test:integration` (suite completa) | ✅ | exit 0, sin fallos |
| `oasdiff breaking` contra `origin/qa` (`tufin/oasdiff:v1.11.7`) | ✅ | 0 errores, 0 advertencias; 5 avisos `response-required-property-added` |
| E2E en QA | ⏳ | 4 comprobaciones nuevas (P-17); se corre tras el despliegue |

## 2026-11-29 · Tarea P-17 en QA (PR #100)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| CI del PR #100 (6 jobs) | ✅ | Build y pruebas con `-race`, integración, lint (con shellcheck), govulncheck, Trivy, gitleaks |
| `release-qa` (`89bf32f`) | ✅ | `readyz` 200 |
| E2E en QA (`origin/qa`, `89bf32f`) con `ADMIN_EMAIL` | ✅ 338/338 | 0 fallos. P-17: foto en «Mis citas» y en la agenda igual a la del catálogo; `null` tras quitarla |

## 2026-11-29 · Booka Clínica · C1.1 — Token clínico

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go test -count=1 ./...` | ✅ 45 paquetes ok | Incluye `TestIssueClinicalToken*`, `clinicaltoken` (firma verificable con el JWKS, firma alterada rechazada, entrada inválida), `TestClinicalTokenConfig`, `TestContractClinicalToken`, `TestEveryRouteIsDocumented` (152 rutas) |
| `go test ./tests/security/` (1.er intento) | ❌ | La ruta nueva no estaba en la composición de la suite: respondía 404 en vez de 401. Corregido (la ruta se agrega como en `cmd/api`) |
| `go test ./tests/security/` | ✅ | `TestAuthenticatedRoutesRejectInvalidCredentials`: 119 operaciones autenticadas, 401 con las 12 credenciales inválidas |
| `golangci-lint run` | ✅ 0 issues | Tras corregir un comentario (revive) |
| `govulncheck ./...` | ✅ No vulnerabilities found | El 1.er intento falló por DNS (`vuln.go.dev`) |
| `sqlc diff` | ✅ | |
| `go test -tags=integration` | ⚠️ No ejecutado localmente | Sin cambios de SQL; corre en CI |
| Prueba de punta a punta con el backend clínico | ✅ | Booka de esta rama en `127.0.0.1:8080` con base PostGIS desechable (39 migraciones): JWKS, token, `GET /api/v1/session` del clínico 200; sin token, con token de sesión o con rol alterado 401; negocio ajeno 404; auditoría SUCCESS ×2, DENIED ×1. Detalle en el `test-results.md` del repositorio clínico |

## 2026-11-29 · Direcciones del cliente y búsqueda cercana (ADR-0030, rama)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `task check` | ✅ | build, vet, lint (0 issues), pruebas unitarias. govulncheck falló por el DNS local («no such host») y se repitió: sin vulnerabilidades |
| `TestAddresses`, `TestAddressesUnavailable` (identity) | ✅ | Límite de 10, una HOME y una WORK, principal, 404 entre cuentas, auditoría sin contenido |
| `TestSearchNear` (businesses) | ✅ | Orden por distancia, radio, ciudad opcional, páginas por distancia, códigos `INVALID_COORDINATES` / `INVALID_RADIUS` / `INVALID_CURSOR` |
| `TestContractAddresses` (contrato OpenAPI) | ✅ | Los 5 endpoints y la búsqueda con `distanceMeters` |
| `TestAddressesOnPostgres`, `TestNearSearchOnPostgres` (integración) | ✅ | Índices únicos parciales, CHECKs, cascada con la cuenta; PostGIS `ST_DWithin`/`ST_Distance`, desempate por id y páginas de uno |
| `task test:integration` (suite completa) | ✅ | exit 0 |
| `task sqlc:check` | ✅ | `sqlc vet` y `sqlc diff` |
| `oasdiff breaking` contra `origin/qa` | ✅ | 0 errores, 0 advertencias; 11 avisos (endpoints y parámetros nuevos, `cityId` opcional, `distanceMeters`) |
| E2E en QA | ⏳ | 13 comprobaciones nuevas; se corre tras el despliegue |

## 2026-11-29 · Direcciones en QA (PR #104)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| CI del PR #104 (6 jobs) | ✅ | Incluye `-race`, integración, lint con sqlc y shellcheck, govulncheck, Trivy y gitleaks |
| `release-qa` (`cbb5bdc`) | ✅ | `readyz` 200; `goose_db_version` = 40 |
| E2E en QA (`origin/qa`, `cbb5bdc`) con `ADMIN_EMAIL` | ❌ 348/351 | Las 13 comprobaciones de ADR-0030 pasan. 3 FAIL de métricas «de esta corrida»: el script usaba `TZ=America/Bogota` y alpine no tiene datos de zona horaria (fecha UTC después de las 19:00 de Bogotá). Reproducido en `alpine:3.20`; corregido en `feature/e2e-bogota-date` |

## 2026-11-29 · E2E tras la corrección de la fecha de Bogotá (PR #105)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| CI del PR #105 (6 jobs) | ✅ | Incluye shellcheck del script |
| `release-qa` (`50151df`) | ✅ | `readyz` 200 |
| E2E en QA (`origin/qa`, `50151df`) con `ADMIN_EMAIL` | ✅ 351/351 | 0 fallos. Corrido a las 22:30 de Bogotá (03:30 UTC del día siguiente): las métricas «de esta corrida» y las 13 comprobaciones de ADR-0030 pasan |

## 2026-11-29 · Bajas T1: negocio inactivo (ADR-0029, rama)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `task check` | ✅ | build, vet, lint (0 issues), pruebas unitarias, govulncheck (sin vulnerabilidades) |
| Unitarias nuevas | ✅ | `TestPauseTransitions` (dominio), `TestConfirmPassword` (identity: auditoría y freno de intentos), `TestBusinessPause` (OWNER, contraseña, búsqueda, reactivar con o sin plan, suspensión), `TestCancelFutureAppointments` y `TestPausedBusinessStaff` (scheduling), `TestPausedBusinessNotRenewed` y `TestEndPaused` (subscriptions) |
| `TestContractBusinessPause` (contrato OpenAPI) | ✅ | 403 profesional, 404 ajeno, 400 contraseña, cita del cliente `CANCELLED`, 404 público, 409 `BUSINESS_INACTIVE`, reactivar |
| `TestBusinessPauseOnPostgres` (integración) | ✅ | CHECK de la migración 00041, búsqueda, detalle público, auditoría |
| `task test:integration` (suite completa) | ✅ | exit 0 |
| `task sqlc:check` | ✅ | |
| `oasdiff changelog` contra `origin/qa` | ✅ 0 errores | 10 advertencias, todas por el valor nuevo `INACTIVE` del estado del negocio en respuestas (esperado: el frontend debe mostrarlo); 4 avisos (endpoints nuevos, `INACTIVE` en las métricas) |
| E2E en QA | ⏳ | 8 comprobaciones nuevas; se corre tras el despliegue |

## 2026-11-29 · Bajas T2: desactivar y reactivar la cuenta (rama)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `task lint` | ✅ 0 issues | `exhaustive` encontró antes el caso del enlace de verificación (corregido) |
| `go test ./...` | ✅ | Incluye `TestDeactivation` (dominio), `TestDeactivateAccount` (contraseña, efectos antes de cerrar y fallo que deja la cuenta activa, sesiones revocadas, 403 al iniciar sesión, reactivar), `TestAccountDeactivatedNotice` (correo a la cuenta y a los dueños) |
| `TestContractAccountDeactivation` (contrato OpenAPI) | ✅ | Cliente (cita cancelada), profesional (perfil inactivo, cita por reasignar, sigue inactivo al volver), dueño (negocio pausado y sigue pausado al volver) |
| `TestAccountDeactivationOnPostgres` (integración) | ✅ | `DeactivateUser`/`ReopenUser`, CHECK `users_deactivated_at`, consulta de perfiles y su auditoría |
| E2E en QA | ⏳ | 9 comprobaciones nuevas; al final de la tarea (un solo PR) |

## 2026-11-29 · Bajas T3: eliminar la cuenta (rama)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `task lint` | ✅ 0 issues | |
| `go test ./...` | ✅ | `TestRequestDeletion`: contraseña, efectos, 403 `ACCOUNT_DELETION_PENDING`, correo con la fecha, nada antes de 30 días, una cuenta que volvió no se toca |
| `TestContractAccountDeletion` (contrato OpenAPI) | ✅ | 204, 403, reactivar, 401 sin sesión |
| `TestAccountDeletionOnPostgres` (integración) | ✅ | Cuenta, direcciones, fichas (+999), citas, reseñas («Cliente de Booka»), mensajes, perfil, horario, membresías, negocio del dueño único borrado, auditoría `account.deleted` ×3, otra cuenta intacta, segunda corrida sin efectos |
| E2E en QA | ⏳ | 5 comprobaciones nuevas; al final de la tarea (un solo PR) |

## 2026-11-29 · Bajas T4 y cierre local de T1–T4 (rama)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestInactiveAccounts` (unitaria) | ✅ | Nada antes de 24 meses; después `PENDING_DELETION`, aviso y auditoría; 403 al iniciar sesión; anonimizada a los 30 días |
| `TestInactiveAccountsOnPostgres` (integración) | ✅ | La consulta con `FOR UPDATE SKIP LOCKED`, el trabajo del correo encolado, la auditoría; una cuenta reciente no se toca |
| `task check` (T1–T4) | ✅ | lint 0 issues, sin vulnerabilidades |
| `task sqlc:check` | ✅ | |
| `oasdiff changelog` contra `origin/qa` | ✅ 0 errores | 14 advertencias, todas por valores nuevos de estado en respuestas (`INACTIVE` ×10, `DEACTIVATED` ×2, `PENDING_DELETION` ×2); 7 avisos (endpoints nuevos) |
| E2E en QA | ⏳ | 22 comprobaciones nuevas (T1 8, T2 9, T3 5; T4 sin E2E: necesita 24 meses); tras el despliegue |

## 2026-11-30 · Bajas T1–T4 en QA (PR #107)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| CI del PR #107 (6 jobs) | ✅ | Incluye `-race`, integración, lint con sqlc y shellcheck, govulncheck, Trivy y gitleaks |
| `release-qa` (`20de93d`) | ✅ | `readyz` 200; `goose_db_version` = 44; worker sin errores; `identity.purge_deleted_accounts` completed |
| E2E en QA (`origin/qa`, `20de93d`) con `ADMIN_EMAIL` | ✅ 373/373 | 0 fallos. Las 22 comprobaciones de ADR-0029 pasan (T1 8, T2 9, T3 5) |

## 2026-11-30 · Corrección del reloj de suscripciones (PR #109)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestContractSelfServiceAndSubscriptions` sin la corrección | ❌ | `entitled:false`: la demo de 7 días del reloj fijo (2026-11-23) «venció» con la hora real |
| La misma prueba con la corrección | ✅ | |
| `task check` | ✅ | lint 0 issues; govulncheck sin vulnerabilidades (tras reintentar un fallo de DNS) |
| CI del PR #109 y luego del PR #108 | ✅ 6/6 | |

## 2026-11-30 · Favoritos del cliente (ADR-0031, rama)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestFavorites` (unitaria) | ✅ | Idempotencia, 404 de un negocio no visible, orden, `available`, conteo solo para el OWNER, límite de 100 |
| `TestContractFavorites` (contrato) | ✅ | Las tres rutas y `favoritesCount` contra `api/openapi.yaml` |
| `TestFavoritesOnPostgres` (integración) | ✅ | Tarjeta completa, negocio pausado no disponible, límite con dos marcas simultáneas (solo una entra), borrado con el negocio y con la cuenta anonimizada |
| `tests/security` | ✅ | El aislamiento entre negocios recorre ahora solo `/business/{businessId}` |
| `task check` | ✅ | lint 0 issues, sin vulnerabilidades |
| `task sqlc:check`, `task shellcheck` | ✅ | |
| `task test:integration` (`internal/app` y módulos) | ✅ | Salida 0, sin fallos |
| `oasdiff changelog` contra `origin/qa` | ✅ 0 errores | 0 advertencias; 4 avisos (3 endpoints nuevos y `favoritesCount` requerido en la respuesta) |
| E2E en QA | ⏳ | 5 comprobaciones nuevas; tras el despliegue |

## 2026-11-30 · Descuentos en los servicios (ADR-0032, rama)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| Dominio `TestDiscountedPrice`, `TestDiscountAppliesOn`, `TestDiscountState`, `TestDiscountValidate` | ✅ | Redondeo al peso hacia abajo, días de la semana, bordes del periodo, estados, validación |
| `TestDiscounts` (`catalog`) | ✅ | Permisos (profesional 403, otro negocio 404), validación, cruces aun con otros días, precio por fecha, catálogo de hoy, cambiar y terminar, auditoría |
| `TestBookWithDiscount` (`scheduling`) | ✅ | El precio se pide con el día local (cita de noche en Bogotá); la cita guarda lista, porcentaje y pagado; la reprogramación los conserva |
| `TestStatsFigures` | ✅ | `discountsMinor` suma solo las COMPLETED |
| `TestContractDiscounts` (contrato) | ✅ | Rutas, catálogo, disponibilidad, tarjeta, cita, terminar, 409 |
| `TestDiscountsOnPostgres` (integración) | ✅ | Máscara de días en SQL, `EXCLUDE` con dos promociones simultáneas (solo una entra), columnas y `CHECK` de la cita, `hasDiscount` solo con un servicio activo |
| `tests/security` | ✅ | Aislamiento de las rutas de descuentos; `hasDiscount`, `discount` y `price` en la lista de campos públicos |
| `task check` | ✅ | lint 0 issues; govulncheck sin vulnerabilidades (tras reintentar un fallo de DNS) |
| `task sqlc:check`, `task shellcheck` | ✅ | |
| Integración completa (`go test -tags integration ./...`) | ✅ | Salida 0, incluida la migración 00046 (subida y bajada) |
| `oasdiff changelog` contra `feature/business-favorites` | ✅ 0 errores | 0 advertencias; 54 avisos (4 endpoints nuevos, 50 campos requeridos nuevos en respuestas) |
| E2E en QA | ⏳ | 8 comprobaciones nuevas; tras el despliegue (después de favoritos) |

## 2026-11-30 · Favoritos y descuentos en QA (PR #110 y #111)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| CI del PR #110 y del PR #111 | ✅ 6/6 cada uno | |
| `release-qa` de `11aec9a` y de `63f3fda` | ✅ | Migraciones 00045 y 00046 |
| E2E en QA (1.ª corrida) | ❌ 382/386 | 4 × 429 en la página de los enlaces de los correos (límite estricto por IP compartido con autenticación); los 13 checks nuevos pasaron |
| E2E en QA (2.ª corrida, 11 min después) | ✅ 386/386 | 0 fallos |

## 2026-11-30 · Propuestas del frontend, lote 1 (P-14, P-7, P-13)

| Comando | Resultado | Observaciones |
|---|---|---|
| `go build ./...` · `go vet ./...` | ✅ | |
| `go test ./...` | ✅ todos los paquetes | Nuevas: `TestPolicyFor`, `TestStaffWebSession`, `TestTouchAppliesStricterPolicy` (dominio); `TestStaffWebSessions`, `TestCustomerBecomesStaff`, `TestPromotedAdminOldSession` (aplicación); slugs reservados. Sin el cambio, las pruebas nuevas no compilan |
| `golangci-lint run ./...` | ✅ 0 issues | `misspell` marcaba «reportes»: `nolint` con motivo |
| `task test:integration` | ✅ 50 paquetes ok | Aplica la migración 00047 |
| `task shellcheck` | ✅ | Incluye `scripts/e2e-qa.sh` |
| `task vuln` | ✅ No vulnerabilities found | Dos fallos previos de DNS (vuln.go.dev) |
| `caddy validate` (imagen fijada 2.11.9) con el Caddyfile de QA | ✅ Valid configuration | |
| Caddy local con los mismos matchers, `curl` | ✅ | Logo, portada, foto y portafolio con 3 MB → 200; logo 7 MB → 413; `/me/addresses` y `…/schedule` con 3 MB → 413; `PATCH …/logo` 3 MB → 413; `/me/addresses` 1 MB → 200 |
| Filtro `jq` del E2E en `alpine:3.22` | ✅ 1800 s para 30 min | |

## 2026-11-30 · Lote 1 validado en QA (PR #113, `51f63a8`)

| Comando | Resultado | Observaciones |
|---|---|---|
| CI del PR #113 | ✅ 6/6 | Incluye la prueba con detector de carreras |
| `release-qa` (`51f63a8`) | ✅ success | Migración 00047; Caddyfile nuevo |
| `scripts/e2e-qa.sh` desde `origin/qa` contra QA | ✅ **389/389 PASS, 0 fallos** | Ventana web del cliente 561600 s (12 h / 7 días), del dueño 41400 s (30 min / 12 h); foto de 3 MB → 400 `UNSUPPORTED_IMAGE` de la API (antes, 413 vacío del proxy) |

## 2026-12-01 · Propuestas del frontend, lote 2 (P-1, P-3, P-8, P-4)

Rama `feature/lot2-contract-gaps`, en local (Windows):

| Comando | Resultado |
|---|---|
| `task check` (build, vet, lint, test, vuln) | ✅ exit 0; golangci-lint `0 issues`; govulncheck `No vulnerabilities found` |
| `task test:integration` (PostgreSQL real, testcontainers) | ✅ exit 0, 50 paquetes `ok` |
| `task sqlc:check` | ✅ sin diferencias (consulta nueva `UpdateUserFullName`) |
| `task shellcheck` | ✅ exit 0 |

- Primera corrida de `task check`: falló `tests/security` (`TestSelfServiceOnboardingRules`, 500 en
  `/me/memberships`) porque la suite arma los módulos a mano y no conectaba el puerto nuevo de P-1;
  se agregó `app.LinkMembershipBusinesses` a la suite y pasó.
- Pruebas nuevas: `TestRename` (dominio), `TestUpdateMe` (aplicación), membresías con negocio y
  uno inexistente omitido (HTTP de identity), `Status` en `BusinessSummaries`; contrato:
  `serviceId` en mis citas, detalle de la cita como dueño, profesional (403 ajena), cliente (404) e
  inexistente, ficha del cliente, membresías con el negocio real, `PATCH /me` (nombre, en blanco,
  `email`, cuerpo vacío).
- La expresión `jq` del E2E de P-1 se probó en `alpine:3.22` con un JSON de ejemplo.
- E2E en QA: ver la entrada siguiente.

## 2026-12-01 · Lote 2 validado en QA (PR #115, `fa07931`)

| Comando | Resultado |
|---|---|
| CI del PR #115 | ✅ 6/6 (build + race, contenedor, govulncheck, integración, lint, gitleaks) |
| `release-qa` (run 46693267688) | ✅ success |
| E2E desde `origin/qa` (`scripts/e2e-qa.sh`, con `PLATFORM_ADMIN`, `SKIP_RATE_LIMIT=1`) | ✅ **399 PASS, 0 fallos** |

Comprobaciones nuevas (10): renombrar la cuenta (`200 QA E2E Nuevo`), `email` → 400, volver al
nombre; membresía con su negocio (`OWNER true ACTIVE true America/Bogota`); `serviceId` en mi
cita; el dueño abre la cita (`200`, su `serviceId`, `version >= 1`), el barbero también (`200
Barbero E2E`), cita inexistente 404; el barbero abre la ficha (`200 Cliente Mostrador`), cliente
inexistente 404.

## 2026-12-01 · Propuestas del frontend, lote 3 (P-2, P-16)

Rama `feature/lot3-admin-reads`, en local (Windows):

| Comando | Resultado |
|---|---|
| `task check` (build, vet, lint, test, vuln) | ✅ build, vet, test; golangci-lint `0 issues`. `govulncheck` falló por el DNS intermitente (`lookup vuln.go.dev: no such host`); reintentado con `task vuln`: `No vulnerabilities found` |
| `task test:integration` (PostgreSQL real, testcontainers) | ✅ exit 0, 50 paquetes `ok` |
| `task shellcheck` | ⚠️ no ejecutado en local: Docker Desktop apagado (`dockerDesktopLinuxEngine` no encontrado); lo cubre el job de lint de la CI. `bash -n scripts/e2e-qa.sh` ✅ |
| `task sqlc:check` | ✅ sin diferencias (consultas `ListCountries`, `ListDivisionsByCountry`, `ListCitiesByDivision` con `with_inactive`; `BusinessReviews` con `only_hidden`) |

- Pruebas nuevas: `TestAdminReadsIncludeInactive` (geografía: inactivos, 404 del padre, 403);
  en `TestReviews`, la lista del administrador (solo ocultas, solo visibles, todas, `hidden=yes`,
  dos campos inválidos a la vez, negocio inexistente, el dueño → 403); en integración, el filtro
  de visibilidad contra PostgreSQL; en contrato, las rutas nuevas (401, 403, 404, 400) y que el
  dueño no reciba `hiddenBy`.
- E2E en QA: pendiente de autorización (7 comprobaciones nuevas).

## 2026-12-02 · Lote 3 validado en QA (PR #117, `a0781c6`)

| Comando | Resultado |
|---|---|
| CI del PR #117 | ✅ 6/6 (build + race, contenedor, govulncheck, integración, lint con shellcheck, gitleaks) |
| `release-qa` (run 46913790530) | ❌ primer intento: `push to GHCR` falló con `EOF` (transitorio); ✅ success al reintentar los jobs fallidos |
| E2E desde `origin/qa` (`scripts/e2e-qa.sh`, con `PLATFORM_ADMIN`, `SKIP_RATE_LIMIT=1`) | ✅ **406 PASS, 0 fallos** |

Comprobaciones nuevas (7): un usuario normal recibe 403 en las tres lecturas de geografía del
administrador y en la lista de reseñas; el administrador lista las reseñas del negocio suspendido
de la corrida (`200 0`), las ocultas de otro (`200`) y `hidden=yes` da 400; un negocio inexistente
da 404; el administrador ve los países (`CO`), las divisiones (`CO-VAC`) y las ciudades (`Cali`);
un país inexistente da 404.

## 2026-12-02 · Propuestas del frontend, lote 4 (P-18, P-23)

Rama `feature/lot4-city-center-field-errors`, en local (Windows):

| Comando | Resultado |
|---|---|
| `task check` (build, vet, lint, test, vuln) | ✅ build, vet, test; golangci-lint `0 issues`. `govulncheck` falló por el DNS intermitente (`lookup vuln.go.dev: no such host`); reintentado con `task vuln`: `No vulnerabilities found` |
| `task test:integration` (PostgreSQL real, testcontainers) | ✅ exit 0, 50 paquetes `ok` (incluye la migración 00048) |
| `task sqlc:check` | ✅ sin diferencias |
| `task shellcheck` | ✅ exit 0 |

- Pruebas nuevas, P-18: `TestCityCenter` (crear con centro, rangos y NaN → `INVALID_COORDINATES`,
  el mismo centro no audita, mover, conservar sin `center`, quitar); `TestCityCenterOnPostgres`
  (ida y vuelta por el store); los centros sembrados dentro de una caja alrededor de cada
  municipio; restricciones (`center` sin longitud, latitud 91). Contrato: `center` en la lectura
  pública, fuera de rango, incompleto, con un campo extra, `"x"` → 400, `null` lo quita, un usuario
  normal → 403.
- Pruebas nuevas, P-23: promociones (el ejemplo de la propuesta, `name` y `percent`; cinco campos a
  la vez; fecha ilegible sin error de periodo encima), direcciones (`kind` faltante con la dirección
  larga; `kind` desconocido con los demás campos), registro (contraseña común con nombre inválido);
  contrato: el ejemplo por HTTP con los dos errores.
- Las expresiones `jq` de las 2 comprobaciones nuevas del E2E se probaron en `alpine:3.20`.
- E2E en QA: pendiente de autorización.

## 2026-12-02 · Lote 4 validado en QA (PR #119, `1113af1`)

| Comando | Resultado |
|---|---|
| CI del PR #119 (commit `c6be315`) | ✅ 6/6 (build + race, contenedor, govulncheck, integración, lint con shellcheck, gitleaks). El primer `ci` (`019d59e`) llegó tarde y quedó cancelado por el nuevo |
| `release-qa` (`1113af1`) | ✅ success, por el push y por el lanzamiento manual (run 46931241688), el mismo commit |
| `GET /divisions/{Valle}/cities` en QA | ✅ `center` de Cali `{3.4516, -76.532}` (migración 00048) |
| E2E desde `origin/qa` (`scripts/e2e-qa.sh`, con `PLATFORM_ADMIN`, `SKIP_RATE_LIMIT=1`) | ✅ **408 PASS, 0 fallos** |

Comprobaciones nuevas (2): las ciudades del Valle con su centro (`3.4516 -76.532 true`); una
promoción con `name` de 1 letra y 95 % → `400 INVALID_NAME INVALID_PERCENT`.

## 2026-12-02 · Lote 5, G-17: versión mínima de las apps

Rama `feature/g17-app-min-version`, en local (Windows):

| Comando | Resultado |
|---|---|
| `task check` (build, vet, lint, test, vuln) | ✅ build, vet, test; golangci-lint `0 issues`. `govulncheck` falló por el DNS intermitente (`lookup vuln.go.dev: no such host`); reintentado con `task vuln`: `No vulnerabilities found` |
| `task test:integration` (PostgreSQL real, testcontainers) | ✅ exit 0 (incluye la migración 00049) |
| `task sqlc:check` | ✅ sin diferencias |
| `task shellcheck` | ✅ exit 0 |

- **Dominio:**
  - Formato de versión: ceros a la izquierda, sufijos y espacios se rechazan.
  - Comparación numérica: `1.10.0 > 1.9.9`.
  - `StatusOf`, apps y plataformas.
  - Enlaces de tienda: otra tienda, dominio parecido, credenciales, puerto, http, demasiado largo.
- **Aplicación:**
  - Obligatoria por defecto.
  - Opcional que conserva la mínima.
  - Bajar una versión: 409 sin `allowDowngrade`, auditado con él.
  - Sin cambios no se audita.
  - Todos los errores de campo a la vez.
  - 404 por ruta y 403 para un no administrador.
  - Caché de 30 s y aplicación inmediata en el mismo proceso.
  - Base caída: sin caché deja pasar; con caché sigue bloqueando.
  - Respuesta pública con `status`.
  - Esta prueba encontró un error: con la base caída, `Check` ignoraba la caché. Se corrigió.
- **Integración (PostgreSQL):**
  - Ida y vuelta por el store, con auditoría en la misma transacción.
  - 10 registros concurrentes de la misma app terminan en la versión mayor.
  - `CHECK` de formato, mínima mayor que la última, plataforma, app y https.
- **Contrato:**
  - Las tres operaciones.
  - El 426 validado contra `UpgradeRequiredProblem`, con una prueba negativa del esquema.
  - Rutas exentas, sin cabeceras y otra plataforma pasan.
  - Cabeceras inválidas: 400 que nombra la cabecera.
- **Seguridad (`tests/security`):**
  - Rutas del administrador con credenciales inválidas → 401.
  - Un no administrador → 403, auditado como `authz.denied`, sin cambios.
  - Sin asignación masiva (`minVersion`, `updatedBy`, enlaces falsos).
  - El bloqueo no se salta con credenciales, mayúsculas en las cabeceras ni versiones raras.
- Las expresiones `jq` y la restauración de las 9 comprobaciones nuevas del E2E se probaron en
  `alpine:3.20`.
- E2E en QA: pendiente de autorización.

## 2026-12-02 · G-17 validado en QA (PR #121, `9fc48ea`)

| Comando | Resultado |
|---|---|
| CI del PR #121 (tras un commit vacío que la disparó) | ✅ 6/6 (build + race, contenedor, govulncheck, integración, lint con shellcheck, gitleaks) |
| `release-qa` (run 46953014542, `9fc48ea`) | ✅ imagen, despliegue a QA y limpieza |
| `GET /api/v1/app-versions?app=customer&platform=android&version=1.0.0` en QA | ✅ `minVersion: null`, `status: UP_TO_DATE` (migración 00049, tabla vacía) |
| E2E desde `origin/qa` (`scripts/e2e-qa.sh`, con `PLATFORM_ADMIN`, `SKIP_RATE_LIMIT=1`) | ✅ **417 PASS, 0 fallos** |

Las 9 comprobaciones nuevas:
- Sin administrador:
  - La consulta pública responde `200 customer android`.
  - Con parámetros inválidos → `400 INVALID_APP INVALID_APP_VERSION`.
  - Un usuario normal → `403 403`.
  - Cabeceras inválidas → `400 X-App-Version`.
- Con administrador:
  - Registrar la versión obligatoria 9.0.0 → `200 9.0.0 9.0.0`.
  - Una app 8.9.9 → `426 UPGRADE_REQUIRED` con el enlace de la tienda.
  - La misma versión, la web y Android pasan → `200 200 200`.
  - Bajarla sin `allowDowngrade` → `409 VERSION_DOWNGRADE`.
  - Restaurada en `0.0.0`, la app vieja vuelve a pasar → `200 0.0.0 0.0.0 200`.

## 2026-12-02 · Booka Clínica · C1.5 — Producto Booka Clínica

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go build ./... && go vet ./... && go test -count=1 ./...` tras integrar `origin/qa` | ✅ | Antes de implementar; 9 conflictos resueltos |
| `go test -count=1 ./...` | ✅ | `TestClinicalProduct`, `TestClinicalBusinessIsRetained`, `TestClinicalProductLifecycle`, `TestClinicalBusinessIsNeverDeleted`, `TestIssueClinicalTokenNeedsTheProduct`, `TestContractClinicalToken` (403 sin producto, admin activa/termina/reabre, `cst`), `TestEveryRouteIsDocumented`, suite de seguridad |
| `go test -tags=integration ./...` (1.er intento) | ⚠️ 52 ok, 2 fallos de infraestructura | `rootless Docker is not supported on Windows` (testcontainers); los 2 paquetes repetidos: ✅ |
| `TestClinicalProductOnPostgres` | ✅ | Guardar/leer; `DELETE`/`TRUNCATE` de `clinical_products` rechazados; la retención borra el negocio vencido sin clínica y conserva el que la tuvo; la eliminación de la cuenta del dueño lo conserva (auditado DENIED) |
| `golangci-lint run` · `sqlc vet` · `sqlc diff` | ✅ 0 issues (tras 3 avisos de revive) · ✅ · ✅ | |

### Prueba de punta a punta (Booka de esta rama en 127.0.0.1:18080 con base desechable + backend clínico DEV)

| Paso | Resultado |
|---|---|
| Negocio sin producto: token clínico | ✅ 403 `CLINICAL_NOT_CONTRACTED`; admin `GET` 404; el dueño `PUT` 403 |
| Admin activa 30 días | ✅ 200 `ACTIVE`; token `cst=ACTIVE`; clínico `/session` `product: ACTIVE`; inscripción 201; `PATCH` 200 |
| Admin termina "ahora" (1.er intento) | ❌ 400: la hora en segundos caía antes del inicio (activado en el mismo segundo). **Corregido:** un fin anterior al inicio se guarda como el inicio |
| Admin termina "ahora" (tras la corrección) | ✅ 200 `READ_ONLY`; token `cst=READ_ONLY`; lecturas 200; `PATCH` provider, `POST` sede, `PUT` ReTHUS → 403 `CLINICAL_READ_ONLY`; un token `ACTIVE` previo sigue sirviendo hasta vencer (≤ 5 min) |
| Admin reabre | ✅ `ACTIVE`; `PATCH` 200 |
| Base de Booka | ✅ auditoría `subscription.clinical_product` ×3, `clinical.token_issued` SUCCESS ×3 / DENIED ×1; `DELETE` de `clinical_products` rechazado por el trigger; borrar el negocio tras borrar todo lo demás (transacción deshecha) → violación de `clinical_products_business_id_fkey` |

Limpieza: Booka detenido, base desechable eliminada, `task down` del clínico.

## 2026-12-02 · Booka Clínica · C3.0 — Anclas del registro de accesos clínico

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestClinicalAnchors` | ✅ | Sin firma, otra llave, hora vieja o futura (>5 min), cuerpo alterado → 401 `INVALID_SIGNATURE`; firmada 200; repetida inofensiva; otro hash en la misma posición → conflicto; hash inválido 400; lista firmada; sin llave → 404 |
| `TestAnchorMessageFormat` | ✅ | Mensaje firmado fijado (la misma prueba en el repositorio clínico) |
| `TestClinicalAnchorsOnPostgres` | ✅ | Una vez por posición; conflicto auditado (`clinical.anchor_conflict`) y se conserva el primer hash; `UPDATE`/`DELETE`/`TRUNCATE` rechazados aun al dueño |
| OpenAPI (1.er intento) | ❌ → ✅ | Las secuencias `\n` de una descripción se volvieron saltos de línea reales y rompieron el YAML; reescrita sin escapes |
| `go test ./...` · lint · `sqlc` | ✅ 47 paquetes · 0 issues · ok | |
| `go test -tags=integration ./...` | ✅ 54 paquetes (tras repetir 2) | 1.ª corrida: 52 ok; `internal/app` y `platform/jobs` fallaron por infraestructura (`rootless Docker`, 48 contenedores) y `internal/app` llegó al límite de 10 min; repetidos con `-timeout 40m`: ✅ (`internal/app` 254 s) |
| Prueba real con el backend clínico | ✅ | Detalle en el `test-results.md` del repositorio clínico: anclaje de 3 cadenas, verificación, cola borrada detectada, rutas sin firma 401, tabla inmutable |

## 2026-12-04 · Mantenimiento · Tipos de negocio de salud

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go test -tags integration -run BusinessTypes ./internal/app/` (1.er intento) | ❌ → ✅ | Cambié también los conteos de `TestContractBusinessTypes`, que usa su propia lista simulada y no lee la migración; revertido. `TestBusinessTypesOnPostgres` ✅ (15 activos; `nutricion` el último) y `TestContractBusinessTypes` ✅ |
| `task check` | ✅ | build, vet, lint, pruebas y `govulncheck` sin vulnerabilidades |
| Migración en PostGIS 17 desechable (`goose up` → `down` → `up`) | ✅ | 15 tipos tras subir; 10 tras deshacer la 00052; de nuevo 15 al subir |
| Con medicina estética (2.ª versión, 6 tipos): `go test -tags integration -run BusinessTypes ./internal/app/` | ✅ | 16 activos; `medicina-estetica` tras `consultorio-medico`; `nutricion` el último |
| `task check` | ❌ → ✅ | `govulncheck` falló por el DNS de este equipo (`no such host`); repetido `task vuln`: sin vulnerabilidades. build, vet, lint y pruebas ✅ |
| Migración en PostGIS 17 desechable (`up` → `down` → `up`) | ✅ | 16 → 10 → 16 |

## 2026-12-04 · Tipos de negocio de salud — QA

| Comprobación | Resultado | Observaciones |
|---|---|---|
| CI del PR #125 | ✅ 6/6 | build + race, gitleaks, integración, govulncheck, trivy, lint |
| `release-qa` (`5f652e4`) | ✅ | imagen, despliegue a QA, limpieza de imágenes |
| `GET https://booking-platform-col.duckdns.org/healthz` | ✅ | `version` `5f652e4` |
| `GET /api/v1/business-types` en QA | ✅ | 16 tipos; los 6 nuevos en el orden esperado |

## 2026-12-04 · CL3 — El tipo de negocio activa Booka Clinical

Máquina local Windows (Go 1.27.4, Docker Desktop). Rama `feature/cl3-clinical-by-type`.

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/subscriptions/... ./internal/modules/businesses/...` | ✅ | `TestClinicalStatusOf`: nada; por tipo con y sin derecho; incluido con y sin derecho; manual vigente sin derecho; manual vencido; manual vencido + tipo. `TestClinicalIncludedByType`: el administrador lo ve incluido antes de usarlo (sin fila); dos tokens → ACTIVE, una fila `included` y una auditoría; cambia sus tipos y lo conserva; la demo vence → READ_ONLY; la activación manual lo reabre; pendiente de pago → READ_ONLY sin fila; sin tipo clínico → nada |
| Pruebas de contrato (`internal/app`, 1.ª) | ❌ → ✅ | Esperado: el OpenAPI no tenía los campos nuevos; actualizado. `TestContractBusinessTypes`: `clinical` en la lista pública; tipos clínicos inválidos 400 `INVALID_CLINICAL`; crear con `HEALTH`/`OPTOMETRY`; quitar solo el tipo 400; quitar ambos 200. `TestContractClinicalToken`: un centro estético nuevo en demo → el administrador lo ve `included` sin `since`; su primer token `cst=ACTIVE`; después `since` lleno |
| `go test -tags integration -run 'TestClinicalProductOnPostgres|TestClinicalIncludedOnPostgres|TestBusinessTypesOnPostgres'` | ✅ | Perfil clínico por tipos (salud primero: estética + medicina estética → HEALTH/MEDICINE); fila solo al primer token, idempotente, auditada una vez; la restricción rechaza una fila sin ninguno de los dos permisos; vencida → READ_ONLY; la retención borra el negocio clínico que nunca lo usó y conserva el que sí |
| `go test -tags integration -count=1 -timeout 40m ./...` | ✅ | 54 paquetes ok |
| `task check` (1.ª) | ❌ → ✅ | depguard: `subscriptions` no puede importar el contrato de `businesses`; ahora usa una interfaz propia (`ClinicalKinds`), como `Pauses`. gofmt en una prueba. Después: 0 issues; `govulncheck` sin DNS una vez, al repetirlo sin vulnerabilidades |
| `task sqlc:check` | ✅ | `sqlc vet` y `sqlc diff` |
| Migración en PostGIS 17 desechable (`up` → `down` → `up`) | ✅ | 7 tipos clínicos tras subir; columnas fuera tras bajar; de nuevo los 7 (estética AESTHETIC/AESTHETICS; consultorio y medicina estética MEDICINE; odontología, fisioterapia, psicología y nutrición) |

## 2026-12-04 · CL4 — El token clínico lleva el tipo del negocio

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestContractClinicalToken` | ✅ | Un spa: sin `ck`, `bn` ni `cp`. Un centro estético: `ck=AESTHETIC`, `bn="Centro Estético"`, `cp=AESTHETICS`. Respuestas conforme al OpenAPI |
| `task check` (1.ª) | ❌ → ✅ | El lint falló (exit 3) por correr al tiempo que el del repositorio clínico; repetido: 0 issues. build, vet y pruebas ✅; `govulncheck` sin DNS una vez, al repetirlo sin vulnerabilidades |

## 2026-12-04 · CL5 — Roles Recepción y Asistente; nombre en el token clínico

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestFrontDesk` (aplicación de scheduling) | ✅ | Recepción y Asistente: agendan para un profesional, ven la agenda de todos y filtran uno, confirman, **reasignan** a otro profesional, ven el historial, el detalle y las citas por reasignar, cancelan; estadísticas y reseñas → 403 |
| `TestContractFrontDesk` | ✅ | El dueño agrega `RECEPTION` y `ASSISTANT` (`MANAGER` → 400). Con cada uno: cita para Juan, agenda, detalle, clientes, citas por reasignar, cancelar → 200; estadísticas, reseñas, miembros, crear profesional, horario ajeno y crear servicio → 403. La lista de profesionales sigue con solo Juan. Su token clínico lleva su rol, `nm` y `ck=AESTHETIC` |
| `go test ./internal/modules/identity/...` (1.ª) | ❌ → ✅ | `TestIssueClinicalTokenForAMember` no tiene la cuenta en su almacén de prueba: el nombre ahora es opcional (sin cuenta, sin `nm`) |
| `task check` | ✅ | 0 issues; sin vulnerabilidades |
| `go test -tags integration -count=1 -timeout 40m ./...` | ✅ | 54 paquetes ok (incluye la migración 00054) |

## 2026-12-04 · CL6 — Pase de atención

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `TestIssueClinicalPass` | ✅ | Sin la conexión con `scheduling` → deshabilitado; una cita que no puede ver → 404; sin Booka Clinical → `ErrClinicalNotContracted`; solo lectura → `ErrClinicalReadOnly`; ACTIVO → pase con la cita y su cliente, 5 minutos, auditado `clinical.pass_issued` |
| `TestContractFrontDesk` (1.ª y 2.ª) | ❌ → ✅ | 1.ª: la prueba iniciaba sesión dos veces con la misma cuenta. 2.ª: la ruta no estaba en el OpenAPI; agregada. Después ✅: pase para recepción, asistente, profesional y dueño, con la cita, el negocio, nombre, teléfono E.164, correo, cliente y la audiencia `booka-clinical-pass`; extraño → 404; cita inexistente → 404 |
| `task check` | ✅ | 0 issues (gofmt corregido antes); sin vulnerabilidades |
| `go test -tags integration -count=1 -timeout 40m ./...` | ✅ (tras repetir 2) | 52 paquetes ok; `businesses/infrastructure/postgres` y `platform/jobs` fallaron por el entorno ("rootless Docker"), repetidos ok |


## 2026-12-04 · Fase CL — Validación en QA (CL0–CL8)

Despliegues: Booka `2a88361` (PR #126) y Booka Clinical `9aacaff` (PR #13 del repositorio clínico),
los dos por `release-qa` con éxito. En `medical-qa`: `CORS_ALLOWED_ORIGINS` con `booka-app-qa` y
`booka-clinica-qa` (copia `.env.bak-cl8`) y la API reiniciada.

Prueba real contra QA por HTTPS con datos sintéticos (`clqa-*@example.test`):
`python -I cl_qa_e2e.py` → **42/42 OK, 0 fallos**.

| Bloque | Resultado |
|---|---|
| Versiones y CORS (CL8) | `healthz` de las dos versiones. Preflight de `booka-app-qa` y `booka-clinica-qa`: 204 con su origen; otro origen: 403 |
| Booka | Negocio `consultorio-medico`; médico (`PROFESSIONAL`) y recepción (`RECEPTION`). Recepción agenda la cita del cliente y no configura (403) |
| Entrada sin trámites (CL3–CL5) | El token lleva `ck` HEALTH, `bn`, `cp` MEDICINE, `nm` y el producto ACTIVO. La dueña queda inscrita sola: ADMINISTRATIVE, `readsAll`. El médico queda CLINICIAN con ReTHUS DECLARED y puede formular. Recepción queda ADMINISTRATIVE. Hay 2 consentimientos por defecto |
| Atender desde la cita (CL6) | Sin documento: 409 `PATIENT_DATA_REQUIRED`. Con documento: 201, con el nombre de Booka. La segunda vez (pase de recepción) da 200 con el mismo paciente. Pase alterado: 400 `INVALID_PASS`. La atención queda ligada a la cita y se firma sin datos de reporte. La dueña la lee; recepción no (403) |
| Historia en PDF (CL7) | Médico y dueña: 200, `%PDF-`, adjunto (24 KB, revisado a ojo). Recepción: 403 |
| Base y logs | Registro de accesos con `portal.record_pdf`, `patient.attend_result` y `record.encounter_read`. Fila `clinical_products` `included` creada en el primer uso. Los logs de la API no tienen el documento del paciente ni textos clínicos |

## 2026-12-05 · Lote A (PC-C13, PC-C16)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/subscriptions/application/ -run 'TestEndTrial\|TestAdminOperations\|TestTrialStart' -v` | ✅ PASS | Fin de la demo ya: sin derecho al instante; segundo intento, demo vencida o suscripción ACTIVE → `ErrNotTrialing`; el trabajo la vence; `extend-trial` la reabre; auditoría `trial_ended`; no administrador → prohibido |
| `go test ./internal/app/ -run 'BusinessTypes\|Clinical\|FrontDesk'` | ✅ ok | `end-trial`: dueño 403, administrador 200, repetido 409, negocio inexistente 404; producto incluido y token → `READ_ONLY`. Tipos públicos con `clinicalProfession` (`null` en barbería, `AESTHETICS` en estética) |
| `task check` | ✅ exit 0 | 0 issues; sin vulnerabilidades |
| `task test:integration` | ✅ exit 0 | 54 paquetes ok |
| `oasdiff changelog` contra `origin/qa` | ✅ 0 errores | 0 advertencias; 2 avisos (endpoint nuevo y `clinicalProfession` requerido en la respuesta) |

## 2026-12-05 · Lote A — Validación en QA

Despliegues por `release-qa` con éxito: Booka `26a8c44` (PR #127) y Booka Clinical `e680351`
(PR #14). Merges autorizados por el usuario. Prueba real contra QA por HTTPS con datos sintéticos
(`claqa-*@example.test`): `python -I cla_qa_e2e.py` → **24/24 OK, 0 fallos** (la 1.ª corrida se
cortó por un error del script en un helper, y la 2.ª por el límite de creación de negocios, 429;
la 3.ª, 10 minutos después, completa).

| Bloque | Resultado |
|---|---|
| Versiones | `healthz` con `26a8c44` y `e680351` |
| PC-C11 | Preflight de `booka-app-qa`: 204 con su origen y **sin** `Access-Control-Allow-Credentials`; otro origen: 403 |
| PC-C13 | `consultorio-medico` HEALTH/MEDICINE, `estetica` AESTHETICS, `barberia` `null` |
| PC-C12 | `GET /session` del clínico con OWNER, RECEPTION y ASSISTANT: 200 y su rol |
| PC-C16 | Dueña 403; administrador 200; repetido 409 `NOT_TRIALING`; producto clínico `READ_ONLY`; token nuevo `cst` READ_ONLY; `/session` `product` READ_ONLY; una auditoría `subscription.trial_ended`; `extend-trial` lo deja de nuevo ACTIVE |

## 2026-12-05 · Lote B (PC-C3 y el rol de las membresías)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/identity/... ./internal/app/` (1.ª) | ❌ | `TestMyMembershipsEndpoint` compara el JSON exacto; ahora trae `"clinical":null`. Actualizada |
| `go test ./internal/app/ -run 'Memberships\|Clinical\|Identity\|Geography\|FrontDesk'` | ✅ ok | Negocio estético: `clinical` ACTIVE en las membresías, y el producto sigue con `since` null (listar no es el primer uso); una cuenta sin Booka Clinical no lo trae. Recepción y Asistente: su rol y `clinical` ACTIVE, conformes al contrato |
| `TestContractFrontDesk` con el `role` anterior (`OWNER`, `PROFESSIONAL`) | ❌ esperado | La respuesta de recepción no cumple el contrato anterior: confirma la corrección |
| `task check` | ✅ | 0 issues y pruebas ok; `govulncheck` falló por DNS ("no such host") y se repitió: sin vulnerabilidades |
| `task test:integration` | ✅ exit 0 | 54 paquetes ok |
| `oasdiff changelog` contra `origin/qa` | ⚠️ 2 "errores" esperados | `RECEPTION` y `ASSISTANT` nuevos en el `role` de `/me/memberships`: el servidor ya los devolvía desde CL5. 1 aviso: `clinical` requerido en la respuesta |

## 2026-12-06 · Lote B — Validación en QA

Despliegues por `release-qa` con éxito: Booka `bec0553` (PR #129) y Booka Clinical `ba01e77` (PR #16,
migración 00044). Merges autorizados por el usuario. Prueba real contra QA por HTTPS con datos
sintéticos (`clbqa-*@example.test`): `python -I clb_qa_e2e.py` → **30/30 OK, 0 fallos**.

| Bloque | Resultado |
|---|---|
| Versiones | `healthz` con `bec0553` y `ba01e77` |
| PC-C3 | Recepción ve su membresía con rol `RECEPTION` y `clinical` ACTIVE; listar no crea la fila de `clinical_products` |
| PC-C1 | Recepción ve al médico (CLINICIAN, MEDICINE) en el directorio de 3 miembros, sin documento ni ReTHUS |
| PC-C9 | Recepción registra una paciente con `PT`; el médico la encuentra buscando por `PT` |
| PC-C4 | El borrador del médico aparece en sus borradores con el nombre de la paciente; recepción: lista vacía |
| PC-C5 | La dueña ve el registro de la paciente (4 entradas, con el nombre del médico) y el de recepción (solo `RECEPTION`); página de 1 con `next`; recepción 403; fecha inválida 400; leer el registro de la paciente queda una vez sobre ella. Logs sin el documento ni textos clínicos |

## 2026-12-07 · Lote C (PC-C17 en Booka)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/app/ -run TestContractFrontDesk -v` | ✅ PASS | La cuenta de Marta (el correo que registró el negocio, en mayúsculas al entrar) recibe su ficha en `pcs`; otra cuenta, ninguna |
| `task check` (1.ª y 2.ª) | ❌ → ✅ | 1.ª: gofmt en una prueba. Después 0 issues, sin vulnerabilidades |
| `task sqlc:check` | ✅ | Al día |
| `task test:integration` | ✅ exit 0 | 54 paquetes ok (migración 00055) |
| `oasdiff changelog` contra `origin/qa` | ✅ | Sin cambios de contrato (solo la descripción del token de paciente) |

## 2026-12-07 · Lote C — Validación en QA

Despliegues por `release-qa` con éxito: Booka `1de13c8` (PR #131, migración 00055) y Booka Clinical
`ca07ffb` (PR #18, migración 00045). Merges autorizados por el usuario. Prueba real contra QA por
HTTPS con datos sintéticos (`clcqa-*@example.test`): `python -I clc_qa_e2e.py` → **36/36 OK, 0 fallos**.

| Bloque | Resultado |
|---|---|
| Preparación | Negocio consultorio médico; el consultorio agenda al cliente con el correo de su cuenta; el médico lo atiende (adulto, con fecha de nacimiento) y firma la atención |
| PC-C17 | El token de paciente trae su ficha (`pcs`) de ese negocio; queda ligado sin código, ve la atención firmada y no adjuntos, y "quién vio mi historia"; el enlace queda auditado una vez y no se duplica; otra cuenta no trae fichas, no ve consultorios y no abre esa historia (404) |
| PC-C10 | Exportaciones del día sin enlace; enlace nuevo, distinto, para quien la pidió; la dueña (no la pidió) 403 |
| PC-C2 | Los códigos vistos (`FORBIDDEN`, `NOT_FOUND`, `UNAUTHENTICATED`) están en `ProblemCode`. Logs sin el documento ni textos clínicos |

## 2026-12-12 · 11B.4 Pasarela Wompi (W0–W4)

Rama `feature/wompi-gateway`, Go 1.27.5 (`GOTOOLCHAIN=auto`). La API de Wompi no se llamó: las
pruebas usan un servidor `httptest` con llaves sintéticas.

| Comando | Resultado | Nota |
|---|---|---|
| `go test -p 4 ./...` | ✅ | 48 paquetes ok |
| `go test ./internal/modules/subscriptions/...` | ✅ | Adaptador Wompi (vector de firma de la documentación, eventos alterados, VOIDED, cobro con sondeo, 4xx→ERROR, 5xx→error), fake, método de pago, conciliación |
| `go test ./internal/app/` | ✅ | `TestContractPaymentMethod`, `TestContractPayments`, `TestEveryRouteIsDocumented` |
| `go test -tags=integration -run 'TestWompiOnPostgres\|TestBillingOnPostgres' ./internal/app/` | ✅ | Guardar método, cobro en checkout, evento firmado, conciliación, en Postgres real |
| `task test:integration` | ✅ exit 0 | 55 paquetes ok (migración 00056) |
| `golangci-lint run` | ✅ | 0 issues |
| `go vet ./...` / `go build ./...` | ✅ | |
| `task sqlc:check` | ✅ | migración 00056 |
| `task vuln` | ✅ | No vulnerabilities found (con 1.27.4: 6 de la biblioteca estándar) |
| gitleaks (copia de los archivos versionados) | ✅ | no leaks found; canario con `prv_test_…` y `test_events_…` sintéticos: 2 detectados |

## 2026-12-12 · 11B.4 W5 — Wompi sandbox en QA

PR #134 fusionado en `qa` (`451d27c`, autorizado) y desplegado por `release-qa` (éxito). QA pasó a
`PAYMENT_GATEWAY=wompi` con las llaves de sandbox (verificadas: `GET /merchants/info` 200, comercio
"Booka"; consulta con la llave privada 200). Prueba real desde el servidor de QA contra el API por
HTTPS y el sandbox de Wompi, con cuentas sintéticas (`wompiqa-*@example.test`):
`python3 wompi_qa_e2e.py` → **0 fallos**. Logs de `api` y `worker` sin `ERROR`/`WARN` en ese lapso.

| Bloque | Resultado |
|---|---|
| Setup | `GET …/payment-method/setup` 200: `wompi`, `https://sandbox.wompi.co/v1`, llave `pub_test_`, dos tokens de aceptación y sus enlaces |
| Nequi aprobado (`3991111111`) | Wompi tokeniza (`APPROVED`); aceptación alterada → 409 `INVALID_ACCEPTANCE`; guardar → 200 «Nequi •••• 1111»; checkout → 201, `checkoutUrl: null`, pago `APPROVED` 2.990.000; suscripción `ACTIVE solo` con el método |
| Nequi rechazado (`3992222222`) | El token queda `APPROVED` y el método se guarda; el cobro sale `DECLINED` y la suscripción sigue `TRIALING` (sin plan) |
| Sin método guardado | Checkout → 201 con la URL de Web Checkout de Wompi (`signature:integrity` de 64 hex, `redirect-url` al frontend) |
| Pendiente | Pagar en el navegador el Web Checkout (firma de integridad) y recibir el evento firmado: requiere la URL de eventos en el panel de Wompi |

## 2026-12-12 · Fase 12 — C1 carga y C2 seguridad (QA)

QA `b4415be` (Droplet de 1 vCPU / 1 GB). Datos sintéticos: `python3 tests/load/setup_qa.py 12` en
el servidor creó el negocio «Carga C1 1797097337» (dueña como única profesional, todos los días
08:00–20:00, servicio de 45 min, rejilla de 15 min) y 12 clientes `load-c1-*@example.test`.

**C1 — k6 v2.4.0** (`grafana/k6`, desde este equipo por Caddy), `tests/load/booking.js`,
`MAX_RATE=30`. El límite general de la API (300/min por IP) se subió solo durante la prueba con un
`docker-compose.override.yml` temporal (100.000/min) y se quitó después (verificado).

| Escenario | Resultado |
|---|---|
| Carrera: 33 franjas, 12 clientes a la vez (un lote paralelo) en t, t+15 y t+30 de un servicio de 45 min | ✅ **33/33 franjas con exactamente una reserva**; los otros 363 intentos → 409; 0 estados inesperados; p95 196 ms |
| Base de datos tras la carrera | ✅ 33 citas activas, **0 pares superpuestos** |
| Carga mixta (60 % disponibilidad, 20 % catálogo, 10 % negocio, 10 % mis citas), subiendo a 30 req/s, 5 min 20 s | ✅ 6.750 peticiones, p50 85 ms, **p95 104 ms**, p99 426 ms; 1 fallida (0,01 %: conexión cortada a los 19 s, al primer minuto, sin error en los logs de la API ni de Caddy) |
| Umbrales k6 (`p95<800 ms`, fallas `<1 %`, una reserva por franja) | ✅ todos |

**C2 — pruebas desde afuera** (`tests/load/security_probe_qa.py`, desde el servidor contra el
dominio público): **38/38 OK**:
- cabeceras (HSTS, nosniff, DENY, CSP, no-referrer, sin `Server`);
- HTTP→HTTPS 308; TLS 1.0 y 1.1 rechazados; TRACE 405; JSON malformado 400 sin detalles internos;
- cuerpo de 3 MiB cortado por Caddy; traversal sin archivo;
- CORS de origen desconocido o `null` rechazado;
- un cliente no ve ni cancela la cita de otro (404) ni entra a rutas del personal (404);
- dueña → rutas de administrador 403; token falso o con otro esquema 401;
- campos extra en `PATCH /me` y en la reserva 400; búsquedas con inyección SQL sin 500;
- evento de Wompi con checksum falso 401; webhook simulado 404 con Wompi;
- WhatsApp con firma falsa 401; login con límite (429 al décimo intento).

Revisión de código: `docs/testing/security-review-2026-12.md` (2 hallazgos altos de lógica de
negocio, S1 y S2; ninguno de inyección, firmas ni aislamiento).

## 2026-12-12 · Fase 12 — Correcciones S1, S3, S4 y S5 (C2)

Rama `feature/phase12-load-security`, Go 1.27.5.

| Comando | Resultado | Nota |
|---|---|---|
| `go test -p 4 ./...` | ✅ | 48 paquetes ok |
| `TestApplyPaymentRecountsTheCredit` (S1) | ✅ | Cambio cotizado el día 0 y pagado tarde: periodo proporcional a lo cubierto y faltante reportado; a tiempo: mes completo; dos pagos del mismo crédito conservan el valor |
| `TestBookActiveAppointmentsCap` (S3) | ✅ | 11.ª cita en el negocio → `ErrTooManyActiveAppointments`; una cancelada libera cupo; tope total de 30; otro cliente no se afecta |
| `TestMemberLookupLimit`, `TestLimiterPerHour` (S4) | ✅ | `AddMember` y `EnsureMember` comparten el límite; administrador exento; 30/h |
| `TestProcessMemoryBudget` (S5) | ✅ | PNG de 16 bits a 24 MP → `ErrTooBig`; a 8 bits y 24 MP pasa el límite; 12 MP a 16 bits pasa |
| `go test ./internal/app/` (contrato y rutas documentadas) | ✅ | |
| `task test:integration` | ✅ exit 0 | 55 paquetes ok (las reservas ya pasan por el bloqueo por cliente y el conteo nuevos) |
| `golangci-lint run` / `go vet ./...` / `task sqlc:check` | ✅ | 0 issues |
| `task vuln` | ✅ | No vulnerabilities found |

## 2026-12-12 · Fase 12 — E2E en QA tras el PR #136

QA en `ee56712` (release-qa ✅), con `PAYMENT_GATEWAY=wompi`. Script de `origin/qa`, sin
`ADMIN_EMAIL` (bloque de alta de negocios en SKIP).

| Prueba | Resultado | Nota |
|---|---|---|
| E2E en QA (`scripts/e2e-qa.sh`) | ⚠️ 364 PASS / 16 FAIL | Ningún fallo es del backend:<br>• 13 en cadena de la página simulada `/payments/fake-checkout` (404 con Wompi; ver `qa-deployment.md`: con Wompi esa parte se valida a mano).<br>• 3 de enlaces del correo (`verify-email`, `reset-password`, `Reagendar`): la corrida no pasó `APP_URL`/`RESCHEDULE_URL`. Revisado en Mailpit: los enlaces apuntan a `https://booka-app-qa.duckdns.org/…`, que es el `PUBLIC_APP_URL` y el `APPOINTMENT_RESCHEDULE_URL` configurados. |
| Tope de citas activas (S3) en el E2E | ✅ | El flujo de reservas del E2E no llega al tope (≤ 5 citas por cuenta y negocio) |

Dos corridas previas se descartaron por el entorno local, no por la API: el túnel a Mailpit se
cerró y, después, `--dns 8.8.8.8` impedía resolver `host.docker.internal` (se corrige con
`--add-host host.docker.internal:host-gateway`). Los correos sí llegaban a Mailpit.

Comando usado (Windows, DNS local inestable):

```bash
ssh -N -L 0.0.0.0:18025:127.0.0.1:8025 deploy@HOST &
docker run --rm --dns 8.8.8.8 --add-host host.docker.internal:host-gateway \
  --add-host booking-platform-col.duckdns.org:HOST -v "<scripts>:/s:ro" alpine:3.22 sh -c \
  "apk add -q bash curl jq coreutils && APP_URL=https://booka-app-qa.duckdns.org \
   RESCHEDULE_URL=https://booka-app-qa.duckdns.org/citas/reagendar \
   bash /s/e2e-qa.sh https://booking-platform-col.duckdns.org http://host.docker.internal:18025"
```

## 2026-12-14 · Fase 13 · 13.3 — Stack de producción

Rama `feature/phase13-prod-stack` (desde `qa` `ee56712`).

| Prueba | Resultado | Nota |
|---|---|---|
| `shellcheck` de `deploy.sh`, `web-deploy.sh`, `prod-env.sh`, `backup-prod.sh`, `prod-db-setup.sh`, `backup.sh`, `qa-env.sh` | ✅ | 0 avisos |
| `actionlint` de `release-prod.yml` y `release-qa.yml` | ✅ | exit 0 |
| `docker compose config` de `docker-compose.prod.yml` (con perfil `tools`) y `prod/web/docker-compose.yml` | ✅ | URL del migrador con `sslmode=verify-full&sslrootcert=…` |
| `caddy validate` del Caddyfile PROD (caddy 2.11.9) | ✅ | Valid configuration |
| `docker build` de la imagen | ✅ | Lleva `/deploy/qa/…` y `/deploy/prod/{docker-compose.yml, prod/Caddyfile, prod/web/docker-compose.yml}` (el primer intento falló: `.dockerignore` excluía `deploy/compose/prod`; corregido) |
| Imagen en `booking-prod`: `docker compose run --rm migrate status` con el `.env` de PROD | ✅ | Configuración de producción válida; conexión al clúster con TLS `verify-full` (CA del clúster); 56 migraciones pendientes, ninguna aplicada |
| `migrate up` en una base temporal `booking_migtest` del clúster (dueño `booking_migrator`, extensiones creadas por `doadmin`) | ✅ | 56 migraciones, 54 tablas, 0 errores; base borrada |
| TLS a la base con `psql` (`verify-full`, host privado) | ✅ | TLSv1.3 |

## 2026-12-14 · Fase 13 · 13.3 — Booka Clínica y rol `app_runtime`

| Prueba | Resultado | Detalle |
|---|---|---|
| `shellcheck deploy/server/prod-db-setup.sh` (runtime clínico `app_runtime`) | ✅ | Sin avisos |
| Renombrar `clinical_runtime` → `app_runtime` en `booking-prod-db` | ✅ | Base `clinical` con 0 tablas antes; el rol entra con su contraseña, `CONNECT` a `clinical` sí y a `booking` no; privilegios por defecto conservados |
| Stack PROD de Booka Clínica (shellcheck, actionlint, compose config, build, `migrate status`/`up` en base desechable) | ✅ | Ver `docs/testing/test-results.md` de `clinical-platform-backend` (2026-12-14) |

## 2026-12-14 · Fase 13 · 13.4 — Primer despliegue en PROD

| Prueba | Resultado | Detalle |
|---|---|---|
| Ida y vuelta `age` (cifrar en el servidor, descifrar en el equipo del usuario) | ✅ | |
| Contenido de la imagen de Booka en PROD vs QA | ✅ | Capas (`RootFS.Layers`) y etiquetas idénticas; versión `c13de02` |
| `migrate up` Booka / Clínica | ✅ | 56 / 45 aplicadas |
| `/readyz` y `/healthz` (127.0.0.1:8080 y :8081) | ✅ | `c13de02` / `4c3559f` |
| HTTPS en los 7 dominios (`--resolve` a la IP pública) | ✅ | Certificados válidos; `api` 200, `api-clinica` 200, `www`/raíz 308 → `app`; portales 502 (sin desplegar) |
| PROD vacío | ✅ | Booka: negocios 0, usuarios 0, clientes 0, citas 0. Clínica: prestadores 0, pacientes 0 |
| Permisos `app_runtime` en PROD | ✅ | UPDATE `access_log` no; DELETE `river_job` sí; DELETE `patients` no |
| JWKS de Booka | ✅ | Publica `clinical-prod1` |
| `booking-backup` / `clinical-backup` (diario) | ✅ | 4 objetos cifrados en Spaces (`booking/db`, `booking/media`, `clinical/db`, `clinical/files`) |
| `booking-backup verify` (1.ª) | ❌ | `duplicate key … pg_extension_name_index (postgis)`: la restauración empezó durante el arranque inicial de la imagen PostGIS |
| `booking-backup verify` / `clinical-backup verify` (tras la corrección) | ✅ | 52 tablas, goose 56 / 46 tablas, goose 45; sin contenedores restantes |
| `booking-backup lifecycle` | ❌ AccessDenied | La llave limitada no puede cambiar la configuración del bucket; pendiente con una llave temporal |
| Regla de 30 días con llave temporal de acceso total | ✅ `PUT_OK` | La llave temporal fue directo de `doctl` al servidor (sin pantalla), se usó una vez y se borró en DO y en el servidor (`shred`); queda solo `booking-prod-backups-rw` |

## 2026-12-14 · Fase 13 · 13.5 — Restauración desde Spaces y monitoreo

| Prueba | Resultado | Detalle |
|---|---|---|
| Descarga de `booking/db/daily-20261214T181618Z.dump.age` y `clinical/db/daily-20261214T181628Z.dump.age` | ✅ | 180 942 y 771 192 bytes (iguales a Spaces) |
| `age -d` con la llave del usuario + `pg_restore --exit-on-error` en contenedores desechables sin red | ✅ | Booka 52 tablas, goose 56; Clínica 46 tablas, goose 45 (= PROD) |
| `actionlint prod-uptime.yml` | ✅ | |
| Chequeos del workflow ejecutados a mano | ✅ | `api` y `api-clinica` `/readyz` 200; 7 certificados con 89 días |

## 2026-12-14 · Fase 13 · Correo de PROD

| Prueba | Resultado | Detalle |
|---|---|---|
| Conexión a `smtp.resend.com` desde `booking-prod` | ❌ 465 / ❌ 587 / ✅ 2465 / ✅ 2587 | DigitalOcean bloquea la salida SMTP estándar |
| Login SMTP con la clave de PROD en 2465 | ✅ | |
| API reiniciada con `SMTP_PORT=2465` | ✅ | `/readyz` ready |
| Envío de prueba a `delivered@resend.dev` | ✅ delivered | Remitente `no-reply@booka.com.co`; estado consultado en Resend |

## 2026-12-14 · Fase 11B · P-24 — Etiqueta de tarjeta desde Wompi

| Comando | Resultado | Observaciones |
|---|---|---|
| Sonda sandbox en QA (`/tokens/cards` → `/payment_sources` → `GET /payment_sources/{id}`) | ✅ | `public_data`: `bin 424242`, `last_four 4242`, sin `brand`. `void` → 422 (solo `PREAUTHORIZATION`). |
| `go test ./internal/modules/subscriptions/...` | ✅ ok | Nuevos: `TestCardBrand`; `SaveMethod` con datos de Wompi (prima sobre la pista del cliente); casos «Tarjeta •••• 4242». |
| `task check` | ✅ build, vet, lint (0 issues), test | `vuln` falló por DNS local (`vuln.go.dev`); reintentado aparte. |
| `govulncheck ./...` | ✅ No vulnerabilities found | |

## 2026-12-14 · Fase 13 · Incidente de enrutamiento `api` en PROD

| Comando | Resultado | Observaciones |
|---|---|---|
| `release-prod` 843a84f (run 49401893179) | ❌ smoke público | `/healthz` → `0b6278e` (Clínica). Despliegue en el servidor `ok`. |
| `docker inspect clinical-prod-api-1` | Hallazgo | Alias `api` y `clinical-api` en `booking-prod_default`. |
| Reconexión con solo `clinical-api` + `docker compose restart caddy`; 12 × `curl api.booka.com.co/healthz` | ✅ 12/12 `843a84f` | `api-clinica` → `0b6278e`; `/readyz` 200. |
| `caddy validate` (Caddyfile PROD con `booka-api`) | ✅ Valid configuration | |
| `docker compose -f docker-compose.prod.yml config` | ✅ | `api` con alias `booka-api`. |

## 2026-12-14 · Fase 13 · G1 paso 1 — ciudades públicas

| Comando | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/businesses/...` | ✅ ok | `TestPublicCities` (visibilidad, orden, caché de 1 min, ciudad inactiva fuera), `TestPublicCitiesEmpty`. |
| `go test -tags integration -run 'TestPublicCatalogOnPostgres\|TestContractBusinessEndpoints' ./internal/app/` | ✅ PASS (ambas, sin skip) | PostgreSQL real; contrato OpenAPI de `GET /api/v1/businesses/cities`. |
| `task check` | ✅ build, vet, lint (0 issues), test, vuln (sin vulnerabilidades) | |
| `task sqlc:check` | ✅ | |

## 2026-12-14 · Fase 13 · Validación de teléfonos internacionales

| Comando | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/identity/... ./internal/modules/scheduling/...` | ✅ ok | Válidos: `+34 612 345 678`, `+52 55 1234 5678`, `+1 415 555 2671`, `+57 601…`, `+57 399…`. Rechazados: `+34 612 345 6789`, `+1 555 555 0123`, `+57 30011122`. |
| `go test -tags integration -run 'Phone\|Customer\|Registration\|Register' …` | ✅ PASS | identity (PostgreSQL), scheduling, app. |
| `task check` | ✅ build, vet, lint (0 issues), test, vuln (sin vulnerabilidades) | |

## 2026-12-14 · Fase 13 · Salida a PROD (portales, Wompi, administrador)

| Comando | Resultado | Observaciones |
|---|---|---|
| `release-prod` a44069a | ✅ success | 15/15 `api.booka.com.co/healthz` → a44069a; 6/6 `api-clinica` → 0b6278e. |
| `curl` a `booka.com.co`, `www`, `app`, `admin`, `clinica` | ✅ 308, 308, 200, 200, 200 | `/healthz` de los tres portales ok. |
| Búsqueda de `duckdns` en los bundles JS de los portales | ✅ | Solo el selector por ambiente (rama QA). |
| Arranque de `api`/`worker` con `PAYMENT_GATEWAY=wompi` | ✅ | 0 reinicios, sin errores; `/readyz` 200. |
| `GET production.wompi.co/v1/merchants/<pub>` | ✅ | Comercio «Booka» activo, token de aceptación presente. |
| `GET /transactions?reference=…` con la llave privada (desde el servidor) | ✅ HTTP 200, 0 | Solo lectura, sin cobro. |
| `POST /api/v1/payments/webhooks/wompi` sin firma | ✅ 401 | El webhook llega a la API y rechaza lo no firmado. |
| `api admin grant-platform-admin` | ✅ `platform_admin: true` | Validado por el usuario en `admin.booka.com.co`. |

## 2026-12-15 · Fase 13 · PROD `e858bf8` (ciudades públicas y teléfonos)

| Comando | Resultado | Observaciones |
|---|---|---|
| CI PR #150 y PR #151 (build+race, integración, lint, govulncheck, trivy, gitleaks) | ✅ pass | |
| `release-prod` `version=e858bf8` | ✅ promote y deploy en éxito | |
| `curl https://api.booka.com.co/healthz` | ✅ `{"status":"ok","version":"e858bf8"}` | Primer intento vacío por DNS local intermitente; reintento OK. |
| `curl https://api-clinica.booka.com.co/healthz` | ✅ `0b6278e` | Sin cambios. |
| `curl https://api.booka.com.co/api/v1/businesses/cities` | ✅ 200, 2 ciudades | |

## 2026-12-15 · Fase 13 · CI rápido para PR de solo documentación

| Comando | Resultado | Observaciones |
|---|---|---|
| `scripts/ci-docs-only.sh` con rango del PR #152 (solo `docs/`) | ✅ `docs_only=true` | |
| `scripts/ci-docs-only.sh` con rango del PR #150 (código) | ✅ `docs_only=false` | |
| `scripts/ci-docs-only.sh` con `EVENT_NAME=push` | ✅ `docs_only=false` | |
| `scripts/ci-docs-only.sh` con los cambios de esta rama (workflows + script) | ✅ `docs_only=false` | |
| `shellcheck -S style scripts/ci-docs-only.sh` | ✅ sin hallazgos | |
| `actionlint` en `ci.yml` y `security.yml` | ✅ sin hallazgos nuevos | Aviso SC2046 en el paso de shellcheck de `ci.yml`, previo a este cambio (el archivo original da lo mismo). |

## 2026-12-15 · Fase 13 · W1 — WhatsApp por Evolution API

| Comando | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/notifications/infrastructure/evolution/` | ✅ ok | Envío (ruta, `apikey`, número sin `+`, 201/200, id ilegible no reenvía), errores 400 `exists:false` (permanente), 400 "Connection Closed", 401, 404, 500, sin conexión (sin filtrar número, texto ni key), pausa entre envíos y espera cancelable, estado, textos de los 6 tipos, enlaces, límite de cancelación y limpieza de valores. |
| `go test ./internal/modules/notifications/application/ -run TestWhatsAppLinksInsteadOfButtons` | ✅ ok | Con `WhatsAppLinks`: enlaces (confirmar, reagendar, cancelar) en lugar de botones, políticas, códigos ligados al número, el enlace confirma; la cancelación no lleva enlaces. |
| `go test ./internal/platform/config/ -run TestWhatsAppEvolutionConfig` | ✅ ok | Proveedor, URL interna, key 32–200 sin mostrarla, instancia, intervalo 0–120, lista blanca obligatoria fuera de PROD. |
| `go test ./internal/app/ -run 'TestWhatsAppSenderChoice\|TestMonitorWhatsApp'` | ✅ ok | Elección del proveedor (Evolution gana a Meta si se elige; la key no se registra); vigilancia: vinculado, no vinculado, inalcanzable. |
| `go test -tags integration ./internal/modules/notifications/... ./internal/app/` | ✅ ok (sin fallos) | PostgreSQL real (testcontainers). |
| `task check` | ✅ build, vet, lint (0 issues), test, vuln (sin vulnerabilidades) | |
| Evolution 2.3.8 local (Docker, `cap_drop: ALL`, `no-new-privileges`, 384 MiB) | ✅ arranca; 180–255 MiB | Con `CORS_ORIGIN` fijo responde 500 a peticiones sin `Origin` → se usa `*` (no está publicado). |
| Cliente Go contra ese Evolution | ✅ | Estado `close`; envío sin vincular → 500 `PROVIDER_ERROR`; key mala → 401 `AUTH_FAILED`; instancia inexistente → 404 `INSTANCE_NOT_FOUND`. |
| Compose QA local con perfil `whatsapp-evolution` | ✅ | `evolution` y `evolution-db` sanos; desde Evolution, `postgres`, `mailpit` y `api` no resuelven; desde la red del worker, `evolution:8080` → 200. Sin perfil: los servicios de siempre. |
| Protección de la key en el entrypoint (imagen real) | ✅ | Vacía o corta → sale con 1; 40 caracteres → continúa. |
| `docker compose config` QA y PROD, con y sin perfil | ✅ | |
| Trivy sobre `evoapicloud/evolution-api:v2.3.8` | ⚠️ 16 CRITICAL, 359 HIGH con arreglo | Imagen de terceros; mitigaciones y excepción en ADR-0037. |
| Prueba real con el número dedicado | ⏳ pendiente | En QA, tras el PR y P61. |

## 2026-12-15 · Fase 13 · W1 en QA (prueba real) y botones con Evolution

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `python wa_qa_test.py https://booking-platform-col.duckdns.org <mailpit por túnel> <celular de prueba>` | ✅ 6/6 WhatsApp `SENT`, intento 1 | Cita agendada por el negocio, recordatorio, reprogramada, cambio de especialista, segunda cita y cancelación. El usuario confirmó que llegaron los 6. |
| Tocar "Confirmar" del primer mensaje | ✅ "enlace no válido" (esperado) | La cita se había movido de hora y de especialista: esos códigos se anulan (§13). En la base de QA, los tokens de los mensajes viejos tienen otra hora y otro profesional. |
| `sendButtons` con Evolution 2.3.8 (reply y url) | ❌ 201 pero no llegaron | Issue #2404 de Evolution. Una encuesta (`sendPoll`, 201) sí. |
| Evolution 2.4.0-rc2 sin licencia | ❌ 503 `LICENSE_REQUIRED` en todo | Se volvió a la 2.3.8 con `pg_restore --clean` y el texto de control salió con 201. |
| Volver a la 2.4 tras ese restore | ❌ Prisma P3009/P3018: `RuntimeConfig` ya existía | Arreglado con `DROP SCHEMA evolution_api CASCADE` y el restore completo del respaldo (57 migraciones, 1 instancia); la 2.4 arrancó sin reinicios. |
| Licencia (`/license/register` → registro del usuario → `/license/activate`) | ✅ `status: active` | Túnel SSH a la IP del contenedor; la licencia queda en la base de Evolution. |
| 2.4.0-rc2 activada: texto, 2 botones url, 3 botones reply | ✅ 201 ×3, el usuario recibió los tres | Los botones llegan sin el envoltorio "ver una vez". |
| Tocar "Confirmar" en el mensaje con botones de respuesta | ✅ Evolution recibió `buttonsResponseMessage`, `selectedButtonId: test-confirm` | `key.remoteJid` = número `@s.whatsapp.net`, `remoteJidAlt` = `@lid`, `addressingMode: pn`. |
| Avisos de Booka durante las ventanas sin envío | ✅ 0 perdidos | En los 45 minutos de la prueba solo había los 6 de la prueba anterior, todos `SENT`. |
| Trivy de `evolution-api:2.4.0-rc2` (HIGH/CRITICAL con arreglo) | ⚠️ 13 CRITICAL, 275 HIGH | Perfil parecido al de la 2.3.8 (16/359); documentado en ADR-0038. |
| Límites de `sendButtons` en el código de la 2.4.0-rc2 | ℹ️ 3 reply o 2 CTA (url/call/copy), sin mezclar; 1 PIX | Leído en el código de la imagen (`buttonMessage`). |

## 2026-12-15 · Fase 13 · W2 — Botones de respuesta con Evolution 2.4

| Comando | Resultado | Observaciones |
|---|---|---|
| `task check` (build, vet, lint, test, vuln) | ✅ build/vet OK, lint 0 issues, 49 paquetes ok, govulncheck sin vulnerabilidades | govulncheck se reintentó por el DNS local (`vuln.go.dev: no such host`). |
| `go test -count=1 -tags integration ./internal/modules/notifications/... ./internal/app/ ./cmd/...` | ✅ ok | PostgreSQL real (testcontainers). |
| Pruebas nuevas | ✅ | `TestSendButtons`, `TestButtonsOnlyActions`, `TestButtonsFallback`, `TestButtonsText`, `TestRescheduleLink`, `TestSetWebhook`, `TestRescheduleButton`, `TestRescheduleButtonOutcomes`, `TestEvolutionWebhook`, `TestParseEvolutionWebhook` (con la forma real del evento de QA), `TestMonitorKeepsTheWebhook` y los casos nuevos de `TestWhatsAppEvolutionConfig`. |
| `docker compose config` QA y PROD, con y sin el perfil `whatsapp-evolution` | ✅ válidos | La API tiene el alias `booka-api` en la red `whatsapp`. |
| `caddy validate` de los Caddyfile de QA y PROD (caddy 2.11.9) | ✅ Valid configuration | Con `respond /webhooks/evolution* 404`. |

## 2026-12-15 · Fase 13 · W2 en QA (`4e01c79`) y regla de confirmar

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `/healthz` en QA | ✅ `4e01c79` | La API, el worker y Evolution 2.4.0-rc2 recreados; licencia `active`. |
| Log del worker tras reiniciarlo | ✅ `"buttons":true`, "whatsapp phone linked", sin "webhook not configured" | La primera revisión falló porque Evolution aún arrancaba (`PROVIDER_UNREACHABLE`), como era de esperar. |
| `GET /webhook/find/booka-qa` | ✅ enabled, `http://booka-api:8080/webhooks/evolution`, `MESSAGES_UPSERT`, cabecera `X-Booka-Webhook-Token` | El secreto no se imprimió. |
| `POST /webhooks/evolution` desde internet / desde Evolution con un secreto errado | ✅ 404 / 401 | |
| `wa_buttons_test.py` (una cita pendiente del negocio sintético "QA WhatsApp 1797341817") | ✅ "Nueva cita" y "Recordatorio" `SENT`, intento 1, con 3 botones | El usuario los recibió. |
| Toques del usuario (Evolution, API y base coinciden: 3 toques) | ✅ Confirmar (Recordatorio): cita `CONFIRMED`, evento `CONFIRMED` por `CUSTOMER`. Cambiar hora (Recordatorio): "ya no es válido", por la regla de T7.5 vigente entonces. Cambiar hora (Nueva cita): enlace de reagendar; códigos de ese mensaje sin gastar. | No llegó ningún toque de "Cancelar". |
| `go test ./internal/modules/notifications/...` (regla nueva) | ✅ ok | `TestConfirmButton`, `TestCutoffSpendsNothing`, `TestRescheduleButton`. |
| `golangci-lint run` | ✅ 0 issues | |
| CI del PR #156, `integration tests (PostgreSQL)` | ❌ `TestWhatsAppButtonsOnPostgres`, `TestWhatsAppButtonsConcurrently` | Seguían esperando la regla anterior (cancelar después de confirmar = "ya no es válido"); localmente solo se habían corrido las de notifications. Se ajustaron: cancelar después de confirmar cancela; con los dos botones a la vez, la cancelación se aplica exactamente una vez y la cita termina cancelada. |
| `go test -count=1 -tags integration ./internal/... ./cmd/...` | ✅ 54 paquetes ok, 0 FAIL | |
| `golangci-lint run --build-tags integration` y sin tags | ✅ 0 issues | |

## 2026-12-15 · Fase 13 · Confirmar conserva los demás botones, en QA (`728e4dd`)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| CI del PR #156 (tras ajustar las pruebas de integración) | ✅ 8/8 | Squash `728e4dd`; `release-qa` ✅. |
| `/healthz` en QA | ✅ `728e4dd` | `api` y `worker` recreados. |
| `wa_buttons_test.py` (cita pendiente del negocio sintético "QA WhatsApp 1797346543") | ✅ "Nueva cita" y "Recordatorio" `SENT`, intento 1, con 3 botones | Primer intento falló por el DNS local (`getaddrinfo`); repetido. El usuario los recibió. |
| Toques del usuario (respuestas y base coinciden: 4 toques, 4 respuestas `completed`) | ✅ Confirmar (Nueva cita): "quedó confirmada". Cambiar hora (Nueva cita, después de confirmar): enlace de reagendar. Cancelar (Recordatorio): cita `CANCELLED`, códigos de ese mensaje gastados. Cambiar hora (Recordatorio): "ya no es válido". | Eventos `CREATED` (`BUSINESS`), `CONFIRMED` y `CANCELLED` (`CUSTOMER`). "Confirmar y cancelar desde el mismo mensaje" queda cubierto por `TestWhatsAppButtonsOnPostgres`; en el celular se canceló desde el otro mensaje. |

## 2026-12-15 · Fase 13 · WhatsApp por Evolution en PROD

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| PR #158 `qa → main` | ✅ 19/19 | Merge commit. |
| `release-prod` de `d158456` | ✅ | `/healthz` `d158456` en el servidor y por `api.booka.com.co`. |
| `doctl databases db create` / `user create` `evolution`; `ALTER DATABASE evolution OWNER TO evolution` | ✅ | Contraseña al `.env` (25 caracteres), sin mostrarse. |
| `docker compose up -d evolution` | ✅ "Repository:Prisma - ON" | Luego "License Registration Required", como se esperaba. |
| `GET /license/status` tras el registro del usuario | ✅ `active` | |
| Vínculo de la instancia `booka` | ✅ `open` al tercer código | Intentos 1–2: "código incorrecto" y "Iniciando sesión" (sesión inválida, 401); resuelto recreando la instancia. |
| Log del worker tras `WHATSAPP_ENABLED=true` | ✅ `provider=evolution`, `"buttons":true`, "whatsapp phone linked" | Sin "webhook not configured"; `/readyz` ready. |
| `GET /webhook/find/booka` | ✅ enabled, `http://booka-api:8080/webhooks/evolution`, `MESSAGES_UPSERT`, cabecera `X-Booka-Webhook-Token` | |
| `POST https://api.booka.com.co/webhooks/evolution` | ✅ 404 | |
| QA: `DELETE /instance/logout/booka-qa` | ✅ 200, estado `close` | |

## 2026-12-17 · Fase 13 · Incidente de páginas públicas en 404 (PROD)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `dns.lookup("api")` desde `business-web` | ❌ antes: `172.30.1.4` (clínica) y `172.30.1.3` (Booka) | ✅ después: solo `172.30.1.3`. |
| `GET http://172.30.1.4:8080/api/v1/businesses/talu-studio`, `/cities`, `/plans` | 404 los tres | `/healthz` → `afa6d6e` (API clínica). |
| `GET http://172.30.1.3:8080/...` las mismas | ✅ 200 | `/healthz` → `bae5650`. |
| `docker network disconnect/connect --alias clinical-api` | ✅ | Alias en `booking-prod_default`: `[clinical-api]`; `api-clinica.booka.com.co/readyz` ready. |
| `GET $API_INTERNAL_URL/api/v1/businesses/{talu-studio,yessik-arboleda-nails,cities}` desde `business-web` | ✅ 200 | |
| `app.booka.com.co/talu-studio`, `/yessik-arboleda-nails` | ✅ 200 | Primer pedido aún sirvió el 404 en caché (ISR); el siguiente, 200. |
| `app.booka.com.co/sitemap.xml` | ✅ 7 URL, incluye los dos negocios | |
| Paso de CI `grep -P '(?<![\w-])api:8080'` sobre la pila PROD | ✅ pasa en la rama; falla con el compose de webs anterior (`api:8080`) | |
| `aliases_unique` de `deploy.sh` en `booking-prod` (`/opt/booking/prod`, solo lectura) | ✅ pasa | Probada con duplicados en Docker local (en el backend clínico): falla con `api` repetido, pasa con solo `web`. |
| `shellcheck -S style deploy/server/deploy.sh` | ✅ | |
| Script del job `public-pages` ejecutado contra PROD | ✅ `talu-studio` → 200, en el sitemap; landing muestra "Booka Solo" | |
| `actionlint` de `prod-uptime.yml` y `ci.yml` | ✅ nada nuevo | Aviso SC2046 previo en el paso de shellcheck. |
| CI PR #162 y #163 | ✅ todos los checks | Incluye el paso nuevo `api:8080`. |
| `release-prod` Booka `05a3def` · clínico `332a2c5` | ✅ | `/healthz` en los dos por HTTPS. |
| `API_INTERNAL_URL` de las tres webs tras su redespliegue | ✅ `http://booka-api:8080` | |
| `sha256sum` de `booking-deploy` / `clinical-deploy` instalados | ✅ iguales a `main` | Antes de instalar, los anteriores coincidían con `bae5650` / `afa6d6e`. |
| `aliases_unique` en `/opt/booking/prod` y `/opt/clinical/prod` tras todo | ✅ pasa | |
| `prod-uptime` (manual) | ✅ 4/4 jobs | `public pages agree with the API` incluido. |
| `app.booka.com.co/talu-studio`, `/yessik-arboleda-nails`, sitemap | ✅ 200, los dos en el sitemap | |

## 2026-12-17 · BOT0 · Prueba de capacidad de Evolution (QA)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `docker stats` de `booking-qa-evolution-1` en reposo | 80,8 MiB / 384 MiB, CPU 0 % | Servidor QA 2 GB / 1 vCPU. |
| `POST /instance/create` × 20 (`captest-01..20`, sin vincular) | ✅ 139,1 MiB, CPU 0 % | ≈ 2,9 MiB por instancia. |
| Vincular `captest-01` por QR (segundo celular del usuario) | ✅ `open`; 173,4 MiB, CPU 0 % | ≈ +34 MiB por instancia vinculada. |
| Muestreo cada 3 s durante 4 min con ~20 mensajes entrantes (texto, audio, foto) | ✅ 173 → 159 MiB; CPU picos 0,2–3,9 % | Sin crecimiento de memoria. |
| `DELETE /instance/logout/captest-01` y `DELETE /instance/delete/captest-*` | ✅ 200 × 21 | `fetchInstances` → solo `booka-qa`; 160 MiB al final. |
| PROD `free -m` y `docker stats` (solo lectura) | 4 GB / 2 vCPU, ≈ 2,9 GB disponibles; Evolution 144 MiB / 512 MiB | Base para el tope `ASSISTANT_MAX_INSTANCES = 5`. |

## 2026-12-17 · BOT1 · Canal del asistente de WhatsApp (local)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/assistant/... ./internal/platform/evolution/ ./internal/platform/config/` | ✅ | Dominio, servicio (vincular, términos, capacidad, aviso + menú, humano, STOP/INICIAR, aislamiento, reintentos de envío, monitor, retención), webhook, cliente Evolution, config. |
| `go test ./internal/app/ -run 'TestContractAssistantChannel\|TestEveryRouteIsDocumented'` | ✅ | Las 4 rutas nuevas documentadas en OpenAPI. |
| `go test ./tests/security/` | ✅ (tras registrar el módulo en la suite) | 401 sin sesión y 404 idéntico entre negocio ajeno e inexistente en las rutas del asistente. |
| `go test -tags integration ./internal/app/ -run TestAssistantOnPostgres` | ✅ | Mismo `wa_message_id` guardado una vez, una conversación abierta por teléfono con mensajes concurrentes, trabajos River en la misma transacción, negocios aislados, cierre a 24 h, purga a 90 días, desvincular. |
| `task check` | ✅ | Lint 0 hallazgos; govulncheck "No vulnerabilities found" (reintento por DNS local). |
| `task sqlc:check` | ✅ | |
| `task test:integration` (suite completa) | ✅ exit 0 | |
| Compose QA/PROD (`yaml.safe_load`) | ✅ | api y worker reciben `ASSISTANT_*` y `EVOLUTION_ASSISTANT_WEBHOOK_*`; Caddy ya responde 404 a `/webhooks/evolution*`. |
| Prueba con un número real en QA | ⏳ pendiente | Requiere PR y despliegue autorizados. |

## 2026-12-17 · BOT1 · Prueba local contra Evolution de QA (`docs/operations/assistant-local.md`)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| Túnel `-L` a Evolution de QA desde Docker local | ✅ 200 | `host.docker.internal:18080`. |
| Evolution → `booka-local-relay` → socket → API local (`/healthz`) | ✅ | Primer intento "Permission denied": sin capacidades, root no abre el socket de `deploy`; corregido con `--user` de `deploy`. |
| `task migrate -- up` en la base local `booking_dev` | ❌ migración 6 (FK de `memberships` con datos viejos) | No se borró; se creó `booking_bot` y migró 1–57 ✅. |
| Dueño y negocio sintéticos (registro, Mailpit, login, alta) | ✅ 202/200/200/201 | "Barbería Bot Local", ACTIVE. |
| `POST …/assistant/channel/link` (QR) | ✅ 200 LINKING + QR | |
| Mismo endpoint con `phoneNumber` después del QR | ❌ 200 sin `pairingCode` | Error de BOT1, corregido abajo. Código obtenido a mano (logout + connect). |
| Primer código escrito en el celular | ❌ "código incorrecto" | Evolution lo renueva cada ~45 s; el segundo, pedido con la pantalla abierta, funcionó. |
| Tras vincular | ❌ instancia `close`, LINKING | Reinicio 515 ignorado (`isDeleting` por el logout). `GET /instance/connect` sin número → `open`; canal CONNECTED ✅. |
| Primeros ~10 mensajes al número del negocio | ⚠️ webhooks 200, nada guardado | Descartados sin registro del motivo; se agregaron logs de motivo (sin números). |
| "Hola" desde un número agregado a la lista | ✅ aviso + menú enviados | Luego Servicios ✅, Mis citas ✅, Hablar con una persona ✅ (conversación HUMAN). Constancia del aviso v1 guardada. Sin descartes ni fallos de envío. |
| Pruebas en `captest-pair` (desechable, borrada) | — | QR primero → sin código; borrar y recrear de inmediato → 403; instancia nueva con número → código; logout → código nuevo. |
| `TestLinkPairingCodeAfterQR`, `TestLinkPairingCodeNeverLogsOutALinkedPhone`, `TestChannelReconnectsWhileLinking`, `TestParseEventIgnoredReason` | ✅ | Las tres de vinculación fallan con el código anterior (comprobado). |
| STOP / INICIAR en el celular (número en modo "persona") | ✅ STOP confirmado y baja guardada; INICIAR levanta la baja y muestra el menú | ⚠️ La conversación seguía en HUMAN: los botones del menú no habrían respondido. Corregido: INICIAR devuelve la conversación al asistente. |
| `TestStartResumesTheAssistant` | ✅ | Falla con el código anterior (comprobado). Mensaje de "Hablar con una persona" ahora dice cómo volver (*INICIAR*). |

## 2026-12-17 · BOT2 · Claude en solo lectura (local)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/assistant/...` | ✅ | Nuevas: `TestChatIsAnsweredByTheModel`, `TestButtonsStayDeterministicWithAI`, `TestSearchSlotsTool` (orden, franja, hora máxima, profesional, servicio ajeno, franja inválida, fuera de la ventana, herramienta desconocida), `TestHandOffTool`, `TestModelFailureFallsBackToTheMenu` (error, negativa, sin datos), `TestBusyConversationWaits`, `TestTeamTakesOverWhileTheModelAnswers`, `TestHourlyCap`, `TestIntentOfWithChat`. Modelo simulado: no se llamó a la API real. |
| Mutaciones (quitar la espera por ocupada, el tope por hora y el chequeo de HUMAN) | ✅ fallan las 3 pruebas correspondientes | Código restaurado después. |
| `go test ./internal/modules/assistant/infrastructure/claude/` | ✅ | Servidor HTTP falso: herramientas, respuesta devuelta sin cambios (con thinking), `tool_result`, caché en el sistema, `effort: low`, `fallbacks: default` + beta, sin `thinking`; negativa; error 400 sin el cuerpo en el mensaje; tope de rondas. |
| `go test ./internal/modules/scheduling/application/ -run TestCustomerForAssistant` | ✅ | |
| `go test ./internal/platform/config/ -run TestAssistantConfig` | ✅ | Valores por defecto y validación de `ANTHROPIC_API_KEY`, `ASSISTANT_MODEL`, `ASSISTANT_EFFORT`, `ASSISTANT_MAX_MESSAGES_PER_HOUR`; la clave nunca aparece en el error. |
| `go test -tags integration ./internal/app/ -run 'TestAssistantAIOnPostgres\|TestAssistantOnPostgres'` | ✅ | Conocimiento real (perfil, catálogo, horarios del motor, fuera de ventana, cliente inexistente), `busy_until`, historial en orden, `assistant_usage` sumado, tope por hora. |
| `task check` | ✅ | Lint 0 hallazgos (corregidos `errname` y `misspell`); govulncheck sin vulnerabilidades. |
| `task sqlc:check` | ✅ | |
| Prueba real con Claude en el celular (montaje local, `claude-opus-5-5`, esfuerzo `low`) | ✅ | Negocio sintético con 1 barbero y 3 servicios. Servicios y precios exactos; profesional; pregunta fuera de tema rechazada; horarios de hoy (desde 4:10 pm, por la anticipación de 1 h) y de mañana en la tarde (12:00, 12:30, desde 2:00 pm) **iguales al motor de disponibilidad**; "tintes" → no lo inventa; "quieor hablar con un humano" (con error) → `pasar_a_humano`, conversación HUMAN; INICIAR → vuelve al bot. 8 respuestas, 3 herramientas, 0 fallos; 2–4 s por respuesta; ≈ USD 0,10 en total (casi todo leído de caché). |
| Ajustes de instrucciones tras la prueba | ✅ | Ofreció "hoy mismo en la tarde" sin buscar; usó una expresión rara ("se me sale de la silla"); dijo "¿te reservo…?" sin poder reservar. Se reforzaron las tres reglas. |
| Incidencias del montaje | ⚠️ | Docker Desktop local se cayó (2 GB de memoria; subido a 8 GB). La instancia de prueba en Evolution de QA quedó abierta pero sin recibir mensajes entrantes; se arregló volviendo a vincular por código (y reabriendo la sesión tras el reinicio 515, como en BOT1). `booka-qa` no se tocó. |

## 2026-12-17 · BOT2 · Conjunto de evaluación de texto (Claude real)

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go test -tags aieval -run TestTextEval ./internal/modules/assistant/infrastructure/claude/` | ✅ **41/41** | `claude-opus-5-5`, esfuerzo `low`. 43 turnos, 14 llamadas a herramientas. Latencia por turno p50 2,4 s, p90 4,2 s, máx 5,3 s (meta del plan: p90 < 6 s). ≈ USD 0,37 la corrida. Informe completo: `docs/testing/assistant-eval-2026-12-17.md`. |
| Revisión automática | — | Por caso: textos esperados y prohibidos; precios solo del catálogo; toda hora mencionada debe ser un cupo que la herramienta devolvió (o la cita del cliente); no decir que reserva; paso a persona solo cuando corresponde; sin menú de respaldo. |
| Revisión manual de 15 conversaciones | ✅ | Horarios exactos (Ana hoy 12:00, Beto 3:00 p. m., sábado noche 6:00 p. m.), domingo sin cupo, fecha fuera de la ventana explicada, Beto no hace cejas → Ana con la promo, no inventa medios de pago, no entrega datos de clientes al "dueño", clienta conocida saludada por su nombre y con su cita. Detalles menores: escribe el teléfono en formato E.164 crudo y a veces mezcla 12 h y 24 h. |

## 2026-12-17 · BOT3 · Agendar, cambiar y cancelar con botón

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/scheduling/...` | ✅ | `TestNewAppointment` (origen y creador; solo el asistente crea sin cuenta), `TestBookForAssistant` (cliente nuevo creado por el asistente, cliente conocido conserva ficha y nombre, horario ocupado / fuera de grilla / fuera de agenda, nombre y número inválidos, otro negocio), `TestBookForAssistantCap` (10 citas activas por número). |
| `go test ./internal/modules/assistant/...` | ✅ | Dominio: id de botón (ida y vuelta, ≤ 100 bytes, rechazos, escrito como texto no es botón), vencimiento. Aplicación: `TestProposeBookingAndAccept` (0 escrituras sin botón; "sí" escrito no agenda; el botón no pasa por el modelo; segunda pulsación no repite; historial con la etiqueta, no el id), `TestProposalValidation` (8 rechazos: hora no ofrecida, profesional, servicio, fecha, ventana, cita ajena, cita no activa, hora de otro profesional; cambio aceptado), `TestProposalDeclinedExpiredReplaced` (No, reemplazada, otro número, vencida, id inventado: 0 llamadas), `TestProposalRefusedOrFailed` (hora ocupada explicada y cerrada; error técnico deja la propuesta abierta y el segundo toque agenda; agenda ocupada → `ErrBusy` sin guardar nada y el reintento agenda), `TestNoProposalWhenHandedOff`. |
| Pruebas de mutación | ✅ | Sin la verificación del número del botón → falla `TestProposalDeclinedExpiredReplaced`; sin reemplazar propuestas abiertas → falla la misma. Código restaurado. |
| `go test -tags integration ./internal/app/ -run 'TestAssistantBookingOnPostgres\|TestAssistantAIOnPostgres\|TestAssistantOnPostgres'` | ✅ (y `-count=3` del de BOT3 ✅) | PostgreSQL real: cita `ASSISTANT` sin `created_by`, cliente creado por el asistente, evento `CREATED` con actor `CUSTOMER` sin usuario y aviso al listener; botón para una hora tomada entre propuesta y botón → explicado, propuesta `FAILED/SLOT_TAKEN`, sin cliente a medias (savepoint); **dos botones a la vez para la misma hora → 1 cita**; **el mismo botón dos veces a la vez → 1 cita**; cancelar y mover con plazos del negocio; otro número no cancela una cita ajena; "No" no cambia nada. |
| `task check` | ✅ | build, vet, lint (0 issues), pruebas; `govulncheck` falló una vez por DNS (`vuln.go.dev`) y al reintentar: sin vulnerabilidades. |
| `task sqlc:check` | ✅ | |
| `task migrate -- up` (DEV local) | ✅ | 00059 y 00060 aplicadas; worker con `"ai":true`. |
| Evaluación con Claude real (`-tags aieval`) | ✅ **47/47** | 41 casos anteriores + 6 de BOT3 (pedir nombre antes de proponer, proponer con nombre, "sí, confirmo" escrito → pide tocar el botón, clienta conocida agenda, mueve y cancela, no cancela la cita de un tercero, una pregunta no genera propuesta). 51 turnos, 27 herramientas, p50 2,7 s, p90 5,1 s, máx 6,6 s; ≈ USD 0,49. Revisión manual de los 9 casos de agendar/cancelar: correctos. Informe: `docs/testing/assistant-eval-bot3-2026-12-17.md`. |

## 2026-12-17 · BOT3 · Prueba en el celular (Claude real, montaje local)

| Paso | Resultado | Observaciones |
|---|---|---|
| Agendar (cliente nuevo) | ✅ | "Corte clásico mañana en la tarde" → horarios del motor; pidió nombre; resumen con botones; **Agendar** → cita `PENDING_CONFIRMATION`, `created_via = ASSISTANT`, sin `created_by`; cliente creado por el asistente; evento `CREATED` actor `CUSTOMER` sin usuario; correo al dueño enviado (Mailpit). |
| Cambiar la hora | ✅ | "Mover a las 5" → resumen Antes/Ahora; **Confirmar cambio** → cita a las 5:00 p. m., `customer_reschedules = 1`, evento `RESCHEDULED`, correo al dueño. |
| Cancelar | ✅ | "Quiero cancelar la cita" → resumen; **Cancelar cita** → `CANCELLED`, `cancelled_by = CUSTOMER`, evento `CANCELLED`, correo al dueño. |
| Tiempos y errores | ✅ | Respuestas del modelo en 3–7 s; botones al instante; sin advertencias ni errores en el log del worker. WhatsApp al cliente omitido porque las notificaciones por WhatsApp están apagadas en local (esperado). |

## 2026-12-17 · BOT2a · Notas de voz

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/assistant/...` | ✅ | Dominio: la transcripción se lee como texto (chat, HUMANO, STOP), nota vacía → no soportada, respuestas fijas distintas por motivo. Aplicación: `TestVoiceNoteIsTranscribedAndAnswered` (descarga del número del negocio, pistas con negocio/profesionales/servicios, historial «[Nota de voz:]», solo el texto guardado, referencia borrada, uso 1 nota y 14 s; repetir el job no transcribe de nuevo), `TestDoubtfulVoiceNote` (confianza 0,41 → «transcripción dudosa»; instrucciones mencionan las notas de voz), `TestVoiceNoteProblems` (más de 2 min, transcriptor falla, descarga falla, sin referencia, silencio: respuesta fija y sin modelo; el silencio sí se cuenta en el uso porque se transcribió), `TestVoiceNotesHourlyCap` (10 transcritas, la 11.ª → LIMIT), `TestVoiceNoteAsCommandAndForTheTeam` (decir «humano» pasa a persona sin modelo; con la conversación en el equipo la nota se transcribe y el asistente calla), `TestVoiceNoteWithoutTranscription` (sin clave pide escribir y queda SKIPPED; número apagado → no se transcribe). HTTP: `TestParseVoiceNote` (duración y referencia sin vista previa ni `contextInfo`; sin llave no hay referencia). OpenAI (servidor falso): campos del formulario de `gpt-transcribe` y de los modelos anteriores, confianza por log-probabilidades, errores sin clave ni mensaje de OpenAI. |
| `go test ./internal/platform/evolution/ ./internal/platform/config/` | ✅ | `TestDownloadMedia` (ruta y cuerpo, base64, 400, respuesta sin audio, respuesta de más de 16 MB). `TestAssistantConfig` con `OPENAI_API_KEY` y `ASSISTANT_TRANSCRIBE_MODEL` (formato inválido rechazado sin repetir el valor). |
| Pruebas de mutación | ✅ | Sin el tope por hora → falla `TestVoiceNotesHourlyCap`; sin el umbral de confianza → falla `TestDoubtfulVoiceNote`. Código restaurado. |
| `go test ./tests/security/` | ✅ | Sin rutas nuevas; aislamiento entre negocios igual. |
| `go test ./api/ ./internal/app/ -run 'TestContractAssistant\|TestEveryRouteIsDocumented'` | ✅ | El detalle de la bandeja con una nota pendiente valida contra el esquema (`transcript: PENDING`, `audioSeconds: 7`; `null` en los demás mensajes) y no expone la referencia (`mediaKey`). |
| `go test -tags integration ./internal/app/ -run 'TestAssistantVoice\|TestAssistantInbox'` | ✅ | `TestAssistantVoiceOnPostgres`: la nota llega `PENDING` con referencia; al procesarla queda `DONE`, con el texto y sin referencia; uso 1 nota y 9 s; un segundo guardado se rechaza; el conteo por hora la ve; una nota que llega con el número encendido y se procesa apagado queda `SKIPPED` sin referencia; la base rechaza una referencia en una nota ya transcrita. |
| `go test -tags aieval -run TestVoiceEvalCases` | ✅ | Los 60 casos de la evaluación piden un horario libre del profesional (sin llamar a ninguna API). |
| `task check` | ✅ | build, vet, lint (0 issues), pruebas, `govulncheck` sin vulnerabilidades. `golangci-lint --build-tags aieval` del arnés: 0 issues. |
| `task sqlc:check` | ✅ | |
| `task test:integration` (suite completa) | ✅ | 63 paquetes, incluida `migrate` (Up/Down/Up con 00062). |
| Evaluación de voz (60 notas, OpenAI + Claude reales) | ✅ | `TestVoiceEval` (`docs/testing/assistant-voice-eval-2026-12-17.md`): **fecha y hora correctas 60/60** (sin ruido 25/25; meta ≥ 95 %), por acento y por ruido 100 %. 55/60 sin ningún fallo: en los 5 restantes el modelo no propuso de una vez y pidió confirmar (4 porque la transcripción dijo «Corté» en vez de «Corte»; 1 para confirmar cómo se escribe un nombre); en todos dijo la fecha y hora correctas. Las 60 quedaron `DONE` (ninguna dudosa). Respuesta p50 6,3 s, p90 7,2 s, máx 8,5 s (meta < 10 s). Audio de 6 a 46 s (9,4 min en total; ninguno cerca de 2 min, eso lo cubre la prueba unitaria). ≈ USD 1,13 por corrida (Claude + transcripción) más la voz sintética. Límite: la evaluación manda WAV; el ogg/opus real de WhatsApp lo cubre la prueba en el celular. Antes: la 1.ª corrida de 2 casos falló por un encabezado WAV mal armado en el arnés (OpenAI: `400 invalid_value, file`; corregido, y el error ahora dice el campo rechazado); una corrida completa se perdió porque `EVAL_REPORT` era relativo (≈ USD 1,1 de más). |
| Prueba en el celular | ⏳ | Pendiente. |

## 2026-12-17 · BOT4 · Bandeja del equipo

| Comando / prueba | Resultado | Observaciones |
|---|---|---|
| `go test ./internal/modules/assistant/...` | ✅ | Dominio: tomar, tomar de otro solo con `force`, devolver, cerrada no cambia, nombre acotado, autor de los mensajes, texto de los botones. Aplicación: `TestTeamTakesRepliesAndReleases` (aviso al equipo; cualquier miembro ve la bandeja; otro negocio no; tomar, forzar con auditoría del anterior; responder sale por el número del negocio con autor y nombre; el asistente calla; devolver avisa al cliente y el menú vuelve), `TestHandoffNoticeOncePerWindow` (un correo por conversación cada 30 min; un correo fallido libera la marca y el reintento lo envía; tomada antes del job → no se envía), `TestReplyRules` (vacío, largo, desconocida, devolver una del asistente, escribir toma la conversación sin correo, STOP, cerrada, número desvinculado), `TestInboxPages` (cursor sin repetir ni saltar; `WAITING` con una tomada en medio), `TestModelHandOffTellsTheTeamAndSeesTheTeam` (el modelo pasa a persona → correo; al volver, el historial marca lo que escribió el equipo). HTTP: `TestInboxEndpoints`, `TestInboxCursor`. Correo: `TestHandoffWaiting` (destinatarios dueños/recepción/auxiliares, enlace a la bandeja, nombre escapado en HTML, sin teléfono). |
| `go test ./internal/modules/identity/...` | ✅ | `TestTeamNamesAndEmails` (correos por rol, otro negocio vacío, nombre de un miembro, no miembro → `ErrMemberNotFound`). |
| Pruebas de mutación | ✅ | Sin la ventana de 30 min → falla `TestHandoffNoticeOncePerWindow`; sin encolar el aviso → fallan `TestTeamTakesRepliesAndReleases` y `TestHandoffNoticeOncePerWindow`; responder forzando la toma → falla `TestTeamTakesRepliesAndReleases`. Código restaurado. |
| Bug encontrado en la revisión | ✅ corregido | La página `WAITING` podía saltarse una conversación cuando una tomada quedaba en medio (el cursor apuntaba al final de la lectura y no al último elemento devuelto). `TestInboxPages` lo reproducía (faltaba una) y pasa con la corrección. |
| `go test ./tests/security/` | ✅ | `TestEveryBusinessRouteIsTenantIsolated` recorre las 5 rutas nuevas: con el negocio de otro → 404 igual que inexistente; en el negocio propio con el id de una conversación de otro negocio → 404 igual que inexistente. |
| `go test ./api/ ./internal/app/ -run 'TestSpec\|TestContract\|TestEveryRouteIsDocumented'` | ✅ | OpenAPI 3.1 válido; `TestContractAssistantInbox` valida las respuestas contra el esquema (lista, detalle, tomar, responder, devolver, 400/404/409). |
| `go test -tags integration ./internal/app/ -run TestAssistant` | ✅ | `TestAssistantInboxOnPostgres`: job `assistant.notify_handoff` en la misma transacción; un solo correo aunque el job corra dos veces; recepción solo ve su negocio; `taken_by_name` y `author_name` reales; mensaje `SENT`; paginación con el cursor sobre la consulta real; devolver limpia `taken_by` y `handed_off_at`; auditorías; la base rechaza autor en un mensaje del cliente y `taken_by` sin nombre ni hora. Las de BOT1–BOT3 siguen en verde. |
| `task check` | ✅ | build, vet, lint (0 issues), pruebas, `govulncheck` sin vulnerabilidades. |
| `task sqlc:check` | ✅ | |
| `task test:integration` (suite completa) | ✅ | 62 paquetes, incluida `migrate` (Up/Down/Up con 00061). La primera corrida falló solo en `TestEveryRouteIsDocumented` porque empezó antes de documentar las rutas en OpenAPI; repetida con todo: ✅. Tras corregir la paginación, las de integración del asistente se repitieron: ✅. |

## 2026-12-17 · BOT2a · Vinculación sin logout y reapertura de números cerrados (commit `4eb2840`)

| Prueba | Resultado | Detalle |
|---|---|---|
| Celular: nota de voz real (ogg/opus, 8 s) | ✅ | Transcripción DONE sin dudas, propuesta de cita en ~7 s; en la base solo el texto, `media` NULL; uso: 1 transcripción, 8 s. |
| Hallazgo en Evolution de QA (solo lectura) | ❌ → corregido | `logoutInstance` deja `isDeleting=true` para siempre: tras el logout que hacía la vinculación por código, Evolution no reconectaba ni tras el 515 ni en los cortes (logs ≈ cada hora) y dejaba `connecting` guardado. |
| `go test ./internal/platform/evolution/ ./internal/modules/assistant/...` | ✅ | `TestConnectionState`, `TestFetchInstanceUsesTheLiveState`, `TestResetInstanceWaitsForTheName`, `TestLinkPairingCodeAfterQR` (sin logout, recreación, reconecta tras un corte), `TestLinkPairingCodeResetFails`, `TestMonitorReopensAClosedNumber`. |
| Mutaciones | ✅ | Volver al logout → fallan `TestLinkPairingCodeAfterQR` y `TestLinkPairingCodeResetFails`; quitar la reapertura → falla `TestMonitorReopensAClosedNumber`. |
| `task check` | ✅ | 1.ª corrida: 2 avisos gosec G705 en el servidor de prueba (falso positivo, `nolint` con motivo); 2.ª: 0 issues, sin vulnerabilidades. |
| Evolution real (instancia de prueba, no `booka-qa`) | ✅ parcial | Pedir código tras un QR: la API borró y recreó la instancia (`REMOVED`) y quedó `isDeleting: false`. |
| Celular: vincular y ver la reconexión sola | ⏳ | WhatsApp rechazó todos los códigos ("No se puede vincular el dispositivo"; Evolution recibió 401 sin intento del celular): bloqueo temporal por los muchos intentos del día. Se repite otro día. |

## 2026-12-17 · BOT7 · M1 — Proveedor por canal

| Prueba | Comando | Resultado |
|---|---|---|
| Suite del asistente (sin cambios en las existentes) | `go test ./internal/modules/assistant/...` | ✅ |
| Nuevas: canal Meta envía por Meta con `phone_number_id`; error permanente de Meta; sin Meta → `PROVIDER_OFF`; vinculación con `meta` → `ErrLinkUnavailable`; Evolution sobre número Meta → ya vinculado; tope solo Evolution; monitor y desvinculación no tocan Evolution | `go test ./internal/modules/assistant/application -run 'Meta\|Provider'` | ✅ 4/4 |
| HTTP: 409 `ASSISTANT_LINK_UNAVAILABLE` | `go test ./internal/modules/assistant/interfaces/http` | ✅ |
| Dominio `Line`/`Evolution`/`Valid` | `go test ./internal/modules/assistant/domain` | ✅ |
| Config `ASSISTANT_PROVIDER` (defecto, inválido, meta sin token, sin app secret, meta válido) | `go test ./internal/platform/config -run Assistant` | ✅ |
| Integración PostgreSQL: ida y vuelta del proveedor, 6 combinaciones inválidas rechazadas por la BD, `phone_number_id` único, tope solo Evolution; resto de pruebas del asistente | `go test -tags integration ./internal/app -run TestAssistant -count=1` | ✅ (27 s) |
| Mutación: `messenger()` siempre Evolution + quitar la guarda de `Link` | pruebas nuevas | ❌ las 4 fallan (detectan) ✅ |
| Migración 00063 down/up en DEV; canal existente queda `evolution` | `task migrate -- down/up` | ✅ |
| `task check` | build, vet, lint (0 issues), test | ✅; `govulncheck` falló por DNS y al reintentar `task vuln`: sin vulnerabilidades |
| `task sqlc:check` | `sqlc vet` + `sqlc diff` | ✅ |

## 2026-12-17 · BOT7 · M2 — Cliente Graph compartido y mensajería de Meta

| Prueba | Comando | Resultado |
|---|---|---|
| Cliente compartido: envío, 10 clasificaciones de error (incl. 131047 → `WINDOW_CLOSED`), sin filtrar token ni número, inalcanzable, configuración inválida, medio + descarga + límite, token nunca a otro host | `go test ./internal/platform/meta` | ✅ |
| Notificaciones sobre el cliente compartido (pruebas existentes sin cambios) | `go test ./internal/modules/notifications/...` | ✅ |
| Adaptador `cloudapi`: texto, botones (recortes de longitud), más de 3 → `REJECTED` sin llamar, rechazo de Meta → `REJECTED`, sin WhatsApp y ventana cerrada permanentes, audio (otro número rechazado, referencias inválidas, archivo > 16 MB) | `go test ./internal/modules/assistant/infrastructure/cloudapi` | ✅ |
| Punta a punta: el asistente responde un canal Meta (aviso en texto + menú interactivo de 3 botones) desde su `phone_number_id`; Evolution no envía nada | mismo paquete | ✅ |
| Mutaciones: quitar la verificación de host / no mapear rechazos a `REJECTED` | pruebas nuevas | ❌ detectan ✅ |
| Integración (notificaciones, recordatorios y asistente) | `go test -tags integration ./internal/app -run 'Notif\|WhatsApp\|Assistant\|Reminder' -count=1` | ✅ (62 s) |
| `task check` | build, vet, lint, test, vuln | ✅ 0 issues, sin vulnerabilidades (antes: 1 aviso gocritic en una prueba, corregido) |

## 2026-12-17 · BOT7 · M3 — Webhook único repartido por número

| Prueba | Comando | Resultado |
|---|---|---|
| `SplitByNumber`: agrupa por número, conserva `object` y entradas, cambios sin número aparte, no mezcla números | `go test ./internal/platform/meta` | ✅ |
| Webhook: sin firma válida nadie recibe nada; número de Booka → notificaciones; otro número → asistente (solo sus cambios); fallo del asistente → 500 | `go test ./internal/modules/notifications/interfaces/http` | ✅ (pruebas anteriores sin cambios) |
| `ParseMeta`: texto, `button_reply`, `list_reply`, botón de plantilla, audio con `{"id"}`, imagen → otro, reacción ignorada, remitente inválido, id de botón largo, otro número ignorado; receptor reintenta ante fallo y acusa cuerpo ilegible | `go test ./internal/modules/assistant/interfaces/http` | ✅ |
| Recepción por número: canal Evolution no toma mensaje Meta; repetido una vez; evento de la instancia vieja y otro número ignorados; respuestas por Meta | `go test ./internal/modules/assistant/application` | ✅ |
| Duración desde el audio: guardada y facturada (21 s); > 2 min → `TOO_LONG` sin facturar | mismo paquete | ✅ |
| Duración Ogg (7,5 s → 8; 121 s; no Ogg, truncado, 0, desconocido, absurdo → 0) | `go test ./internal/modules/assistant/infrastructure/cloudapi` | ✅ |
| Integración PostgreSQL: nota de voz por `phone_number_id` dos veces → 1 fila en su negocio, transcrita con 21 s, uso 21 s, respuesta por Meta; resto de pruebas del asistente | `go test -tags integration ./internal/app -run TestAssistant -count=1` | ✅ (26 s) |
| Mutaciones: todo a notificaciones; canal Meta acepta cualquier evento | pruebas nuevas | ❌ detectan ✅ (la mutación de la rama Evolution no se detecta porque la búsqueda por número ya excluye canales Evolution: doble protección) |
| `task check` | build, vet, lint, test | ✅ 0 issues (antes: gofmt y nilerr, corregidos); `govulncheck` falló por DNS, reintento: sin vulnerabilidades |
| `task sqlc:check` | | ✅ |

## 2026-12-17 · BOT7 · M5 — Ventana de 24 h y vinculación por el administrador

| Prueba | Comando | Resultado |
|---|---|---|
| Vinculación: dueño → prohibido; ids inválidos; número desconocido (`UNKNOWN_NUMBER`); negocio inexistente; admin vincula (CONNECTED, auditoría), repetir = sin cambios; otro número o número de otro negocio → 409; mensajes recibidos y respondidos por Meta; número libre tras desvincular; canal Evolution activo → 409 hasta desvincular; Graph caído → error de pasarela; sin Meta o asistente apagado → no disponible | `go test ./internal/modules/assistant/application` | ✅ |
| Ventana: Meta sin mensaje en 24 h → `ErrWindowClosed` sin enviar; con mensaje → envía; Evolution sin ventana | mismo paquete | ✅ |
| HTTP: dueño 403, número desconocido 400, admin vincula (200, `CONNECTED`), número de otro negocio 409 `ASSISTANT_NUMBER_IN_USE` (el 409 `WINDOW_CLOSED` de la bandeja queda para M6) | `go test ./internal/modules/assistant/interfaces/http` | ✅ |
| `PhoneNumber` y `E164` (Graph simulado) | `go test ./internal/platform/meta` | ✅ |
| `MetaNumber` (desconocido/permiso → no encontrado) | `go test ./internal/modules/assistant/infrastructure/cloudapi` | ✅ |
| Integración PostgreSQL: reutilizar número tras desvincular, auditoría, la BD rechaza dos canales activos con el mismo número; resto del asistente | `go test -tags integration ./internal/app -run TestAssistant -count=1` | ✅ (38 s) |
| Contrato OpenAPI: dueño 403, admin 400 id inválido, admin 409 `ASSISTANT_LINK_UNAVAILABLE` | `go test ./internal/app -run TestContractAssistant` | ✅ |
| Migración 00064 en DEV: up → down → up; índice parcial presente, constraint antiguo eliminado, datos intactos | `task migrate -- up/down/up` | ✅ |
| Mutaciones: quitar el `return ErrWindowClosed`; omitir `RequirePlatformAdmin` | pruebas nuevas | ❌ detectan ✅ |
| `task check` | build, vet, lint, test, vuln | ✅ (antes: 1 comentario revive, corregido); sin vulnerabilidades |
| `task sqlc:check` | | ✅ |

## 2026-12-17 · BOT7 · M6 (parte local) — Seguridad y casos pendientes de M5

| Prueba | Comando | Resultado |
|---|---|---|
| Seguridad: el dueño no vincula un número de Meta ni en su propio negocio (403, `authz.denied` auditado, sin canal); campos no permitidos (`status`, `provider`) → 400; administrador sin cuenta de Meta → 409 `ASSISTANT_LINK_UNAVAILABLE` sin canal; la ruta nueva entra sola en la matriz de credenciales inválidas (401) | `go test ./tests/security -run 'TestAssistantMetaLink\|TestAuthenticatedRoutesReject'` | ✅ |
| HTTP bandeja: canal Meta, último mensaje del cliente hace 25 h → 409 `WINDOW_CLOSED`; mensaje hace 1 h → se envía | `go test ./internal/modules/assistant/interfaces/http` | ✅ (la primera versión de la prueba falló por un `wamid` repetido en los datos de prueba; corregido) |
| Meta describe el número sin teléfono usable → error de pasarela, sin canal | `go test ./internal/modules/assistant/application` | ✅ |
| Mutaciones: quitar el mapeo HTTP de `ErrWindowClosed`; quitar la validación E.164 | pruebas nuevas | ❌ detectan ✅ |
| `task check` | build, vet, lint, test, vuln | ✅ 0 issues; `govulncheck` falló por DNS, reintento: sin vulnerabilidades |

## 2026-12-18 · BOT7 · M6 — Prueba real con el número de prueba de Meta

Montaje: API y worker locales (`c71e35a` + compose `884f15b`), base DEV con datos sintéticos
(«Barbería Meta Local»), número de prueba de Meta vinculado por el administrador; webhook de la app
→ Caddy de QA (ruta temporal) → túnel → API local. Celular del usuario en la lista del número.

| Paso | Resultado |
|---|---|
| Vinculación por el administrador (`PUT …/assistant/meta-number`) con el número real de prueba | ✅ `CONNECTED`, número verificado en Graph |
| Primer intento: no llegó nada | ❌ la cuenta de prueba no tenía suscrita la app; tras `POST /{waba}/subscribed_apps` ✅ |
| Texto entrante → aviso de privacidad y menú | ✅ (el nombre del negocio salió con «�»: se creó desde la consola de Windows con otra codificación; corregido el dato, no es un error del bot) |
| Botones del menú (servicios, citas, persona) | ✅ |
| «HUMANO» → silencio del bot; «INICIAR» → vuelve | ✅ |
| IA con disponibilidad real | ✅ tras activar la suscripción del negocio (en `PENDING_PAYMENT` el bot cae al menú: comportamiento esperado) |
| Nota de voz por Meta | ✅ transcrita («Mejor el sábado a las diez.»), duración 3 s calculada del Ogg |
| Respuesta desde la bandeja dentro de 24 h | ✅ `SENT`, recibida en el celular; la conversación pasa a persona (esperado) |
| Agendar con botón | ✅ propuesta → botón «Agendar» → cita `PENDING_CONFIRMATION` sábado 19, 10:00 |
| Reversión en QA | ✅ Caddyfile original, puente desconectado, `/healthz` 200, webhook de vuelta en la API de QA |

## 2026-12-18 · BOT7 · M4 — Embedded Signup (backend)

| Prueba | Comando | Resultado |
|---|---|---|
| Aplicación: conexión con número de la app WhatsApp Business (sin registro), número nuevo (PIN de 6 dígitos cifrado), rechazos (rol, datos, código vencido, número ajeno, en uso, ya vinculado, sobre Evolution, Meta caído, sin teléfono, apagado, sin configurar), reconexión, desvincular, monitor (desconecta, reconecta, rojo solo log, token revocado, números de Booka sin tocar) | `go test ./internal/modules/assistant/application -run 'ConnectMeta\|MonitorMeta'` | ✅ |
| Mutaciones (7): número en uso, registro, token revocado, dato asociado del cifrado, números de Booka, borrado de credenciales, código rechazado | `go test … -run 'ConnectMeta\|MonitorMeta'` con cada cambio | ❌ las 7 detectadas ✅ |
| Adaptador Graph (servidor falso): canje sin token, número de la cuenta, suscribir/registrar/desuscribir con el token del negocio, token revocado; mensajero con el token del negocio | `go test ./internal/modules/assistant/infrastructure/cloudapi` | ✅ |
| HTTP: `metaSignup` en el canal, 403 profesional, sin asignación masiva, `INVALID_CODE`, 200 `CONNECTED` sin token en la respuesta | `go test ./internal/modules/assistant/interfaces/http` | ✅ |
| Configuración: variables juntas, clave de 32 bytes, secreto de la app | `go test ./internal/platform/config` | ✅ |
| Contrato OpenAPI (canal con `provider`/`metaSignup`, 404/400/409 de la ruta nueva) | `go test ./internal/app -run Contract` | ✅ |
| Seguridad (matriz de rutas desde OpenAPI, aislamiento entre negocios con la ruta nueva) | `go test ./tests/...` | ✅ |
| Integración PostgreSQL: credenciales cifradas, renovación conserva `created_at`, `CHECK` rechaza valor sin cifrar, desvincular borra | `go test -tags integration ./internal/app -run 'TestAssistantMetaSignupOnPostgres\|TestAssistantProviderOnPostgres'` | ✅ |
| Migración 00065 en DEV | `task migrate -- up/down/up` | ✅ |
| `task sqlc:check` | sqlc vet + diff | ✅ |
| `task check` | build, vet, lint, test, vuln | ✅ 0 issues tras corregir 5 avisos de lint; `govulncheck` falló por DNS, reintento: sin vulnerabilidades |
| `task secrets` (gitleaks, historial) | gitleaks | ⚠️ 1 hallazgo previo: clave falsa `sk-test…` de BOT2a (`fecb48e`); revisado y añadido a `.gitleaksignore`. Archivos de M4 escaneados aparte: sin hallazgos |

## 2026-12-18 · BOT7 · M7 — Guía de operación

| Prueba | Resultado |
|---|---|
| Configuración en Meta leída con la API (`advanced_settings`): URI de retorno y dominios del SDK de QA y PROD | ✅ |
| API y worker locales con `META_APP_ID`, config id y clave: arrancan; log `meta_signup: true` (api) y `false` (worker, sin config id: esperado) | ✅ |
| `task check` | ✅ 0 issues, sin vulnerabilidades |

## 2026-12-18 · BOT7 — Términos `meta-v1`

| Comando | Resultado |
|---|---|
| `go test ./internal/modules/assistant/... ./internal/app -run 'Contract\|Assistant' ./tests/...` | ok |
| Mutaciones: aceptar `v1` en `/meta`; `currentTermsVersion` = `v1` con Meta | ambas detectadas (FAIL) |
| `go test -tags integration ./internal/app -run 'TestAssistantMetaSignupOnPostgres\|TestAssistantProviderOnPostgres' -v` | PASS, PASS |
| `task check` | build, vet, test ok; `vuln` falló por DNS (`vuln.go.dev: no such host`) |
| `govulncheck ./...` (reintento) | No vulnerabilities found |
| `task lint` | 0 issues |

## 2026-12-18 · Corrección: el `worker` de QA no arrancaba con `ASSISTANT_PROVIDER=meta`

Tras desplegar #169 en QA, el `worker` se reiniciaba en bucle: `WHATSAPP_APP_SECRET: is required
when ASSISTANT_PROVIDER is meta` (el compose no le pasa el App Secret, por diseño). El chequeo de
salud del despliegue solo mira el `api`, así que no hubo rollback. Corrección: la exigencia pasa a
`Config.CheckAPI()`, que solo llama `api serve`.

| Comando | Resultado |
|---|---|
| `task check` (build, vet, lint 0 issues, test; vuln ok tras reintento por DNS) y `go test ./internal/platform/config/` (nuevo caso: configuración del `worker` con Meta carga; `CheckAPI` la rechaza sin App Secret; sin asistente no) | ok |

## 2026-12-18 · BOT7 — App de Meta separada para QA (P74)

- App `booking-platform-qa` creada y vinculada a Booka, caso de uso WhatsApp, configuración de Embedded Signup (solo Cloud API, token sin vencimiento) y dominio del portal de QA.
- `.env` de QA: secreto de la app, token de usuario del sistema, `META_APP_ID`, `META_EMBEDDED_SIGNUP_CONFIG_ID` y token de verificación nuevos (respaldo previo en el servidor). Número y cuenta de prueba sin cambios.
- `docker compose up -d api worker`: ambos arriba; api con `provider:meta`, `meta:true`, `meta_signup:true`; worker "worker started" (versión `002ea99`).
- Graph API con el token nuevo sobre el número de prueba: HTTP 200 (calidad GREEN).
- GET de verificación del webhook con el token nuevo: HTTP 200. Suscripción de la app (`whatsapp_business_account`: `messages`, `account_update`) aceptada por Meta, que verifica la URL.
- App de QA suscrita a la cuenta de prueba: OK.
- Pendiente: mensaje real de ida y vuelta (requiere agregar el teléfono del probador como destinatario en la página de pruebas de la app de QA).
## 2026-12-18 · BOT7 — El número de notificaciones de Booka no sirve a un asistente

- Hallazgo en QA: el número de prueba era a la vez el de notificaciones (`WHATSAPP_PHONE_NUMBER_ID`) y el vinculado a un negocio. El webhook deja en notificaciones los mensajes de ese número, así que el asistente nunca los recibió (0 conversaciones) aunque el canal estaba `CONNECTED`.
- Cambio: la vinculación del administrador y el Embedded Signup rechazan ese número con `phoneNumberId` `BOOKA_NUMBER`.
- `go test -count=1 ./...`: todo ok. Mutación (desactivar la comprobación): fallan `TestLinkMetaNumber` y `TestConnectMetaRefusals`.
- `task check`: ok (0 issues de lint, sin vulnerabilidades). Una primera corrida falló en `test` y no se reprodujo en dos corridas más (intermitente, no relacionada).

## 2026-12-18 · Asistente con Claude Haiku 5.5 (comparación de costo y calidad)

Mismas evaluaciones que con Opus 5.5 (`-tags aieval`, APIs reales). El arnés calcula el costo con
el precio de cada modelo (`tokenCost`).

| Evaluación | Resultado | Detalle |
|---|---|---|
| Texto, 47 casos (incluye los 41 de BOT2), esfuerzo `low`, 3 corridas | 46/47, 47/47, 47/47 → **140/141 (99,3 %)** | Los 41 de BOT2: 123/123. Fallo: `reservar-con-nombre` (dijo que las 3:00 estaban libres y luego que no; no propuso). p50 1,5–1,8 s, p90 2,8–3,7 s. ≈ USD 0,011–0,015 por corrida (Opus: 0,49). Informe: `assistant-eval-haiku-2026-12-18.md`. |
| Voz, 60 audios, esfuerzo `low` | Fecha y hora **53/60 (88 %)**; sin fallos 31/60 | Ninguna propuesta con fecha u hora equivocada; los fallos son no proponer y volver a preguntar. ≈ USD 0,076 (Claude + transcripción). Informe: `assistant-voice-eval-haiku-2026-12-18.md`. |
| Voz, 60 audios, esfuerzo `medium` | Fecha y hora **57/60 (95 %)**, sin ruido 25/25; sin fallos 39/60 | **voz-17:** dijo que a las 5:00 p. m. no había cupo (sí lo había) y propuso las 4:30 con botón; el cliente ve la hora antes de confirmar. ≈ USD 0,078. Informe: `assistant-voice-eval-haiku-medium-2026-12-18.md`. |
| Referencia Opus 5.5 (`low`, 2026-12-17) | Texto 41/41 y 47/47; voz 60/60, sin fallos 55/60 | ≈ USD 0,49 texto y 1,13 voz por corrida. |

## 2026-12-18 · PG-B1 + PG-B5 — Plan Booka Gratis

| Comando | Resultado |
|---|---|
| `go test ./internal/modules/subscriptions/...` (nuevos: `TestPlanFeatures`, `TestPlanFeaturesAdmin`, Gratis en checkout) | ok |
| `go test ./internal/app/` (contrato: planes con los campos nuevos, `PLAN_NOT_PURCHASABLE`, `TestContractPublicPoweredByBooka`) | ok |
| `go test -tags integration -run TestPlansOnPostgres ./internal/app/` (00066, checks de la base, edición de Gratis) | ok |
| `task test:integration` | ok (67 paquetes) |
| `task migrate -- up / down / up / status` en DEV | 00066 aplicada, revertida y reaplicada |
| `task sqlc:check` | ok |
| `task check` | build, vet, lint 0 issues, test ok; `vuln` falló por DNS (`vuln.go.dev`) y pasó al reintentar `task vuln` |

## 2026-12-18 · PG — Topes por plan, PG-B4, PG-B2, PG-B3, PG-B6

| Comando | Resultado |
|---|---|
| `go test ./internal/modules/assistant/...` (PG-B4: silencio en Gratis, conteo y tope, aviso reintentado, sin planes sin topes) | ok |
| `go test -tags integration -run 'TestAssistantAIOnPostgres\|TestPlansOnPostgres' ./internal/app/` | ok |
| `go test -tags integration -run TestPlanAppointmentLimitUnderConcurrency ./internal/app/` (20 reservas simultáneas, tope 3 → 3 ok, 17 rechazadas; 3 corridas) | ok |
| `go test ./internal/app/` (contrato: `PLAN_APPOINTMENT_LIMIT`, segundo negocio en Gratis, métricas con `free`) | ok |
| `go test ./internal/modules/professionals/... ./internal/modules/subscriptions/... ./internal/modules/identity/...` (nuevos: `TestFitProfessionals`, `TestEndedDemoFitsProfessionals`, `TestConvertLegacyToFree`, `TestInactivityOfFreePlan`, `TestArchiveDate`, `TestMemberAccessReported`) | ok |
| `go test -tags integration -run TestFreePlanOnPostgres ./internal/app/` — primera corrida **falló**: se conservaba al profesional más antiguo y no al dueño (`owner_id` no se leía de PostgreSQL). Corregido; segunda corrida | ok |
| `go test -tags integration -run TestInactivityOnPostgres ./internal/app/` | ok |
| `task test:integration` tras PG-B3 — 6 pruebas viejas esperaban `EXPIRED`/purga (billing, cancel, clinical ×2, metrics, self-service); 3 paquetes de notifications fallaron por falta de memoria del linker (máquina) | actualizadas; reejecutadas ok |
| `go test -tags=integration -count=1 -p 4 ./...` (tras PG-B6) | ok (67 paquetes, 0 fallos) |
| `task migrate -- up / down / up` en DEV | 00067–00070 aplicadas, revertidas y reaplicadas |
| `api admin convert-to-free` (en seco) en DEV | 0 negocios |
| `task sqlc:check` | ok |
| `task check` (tras PG-B3 y tras PG-B6) | build, vet, lint 0 issues, test ok; `vuln` falló por DNS y pasó al reintentar |

## 2026-12-18 · Asistente con Claude Haiku 5.5 por defecto

| Comando | Resultado |
|---|---|
| `go test ./internal/platform/config/ ./internal/modules/assistant/...` (valores por defecto `claude-haiku-5-5`/`medium`; Haiku sin `fallbacks`) | ok |
| `task check` | build, vet, lint 0 issues, test ok; `vuln` falló por DNS y pasó al reintentar |
