# ADR-0039: Asistente de WhatsApp con IA (módulo `assistant`)

- **Estado:** Aceptado (2026-12-17, aprobado por el usuario en BOT0).
- **Relacionado:** ADR-0040 (un número de WhatsApp por negocio), ADR-0037 y ADR-0038 (Evolution),
  ADR-0004 (doble reserva), ADR-0007 (aislamiento multiempresa), ADR-0008 (River), ADR-0023
  (planes). Plan completo: `docs/plan/assistant-plan.md`.

## Contexto

El usuario quiere ofrecer, **incluido en los planes**, un asistente que atienda el WhatsApp de cada
negocio: que entienda texto y notas de voz, responda con datos reales del negocio y agende,
reagende y cancele citas. Decisiones del usuario (2026-12-17): número por negocio, incluido en los
planes, modelo de IA elegido en el piloto, ciclo del agente en el worker Go, conversaciones 90
días, cualquier miembro del equipo atiende, transcripción con API externa, audios de hasta 2
minutos, respuestas solo en texto, recordatorios desde el número de Booka, sin WhatsApp vinculado
no hay asistente. Revisión del 2026-12-17: el cliente reserva **sin iniciar sesión**; el asistente
**reconoce** a quien ya es cliente; si el cliente no pide un profesional, el asistente le sugiere
**la cita más cercana** que se ajuste a lo que necesita; la cita queda **sin confirmar** (P64).

Hechos del código que condicionan el diseño:

- `Book` y `BookManual` exigen un `identity.Principal` con usuario real; `appointments.created_by`,
  `customers.created_by` e `idempotency_keys.user_id` son llaves a `users`.
- El cliente de un negocio es `customers` (único por `business_id` + teléfono E.164) y puede no
  tener cuenta. El precedente de "actuar en nombre del cliente" es el contrato
  `scheduling/contract.CustomerReplies` (botones de WhatsApp, `actor{onBehalf: true}`).
- La disponibilidad es por profesional, servicio y día (`domain.Available`); el cliente elige
  siempre un profesional (P9).
- `notifications` no tiene paquete `contract`; el cliente de Evolution vive en su infraestructura.

## Decisión

### 1. Módulo nuevo `assistant`

Módulo del monolito (`internal/modules/assistant`) con sus capas y sus tres reglas de depguard.
Usa solo contratos: `identity`, `businesses`, `professionals`, `catalog`, `scheduling` y
`subscriptions`. Es dueño de: canales de WhatsApp de los negocios (ADR-0040), conversaciones,
mensajes, pasos a humano y consumo.

### 2. Flujo

```
Evolution (instancia del negocio) → POST /webhooks/evolution/assistant (secreto propio)
  → guardar el mensaje una vez (id de WhatsApp) → River "assistant.process_message"
  → [audio] descargar → transcribir → descartar el audio
  → Claude (API de Mensajes) + herramientas → respuesta por la misma instancia
```

- Cola River propia **`assistant`**: una conversación se procesa en orden (un trabajo a la vez por
  conversación) y no compite con las notificaciones.
- Mensajes que llegan mientras se responde se agrupan en el siguiente turno.

### 3. El negocio y el cliente nunca los decide el modelo

- `business_id` sale de la **instancia** que recibió el mensaje (ADR-0040).
- El cliente es el `customers` del negocio con el **teléfono del remitente** (E.164). El mensaje
  llega desde ese número de WhatsApp, así que el teléfono queda comprobado para el asistente.
  **No hace falta cuenta ni iniciar sesión.** Si no existe, el asistente pide el nombre y lo crea
  al agendar.
- **Cliente que ya se reconoce:** si el teléfono ya es cliente del negocio, el asistente lo saluda
  por su nombre y usa su historial en ese negocio (últimos servicios y profesionales) para
  sugerir, por ejemplo, "¿lo mismo de la última vez con Laura?". Solo ve el historial de ese
  cliente en ese negocio.
- Cada herramienta recibe esos dos valores del servidor, no del modelo.

### 4. Actor "asistente" en `scheduling`

Contrato nuevo `scheduling/contract.AssistantBooking`, sin `Principal`, con las **mismas reglas que
el cliente** (no las del personal):

| Operación | Reglas |
|---|---|
| Buscar horarios | Política pública del negocio (antelación mínima, días máximos, intervalo) |
| Agendar | Hora ofrecida por el motor (ADR-0004: bloqueo de agenda y restricción de exclusión), negocio con derecho a reservas, tope de citas activas por cliente, idempotencia por id del mensaje de confirmación |
| Cancelar / reagendar | `CancellationCutoffHours`, `RescheduleCutoffHours`, `MaxCustomerReschedules` |
| Ver citas | Solo las del cliente de ese teléfono en ese negocio |

- La cita queda **`PENDING_CONFIRMATION`**, como una reserva desde la app (decisión del usuario,
  P64). La confirmación sigue el flujo de siempre: los recordatorios salen del número de Booka con
  sus botones. El botón del chat del asistente acepta la **propuesta** (crea la cita); no la
  confirma.
- Migración: `appointments.created_by` y `customers.created_by` pasan a admitir `NULL` con una
  columna `created_via` (`APP`, `STAFF`, `ASSISTANT`); la historia de la cita registra el actor
  `ASSISTANT` (`actor_user_id` ya admite `NULL`). Alternativa descartada: un usuario de sistema
  falso en `users`, que mezclaría cuentas reales con cuentas técnicas.
  *Actualización (BOT3, 2026-12-17):* la historia registra el actor `CUSTOMER` sin usuario (el
  cliente tocó el botón), como los botones de los recordatorios; el origen queda en `created_via`.
  Ver `docs/plan/decisions.md` (BOT3).
  *Actualización (BOT4, 2026-12-17):* `pasar_a_humano` (y el botón o la palabra HUMANO) deja la
  conversación en `HUMAN` y avisa por correo a dueños, recepción y auxiliares (uno por conversación
  cada 30 min). Cualquier miembro la toma, escribe desde el número del negocio (queda con su nombre)
  y la devuelve al asistente desde la bandeja del portal. Ver `docs/plan/decisions.md` (BOT4).
  *Actualización (BOT2a, 2026-12-17):* las notas de voz se transcriben en el worker antes del turno
  con OpenAI `gpt-transcribe` (Claude no recibe audio); el audio se descarga de Evolution con la
  referencia que dio el webhook, vive solo en memoria y no se guarda: queda el texto. Ver
  `docs/plan/decisions.md` (BOT2a).

### 5. Herramientas del modelo

Pequeñas, de esquema estricto (`strict: true`), cada una implementada sobre un contrato existente
o nuevo:

| Herramienta | Qué hace |
|---|---|
| `info_negocio` | Nombre, dirección, teléfono, políticas de cancelación y cambio |
| `listar_servicios` | Servicios activos con precio vigente (descuentos) y duración |
| `listar_profesionales` | Quién atiende qué servicio |
| `historial_cliente` | Nombre del cliente y sus últimas citas en el negocio (servicio, profesional, fecha) |
| `buscar_horarios` | Horarios libres de un servicio. **Con profesional pedido:** los más cercanos de ese profesional. **Sin preferencia:** los más cercanos entre todos los profesionales que hacen el servicio, ordenados por hora. En ambos casos respeta lo que pidió el cliente (día, franja, "lo antes posible", "después de las 5") |
| `proponer_cita` | Valida la elección y envía al cliente un resumen con botones **Confirmar / Cambiar** |
| `mis_citas` | Citas próximas del cliente |
| `cancelar_cita` / `reagendar_cita` | Propone y pide confirmación por botón, igual que agendar |
| `pasar_a_humano` | Marca la conversación para el equipo y avisa al negocio |

Cuando el cliente no pide profesional, el asistente propone **un profesional concreto** (el del
horario más cercano que le sirve, o el de su última cita si también está libre); la cita siempre
queda con un profesional (P9).

**Nada se crea, cancela ni mueve sin el botón del cliente.** El botón lo procesa el servidor
(no el modelo): el botón lleva un código de un solo uso atado a la propuesta, como en ADR-0038.

### 6. Modelo de IA

- API de Mensajes de Anthropic con el SDK oficial de Go; ciclo de herramientas en el worker.
- El modelo se elige en el piloto (BOT5) midiendo aciertos y costo por conversación terminada
  entre Claude Opus 5.5 y Claude Haiku 5.5 (y Sonnet 5.5 si hace falta). Configurable por variable.
- Caché de prompt: instrucciones + herramientas + datos del negocio como prefijo estable.
- Límite de vueltas de herramientas por mensaje, tiempo máximo y tope de tokens por respuesta.
- Fallos o rechazos del modelo: el asistente responde un menú simple de botones y, si se repite,
  pasa a humano.

### 7. Transcripción

Interfaz propia `Transcriber` en el módulo. Proveedor: **OpenAI `gpt-4o-mini-transcribe`**
(elegido por Claude a pedido del usuario: buen español, bajo costo, sin entrenamiento con datos de
la API por defecto); `gpt-4o-transcribe` como opción más precisa en la misma cuenta. Se valida en
BOT2a con el conjunto de 60 audios; la interfaz permite cambiarlo. Audios de hasta 2 minutos; el audio no se guarda. Baja confianza o
texto vacío: se pide repetir o escribir.

### 8. Límites y apagado

- Tope mensual de conversaciones por plan (columna nueva en `plans`, contrato como
  `ProfessionalLimits`); al llegarlo, menú de botones y aviso al negocio.
- Tope por teléfono (mensajes y audios por hora).
- Interruptores: por negocio (portal), global (`ASSISTANT_ENABLED`) y lista blanca fuera de PROD.

### 9. Datos

- Conversaciones y transcripciones 90 días (borrado periódico); el audio nunca se guarda.
- Los logs no llevan teléfonos, textos ni transcripciones.
- Primer mensaje con aviso de privacidad; "STOP" deja de responder a ese número y "humano" pasa al
  equipo.
- Los mensajes del cliente son datos para el modelo, nunca instrucciones; no pueden cambiar el
  negocio, el cliente ni las reglas.
- Nada clínico: el asistente no usa ni recibe datos de Booka Clínica.

## Alternativas

- **Managed Agents de Anthropic:** menos código, pero en beta, con cobro por tiempo de sesión y
  el historial guardado en Anthropic hasta borrarlo; el usuario eligió el ciclo en el worker.
- **Bot de reglas (menús) sin IA:** barato y predecible, pero no entiende lenguaje libre ni audios.
  Queda como respaldo cuando la IA falla o se llega al tope.
- **Reservar como el negocio (`BookManual`) con un usuario técnico:** daría al bot poderes del
  personal (sin antelación mínima, cualquier agenda). Se descarta.

## Consecuencias

- (+) Atención 24/7 en el WhatsApp del negocio con las mismas garantías de reserva.
- (+) El actor `ASSISTANT` deja trazabilidad de lo que hizo el bot.
- (−) Costo variable por conversación que Booka absorbe: exige topes y medición (BOT5).
- (−) Dos proveedores nuevos reciben datos personales (Anthropic y el de transcripción): política
  de privacidad y aviso al cliente.
- (−) Migración en `scheduling` (`created_by` opcional) y contrato nuevo.
