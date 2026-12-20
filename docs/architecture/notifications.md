# Notificaciones: WhatsApp, correo y push

Estado: **Fase 7 en curso** (T7.1–T7.9 implementadas: §7–§14). ADR-0008, ADR-0009, ADR-0010 (push
aplazada por ADR-0019).

## 1. Principios

- **Una reserva nunca falla porque falle una notificación.** Los envíos son jobs River encolados
  en la misma transacción que el cambio de la cita (`InsertTx`) y se procesan en `cmd/worker`.
- Toda notificación es **idempotente**: clave `appointmentId:evento:version:canal`, única en
  `notification_messages` y en River (`UniqueOpts`).
- Toda notificación se re-evalúa al ejecutarse: si la cita cambió (versión distinta, cancelada,
  ya pasó), el job termina como `SKIPPED` sin enviar.

## 2. Eventos y canales

| Evento de dominio | Profesional | Cliente |
|---|---|---|
| `AppointmentBooked` | Push | WhatsApp (plantilla de creación) + push |
| Recordatorio (`inicio − 24 h`) | — | WhatsApp con botones Confirmar / Cancelar + push |
| `AppointmentConfirmed` | Push | — (confirmación ya visible en la app) |
| `AppointmentCancelled` | Push | WhatsApp + push (si no canceló el propio cliente) |
| `AppointmentRescheduled` | Push | WhatsApp + push |
| `AppointmentReassigned` (otro barbero) | Push | WhatsApp + push (el cliente eligió el barbero) |
| Iniciada, completada, no asistió | — | — |

## 3. WhatsApp (Meta Cloud API)

- **Número central de la plataforma** (ADR-0009). Cada plantilla incluye el nombre del negocio
  como variable: "{{negocio}}: tu cita de {{servicio}} es el {{fecha}} a las {{hora}}".
- Mensajes iniciados por la empresa → **solo plantillas aprobadas** (categoría *utility*).
  Plantillas versionadas en código (nombre + idioma + parámetros) y registro de cuáles están
  aprobadas por ambiente.
- **Consentimiento** (decisión del usuario, 2026-11-24): **agendar una cita es la aceptación del
  cliente a recibir WhatsApp sobre esa cita**, tanto si reserva en la app como si el barbero lo
  agenda a mano. La evidencia es el evento `CREATED` de la cita (quién la creó, con qué rol y
  cuándo). Solo mensajes de la cita (utility), nunca publicidad. El cliente podrá apagar los
  recordatorios (T7.7). Ver P41 (revisión legal antes de PROD).
- **Botones interactivos**: plantilla con botones *quick reply* cuyo `payload` es un token opaco
  de un solo uso (`appointment_action_tokens`), no el ID de la cita. Al recibir la respuesta:
  validar firma del webhook → token existe, no usado, no expirado, versión de cita vigente, y el
  `wa_id` remitente coincide con el teléfono destino → ejecutar `ConfirmAppointment` /
  `CancelAppointment` con actor `CUSTOMER` vía WhatsApp → responder con mensaje de sesión.
- **Webhooks** (`POST /webhooks/whatsapp`):
  1. Verificación `GET` con `hub.verify_token` (secreto por ambiente).
  2. Validar `X-Hub-Signature-256` (HMAC-SHA256 con App Secret) sobre el cuerpo crudo.
  3. Insertar en `webhook_events (provider, event_id)` — duplicado → 200 sin reprocesar.
  4. Encolar job `ProcessWhatsAppWebhook` y responder 200 rápido (< 1 s).
  5. Estados de entrega (`sent`, `delivered`, `read`, `failed`) actualizan `notification_messages`.
- **Reintentos**: River con backoff exponencial; errores 4xx no recuperables (número inválido,
  plantilla rechazada) → `FAILED` sin reintento; 429/5xx → reintento (máx. 8 intentos).
- **Control de costos**: solo eventos de la tabla anterior; sin mensajes de marketing; tope diario
  configurable por negocio y global; métrica de mensajes por negocio/mes; kill switch por
  ambiente (`WHATSAPP_ENABLED=false` en DEV; en QA solo números de prueba en lista blanca).

## 4. Push (Expo Push Notifications — ADR-0010)

- Las apps registran el `ExpoPushToken` tras login (`POST /me/devices`), lo renuevan al abrir la
  app y lo eliminan al cerrar sesión (`DELETE /me/devices/{id}`).
- Envío por lotes a la API de Expo con *access token* de Expo (secreto por ambiente); procesamiento
  de *push receipts* en un job diferido; `DeviceNotRegistered` → revocar token.
- Payload sin datos sensibles: texto breve + `appointmentId` para navegación.

## 5. Jobs River

| Job | Disparo | Unicidad | Notas |
|---|---|---|---|
| `SendWhatsAppMessage` | Evento de cita | `idempotency_key` | Reintentos con backoff |
| `SendPushNotification` | Evento de cita | `idempotency_key` | Lotes a Expo |
| `AppointmentReminder` | Programado `inicio − 24 h` | `appointmentId + version` | Al ejecutar, verifica estado/versión; si obsoleto → descarta. Al cancelar/reprogramar, además se cancela el job anterior (limpieza). |
| `ProcessWhatsAppWebhook` | Webhook recibido | `event_id` | |
| `CheckPushReceipts` | 15 min tras envío | por lote | |
| `CleanupExpired` | Periódico (diario) | — | Sesiones, tokens, idempotency keys |

Colas separadas (`notifications`, `maintenance`) para que un proveedor lento no retrase la
limpieza. Los resultados quedan en `notification_messages` y en las tablas de River.

## 6. Preferencias

El cliente puede desactivar recordatorios por canal. Las notificaciones transaccionales críticas
(cancelación por parte del negocio) se envían por al menos un canal disponible.

## 7. Implementación (T7.1)

- **Módulo `notifications`** (dominio, aplicación, `infrastructure/{postgres,worker,simulated}`,
  `interfaces/http`). Lee a `scheduling` solo por su contrato.
- **Encolado en la transacción del cambio:** `scheduling` avisa cada evento grabado a un
  `scheduling.EventListener` (contrato) dentro de su transacción; `notifications` lo implementa:
  calcula los mensajes (`domain.Plan`), los inserta en `notification_messages` y encola un job
  `notifications.send_message` por mensaje con `InsertTx`. Si el cambio se deshace, el mensaje y el
  job también (probado con PostgreSQL real y con una mutación).
- **Una sola vez:** `UNIQUE (event_id, channel, recipient_role)`; el job es único por mensaje; el
  envío solo actúa sobre mensajes `PENDING` y el `UPDATE` final exige `status = 'PENDING'`.
- **Revalidación al enviar** (`domain.Stale`): la cita ya empezó → `APPOINTMENT_PASSED`; salvo el
  aviso de cancelación, si la cita se canceló → `APPOINTMENT_CANCELLED` y si cambió de hora o de
  barbero → `APPOINTMENT_CHANGED` (el cambio posterior tiene su propio mensaje). Una confirmación
  no invalida el mensaje.
- **Interruptor por ambiente:** `WHATSAPP_ENABLED` (falso por defecto: DEV) y `WHATSAPP_ALLOWLIST`
  (E.164; si se define, solo esos números). QA: encendido con el envío simulado hasta tener las
  credenciales de Meta (T7.2).
- **Envío simulado:** registra el envío en el log con el número enmascarado (`+57••••••4567`) y un
  id sintético; nada sale del servidor.
- **Reintentos:** River, 8 intentos con backoff; error permanente (`DeliveryError.Permanent`) o
  último intento → `FAILED`; cada intento guarda su código de error.
- **Vista del personal:** `GET /api/v1/business/{businessId}/appointments/{appointmentId}/notifications`
  con el mismo acceso que el historial (responsable todas; barbero solo su agenda, 403; otro
  negocio 404). El número se muestra enmascarado.

## 8. WhatsApp Cloud API (T7.2)

- **Cliente** `infrastructure/whatsapp` (desde BOT7 M2 usa el cliente Graph compartido
  `internal/platform/meta`, ADR-0041 §4; el error 131047 se llama ahora `WINDOW_CLOSED`): `POST {WHATSAPP_API_BASE_URL}/{WHATSAPP_GRAPH_VERSION}/{WHATSAPP_PHONE_NUMBER_ID}/messages`
  con `Authorization: Bearer <token>`, cuerpo de plantilla (`messaging_product: whatsapp`, número sin
  `+`), respuesta → `messages[0].id` (wamid) como `provider_message_id`. Timeout 15 s.
- **Plantillas en el código** (`templates.go`): en T7.2 todos los tipos enviaban `hello_world`
  para probar la conexión; desde T7.3, las plantillas de la cita (§9).
- **Clasificación de errores de Meta:**

| Situación | Código guardado | ¿Reintenta? |
|---|---|---|
| Token inválido o vencido (190, 401) | `AUTH_FAILED` | Sí: al reemplazar el token salen los pendientes |
| Límite de envío (4, 80007, 130429, 131048, 131056, 429) | `RATE_LIMITED` | Sí |
| Falla de Meta (1, 2, 131000, 5xx) o sin conexión | `PROVIDER_ERROR` / `PROVIDER_UNREACHABLE` | Sí |
| Sin permiso (10, 200, 403) | `PERMISSION_DENIED` | Sí (es configuración) |
| No es destinatario registrado del número de prueba (131030) | `RECIPIENT_NOT_ALLOWED` | No |
| El número no puede recibir (131026) | `RECIPIENT_UNAVAILABLE` | No |
| Plantilla inexistente o mal formada (132xxx) | `TEMPLATE_INVALID` | No |
| Otro 4xx | `META_<código>` | No |

- **Secretos:** el token solo viaja en la cabecera. Los errores guardan el código numérico y el
  `fbtrace_id` de Meta, nunca su texto (puede citar el número) ni la URL. Al arrancar se registra
  solo qué proveedor se usa (`meta` o `simulated`), la versión y cuántos números hay en la lista
  blanca.
- **Configuración:** sin `WHATSAPP_ACCESS_TOKEN` → envío simulado. Con token: el identificador del
  número es obligatorio y numérico, y **fuera de producción `WHATSAPP_ALLOWLIST` es obligatorio**
  (la aplicación no arranca sin ella). En QA las credenciales están en `/opt/booking/qa/.env` y el
  compose solo se las pasa al **worker** (la API no envía).

## 9. Plantillas de la cita (T7.3)

Textos aprobados por el usuario el 2026-11-25 y creados por él en Meta (categoría **Utilidad**,
idioma `es`, variables numéricas). Los parámetros se llenan al enviar con el estado actual de la
cita (`scheduling.AppointmentState`: cliente, servicio del snapshot, barbero, negocio, zona y
motivo); la fecha va en la zona del negocio y en español: *"martes 2 de diciembre, 10:00 a. m."*.

| Tipo | Plantilla | Parámetros |
|---|---|---|
| `APPOINTMENT_CREATED` (el cliente reservó) | `cita_agendada` | cliente, negocio, servicio, barbero, fecha |
| `APPOINTMENT_CREATED_BY_BUSINESS` (P40) | `cita_agendada_negocio` + botón estático "Descargar la app" → `https://<dominio>/app` | cliente, negocio, servicio, barbero, fecha |
| `APPOINTMENT_CANCELLED` (por el negocio) | `cita_cancelada` | cliente, negocio, servicio, fecha, motivo |
| `APPOINTMENT_RESCHEDULED` | `cita_reprogramada` | cliente, servicio, negocio, nueva fecha, barbero |
| `APPOINTMENT_REASSIGNED` | `cita_cambio_barbero` | cliente, servicio, negocio, fecha, nuevo barbero |

- Cada parámetro se limpia para Meta: sin saltos de línea ni tabulaciones, sin espacios repetidos,
  máximo 120 caracteres, nunca vacío (`-`; motivo vacío → "Sin motivo indicado").
- **`GET /app`**: destino del botón. Con `APP_DOWNLOAD_URL` (https) redirige (302) a la tienda; sin
  ella muestra un aviso "la app estará disponible muy pronto". El enlace de la plantilla no cambia
  cuando la app se publique.
- **Botones Confirmar / Cancelar:** solo en el recordatorio (T7.4), decisión del usuario
  2026-11-25; necesitan el webhook (T7.5).
- Si una plantilla no existe o no está aprobada, Meta responde 132xxx → `FAILED TEMPLATE_INVALID`
  sin reintento.

## 10. Recordatorios (T7.4)

Decisiones del usuario (2026-11-25): texto y botones aprobados; **sin recordatorio si la cita está
confirmada** (las manuales nacen confirmadas); **si se agenda dentro de la ventana, el recordatorio
sale de inmediato**.

- **Cuándo se planea:** al grabarse un cambio que deja la cita `PENDING_CONFIRMATION` (creada,
  reprogramada o reasignada), si el negocio tiene los recordatorios activos
  (`BookingPolicy.RemindersEnabled`, `ReminderHoursBefore` 1–72, 24 por defecto). Se inserta un
  mensaje `APPOINTMENT_REMINDER` con `send_at = inicio − horas` (o el momento del cambio si ya
  pasó) y su job River con `ScheduledAt` en la misma transacción. Un aviso inmediato se encola sin
  hora (no depende del reloj del cambio).
- **Al vencer** se revalida: confirmada → `SKIPPED APPOINTMENT_CONFIRMED`; cancelada, movida o ya
  empezada → `SKIPPED` con su motivo. Un recordatorio viejo nunca se envía; el cambio posterior
  planea el suyo.
- **Plantilla** `recordatorio_cita` (cliente, servicio, negocio, fecha, barbero) con botones de
  respuesta rápida "Confirmar cita" / "Cancelar cita". Sus respuestas las procesa el webhook
  (T7.5), que agregará los códigos de un solo uso.
- Unicidad: `UNIQUE (event_id, kind, channel, recipient_role)` (migración 00021): el aviso y el
  recordatorio de un mismo cambio son mensajes distintos.

## 11. Webhook de WhatsApp (T7.5)

- **`GET /webhooks/whatsapp`**: verificación de Meta. Responde el `hub.challenge` (solo un número)
  si `hub.mode=subscribe` y `hub.verify_token` coincide (comparación en tiempo constante); si no,
  403. Sin configurar → 404.
- **`POST /webhooks/whatsapp`**: solo cuerpos firmados por Meta: `X-Hub-Signature-256 = sha256=` +
  HMAC-SHA256(App Secret, cuerpo crudo), comparado en tiempo constante; si no, 401
  `INVALID_SIGNATURE` (se registra sin el cuerpo). Máximo 1 MiB. Del campo `messages` se toman:
  estados `delivered`, `read`, `failed` (con su código) y respuestas de botón (`type=button`);
  lo demás se ignora. Cada elemento se inserta en `webhook_events` (`status:<wamid>:<estado>`,
  `message:<wamid>`): un reintento de Meta no se procesa dos veces. Se encola un job
  `notifications.process_webhook_item` y se responde 200 de inmediato; un error interno → 500
  (Meta reintenta).
- **Estados de entrega:** solo hacia adelante (`SENT → DELIVERED → READ`; `SENT/DELIVERED → FAILED`).
  Índice único en `provider_message_id`.
- **Botones del recordatorio:** al enviar el recordatorio se emiten dos códigos aleatorios de 32
  bytes (43 caracteres) como `payload` de "Confirmar cita" y "Cancelar cita"; se guarda solo su
  SHA-256 en `appointment_action_tokens`, con el número destino y vencimiento = inicio de la cita.
  Al responder, en una sola transacción: el código existe, el número que respondió es el destino
  del recordatorio, se bloquean los códigos de ese recordatorio (orden fijo), no está usado ni
  vencido, la cita sigue en la misma hora y barbero; luego se confirma o cancela **como el cliente**
  (`scheduling.CustomerReplies`, con su límite de cancelación). Como los enlaces del correo
  (2026-12-15): **confirmar gasta solo su botón** (cancelar o cambiar la hora desde el mismo mensaje
  sigue sirviendo), **cancelar gasta todos** y pasado el límite de cancelación no se gasta nada.
  Un botón ya usado, uno de un mensaje cuya cita se movió o un número ajeno → "Este botón ya no es
  válido".
- **Respuesta al cliente** (mensaje de sesión, sin plantilla, dentro de las 24 h que abrió el
  cliente; job `notifications.send_reply`, misma lista blanca):

| Resultado | Texto |
|---|---|
| Confirmada | "¡Listo, {cliente}! Tu cita de {servicio} en {negocio} quedó confirmada para el {fecha}. Te esperamos." |
| Cancelada | "Tu cita de {servicio} en {negocio} del {fecha} quedó cancelada. Si quieres, puedes agendar otra desde la app." |
| Límite de cancelación | "Ya no es posible cancelar tu cita por aquí porque falta muy poco para la hora. Por favor comunícate con {negocio}." |
| Cita no activa | "Esta cita ya no está activa. Si quieres, puedes agendar una nueva desde la app." |
| Código inválido / usado / vencido / cita movida | "Este botón ya no es válido: ya respondiste o tu cita cambió. Revisa tu cita en la app o comunícate con el negocio." |

- **Configuración:** `WHATSAPP_APP_SECRET` (32 hex) y `WHATSAPP_WEBHOOK_VERIFY_TOKEN` (16–200),
  los dos o ninguno; en QA solo los recibe la API.

## 12. Correos de citas (T7.6, ADR-0019)

- **Canal `EMAIL`** junto a `WHATSAPP`: los mismos mensajes, jobs, reintentos, revalidación de la
  cita antes de enviar y lista de envíos de la cita (`GET …/notifications`, dirección enmascarada
  `l•••@gmail.com`). Interruptor `NOTIFICATIONS_EMAIL_ENABLED` (activo por defecto). SMTP del
  ambiente (Mailpit en QA; remitente `Booka QA`); proveedor de PROD pendiente (P13).
- **Destinatarios** (decisiones del usuario, 2026-11-25):

| Cambio | Cliente (WhatsApp) | Cliente (correo) | Barbero (correo) |
|---|---|---|---|
| Agendada por el cliente | ✅ | ✅ | ✅ "Nueva cita" |
| Agendada por el negocio | ✅ (con enlace de la app) | ✅ | — |
| Reprogramada por el cliente | ✅ | ✅ | ✅ "Cita reprogramada" |
| Reprogramada o reasignada por el negocio | ✅ | ✅ | — |
| Cancelada por el negocio | ✅ | ✅ (con motivo) | — |
| Cancelada por el cliente | — | ✅ comprobante (`APPOINTMENT_CANCELLED_BY_CUSTOMER`) | ✅ "Cita cancelada" |
| Recordatorio (cita pendiente) | ✅ con botones | ✅ (sin botones hasta T7.7) | — |

  Al barbero solo se le avisa lo que hizo el cliente.
- **Dirección:** se resuelve al enviar y se guarda en el mensaje. Cliente: el correo que registró
  el negocio en su ficha; si no hay, el de su cuenta. Barbero: el de su cuenta. Cuenta inexistente
  o deshabilitada, o sin correo → `SKIPPED NO_RECIPIENT`.
- **Contenido** (HTML con versión de texto, `multipart/alternative`; todo valor escapado por
  `html/template`): marca Booka, encabezado morado con el negocio, título, estado de la cita
  (pendiente de confirmar, confirmada, cancelada…), servicio, fecha y hora en la zona del negocio,
  barbero, dirección con enlace a Google Maps (coordenadas o dirección), motivo de cancelación,
  políticas del negocio (límites de cancelación y reprogramación) y contacto (teléfono y enlace de
  WhatsApp); pie "Agendado con Booka" y "Descarga la app" si `APP_DOWNLOAD_URL` está configurado.
  El correo del barbero lleva cliente, servicio, fecha y hora (sin teléfono del cliente ni
  políticas).

| Tipo | Asunto |
|---|---|
| Agendada (cliente o negocio) | "Tu cita en {negocio} está agendada" |
| Cancelada (por el negocio o por el cliente) | "Tu cita en {negocio} fue cancelada" |
| Reprogramada | "Tu cita en {negocio} cambió de hora" |
| Cambio de especialista | "Tu cita en {negocio} tiene otro especialista" |
| Recordatorio | "Recordatorio: tu cita en {negocio} es el {fecha}" |
| Barbero: nueva / cancelada / reprogramada | "Nueva cita: {cliente}, {fecha}" / "Cita cancelada: …" / "Cita reprogramada: …" |

- **Errores:** dirección mal formada o respuesta 5xx del servidor SMTP → `FAILED` sin reintento
  (`INVALID_EMAIL`, `SMTP_5xx`); lo demás se reintenta (`SMTP_ERROR`).

- **Aviso de premio de fidelización (FID-5, ADR-0043):** cuando la cita completada llena la
  tarjeta de sellos del negocio, loyalty llama a `LoyaltyRewardEarned` (contrato
  `loyalty/contract.RewardListener`, dentro de la transacción de la cita) y se encolan
  `LOYALTY_REWARD_EARNED` por WhatsApp (si la cita tiene teléfono) y por correo al cliente. El
  WhatsApp cuenta para el tope del plan (Booka Gratis o tope agotado: solo correo) y ambos respetan
  las preferencias del cliente; se omite (`CHANGED`) si al enviarlo la cita ya no está completada.
  Correo: asunto «¡Ganaste un servicio gratis en {negocio}!», botón «Reservar mi servicio gratis»
  hacia `PUBLIC_APP_URL/{slug}`. Meta: plantilla `tarjeta_sellos_completa` ({{1}} nombre, {{2}} servicio, {{3}} negocio, {{4}} fecha de la cita);
  Evolution: texto con «Reserva aquí: PUBLIC_APP_URL/{slug}». **Textos aprobados por el usuario
  el 2026-12-19 (P81):**
  - Correo: título «¡Ganaste un servicio gratis!»; «Hola {nombre}, con esta visita completaste tu
    tarjeta de sellos de {negocio}. Tu próximo servicio es gratis: al agendar, elige «Usar mi
    premio».»; nota «Inicia sesión con tu cuenta de Booka para usar tu premio.» (sin la página del
    cliente: «Puedes hacerlo desde la app de Booka.»).
  - Plantilla Meta `premio_fidelidad` (categoría UTILITY, español): «¡Hola {{1}}! Completaste tu
    tarjeta de sellos en {{2}} y ganaste un servicio gratis. Resérvalo en la app de Booka o en la
    página de {{2}}: al agendar, elige «Usar mi premio».»
  - Evolution: «¡Hola {nombre}! Completaste tu tarjeta de sellos en *{negocio}* y ganaste un
    servicio gratis 🎉 / Resérvalo cuando quieras: al agendar, elige «Usar mi premio». / Reserva
    aquí: {enlace}».
  - Plantilla creada en la cuenta real de Booka el 2026-12-19 (`es`). Meta la aprobó el mismo día pero la reclasificó de UTILITY a **MARKETING** (tarifa de marketing y límites de frecuencia de Meta). **Ya no se usa.**
  - **Plantilla vigente `tarjeta_sellos_completa`** (UTILITY, `es`; pedida por el usuario el
    2026-12-19 para que sea de utilidad): «Hola {{1}}, tu cita de {{2}} en {{3}} del {{4}} quedó
    registrada como atendida. Con ella completaste los sellos de tu tarjeta en este negocio y tu
    cuenta tiene 1 premio disponible. Lo verás con la opción «Usar mi premio» la próxima vez que
    agendes allí.» Sin «gratis», exclamaciones ni invitación a reservar (lo que Meta toma como
    marketing). Creada el 2026-12-19 (id 4405465903078151); **Meta la aprobó como UTILITY** el mismo día.
  - Hasta que Meta apruebe `tarjeta_sellos_completa`, con `WHATSAPP_PROVIDER=meta` el WhatsApp del
    aviso falla (`FAILED`) y el correo sale igual.
  Los premios por ajuste manual o por bajar los sellos requeridos
  no se avisan.

- **Aviso de lista de espera (LE-3, ADR-0044):** cuando la lista ofrece una hora liberada a una
  anotación (`waitlist_offers`, turnos de 3), waitlist llama a `WaitlistOfferMade` (contrato
  `waitlist/contract.OfferListener`, en la transacción de la oferta) y se encolan
  `WAITLIST_SLOT_AVAILABLE` por correo (enseguida) y por WhatsApp si hay teléfono (entre las 21:00 y
  las 7:00 del negocio queda para las 7:00). Los mensajes llevan `waitlist_offer_id` en lugar de cita
  y evento (migración 00079; uno por oferta y canal). Al enviar se pregunta a waitlist si la oferta
  sigue válida (anotación activa y hora libre); si no, se omite con `WAITLIST_OFFER_GONE`. El
  WhatsApp cuenta para el tope del plan; ambos respetan las preferencias del cliente si tiene cuenta.
  Destinatario del correo: el del cliente del negocio o, si no tiene, el de la cuenta.
  - Correo: asunto «Se liberó un horario en {negocio}», título «Se liberó un horario», «Hola
    {nombre}, se liberó un horario que estabas esperando en {negocio}. También avisamos a otras
    personas de la lista de espera: si te sirve, resérvalo pronto. Si ya no lo necesitas, puedes
    salir de la lista de espera desde la app de Booka.», detalles (servicio, profesional, fecha),
    botón «Reservar este horario» hacia
    `PUBLIC_APP_URL/{slug}?date=AAAA-MM-DD&professionalId=…&serviceId=…` y pie «Recibes este correo
    porque estás en la lista de espera de {negocio}.».
  - Evolution: «Hola {nombre}, se liberó un horario que estabas esperando en *{negocio}*.» + detalles
    + «También avisamos…» + «Reserva aquí: {enlace}» + la línea para salir de la lista.
  - Meta: plantilla `horario_disponible` (UTILITY, `es`; **aún no creada**, ver P82): {{1}} nombre,
    {{2}} negocio, {{3}} servicio, {{4}} fecha y hora, {{5}} profesional. Texto propuesto: «Hola
    {{1}}, estás en la lista de espera de {{2}} y se liberó un horario para {{3}}: {{4}} con {{5}}.
    Si te sirve, resérvalo en la app de Booka; también avisamos a otras personas de la lista. Si ya
    no lo necesitas, puedes salir de la lista desde la app.» Hasta que exista y Meta la apruebe, con
    `WHATSAPP_PROVIDER=meta` el WhatsApp falla (`FAILED`) y el correo sale igual.

- **Invitación a calificar (2026-11-28, ADR-0021):** al quedar COMPLETED una cita de un cliente con
  cuenta sale un correo `APPOINTMENT_REVIEW_REQUEST` (sin WhatsApp ni aviso al barbero) con el
  botón «Calificar» hacia `APPOINTMENT_REVIEW_URL?appointmentId=…`; sin esa URL invita a calificar
  desde «Mis citas». Se omite (`CHANGED`) si al enviarlo la cita ya no está completada; respeta la
  preferencia de correo del cliente. Texto aprobado por el usuario el 2026-11-28 (P45): asunto
  «¿Cómo te fue en {negocio}?», título «Cuéntanos cómo te fue», «Hola {nombre}, gracias por tu
  visita. Califica a {negocio} y a quien te atendió: tu opinión ayuda a otros clientes y al
  negocio.», botón «Calificar» y la nota «Inicia sesión con tu cuenta de Booka para calificar.
  Tienes 30 días.».

## 13. Acciones desde el correo (T7.7, ADR-0019)

- **Botones del correo al cliente** sobre una cita activa (agendada, reprogramada, cambio de
  especialista, recordatorio): **Confirmar cita** (solo si está pendiente de confirmar),
  **Reagendar** y **Cancelar cita**. No los llevan los correos de cancelación ni los del
  especialista.
- **Códigos de un solo uso** (`appointment_action_tokens`, acción `RESCHEDULE` nueva, migración
  00024): 32 bytes aleatorios, solo su SHA-256 guardado, ligados al mensaje y a la dirección,
  vencen al inicio de la cita. Quien tiene el código actúa como el cliente, con sus reglas
  (límites de cancelación y reprogramación).
- **Dos toques** (decisión del usuario): `GET /citas/confirmar|cancelar|reagendar?token=…` solo
  muestra la cita y un botón (los revisores de enlaces de Outlook, antivirus o pasarelas abren los
  enlaces); el botón hace `POST` y ahí ocurre el cambio. Páginas HTML con la marca Booka, sin
  scripts; CSP `default-src 'none'; style-src 'unsafe-inline'; form-action 'self'`,
  `Referrer-Policy: no-referrer`, `no-store`, `noindex`; límite estricto por cliente (el de
  autenticación). Toda página responde 200 y dice qué pasó (incluido "Este enlace ya no es
  válido").
- **Reglas:** confirmar gasta solo su enlace (luego aún se puede cancelar desde el mismo correo);
  cancelar o cambiar la hora gasta todos los enlaces del correo; un enlace de otra acción, usado,
  vencido o de una cita que cambió desde el correo → inválido; los enlaces de un correo se
  bloquean juntos (orden fijo), así que dos usados a la vez aplican uno solo; horario tomado o
  límite pasado → el enlace sigue válido.
- **Reagendar:** si `APPOINTMENT_RESCHEDULE_URL` está configurado, el botón abre esa página del
  frontend con `?token=`; si no, la página de la API indica usar la app. API para el frontend
  (pública, el código es la credencial):
  - `POST /api/v1/appointment-links/lookup {token, action}` → `outcome` (null si se puede usar),
    datos de la cita (`businessSlug`, `serviceId`, `professionalId`, `startAt`, `timeZone`,
    límites) para consultar `GET /api/v1/businesses/{slug}/availability`;
  - `POST /api/v1/appointment-links/apply {token, action, startAt?}` → `CONFIRMED`, `CANCELLED`,
    `RESCHEDULED`, `CUTOFF_PASSED`, `SLOT_UNAVAILABLE`, `RESCHEDULE_LIMIT_REACHED` (T7.8),
    `NOT_ACTIVE` o `INVALID`.
- **Límite de reprogramaciones (T7.8):** el correo no lleva **Reagendar** si el cliente ya usó
  los cambios que permite el negocio, y las políticas del correo dicen cuántos le quedan; un
  enlace anterior responde `RESCHEDULE_LIMIT_REACHED` ("Ya no puedes cambiar la hora por aquí")
  sin gastarse: el mismo correo aún sirve para confirmar o cancelar. `lookup` devuelve
  `maxCustomerReschedules` y `customerReschedules`.
- **Configuración:** `PUBLIC_API_URL` (origen público de la API; https en QA/PROD; en QA sale de
  `SITE_DOMAIN`) y `APPOINTMENT_RESCHEDULE_URL` (opcional, https).

## 14. Preferencias y control de costos (T7.9, P16)

- **Cliente** (por cuenta, en todos los negocios): WhatsApp y/o correo (**al menos uno**: 400
  `AT_LEAST_ONE_CHANNEL`) y recordatorios sí/no. `GET/PUT /api/v1/me/notification-preferences`.
  Sin elegir, todo activo. Los clientes agendados a mano sin cuenta reciben ambos canales.
- **Especialista**: correos de citas sí/no por perfil; lo cambian **el propio especialista o el
  dueño** (otro especialista 403; quien no es miembro 404).
  `GET/PUT /api/v1/business/{id}/professionals/{pid}/notification-preferences`.
- **Tope de WhatsApp** (lo paga la plataforma): mensajes enviados por negocio en el mes calendario
  (UTC). El administrador de Booka fija el de cada negocio (0–100000; 0 = sin WhatsApp) en
  `GET/PUT /api/v1/admin/businesses/{id}/whatsapp-limit`, que también muestra el consumo del mes;
  sin tope propio rige **el del plan del negocio** (fase PG, ADR-0042: Solo 500, Pro 1.200,
  Premium 2.000, Gratis 0 = solo correo) y, sin plan (demo), `WHATSAPP_MONTHLY_LIMIT` (500; 0 = sin
  tope por defecto). Tope diario de
  toda la plataforma opcional: `WHATSAPP_DAILY_LIMIT` (0 = sin tope). Los topes son
  **aproximados**: dos envíos simultáneos pueden pasarlo por los mensajes en curso.
- **Cuándo se aplica:** al enviar cada mensaje (también a los recordatorios ya planificados). Un
  mensaje no deseado queda `SKIPPED` con motivo visible en el historial: `CUSTOMER_OPTED_OUT`,
  `REMINDERS_OFF`, `PROFESSIONAL_OPTED_OUT`, `MONTHLY_LIMIT_REACHED`, `DAILY_LIMIT_REACHED`.
  Llegar al tope no detiene los correos.

## 15. Evolution API, puente mientras Meta aprueba (W1, ADR-0037)

- **Proveedor** `WHATSAPP_PROVIDER=evolution` (vacío: Meta si hay token, si no el simulado;
  también `meta` o `simulated` explícitos). Variables: `EVOLUTION_API_URL` (interno,
  `http://evolution:8080`), `EVOLUTION_API_KEY` (secreto, 32–200 caracteres), `EVOLUTION_INSTANCE`
  y `EVOLUTION_SEND_INTERVAL_SECONDS` (0–120, 4 por defecto). Fuera de producción la lista blanca
  es obligatoria. Solo el worker las recibe.
- **Envío** (`infrastructure/evolution`): `POST /message/sendText/{instancia}` con la cabecera
  `apikey`, número sin `+` y `linkPreview: false`; el id es `key.id` (201). Un envío a la vez
  (el job cancelado deja de esperar su turno), con una pausa mínima más una parte aleatoria de
  hasta la mitad.
- **Textos** (sin plantillas): los de §9 con "especialista", el negocio en negrita y la nota "Este
  número solo envía avisos de tus citas de Booka y no lee respuestas". Los valores se limpian: una
  línea, sin marcas de formato de WhatsApp (`*`, `_`, `~`, `` ` ``), máximo 120 caracteres, nunca
  vacíos.
- **Enlaces en lugar de botones** (`Deps.WhatsAppLinks`, solo con Evolution): los mensajes al
  cliente sobre una cita activa llevan los enlaces de un solo uso del correo (§13: confirmar si
  está pendiente, cambiar la hora si el límite lo permite, cancelar con su límite de horas), y el
  de la cita agendada por el negocio lleva "Descarga la app" (`/app`). Mismas reglas y páginas de
  dos toques que el correo; los códigos quedan ligados al mensaje y al número.
- **Errores:**

| Respuesta de Evolution | Código | ¿Reintenta? |
|---|---|---|
| 400 con `exists:false` (el número no tiene WhatsApp) | `RECIPIENT_UNAVAILABLE` | No |
| 400 "Connection Closed" | `INSTANCE_DISCONNECTED` | Sí |
| 401 / 403 (API key) | `AUTH_FAILED` | Sí |
| 404 (instancia inexistente) | `INSTANCE_NOT_FOUND` | Sí |
| 500 (p. ej. teléfono no vinculado) | `PROVIDER_ERROR` | Sí |
| Sin conexión | `PROVIDER_UNREACHABLE` | Sí |
| 503 `LICENSE_REQUIRED` (Evolution 2.4 sin licencia) | `PROVIDER_ERROR` | Sí |
| Otro 4xx | `EVOLUTION_<código>` | Sí |

- **Vigilancia:** el worker consulta `GET /instance/connectionState/{instancia}` al arrancar y
  cada 15 minutos; si no es `open`, registra el error "whatsapp phone not linked".
- **Sin estados de entrega** en esta etapa: el webhook de Evolution (W2) solo recibe las respuestas
  a los botones, y el historial queda en `SENT`.
- Operación (crear la instancia, vincular el número, licencia, volver a Meta):
  `docs/operations/whatsapp-evolution.md`.

### 15.1 Botones de respuesta (W2, ADR-0038, Evolution 2.4)

- **Interruptor** `EVOLUTION_BUTTONS` (worker; apagado: enlaces como arriba). Requiere
  `EVOLUTION_WEBHOOK_TOKEN` (secreto, 32–200 caracteres, en la API y el worker) y
  `EVOLUTION_WEBHOOK_URL` (`http://booka-api:8080/webhooks/evolution`).
- **Envío:** `POST /message/sendButtons/{instancia}` con título por tipo de aviso ("Recordatorio de
  cita", "Nueva cita"…), el mismo texto sin enlaces (con el límite para cancelar y "Descarga la
  app"), el pie "Booka · Toca un botón para responder" y hasta 3 botones `reply`, en orden:
  **✅ Confirmar** (pendiente), **🔄 Cambiar hora** (si el límite del negocio lo permite) y
  **❌ Cancelar**. El id de cada botón es el código de un solo uso de §13. Un mensaje sin acciones
  (cancelación, profesional) va como texto. Si Evolution responde 400/422 a los botones, el mismo
  mensaje sale como texto con enlaces.
- **Respuestas:** `POST /webhooks/evolution` (interno; Caddy responde 404 desde internet). Exige la
  cabecera `X-Booka-Webhook-Token` (comparación en tiempo constante; 401 si falta) y, si
  `EVOLUTION_INSTANCE` está en la API, solo acepta esa instancia. Toma `messages.upsert` que no son
  propios, con `buttonsResponseMessage.selectedButtonId` (o `templateButtonReplyMessage` /
  `interactiveResponseMessage`) y el número de `remoteJid` o `remoteJidAlt` terminado en
  `@s.whatsapp.net` (WhatsApp puede usar LID). Lo demás no produce nada. Más de 256 KB: 200 sin
  leer. El cuerpo nunca se registra en logs (trae número, nombre y la API key de Evolution).
- Cada respuesta es un `WebhookItem` `BUTTON` con id `evolution:<key.id>`, por la misma cola y
  lógica de §3 (T7.5): una sola vez, código + número, en una transacción, y respuesta al cliente.
  **Confirmar** gasta solo su botón y **Cancelar** todos (como los enlaces). **Cambiar hora** no gasta nada:
  responde con el enlace de la página de reagendar del mismo código (`Deps.RescheduleLink`), o
  con "Ya cambiaste la hora… las veces que permite" / "ya no está activa".
- **Configuración del webhook:** el worker llama `POST /webhook/set/{instancia}` (solo
  `MESSAGES_UPSERT`, con la cabecera y el secreto) al arrancar y cada 15 minutos; si falla,
  registra "whatsapp webhook not configured".

## 16. Avisos de la suscripción a los dueños (ADR-0025, fase PG)

Correos del módulo de suscripciones (`subscriptions/infrastructure/notice`), uno por cada OWNER
activo, en cola River (`subscriptions.notice`):

| Aviso | Cuándo |
|---|---|
| `TRIAL_ENDING` | 2 días antes del fin de la demo (menciona Booka Gratis) |
| `PAYMENT_FAILED` | cada cobro de renovación fallido |
| `EXPIRED` | el negocio pasó a Booka Gratis (fin de la demo o del plan; PG-B3) |
| `RENEWAL_CANCELED` | el dueño canceló la renovación |
| `INACTIVE` | 6 meses sin que un miembro entre (Booka Gratis); dice la fecha del archivo (PG-B6) |

`DELETION_WARNING` ya no se envía: desde la fase PG nada se borra por vencimiento. Los textos de
`EXPIRED` e `INACTIVE` los aprobó el usuario el 2026-12-18 (P77 en `pending-questions.md`).

