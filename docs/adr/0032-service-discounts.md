# ADR-0032: Descuentos en los servicios

- Estado: Aceptado (decisiones del usuario, 2026-11-30) · Fecha: 2026-11-30
- Tarea aparte: «Descuentos». Va antes de la fase 12 y no la inicia.

## Contexto
El usuario pidió que los negocios puedan poner descuentos en sus servicios.

Hasta ahora, al reservar, `scheduling` le pedía el servicio a `catalog` y copiaba su precio en la
cita (`appointments.price_minor`). Las estadísticas, el ticket promedio y las métricas usan esa
copia, y los correos y WhatsApp no muestran el precio.

El usuario decidió (2026-11-30):
1. Solo **porcentaje**, sin valor fijo.
2. Con **días de la semana opcionales**; sin franjas horarias.
3. Cuenta la **fecha de la cita**, no la de la reserva.
4. Sin cupones ni descuentos por cliente.
5. La tarjeta del negocio dice «Con descuento» (`hasDiscount`).
6. No se acumulan: una promoción por servicio y fecha.

## Decisión

### Modelo (migración 00046, módulo `catalog`)

| Tabla | Contenido |
|---|---|
| `service_discounts` | `name` (2–60), `percent` (1–90), `starts_on` y `ends_on` (fechas locales del negocio, a lo sumo 366 días), `weekdays` (máscara de bits, 127 = todos), `ended_at` |
| `service_discount_services` | Los servicios de cada promoción, con copia del periodo (`daterange`) y de `ended` |

- **Sin cruces:** `EXCLUDE USING gist (service_id WITH =, period WITH &&) WHERE (NOT ended)`.
  - La base rechaza dos promociones vigentes que compartan un servicio y algún día, aunque sean de
    días de la semana distintos (regla simple y fácil de explicar).
  - Una promoción terminada libera sus fechas.
- **La cita** guarda tres valores:
  - `list_price_minor`: el precio de lista.
  - `discount_percent`: el porcentaje (0 sin descuento).
  - `price_minor`: lo que paga el cliente.
  - Un `CHECK` exige `list_price_minor >= price_minor` y porcentaje 0 si no hay rebaja. Las citas
    existentes quedaron con su precio y 0%.
- **Redondeo:** el precio rebajado se redondea al peso, hacia abajo.

### Cómo se aplica
- **Contrato de `catalog`:**
  - `BookableService(…, day)` recibe la fecha local de la cita y devuelve `Price`: lista,
    porcentaje, precio final, nombre y fin de la promoción.
  - `scheduling` calcula esa fecha con la zona horaria del negocio. Una cita a las 7:30 pm en Bogotá
    ya es el día siguiente en UTC; cuenta el día de Bogotá.
- **La reserva del cliente y la manual del personal** guardan los tres valores.
- **Precio fijo al reservar.** Reprogramar, reasignar, cambiar o terminar la promoción no toca las
  citas ya reservadas.
- **El catálogo público** muestra el descuento **de hoy** en el negocio: el campo `discount` de cada
  servicio, con `priceMinor` como precio de lista.
- **La disponibilidad** trae `price` para la fecha pedida: así la app muestra el precio exacto
  antes de reservar.
- **`PublicBusiness.hasDiscount`** (búsqueda, detalle y favoritos):
  - El handler de `businesses` lo calcula con el contrato `catalog.Discounts`.
  - Usa el día local de cada negocio y el reloj del servicio (no `time.Now`, ver PR #109).
  - En favoritos, solo si el negocio está disponible.
- **Estadísticas:** `discountsMinor` suma lo descontado (lista menos pagado) en las citas
  COMPLETED, igual que `revenueMinor`.

### Contrato

| Método y ruta | Quién | Qué hace |
|---|---|---|
| `GET /business/{id}/discounts` | OWNER | Las promociones, la de inicio más reciente primero, con `state` (SCHEDULED, ACTIVE, FINISHED, ENDED) |
| `POST /business/{id}/discounts` | OWNER | Crea (201) |
| `PATCH /business/{id}/discounts/{discountId}` | OWNER | Cambia los campos enviados |
| `POST /business/{id}/discounts/{discountId}/end` | OWNER | La termina ya |

- **Errores:**
  - 409 `DISCOUNT_OVERLAP` y 409 `DISCOUNT_ENDED`.
  - Por campo: `REQUIRED`, `INVALID_NAME`, `INVALID_PERCENT`, `INVALID_DATE`, `INVALID_PERIOD`,
    `INVALID_WEEKDAYS`, `INVALID_SERVICES`, `SERVICE_NOT_FOUND`.
- **Auditoría:** crear, cambiar y terminar se auditan (`catalog.discount_*`).
- **Campos nuevos en respuestas:**
  - `listPriceMinor` y `discountPercent` en `Appointment`, `MyAppointment` y `AgendaItem`.
  - `price` en `Availability`.
  - `discount` en el catálogo público.
  - `hasDiscount` en `PublicBusiness`.
  - `discountsMinor` en las estadísticas.
- **`oasdiff`:** 0 errores, 0 advertencias.

### Pruebas
- **Dominio:** redondeo, días de la semana, bordes del periodo, estados, validación.
- **Aplicación (`catalog`):**
  - Permisos y validación.
  - Cruces, incluso con otros días de la semana.
  - Precio por fecha y catálogo de hoy.
  - Cambiar y terminar, auditoría.
- **Aplicación (`scheduling`):**
  - La reserva pide el precio con el día local (cita de noche en Bogotá).
  - Guarda los tres valores y la reprogramación los conserva.
  - Estadísticas con `discountsMinor`.
- **Contrato:** `TestContractDiscounts`.
- **Integración** `TestDiscountsOnPostgres`:
  - La máscara de días en SQL.
  - El `EXCLUDE` con dos promociones simultáneas: solo una entra.
  - Los tres valores de la cita y su `CHECK`.
  - `hasDiscount` solo con un servicio activo.
- **Seguridad:** el aislamiento entre negocios cubre las rutas de descuentos, y los campos públicos
  nuevos están en la lista permitida.
- **E2E en QA:** 8 comprobaciones nuevas.

## Consecuencias
- El frontend construye:
  - En el portal del dueño, la pantalla de promociones.
  - En el catálogo, el precio tachado y el nombre de la promoción.
  - En la reserva, el precio del día elegido (`price` de la disponibilidad).
  - «Con descuento» en las tarjetas.
  - En las citas, lista, porcentaje y precio pagado.
  - En las estadísticas, el total descontado.
- **Quedan para después:**
  - Valor fijo.
  - Franjas horarias.
  - Cupones.
  - Descuentos por cliente o por primera visita.
