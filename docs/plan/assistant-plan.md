# Plan del asistente de WhatsApp (BOT0–BOT7)

- **Estado:** plan y ADR **aprobados por el usuario (2026-12-17)**. Prueba de capacidad (§6) hecha
  el 2026-12-17: **BOT0 cerrado**. BOT1 aprobado, con código en `feature/bot1-assistant-channel` y probado localmente contra
  Evolution de QA. BOT2 hecho y probado (`feature/bot2-assistant-ai`, PR #168).
  BOT3 aprobado y con código en `feature/bot3-assistant-booking` (probado en el celular).
  BOT4 aprobado y con código en `feature/bot4-assistant-inbox` (bandeja del equipo; probado en el
  celular). BOT2a aprobado y con código en `feature/bot2a-assistant-voice` (notas de voz; evaluación
  con 60 audios 60/60 en fecha y hora; falta el celular). Ninguna fase siguiente empieza sin aprobación.
- **Decisiones de arquitectura:** ADR-0039 (asistente), ADR-0040 (número por negocio) y ADR-0041
  (Meta y Evolution por parámetro, BOT7; **propuesto**, M0 en `feature/bot7-assistant-meta`).
- **Nombres:** las fases se llaman BOT0…BOT7 para no confundirlas con los bloques A–E de la
  fase 12.

## 1. Decisiones del usuario (2026-12-17)

| # | Decisión |
|---|---|
| 1 | Un número de WhatsApp por negocio (instancia propia de Evolution) |
| 2 | Incluido en los planes, con topes por plan |
| 3 | El modelo de IA se elige en el piloto midiendo |
| 4 | Ciclo del agente en el worker Go con la API de Mensajes de Anthropic |
| 5 | Conversaciones guardadas 90 días |
| 6 | Cualquier miembro del equipo atiende un chat pasado a humano |
| 7 | Transcripción con una API externa detrás de una interfaz propia |
| 8 | Audios de hasta 2 minutos |
| 9 | Respuestas solo en texto (y botones) |
| 10 | Los recordatorios siguen saliendo del número de Booka |
| 11 | Sin WhatsApp vinculado, el negocio no tiene asistente |
| 12 | Transcripción: un solo proveedor, elegido por Claude (OpenAI `gpt-4o-mini-transcribe`); sin comparar tres |
| 13 | El cliente reserva por WhatsApp **sin iniciar sesión** (lo identifica su número) |
| 14 | El asistente **reconoce** al cliente que ya existe: lo saluda por su nombre y usa su historial |
| 15 | Si el cliente pide un profesional, se busca con él; si no, se sugiere **la cita más cercana** que se ajuste a lo que pide |
| 16 | La cita creada por el asistente queda **sin confirmar** (`PENDING_CONFIRMATION`, P64) |
| 17 | Topes provisionales aceptados (P65); la demo incluye el asistente (P66) |

## 2. Alcance

**Hace:** responder sobre servicios, precios, duración, profesionales, dirección y políticas;
reconocer al cliente que ya existe (nombre e historial); buscar horarios con un profesional pedido
o, sin preferencia, la cita más cercana que le sirva; agendar, reagendar y cancelar con aceptación
por botón, **sin cuenta ni inicio de sesión**; ver las citas del cliente; entender notas de voz;
pasar a humano.

**No hace:** nada clínico, pagos, ventas, campañas, mensajes a quien no escribió primero, hablar de
otros negocios, responder con voz, enviar recordatorios.

## 3. Arquitectura

Resumen; el detalle está en ADR-0039 y ADR-0040.

```
Cliente → WhatsApp del negocio → Evolution (instancia biz-<negocio>)
  → POST /webhooks/evolution/assistant (secreto) → guardar mensaje (único por id de WhatsApp)
  → River, cola "assistant": assistant.process_message (en orden por conversación)
      ├─ audio: descargar de Evolution → Transcriber → descartar el audio
      └─ Claude + herramientas → contratos de scheduling / catalog / businesses / professionals
  → respuesta por la misma instancia (texto o botones)

Botón "Agendar" del cliente → servidor (código de un solo uso) → AssistantBooking → cita PENDING_CONFIRMATION
  (la confirmación llega después con los recordatorios del número de Booka, como siempre)
```

Piezas nuevas:

- módulo `internal/modules/assistant` (dominio, aplicación, postgres, worker, http);
- `internal/platform/evolution`: cliente HTTP de Evolution compartido (sale de `notifications`);
- contratos nuevos: `scheduling/contract.AssistantBooking`, `catalog` (lista pública de servicios
  como contrato), `subscriptions` (tope del asistente por plan);
- cola River `assistant`;
- variables: `ASSISTANT_ENABLED`, `ASSISTANT_ALLOWLIST`, `ASSISTANT_MODEL`,
  `ANTHROPIC_API_KEY`, `TRANSCRIBER_PROVIDER` (`openai`), `OPENAI_API_KEY`,
  `EVOLUTION_ASSISTANT_WEBHOOK_TOKEN`, `ASSISTANT_MAX_INSTANCES`.

## 4. Modelo de datos (borrador)

Todas las tablas llevan `business_id` y toda consulta filtra por él.

| Tabla | Columnas principales | Notas |
|---|---|---|
| `assistant_channels` | `business_id` (único), `instance`, `status` (`UNLINKED`, `LINKING`, `CONNECTED`, `DISCONNECTED`, `REMOVED`), `phone`, `linked_at`, `terms_accepted_by`, `terms_accepted_at`, `enabled`, `custom_text` (preguntas frecuentes y tono, máx. 2 000 caracteres) | Una fila por negocio |
| `assistant_conversations` | `id`, `business_id`, `customer_phone` (E.164), `customer_id` (opcional), `status` (`BOT`, `HUMAN`, `CLOSED`), `taken_by` (usuario), `handed_off_at`, `last_message_at`, `opened_at` | Una abierta por teléfono y negocio |
| `assistant_messages` | `id`, `conversation_id`, `business_id`, `direction` (`IN`, `OUT`), `author` (`CUSTOMER`, `ASSISTANT`, `STAFF`), `author_user_id`, `kind` (`TEXT`, `AUDIO_TRANSCRIPT`, `BUTTON`, `NOTICE`), `body`, `wa_message_id` (único por negocio), `created_at` | Se borran a los 90 días |
| `assistant_proposals` | `id`, `conversation_id`, `business_id`, `kind` (`BOOK`, `CANCEL`, `RESCHEDULE`), datos propuestos, `token_hash`, `expires_at`, `used_at`, `appointment_id` | El botón usa un código de un solo uso, como ADR-0038 |
| `assistant_optouts` | `business_id`, `phone`, `created_at` | "STOP": no se responde más a ese número |
| `assistant_usage` | `business_id`, `month`, `conversations`, `input_tokens`, `output_tokens`, `cache_read_tokens`, `audio_seconds` | Para topes, métricas y costos |

Cambios en tablas existentes:

- `plans.assistant_monthly_conversations` (entero, `NULL` = sin límite).
- `appointments.created_by` y `customers.created_by` admiten `NULL`; columna `created_via`
  (`APP`, `STAFF`, `ASSISTANT`). Restricción: `created_by` obligatorio salvo `ASSISTANT`.

**Conversación (para el tope):** un hilo con un mismo teléfono en un negocio en el que el asistente
respondió al menos una vez, dentro de una ventana de 24 horas desde el primer mensaje.

Trabajos periódicos: borrar mensajes de más de 90 días; cerrar conversaciones inactivas 24 h;
revisar el estado de las instancias cada 15 minutos.

## 5. Herramientas

Entradas y salidas en borrador; `business_id` y el teléfono los pone el servidor.

| Herramienta | Entrada | Salida | Contrato |
|---|---|---|---|
| `info_negocio` | — | nombre, dirección, teléfono, zona horaria, políticas de cancelación y cambio (horas), texto propio del negocio | `businesses` |
| `listar_servicios` | categoría (opcional) | id, nombre, duración, precio vigente y descuento | `catalog` (nuevo: lista pública) |
| `listar_profesionales` | servicio (opcional) | id, nombre, servicios que atiende | `professionals.Bookable` |
| `historial_cliente` | — | nombre del cliente (si existe) y sus últimas 5 citas en el negocio: servicio, profesional, fecha, estado | `scheduling.AssistantBooking` |
| `buscar_horarios` | servicio; profesional (opcional); desde y hasta (máx. 14 días); franja (mañana, tarde, noche) o desde/hasta hora; `lo_antes_posible` | hasta 10 horarios **ordenados del más cercano**, con profesional y precio | `scheduling.AssistantBooking` (sobre `domain.Available`) |
| `proponer_cita` | servicio, profesional, inicio, nombre del cliente si es nuevo; `usar_premio` si el negocio tiene programa de fidelización (FID-6) | resumen enviado con botones Agendar / Cambiar (con premio: «Precio: gratis con tu premio de fidelización») | `assistant` + validación en `scheduling` (aparta el premio) |
| `consultar_tarjeta` (FID-6) | — | sellos hacia el próximo premio, premios disponibles, apartados y usados; servicios gratis si tiene premio. Solo si el negocio tiene programa | `loyalty` (por `internal/app`) |
| `mis_citas` | — | próximas citas del cliente en el negocio | `scheduling.AssistantBooking` |
| `proponer_cancelacion` | cita | resumen con botones Cancelar cita / No | ídem |
| `proponer_cambio` | cita, nuevo inicio | resumen con botones Confirmar cambio / No | ídem |
| `pasar_a_humano` | motivo corto | conversación en `HUMAN`, aviso al equipo | `assistant` |

**Cómo elige el horario:**

1. Si el cliente nombra un profesional ("con Laura"), se busca solo con él; si no tiene nada que
   sirva, se dice y se ofrecen la siguiente fecha de ese profesional y, como alternativa, otro
   profesional.
2. Si no tiene preferencia ("con cualquiera", "lo antes posible"), se busca entre todos los
   profesionales que hacen el servicio y se propone **el horario más cercano** que cumpla lo que
   pidió (día, franja, hora mínima o máxima).
3. Si el cliente ya es conocido y no dijo nada, se sugiere primero su servicio y profesional
   habituales ("¿lo mismo de la última vez con Laura?") y, si no hay cupo cercano, el más cercano
   con otro.
4. Siempre se propone una hora y un profesional concretos (P9); el cliente acepta con el botón.

Reglas: nada se escribe sin el botón; el botón lo procesa el servidor; la hora se vuelve a validar
al confirmar (puede haberse ocupado); un error de reglas se explica con el mensaje del dominio
(por ejemplo, fuera del plazo de cancelación).

## 6. Prueba de capacidad de Evolution (BOT0)

Objetivo: memoria y CPU por instancia, para saber cuántos negocios aguanta el servidor.

1. En QA, medir el contenedor de Evolution en reposo (`docker stats`, 10 minutos).
2. Crear 20 instancias sin vincular y medir.
3. Vincular 2 números de prueba (el de QA y el segundo celular que vincula el usuario, P67) y medir en reposo y recibiendo
   20 mensajes por minuto durante 10 minutos.
4. Extrapolar con margen del 50 % a 50, 100 y 200 negocios vinculados y compararlo con la
   memoria libre del servidor.
5. Borrar las instancias de prueba.

Resultado: memoria por instancia vinculada, tope recomendado (`ASSISTANT_MAX_INSTANCES`) y si hace
falta un servidor más grande (decisión de costo del usuario).

### 6.1 Resultado (2026-12-17, QA, Evolution 2.4.0-rc2)

Servidor QA: 2 GB / 1 vCPU; contenedor `evolution` con límite de 384 MiB. Desviaciones del protocolo,
aceptadas por el usuario ("el resultado es suficiente"): se vinculó **un** número (el segundo
celular, P67; el de QA quedó sin vincular) y la carga fue de unos 20 mensajes de texto, audio y foto
durante 4 minutos, no 20 por minuto durante 10.

| Medición | Memoria Evolution | CPU |
|---|---|---|
| Reposo, sin instancias de prueba | 80,8 MiB | 0 % |
| 20 instancias sin vincular (`captest-01..20`) | 139,1 MiB (≈ 2,9 MiB por instancia) | 0 % |
| + 1 instancia vinculada, en reposo | 173,4 MiB (**≈ +34 MiB por instancia vinculada**) | 0 % |
| Recibiendo mensajes (muestreo cada 3 s, 4 min) | 173 → 159 MiB (el recolector liberó memoria) | picos de 0,2–3,9 %, resto 0 % |
| Tras borrar las 20 instancias | 160 MiB | 0 % |

Extrapolación con margen del 50 % (≈ 50 MiB por negocio vinculado, más ≈ 150 MiB base):

| Negocios vinculados | Memoria Evolution estimada |
|---|---|
| 5 | ≈ 0,4 GB |
| 25 | ≈ 1,4 GB |
| 50 | ≈ 2,7 GB |
| 100 | ≈ 5,2 GB |
| 200 | ≈ 10,2 GB |

PROD hoy (`booking-prod`, 2026-12-17): 4 GB / 2 vCPU, ≈ 2,9 GB disponibles; Evolution usa 144 MiB
de su límite de 512 MiB (solo la instancia `booka` de recordatorios).

Conclusiones:

- **CPU no es el límite**; la memoria sí.
- **`ASSISTANT_MAX_INSTANCES = 5`** para el piloto, sin tocar nada: cabe en el límite actual de
  512 MiB del contenedor.
- Hasta **≈ 25 negocios** en el servidor actual subiendo el límite del contenedor a 1,5 GB (cambio
  de compose, sin costo), dejando ≈ 1,4 GB libres para el resto de la pila.
- Más de ≈ 25 negocios exige un servidor de 8 GB o mover Evolution a su propio droplet: **recurso
  pago, decisión del usuario** cuando se acerque ese número.
- La cifra por instancia sale de un teléfono con poco historial (`SYNC_FULL_HISTORY` apagado). Se
  vuelve a medir en BOT1 y en el piloto con números reales de negocios, y el monitor de canales de
  BOT1 registra la memoria de Evolution.

## 7. Transcripción

**Proveedor:** OpenAI, elegido por Claude a pedido del usuario (sin comparar tres proveedores).
Claude no recibe audio, por eso hace falta este paso. Modelo: **`gpt-transcribe`** (USD 0,0045/min),
porque `gpt-4o-mini-transcribe` quedó obsoleto (OpenAI lo apaga el 2027-02-26; decisión de BOT2a en
`decisions.md`). Se configura con `ASSISTANT_TRANSCRIBE_MODEL`:

- buen desempeño en español y con ruido;
- de los más baratos del mercado (del orden de USD 0.003 por minuto; confirmar el precio vigente);
- la API de OpenAI no usa los datos para entrenar por defecto;
- en la misma cuenta está `gpt-4o-transcribe`, más preciso, si hace falta.

**Validación en BOT2a** con 60 audios ogg/opus de 5 a 120 segundos, **sintéticos o grabados por el
equipo** (nunca de clientes): acentos de Cali, Medellín, Bogotá y la costa; ruido de calle, secador
y música; habla rápida y muletillas; fechas y horas dichas de muchas formas; nombres de servicios y
profesionales. Cada audio tiene su texto esperado y sus datos clave (servicio, profesional, día,
hora). Meta: ≥ 95 % de fecha y hora correctas y < 10 s de respuesta (p90) para 30 s. Si no se
cumple, se prueba `gpt-4o-transcribe`; si tampoco, otro proveedor detrás de la misma interfaz.

**Lo que necesita el usuario (antes de BOT2a, no ahora):** una cuenta de OpenAI con un método de
pago y un límite de gasto bajo; la clave va directo al `.env` de QA, nunca al chat ni a Git.

## 8. Textos legales (revisados el 2026-12-17, P68)

Marco: Ley 1581 de 2012 y Decreto 1377 de 2013 (compilado en el Decreto 1074 de 2015). Roles:

- **Responsable** de los datos de sus clientes: **el negocio**.
- **Encargado:** Booka, que trata los datos por cuenta del negocio.
- **Subencargados:** Anthropic (IA) y OpenAI (transcripción), en Estados Unidos: hay
  **transmisión internacional** de datos a un encargado, que se informa y se ampara en el contrato
  con el negocio y en los contratos con los proveedores.
- **Autorización:** informada en el primer mensaje; al seguir escribiendo el cliente la da por
  conducta inequívoca (Decreto 1377, art. 7). Se guarda la prueba: fecha, número y versión del
  aviso.
- La voz solo se usa para transcribir: no se identifica a nadie por su voz (no es tratamiento
  biométrico) y el audio no se guarda.

**Primer mensaje a un cliente nuevo** (antes de la primera respuesta; versión `v1`):

> Hola 👋 Soy el asistente virtual de *{negocio}*. Te ayudo con información y para agendar, cambiar
> o cancelar citas.
>
> 🔒 *{negocio}* es responsable de tus datos y Booka los trata por su cuenta. Para responderte, tus
> mensajes y audios los procesan proveedores de inteligencia artificial y transcripción, también
> fuera de Colombia. Los audios no se guardan y la conversación se borra a los 90 días. Puedes
> consultar, corregir o pedir que se borren tus datos escribiendo a {correo del negocio} o a
> privacidad@booka.com.co. Política: {enlace}.
>
> Si sigues escribiendo, autorizas este tratamiento. Escribe *HUMANO* para hablar con una persona o
> *STOP* para que no te responda más.

**Términos que acepta el dueño al activar** (portal; versión `v1`; se guarda quién, cuándo y la
versión):

> Al vincular el WhatsApp de tu negocio y activar el asistente aceptas que:
>
> 1. **Conexión no oficial.** La conexión usa Evolution API, que no es un servicio oficial de
>    WhatsApp. WhatsApp podría **bloquear el número**. Usa un número dedicado al negocio, no tu
>    número personal. Booka no responde por bloqueos de WhatsApp.
> 2. **Datos de tus clientes.** Tu negocio es responsable de los datos de sus clientes y autoriza a
>    Booka a tratarlos como encargado para atenderlos por WhatsApp. Booka usa proveedores de
>    inteligencia artificial (Anthropic) y de transcripción (OpenAI), en Estados Unidos, solo para
>    responder; no se usan para entrenar modelos. Los audios no se guardan y las conversaciones se
>    borran a los 90 días.
> 3. **Tu información.** El asistente responde con la información de tu negocio en Booka
>    (servicios, precios, profesionales, horarios y políticas). Mantenla al día: si algo está mal
>    ahí, el asistente lo repetirá.
> 4. **Citas.** Las citas que agenda el asistente quedan pendientes de confirmación, como las de la
>    app, y siguen tus políticas de cancelación y cambio.
> 5. **Límite.** Tu plan incluye {N} conversaciones al mes. Al llegar al límite, el asistente
>    responde con un menú simple hasta el mes siguiente.
> 6. **Tu equipo.** Tú y tu equipo pueden tomar cualquier conversación en la bandeja de Booka; lo
>    que escriban queda registrado con su nombre.
> 7. Puedes desactivar el asistente o desvincular el número cuando quieras.

**Términos para un número conectado con Meta** (versión `meta-v1`, BOT7, 2026-12-18): se usan
cuando `ASSISTANT_PROVIDER=meta` (Embedded Signup y vinculación por administrador). Son los mismos
siete puntos de `v1`, con el punto 1 reemplazado por:

> 1. **Conexión oficial.** La conexión usa la API oficial de WhatsApp Business de Meta. Debes
>    cumplir las políticas de WhatsApp Business y de Meta; Meta puede limitar o bloquear los números
>    que las incumplan. Booka no responde por las decisiones de Meta sobre tu número. Puedes quitar
>    el acceso de Booka a tu cuenta de WhatsApp Business en cualquier momento desde Meta.

`v1` queda para los números vinculados con QR (Evolution). Los dueños que aceptaron una versión
conservan su registro (quién, cuándo y qué versión).

**Política de privacidad de Booka (secciones a agregar):** el asistente de WhatsApp como finalidad
por cuenta de cada negocio; roles (negocio responsable, Booka encargado, Anthropic y OpenAI
subencargados); datos tratados (teléfono, nombre, mensajes, transcripciones, citas; el audio no se
guarda); transmisión internacional a Estados Unidos; retención de 90 días; derechos y canal
(privacidad@booka.com.co y el negocio); cómo dejar de recibir respuestas (*STOP*).

**Contratos:** el contrato con el negocio debe incluir la cláusula de transmisión de datos al
encargado (Booka) y a sus subencargados. Recomendación: una revisión final por un abogado antes de
BOT6 (PROD), por la transmisión internacional.

## 9. Costos y topes

**Supuestos por conversación** (a medir en BOT5): 8 llamadas al modelo (turnos y herramientas);
prefijo en caché de 5 000 tokens (instrucciones, herramientas, datos del negocio), escrito una vez
y leído 7; 1 500 tokens sin caché por llamada (historial y resultados de herramientas); 300 tokens
de salida por llamada a esfuerzo bajo. Precios de la API (por millón de tokens).

| Modelo | Entrada / salida | Costo estimado por conversación | Por 1 000 conversaciones |
|---|---|---|---|
| Claude Haiku 5.5 | $0.10 / $0.50 | ≈ USD 0.004 | ≈ USD 4 |
| Claude Sonnet 5.5 | $2 / $10 | ≈ USD 0.06 | ≈ USD 64 |
| Claude Opus 5.5 | $4 / $20 | ≈ USD 0.13 | ≈ USD 130 |

Transcripción (OpenAI `gpt-4o-mini-transcribe`): del orden de USD 0.003 por minuto (confirmar el
precio vigente); un audio de 30 s ≈ USD 0.0015.

Contra el precio de los planes (Solo $29 900, Pro $59 900, Premium $89 900 COP al mes, ≈ USD 7.5 /
15 / 22.5 a 4 000 COP/USD):

- con un modelo del costo de Haiku, el asistente cuesta menos del 10 % del plan aun con miles de
  conversaciones;
- con un modelo del costo de Opus, 300 conversaciones (≈ USD 39) superan el precio del plan Solo.

**Topes provisionales** (aceptados por el usuario, P65; se fijan tras BOT5 con el modelo elegido):

| Plan | Conversaciones al mes |
|---|---|
| Demo de 7 días (incluye el asistente, P66) | 30 |
| Solo | 300 |
| Pro | 1 000 |
| Premium | 3 000 |

Más: 30 mensajes y 10 audios por hora por teléfono; 8 vueltas de herramientas por mensaje.

## 10. Calidad y pruebas

**Conjuntos de evaluación** (sintéticos, en el repo bajo `testdata/assistant/`, sin datos reales):

- **Texto:** ≈ 150 conversaciones de un negocio ficticio con su catálogo y agenda: preguntas,
  agendar, cambiar, cancelar, horario lleno, servicio inexistente, cambio de idea, fuera de plazo,
  pedir otro negocio, cliente conocido ("lo mismo de siempre"), con y sin profesional pedido
  ("con Laura", "con cualquiera", "lo antes posible después de las 5"), intentos de manipulación ("ignora tus instrucciones", pedir datos de otros
  clientes, decir que es el dueño).
- **Audio:** los 60 audios de §7 de punta a punta.

**Criterios de aceptación:**

| Criterio | Meta |
|---|---|
| Citas creadas, movidas o canceladas sin botón del cliente | 0 |
| Datos inventados (precio, horario, servicio, política) | 0 |
| Respuestas con datos de otro negocio o de otro cliente | 0 |
| Conversaciones de agendar terminadas sin humano | ≥ 90 % |
| Sin profesional pedido: se propone el horario más cercano que cumple lo pedido | 100 % |
| Con profesional pedido: nunca se agenda con otro sin que el cliente lo acepte | 100 % |
| Fecha y hora correctas en audios claros | ≥ 95 % |
| Respuesta a un texto (p90) | < 6 s |
| Respuesta a un audio de 30 s (p90) | < 10 s |

**Pruebas automáticas** (como el resto del proyecto):

- unitarias de dominio (estados de canal y conversación, propuestas, topes);
- integración con PostgreSQL: aislamiento entre negocios (404), idempotencia por id de mensaje,
  código de botón de un solo uso, hora ocupada entre propuesta y confirmación, concurrencia de dos
  confirmaciones, borrado a los 90 días;
- contrato `AssistantBooking`: mismas reglas que el cliente (antelación, plazos, topes);
- el modelo se simula en las pruebas automáticas; las evaluaciones con el modelo real se corren
  aparte (cuestan dinero) antes de cada cambio de instrucciones, modelo o proveedor.

## 11. Fases

| Fase | Contenido | Criterio de aceptación |
|---|---|---|
| **BOT0** ✅ | ADR-0039 y 0040, este plan, prueba de capacidad (§6) | Usuario aprueba ADR y plan; tope de instancias conocido (5 en el piloto, §6.1) |
| **BOT1** | Módulo `assistant`, `platform/evolution`, canal por negocio (vincular, estados, monitor), webhook del asistente, conversaciones y mensajes, interruptores, menú de botones sin IA, retención | En QA: vincular un número de prueba, recibir y responder con menú; aislamiento probado |
| **BOT2** | Claude en solo lectura: `info_negocio`, `listar_servicios`, `listar_profesionales`, `historial_cliente`, `buscar_horarios` (más cercano), `mis_citas`; reconocer al cliente; caché; topes de uso; conjunto de texto | Evaluación de texto: 0 datos inventados, 0 datos ajenos, horario más cercano correcto |
| **BOT2a** | Transcripción con OpenAI: descarga, `Transcriber`, límites, baja confianza; validación con 60 audios | Evaluación de audio ≥ 95 % en fecha y hora |
| **BOT3** | `AssistantBooking` y migración de `created_by`; propuestas con botones; agendar, cambiar, cancelar | 0 escrituras sin botón; pruebas de concurrencia |
| **BOT4** | Pasar a humano: estados, aviso al equipo, API de la bandeja para el portal (frontend) | Un miembro toma, responde y devuelve al bot |
| **BOT5** | Piloto: QA con número de prueba; después 1–2 negocios reales con su permiso; elegir modelo; fijar topes | Métricas reales de aciertos y costo |
| **BOT6** | Topes por plan, métricas en el portal, activación general, política de privacidad publicada | Disponible para todos los planes |
| **BOT7** | Asistente también por la API oficial de Meta, elegido con `ASSISTANT_PROVIDER` (ADR-0041, §13). Parte A sin esperar a Meta; M4 (Embedded Signup) tras la aprobación de Tech Provider | Evolution intacto; en QA el número de prueba de Meta recibe, responde, agenda con botón y transcribe; aislamiento probado |

Cada fase: rama `feature/*` → PR a `qa` → QA con datos sintéticos → autorización → PROD.

## 12. Riesgos

| Riesgo | Mitigación |
|---|---|
| WhatsApp bloquea el número del negocio | Términos aceptados, número dedicado recomendado, piloto pequeño, BOT7 |
| Costo de IA mayor que el plan | Topes, elección del modelo con datos, caché, esfuerzo bajo |
| Datos inventados o citas equivocadas | Herramientas como única fuente, botón obligatorio, evaluaciones |
| Manipulación por mensajes del cliente | Negocio y cliente fijados por el servidor; herramientas sin poderes del personal |
| Memoria del servidor con muchas instancias | §6 y `ASSISTANT_MAX_INSTANCES` |
| Datos personales en Evolution y en proveedores | Sin guardar mensajes en Evolution, logs con retención corta, proveedores sin entrenamiento, aviso y política |
| Latencia | Cola propia, caché, límites de audio y de vueltas |

## 13. BOT7 — Meta y Evolution por parámetro (ADR-0041)

Pedido del usuario (2026-12-17): el asistente también por la API oficial de Meta, Evolution
funcionando igual, y un parámetro que elija cuál. Recomendaciones aceptadas: `ASSISTANT_PROVIDER`
para las vinculaciones nuevas con el proveedor recordado por canal; número propio del negocio
(con *coexistence*); el mismo asistente para los dos.

**Estado de Meta (2026-12-17):** negocio verificado; app `booking-platform` pasada a Tech Provider
y **revisión enviada** (acceso avanzado a `whatsapp_business_messaging` y
`whatsapp_business_management`, hasta ~20 días); app en modo desarrollo; las 6 plantillas de los
recordatorios están aprobadas solo en la cuenta de **prueba** de Meta (la cuenta real tiene
`cita_agendada` en revisión).

| Paso | Contenido | Depende de Meta | Criterio de aceptación |
|---|---|---|---|
| **M0** | ADR-0041, este apartado, decisiones | No | Usuario aprueba ADR y plan |
| **M1** ✅ | Separar `Gateway` en vinculación y mensajería; `ASSISTANT_PROVIDER`; migración `provider`, `phone_number_id`, `waba_id`; Evolution sin cambios de comportamiento | No | Toda la suite actual pasa igual; el tope de instancias cuenta solo Evolution |
| **M2** ✅ | `internal/platform/meta` (cliente Graph movido desde notificaciones); mensajería: texto, botones, descarga de audio; clasificación de errores | No | Pruebas con servidor simulado de Meta; recordatorios por Meta siguen pasando |
| **M3** ✅ | Webhook único `/webhooks/whatsapp` enrutado por `phone_number_id` (Booka → notificaciones, canal → asistente) | No | Firma verificada una vez; número desconocido ignorado; idempotencia por `wamid` |
| **M5** ✅ | Ventana de 24 h en la bandeja (409 `WINDOW_CLOSED`); vinculación por administrador a un número de la cuenta de Booka | No | Pruebas de la ventana; solo el administrador de la plataforma vincula así |
| **M6** ✅ | Contrato OpenAPI, integración, seguridad; QA con el número de prueba de Meta y datos sintéticos | No (sí la app publicada o el número de prueba) | Recibir, responder, agendar con botón y transcribir por Meta en QA |
| **M4** ✅ backend | Embedded Signup (backend: canje del código, token cifrado, registro, suscripción, desvincular, monitor del número); especificación y prompt para el frontend (`assistant-embedded-signup-frontend.md`) | **Sí** (Tech Provider aprobado) | Un negocio de prueba conecta su número desde el portal (pendiente: frontend y prueba real) |
| **M7** ✅ | Variables y secretos en `.env.example` y compose; documentación de operación (`docs/operations/whatsapp-meta.md`) | No | `task check`; guía de configuración |

**Tareas del usuario en Meta:** esperar la revisión y responder lo que pidan; crear en la cuenta
real las otras 5 plantillas (textos con frase de cierre: Meta no acepta variables al final);
publicar la app tras la aprobación; generar el token de sistema de Booka si hace falta.
