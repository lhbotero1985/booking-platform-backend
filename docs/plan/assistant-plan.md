# Plan del asistente de WhatsApp (BOT0–BOT7)

- **Estado:** BOT0 (diseño) en curso, 2026-12-17. Ninguna fase de código empieza sin aprobación.
- **Decisiones de arquitectura:** ADR-0039 (asistente) y ADR-0040 (número por negocio).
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
| 12 | Los proveedores de transcripción a comparar los elige Claude; gasto de prueba < USD 10 |

## 2. Alcance

**Hace:** responder sobre servicios, precios, duración, profesionales, dirección y políticas;
buscar horarios; agendar, reagendar y cancelar con confirmación por botón; ver las citas del
cliente; entender notas de voz; pasar a humano.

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

Botón "Confirmar" del cliente → servidor (código de un solo uso) → AssistantBooking → cita CONFIRMED
```

Piezas nuevas:

- módulo `internal/modules/assistant` (dominio, aplicación, postgres, worker, http);
- `internal/platform/evolution`: cliente HTTP de Evolution compartido (sale de `notifications`);
- contratos nuevos: `scheduling/contract.AssistantBooking`, `catalog` (lista pública de servicios
  como contrato), `subscriptions` (tope del asistente por plan);
- cola River `assistant`;
- variables: `ASSISTANT_ENABLED`, `ASSISTANT_ALLOWLIST`, `ASSISTANT_MODEL`,
  `ANTHROPIC_API_KEY`, `TRANSCRIBER_PROVIDER`, `TRANSCRIBER_API_KEY`,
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
| `buscar_horarios` | servicio, profesional(es) opcional, desde, hasta (máx. 7 días), franja (mañana, tarde, noche) | hasta 10 horarios con profesional y precio | `scheduling.AssistantBooking` (sobre `domain.Available`) |
| `proponer_cita` | servicio, profesional, inicio, nombre del cliente si es nuevo | resumen enviado con botones Confirmar / Cambiar | `assistant` + validación en `scheduling` |
| `mis_citas` | — | próximas citas del cliente en el negocio | `scheduling.AssistantBooking` |
| `proponer_cancelacion` | cita | resumen con botones Cancelar cita / No | ídem |
| `proponer_cambio` | cita, nuevo inicio | resumen con botones Confirmar cambio / No | ídem |
| `pasar_a_humano` | motivo corto | conversación en `HUMAN`, aviso al equipo | `assistant` |

Reglas: nada se escribe sin el botón; el botón lo procesa el servidor; la hora se vuelve a validar
al confirmar (puede haberse ocupado); un error de reglas se explica con el mensaje del dominio
(por ejemplo, fuera del plazo de cancelación).

## 6. Prueba de capacidad de Evolution (BOT0)

Objetivo: memoria y CPU por instancia, para saber cuántos negocios aguanta el servidor.

1. En QA, medir el contenedor de Evolution en reposo (`docker stats`, 10 minutos).
2. Crear 20 instancias sin vincular y medir.
3. Vincular 2 números de prueba (el de QA y uno más del usuario) y medir en reposo y recibiendo
   20 mensajes por minuto durante 10 minutos.
4. Extrapolar con margen del 50 % a 50, 100 y 200 negocios vinculados y compararlo con la
   memoria libre del servidor.
5. Borrar las instancias de prueba.

Resultado: memoria por instancia vinculada, tope recomendado (`ASSISTANT_MAX_INSTANCES`) y si hace
falta un servidor más grande (decisión de costo del usuario).

## 7. Comparación de transcripción (BOT0)

| Proveedor | Modelo |
|---|---|
| OpenAI | `gpt-4o-mini-transcribe` (y `whisper-1` como referencia) |
| Deepgram | Nova-3 (español) |
| Google Cloud Speech-to-Text | Chirp |

Conjunto: 60 audios ogg/opus de 5 a 120 segundos, **sintéticos o grabados por el equipo** (nunca de
clientes): acentos de Cali, Medellín, Bogotá y la costa; ruido de calle, secador y música; habla
rápida y muletillas; fechas y horas dichas de muchas formas; nombres de servicios y profesionales.
Cada audio tiene su texto esperado y sus datos clave (servicio, profesional, día, hora).

Medidas: datos clave bien entendidos (lo que importa para agendar), tasa de error por palabra,
latencia p50/p90 para 30 s, costo por minuto (precio vigente del proveedor), condiciones de datos
(sin entrenamiento, retención) y región.

Ejecución: un script local fuera del repositorio; el usuario crea las cuentas y pone las claves en
variables de entorno de su equipo (nunca en Git ni en el chat). Presupuesto total < USD 10.

Gana el que tenga mejor acierto en datos clave; a igualdad, menor latencia y luego menor precio.
Condición: que no use los audios para entrenar.

## 8. Textos legales (borradores)

**Primer mensaje a un cliente nuevo** (antes de la primera respuesta):

> Hola 👋 Soy el asistente virtual de *{negocio}*. Puedo darte información y agendar, cambiar o
> cancelar tus citas. Para ayudarte, tus mensajes y audios los procesan Booka y sus proveedores de
> inteligencia artificial y transcripción; los audios no se guardan y las conversaciones se borran
> a los 90 días. Política de privacidad: {enlace}. Escribe *HUMANO* para hablar con una persona o
> *STOP* para que no te responda más.

**Términos que acepta el dueño al activar** (portal):

> Al vincular tu WhatsApp aceptas que:
> 1. La conexión usa Evolution API, que **no es un servicio oficial de WhatsApp**. WhatsApp podría
>    **bloquear tu número**. Te recomendamos un número dedicado al negocio, no tu número personal.
> 2. Los mensajes y audios de tus clientes los procesan Booka y sus proveedores de inteligencia
>    artificial (Anthropic) y de transcripción ({proveedor}), solo para responderles.
> 3. El asistente responde con la información de tu negocio en Booka. Revisa que tus servicios,
>    precios, horarios y políticas estén al día.
> 4. Tu plan incluye {N} conversaciones al mes; al llegar al límite, el asistente responde con un
>    menú simple hasta el mes siguiente.
> 5. Tú y tu equipo pueden tomar cualquier conversación en la bandeja de Booka.

**Política de privacidad (agregar):** finalidad (atención por WhatsApp en nombre del negocio),
encargados (Anthropic, proveedor de transcripción, alojamiento), datos (teléfono, nombre, mensajes,
transcripciones; el audio no se guarda), retención (90 días), derechos (Ley 1581: consultar,
corregir, suprimir; "STOP" para dejar de recibir respuestas). Revisión legal antes de PROD.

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

Transcripción: del orden de USD 0.003–0.006 por minuto (a confirmar en §7); un audio de 30 s
≈ USD 0.002–0.003.

Contra el precio de los planes (Solo $29 900, Pro $59 900, Premium $89 900 COP al mes, ≈ USD 7.5 /
15 / 22.5 a 4 000 COP/USD):

- con un modelo del costo de Haiku, el asistente cuesta menos del 10 % del plan aun con miles de
  conversaciones;
- con un modelo del costo de Opus, 300 conversaciones (≈ USD 39) superan el precio del plan Solo.

**Topes provisionales** (se fijan tras BOT5 con el modelo elegido):

| Plan | Conversaciones al mes |
|---|---|
| Demo de 7 días | 30 |
| Solo | 300 |
| Pro | 1 000 |
| Premium | 3 000 |

Más: 30 mensajes y 10 audios por hora por teléfono; 8 vueltas de herramientas por mensaje.

## 10. Calidad y pruebas

**Conjuntos de evaluación** (sintéticos, en el repo bajo `testdata/assistant/`, sin datos reales):

- **Texto:** ≈ 150 conversaciones de un negocio ficticio con su catálogo y agenda: preguntas,
  agendar, cambiar, cancelar, horario lleno, servicio inexistente, cambio de idea, fuera de plazo,
  pedir otro negocio, intentos de manipulación ("ignora tus instrucciones", pedir datos de otros
  clientes, decir que es el dueño).
- **Audio:** los 60 audios de §7 de punta a punta.

**Criterios de aceptación:**

| Criterio | Meta |
|---|---|
| Citas creadas, movidas o canceladas sin botón del cliente | 0 |
| Datos inventados (precio, horario, servicio, política) | 0 |
| Respuestas con datos de otro negocio o de otro cliente | 0 |
| Conversaciones de agendar terminadas sin humano | ≥ 90 % |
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
| **BOT0** | ADR-0039 y 0040, este plan, prueba de capacidad (§6), comparación de transcripción (§7) | Usuario aprueba ADR y plan; proveedor elegido; tope de instancias conocido |
| **BOT1** | Módulo `assistant`, `platform/evolution`, canal por negocio (vincular, estados, monitor), webhook del asistente, conversaciones y mensajes, interruptores, menú de botones sin IA, retención | En QA: vincular un número de prueba, recibir y responder con menú; aislamiento probado |
| **BOT2** | Claude en solo lectura: `info_negocio`, `listar_servicios`, `listar_profesionales`, `buscar_horarios`, `mis_citas`; caché; topes de uso; conjunto de texto | Evaluación de texto: 0 datos inventados, 0 datos ajenos |
| **BOT2a** | Transcripción: descarga, `Transcriber`, límites, baja confianza | Evaluación de audio ≥ 95 % en fecha y hora |
| **BOT3** | `AssistantBooking` y migración de `created_by`; propuestas con botones; agendar, cambiar, cancelar | 0 escrituras sin botón; pruebas de concurrencia |
| **BOT4** | Pasar a humano: estados, aviso al equipo, API de la bandeja para el portal (frontend) | Un miembro toma, responde y devuelve al bot |
| **BOT5** | Piloto: QA con número de prueba; después 1–2 negocios reales con su permiso; elegir modelo; fijar topes | Métricas reales de aciertos y costo |
| **BOT6** | Topes por plan, métricas en el portal, activación general, política de privacidad publicada | Disponible para todos los planes |
| **BOT7** | Más adelante: migración a la API oficial de Meta | — |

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
