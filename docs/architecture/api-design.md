# Diseño de API

Estado: **Propuesta — Fase 0.** ADR-0011.

## 1. Convenciones

- REST sobre HTTPS, JSON, prefijo `/api/v1`.
- Contrato **OpenAPI 3.1** en `api/openapi.yaml` como fuente de verdad (spec-first). Los
  frontends generan sus clientes TypeScript desde él.
- Router: `net/http` de la stdlib (patrones con método y comodines). Sin framework.
- Pruebas de contrato: las respuestas de los tests de integración se validan contra el spec.
- Errores RFC 9457 (`application/problem+json`) con `type`, `title`, `status`, `detail`,
  `code` (estable, para el frontend: `SLOT_UNAVAILABLE`, `INVALID_TRANSITION`, …) y `errors[]`
  por campo en validaciones. `errors[]` reúne todos los campos inválidos del cuerpo, no solo el
  primero (P-23, lote 4), y no repite un campo.
- Fechas ISO 8601 con offset; instantes devueltos en UTC (`Z`) más campo local cuando aplica.
- Dinero: `{ "amountMinor": 2500000, "currency": "COP" }`.
- Paginación por cursor: `?limit=&cursor=` → `{ items, nextCursor }`.
- `Idempotency-Key` obligatorio en `POST /appointments` y recomendado en otros POST críticos.
- `If-Match`/`version` opcional en transiciones de cita para detectar ediciones concurrentes.
- Health: `GET /healthz` (vivo), `GET /readyz` (BD accesible, migraciones al día) — sin auth, sin
  datos internos.
- Apps móviles (G-17, ADR-0033): envían `X-App-Name` (`customer`, `specialist`),
  `X-App-Platform` (`android`, `ios`) y `X-App-Version` (`MAJOR.MINOR.PATCH`) en cada petición.
  Por debajo de la versión mínima registrada, cualquier operación responde **426
  `UPGRADE_REQUIRED`** con `minVersion`, `latestVersion` y `storeUrl`. Si las cabeceras están pero
  son inválidas, responde 400 `INVALID_REQUEST` y nombra la cabecera en `errors[]`. Sin cabeceras
  (la web) nunca se bloquea.

## 2. Endpoints principales (MVP)

### Identidad
| Método | Ruta | Actor |
|---|---|---|
| POST | `/auth/register` | Público |
| POST | `/auth/login` | Público |
| POST | `/auth/logout` | Autenticado |
| POST | `/auth/logout-all` | Autenticado |
| POST | `/auth/password/forgot` · `/auth/password/reset` | Público |
| GET/PATCH | `/me` | Autenticado |
| GET | `/me/sessions` · DELETE `/me/sessions/{id}` | Autenticado |
| POST/DELETE | `/me/devices` · `/me/devices/{id}` | Autenticado |

### Geografía (lectura pública, escritura admin)
`GET /countries`, `GET /countries/{code}/divisions`, `GET /divisions/{id}/cities`;
`POST /admin/countries|divisions|cities`, `PATCH /admin/countries/{code}`,
`PATCH /admin/divisions/{id}`, `PATCH /admin/cities/{id}` (implementado en T4.1; detalle en
`api/openapi.yaml`). Lecturas del administrador con activos e inactivos, para reactivarlos (P-2,
lote 3): `GET /admin/countries`, `GET /admin/countries/{code}/divisions` y
`GET /admin/divisions/{id}/cities`. Usan los mismos esquemas que las públicas y no tienen
paginación. El padre puede estar inactivo; si no existe, la respuesta es 404. Cada `City` trae
`center` (`{latitude, longitude}` o `null`), el centro aproximado de la ciudad para el mapa y las
sugerencias de dirección (P-18, lote 4). Las ciudades sembradas lo traen cargado. El administrador
lo fija en `POST /admin/cities` y lo cambia o lo quita con `null` en `PATCH /admin/cities/{id}`.
Un centro fuera de rango o incompleto da `INVALID_COORDINATES`.

### Versiones de las apps (G-17, ADR-0033)
- `GET /app-versions?app=&platform=&version=` (público): la app lo consulta al abrir. Responde
  `minVersion`, `latestVersion` y `storeUrl` (`null` sin política registrada) y, con `version`,
  `status` (`UP_TO_DATE`, `UPDATE_AVAILABLE`, `UPDATE_REQUIRED`). Nunca responde 426.
- `GET /admin/app-versions` y `PUT /admin/app-versions/{app}/{platform}` (`PLATFORM_ADMIN`,
  auditado):
  - El cuerpo lleva `latestVersion` y `storeUrl` (https a `play.google.com` o `apps.apple.com`).
  - `required` vale `true` por defecto: la mínima pasa a ser esa versión y las apps anteriores
    quedan bloqueadas en menos de 30 s.
  - Bajar una versión exige `allowDowngrade: true` (si no, 409 `VERSION_DOWNGRADE`).
  - **Se registra cuando la tienda ya publicó la versión.**

### Alta de negocios por el administrador (opción de soporte, T4.3)
`POST /admin/businesses` (con `ownerEmail`; nace `ACTIVE` con demo, igual que el autoservicio), `GET /admin/businesses`
(`status`, `cityId`, `cursor`, `limit`), `GET /admin/businesses/{id}`,
`POST /admin/businesses/{id}/activate`, `POST /admin/businesses/{id}/suspend`.

### Alta autoservicio y suscripciones (ADR-0018, T4.3b)
`POST /businesses` (cuenta verificada → OWNER de un negocio `ACTIVE` con demo de 7 días; una demo
por cuenta, los siguientes quedan `PENDING_PAYMENT`; negocios pagados sin límite, pero mientras uno
esté pendiente de pago otro → 409 `UNPAID_BUSINESS_PENDING` (ADR-0023, 2026-11-28; reemplaza a
`OWNED_BUSINESS_LIMIT`); `Idempotency-Key` opcional; límite estricto por cliente).
### Planes (fase 11B, ADR-0023)
`GET /plans` (público): planes ofrecidos en orden, `{items: [{key, name, maxProfessionals,
monthlyPrice, annualPrice, currency}]}` (precios en unidades menores; `maxProfessionals` nulo =
ilimitados). Se cobra **por negocio**; el plan limita sus profesionales **activos** (Solo 1, Pro 5,
Premium ilimitados; sin plan, en demo o pendiente de pago, 5): crear o reactivar uno de más → 409
`PLAN_LIMIT_REACHED`. **Una demo por cuenta:** el segundo negocio nace `PENDING_PAYMENT` (no
visible). `GET /business/{id}` trae `subscription.plan` (`{key, name}` o nulo) y
`subscription.maxProfessionals`. Administrador: `GET /admin/plans`, `PATCH /admin/plans/{key}`
(`name`, `maxProfessionals` o `null`, `monthlyPrice`, `annualPrice`, `sortOrder`, `active`; 409
`ALREADY_EXISTS`) y `PUT /admin/businesses/{id}/subscription/plan` (`{plan}`; 409 `PLAN_TOO_SMALL`
si los profesionales activos no caben, 409 `PLAN_INACTIVE`). El pago llega en 11B.2.

### Pagos de planes (fase 11B.2, ADR-0024)
`POST /business/{id}/subscription/checkout` (OWNER) `{plan, period: MONTHLY|ANNUAL}` → 201
`{payment, checkoutUrl}`: el dueño paga en la página de la pasarela y vuelve a
`PAYMENT_RETURN_URL?businessId=…&paymentId=…`. Durante la demo el período empieza al vencer la
demo; con un período pagado, otro plan o período se aplica ya con prorrateo (`kind: CHANGE`,
`creditApplied`); si el saldo lo cubre, `checkoutUrl` es nulo y el pago ya está `APPROVED`. Errores:
409 `ALREADY_SUBSCRIBED`, `PLAN_TOO_SMALL`, `PLAN_INACTIVE`; 502 `PAYMENT_GATEWAY_ERROR`; 503
`PAYMENTS_UNAVAILABLE`. `GET /business/{id}/payments` y `GET /business/{id}/payments/{paymentId}`
(OWNER). Webhook público y firmado: `POST /payments/webhooks/{gateway}` (401 `INVALID_SIGNATURE`).
Pasarela simulada (solo DEV y QA): `GET|POST /payments/fake-checkout/{reference}`
(`{outcome: APPROVED|DECLINED|ERROR}`; 409 `PAYMENT_NOT_PENDING`). `GET /business/{id}` suma
`subscription.billingPeriod`, `periodEnd`, `credit`, `currency` y `paymentMethod`.

### Cancelar la renovación (P-15, ADR-0026)
`POST /business/{id}/subscription/cancel`, `POST /business/{id}/subscription/resume` y
`DELETE /business/{id}/subscription/payment-method` (OWNER, 204). `subscription.cancelAtPeriodEnd`
indica que el plan termina en `periodEnd` sin renovarse; luego pasa a `EXPIRED` (retención de 30
días). 409 `NOT_RENEWING`, `NOT_RESUMABLE`, `PAYMENT_METHOD_REQUIRED`.

### Renovación y retención (fase 11B.3, ADR-0025)
Sin endpoints nuevos: el worker cobra cada período con la tarjeta (`payments` de tipo `RENEWAL`).
Un cobro fallido deja `subscription.status = PAST_DUE` (sigue visible) y se reintenta 3 veces, una
por día; luego `EXPIRED`. A los 30 días de vencida (o de creada sin pago) el negocio se **borra**
(aviso por correo 7 días antes); `GET /business/{id}` responde 404 desde entonces. La pasarela
simulada suma el resultado `APPROVED_CARD_FAILS` para probarlo.

### Tipos de negocio (2026-11-28, ADR-0022)
`GET /business-types` (público): los tipos activos en orden, `{items: [{key, name}]}`. Crear un
negocio (`POST /businesses` y `POST /admin/businesses`) **exige** `types`: de 1 a 3 claves de tipos
activos, sin repetir, el principal primero (`REQUIRED`, `TOO_MANY_TYPES`, `DUPLICATE_TYPE`,
`UNKNOWN_TYPE`); `PATCH /business/{id}` los reemplaza (OWNER). `Business` y `PublicBusiness` traen
`types: [{key, name}]` (solo los activos; vacío en un negocio anterior a esta función hasta que el
dueño los elija). Búsqueda: `GET /businesses?cityId=…&type=<clave>` (desconocida o inactiva → sin
resultados; mal formada → 400 `INVALID_TYPE`). Administrador: `GET|POST /admin/business-types` y
`PATCH /admin/business-types/{key}` (`name`, `sortOrder` 0–1000, `active`; 409 `ALREADY_EXISTS`
por clave o nombre repetido).

### Reseñas (2026-11-28, ADR-0021)
Cliente: `GET|PUT|DELETE /me/appointments/{id}/review` (solo una cita COMPLETED propia, hasta 30
días después; el primer PUT crea, 201, los siguientes cambian, 200; 409 `NOT_REVIEWABLE` y
`REVIEW_WINDOW_CLOSED`). Cuerpo: `businessRating` y `professionalRating` (1 a 5,
`INVALID_RATING`) y `comment` opcional (1000, `TOO_LONG`). `MyAppointment` trae `review` (o null) y
`reviewableUntil` (o null si no está COMPLETED). Público: `GET /businesses/{slug}/reviews`
(`professionalId`, `cursor`, `limit` 1–50; trae `rating` del negocio o del profesional filtrado).
Personal: `GET /business/{id}/reviews` (con las ocultas, marcadas; un PROFESSIONAL solo las suyas) y
`PUT|DELETE /business/{id}/reviews/{reviewId}/reply` (OWNER). Administrador:
`POST /admin/reviews/{reviewId}/hide` (`reason` obligatorio) y `/unhide`, más
`GET /admin/businesses/{id}/reviews` (P-16, lote 3). Esta lista sirve para cualquier negocio que
exista, también uno suspendido; un negocio inexistente da 404. Acepta `hidden=true|false`
(`INVALID_VALUE` con otro valor) y los mismos `professionalId`, `cursor` y `limit` que las demás.
Solo en las rutas del administrador, una reseña oculta trae además `hiddenAt` y `hiddenBy` (el id
del administrador). `PublicBusiness` (detalle
y búsqueda) y cada profesional del catálogo traen `rating: {average, count}` (`average` con un
decimal, null sin reseñas).

### Imágenes (2026-11-27, ADR-0020)
`PUT|DELETE /business/{id}/logo` y `/cover` (OWNER) y
`GET|POST /business/{id}/professionals/{pid}/portfolio`, `PATCH|DELETE …/portfolio/{imageId}`
(el profesional el suyo, el OWNER cualquiera; 10 como máximo, luego 409 `PORTFOLIO_FULL`). Subidas
en `multipart/form-data` (campo `image`, 5 MiB; `caption` opcional en el portafolio). Errores de
imagen: 400 con `errors[].field = image` (`REQUIRED`, `UNSUPPORTED_IMAGE`, `INVALID_IMAGE`,
`IMAGE_TOO_BIG`), 413 y 415. `Business` y `PublicBusiness` traen `logoUrl` y `coverUrl` (null sin
imagen) y el catálogo público trae `portfolio` en cada profesional. Las imágenes se sirven en
`GET /media/{key}` (público, inmutable).

### Estadísticas (P-12, 2026-11-27)
`GET /business/{id}/stats?from=&to=&groupBy=&professionalId=` (OWNER todo el negocio o un
profesional, con `byProfessional`; PROFESSIONAL solo lo suyo, otro → 403) y
`GET /me/stats?from=&to=&groupBy=` (negocios donde la cuenta es OWNER, con `byBusiness`).
Rango inclusivo en el calendario de cada negocio: hasta 366 días por día y 5 años por mes o año;
si no, 400 `INVALID_RANGE`. Las reglas de cada cifra están en `StatsFigures` (OpenAPI) y en
`scheduling/domain/stats.go`; los minutos disponibles usan el horario semanal actual.

`GET /admin/businesses/{id}/subscription`, `POST /admin/businesses/{id}/subscription/extend-trial`
(`days` 1–90), `POST /admin/businesses/{id}/subscription/activate` (cortesía hasta la Fase 11B).

### Gestión del negocio (T4.4)
`GET /business/{businessId}` (OWNER, PROFESSIONAL, PLATFORM_ADMIN): negocio + resumen de su
suscripción. `PATCH /business/{businessId}` (OWNER, PLATFORM_ADMIN; PROFESSIONAL 403): datos,
ubicación, política de reservas y recordatorios. Otro negocio → 404 idéntico a inexistente.

### Miembros (T4.5)
`GET /business/{businessId}/members` (OWNER), `POST …/members` (OWNER: email + rol OWNER o
PROFESSIONAL),
`PATCH …/members/{userId}` (rol) y `DELETE …/members/{userId}` (OWNER); 409 `LAST_OWNER`,
`ALREADY_MEMBER`; 400 `ACCOUNT_NOT_ELIGIBLE`.

### Profesionales (T5.2)
`GET /business/{businessId}/professionals` y `GET …/{professionalId}` (OWNER, PROFESSIONAL),
`POST …/professionals` (OWNER: email + nombre visible; agrega la membresía si hace falta) y
`PATCH …/{professionalId}` (OWNER). 409 `ALREADY_PROFESSIONAL`.

### Horario semanal (T5.3)
`GET …/professionals/{professionalId}/schedule` (OWNER, PROFESSIONAL) devuelve siempre los 7 días
(lunes primero) con `workingHours` y `breaks` (`HH:MM`, hora local del negocio).
`PUT …/schedule` reemplaza la semana completa (días omitidos = descanso): OWNER para cualquiera,
PROFESSIONAL solo el suyo (403). Errores por campo con ruta (`days[0].breaks[1]`) y códigos
`INVALID_WEEKDAY`, `DUPLICATE_WEEKDAY`, `INVALID_TIME`, `INVALID_RANGE`, `TOO_MANY_RANGES`,
`OVERLAPPING_RANGES`, `BREAK_OUTSIDE_WORKING_HOURS`.

### Ausencias (T5.4)
`GET …/professionals/{professionalId}/absences?from=&to=` (OWNER, PROFESSIONAL; por defecto desde
ahora y 2 años; máx. 200), `POST …/absences`, `PATCH …/absences/{absenceId}` y `DELETE …` (OWNER
para cualquiera, PROFESSIONAL solo las suyas, 403). `start`/`end` en RFC 3339 con zona; se
devuelven en UTC. 409 `ABSENCE_OVERLAP`; campos `INVALID_PERIOD`, `PERIOD_TOO_LONG`,
`INVALID_REASON`, `INVALID_WINDOW`.

### Catálogo (T5.5)
`GET/POST /business/{businessId}/service-categories`, `PATCH/DELETE …/{categoryId}`;
`GET/POST /business/{businessId}/services`, `GET/PATCH …/services/{serviceId}`. Lectura: OWNER y
PROFESSIONAL; escritura: OWNER (403). Dinero como `priceMinor` (unidades menores, múltiplo de 100:
sin centavos) + `currency` del negocio. `categoryId: null` en PATCH quita la categoría. 409
`CATEGORY_NAME_TAKEN` / `SERVICE_NAME_TAKEN`; campos `INVALID_DURATION`, `INVALID_PRICE`,
`CATEGORY_NOT_FOUND`, `INVALID_ID`.

### Servicios por profesional (T5.6)
`GET …/professionals/{professionalId}/services` (OWNER, PROFESSIONAL) y `PUT` con
`{"serviceIds": [...]}` (OWNER) que reemplaza la lista completa; `SERVICE_NOT_FOUND` en
`serviceIds[i]` si el servicio no es del negocio; profesional inexistente o ajeno → 404.

### Coherencia de la agenda (T6.7)
Ausencias (`POST|PATCH …/professionals/{id}/absences…`) y horario (`PUT …/schedule`) que
romperían citas activas → 409 `AGENDA_CONFLICTS` con `conflicts: [{id, startAt, endAt,
customerName, status}]`. `GET /api/v1/business/{businessId}/appointments/to-reassign` (OWNER):
citas activas de profesionales que ya no son reservables; cada ítem de la agenda trae
`needsReassignment`.

### Cambios de una cita (T6.6)
Cliente: `POST /api/v1/me/appointments/{id}/confirm | cancel | reschedule` (cancel: `reason`
opcional; reschedule: `startAt`). Personal: `POST /api/v1/business/{businessId}/appointments/{id}/
confirm | cancel | reschedule | start | complete | no-show` (cancel: `reason` obligatorio;
reschedule: `startAt` y, solo OWNER, `professionalId`) y `GET …/{id}/history`. Respuestas: la cita
con `version` y datos de cancelación. 409: `INVALID_TRANSITION`, `TOO_EARLY`,
`APPOINTMENT_STARTED`, `CUTOFF_PASSED`, `APPOINTMENT_CHANGED`, `SLOT_UNAVAILABLE`.

### Agenda y mis citas (T6.5)
`GET /api/v1/business/{businessId}/agenda?view=day|week|month|year&date=&professionalId=&cursor=&limit=`
(fecha por defecto: hoy en el negocio): `from`/`to` (días locales, inclusivos), `timeZone`,
`items` (hora UTC y local, barbero, servicio, precio, estado, cliente con nombre y celular) y
`nextCursor`. `GET /api/v1/me/appointments?scope=upcoming|past` (todas las del cliente, con
negocio y barbero) y `GET /api/v1/me/appointments/{appointmentId}`.

### Clientes del negocio y citas manuales (T6.4)
`GET|POST /api/v1/business/{businessId}/customers` (`?q=` por nombre o celular) y
`PATCH …/customers/{customerId}`: nombre y celular (E.164, único por negocio → 409
`CUSTOMER_PHONE_TAKEN`); `hasAccount` indica si reservó desde la app.
`POST /api/v1/business/{businessId}/appointments` con `Idempotency-Key`: `professionalId`,
`serviceId`, `startAt`, `confirmed` (por defecto `true`) y el cliente: `customer`
(`fullName`, `phone`, `email` opcional; la forma rápida, se reutiliza por celular o se crea) o
`customerId` (uno ya existente). Los clientes tienen `email` opcional. El registro
(`POST /auth/register`) exige `phone` desde T6.4.

### Reserva del cliente (T6.3)
`PUT /api/v1/me/phone` (`{"phone":"300 123 4567"}` → `+573001234567`) y
`POST /api/v1/appointments` con cabecera `Idempotency-Key` y cuerpo `businessId`, `serviceId`,
`professionalId`, `startAt` (un `startAt` de la disponibilidad). 201 con la cita
(`PENDING_CONFIRMATION`, snapshot del servicio); repetir con la misma clave devuelve la misma
cita. 404 único; 400 `DATE_OUTSIDE_BOOKING_WINDOW`; 409 `SLOT_UNAVAILABLE`; 422 `PHONE_REQUIRED`
/ `IDEMPOTENCY_KEY_REUSED`; 503 `AGENDA_BUSY` (reintentar tras `Retry-After`).

### Cuenta, membresías y vistas del personal (propuestas del frontend, lote 2)
- `PATCH /api/v1/me` (P-3): solo `fullName` (obligatorio, espacios colapsados; 400
  `INVALID_FULL_NAME`). Cualquier otro campo es 400. Auditado como `account.updated`, sin el
  nombre. La ficha del cliente en cada negocio conserva su propio nombre.
- `GET /api/v1/me/memberships` (P-1): cada membresía trae `business` con `name`, `slug`,
  `status`, `timeZone` y `entitled` (la suscripción le permite operar ahora). Un negocio suspendido
  o pausado sigue en la lista.
- `GET /api/v1/me/appointments[/{id}]` (P-8): incluye `serviceId`, para pedir la disponibilidad al
  reprogramar.
- `GET /api/v1/business/{businessId}/appointments/{appointmentId}` (P-4): esquema
  `StaffAppointment` (el de la agenda más `timeZone`, `version`, `customerReschedules` y los datos
  de cancelación). El OWNER ve cualquiera; el PROFESSIONAL solo las de su agenda (403 como en las
  transiciones); otro negocio, 404 igual a inexistente.
- `GET /api/v1/business/{businessId}/customers/{customerId}` (P-4): la ficha `Customer`, para
  OWNER y PROFESSIONAL; otro negocio, 404.

### Disponibilidad pública (T6.2)
`GET /api/v1/businesses/{slug}/availability?serviceId=&professionalId=&date=YYYY-MM-DD` (sin
autenticación, límite general): `date`, `timeZone`, `serviceId`, `professionalId`,
`durationMinutes` y `slots[]` con `startAt`/`endAt` (UTC) y `startLocal` (con el offset del
negocio). Informativa: la reserva revalida. 404 idéntico para negocio no público, servicio no
reservable con ese barbero o barbero no reservable; 400 `DATE_OUTSIDE_BOOKING_WINDOW`.
Colección de Postman para validarla en QA: `docs/testing/postman/`.

### Catálogo público (T5.7)
`GET /api/v1/businesses/{slug}/catalog` (sin autenticación, límite general): `categories`
(id, nombre), `services` (id, categoryId, nombre, descripción, duración, `priceMinor`,
`currency`, `professionalIds`) y `professionals` (id, `displayName`, `bio`, `serviceIds`).
Solo servicios activos prestados por profesionales reservables; sin cuentas, emails, estados
ni fechas. 404 con las mismas reglas que la ficha pública (indistinguible).

### Búsqueda pública (T4.6)
`GET /businesses?cityId=&q=&cursor=&limit=` y `GET /businesses/{slug}` (sin autenticación):
solo negocios `ACTIVE` con demo vigente o pagada; vista reducida sin datos internos.

### Descubrimiento (cliente)
| Método | Ruta |
|---|---|
| GET | `/businesses?cityId=&q=&cursor=` · `?lat=&lng=&radiusKm=` (cerca de un punto, ADR-0030) |
| GET | `/businesses/{slug}` |
| GET | `/businesses/{id}/services` |
| GET | `/businesses/{id}/professionals?serviceId=` |
| GET | `/businesses/{id}/availability?serviceId=&professionalId=&date=YYYY-MM-DD` |

### Direcciones de la cuenta (ADR-0030)
| Método | Ruta |
|---|---|
| GET · POST | `/me/addresses` |
| PATCH · DELETE | `/me/addresses/{id}` |
| POST | `/me/addresses/{id}/default` |

- Hasta 10 por cuenta (409 `ADDRESS_LIMIT`): una `HOME`, una `WORK` (409 `ADDRESS_KIND_TAKEN`) y
  varias `OTHER`, con nombre propio.
- La primera dirección es la principal. Si se borra la principal, pasa a serlo la más antigua.
- La dirección de otra cuenta responde 404.
- La búsqueda cercana recibe las coordenadas, nunca el id de la dirección, y devuelve
  `distanceMeters`, ordenando por distancia.

### Negocios favoritos (ADR-0031)
| Método | Ruta |
|---|---|
| GET | `/me/favorites` |
| PUT · DELETE | `/me/favorites/{businessId}` |

- Hasta 100 por cuenta (409 `FAVORITE_LIMIT`), del más reciente al más antiguo, sin páginas.
- Marcar y quitar son idempotentes (204). Solo se marca un negocio visible; otro responde 404.
- Cada favorito trae el `PublicBusiness`, `favoritedAt` y `available` (se puede reservar ahora).
- El OWNER ve `favoritesCount` en `GET /business/{id}`; nunca quiénes.

### Descuentos en los servicios (ADR-0032)
| Método | Ruta |
|---|---|
| GET · POST | `/business/{id}/discounts` (OWNER) |
| PATCH | `/business/{id}/discounts/{discountId}` |
| POST | `/business/{id}/discounts/{discountId}/end` |

- Porcentaje 1–90 sobre uno o varios servicios, del día `startsOn` al `endsOn` (fechas locales,
  hasta 366 días) y opcionalmente solo ciertos `weekdays`.
- Cuenta la fecha de la cita; el precio queda fijo al reservar.
- Un servicio tiene una sola promoción por fecha: 409 `DISCOUNT_OVERLAP`. Una terminada no
  cambia: 409 `DISCOUNT_ENDED`.
- Las citas traen `priceMinor` (lo pagado), `listPriceMinor` y `discountPercent`; la
  disponibilidad, `price` del día; el catálogo público, `discount` de hoy; `PublicBusiness`,
  `hasDiscount`; las estadísticas, `discountsMinor`.

### Citas del cliente
| Método | Ruta |
|---|---|
| POST | `/appointments` (Idempotency-Key) |
| GET | `/me/appointments?status=&cursor=` |
| GET | `/me/appointments/{id}` |
| POST | `/me/appointments/{id}/confirm` · `/cancel` · `/reschedule` |

### Gestión del negocio (OWNER / MANAGER; PROFESSIONAL limitado a su agenda)
Todas bajo `/business/{businessId}/…` — el `businessId` de la ruta se verifica contra las
membresías del principal en cada request.

| Recurso | Operaciones |
|---|---|
| `/` | GET, PATCH (datos, ubicación, políticas, notificaciones) |
| `/members` | GET, POST, PATCH, DELETE (OWNER) |
| `/professionals` | CRUD; `/professionals/{id}/schedule` PUT; `/breaks`; `/absences` |
| `/categories`, `/services` | CRUD; `/services/{id}/professionals` PUT |
| `/clients` | GET, POST, PATCH |
| `/agenda?professionalId=&from=&to=` | GET (día/semana/mes) |
| `/appointments` | POST (manual), GET |
| `/appointments/{id}/confirm·cancel·reschedule·start·complete·no-show` | POST |
| `/blocks` | GET, POST, DELETE |
| `/share-links` | POST, DELETE |

### Profesional
`GET /me/professional-profiles` (negocios donde trabaja) y luego las rutas
`/business/{businessId}/…` filtradas por su agenda.

### Enlaces compartidos
`GET /shared/{token}` — solo lectura, datos mínimos.

### Desactivar y reactivar la cuenta (ADR-0029, T2)
- `POST /me/deactivate` con `{"password"}` responde 204.
  - Antes de cerrar la cuenta: cancela sus citas como cliente, deja inactivos sus perfiles de
    profesional y pausa los negocios donde es el único OWNER.
  - Después: revoca las sesiones y envía los correos.
- Al iniciar sesión, la cuenta desactivada recibe 403 `ACCOUNT_DEACTIVATED`.
- `POST /auth/reactivate`, igual que el inicio de sesión, la reactiva y abre la sesión.

### Eliminar la cuenta (ADR-0029, T3)
`POST /me/delete` con `{"password"}` responde 204.
- Tiene los mismos efectos que desactivar, y llega un correo con la fecha.
- Durante 30 días, al iniciar sesión responde 403 `ACCOUNT_DELETION_PENDING`; `POST /auth/reactivate`
  la recupera.
- Después, la cuenta se anonimiza en todos los módulos y se borran los negocios donde era el único
  dueño.

### Pausa del negocio (ADR-0029, T1)
`POST /business/{id}/inactivate` y `POST /business/{id}/reactivate`, con `{"password"}`; solo el
OWNER.
- **Al inactivar:** el negocio queda `INACTIVE`, sale del directorio, se cancelan sus citas futuras
  (con aviso a cada cliente; la respuesta trae `canceledAppointments`), no se renueva el plan y no
  hay reembolso.
- **Mientras está pausado:** el personal recibe 409 `BUSINESS_INACTIVE` al agendar o mover citas.
- **Al reactivar:** solo con plan o demo vigente (409 `PAYMENT_REQUIRED`).

### Administración de plataforma
`/admin/users`, `/admin/businesses` (activar / suspender), `/admin/audit-log`, `/admin/settings`.

### Foto de perfil del profesional (M2)
`PUT /business/{id}/professionals/{professionalId}/photo` (`multipart/form-data`, campo `image`;
800 px) y `DELETE` del mismo recurso: el propio profesional o el OWNER (otro profesional → 403).
Devuelven el profesional; `photoUrl` (null sin foto) también va en la lista de profesionales y en
el catálogo público.

En las citas (P-17) va la misma URL del catálogo:
- `MyAppointment.professional.photoUrl` en `GET /me/appointments` y su detalle.
- `AgendaItem.professionalPhotoUrl` en la agenda, las citas por reasignar y las citas de un
  cliente.

Vale `null` si no hay foto o si el profesional ya no es reservable (inactivo o ya no es miembro
activo), igual que en el catálogo. La URL cambia al reemplazar la foto, porque cada foto tiene una
clave nueva.

### Métricas del administrador (ADR-0027)
`GET /admin/metrics/subscriptions` y `/admin/metrics/businesses` (foto actual);
`/admin/metrics/revenue`, `/growth`, `/activity` y `/notifications` con
`?from=&to=&groupBy=day|week|month|year&tz=` (IANA, por defecto `America/Bogota`; 366 días por
día, 5 años por semana, mes o año; la semana va de lunes a domingo y se rotula con su lunes; todos
los períodos del rango). Solo `PLATFORM_ADMIN`. 400 `INVALID_RANGE` o `INVALID_REQUEST`
(`INVALID_DATE`, `INVALID_GROUP_BY`, `INVALID_TIME_ZONE`). Dinero en unidades menores, por moneda.

Tarea M3 (ADR-0028):
- **Configuración completa:** `GET /admin/metrics/setup`.
- **CAC por canal:** `GET /admin/metrics/acquisition`, solo `groupBy=month|year`.
- **Gasto de adquisición:** `GET /admin/acquisition-spend?from=YYYY-MM&to=YYYY-MM`, `PUT
  /admin/acquisition-spend` (crea o reemplaza el gasto de un mes, canal y moneda) y `DELETE
  /admin/acquisition-spend/{id}`.
- **Campos nuevos en las respuestas:** `mrrSeries` en `/revenue`; `booked`, `firstBookings`,
  `averageDaysToFirstBooking` y `businessesWithBookings` en `/activity`.
- **Alta de negocio:** acepta `acquisitionChannel`, opcional (`INVALID_CHANNEL`).

### Webhooks
`GET|POST /webhooks/whatsapp`.

## 3. Versionado

Cambios compatibles (campos nuevos opcionales) en `v1`. Cambios incompatibles → `v2` con
convivencia temporal. Las apps móviles envían `X-App-Version` para poder forzar actualización.
