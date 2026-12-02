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
