# Frontend: conectar el número propio con Meta (Embedded Signup) — BOT7 M4

Especificación del panel del dueño para conectar el WhatsApp del negocio con la API oficial de Meta
(ADR-0041 §4). El backend está listo en la rama `feature/bot7-assistant-meta`. El contrato
completo está en `api/openapi.yaml` (operación `connectAssistantMetaNumber` y esquema
`AssistantChannel`).

## Cuándo se muestra

`GET /api/v1/business/{businessId}/assistant/channel` trae dos campos nuevos:

| Campo | Valor |
|---|---|
| `provider` | `"evolution"` (número vinculado con QR), `"meta"` (API oficial) o `null` (sin número) |
| `metaSignup` | `{ "appId": "…", "configId": "…" }` si el dueño puede conectar con Meta; si no, `null` |

- `metaSignup` no nulo → el panel ofrece **"Conectar con WhatsApp"** (Embedded Signup) **en lugar
  del QR**. En ese caso `POST …/assistant/channel/link` responde 409 `ASSISTANT_LINK_UNAVAILABLE`.
- `metaSignup` nulo → el panel sigue igual que hoy (QR o código de 8 caracteres).
- No hay que poner en el frontend ningún id de Meta: `appId` y `configId` vienen del backend.

## Flujo

1. El dueño acepta los términos (`currentTermsVersion`), igual que con el QR.
2. Cargar el SDK de Facebook solo en esta pantalla:
   `https://connect.facebook.net/en_US/sdk.js` (async, defer, crossorigin anonymous), y en
   `fbAsyncInit` llamar `FB.init({ appId: metaSignup.appId, autoLogAppEvents: true, xfbml: true, version: 'v27.0' })` (la versión vigente según Meta en 2026-12; el SDK no hace llamadas de Graph en este flujo).
3. Registrar **antes** de abrir el flujo un `window.addEventListener('message', …)`:
   - Ignorar todo evento cuyo `event.origin` no termine en `facebook.com`.
   - `JSON.parse(event.data)`; usar solo `type === 'WA_EMBEDDED_SIGNUP'`.
   - `event` `FINISH` (número nuevo) o `FINISH_WHATSAPP_BUSINESS_APP_ONBOARDING` (número de la
     app WhatsApp Business): guardar `data.waba_id` y `data.phone_number_id`.
   - `event` `CANCEL`: el dueño cerró el flujo (`data.current_step`). Mostrar "No se completó la
     conexión" con opción de reintentar.
   - `event` `ERROR`: mostrar `data.error_message` (texto de Meta) y el `data.session_id` para
     soporte.
4. Al tocar el botón:

   ```js
   FB.login(callback, {
     config_id: metaSignup.configId,
     response_type: 'code',
     override_default_response_type: true,
     extras: {
       setup: {},
       featureType: 'whatsapp_business_app_onboarding', // permite el número de la app WhatsApp Business
       sessionInfoVersion: '3'
     }
   });
   ```

5. En el `callback`, si `response.authResponse?.code` existe y ya llegaron `waba_id` y
   `phone_number_id` por el evento `message`, enviar **de inmediato** (el código vence a los
   5 minutos y sirve una sola vez). El evento y el callback pueden llegar en cualquier orden:
   esperar a tener los tres datos.

   `POST /api/v1/business/{businessId}/assistant/channel/meta`

   ```json
   {
     "code": "<authResponse.code>",
     "wabaId": "<waba_id>",
     "phoneNumberId": "<phone_number_id>",
     "acceptTerms": true,
     "termsVersion": "<currentTermsVersion>"
   }
   ```

6. Respuesta 200: el canal (`AssistantChannel`) con `status: "CONNECTED"`, `provider: "meta"` y
   `phone`. No hace falta sondear: con Meta queda conectado al instante.

## Errores

| HTTP | Código | Qué mostrar |
|---|---|---|
| 400 | `code` `INVALID_CODE` | "La conexión con Meta venció. Inténtalo de nuevo." (abrir el flujo otra vez) |
| 400 | `phoneNumberId` `UNKNOWN_NUMBER` | "Ese número no está en la cuenta que elegiste." |
| 400 | `TERMS_NOT_ACCEPTED` / `TERMS_VERSION_OUTDATED` | Pedir aceptar los términos vigentes |
| 409 | `ASSISTANT_ALREADY_LINKED` | "El negocio ya tiene otro número; desvincúlalo primero." |
| 409 | `ASSISTANT_NUMBER_IN_USE` | "Ese número ya atiende otro negocio en Booka." |
| 409 | `ASSISTANT_LINK_UNAVAILABLE` / `ASSISTANT_DISABLED` | "La conexión con WhatsApp no está disponible." |
| 502 | `WHATSAPP_GATEWAY_UNAVAILABLE` | "Meta no respondió. Inténtalo de nuevo." |

Solo pueden conectar los **OWNER** (otros roles: 403).

## Después de conectar

- Desvincular es el mismo `DELETE …/assistant/channel`. Booka deja de recibir mensajes de esa
  cuenta. El dueño puede quitar también el acceso de Booka en su Business Manager.
- Si el dueño quita a Booka desde Meta o desde la app WhatsApp Business, el canal pasa a
  `DISCONNECTED` en minutos. El panel ofrece "Conectar de nuevo" con el mismo flujo.
- Con número de la app WhatsApp Business (*coexistence*), el dueño sigue usando la app en su
  celular. El asistente responde por la API y los mensajes se ven en los dos lados.
- Con Meta, la bandeja solo puede responder dentro de las 24 horas siguientes al último mensaje
  del cliente (409 `WINDOW_CLOSED`, ya documentado en M5).

## Requisitos de Meta (los configura Booka, no el frontend)

- El dominio del portal debe estar en **Facebook Login for Business → Settings → Allowed domains**
  y en **Valid OAuth redirect URIs**, con HTTPS (también el de QA).
- La configuración de Embedded Signup (`configId`) se crea en **Facebook Login for Business →
  Configurations** desde la plantilla de WhatsApp Embedded Signup.

## Prompt para el frontend

> En el panel del asistente de WhatsApp del negocio, cuando `GET /api/v1/business/{businessId}/assistant/channel`
> traiga `metaSignup` (no nulo), reemplaza el QR por un botón "Conectar con WhatsApp" que abra el
> Embedded Signup de Meta. Sigue `docs/plan/assistant-embedded-signup-frontend.md` del backend:
> carga el SDK de Facebook solo en esa pantalla con `metaSignup.appId`; escucha los eventos
> `message` de origen `facebook.com` con `type: 'WA_EMBEDDED_SIGNUP'` (FINISH o
> FINISH_WHATSAPP_BUSINESS_APP_ONBOARDING dan `waba_id` y `phone_number_id`; CANCEL y ERROR se
> muestran al dueño); llama `FB.login` con `config_id: metaSignup.configId`,
> `response_type: 'code'`, `override_default_response_type: true` y
> `extras: { setup: {}, featureType: 'whatsapp_business_app_onboarding', sessionInfoVersion: '3' }`.
> Cuando tengas el `code` y los dos ids, envía de inmediato
> `POST /api/v1/business/{businessId}/assistant/channel/meta` con
> `{ code, wabaId, phoneNumberId, acceptTerms: true, termsVersion: currentTermsVersion }`. La
> respuesta es el canal ya `CONNECTED` (`provider: "meta"`). Muestra los errores con la tabla del
> documento. Usa el campo nuevo `provider` para mostrar "API oficial de WhatsApp" o "WhatsApp
> vinculado con QR". Si `metaSignup` es nulo, el panel queda como hoy. Solo los OWNER ven el botón.
> Nunca registres en consola ni en analítica el `code` ni los ids.
