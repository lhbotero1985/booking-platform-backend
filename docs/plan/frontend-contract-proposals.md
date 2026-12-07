# Propuestas del frontend — seguimiento en el backend

**La fuente de las propuestas es el repositorio del frontend:**
`booking-platform-frontend/docs/BACKEND_CONTRACT_PROPOSALS.md`. Este archivo **no copia** su
contenido (la copia se desfasaba); solo registra qué hizo el backend con cada una (decisión del
usuario, 2026-11-26).

Reglas:
- El backend **solo lee** el documento del frontend; no lo modifica sin autorización (regla 11).
  Las dudas se responden al usuario y el frontend actualiza su documento.
- Leer una propuesta no autoriza implementarla: el usuario indica cuál se inicia y el backend
  presenta el plan antes (formato por tarea).
- Si una propuesta choca con el modelo o rompe el contrato v1, se avisa antes de implementar.

| Propuesta | Brecha | Estado en el backend | Rama / PR | Notas |
|---|---|---|---|---|
| P-6 | G-23 correos de identidad sin marca; G-24 enlace al dominio de la API en QA | ✅ En `qa`, validada en Mailpit (2026-11-26) | PR #73 | Opción A: diseño base en `internal/platform/mail/brand`. `PUBLIC_APP_URL` de QA → `https://booka-app-qa.duckdns.org` aplicado (2026-11-26); PROD: dominio de business-web |
| P-1 | G-13 membresías sin datos del negocio | Sin iniciar | — | — |
| P-2 | G-10 admin no ve geografía inactiva | Sin iniciar | — | — |
| P-3 | G-05 sin `PATCH /me` | Sin iniciar | — | Duda abierta: ¿el nombre del cliente del negocio sigue al de la cuenta? |
| P-4 | G-15 sin detalle de cita para el personal | Sin iniciar | — | — |
| P-5 | G-11 usuarios y auditoría para el admin | Sin iniciar | — | Recomendado junto con MFA de administradores (P32) |
| P-9 | G-27 horas libres para el personal | ✅ En `qa`, E2E 241/241 (2026-11-26) | PR #76 | `GET /business/{id}/availability`: sin anticipación mínima ni requisito de publicación; **respeta el límite de días** (decisión del usuario: igual que la reserva del personal); `excludeAppointmentId` opcional |
| P-10 | G-28 citas de un cliente | ✅ En `qa`, E2E 241/241 (2026-11-26) | PR #76 | `GET /business/{id}/customers/{customerId}/appointments?scope=upcoming\|past` (decisión del usuario: próximas ascendentes, pasadas de la más reciente); cubre también la segunda fila de P-4 |
| P-11 | G-29 un dueño crea más negocios | ✅ En `qa`, E2E 248/248 (2026-11-27) | PR #80 | Decisión del usuario: **hasta 2 negocios propios durante la demo** (`OWNED_BUSINESS_LIMIT`), cada uno con su demo; el tercero → 409 `OWNED_BUSINESS_LIMIT`; `Idempotency-Key` opcional (otra petición con la misma clave → 422 `IDEMPOTENCY_KEY_REUSED`) |
| P-12 | G-12 estadísticas del negocio y consolidadas | ✅ En `qa`, E2E 248/248 (2026-11-27) | PR #80 (un solo PR con P-11, decisión del usuario) | `GET /business/{id}/stats` y `GET /me/stats` (`from`, `to`, `groupBy=day\|month\|year`, `professionalId`); 400 `INVALID_RANGE`. Decisiones del usuario: ocupación con el horario **actual** (aproximada si cambió); las ausencias del cliente (`NO_SHOW`) no cuentan como minutos ocupados; profesionales inactivos con el horario que dejaron, desde que se creó su perfil; ingresos con el precio al agendar; `/me/stats` en cero sin negocios propios; sin acceso del admin. `customersServed` no se suma entre profesionales ni servicios |
| P-15 | G-32 cancelar la renovación automática | ✅ En `qa`, E2E 297/297 (2026-11-28) | PR #92 | ADR-0026. Como la propuesta: `POST .../subscription/cancel`, `.../resume`, `DELETE .../subscription/payment-method` (204) y `cancelAtPeriodEnd`. Al terminar el período: `EXPIRED` (no `CANCELED`) con la retención de 30 días; en `PAST_DUE` cancelar vence ya; quitar la tarjeta cancela; un pago con tarjeta reanuda (uno pagado solo con saldo no). Correo de confirmación al dueño. 409 `NOT_RENEWING`, `NOT_RESUMABLE`, `PAYMENT_METHOD_REQUIRED` |
| M1 | Métricas del administrador (pedido del usuario en el backend) | ✅ En `qa` (PR #94), E2E 302/302 | — | ADR-0027. `GET /admin/metrics/subscriptions`, `/businesses` (foto actual), `/revenue`, `/growth`, `/activity`, `/notifications` (`?from=&to=&groupBy=&tz=`). Para el tablero del portal administrador (fase 11) |
| M2 | Foto de perfil del profesional (pedido del usuario) | ✅ En `qa` (PR #94), E2E 302/302 | — | `PUT`/`DELETE /business/{id}/professionals/{professionalId}/photo` (multipart `image`); `photoUrl` en `Professional` y en los profesionales del catálogo público |
| M3 | Indicadores de adquisición y configuración (pedido del usuario) | ✅ En `qa` (PR #96), E2E 303/303 | — | ADR-0028:<br>• `groupBy=week`.<br>• `GET /admin/metrics/setup` y `/admin/metrics/acquisition` (por mes o año).<br>• `GET`/`PUT /admin/acquisition-spend` y `DELETE /admin/acquisition-spend/{id}`.<br>• `mrrSeries` en `/revenue`.<br>• `booked`, `firstBookings`, `averageDaysToFirstBooking` y `businessesWithBookings` en `/activity`.<br>• `acquisitionChannel` opcional al crear el negocio: el frontend pregunta «¿cómo nos conociste?». |
| P-17 | G-34 foto del profesional en las citas | ✅ En `qa` (PR #100), E2E 338/338 | — | Como la propuesta:<br>• `professional.photoUrl` en `MyAppointment`.<br>• `professionalPhotoUrl` en `AgendaItem` (agenda, por reasignar, citas de un cliente).<br>• `null` sin foto o si el profesional ya no es reservable (decisión del usuario).<br>• `oasdiff`: sin cambios incompatibles. |
| — | Direcciones del cliente (pedido del usuario; el frontend aún no subió su propuesta) | ✅ En `qa` (PR #104), validada en QA | — | ADR-0030:<br>• `GET`/`POST /me/addresses`, `PATCH`/`DELETE /me/addresses/{id}`, `POST /me/addresses/{id}/default`.<br>• `GET /businesses?lat=&lng=&radiusKm=` con `distanceMeters`; `cityId` opcional con coordenadas.<br>• Google Maps solo en el frontend. |
| — | Eliminar la cuenta (bajas, ADR-0029, T3) | ✅ En `qa` (PR #107), E2E 373/373 | — | `POST /me/delete` con `{"password"}` (204); al iniciar sesión, 403 `ACCOUNT_DELETION_PENDING` durante 30 días; `POST /auth/reactivate` |
| — | Desactivar y reactivar la cuenta (bajas, ADR-0029, T2) | ✅ En `qa` (PR #107), E2E 373/373 | — | `POST /me/deactivate` con `{"password"}` (204); al iniciar sesión, 403 `ACCOUNT_DEACTIVATED`; `POST /auth/reactivate` (como el inicio de sesión) |
| — | Pausa del negocio (bajas, ADR-0029, T1) | ✅ En `qa` (PR #107), E2E 373/373 | — | `POST /business/{id}/inactivate` y `/reactivate` con `{"password"}` (solo OWNER); respuesta con `canceledAppointments`; estado nuevo `INACTIVE`; 409 `BUSINESS_INACTIVE`, `BUSINESS_NOT_ACTIVE`, `BUSINESS_NOT_INACTIVE`, `PAYMENT_REQUIRED` |
| — | P-7, P-8 (frontend) | Sin revisar | — | Están en el documento del frontend; no autorizadas en el backend |

P-9 y P-10 se recibieron por el chat (2026-11-26) antes de estar en el documento del frontend;
el frontend debe agregarlas a `docs/BACKEND_CONTRACT_PROPOSALS.md`.

**Propuestas clínicas (PC-C\*, en el mismo documento del frontend):** el seguimiento está en el
`progress.md` del backend clínico. Del lado de Booka: PC-C13 y PC-C16 ✅ en `qa` (PR #127,
validadas en QA 24/24, 2026-12-05); PC-C7 cerrada (obsoleta, decisión del usuario); PC-C3 ✅ en
`qa` (PR #129, validada en QA 30/30, 2026-12-06).

**Lote C (2026-12-07, `feature/cl-batch-c`):** PC-C2, PC-C10 y PC-C17 aprobadas; PC-C6 cerrada (la
sede es el mismo negocio). Ver `decisions.md`.
