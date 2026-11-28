# ADR-0024: Pago de planes con pasarela simulada, prorrateo y tarjeta para la renovación

- Estado: Aceptado (decisiones del usuario, 2026-11-28) · Fecha: 2026-11-28
- Fase 11B, tarea 11B.2. Sigue a ADR-0023 (planes) y ADR-0018 (demo y suscripciones). La
  renovación automática, `PAST_DUE`, los avisos y la retención quedan para la 11B.3.

## Contexto
Los planes ya existen (ADR-0023), pero el dueño todavía no puede pagarlos. La pasarela real
(Wompi o Mercado Pago) está en negociación, así que hay que simular sus respuestas sin atar el
diseño a ninguna. Decisiones del usuario (2026-11-28):

1. **Pagar durante la demo:** el período pagado empieza cuando vence la demo (no se pierden los
   días que quedan).
2. **Cambiar de plan o de período con un período pagado:** se aplica **de inmediato con
   prorrateo**, tanto al subir como al bajar.
3. **Renovación con cobro automático** usando la tarjeta tokenizada por la pasarela (11B.3).

## Decisión

### Puerto de pasarela
`application.PaymentGateway` con tres operaciones: `Name`, `CreateCheckout` (devuelve la URL de
la página de pago de la pasarela) y `ParseEvent` (verifica la firma de una notificación y la lee).
El cobro con token (renovación) se agrega en la 11B.3. Wompi o Mercado Pago serán otro adaptador;
los casos de uso no cambian.

### Pasarela simulada (`fake`)
- Solo en desarrollo y QA: `PAYMENT_GATEWAY=fake` es el valor por defecto fuera de producción y la
  configuración **la rechaza en producción**.
- Su página de pago la sirve esta API: `GET /api/v1/payments/fake-checkout/{reference}` muestra el
  plan, el monto y tres botones (aprobar, rechazar por fondos, error de la pasarela). El `POST`
  firma el evento con HMAC-SHA256 (`X-Fake-Signature`, secreto `PAYMENT_WEBHOOK_SECRET` o uno
  aleatorio por proceso) y lo procesa **por el mismo camino que un webhook real**, verificación
  incluida. Con formulario muestra el resultado y el enlace «Volver a Booka»; con JSON devuelve el
  estado y la URL de regreso (pruebas y automatización).
- La aprobación trae un token de tarjeta (`fake_tok_…`) y la etiqueta «VISA •••• 4242».

### Flujo
1. `POST /business/{id}/subscription/checkout` `{plan, period}` (OWNER): valida el plan (ofrecido,
   que quepan los profesionales activos), calcula la cotización y crea un pago `PENDING` con
   referencia aleatoria (`bk_` + 32 hex). La pasarela devuelve `checkoutUrl`. El dueño vuelve a
   `PAYMENT_RETURN_URL?businessId=…&paymentId=…` (por defecto `PUBLIC_APP_URL/pagos/resultado`),
   que consulta `GET /business/{id}/payments/{paymentId}`.
2. `POST /payments/webhooks/{gateway}` (público, firmado): cada evento se guarda en
   `payment_events` (clave gateway + id) y se aplica **una sola vez**; el pago se bloquea
   (`FOR UPDATE`) y solo se decide si está `PENDING`; una aprobación con otro monto o moneda se
   rechaza (pago `ERROR`, auditado). Aprobado → `subscription.paid`: estado `ACTIVE`, plan,
   período, tarjeta. Rechazado o error → la suscripción no cambia.
3. Si el saldo a favor cubre todo el precio, no se llama a la pasarela: el pago nace `APPROVED`
   (`gateway = credit`) y el plan se aplica al momento.

### Cotización y prorrateo (dominio `Subscription.Quote` y `ApplyPayment`)
- Sin período pagado (`SUBSCRIBE`): precio del plan y período, menos el saldo a favor.
- Con período pagado y otro plan o período (`CHANGE`): lo **no usado** del período actual
  (`period_amount × tiempo restante / duración`, redondeado hacia abajo a pesos enteros) se suma al
  saldo; el saldo paga el nuevo período (`creditApplied`) y el resto se cobra (`amount`). El nuevo
  período empieza **ya**. Si el saldo supera el precio, no se cobra nada y lo que sobra queda como
  saldo para los próximos cobros.
- El mismo plan y período que ya se paga → 409 `ALREADY_SUBSCRIBED` (se renueva solo).

### Datos (migración 00033)
- `subscriptions`: `billing_period`, `period_start`, `period_end`, `period_amount_minor` (precio
  completo del período, base del prorrateo), `credit_minor`, `payment_token` (token de la
  pasarela; nunca se registra ni se muestra), `payment_method_label`.
- `payments`: referencia única, tipo (`SUBSCRIBE`, `CHANGE`, `RENEWAL`), plan, período,
  `price = credit_applied + amount`, moneda, estado (`PENDING`, `APPROVED`, `DECLINED`, `ERROR`),
  pasarela, transacción de la pasarela (única por pasarela), URL de pago.
- `payment_events`: eventos recibidos, para aplicarlos una vez.

### Seguridad
- Nunca se reciben datos de tarjeta (página de la pasarela; PCI DSS SAQ-A).
- Eventos firmados, comparación en tiempo constante, monto y moneda verificados, idempotencia.
- La referencia es aleatoria de 128 bits; la página simulada no existe en producción.
- Pagar y ver pagos: solo el OWNER del negocio (y PLATFORM_ADMIN); otro negocio responde 404.

## Consecuencias
- El frontend necesita: la página de planes con «Pagar» (`checkout` → redirigir a `checkoutUrl`),
  la página de resultado (`/pagos/resultado`, consulta el pago) y mostrar período, fecha de
  renovación, saldo y tarjeta (`GET /business/{id}`).
- 11B.3: cobro automático con el token al vencer el período, `PAST_DUE` con reintentos, avisos por
  correo, vencimiento y retención de 30 días.
- Al elegir la pasarela real: adaptador nuevo, su secreto en el `.env`, su URL de webhook
  registrada en la pasarela y prueba en su modo sandbox. Facturación electrónica DIAN pendiente
  (P39).
