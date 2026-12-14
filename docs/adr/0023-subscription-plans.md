# ADR-0023: Planes de suscripción, una demo por cuenta y límite de profesionales

- Estado: Aceptado (decisiones del usuario, 2026-11-28) · Fecha: 2026-11-28
- Fase 11B (Suscripciones y pagos), tarea 11B.1. Modifica ADR-0018 (la demo deja de ser por
  negocio: una por cuenta). Las tareas 11B.2 (pasarela simulada, cobro y webhooks) y 11B.3
  (renovación, `PAST_DUE`, avisos) vienen después.

## Contexto
El usuario definió los planes y precios de la plataforma, mensuales y anuales (el anual con 20 %
de descuento). Todavía no hay pasarela de pagos: se negocia con Wompi o Mercado Pago, así que los
cobros se simularán (11B.2). Decisiones del usuario (2026-11-28):

1. **Se cobra por negocio.** Cada negocio paga su propio plan; el plan **no** limita el número de
   negocios (se descartó "Pro: 3 negocios, Premium: 10").
2. **El plan limita los profesionales activos del negocio:** Booka Solo 1, Booka Pro 5, Booka
   Premium ilimitados.
3. **Demo: un solo negocio por cuenta.** El primer negocio de la cuenta tiene la demo de 7 días;
   un negocio adicional se paga desde el principio.
4. **Bajar de plan:** se bloquea si el negocio tiene más profesionales activos de los que permite
   el plan nuevo; el dueño desactiva primero los que sobran. Nada se apaga solo.
5. **Renovación:** cobro automático con tarjeta tokenizada por la pasarela (11B.2/11B.3).

## Decisión

### Planes (tabla `plans`, migración 00032)
| Clave | Nombre | Profesionales activos | Mensual (COP) | Anual (COP, −20 %) |
|---|---|---|---|---|
| `solo` | Booka Solo | 1 | 29.900 | 287.040 |
| `pro` | Booka Pro | 5 | 59.900 | 575.040 |
| `premium` | Booka Premium | ilimitados | 89.900 | 862.080 |

- Precios en unidades menores (ADR-0015): 29.900 COP = `2990000`. El precio anual se guarda (no
  se calcula), así el administrador puede redondearlo.
- El `PLATFORM_ADMIN` edita nombre, precios, límite, orden y si se ofrece (`active`). La clave y
  la moneda no cambian y un plan no se borra. Un precio nuevo aplica a los próximos cobros; un
  límite menor no desactiva profesionales, solo impide agregar más; un plan inactivo deja de
  ofrecerse y los negocios que lo tienen lo conservan.
- `GET /api/v1/plans` (público) lista los planes ofrecidos.

### Suscripción del negocio
- `subscriptions.plan_key` (nulo mientras no hay plan: demo o pendiente de pago).
- Estado nuevo **`PENDING_PAYMENT`**: negocio creado después de la demo de la cuenta. Se puede
  configurar, pero **no es visible ni reservable** hasta que se pague (o el administrador lo active
  o le dé una demo). El job de vencimiento no lo toca.
- **Una demo por cuenta:** `subscriptions.trial_owner_id` guarda la cuenta que usó su demo con ese
  negocio; índice único parcial (`subscriptions_one_trial_per_owner`). Las altas de una misma cuenta
  se serializan con un *advisory lock* de transacción y el índice es la red de seguridad. Una demo
  que da el administrador (`extend-trial` sobre un negocio pendiente) no cuenta como la de la cuenta.
- Negocios existentes (migración): el negocio más antiguo de cada dueño queda como su demo.

### Límite de profesionales
- Sin plan (demo o pendiente de pago): **5** profesionales activos (como Booka Pro, para probar el
  trabajo en equipo).
- Crear un profesional (nace `ACTIVE`) o reactivarlo más allá del límite → 409
  `PLAN_LIMIT_REACHED`. El módulo `professionals` pide el límite al contrato
  `subscriptions.ProfessionalLimits`, que **bloquea la fila de la suscripción** en la misma
  transacción: altas simultáneas y cambios de plan quedan serializados (probado con 12 altas
  simultáneas: exactamente 5).
- Cambiar de plan (11B.1: solo el administrador, `PUT /admin/businesses/{id}/subscription/plan`)
  cuenta los profesionales activos (contrato `professionals.ActiveCounter`) bajo el mismo bloqueo:
  si no caben → 409 `PLAN_TOO_SMALL`; un plan inactivo → 409 `PLAN_INACTIVE`.
- La vista del dueño (`GET /business/{id}`) muestra `subscription.plan` y
  `subscription.maxProfessionals`.

### Dependencias entre módulos
`professionals` importa `subscriptions/contract` y `subscriptions` importa
`professionals/contract` (solo contratos, sin ciclos de paquetes); la composición
(`app.LinkPlanLimits`) los conecta. depguard lo permite de forma explícita.

## Consecuencias
- La creación por autoservicio de un segundo negocio ya no trae demo: el frontend debe mostrar
  "pendiente de pago" (`subscription.status = PENDING_PAYMENT`) y, cuando exista 11B.2, llevar al
  pago.
- ~~`OWNED_BUSINESS_LIMIT` (2 por defecto) sigue limitando los negocios propios por cuenta~~.
  **Actualización 2026-11-28 (decisión del usuario, P46):** "si paga puede tener los negocios que
  quiera". Se eliminó `OWNED_BUSINESS_LIMIT`: los negocios pagados no tienen límite, pero una
  cuenta **no crea otro negocio mientras tenga uno `PENDING_PAYMENT`** (409
  `UNPAID_BUSINESS_PENDING`, "paga el pendiente primero"), así no se acumulan negocios sin pagar.
  Lo revisa el módulo de suscripciones (`CheckNewBusiness`, migración 00035
  `subscriptions.owner_id`) con el mismo bloqueo por cuenta del alta; solo aplica al autoservicio
  (el administrador puede crear negocios para un dueño). Los precios anuales quedan exactos.
- Pendiente en 11B.2/11B.3: elegir plan y período y pagar (checkout simulado), webhooks firmados e
  idempotentes, cobro automático, `PAST_DUE` con reintentos, avisos y la retención de 30 días
  (incluidos los negocios `PENDING_PAYMENT` que nunca se pagan).
