# ADR-0022: Tipos de negocio y filtro de la búsqueda

- Estado: Aceptado (decisiones del usuario, 2026-11-28) · Fecha: 2026-11-28
- Cubre las brechas G-07 (filtro de la búsqueda) y G-08 (taxonomía global y sector del negocio)
  del frontend.

## Contexto
El usuario pidió que cada negocio tenga un tipo (barbería, spa, uñas y pies…) y que los clientes
puedan filtrar la búsqueda por ese tipo. Hasta ahora la búsqueda pública solo filtraba por ciudad
y texto, y no existía ninguna clasificación global de negocios (las categorías del catálogo son
de cada negocio).

## Decisión
1. **Lista administrable:** tabla `business_types` (clave estable, nombre, orden, activo). El
   administrador de la plataforma crea, renombra, ordena, desactiva y reactiva tipos; la clave no
   cambia nunca y un tipo no se borra. Lista inicial de 10: Barbería · Peluquería y salón de
   belleza · Uñas (manos y pies) · Spa · Estética facial y corporal · Cejas y pestañas ·
   Maquillaje · Masajes · Depilación · Tatuajes y piercing.
2. **Tipos de un negocio:** de 1 a 3, sin repetir, el primero es el principal (se muestra como
   etiqueta). Se guardan en `businesses.type_keys` (arreglo ordenado, `CHECK` de cardinalidad e
   índice GIN para el filtro). La aplicación valida que las claves existan y estén activas al
   escribirlas.
3. **Obligatorio al crear:** el alta autoservicio y el alta por el administrador exigen al menos
   un tipo. Los negocios que ya existían quedan sin tipo hasta que su dueño lo elija
   (`PATCH /business/{id}`); salen en la búsqueda normal, no al filtrar por tipo.
4. **Tipo desactivado:** no se puede elegir, sale de las vistas de los negocios y del filtro; los
   negocios lo conservan y vuelve a aparecer si se reactiva.
5. **Lo público:** `GET /api/v1/business-types` (activos, en orden); `types` en `Business` y
   `PublicBusiness`; `GET /api/v1/businesses?cityId=…&type=<clave>`. Una clave desconocida o
   inactiva no encuentra nada; una mal formada es 400 `INVALID_TYPE`.
6. **Dónde vive:** en el módulo `businesses` (sin módulo nuevo ni contrato nuevo).

## Consecuencias
- Migración 00031: `business_types` con la lista inicial y `businesses.type_keys`.
- Cambio de contrato para el frontend: crear un negocio exige `types` (antes no existía).
- El nombre de cada tipo se lee junto con el negocio (subconsulta sobre `business_types`); la
  lista es pequeña, así que no hace falta caché.
