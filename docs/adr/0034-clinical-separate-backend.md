# ADR-0034: Booka Clínica en un backend aparte (`clinical-platform-backend`)

- Estado: Aceptado (decisión del usuario, 2026-11-29) · Fecha: 2026-11-29
- Enmienda ADR-0016 (repositorios) y, solo para lo clínico, la regla "sin microservicios" de
  `CLAUDE.md`. Detalle del otro lado: `clinical-platform-backend/docs/adr/0001-separate-clinical-backend.md`.

## Contexto
Booka Clínica (historia clínica, ficha estética, fórmulas, órdenes, adjuntos, RIPS, RDA/IHCE) es un
producto aparte que se cobra por separado (decisión del 2026-11-28, `clinical-records-plan.md`).
Sus exigencias chocan con las de este backend: datos de salud (sensibles), conservación de 15 años
aunque el negocio deje de pagar (choca con ADR-0018/0025), permisos por relación de atención (ni el
OWNER ni `PLATFORM_ADMIN` leen historias, a diferencia de ADR-0018), conexión con la IHCE del
Ministerio y posible alojamiento distinto (Ley 1581, P58).

## Decisión
- El dominio clínico **no** se construye como módulo de este backend: vive en un **segundo backend**,
  `clinical-platform-backend` (repositorio privado `lhbotero1985/clinical-platform-backend`), con su
  propia base de datos y, en QA/PROD, su propio servidor. Por dentro es un monolito modular con el
  mismo stack y convenciones; en total hay **dos backends**, no microservicios.
- **Regla de oro:** la información fluye de Booka hacia lo clínico; este backend nunca guarda ni lee
  diagnósticos, fórmulas ni fotos clínicas.
- Lo que este backend aportará (cada punto es una tarea con aprobación propia):
  1. **Token clínico:** endpoint que emite un token corto con audiencia `clinical` (MFA obligatorio
     para clínicos, P32) y JWKS con la llave pública.
  2. **Eventos de citas** (`appointment.created`, `started`, `cancelled`…) firmados e idempotentes,
     con outbox en River (ADR-0008).
  3. **Producto Booka Clínica** en `subscriptions`, separado de los planes Solo/Pro/Premium; su
     vencimiento deja las historias en solo lectura (nunca se borran, P54).
  4. CORS y dominio del API clínico.

## Consecuencias
- (+) Riesgo aislado, alojamiento y auditorías independientes; el motor de reservas no cambia.
- (−) Más operación (otro servidor, base, respaldos y pipeline) e integración entre sistemas; la base
  técnica (`internal/platform`) se copió y evoluciona por separado.
- `clinical-records-plan.md` §5 ("nuevo bounded context `clinical`") queda reemplazado por este ADR.
- Estado (2026-11-29): esqueleto técnico C1.0 creado en el repositorio nuevo; C0 (asesoría legal)
  sigue pendiente. **C1.1 implementado (punto 1, token clínico):** formato y reglas en
  `security.md` §1.x y en el ADR-0003 del repositorio clínico.

## Enmienda C1.5 (2026-12-02): producto Booka Clínica y conservación (punto 3)

Decisiones del usuario: activación manual mientras no haya precio (P55) y "un negocio con
clínica no se borra" (P54, opción a).

- **Producto propio**, tabla `clinical_products` (una fila por negocio, módulo `subscriptions`),
  separado del plan. `PLATFORM_ADMIN` lo activa hasta una fecha (`PUT /api/v1/admin/businesses/
  {id}/clinical-product`, hasta 366 días; auditado `subscription.clinical_product`) cuando el
  negocio firmó el contrato de transmisión de datos. Sin cobro por la pasarela hasta definir P55.
- **Estado:** `ACTIVE` hasta `ends_at`, luego `READ_ONLY`. El administrador renueva, reabre o
  termina de inmediato moviendo la fecha. La fila **nunca se borra** (trigger) y su llave foránea
  (`ON DELETE RESTRICT`) impide borrar el negocio.
- **Token clínico:** solo para negocios que tienen o tuvieron el producto (si no, 403
  `CLINICAL_NOT_CONTRACTED`); lleva el claim `cst` (`ACTIVE`/`READ_ONLY`). El backend clínico
  rechaza toda escritura en `READ_ONLY` (su ADR-0007). Un cambio de estado llega en a lo sumo la
  vida del token (5 min).
- **Conservación (enmienda ADR-0025 y ADR-0029):** un negocio que alguna vez tuvo el producto
  **no se avisa ni se borra** por la retención de 30 días, y tampoco cuando se elimina la cuenta de
  su dueño (la eliminación se audita como `business.purged` DENIED `clinical_records_kept`). Queda
  oculto y sin reservas como cualquier negocio vencido, pero sus miembros siguen pidiendo tokens y
  leyendo las historias. No aparece en "a punto de borrarse" de las métricas.
- Pendiente: quién custodia el acceso si el dueño elimina su cuenta y era el único miembro (P59) y
  la tarifa de custodia de P54.

## Enmienda C3.0 (2026-12-02): testigo del registro de accesos clínico

- Booka guarda las **anclas** del registro de accesos de Booka Clínica
  (`clinical_access_anchors`, migración 00051, solo inserción por trigger): el hash de la última
  entrada de cada cadena, enviado cada hora. Así quien controle la base clínica no puede reescribir
  una cadena sin que se note (ADR-0014 del repositorio clínico).
- Rutas `POST /api/v1/clinical/access-anchors` y `GET /api/v1/clinical/access-anchors/{businessId}`,
  solo para el backend clínico: firma Ed25519 verificada con `CLINICAL_ANCHOR_PUBLIC_KEY` (sin ella,
  404). Una posición ya anclada con otro hash es un conflicto: se conserva la primera, se responde
  y se audita `clinical.anchor_conflict`.

## Enmienda C3B.2 (2026-12-02): token clínico de plataforma

- Pedido del usuario: el **administrador de la plataforma** incluye nuevas plantillas
  predeterminadas de Booka Clínica.
- `POST /api/v1/platform/clinical-token`: solo `PLATFORM_ADMIN` (otro 403); token igual al de
  negocio (EdDSA, `aud` `booka-clinical`, 5 minutos) con `role` `PLATFORM_ADMIN` y **sin `bid` ni
  `cst`**. Auditado como `clinical.token_issued` con rol `PLATFORM_ADMIN`.
- La regla de oro se mantiene: el backend clínico acepta ese token **solo** en sus rutas de
  plataforma (`/api/v1/platform/...`, plantillas predeterminadas); en toda ruta con datos de
  pacientes responde 403 `WRONG_TOKEN_KIND`. El `PLATFORM_ADMIN` sigue sin rol implícito en el token
  de negocio.

## Enmienda C3B.5 (2026-12-02): anclas paginadas y última ancla

- Revisión de seguridad de Booka Clínica (M1, M2): `GET /api/v1/clinical/access-anchors/{businessId}`
  pagina (`afterSeq`, 1.000 por página; antes truncaba en 10.000) y `POST` devuelve `latest`, la
  última ancla guardada de cada negocio del envío, para que Booka Clínica compruebe su cadena
  contra lo que Booka guarda y no contra su propia base.
- Prueba real (2026-12-03): Booka Clínica envía cada hora la cabeza de **todas** sus cadenas, no
  solo las que avanzaron, para recibir `latest` de todos los negocios (una cadena sin actividad con
  la cola borrada también dispara la alarma). En Booka, un ancla repetida (misma posición y hash) no
  crea filas: la carga es una entrada por negocio clínico por hora en el envío. Sin cambios de
  código en Booka.

## Enmienda C6.1 de Booka Clínica (2026-12-03): token de paciente

- `POST /api/v1/me/clinical-token`: cualquier cuenta autenticada recibe un token clínico con rol
  `PATIENT` y **sin negocio** (sin `bid` ni `cst`). Usa el mismo firmante y la misma duración que
  los demás tokens clínicos, y queda auditado como `clinical.token_issued` con rol `PATIENT`.
- El token solo dice quién es la persona en Booka. Qué historias abre lo decide Booka Clínica
  (ADR-0029 de ese repositorio): solo las que la persona vinculó con un código de un solo uso que
  el prestador le entregó en persona.
- Booka Clínica lo acepta solo en sus rutas del portal (`/api/v1/me/...`) y nunca en las del
  personal; tampoco acepta allí un token de negocio.
