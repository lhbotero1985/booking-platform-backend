# ADR-0041: El asistente también por la API oficial de Meta, elegible por parámetro

- **Estado:** Propuesto (2026-12-17, M0 de BOT7). Lo aprueba el usuario antes de escribir código.
- **Relacionado:** ADR-0039 (asistente), ADR-0040 (número por negocio, §5 "Migración a Meta"),
  ADR-0009 (Cloud API con número central, recordatorios), ADR-0037 y ADR-0038 (Evolution).
  Plan: `docs/plan/assistant-plan.md` §13.

## Contexto

El asistente (BOT1–BOT4, BOT2a) responde desde el número de cada negocio por **Evolution API**
(WhatsApp Web). Los recordatorios ya pueden salir por Meta o por Evolution con
`WHATSAPP_PROVIDER` (T7.2–T7.5, W1).

El usuario pidió (2026-12-17) que el asistente funcione **también con la API oficial de Meta**,
que **Evolution siga funcionando igual** y que **un parámetro** elija cuál se usa. Aceptó tres
recomendaciones: parámetro para las vinculaciones nuevas con el proveedor recordado por canal,
número propio del negocio en Meta (con *coexistence*) y el mismo asistente para los dos.

Estado de Meta revisado el 2026-12-17 (solo lectura): negocio Booka verificado; app
`booking-platform` con WhatsApp, webhook configurado y cuenta suscrita, **en modo desarrollo**;
número de Booka registrado. Ese día el usuario pasó la app a **Tech Provider** y **envió la
revisión** para acceso avanzado a `whatsapp_business_messaging` y `whatsapp_business_management`
(Meta indica hasta ~20 días). Sin esa aprobación la app solo puede usar números de Booka: el
**Embedded Signup** (que el negocio conecte su número) depende de ella.

## Decisión

### 1. Proveedor por parámetro y recordado por canal

- `ASSISTANT_PROVIDER=evolution|meta` (por defecto `evolution`) decide con qué proveedor se vincula
  un número **nuevo**.
- `assistant_channels.provider` guarda con cuál se vinculó cada negocio. Cambiar el parámetro no
  desconecta a nadie: un canal sigue con su proveedor hasta que el dueño lo desvincule y vuelva a
  vincular. Así se migra negocio por negocio.
- Evolution no cambia: mismo flujo (QR o código), mismo monitor, mismo tope
  `ASSISTANT_MAX_INSTANCES` (que solo cuenta canales de Evolution).
- Independiente de `WHATSAPP_PROVIDER` (recordatorios desde el número de Booka).

### 2. El asistente no sabe qué proveedor hay debajo

El puerto `Gateway` actual mezcla dos cosas; se separa en:

| Puerto | Qué hace | Evolution | Meta |
|---|---|---|---|
| **Vinculación** (`Linker`) | vincular, estado, desvincular, monitor | instancia, QR o código, `connectionState` | Embedded Signup, registro del número, suscripción de la app, estado y calidad |
| **Mensajería** (`Messenger`) | enviar texto, enviar botones (≤ 3), descargar audio | `sendText`, `sendButtons`, `getBase64FromMediaMessage` | `POST /{phone-number-id}/messages`, `GET /{media-id}` |

La aplicación elige la implementación por el `provider` del canal. Conversaciones, propuestas con
botón, bandeja, voz, topes, retención, avisos y STOP/INICIAR no cambian.

- **Identificador externo:** `assistant_channels.instance` sigue siendo el nombre de la instancia
  (Evolution); para Meta se agregan `phone_number_id` y `waba_id`. Restricciones: los de Evolution
  exigen `instance`; los de Meta, `phone_number_id` (único).
- **Botones:** los mismos ids (`prop:…`, menú) viajan en `interactive.button_reply.id`.
- **Notas de voz:** la referencia guardada (`media`, ≤ 8 KB) es el `media id` de Meta; el worker
  pide la URL (válida 5 min) y la descarga con el token. El audio sigue solo en memoria.

### 3. Un solo webhook de Meta, enrutado por número

Meta envía los eventos de todas las cuentas a **una** URL por app: `/webhooks/whatsapp` (ya existe,
firma HMAC con el App Secret). Se verifica la firma una vez y cada `change` se enruta por
`metadata.phone_number_id`:

- el número de Booka (`WHATSAPP_PHONE_NUMBER_ID`) → notificaciones, como hoy;
- el número de un canal de Meta → asistente (mensajes entrantes y estados de envío);
- un número desconocido → se ignora y se registra (sin el número).

El enrutador vive en la composición (`internal/app`) y habla con cada módulo por su contrato. La
verificación y la lectura del sobre pasan a `internal/platform/meta`, junto con el cliente HTTP
de la Graph API que hoy está en `notifications/infrastructure/whatsapp` (se mueve, no se duplica).

### 4. Vincular con Meta

- **Con la aprobación de Meta (M4):** el dueño toca "Conectar con Facebook" en el portal (Embedded
  Signup, con *coexistence* para seguir usando la app WhatsApp Business). El backend canjea el
  código por el token del negocio, guarda `waba_id`, `phone_number_id` y el token **cifrado**
  (AES-256-GCM, clave `ASSISTANT_META_TOKEN_KEY`; nunca en logs), registra el número si hace falta
  y suscribe la app a la cuenta. Desvincular quita la suscripción y borra el token.
- **Antes de la aprobación (parte A):** un endpoint solo para el **administrador de la
  plataforma** asocia un negocio a un número que ya está en la cuenta de Booka (el número de prueba
  de Meta en QA), con el token de sistema de Booka. Sirve para probar todo el camino de mensajes
  sin Embedded Signup y queda para casos atendidos por Booka.
- **Monitor:** cada `MonitorInterval` consulta el estado y la calidad del número; si Meta lo marca
  desconectado, restringido o con calidad roja, el canal pasa a DISCONNECTED y se avisa como hoy.

### 5. Reglas propias de Meta

- **Ventana de 24 horas:** el asistente siempre responde a un mensaje recibido. La bandeja del
  equipo, pasadas 24 h desde el último mensaje del cliente, responde 409 `WINDOW_CLOSED` (escribir
  fuera de la ventana exige plantilla pagada: fase posterior, con aprobación).
- **Costos:** las respuestas dentro de la ventana no se cobran; el asistente no usa plantillas.
- **Errores:** se clasifican los códigos de Meta (ventana cerrada, número no válido, límite,
  token vencido) en los mismos códigos que ya usa el asistente; nunca se registra el texto de Meta
  ni el número.

### 6. Configuración

| Variable | Proceso | Uso |
|---|---|---|
| `ASSISTANT_PROVIDER` | api, worker | `evolution` (defecto) o `meta` para vinculaciones nuevas |
| `WHATSAPP_APP_SECRET`, `WHATSAPP_WEBHOOK_VERIFY_TOKEN` | api | ya existen; ahora también para el asistente |
| `WHATSAPP_ACCESS_TOKEN`, `WHATSAPP_API_BASE_URL`, `WHATSAPP_GRAPH_VERSION` | api, worker | ya existen; token de sistema de Booka (parte A) |
| `META_APP_ID`, `META_EMBEDDED_SIGNUP_CONFIG_ID` | api | M4 |
| `ASSISTANT_META_TOKEN_KEY` | api, worker | M4: cifra los tokens de los negocios (secreto; la misma en los dos) |

Con `ASSISTANT_PROVIDER=meta` y faltando credenciales, el proceso no arranca (error claro).

## Alternativas

- **Interruptor global sin proveedor por canal:** más simple, pero cambiar el parámetro desconecta
  a todos los negocios y obliga a vincular de nuevo. Descartada.
- **Número de Booka para el asistente con Meta:** no espera a Meta, pero el cliente no habla con
  "su" negocio; el usuario lo descartó en ADR-0040.
- **Un webhook distinto para el asistente:** Meta permite una sola URL de callback por app.
- **Duplicar el cliente de la Graph API en el asistente:** se movería el mismo código dos veces;
  se comparte en `internal/platform/meta`.

### Implementación de M1 (2026-12-17)

- Migración 00063: `assistant_channels.provider` (`evolution` por defecto), `phone_number_id`
  (único, solo dígitos) y `waba_id`; `instance` admite NULL. Restricción `assistant_channels_line`:
  Evolution tiene instancia y no `phone_number_id`; Meta lo contrario.
- `application.Gateway` = `Linker` (vincular y vigilar instancias de Evolution) + `Messenger`
  (texto, botones, audio); el servicio elige el `Messenger` por `channel.Provider` y lo direcciona
  con `Channel.Line()` (instancia o `phone_number_id`). Sin `Messenger` de Meta configurado, los
  mensajes de un canal Meta quedan `FAILED` con `PROVIDER_OFF` (nunca salen por Evolution).
- Con `ASSISTANT_PROVIDER=meta` el dueño no vincula: `POST …/assistant/channel/link` responde
  409 `ASSISTANT_LINK_UNAVAILABLE` (la vinculación por el administrador llega en M5).
- Con `meta` se exigen `WHATSAPP_ACCESS_TOKEN` y `WHATSAPP_APP_SECRET`; la configuración de
  Evolution del asistente sigue exigida mientras haya números de Evolution posibles (se revisa en
  M7).
- El monitor y la desvinculación no tocan Evolution para un canal Meta; el tope
  `ASSISTANT_MAX_INSTANCES` cuenta solo canales Evolution.

### Implementación de M2 (2026-12-17)

- `internal/platform/meta`: cliente Graph compartido (envío de mensajes, lectura y descarga de
  medios, clasificación de errores). Notificaciones lo usa sin cambiar su comportamiento; el
  código de Meta 131047 (fuera de la ventana de 24 h) pasa a `WINDOW_CLOSED`, permanente.
- El token solo viaja a la Graph API o a hosts de medios de Meta (`*.fbsbx.com`,
  `*.whatsapp.net`, por https); otra URL se rechaza antes de llamar (`MEDIA_HOST`).
- `assistant/infrastructure/cloudapi` implementa `Messenger`: texto, botones de respuesta
  (hasta 3; encabezado 60, cuerpo 1024, pie 60 y título de botón 20 caracteres, recortados con
  «…»), y audio por id de medio (`{"id": …}`) leído con `phone_number_id` (Meta verifica que el
  medio sea de ese número), hasta 16 MB. Un menú de más de 3 opciones o un pedido que Meta
  rechaza (`META_<código>`) es `REJECTED`: el asistente envía el texto con los números.
- Se cablea con el token de Booka (`WHATSAPP_ACCESS_TOKEN`); los tokens por negocio llegan con
  M4.

### Implementación de M3 (2026-12-17)

- El webhook de Meta sigue siendo `/webhooks/whatsapp` (módulo de notificaciones): verifica la
  firma una vez y reparte los cambios por `value.metadata.phone_number_id`
  (`meta.SplitByNumber`). El número de Booka, o un cambio sin número, va a notificaciones como
  antes; cualquier otro número va al asistente (`assistanthttp.MetaReceiver`, cableado en
  `cmd/api`). Sin receptor del asistente todo va a notificaciones.
- El asistente busca el canal por `phone_number_id` (solo canales Meta); un número desconocido se
  ignora; el mensaje se guarda una vez por `wamid`; un error responde 500 para que Meta reintente.
  `Channel.Receives` impide que un evento de Evolution llegue a un canal Meta y al revés.
- Tipos leídos: texto, respuesta de botón (`button_reply`, `list_reply`, botón de plantilla) y
  audio (`{"id": …}`); imagen, video, documento, ubicación… → «otro»; reacciones y mensajes de
  sistema se ignoran; los estados de entrega del asistente no se procesan.
- Meta no informa la duración de una nota de voz: se lee del audio Ogg Opus descargado (posición
  del último bloque); el límite de 2 minutos y el uso mensual la usan.

### Implementación de M5 (2026-12-17)

- Bandeja: en un canal que no es de Evolution, responder a mano exige un mensaje del cliente en
  las últimas 24 horas (`CountInboundSince`); si no, 409 `WINDOW_CLOSED` sin enviar nada.
  Evolution no tiene ventana. La vista de la bandeja aún no informa hasta cuándo se puede
  responder (posible campo `replyUntil` para el frontend).
- Vinculación por el administrador de la plataforma:
  `PUT /api/v1/admin/businesses/{businessId}/assistant/meta-number` con `phoneNumberId` (y
  `wabaId` opcional). Comprueba el número en Graph con el token de Booka (desconocido → 400
  `UNKNOWN_NUMBER`; Graph caído → 502), deja el canal `CONNECTED` con los términos aceptados por
  el administrador y audita `assistant.meta_linked`. Funciona con cualquier
  `ASSISTANT_PROVIDER` (solo requiere el token de Meta); sin él, 409
  `ASSISTANT_LINK_UNAVAILABLE`.
- Un número de Meta lo usa un solo canal activo (409 `ASSISTANT_NUMBER_IN_USE`); el negocio con
  un canal Evolution activo o con otro número recibe 409 `ASSISTANT_ALREADY_LINKED`; repetir el
  mismo número no cambia nada.
- Migración 00064: la unicidad de `phone_number_id` pasa a un índice parcial sobre canales no
  `REMOVED`, para reutilizar un número desvinculado.

### Implementación de M6 (2026-12-18)

- Seguridad: solo el administrador de la plataforma vincula un número de Meta (el dueño recibe
  403 auditado), sin asignación masiva; la ruta entra sola en la matriz de credenciales.
- La `api` de QA y PROD también recibe `WHATSAPP_ACCESS_TOKEN` y `WHATSAPP_PHONE_NUMBER_ID`: los
  necesita para distinguir el número de Booka en el webhook y para verificar el número al
  vincular (antes solo los tenía el `worker`).
- Para recibir eventos, la cuenta de WhatsApp del número debe tener suscrita la app de Booka
  (`POST /{waba}/subscribed_apps`); la cuenta de prueba de Meta no la tenía. M4 (Embedded Signup)
  debe hacer esta suscripción al conectar cada número.
- Prueba real con el número de prueba de Meta y la API local (webhook de QA reenviado de forma
  temporal): recibir, botones, paso a persona, IA, nota de voz, bandeja y cita agendada con botón.

### Implementación de M4 (2026-12-18, backend)

- `GET …/assistant/channel` informa `provider` (`evolution`/`meta`, null sin número) y
  `metaSignup {appId, configId}` cuando el dueño puede conectar con Embedded Signup
  (`ASSISTANT_PROVIDER=meta`, `META_APP_ID`, `META_EMBEDDED_SIGNUP_CONFIG_ID`, la clave y el
  secreto de la app). Si no, `metaSignup` es null.
- `POST /api/v1/business/{businessId}/assistant/channel/meta` (OWNER) recibe `code`, `wabaId`,
  `phoneNumberId` y los términos. Antes de gastar el código comprueba que el negocio no tenga otro
  número (409 `ASSISTANT_ALREADY_LINKED`) y que el número no sirva a otro negocio (409
  `ASSISTANT_NUMBER_IN_USE`). Luego: canjea el código (`/oauth/access_token`, sin token; código
  rechazado → 400 `INVALID_CODE`), comprueba con el token del negocio que el número es de esa
  cuenta (si no, 400 `UNKNOWN_NUMBER`), suscribe la app a la cuenta y, solo si el número no está
  aún en la Cloud API, lo registra con un PIN aleatorio de 6 dígitos. Un número de la app WhatsApp
  Business (*coexistence*) ya está en la Cloud API y no se registra. Por último guarda el canal
  `CONNECTED` y las credenciales, y audita `assistant.meta_connected`. Si Meta falla a mitad, no
  se guarda nada (502). Conectar de nuevo el mismo número renueva el token.
- Migración 00065: `assistant_meta_credentials` (una fila por negocio): token y PIN cifrados con
  AES-256-GCM (`internal/platform/secretbox`), el id del negocio como dato asociado (un valor no
  se abre con otro negocio) y `key_version` para rotar la clave. Hay `CHECK` de tamaño, que impide
  guardar un valor sin cifrar.
- El mensajero de Meta envía y descarga audios con el token del negocio cuando el número tiene
  credenciales; los números de Booka (parte A) siguen con el token de sistema.
- Desvincular borra las credenciales en la misma transacción y después quita la suscripción
  (mejor esfuerzo: el token puede estar revocado).
- Monitor (worker, solo números con credenciales): número no `CONNECTED` en Meta o token revocado
  → `DISCONNECTED`; de vuelta `CONNECTED` → `CONNECTED`. **Cambio frente al §4:** la calidad roja
  solo se registra en el log y no desconecta. Un número rojo sigue entregando, y cortarlo dejaría
  sin respuesta a los clientes del negocio.
- Cuando el dueño quita a Booka desde Meta o desde la app WhatsApp Business, el webhook
  `account_update` (PARTNER_REMOVED) no se procesa. El monitor lo detecta porque el token queda
  revocado.
- No se sincroniza el historial ni los contactos de la app (`smb_app_data`, solo posible en las
  primeras 24 h): el asistente no los necesita.
- El `worker` solo necesita `ASSISTANT_META_TOKEN_KEY` (la misma de la `api`); `META_APP_ID`, el
  id de configuración y `WHATSAPP_APP_SECRET` son solo de la `api`.
- Falta el frontend (botón y SDK de Facebook): especificación en
  `docs/plan/assistant-embedded-signup-frontend.md`.

### Implementación de M7 (2026-12-18)

- Guía de operación `docs/operations/whatsapp-meta.md`: variables por proceso, la clave de los
  tokens (generada en el servidor, una por ambiente, copia en el gestor de contraseñas), la
  configuración en Meta (hecha y verificada el 2026-12-18), el token de sistema, el encendido por
  ambiente, la suscripción manual de la cuenta de Booka, el restablecimiento del App Secret y el
  diagnóstico.
- Configuración en Meta: dominios del portal de QA y PROD y configuración de Embedded Signup
  `1995714888066649` (token sin vencimiento, solo WhatsApp Cloud API).
- Quedan dos decisiones para antes de PROD: la URL única del webhook (P74) y la rotación de la
  clave sin reconexión (P75).

## Consecuencias

- (+) Evolution y Meta conviven; el paso a Meta es por negocio y reversible por parámetro.
- (+) La lógica del asistente no cambia; sus pruebas cubren los dos proveedores con dobles.
- (+) Meta da un canal oficial, sin riesgo de bloqueo por WhatsApp Web y sin instancias en memoria.
- (−) Más configuración y secretos (tokens de negocios cifrados).
- (−) El Embedded Signup depende de la aprobación de Meta y del frontend (botón y SDK de Facebook).
- (−) La bandeja pierde la posibilidad de escribir pasadas 24 h con Meta (sin plantillas).
