# ADR-0018: Alta autoservicio, demo de 7 días y suscripciones

- Estado: Aceptado (decisión del usuario, 2026-11-24) · Fecha: 2026-11-24
- Modifica P10 (antes: solo el administrador crea negocios) y la regla "pagos fuera del MVP"
  (riesgo R8). Complementa ADR-0007 (autorización) y ADR-0008 (jobs).

## Contexto
El modelo de negocio definido por el usuario: el dueño de una barbería entra al portal, crea su
negocio y lo configura durante **una semana de demo**; después debe pagar para seguir usándolo.
Decisiones del usuario (2026-11-24):
1. Durante la demo el negocio **puede recibir reservas reales** (es visible para clientes).
2. Si no paga al terminar la demo, los datos se conservan **30 días** y luego se eliminan.
3. El alta autoservicio entra en la Fase 4 (T4.3b) y los pagos en una fase propia antes de PROD.
4. `PLATFORM_ADMIN` puede hacer todo sobre todos los negocios.

## Decisión

### Dos ejes de estado, separados
| Eje | Módulo | Estados | Para qué |
|---|---|---|---|
| Moderación | `businesses` (`businesses.status`) | `PENDING_REVIEW`, `ACTIVE`, `SUSPENDED` | Decisión del administrador (calidad, abuso, soporte) |
| Suscripción | **nuevo módulo `subscriptions`** | `TRIALING`, `ACTIVE`, `PAST_DUE`, `EXPIRED`, `CANCELED` | Derecho a usar el servicio (demo, pago) |

Un negocio es **visible y reservable** solo si `businesses.status = ACTIVE` **y** su suscripción
está en `TRIALING`, `ACTIVE` o `PAST_DUE` (gracia mientras se reintenta un cobro). Separarlos evita
que un vencimiento de pago y una suspensión por abuso se pisen.

### Alta
- **Autoservicio (T4.3b):** cuenta verificada → `POST /api/v1/businesses` → negocio `ACTIVE` +
  membresía OWNER + suscripción `TRIALING` con `trial_ends_at = ahora + 7 días`, todo en una
  transacción (`db.ContextWithTx`). Límite: ~~una demo por cuenta~~ **hasta `OWNED_BUSINESS_LIMIT`
  negocios propios por cuenta (2 durante la demo), cada uno con su demo** (enmienda P-11,
  2026-11-27, abajo). Límite de peticiones estricto y auditoría.
- **Administrador (T4.3, opción de soporte):** puede crear un negocio a nombre de un dueño; nace
  igual que el autoservicio, `ACTIVE` con demo `TRIALING` (decisión del usuario 2026-11-24: el
  administrador no tiene que activar nada). El administrador puede suspender/reactivar, extender
  la demo o marcarla `ACTIVE` (cortesía) hasta que existan pagos.
- Para no mostrar barberías vacías, la búsqueda pública (T4.6/Fase 5) exige al menos un servicio
  activo.

### Vencimiento y retención
- Job periódico de River (cada hora): `TRIALING` con `trial_ends_at` vencido → `EXPIRED`
  (auditado). El aviso previo al dueño (2 días antes) llega con los canales de notificación
  (Fase 7) o con la fase de pagos (11B), lo que ocurra primero.
- `EXPIRED` sin pago durante **30 días** → eliminación de los datos del negocio (job; se
  implementa con la fase de pagos, cuando existan todas las tablas del tenant).

### Pagos (fase nueva "11B — Suscripciones y pagos", antes de las pruebas integrales y PROD)
- Proveedor por decidir (Wompi, Mercado Pago, PayU…), cobro recurrente, webhooks firmados e
  idempotentes, reactivación al pagar, `PAST_DUE` con reintentos.
- **Nunca** se manejan datos de tarjeta (checkout/tokenización del proveedor, PCI DSS SAQ-A).
- Facturación electrónica DIAN: validar obligación y proveedor con el contador del usuario.
- Requiere autorización de costos (cuenta del proveedor, comisiones).

### `PLATFORM_ADMIN`
Reemplaza la decisión del 2026-11-19 ("sin rol implícito en negocios"): `PLATFORM_ADMIN` puede
ejecutar **cualquier** caso de uso de cualquier negocio. Cada acción queda auditada con el
administrador como actor. Se implementa en el autorizador (T4.4).

## Consecuencias
- Nuevo bounded context `subscriptions` (tabla `subscriptions`, contract para consultar si un
  negocio está habilitado). Reservas (Fase 6) y búsqueda (T4.6) consultan ese contract.
- El riesgo R8 (crecimiento del alcance) se acepta explícitamente para pagos.
- Riesgos nuevos: abuso de demos (mitigado con email verificado, tope de negocios propios por
  cuenta, límites); dependencia de un proveedor de pagos; obligaciones fiscales.

## Enmienda 2026-11-27 — Más de un negocio por cuenta (P-11)

Decisión del usuario: un dueño crea otro negocio él mismo desde el portal. Durante la demo una
cuenta puede tener **hasta 2 negocios propios** creados por autoservicio; los planes de la fase 11B
ajustarán el número (idea del usuario: un plan siguiente con 2 y otro ilimitado).

- ~~`OWNED_BUSINESS_LIMIT` (por defecto 2, entre 1 y 1000) cuenta las membresías OWNER activas de la
  cuenta; más allá → 409 `OWNED_BUSINESS_LIMIT`~~ (`ALREADY_OWNER` ya no se emite). **Reemplazado el
  2026-11-28 (ADR-0023):** negocios pagados sin límite; 409 `UNPAID_BUSINESS_PENDING` mientras haya
  uno pendiente de pago.
- Cada negocio nuevo trae **su propia demo de 7 días** (la suscripción sigue siendo por negocio);
  el tope limita el encadenamiento de demos hasta que existan los pagos.
- `Idempotency-Key` opcional en `POST /api/v1/businesses` (tabla `business_creation_keys`,
  migración 00027): la misma clave y los mismos datos devuelven el mismo negocio; otros datos →
  422 `IDEMPOTENCY_KEY_REUSED`.
- El alta por el administrador no cambia ni cuenta para el tope.
