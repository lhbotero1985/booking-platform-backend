# Plan — Prospección de negocios (fase PR, Booka Prospectos)

- **Estado:** aprobado por el usuario el 2026-12-21 («Sí, aprobado, inicia con PR-0»; «seguir como
  estaba, los datos de admin solo son para mí»).
- **ADR:** `docs/adr/0045-prospecting.md`.
- **Rama:** `feature/prospecting` (nace de `qa`); un solo PR a `qa` al terminar el backend.
- **Avance (2026-12-21):** PR-0 (diseño, ADR, plan) hecho. Sigue PR-1.

## Objetivo

En el Admin, una lista de barberías, peluquerías, salones, uñas, spas y centros de estética de Cali,
Jamundí, Yumbo y Palmira, ordenada por qué tan buen prospecto son para Booka (sin web, con clientela,
sin sistema de reservas), con el teléfono para que el administrador los llame o les escriba desde su
propio teléfono.

## Decisiones (usuario, 2026-12-21)

| # | Decisión |
|---|---|
| D1 | Ciudades: Cali, Jamundí, Yumbo y Palmira. **Primera instancia solo Cali** (usuario, 2026-12-21: «hagámosla en una primera instancia con Cali»); las demás se activan después agregándolas a la lista de ciudades del barrido, sin cambiar el diseño. |
| D2 | Todos los tipos de negocio de Booka: barbería, peluquería, salón de belleza, uñas, spa, estética. |
| D3 | Lo usa solo el administrador de la plataforma; sin asignación a vendedores. |
| D4 | Sin mensajes automáticos. Solo listar y ver los mejores prospectos; el Admin da enlaces para llamar (`tel:`) y abrir WhatsApp desde el teléfono del administrador. |
| D5 | Barrido semanal automático más el botón «Buscar de nuevo». |
| D6 | Costo de pocos dólares al mes, con tope de gasto que detiene el detalle al alcanzarlo. |
| D7 | Se guardan los datos de Google para uso interno del Admin (el usuario conoce que las políticas de Places limitan guardar contenido distinto del `placeId`). |
| D8 | Teléfono visible en la lista y en la ficha; se refresca al abrir la ficha. |
| D9 | Estados: Nuevo → Interesante → Contactado → Cliente / Descartado / No contactar; notas e historial; marca «usa IA / no usa IA / sin verificar». |
| D10 | Mismo Google Cloud del usuario; llave de servidor nueva (la del frontend está restringida a las páginas web). |

## Datos de Google (verificados el 2026-12-21)

Fuentes: precios de Google Maps Platform, documentación de Text Search (New) y políticas de Places.

| Llamada | Precio por 1.000 | Gratis al mes |
|---|---|---|
| Text Search solo IDs (`places.id`) | 0 USD | Ilimitado |
| Text Search Pro / Enterprise | 32 / 35 USD | 5.000 / 1.000 |
| Place Details Essentials / Pro / Enterprise | 5 / 17 / 20 USD | 10.000 / 5.000 / 1.000 |

- Teléfono, web, calificación, reseñas y horario son campos **Enterprise**.
- Text Search devuelve como máximo 60 resultados (3 páginas de 20); `locationRestriction` admite
  rectángulos; `includedType` acepta un tipo con `strictTypeFiltering`.
- Políticas: el `placeId` se guarda sin límite; las coordenadas hasta 30 días; el resto del contenido
  no tiene permiso de guardado (ver D7 y ADR-0045).

**Costo estimado:** descubrir es gratis; cada lugar nuevo cuesta 0,02 USD al detallarlo (1.000 gratis
al mes). Para Cali sola (primera instancia) se estiman ~1.500 lugares: ~10 USD la primera carga. Si las 4
ciudades tienen ~2.500 lugares, la primera carga cuesta ~30 USD o se reparte en
~3 meses sin costo con el tope en 0 USD; después, solo los nuevos de cada semana y las fichas que se
abren (dentro del cupo gratis). Tope por defecto: `PROSPECTING_MONTHLY_BUDGET_USD=10` (P85).

## Diseño

- **Tipos y consultas** (a confirmar en PR-1 contra la tabla A de Google): `barber_shop` («barbería»),
  `hair_salon` / `hair_care` («peluquería»), `beauty_salon` («salón de belleza»), `nail_salon`
  («uñas»), `spa` («spa»), `skin_care_clinic` («estética»).
- **Cuadrícula:** un rectángulo por ciudad dividido en celdas de ~2 km; una celda con 60 resultados se
  parte en 4 hasta ~250 m. Solo se guarda el `placeId` y la celda/ciudad donde apareció.
- **Tablas** (sin `business_id`, datos de plataforma):
  - `prospects`: `id` UUIDv7, `place_id` único, ciudad, tipo, nombre, dirección, teléfono (E.164),
    web y su clase (`NONE`, `SOCIAL`, `WHATSAPP`, `COMPETITOR`, `OWN`), calificación, reseñas, horario
    publicado, estado en Google, enlace de Maps, coordenadas, puntaje y razones, estado, marca de IA,
    negocio de Booka que coincide, `first_seen_at`, `last_seen_at`, `details_at`.
  - `prospect_notes`: nota, autor, fecha.
  - `prospect_sweeps`: inicio, fin, estado, llamadas por SKU, costo estimado (micro-USD), nuevos,
    error.
- **Puntaje (0–100):** sin web +35; red social o WhatsApp como web +25; reseñas (escala logarítmica
  hasta +25); calificación ≥ 4,3 +10; horario publicado +5; competidor −40 y etiqueta; cerrado
  permanentemente → oculto. Pesos ajustables en código; razones guardadas.
- **Endpoints** (`/api/v1/admin/prospects`, solo administrador de la plataforma):
  `GET /admin/prospects` (filtros: ciudad, tipo, web, con teléfono, calificación, reseñas, estado,
  puntaje; orden; paginado), `GET /admin/prospects/{id}` (refresca el detalle si tiene más de 1 día),
  `PATCH /admin/prospects/{id}` (estado, marca de IA), `POST /admin/prospects/{id}/notes`,
  `GET /admin/prospects/summary`, `GET /admin/prospects/sweeps`, `POST /admin/prospects/sweeps`
  (409 si hay uno corriendo).
- **Worker:** `prospecting.sweep` (único, periódico lunes 06:00 Bogotá) y `prospecting.details`
  (lotes con el tope de gasto).

## Tareas

| Tarea | Qué incluye | Estado |
|---|---|---|
| PR-0 | Diseño, ADR-0045, precios y políticas, decisiones | ✅ 2026-12-21 |
| PR-1 | Cliente de Google Places (Text Search solo IDs, Place Details Enterprise), cuadrícula adaptativa, tipos; pruebas con respuestas simuladas | ⏳ |
| PR-2 | Migración y tablas, dominio (puntaje, clase de web, estados), exclusión de negocios de Booka, sqlc | ⏳ |
| PR-3 | Trabajos de River (barrido semanal y manual, detalles con tope), registro de gasto | ⏳ |
| PR-4 | Endpoints del Admin, auditoría, OpenAPI | ⏳ |
| PR-5 | Pruebas unitarias, integración, contrato y seguridad (404 sin rol); smoke en DEV con Google simulado | ⏳ |
| PR-6 | Docs, prompt del frontend (`prospecting-frontend-prompt.md`), PR a `qa`; barrido real chico en QA cuando exista la llave | ⏳ |

## Lo que hace el usuario

1. En el **mismo proyecto** de Google Cloud de la app (P84, decisión del usuario), confirmar que
   *Places API (New)* está activa y crear una llave **nueva** restringida a Places API y a las IP de los servidores de QA y
   PROD.
2. Poner la llave en el `.env` de QA y PROD como `PROSPECTING_GOOGLE_PLACES_KEY` (nunca en el chat ni
   en Git). Opcional: alerta de presupuesto en Google Cloud.
