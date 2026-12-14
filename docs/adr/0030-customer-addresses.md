# ADR-0030: Direcciones del cliente y búsqueda de negocios cercanos

- Estado: Aceptado (decisiones del usuario, 2026-11-29) · Fecha: 2026-11-29
- Tarea aparte: «Direcciones del cliente». Va antes de la fase 12 y no la inicia.

## Contexto
El usuario pidió que el cliente pueda guardar varias direcciones desde las apps. Las elige con
Google Maps (autocompletar, mapa y pin) y las etiqueta como Casa, Trabajo u Otro.

Hasta ahora:
- El backend no guardaba ninguna dirección del cliente; solo la del negocio, con coordenadas y
  PostGIS (migración 00006, índice GiST).
- La búsqueda pública exigía la ciudad y ordenaba por nombre.

El usuario decidió (2026-11-29):
1. Las direcciones sirven para **buscar negocios cerca**. Los servicios a domicilio no están en el
   modelo y serían una fase aparte.
2. La búsqueda por cercanía entra en esta tarea.
3. Máximo 10 direcciones por cuenta.
4. Se guardan las coordenadas del pin que confirma el cliente, junto con el `placeId` de Google
   (ver «Google Maps»).

## Decisión

### Modelo (migración 00040, módulo `identity`)
La dirección es un dato personal de la cuenta, así que vive en `identity`, junto al celular.

Tabla `customer_addresses`:

| Columna | Regla |
|---|---|
| `id` | UUIDv7 |
| `user_id` | La cuenta; se borra en cascada con ella |
| `kind` | `HOME`, `WORK` u `OTHER` (las pestañas Casa, Trabajo y Otro) |
| `label` | Nombre propio, de 1 a 40 caracteres: obligatorio en `OTHER` y vacío en las demás («Casa de mi mamá») |
| `address_line` | Texto de la dirección, de 1 a 200 caracteres |
| `details` | Apartamento, torre o piso; opcional, hasta 100 caracteres |
| `latitude`, `longitude` | Obligatorias y en rango; `location` es un punto PostGIS calculado, igual que en `businesses` |
| `place_id` | `placeId` de Google, opcional, hasta 255 caracteres |
| `is_default` | La principal |

Reglas:
- **Hasta 10 direcciones por cuenta.** La número 11 se rechaza con 409 `ADDRESS_LIMIT`.
- **Una sola `HOME` y una sola `WORK` por cuenta.** Una segunda se rechaza con 409
  `ADDRESS_KIND_TAKEN`; las `OTHER` pueden ser varias. Esto lo garantizan índices únicos
  parciales.
- **Una principal por cuenta**, garantizada con un índice único parcial:
  - La primera dirección queda como principal.
  - Al marcar otra, la anterior deja de serlo, en la misma transacción.
  - Si se borra la principal, pasa a serlo la más antigua de las que quedan.

### Endpoints de la cuenta (`/api/v1/me/addresses`)
| Método | Ruta | Qué hace |
|---|---|---|
| GET | `/me/addresses` | Lista: primero la principal, luego por fecha de creación |
| POST | `/me/addresses` | Crea (201) |
| PATCH | `/me/addresses/{id}` | Edita los campos enviados |
| DELETE | `/me/addresses/{id}` | Borra (204) |
| POST | `/me/addresses/{id}/default` | La marca como principal |

- Los usa cualquier cuenta con sesión: cliente, profesional o dueño.
- La dirección de otra cuenta responde 404, igual que una inexistente.
- Los cambios se auditan (`address.created`, `address.updated`, `address.deleted`,
  `address.default_changed`) sin el contenido de la dirección.

### Búsqueda de negocios cercanos (`GET /api/v1/businesses`)
- Parámetros nuevos `lat`, `lng` (van juntos) y `radiusKm`: de 1 a 50, 10 por defecto. Con `lat` y
  `lng`, `cityId` deja de ser obligatorio; si se envía, también filtra.
- Los resultados se ordenan por distancia y luego por id, con un cursor propio de este modo.
- Cada negocio trae `distanceMeters`, en metros enteros; vale `null` en la búsqueda por ciudad.
- Solo aparecen los negocios con coordenadas y dentro del radio. Usa `ST_DWithin` y `ST_Distance`
  sobre el índice GiST que ya existe.
- **El endpoint sigue siendo público y recibe coordenadas, no el id de la dirección.**
  - La app ya las tiene de `GET /me/addresses`, o de la ubicación actual del teléfono.
  - Así la búsqueda no necesita sesión y nunca expone una dirección guardada.
- Validación: `INVALID_COORDINATES` (fuera de rango o solo una de las dos) e `INVALID_RADIUS`.

### Privacidad (Ley 1581)
- **Ningún negocio ve las direcciones del cliente.** No salen en citas, agenda ni fichas.
- **Ni las direcciones ni las coordenadas se registran en los logs.** El log de acceso guarda solo
  la ruta, sin la query.
- **Al eliminar la cuenta**, las direcciones se borran en la anonimización del día 30 (ADR-0029).
  Al desactivarla se conservan.

### Google Maps
- Lo usa **solo el frontend**: autocompletar, mapa y pin, con su propia configuración. El backend no
  llama a Google: no hay llave en el servidor ni costo adicional.
- Según los términos de Google Maps Platform, el `placeId` se puede guardar sin límite, pero las
  coordenadas que devuelven sus servicios solo admiten caché temporal.
- Por eso se guardan **las coordenadas del pin que el cliente confirma en el mapa**, que es un dato
  que él aporta. Queda como pregunta abierta (P53): revisar con los términos del contrato de Google
  Maps de Booka antes de salir a producción.

## Consecuencias
- Migración 00040: `customer_addresses` con sus índices. Ya existen el índice GiST de los negocios y
  PostGIS.
- `identity` crece con sus consultas y su store. `businesses` gana una segunda consulta de búsqueda,
  ordenada por distancia.
- Cambios compatibles con la v1:
  - Endpoints nuevos.
  - Parámetros opcionales.
  - `distanceMeters` agregado a `PublicBusiness`.
  - `cityId` pasa de obligatorio a obligatorio solo sin `lat`/`lng`. Un cliente actual que siempre
    lo envía no nota diferencia.
- **Propuesta para el frontend:** las pantallas de direcciones y la búsqueda «Cerca de» con la
  dirección elegida o la ubicación actual.
