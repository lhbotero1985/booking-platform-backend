# Prompt para el frontend: panel del asistente de WhatsApp (solo Meta)

Para pegar en la sesión del repositorio `booking-platform-frontend` (app `business-web`). El panel
se construye desde cero; no hay QR ni Evolution en el portal.

```text
Tarea: en business-web, construir desde cero el panel "Asistente de WhatsApp" del negocio, con la conexión
OFICIAL de WhatsApp vía Meta Embedded Signup. No existe nada previo del asistente en el front: no hay QR, ni
Evolution, ni vinculación con código. NO implementes QR ni POST .../assistant/channel/link.

Fuentes (léelas completas antes de empezar):
- ../booking-platform-backend/docs/plan/assistant-embedded-signup-frontend.md (flujo de Meta, eventos y tabla de errores)
- ../booking-platform-backend/api/openapi.yaml: getAssistantChannel, setAssistantEnabled, unlinkAssistantChannel,
  connectAssistantMetaNumber y los esquemas AssistantChannel, AssistantChannelPatch, AssistantMetaSignup y
  AssistantMetaConnectRequest.
- Términos del dueño: ../booking-platform-backend/docs/plan/assistant-plan.md §8, versión "meta-v1" ("Términos para
  un número conectado con Meta": los siete puntos de "Términos que acepta el dueño al activar" con el punto 1
  reemplazado por "Conexión oficial"). Guárdalos en un mapa por versión ({ 'meta-v1': ... }) y muestra el texto de
  channel.currentTermsVersion; si llega una versión que el front no conoce, no muestres el botón y pide
  actualizar la página. No muestres el texto de "v1" (habla de Evolution, que el portal no usa).

Alcance (solo esto; la bandeja de conversaciones es otra tarea):

1. Ruta/página "Asistente de WhatsApp" en el menú del negocio. La ven todos los miembros; solo el OWNER puede
   conectar, activar/desactivar y desvincular (los demás ven el estado en solo lectura).

2. Datos: GET /api/v1/business/{businessId}/assistant/channel devuelve AssistantChannel:
   status (UNLINKED | LINKING | CONNECTED | DISCONNECTED), phone (E.164 o null), enabled, linkedAt, termsVersion,
   termsAcceptedAt, currentTermsVersion, available, provider ("meta" | "evolution" | null) y metaSignup
   ({ appId, configId } o null).

3. Estados de la pantalla:
   - available=false → "El asistente de WhatsApp aún no está disponible." Nada más.
   - UNLINKED o DISCONNECTED con metaSignup != null → explicación breve, términos con checkbox obligatorio y
     botón "Conectar con WhatsApp". En DISCONNECTED: aviso "Tu número se desconectó" y botón "Conectar de nuevo".
   - UNLINKED con metaSignup == null → "La conexión con WhatsApp no está disponible por ahora."
   - CONNECTED → número (phone), "API oficial de WhatsApp" (provider "meta"), fecha de conexión, interruptor
     "Asistente activo" (PATCH .../assistant/channel { enabled }) y botón "Desvincular número"
     (DELETE .../assistant/channel, 204, con confirmación en un modal propio, no window.confirm).
     Si provider es "evolution", muestra "WhatsApp vinculado con QR" (puede venir de datos antiguos).
   - LINKING no debería ocurrir con Meta; trátalo como UNLINKED.

4. Conectar (solo OWNER, con términos aceptados):
   a. Carga el SDK https://connect.facebook.net/en_US/sdk.js solo en esta página (async, defer,
      crossorigin anonymous) y FB.init({ appId: metaSignup.appId, autoLogAppEvents: true, xfbml: true,
      version: 'v27.0' }). No escribas appId ni configId en el código: vienen del backend.
   b. ANTES de abrir el flujo, window.addEventListener('message', ...): ignora todo evento cuyo origin no
      termine en facebook.com; JSON.parse(event.data) dentro de try/catch; usa solo type === 'WA_EMBEDDED_SIGNUP':
      - event FINISH o FINISH_WHATSAPP_BUSINESS_APP_ONBOARDING → guarda data.waba_id y data.phone_number_id.
      - CANCEL → "Cancelaste la conexión." (data.current_step solo como contexto).
      - ERROR → muestra data.error_message.
   c. FB.login(callback, { config_id: metaSignup.configId, response_type: 'code',
      override_default_response_type: true,
      extras: { setup: {}, featureType: 'whatsapp_business_app_onboarding', sessionInfoVersion: '3' } }).
      El code está en response.authResponse.code.
   d. El code y el mensaje FINISH llegan en cualquier orden: cuando tengas los tres valores, envía DE INMEDIATO
      (el code sirve una vez y dura 5 minutos):
      POST /api/v1/business/{businessId}/assistant/channel/meta
      { code, wabaId, phoneNumberId, acceptTerms: true, termsVersion: channel.currentTermsVersion }   // "meta-v1"
      La respuesta es el AssistantChannel ya CONNECTED; pinta la pantalla con ella. Quita el listener al terminar.
   e. Errores (application/problem+json), con la tabla del documento: INVALID_CODE, UNKNOWN_NUMBER, BOOKA_NUMBER,
      TERMS_NOT_ACCEPTED / TERMS_VERSION_OUTDATED, ASSISTANT_ALREADY_LINKED, ASSISTANT_NUMBER_IN_USE,
      ASSISTANT_LINK_UNAVAILABLE / ASSISTANT_DISABLED, WHATSAPP_GATEWAY_UNAVAILABLE (502). Un code fallido no se
      reintenta: el dueño vuelve a abrir el flujo.

5. Textos de ayuda en la pantalla de conexión:
   - Puede usar el número de la app WhatsApp Business que ya tiene: lo sigue usando en el celular y el
     asistente responde en paralelo.
   - O un número nuevo que no esté en WhatsApp.
   - Desde Booka, el equipo solo puede escribirle a un cliente dentro de las 24 horas siguientes a su último
     mensaje (regla de Meta).

6. Seguridad: nunca registres en consola, Sentry ni analítica el code, el waba_id ni el phone_number_id. Si hay
   CSP, permite script-src https://connect.facebook.net y frame-src/connect-src https://www.facebook.com
   https://facebook.com.

7. Pruebas: unitarias del componente con FB y window.postMessage simulados: available=false, metaSignup null,
   UNLINKED → FINISH + code → POST correcto, code antes que FINISH y al revés, CANCEL, ERROR, origen ajeno
   ignorado, error 409 ASSISTANT_NUMBER_IN_USE, CONNECTED con interruptor y desvincular, usuario no OWNER en solo
   lectura.

8. Entrega: PR a qa y despliegue en QA (https://booka-app-qa.duckdns.org, ya permitido en Meta). Avísame cuando
   esté en QA para la prueba real.
```
