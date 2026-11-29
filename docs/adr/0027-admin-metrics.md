# ADR-0027: Métricas del administrador de la plataforma

- Estado: Aceptado (pedido del usuario, 2026-11-28) · Fecha: 2026-11-28
- Tarea M1 (aprobada por el usuario el 2026-11-28; aparte de las fases del roadmap, no inicia la
  fase 12). Usa la historia de suscripciones y pagos de ADR-0023 a ADR-0026.

## Contexto
El usuario pidió que el administrador (`PLATFORM_ADMIN`) vea la cantidad de negocios, los negocios
al día con el pago y los ingresos por día, mes o año con el período a elegir. También aprobó
todas las métricas que se sugirieron: negocios (A1–A10), ingresos (B1–B9) y uso de la plataforma
(C1–C6).

Hay dos problemas de partida:
- La purga de un negocio (ADR-0025) borra sus pagos y su suscripción, así que los ingresos y el
  crecimiento de meses pasados bajarían solos.
- Los datos están repartidos en siete módulos, y estos solo se comunican por su `contract`
  (ADR-0002).

## Decisión

### Sin módulo nuevo: cada módulo mide lo suyo
Cada módulo calcula las métricas de sus propias tablas y expone su endpoint (todos son `GET` y
solo para `PLATFORM_ADMIN`). Lo que necesita de otro módulo lo pide a través de su `contract`:

| Endpoint | Módulo | Contenido |
|---|---|---|
| `/admin/metrics/subscriptions` | subscriptions | Foto actual: suscripciones por estado, al día, cortesía, demos que terminan en 7 días, renovaciones canceladas, en retención y borrados próximos (con nombre, vía `businesses`), por plan y período, y MRR, ARR, ARPA, MRR en riesgo, renovaciones esperadas a 30 días y saldo a favor por moneda |
| `/admin/metrics/revenue` | subscriptions | Serie: ingresos por moneda y tipo, pagos fallidos, tasa de renovaciones fallidas y desglose por plan |
| `/admin/metrics/growth` | subscriptions | Serie: negocios nuevos (con demo o pendientes de pago), primeros pagos, conversión de demo, bajas, demos vencidas, entradas a `PAST_DUE`, reactivaciones y purgas; tasa de bajas sobre los pagantes al inicio del rango |
| `/admin/metrics/businesses` | businesses | Foto actual: por estado de moderación, tipo, país y ciudad (nombres vía el nuevo `geography.CityNames`) |
| `/admin/metrics/activity` | scheduling | Serie: citas por el día en que ocurren y su estado, clientes nuevos, reseñas visibles, 10 negocios con más citas, cuentas (`identity.UserCounter`) y profesionales (`professionals.Counter`) |
| `/admin/metrics/notifications` | notifications | Serie: mensajes de WhatsApp, correo y push por estado |

Así no hay consultas que crucen las tablas de otros módulos, y depguard sigue igual.

### Rangos (`internal/platform/period`)
- **Parámetros:** `from` y `to` son fechas locales inclusivas; `groupBy` acepta `day`, `month` o
  `year`; `tz` es una zona IANA y por defecto es `America/Bogota`.
- **Límites:** 366 días agrupando por día y 5 años agrupando por mes o año, igual que en las
  estadísticas del negocio (P-12).
- **Series:** se agrupan en SQL con `date_trunc(unit, ts AT TIME ZONE tz)` y traen todos los
  períodos del rango, incluidos los vacíos.
- **Errores:** 400 `INVALID_REQUEST` con los campos inválidos (`INVALID_DATE`,
  `INVALID_GROUP_BY`, `INVALID_TIME_ZONE`) y 400 `INVALID_RANGE`.

### Historia que sobrevive a la purga (migración 00037)
- **`billing_ledger`:** una fila por cada pago decidido (aprobado, rechazado o con error) con
  monto, crédito aplicado, moneda, plan, período y fecha.
- **`subscription_status_changes`:** cada cambio de estado. `from_status` NULL marca la creación
  (un negocio nuevo) y `to_status` `PURGED` marca el borrado.

Ninguna de las dos tiene llave foránea a `businesses` ni guarda datos personales: no hay nombres,
referencias, tarjetas ni usuarios. Las escribe el store de suscripciones en la misma transacción
del cambio:
- `InsertPayment` y `UpdatePayment` agregan el pago al registro cuando ya está decidido, una sola
  vez.
- `InsertSubscription`, `UpdateSubscription` (que ahora devuelve el estado anterior) y
  `ExpireDueTrials` registran el cambio de estado.
- La purga registra `PURGED` antes de borrar.

Ningún flujo nuevo puede olvidarse de registrar. La migración carga lo que ya existe: los pagos
decididos y, por suscripción, su creación y su estado actual (los pasos intermedios no se
conocen).

### Reglas de las cifras
- **Dinero:** está en unidades menores y nunca se suma entre monedas.
- **Ingreso:** es lo cobrado por los pagos aprobados, en el día en que se decidieron. El saldo a
  favor aplicado no cuenta como ingreso.
- **MRR:** suma las suscripciones `ACTIVE` con período pagado al precio actual de su plan (un plan
  anual cuenta como su doceava parte). `PAST_DUE` se informa aparte como MRR en riesgo y la
  cortesía no cuenta.
- **Al día:** `ACTIVE` con período pagado.
- **Baja:** `ACTIVE` o `PAST_DUE` que pasa a `EXPIRED` o `CANCELED`.
- **Conversión de demo:** de las demos que empezaron en el período, cuántas pagaron alguna vez.
- **Citas:** se cuentan por el día en que ocurren. `appointments` excluye las canceladas, igual
  que en P-12. La actividad solo cuenta: el dinero de las citas es de cada negocio.
- **Porcentajes:** se redondean a entero y son `null` si no hay base. Los promedios de reseñas
  van con un decimal.

## Consecuencias
- El administrador tiene las cifras sin herramientas externas, y los ingresos históricos no
  cambian con la purga. El registro también sirve de base para la conciliación y la facturación
  DIAN (P47).
- La actividad y los mensajes cuentan lo que existe: al purgar un negocio, desaparecen sus citas y
  mensajes. Si hiciera falta conservarlos, se agregaría otra tabla de historia.
- Las consultas corren en vivo sobre PostgreSQL, sin tablas de resumen. Con el volumen del MVP
  sobra. Si llegaran a pesar, se agregarían vistas materializadas o un job de agregados.
- La historia de QA anterior a 00037 es aproximada (solo la creación y el estado actual).
