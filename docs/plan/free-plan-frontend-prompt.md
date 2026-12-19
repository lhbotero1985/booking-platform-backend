# Prompt para el frontend — Booka Gratis (fase PG)

Para: la sesión de Claude Code del repositorio `booking-platform-frontend`. Copiar desde
«Prompt» hasta el final.

---

## Prompt

Contexto: el backend terminó la fase PG (Booka Gratis, PG-B1 a PG-B6) y está desplegado en **QA**
(PR #173, versión `f2f76ec`). Tu plan es `docs/phases/PHASE_PG_FREE_PLAN.md` (D1–D10) y tu
propuesta al backend es P-28 en `docs/BACKEND_CONTRACT_PROPOSALS.md`. El backend implementó P-28
**con diferencias de nombres y de unidades**; la fuente de verdad es
`../booking-platform-backend/api/openapi.yaml` y la decisión está en
`../booking-platform-backend/docs/adr/0042-free-plan-and-plan-features.md`.

Tareas, en este orden:

1. Lee este documento completo, el ADR-0042 y los esquemas de OpenAPI citados abajo.
2. Actualiza `PHASE_PG_FREE_PLAN.md` y P-28 con lo que realmente implementó el backend (sección
   «Diferencias») y marca P-28 como resuelta con esas diferencias. Si algo del contrato no te
   alcanza para una pantalla, anótalo como propuesta nueva; no inventes campos.
3. Presenta al usuario las pantallas de cada lote (PG1 → PG2 → PG3 → PG4, y PG5 antes de PROD)
   y construye cada uno solo cuando el usuario apruebe sus pantallas. Pruebas reales en cada lote
   (unitarias, axe, integración contra QA, E2E/Maestro según tu plan).

### Topes aprobados por el usuario (2026-12-18)

| | Gratis | Solo | Pro | Premium |
|---|---|---|---|---|
| Profesionales activos | 1 | 1 | 5 | sin límite |
| Citas **en línea** al mes | 50 | sin límite | sin límite | sin límite |
| Avisos de WhatsApp al mes | 0 (solo correo) | 500 | 1.200 | 2.000 |
| **Mensajes** del asistente IA al mes | 0 (sin asistente) | 250 | 400 | 550 |
| «Hecho con Booka» | sí | no | no | no |
| Booka Clínica | no | como hoy | como hoy | como hoy |

- El asistente se cuenta en **mensajes, no conversaciones** (una nota de voz cuenta 1 por cada 30
  segundos empezados). Reemplaza los 300/1 000/3 000 «conversaciones» de tu plan y de los
  términos del asistente.
- Las citas que crea el propio negocio (portal o app Profesionales) **no** cuentan para las 50.
- La demo de 7 días sigue con todo incluido.

### Diferencias con P-28 (usa estos nombres)

| P-28 proponía | El backend implementó |
|---|---|
| `Plan.whatsappNotifications` (booleano) | `Plan.whatsappMessages` (entero al mes; 0 = solo correo) |
| `Plan.assistantConversations` | `Plan.assistantMessages` (entero al mes; 0 = sin asistente) |
| `usage: { appointments, appointmentsLimit, periodStart }` | `SubscriptionSummary.usage: { onlineAppointments, monthlyAppointments }` (nullable; `monthlyAppointments` null = sin límite; el mes es el de la zona del negocio) |
| `AssistantChannel.available:false` + motivo `PLAN`, `monthlyConversations` | `AssistantChannel.plan: { included, monthlyMessages, usedMessages }` (null cuando no aplican planes, p. ej. la demo) |
| `acceptingBookings` + motivo | `PublicBusinessDetail.acceptingBookings` (bool) + `bookingsClosedReason` (`PLAN_APPOINTMENT_LIMIT` o null) |
| El dueño elige el profesional activo al bajar | El backend deja activo el perfil del dueño (o el más antiguo) y pasa los demás a `INACTIVE` sin perder citas. **No hay endpoint nuevo**: para cambiar cuál queda, inactivar uno y activar otro con los endpoints de profesionales que ya existen (activar por encima del plan → 409 `PLAN_LIMIT_REACHED`) |

### Contrato (OpenAPI)

- `GET /api/v1/plans` → `Plan`: `key`, `name`, `maxProfessionals`, `monthlyPrice`, `annualPrice`,
  `currency`, `monthlyAppointments`, `whatsappMessages`, `assistantMessages`, `poweredByBooka`.
  `gratis` viene primero, con precios 0. Administrador: `AdminPlan` con los mismos campos
  editables (los precios de Gratis no se cambian).
- Gratis **no se compra**: checkout con `plan: "gratis"` → 409 `PLAN_NOT_PURCHASABLE`. No lo
  ofrezcas como botón de pago; un negocio llega a él solo.
- `GET /api/v1/business/{businessId}` → `subscription`: un negocio en Gratis llega con
  `status: "ACTIVE"`, `entitled: true`, `plan: {key:"gratis", name:"Booka Gratis"}`,
  `maxProfessionals: 1`, `billingPeriod: null`, `periodEnd: null` y `usage`. Insignia «Gratis» y
  contador «X de 50 citas este mes» salen de aquí. Pasar a un plan pago es el checkout de siempre.
- Reservas en línea por encima del tope → 409 `PLAN_APPOINTMENT_LIMIT` (problem+json; no
  reintentar). En la app de clientes y la página pública, usa `acceptingBookings: false` para
  mostrar «Este negocio no recibe más reservas en línea este mes» **antes** de intentar reservar.
- `GET /api/v1/businesses/{slug}` → `poweredByBooka: true` → «Hecho con Booka».
- Asistente: con `plan.included: false` el panel muestra el candado «Disponible desde Booka
  Solo»; activar, vincular por QR o conectar con Meta responde 409 `PLAN_FEATURE_UNAVAILABLE`.
  Con plan pago, muestra «usedMessages de monthlyMessages mensajes este mes». Al llegar al tope el
  asistente deja de responder hasta el mes siguiente y el dueño recibe un correo.
- WhatsApp en Gratis: el backend no envía avisos ni recordatorios por WhatsApp (los correos sí).
  Muestra el candado en esas opciones; no hay endpoint nuevo.
- Segundo negocio de una cuenta: empieza en Gratis (ya no en `PENDING_PAYMENT`). Mientras otro
  negocio de la cuenta (que no sea el de su demo) siga en Gratis, crear uno más → 409
  `UNPAID_BUSINESS_PENDING` («pasa ese negocio a un plan pago para crear otro»). Decisión del
  usuario (P76).
- Fin de la demo o de un plan (vencido, cancelado o con cobro fallido): el negocio baja a Gratis,
  sigue visible y **ya no se borra**. Los estados `EXPIRED` y `PENDING_PAYMENT` pueden aparecer
  solo en negocios antiguos; trátalos como hasta hoy.
- Inactividad: si ningún miembro entra en 6 meses, el dueño recibe un correo; a los 12 el negocio
  se archiva (no sale en la búsqueda y su página da 404). Cualquier miembro que inicie sesión lo
  recupera al instante. No hay campo ni pantalla nueva; solo textos legales.
- Booka Clínica no está incluida en Gratis.
- Métricas del administrador: `SubscriptionsMetrics.free` y `PlanSubscriptions.free` (negocios en
  Gratis).

### Textos legales (PG5, antes de PROD, con revisión del abogado)

- Términos §4 («Prueba gratis y planes»): demo de 7 días; al terminar sin pago el negocio pasa a
  Booka Gratis con sus límites; Gratis no se compra; topes por plan de la tabla de arriba.
- Política §10: ya no se borran los datos 30 días después de vencer la demo o el plan; un negocio
  en Gratis sin actividad de sus miembros por 12 meses se archiva (aviso a los 6) y se recupera al
  entrar.
- Términos del asistente (punto 5): «Tu plan incluye {monthlyMessages} mensajes al mes», no
  conversaciones.

### Reglas

- El backend decide plan, topes y lo que incluye cada uno; el frontend solo lo muestra y nunca
  deja de llamar al backend por creer que algo está bloqueado.
- Los errores llegan con su `code` RFC 9457; muéstralos con texto propio, sin reintentar.
- No escribas en `booking-platform-backend`; las propuestas nuevas van a
  `BACKEND_CONTRACT_PROPOSALS.md`.
