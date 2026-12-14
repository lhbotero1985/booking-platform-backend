# ADR-0031: Negocios favoritos del cliente

- Estado: Aceptado (decisiones del usuario, 2026-11-30) · Fecha: 2026-11-30
- Tarea aparte: «Favoritos». Va antes de la fase 12 y no la inicia.
- Fuera del alcance original del MVP (riesgo R8 del roadmap): lo pidió el usuario, como las
  reseñas (ADR-0021).
- Cubre la brecha G-18 del frontend (favoritos).

## Contexto
El usuario pidió que el cliente pueda marcar barberías, spas, salones, etc. como favoritos y que
la web y la app los muestren en su página de inicio.

El usuario decidió (2026-11-30):
1. Solo negocios favoritos; los profesionales favoritos serían un paso aparte.
2. Hasta 100 favoritos por cuenta.
3. Un negocio que deja de poder reservarse (pausado, suspendido, o con la demo o el periodo pago
   vencido) sigue en la lista, marcado como no disponible.
4. El dueño ve **cuántas** cuentas tienen su negocio en favoritos, nunca cuáles. El cliente ve su
   lista completa.
5. Marcar y quitar favoritos no se audita: es una preferencia frecuente y sin valor de seguridad.

## Decisión

### Modelo (migración 00045, módulo `businesses`)
El favorito vive en `businesses`: la tarjeta pública del negocio, la búsqueda y las reglas de
«visible» ya están ahí, y una sola consulta devuelve la lista con la tarjeta completa.

```sql
business_favorites(user_id fk users on delete cascade,
                   business_id fk businesses on delete cascade,
                   created_at timestamptz,
                   primary key (user_id, business_id))
-- índices: (user_id, created_at desc) para la lista; (business_id) para el conteo
```

- El límite de 100 se respeta con concurrencia: los cambios de los favoritos de una cuenta se
  serializan con un lock de transacción (`pg_advisory_xact_lock`), el mismo patrón de la demo por
  cuenta (ADR-0023).
- Las tarjetas se leen con las mismas columnas que la búsqueda (tipos activos en orden).

### Contrato

| Método y ruta | Qué hace |
|---|---|
| `GET /api/v1/me/favorites` | `{items: Favorite[]}`, del más reciente al más antiguo, todos (máximo 100, sin páginas) |
| `PUT /api/v1/me/favorites/{businessId}` | Marca el favorito. 204, idempotente |
| `DELETE /api/v1/me/favorites/{businessId}` | Lo quita. 204, idempotente, sea cual sea el estado del negocio |

- `Favorite`: `business` (el `PublicBusiness` del directorio, con la calificación), `favoritedAt`
  y `available` (se puede reservar ahora: `ACTIVE` y con demo o pago vigente).
- Solo se puede marcar un negocio que los clientes pueden ver (las reglas de
  `GET /businesses/{slug}`). Cualquier otro responde 404, igual que uno inexistente.
- 409 `FAVORITE_LIMIT` al pasar de 100.
- `ManagedBusiness.favoritesCount` (`GET /business/{id}`): el número para el OWNER (y el
  administrador de la plataforma); `null` para un PROFESSIONAL.
- Los endpoints públicos no cambian: siguen sin sesión. La app pinta el corazón con la lista de
  `GET /me/favorites`.

### Privacidad y bajas
- Los favoritos son datos personales: solo los ve la cuenta. El negocio solo ve el número.
- Al anonimizar una cuenta (día 30 de la eliminación, ADR-0029 T3) se borran sus favoritos.
  Desactivarla los conserva, y siguen contando para el negocio.
- Al borrar un negocio (retención, ADR-0025) sus favoritos se van con él (`ON DELETE CASCADE`).

### Pruebas
- Unitaria `TestFavorites`: idempotencia, 404 de un negocio no visible, orden, `available`, el
  conteo solo para el OWNER, el límite.
- Contrato `TestContractFavorites` contra `api/openapi.yaml`.
- Integración `TestFavoritesOnPostgres`: la tarjeta completa, el negocio pausado no disponible, el
  límite con dos marcas simultáneas (solo una entra), el borrado con el negocio y con la cuenta
  anonimizada.
- La prueba de aislamiento entre negocios (`tests/security`) recorre ahora solo las rutas
  `/business/{businessId}`: en `/me/favorites/{businessId}` el id es el de un negocio público, no
  el del negocio del usuario.
- E2E en QA: 5 comprobaciones nuevas.

## Consecuencias
- El frontend construye «Mis favoritos» en la página de inicio de la web y de la app, el corazón
  en la búsqueda y en la página del negocio, y el número en el panel del dueño (propuesta P-21 en
  su documento).
- Profesionales favoritos y avisos («tu barbería favorita tiene horas libres») quedan para después.
