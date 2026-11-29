# ADR-0028: Indicadores de adquisición, configuración y primera reserva

- Estado: Aceptado (decisiones del usuario, 2026-11-29) · Fecha: 2026-11-29
- Tarea M3: completa los indicadores del administrador de ADR-0027. Va aparte de las fases del
  roadmap y no inicia la fase 12.

## Contexto
El usuario revisó una lista de indicadores contra lo que ya tenían las métricas de ADR-0027:
negocios registrados, negocios que completan su configuración, negocios que reciben su primera
reserva real, reservas por semana, conversión de demo a suscripción, CAC, MRR y churn.

| Indicador | Estado antes de M3 |
|---|---|
| Registrados, conversión, MRR (valor actual) y churn | Ya estaban (`/growth`, `/subscriptions`) |
| Configuración completa | Faltaba: no había una definición |
| Primera reserva real | Faltaba: solo se contaban las citas |
| Reservas por semana | Faltaba: no se agrupaba por semana |
| CAC | Faltaba: la plataforma no conocía el gasto ni el canal de cada negocio |
| MRR histórico | Faltaba: solo había el valor actual |

El usuario decidió (2026-11-29):
1. La definición de «configuración completa» propuesta.
2. Las citas cuentan como reales vengan del cliente o del negocio.
3. El CAC se calcula por canal.
4. Se incluye el MRR histórico.
5. La tarea queda aprobada.

## Decisión

### Semana como agrupación (`internal/platform/period`)
`groupBy=week` agrupa de lunes a domingo, igual que `date_trunc('week')` de PostgreSQL. El período
se rotula con la fecha de su lunes (`2026-11-02`), aunque ese lunes caiga antes de `from`. Admite
hasta 5 años, como `month` y `year`, y sirve en todas las métricas del administrador.

### Configuración completa (módulo businesses)
Un negocio completa su configuración cuando cumple dos condiciones:
- Tiene coordenadas.
- Tiene al menos un servicio `ACTIVE` que presta un profesional reservable con horario.

La condición del servicio la responde un contrato nuevo del catálogo: `catalog.Readiness`, cuyo
`ReadyAmong` usa `BookableAmong` y `professionals.Scheduled`.

**Cómo se registra:**
- Un job horario del worker (`businesses.stamp_setups`) guarda en `businesses.setup_completed_at`
  el momento en que el negocio se encontró completo.
- La fecha no se borra si el negocio cambia después: mide el embudo, no el estado de hoy.
- La migración 00039 llena los negocios que ya estaban completos con una fecha aproximada: la
  mayor entre la creación del negocio, la del servicio y la del profesional. El horario y las
  coordenadas no guardan fecha.

**Qué muestra `/admin/metrics/setup`:**
- Las configuraciones completadas en cada período, con el promedio de días desde el registro.
- Para la cohorte de negocios registrados en cada período, cuántos ya completaron.
- Los totales actuales.

### Primera reserva real (módulo scheduling)
La primera reserva real de un negocio es la primera cita no cancelada, sin importar si la creó el
cliente o el negocio. Se cuenta en la fecha en que se reservó (`created_at`), no en la de la cita.
Los días desde el registro se calculan con el nuevo `BusinessSummary.CreatedAt`.

`/admin/metrics/activity` suma tres datos:
- `booked`: citas reservadas en el período, sin las canceladas.
- `firstBookings` y `averageDaysToFirstBooking`.
- `businessesWithBookings`.

Si se cancela la que era la primera, la siguiente pasa a ser la primera. Eso puede mover la cifra
de un período pasado, y se acepta.

### Canal de adquisición y gasto (módulo subscriptions)
**El canal de cada negocio:**
- Al crear un negocio, el dueño puede responder «¿cómo nos conociste?» con el campo opcional
  `acquisitionChannel`.
- Los canales son `INSTAGRAM`, `FACEBOOK`, `TIKTOK`, `GOOGLE`, `WHATSAPP`, `REFERRAL`, `EVENT` y
  `OTHER`.
- El contrato `subscriptions.Acquisitions` lo registra en `business_acquisitions`, dentro de la
  misma transacción del alta.
- Sin respuesta, el canal queda como `UNKNOWN`.

**El gasto:**
- Lo lleva el administrador en `acquisition_spend`, una fila por mes, canal y moneda.
- `PUT /admin/acquisition-spend` crea la fila o la reemplaza. También hay `GET` (hasta 60 meses) y
  `DELETE`. Todo queda auditado.

**El CAC (`/admin/metrics/acquisition`):**
- CAC del período = gasto / negocios que pagaron por primera vez, por moneda.
- Por canal = gasto del canal / primeros pagos de los negocios de ese canal.
- Es `null` cuando no hay primeros pagos.
- Solo agrupa por mes o año, porque el gasto es mensual. Los meses que toca el rango cuentan
  completos.
- También muestra los negocios registrados por canal.

Las dos tablas no tienen llave foránea ni datos personales y sobreviven a la purga, como la
historia de 00037.

### MRR histórico
Cada moneda de `/admin/metrics/revenue` trae `mrrSeries`: el MRR al final de cada período, o al
momento actual si el período no ha terminado. Se reconstruye con `billing_ledger` y
`subscription_status_changes`:
- Cuenta las suscripciones `ACTIVE` en ese instante que tienen un pago aprobado.
- Usa el precio de su último pago.
- Los pagos anuales se suman y se dividen por 12, como en la foto actual.

La foto usa el precio actual del plan, así que tras un cambio de precio el último punto puede ser
distinto de ella. La serie se calcula en Go: carga la historia hasta el fin del rango.

## Consecuencias
- El embudo completo queda en el backend: registro, configuración, primera reserva, primer pago y
  CAC.
- El frontend debe:
  - Agregar el selector «¿cómo nos conociste?» al crear un negocio.
  - Agregar la pantalla del gasto en el portal del administrador.
- Los negocios anteriores a 00039 cuentan como `UNKNOWN` en el CAC por canal.
- La configuración y la primera reserva se pierden con la purga del negocio, igual que la
  actividad. Si hiciera falta conservarlas, se agregaría historia como en 00037.
- El sello de la configuración puede llegar hasta una hora tarde, por el job.
- La serie del MRR lee toda la historia de pagos y estados hasta el fin del rango. Con el volumen
  del MVP sobra. Si llegara a pesar, se guardaría una foto mensual.
