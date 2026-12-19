# Fase FID — Fidelización de clientes: tarjeta de sellos (backend)

Pedido del usuario (2026-12-19): que un negocio pueda fidelizar a sus clientes con una regla del
tipo «por cada N servicios realizados, uno gratis», y que el cliente vea cómo va en cada negocio
donde lo tiene habilitado. Decisión arquitectónica: ADR-0043. Estado: **FID-0 a FID-4 hechas en
`feature/loyalty-plan` (2026-12-19).** El usuario pidió acumular varias fases en la rama, probarlas
en local y hacer después un solo PR a `qa` (PR, merge y despliegues requieren autorización).

## 1. Punto de partida (lo que ya existe)

- `customers` (00017): ficha del cliente **por negocio**, única por celular (`business_id`,
  `phone`); `user_id` la enlaza con la cuenta del cliente cuando la tiene.
- `appointments` guarda `customer_id` y `price_minor` (0 es válido). Booka no cobra la cita: el
  negocio cobra en el local.
- Estados (`booking-lifecycle.md`): la cita pasa a `COMPLETED` **solo** cuando el profesional o el
  negocio la completa (`POST …/appointments/{id}/complete`); `NO_SHOW` con `…/no-show`; nada se
  completa solo.
- Planes con lo que incluye cada uno (ADR-0042): Booka Gratis no incluye WhatsApp (solo correo).

## 2. Decisiones del usuario (2026-12-19)

| # | Decisión |
|---|---|
| D1 | Disponible en **todos los planes**, incluido Booka Gratis |
| D2 | **El profesional completa la cita**; el sistema no completa citas solo |
| D3 | Los sellos **no vencen** |
| D4 | Si el cliente no asiste a su cita gratis, **el premio se le devuelve** |
| D5 | Aviso de premio ganado **por correo y por WhatsApp** |
| D6 | Se agrega un **aviso diario al profesional** con sus citas sin cerrar |

## 3. Reglas del programa

1. **Un programa por negocio.** El dueño (o administrador del negocio) configura:
   - sellos necesarios para un premio (N, de 2 a 50);
   - servicios que suman sello: todos o una lista;
   - servicios que se pueden pedir gratis: cualquiera o una lista;
   - activo o en pausa. El programa no se borra; se pausa.
2. **Suma un sello** cada cita `COMPLETED` de un servicio que suma, una sola vez por cita. No suman
   las canceladas, las `NO_SHOW` ni la propia cita gratis. Cuentan las citas en línea y las que crea
   el negocio: lo que importa es que el servicio se prestó.
3. **Sin sellos retroactivos:** se cuenta desde que el negocio activa el programa.
4. **Al llegar a N** se crea un premio disponible y la tarjeta vuelve a empezar; los premios se
   acumulan (con 10 sellos y N = 5 hay dos premios). Ni sellos ni premios vencen (D3).
5. **Canje al reservar** («Usar mi servicio gratis»), en un servicio que se puede pedir gratis:
   - la cita queda con `price_minor = 0` y el premio queda **apartado** para esa cita;
   - al completarse la cita, el premio se **gasta**;
   - si la cita se cancela o el cliente no asiste, el premio **vuelve a estar disponible** (D4);
   - un premio se aparta para una sola cita a la vez (bloqueo de fila, como la reserva).
6. **Cambios del programa:** los premios ganados se respetan siempre. Si cambia N, la tarjeta en
   curso se mide contra el N nuevo (si ya lo alcanza, el premio se crea de inmediato). En pausa no
   se ganan sellos, pero los premios ganados se pueden seguir usando.
7. **Cliente sin cuenta:** acumula igual en su ficha del negocio; cuando su cuenta queda enlazada a
   la ficha (`customers.user_id`), ve todo lo acumulado.
8. **Aislamiento:** todo se guarda y consulta por `business_id`; un negocio nunca ve los sellos de
   otro. Solo el cliente ve sus tarjetas de todos los negocios juntas.

## 4. Tareas

| Tarea | Qué | Detalle |
|---|---|---|
| FID-0 | Diseño | ✅ ADR-0043 aceptado, modelo de datos en `database.md`. El contrato OpenAPI se escribe con cada fase (FID-1 ya está) |
| FID-1 ✅ | Configuración del programa | Migración `loyalty_programs` y `loyalty_program_services` (lista de servicios que suman y que se piden gratis). Módulo `loyalty` (dominio, aplicación, Postgres, HTTP, `contract`). `GET` y `PUT /api/v1/business/{businessId}/loyalty-program` (dueño y administrador del negocio), auditado. Validar que los servicios sean del negocio |
| FID-2 ✅ | Sellos y aviso diario | `loyalty_stamps` (único por `appointment_id`) y `loyalty_rewards`. Al completar una cita, `scheduling` llama a `loyalty` **en la misma transacción** (`db.ContextWithTx`): sello y, si llega a N, premio. Aviso diario al profesional (D6): job del worker a las 20:00 hora del negocio con las citas del día que ya terminaron y siguen sin cerrar (`PENDING_CONFIRMATION`, `CONFIRMED`, `IN_PROGRESS`); va al profesional si tiene cuenta, si no al dueño; solo si hay citas pendientes; un aviso por profesional y día. **Hecho:** migraciones 00072 y 00073; `scheduling` admite varios oyentes de eventos y `loyalty` es uno de ellos; si el dueño baja N, las tarjetas que ya lo alcanzan reciben su premio. El aviso sale en la primera corrida del job (cada 30 min) entre las 20:00 y las 20:59: las citas que terminen después no entran ese día |
| FID-3 ✅ | Canje | Campo `useLoyaltyReward` al reservar (cliente en portal o app, negocio en su agenda). Aparta el premio con `FOR UPDATE`, precio 0; al completar se gasta; al cancelar o `NO_SHOW` se devuelve. Errores RFC 9457: `LOYALTY_REWARD_UNAVAILABLE`, `LOYALTY_SERVICE_NOT_ELIGIBLE`. Reprogramar conserva el premio. **Hecho:** migración 00074 (`appointments.loyalty_reward`, precio 0 con el precio de lista guardado); `scheduling` pide el premio a `loyalty` por el contrato `LoyaltyRewards` dentro de la transacción de la reserva (cliente y agenda); el bloqueo de la tarjeta evita usar un premio dos veces; la cita gratis completada no suma sello. El asistente de WhatsApp no ofrece el premio todavía (FID-6) |
| FID-4 ✅ | Vista del cliente y del negocio | `GET /api/v1/me/loyalty`: por negocio, sellos (`3 de 5`), premios disponibles y apartados, servicios que se pueden pedir gratis. Negocio: tarjeta en la ficha del cliente y ajuste manual auditado (sumar o quitar un sello por error, con motivo). Página pública: «Cada N servicios, 1 gratis» cuando el programa está activo. **Hecho:** `GET /api/v1/me/loyalty`; `GET .../customers/{customerId}/loyalty` (personal) con historial de 20 movimientos; `POST .../loyalty/adjustments` (dueño, ±1 con motivo, auditado; quitar solo de la tarjeta en curso, nunca un premio ganado); `GET /api/v1/businesses/{slug}/loyalty-program` (público, solo programa activo). `loyalty` lee los clientes por el contrato nuevo `scheduling.CustomerDirectory` y los nombres de servicio por `catalog.Services.ActiveServiceNames`; índice 00075 `customers(user_id)` |
| FID-5 ✅ | Avisos al cliente | «Ganaste un servicio gratis en X» con botón para reservar, por correo y WhatsApp (D5). WhatsApp con plantilla nueva de Meta (`premio_fidelidad`, la crea el usuario en la cuenta real; Claude pasa el texto) y Evolution como respaldo; cuenta para el tope mensual de WhatsApp del plan. En Booka Gratis (sin WhatsApp) o con el tope agotado sale solo por correo. Respeta las preferencias de notificación del cliente. **Hecho:** tipo `LOYALTY_REWARD_EARNED` (migración 00076); contrato `loyalty/contract.RewardListener` que implementa `notifications`, llamado en la transacción de la cita que llena la tarjeta; botón hacia `PUBLIC_APP_URL/{slug}`. Textos aprobados por el usuario el 2026-12-19 (P81, `notifications.md`); falta crear la plantilla en Meta. Los premios por ajuste manual o por bajar N no se avisan |
| FID-6 ✅ | Asistente de WhatsApp | Herramienta para consultar la tarjeta del cliente que escribe y opción de usar el premio al agendar; el texto del sistema le explica la regla del negocio. **Hecho:** puerto opcional `assistant.Loyalty` (adaptador `app.AssistantLoyalty`, conectado en el worker cuando hay modelo); sección «Programa de fidelización» en el contexto del negocio (regla, servicios, pausado); herramienta `consultar_tarjeta`; `usar_premio` en `proponer_cita` (se valida premio disponible y servicio elegible; scheduling lo aparta al tocar Agendar dentro de la transacción del asistente; si ya no está, `REWARD_UNAVAILABLE` con su explicación). Migración 00077 (`assistant_proposals.use_loyalty_reward`). Lecturas internas `loyalty.ProgramOf` y `CardOf` |
| FID-7 ✅ | Métricas del dueño | Premios ganados, usados y apartados; clientes con al menos un sello; clientes que volvieron después de su primer sello. **Hecho:** `GET /api/v1/business/{businessId}/loyalty/metrics` (OWNER), totales desde que existe el programa: premios ganados y por estado, sellos por citas, clientes con sellos y clientes que volvieron (2 o más sellos por citas o un servicio gratis ya usado). Una consulta (`db/queries/loyalty/metrics.sql`). El prompt del frontend suma la sección de cifras (punto 7) |
| FID-FE ✅ | Prompt del frontend (`loyalty-frontend-prompt.md`) | Configuración del programa, tarjeta en la ficha del cliente, «Mis sellos» del cliente, canje en la reserva y texto en la página pública. Se entrega al terminar FID-4 |

Orden: FID-0 → FID-1 → FID-2 → FID-3 → FID-4 (con el prompt del frontend) → FID-5 → FID-6 → FID-7.
FID-1 a FID-4 son la versión mínima útil; FID-5 a FID-7 pueden ir en un segundo PR.

## 5. Modelo de datos propuesto

- `loyalty_programs`: `id`, `business_id` (único), `stamps_required` (2–50),
  `earn_scope` (`ALL` | `SERVICES`), `reward_scope` (`ALL` | `SERVICES`), `active`, `activated_at`,
  `created_at`, `updated_at`.
- `loyalty_program_services`: `business_id`, `service_id`, `kind` (`EARN` | `REWARD`); clave
  `(business_id, service_id, kind)`; el servicio debe ser del mismo negocio (FK compuesta).
- `loyalty_stamps`: `id`, `business_id`, `customer_id`, `appointment_id` (único, nulo en ajustes
  manuales), `source` (`APPOINTMENT` | `MANUAL`), `delta` (+1 / −1 en ajustes), `reward_id` (el
  premio al que se sumó), `created_by`, `reason`, `created_at`.
- `loyalty_rewards`: `id`, `business_id`, `customer_id`, `status` (`AVAILABLE` | `RESERVED` |
  `REDEEMED`), `appointment_id` (nulo si está disponible; índice único parcial cuando no es nulo),
  `earned_at`, `redeemed_at`.
- Índices por `(business_id, customer_id)`; toda consulta filtra por `business_id`.

## 6. Pruebas

- Unitarias del dominio: conteo de sellos, creación de premios, cambio de N, pausa, servicios que
  suman o no, ajuste manual.
- Integración con PostgreSQL: completar → sello → premio; canje → completar (gastado), cancelar y
  `NO_SHOW` (devuelto); reprogramar conserva el premio; **concurrencia**: dos reservas con el mismo
  premio, solo una lo aparta.
- Seguridad: aislamiento entre negocios (sellos, premios y configuración), roles (un profesional no
  configura el programa), el cliente solo ve sus propias tarjetas.
- Contrato OpenAPI de los endpoints nuevos y del campo de canje.
- Worker: aviso diario solo con citas pendientes, una vez por profesional y día, en la zona horaria
  del negocio.
- Resultados reales en `docs/testing/test-results.md`.

## 7. Riesgos

- **Citas sin cerrar:** el sello depende de que el profesional complete la cita (D2). Lo mitiga el
  aviso diario (D6) y la vista de citas por cerrar en la agenda.
- **Costo de WhatsApp:** cada aviso de premio consume del tope del plan; se compensa con el correo.
- **Plantilla de Meta:** hasta que Meta apruebe `premio_fidelidad`, el aviso por WhatsApp va por
  Evolution o solo por correo.
- **Ficha por celular:** si un cliente cambia de celular, el negocio ve dos fichas; la unión de
  fichas queda fuera de esta fase.
- **Celular de otra ficha:** una cuenta que reserva en la app con un celular que ya es de la ficha
  de otra cuenta no recibe ficha (regla existente de scheduling), así que esas citas no suman sellos.

## 8. Preguntas abiertas

- P80: ✅ aprobada por el usuario (2026-12-19): correo a las 20:00 hora del negocio, al profesional
  si tiene cuenta y si no al dueño.
- P81: ✅ textos aprobados por el usuario (2026-12-19). Falta crear la plantilla
  `premio_fidelidad` en la cuenta real de Meta y su aprobación.
