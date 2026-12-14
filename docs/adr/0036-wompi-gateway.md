# ADR-0036: Pasarela Wompi para las suscripciones, con fuente de pago para la renovación

- **Estado:** Aceptado (2026-12-12, decisiones del usuario: Wompi, cuenta de Booka, opción B).
- **Relacionado:** ADR-0024 (pagos y pasarela simulada), ADR-0025 (renovación, `PAST_DUE`),
  ADR-0026 (cancelar la renovación). Cierra P47.

## Contexto

La pasarela real de la Fase 11B es **Wompi** (Colombia). Con ella se cobra **solo la suscripción
de Booka a los negocios**. La cuenta de Wompi es de Booka: el dinero llega a Booka y no a cada
negocio. El usuario eligió la **opción B**: el dueño guarda una tarjeta o una cuenta Nequi y las
renovaciones se cobran solas.

Lo que dice la documentación de Wompi (docs.wompi.co, consultada el 2026-12-12):

- **Ambientes.** Sandbox `https://sandbox.wompi.co/v1` con llaves `pub_test_`/`prv_test_`.
  Producción `https://production.wompi.co/v1` con `pub_prod_`/`prv_prod_`. Hay dos secretos
  más: eventos (`test_events_`/`prod_events_`) e integridad (`test_integrity_`/`prod_integrity_`).
- **Web Checkout** (`https://checkout.wompi.co/p/`). Recibe `public-key`, `currency`,
  `amount-in-cents`, `reference` (única), `signature:integrity` y `redirect-url`. La firma es
  `SHA256(referencia + monto_en_centavos + moneda + secreto_integridad)`. **No crea una fuente
  de pago**: Wompi dice que lo ofrecerá "pronto" en el Widget.
- **Fuente de pago**, en tres pasos:
  1. tokenizar la tarjeta (`POST /tokens/cards`, cifrada con JWE) o la cuenta Nequi
     (`POST /tokens/nequi`) con la llave **pública**, desde el cliente;
  2. `POST /payment_sources` con la llave **privada**: `type`, `token`, `customer_email`,
     `acceptance_token` y `accept_personal_auth`;
  3. cobrar con `POST /transactions`: `amount_in_cents`, `currency`, `signature`,
     `customer_email`, `reference`, `payment_source_id` y `payment_method.installments` (solo
     tarjeta).
- **Tokens de aceptación.** `GET /merchants/info` con el header `x-merchant-public-key`
  devuelve los términos y la autorización de datos personales, cada uno con su `permalink`.
  El usuario debe aceptarlos de forma explícita. `GET /merchants/{llave}` dejó de existir el
  31-oct-2026.
- **Eventos.** El evento es `transaction.updated`. El checksum es
  `SHA256(valores de signature.properties + timestamp + secreto_eventos)` y llega en
  `signature.checksum` o en el header `X-Event-Checksum`. Hay que responder 200. Si no, Wompi
  reintenta solo 3 veces: a los 30 minutos, a las 3 horas y a las 24 horas.
- **Transacciones.** Estados `PENDING`, `APPROVED`, `DECLINED`, `VOIDED` y `ERROR`. La consulta
  `GET /transactions/{id}` (y `GET /transactions?reference=`) solo funciona con la llave privada.
- **Datos de prueba.** Tarjetas `4242 4242 4242 4242` (aprobada) y `4111 1111 1111 1111`
  (rechazada). Nequi `3991111111` (aprobado) y `3992222222` (rechazado).

## Decisión

### Adaptador `wompi` (`subscriptions/infrastructure/gateway/wompi`)

Implementa el puerto `PaymentGateway`. Los casos de uso no cambian.

| Operación | Wompi |
|---|---|
| `CreateCheckout` | URL del Web Checkout con la firma de integridad. `redirect-url` es la página de resultado (`PAYMENT_RETURN_URL?businessId=…&paymentId=…`) |
| `ParseEvent` | Verifica el checksum en tiempo constante, sin importar mayúsculas o minúsculas, y lee `transaction.updated`. El id del evento es `<transacción>:<estado>` (Wompi no manda uno). Otros tipos de evento se aceptan con 200 y no cambian nada (`ErrUnsupportedEvent`) |
| `Charge` | `POST /transactions` con la fuente de pago y la firma. Wompi responde `PENDING` y el adaptador consulta la transacción unos segundos (hasta 5 intentos, uno por segundo). Si sigue pendiente, la decide el evento o la conciliación |
| `MethodSetup` *(nuevo)* | `GET /merchants/info`: llave pública, URL del API y los dos tokens de aceptación con sus enlaces |
| `SaveMethod` *(nuevo)* | `POST /payment_sources` con la llave privada y el correo del dueño. Una fuente distinta de `AVAILABLE` → `ErrMethodDeclined` |
| `LookupTransaction` *(nuevo)* | `GET /transactions?reference=` con la llave privada (conciliación) |

- **Correspondencia de estados.** `VOIDED` sobre un pago pendiente cuenta como `DECLINED`. Una
  anulación de un pago ya aprobado no cambia nada: los reembolsos quedan fuera de alcance.
- **Token guardado.** `subscriptions.payment_token` guarda `CARD:<id>` o `NEQUI:<id>`. El tipo
  decide si el cobro lleva `installments: 1`. El token nunca se registra en logs ni se muestra.
- **Etiqueta.** Para Nequi, «Nequi •••• 1703» (de `public_data`). Para tarjeta, «VISA •••• 4242»:
  al crear la fuente, Wompi devuelve en `public_data` el `bin` y los `last_four` (no la marca;
  verificado en sandbox el 2026-12-14, aunque la documentación solo muestra `type`). La marca sale
  del BIN (VISA, MASTERCARD, AMEX, DINERS, DISCOVER) y los datos de Wompi priman sobre los
  `brand`/`lastFour` que mande el cliente, que quedan de respaldo. Sin marca reconocible queda
  «Tarjeta •••• 4242»; sin últimos cuatro, «Tarjeta». Solo es la etiqueta que ve el dueño: el BIN
  no se guarda ni se registra.
- **Monto.** Booka guarda el dinero en unidades menores (centavos de COP), igual que
  `amount_in_cents`: se envía tal cual.
- **Errores de Wompi.** Se registran solo el código HTTP y el tipo de error, nunca el cuerpo.

### Guardar el método de pago (opción B)

| Endpoint | Qué hace |
|---|---|
| `GET /business/{id}/subscription/payment-method/setup` (OWNER) | `{gateway, publicKey, apiBaseUrl, termsUrl, termsAcceptanceToken, personalDataUrl, personalDataAcceptanceToken}`. Con la pasarela simulada, `gateway: "fake"` y valores vacíos |
| `PUT /business/{id}/subscription/payment-method` (OWNER) | `{type: CARD\|NEQUI, token, termsAcceptanceToken, personalDataAcceptanceToken, brand?, lastFour?}`. Crea la fuente con la pasarela **fuera** de la transacción de la base de datos y luego la guarda (reemplaza la anterior). Si la suscripción está en `PAST_DUE`, el próximo intento de cobro pasa a "ya". Devuelve `{paymentMethod}`. Se audita como `subscription.payment_method_saved` |

- **Errores.** 409 `PAYMENT_METHOD_DECLINED` cuando la pasarela no acepta el método. 409
  `INVALID_ACCEPTANCE` cuando el token de aceptación no sirve o venció. 502
  `PAYMENT_GATEWAY_ERROR`. 503 `PAYMENTS_UNAVAILABLE`.
- **Datos de la tarjeta.** Van del cliente a Wompi y nunca llegan a Booka. El formulario vive
  en el frontend de Booka, así que el alcance PCI pasa de SAQ-A a **SAQ A-EP** (decisión del
  usuario).
- **Correo.** El de la cuenta del dueño que guarda el método (`customer_email` de la fuente). En
  los cobros se usa el del primer dueño activo del negocio.

### Cobro en el checkout con el método guardado

Si la pasarela lo permite (Wompi; la simulada no, para no cambiar las pruebas E2E existentes) y
la suscripción tiene un método guardado, `POST …/subscription/checkout` **cobra ese método** en
lugar de mandar al Web Checkout. Responde `checkoutUrl: null` y el pago `APPROVED`, `DECLINED` o
`PENDING`. Un rechazo en el checkout no lleva la suscripción a `PAST_DUE`: solo los cobros de
renovación lo hacen.

### Conciliación (job `subscriptions.reconcile`, cada 15 minutos)

Revisa los pagos `PENDING` de la pasarela creados hace entre 10 minutos y 48 horas, hasta 50 por
ejecución. Los consulta en Wompi por referencia y aplica su estado final **por el mismo camino
que el evento** (mismo id `<transacción>:<estado>`, así el webhook y la conciliación no lo
aplican dos veces). Cubre los eventos que no llegaron. Migración 00056: índice parcial de los
pagos `PENDING`.

### Configuración

- `PAYMENT_GATEWAY=wompi` (permitido en producción).
- `WOMPI_ENV`: `sandbox`, o `production` (obligatorio en producción).
- `WOMPI_PUBLIC_KEY`, `WOMPI_PRIVATE_KEY`, `WOMPI_EVENTS_SECRET` y `WOMPI_INTEGRITY_SECRET`:
  obligatorios. Sus prefijos deben corresponder al ambiente; si no, el proceso no arranca.
- Gitleaks detecta `prv_(test|prod)_`, `(test|prod)_events_` y `(test|prod)_integrity_`.
- La URL de eventos que se registra en Wompi es
  `https://<api>/api/v1/payments/webhooks/wompi`.

## Consecuencias

- El frontend necesita el formulario de tarjeta y Nequi (tokeniza con Wompi), las casillas de
  aceptación y el manejo de `checkoutUrl: null` en el checkout.
- DEV, CI y la suite E2E siguen con `fake`, que también implementa `MethodSetup` y `SaveMethod`
  con los tokens `fake_tok_ok` y `fake_tok_fails`.
- QA puede usar el sandbox de Wompi (W5: secretos en el `.env` del servidor y URL de eventos
  registrada). Pasar a producción es un recurso pago y requiere autorización.
- **Verificado en el sandbox (W5, 2026-12-12):** guardar la fuente de pago (Nequi) y cobrarla con
  `POST /transactions` tal como lo envía el adaptador: aprobado (Nequi `3991111111`) y rechazado
  (Nequi `3992222222`, cuyo token sí queda `APPROVED`: el rechazo llega en el cobro). Un token de
  aceptación alterado → `INVALID_ACCEPTANCE`.
- **Pendiente de verificar en el sandbox:**
  - el Web Checkout con la firma de integridad y el evento firmado (requiere pagar en el navegador y
    la URL de eventos registrada en el panel);
  - el formato de la respuesta de `GET /transactions?reference=` (conciliación de un pago pendiente);
  - el uso de `recurrent: true` (COF). Hoy no se envía.
- La factura electrónica DIAN de la suscripción sigue pendiente (P39).
