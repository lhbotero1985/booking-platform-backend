# Fase PG — Plan Booka Gratis (backend)

Propuesta del frontend: P-28 en `booking-platform-frontend/docs/BACKEND_CONTRACT_PROPOSALS.md`
y `docs/phases/PHASE_PG_FREE_PLAN.md` (decisiones D1–D10 del usuario, 2026-12-18). Este documento
es el plan del backend. Estado: **PG-B1 a PG-B6 construidas en `feature/pg-b1-free-plan`
(2026-12-18)**, sin PR ni despliegue todavía. Detalle y topes aprobados: ADR-0042 (actualización
del 2026-12-18). La B3 quedó en **mensajes** del asistente al mes, no conversaciones.

## 1. Estado actual del backend

- `plans` (00032): Solo, Pro y Premium; solo se diferencian por `max_professionals`;
  `plans_prices_valid` no admite precio 0.
- Suscripción: demo de 7 días → `EXPIRED`; plan pagado sin renovar → `PAST_DUE` (3 reintentos) →
  `EXPIRED`; segundo negocio de un dueño → `PENDING_PAYMENT`. El job horario (`RunBilling`) borra
  el negocio 30 días después de vencer, con aviso previo (ADR-0025).
- `Entitled`: solo demo vigente, `ACTIVE` o `PAST_DUE` es visible y recibe reservas.
- Notificaciones: el envío por WhatsApp no mira el plan (solo preferencias y topes:
  `WHATSAPP_DAILY_LIMIT` global por día y `WHATSAPP_MONTHLY_LIMIT` por negocio al mes).
- Asistente: responde si el negocio está `ACTIVE` y no pausado; no mira el plan. `assistant_usage`
  cuenta respuestas y tokens por mes, no conversaciones.
- No existe tope de citas.

## 2. Decisiones del usuario para el backend (2026-12-18)

| # | Decisión |
|---|---|
| B1 | Las citas que crea el propio negocio (manuales) **no** cuentan para el tope de 50; solo las reservas en línea (app, página pública y asistente). |
| B2 | Los negocios vencidos o pendientes de pago pasan a Gratis **en PROD, no en QA**: una tarea única en PROD (no una migración), con autorización y conteo previo. |
| B3 | Una **conversación** del asistente = 1 por cliente por cada periodo de 24 horas en que le escribe. Al llegar al tope del plan, el asistente deja de responder hasta el mes siguiente. |
| B4 | Un cliente que escribe al asistente de un negocio Gratis: **silencio** (no se responde nada). |
| B5 | La **inactividad** (aviso a los 6 meses, archivo a los 12) se construye en esta fase. |

## 3. Tareas

| Tarea | Contenido |
|---|---|
| PG-B1 | Migración: plan `gratis` (precio 0, solo él), columnas `monthly_appointments`, `whatsapp_notifications`, `assistant_conversations`, `powered_by_booka`. `GET /plans` y la API del administrador los muestran y editan. Gratis no se compra (`POST` de suscripción lo rechaza). Incluye PG-B5. |
| PG-B5 | `poweredByBooka` en lo público del negocio. |
| PG-B4 | Gratis no envía WhatsApp (plantillas y recordatorios; los correos sí). Asistente: `available: false` con motivo `PLAN`, `PATCH {enabled:true}` → 409 `PLAN_FEATURE_UNAVAILABLE`, se apaga al bajar a Gratis (el número sigue vinculado), silencio ante los mensajes (B4). Conteo de conversaciones (B3), tope por plan y `monthlyConversations` en `AssistantChannel` (P-27 §4). |
| PG-B2 | Tope de citas en línea al mes en la zona del negocio, contado dentro de la transacción de la reserva con bloqueo por negocio (sin carreras). 409 `PLAN_APPOINTMENT_LIMIT`; `usage` en la suscripción; `acceptingBookings` y motivo en lo público. |
| PG-B3 | Fin de la demo o de un plan pagado → `ACTIVE` en `gratis` (no `EXPIRED`); segundo negocio empieza en Gratis; sin borrado a los 30 días ni su aviso; profesionales que no caben pasan a inactivos (queda el dueño o el más antiguo) sin perder citas. Comando único para PROD (B2). |
| PG-B6 | Inactividad: último acceso de los miembros; correo al dueño a los 6 meses; a los 12, el negocio se archiva (fuera de la búsqueda y de su página) y se recupera al entrar un miembro. Textos del correo con el usuario. |

Orden: PG-B1+B5 → PG-B4 → PG-B2 → PG-B3 → PG-B6. Cada tarea en su rama `feature/*` y PR a `qa`.
El frontend empieza PG1 cuando PG-B1 esté en `qa`.

## 4. Documentación y pruebas

- ADR nuevo que modifica ADR-0023/0025 (planes con lo que incluyen, bajar a Gratis en vez de
  borrar, inactividad). `openapi.yaml`, `database.md`, `notifications.md`.
- Unitarias, integración con PostgreSQL, contrato, aislamiento por negocio y una prueba de
  concurrencia del tope de citas (`task test:race` en CI).
- Textos legales (términos §4 y política §10): lote PG5 del frontend, antes de PROD.
