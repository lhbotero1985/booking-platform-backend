# Seguridad: autenticación, autorización y protección

Estado: **Propuesta — Fase 0.** ADR-0006 y ADR-0007.

## 1. Autenticación

### Contraseñas
- **Argon2id** (`golang.org/x/crypto/argon2`), formato PHC
  (`$argon2id$v=19$m=65536,t=3,p=2$salt$hash`), sal aleatoria de 16 bytes, hash de 32 bytes.
  Parámetros por encima del mínimo OWASP (m=19 MiB, t=2, p=1); se calibrarán para ~100–250 ms en
  el Droplet de QA. Rehash transparente al iniciar sesión si cambian los parámetros.
- Política: mínimo 8 caracteres (mínimo NIST SP 800-63B), máximo 128, rechazo de una lista
  pequeña de contraseñas comunes, sin reglas de composición forzada. **Excepción documentada
  frente a OWASP ASVS L2** (V2.1.1 pide 12; V2.1.7 una lista amplia de filtradas): decisión del
  usuario 2026-11-19 (P31), compensada con Argon2id, rate limiting y backoff. Las contraseñas
  anteriores siguen siendo válidas para iniciar sesión.
- Comparaciones en tiempo constante. Mensajes de error genéricos ("credenciales inválidas").
- Mitigación de enumeración: el login con email inexistente ejecuta un hash ficticio.

### Tokens opacos y sesiones
- Token = 32 bytes de `crypto/rand`, codificado base64url, con prefijo identificable
  (`bp_s_…`) para que los escáneres de secretos lo detecten si se filtra.
- En BD solo se guarda `SHA-256(token)`; un volcado de BD no permite suplantar sesiones.
- Expiración:

| Cliente | Inactividad | Absoluta |
|---|---|---|
| Móvil (cualquier cuenta que no sea admin) | 30 días | 90 días |
| Web, cuenta con membresía activa en algún negocio (dueño o profesional) | 30 minutos | 12 horas |
| Web, cliente (sin membresías) | 12 horas | 7 días |
| Admin plataforma (cualquier cliente) | 1 hora | 12 horas |

- La fila del personal web sigue OWASP ASVS 4.0.3, requisito 3.3.2 nivel 2 (propuesta P-7 del
  frontend, decisión del usuario 2026-11-30). La membresía se evalúa al iniciar sesión y al
  deslizar la inactividad: si un cliente pasa a ser personal, su sesión web abierta queda bajo la
  regla estricta en la siguiente solicitud (su vencimiento total pasa a 12 h desde el login).
- La actividad desliza la inactividad, nunca más allá del vencimiento total. `last_seen_at` se
  escribe como máximo una vez cada 1/30 de la ventana de inactividad, con tope de 5 min (1 min para
  el personal web): una persona activa no pierde la sesión.
- Revocación: logout (sesión actual), "cerrar todas las sesiones", restablecimiento de contraseña
  por correo (revoca todas), cambio de contraseña con sesión iniciada (revoca las **otras** y
  conserva la actual), suspensión de usuario (revoca todas).
- Transporte: móvil → `Authorization: Bearer`; web → cookie `__Host-session` `HttpOnly; Secure;
  SameSite=Lax` + protección CSRF (token double-submit o verificación de `Origin`) en métodos
  mutantes. (❓ confirmar si los portales Next.js llamarán a la API directamente o vía BFF.)

### Recuperación de contraseña
- Token aleatorio de un solo uso, hasheado, válido 30 min, enviado por email (proveedor a definir
  ❓) — la respuesta del endpoint es siempre 202, exista o no el email.

### 1.x Tokens de Booka Clínica (C1.1, ADR-0034)

- `POST /api/v1/business/{businessId}/clinical-token` (sesión de Booka) emite un JWT **EdDSA**
  (Ed25519) para el backend clínico: `iss` = `PUBLIC_API_URL`, `aud` `booka-clinical`, `sub`,
  `bid` (un solo negocio), `role`, `sid`, `jti`, 5 minutos (`CLINICAL_TOKEN_TTL`, 1–15 min).
- Solo miembros reales del negocio (OWNER, PROFESSIONAL, y desde CL5 RECEPTION y ASSISTANT). **`PLATFORM_ADMIN` no recibe rol
  implícito** (excepción deliberada al ADR-0018: el administrador no lee historias clínicas).
  Sin membresía → 404, como el resto de Booka. Auditado: `clinical.token_issued` (SUCCESS/DENIED).
- `GET /.well-known/jwks.json` publica solo la llave pública (`kid` para rotación, caché 5 min).
- Llave: `CLINICAL_TOKEN_SIGNING_KEY` (semilla de 32 bytes, base64url, secreto) y
  `CLINICAL_TOKEN_KEY_ID`. Sin llave: aleatoria por proceso en development/test; **apagado (404) en
  QA/PROD**. El backend clínico valida firma, `iss`, `aud`, `exp` y una vida máxima de 15 minutos.
- **C1.5:** solo negocios con el producto Booka Clínica (activo o terminado); sin él, 403
  `CLINICAL_NOT_CONTRACTED` (auditado DENIED `clinical_not_contracted`). El claim `cst` lleva su
  estado (`ACTIVE`/`READ_ONLY`); en `READ_ONLY` el backend clínico solo lee.
- **C3.0, anclas del registro clínico:** `/api/v1/clinical/access-anchors` no usa sesión: exige la
  firma Ed25519 del backend clínico (`X-Clinical-Signature`, `X-Clinical-Timestamp`, ventana de 5
  min) verificada con `CLINICAL_ANCHOR_PUBLIC_KEY`. Tabla solo de inserción.

## 2. Autorización

### Roles
| Rol | Alcance |
|---|---|
| `PLATFORM_ADMIN` | Global: geografía, usuarios, auditoría y **cualquier acción sobre cualquier negocio** (ADR-0018, auditada con el administrador como actor). |
| `OWNER` | Responsable de su negocio (puede haber varios, siempre al menos uno): todo — configuración, miembros, catálogo, profesionales, horarios. Puede también atender como barbero. |
| `PROFESSIONAL` | Barbero o estilista: agenda citas a clientes (Fase 6), ajusta sus propios descansos y registra sus propias ausencias. |
| `RECEPTION` (CL5, ADR-0035) | Recepción: sin perfil de profesional (sin servicios, no se le reserva, no aparece al público, no ocupa cupo del plan). Agenda de todo el negocio: agendar para cualquier profesional, mover, cancelar, reasignar, historial, clientes y citas por reasignar. No configura nada (ni estadísticas ni reseñas). En Booka Clinical: administrativo. |
| `ASSISTANT` (CL5) | Auxiliar clínico: en Booka igual que `RECEPTION` (decisión del usuario); en Booka Clinical, asistente. |
| `CUSTOMER` (implícito) | Sus propias citas, perfil y dispositivos. |

### Modelo de verificación
1. **Middleware de autenticación**: resuelve la sesión → `Principal{UserID, IsPlatformAdmin}`.
2. **Caso de uso**: cada comando/query recibe el `Principal` y llama a una **política explícita**
   (`CanCancelAppointment(principal, appointment, memberships)`). Las políticas son funciones
   puras y probadas unitariamente.
3. **Autorización por recurso**: el recurso se carga **acotado al negocio** (`WHERE id=$1 AND
   business_id=$2`). Un recurso de otro negocio responde **404** (no 403) para no revelar
   existencia (protección IDOR).
4. Las membresías se cargan por request (consulta indexada) — sin cachear permisos en el token
   para que la revocación sea inmediata.

### Implementación (T2.6)

- `identity/contract`: `Role`, `Membership`, puerto `Authorizer` y las políticas puras
  `CheckBusinessRole` / `CheckPlatformAdmin`. Otros módulos reciben un `contract.Authorizer`
  (implementado por el servicio de identity) y lo invocan **dentro del caso de uso**, no como
  middleware de ruta.
- Reglas de `RequireBusinessRole(principal, businessID, roles...)`:
  sin membresía activa en ese negocio → `ErrNotFound` (404) · membresía con rol no permitido →
  `ErrForbidden` (403) · lista de roles vacía → `ErrForbidden` (falla cerrado).
- `PLATFORM_ADMIN` puede ejecutar cualquier caso de uso de cualquier negocio (decisión del
  usuario, ADR-0018; reemplaza "sin rol implícito"). El autorizador lo permite y cada acción queda
  auditada con el administrador como actor. El rol solo se otorga en el servidor (`api admin`).
- Errores compartidos en `internal/platform/authz`; `httpx.WriteAuthzProblem` los traduce. El
  404 es idéntico al de una ruta inexistente (sin `detail`).
- `GET /api/v1/me/memberships` lista los negocios y roles activos del usuario, con el nombre,
  slug, estado, zona y `entitled` de cada negocio (P-1). Los describe el composition root con los
  contratos de `businesses` y `subscriptions` (identity no importa otros módulos).
- `PATCH /api/v1/me` (P-3) cambia solo el nombre de la cuenta; se audita `account.updated` sin el
  valor. El correo (requeriría reverificación) y el teléfono (`PUT /me/phone`) no cambian aquí.

### Matriz de políticas (conjuntos de roles)

| Conjunto | Roles | Acciones (Fase 4 en adelante) |
|---|---|---|
| `RolesOwner` | OWNER (responsable; puede haber varios, siempre al menos uno) | Configuración del negocio, miembros y roles, catálogo, profesionales y horarios (el rol MANAGER se eliminó en T5.1) |
| `RolesStaff` | OWNER, PROFESSIONAL, RECEPTION, ASSISTANT | Ver el negocio, el catálogo, los profesionales, sus horarios y ausencias; agenda y citas (el caso de uso acota con `Role.WholeAgenda()`: un profesional, solo lo propio) |
| `RolesWholeAgenda` | OWNER, RECEPTION, ASSISTANT | Citas por reasignar; con `Role.WholeAgenda()`, la agenda, las citas y los clientes de todos los profesionales, y pasar una cita a otro profesional (CL5) |
| `RolesWithProfile` | OWNER, PROFESSIONAL | Estadísticas y reseñas del negocio (CL5: recepción y asistente no) |
| — (sin membresía) | CUSTOMER | Solo recursos propios (`/me/...`); nunca datos internos de un negocio |
| `RequirePlatformAdmin` | PLATFORM_ADMIN | Geografía, alta/suspensión de negocios, auditoría. El rol solo se otorga con `api admin grant-platform-admin` en el servidor (auditado); se lee en cada petición, así que revocarlo es inmediato |

| Caso | Mismo negocio, rol permitido | Mismo negocio, rol insuficiente | Otro negocio / sin membresía |
|---|---|---|---|
| Respuesta | 200 | 403 `FORBIDDEN` | 404 `NOT_FOUND` |

### Enlaces compartidos de agenda
Token opaco hasheado, alcance mínimo (un día de agenda o una cita), solo lectura, expiración
obligatoria (≤ 7 días), revocable, sin datos de contacto del cliente (solo nombre de pila y
servicio).

## 3. Protecciones transversales

| Control | Implementación |
|---|---|
| Validación de entrada | DTO con validación explícita; límites de tamaño de body (1 MiB); UUIDs parseados; enums cerrados; rechazo de campos desconocidos (`DisallowUnknownFields`). |
| SQL injection | Solo SQLC/pgx parametrizado; prohibido concatenar SQL (regla de lint + revisión). |
| Rate limiting | Token bucket en memoria por cliente (IPv4 o prefijo IPv6 /64), acotado en claves (`RATE_LIMIT_MAX_KEYS`). General: 300/min, ráfaga 100 (sondas `/healthz` y `/readyz` exentas). Estricto y compartido por login, registro, verificación, reenvío, olvido/restablecimiento y cambio de contraseña: 10/min, ráfaga 10. Respuesta 429 `RATE_LIMITED` + `Retry-After`. Webhooks: se agregarán en su fase. Se moverá a PostgreSQL/Redis si se escala horizontalmente. (T2.7) |
| Fuerza bruta | Backoff por cuenta+IP (hash del email enviado, exista o no la cuenta): desde el 5.º fallo consecutivo, bloqueo de 1 s duplicándose hasta 15 min; nunca permanente; un acierto lo reinicia. Se evalúa **antes** de Argon2 (un atacante bloqueado no consume CPU). El cambio de contraseña autenticado aplica el mismo backoff por usuario. Ataques distribuidos (muchas IP contra una cuenta) quedan para la Fase 12 (P28). (T2.7) |
| CORS | Lista blanca de orígenes por ambiente; nunca `*` con credenciales. |
| Proxy e IP real | Caddy único punto de entrada (TLS 1.2+, HTTP/3); la API cree `X-Forwarded-For` solo desde `TRUSTED_PROXIES` (IP fija de Caddy), recorriendo la cadena de derecha a izquierda; cadenas malformadas se ignoran; `0.0.0.0/0` rechazado en la configuración (T3.3). |
| Cabeceras | HSTS (en Caddy), `X-Content-Type-Options`, `Referrer-Policy`, `Cache-Control: no-store` en respuestas autenticadas. |
| Webhooks | Verificación HMAC-SHA256 (`X-Hub-Signature-256`) sobre el cuerpo crudo con el App Secret de Meta, comparación en tiempo constante, rechazo si falla; deduplicación por ID de evento. |
| Secretos | Variables de entorno inyectadas en el servidor; nunca en Git; `.env.example` sin valores; gitleaks en pre-commit y CI. |
| Logs | Sin contraseñas, tokens, cuerpos de webhooks ni teléfonos completos (enmascarados `+57******4567`). |
| Auditoría | Tabla `audit_log` (T2.8). Eventos: `auth.registered`, `auth.email_verified`, `auth.login` (SUCCESS / FAILURE / DENIED por backoff o email sin verificar), `auth.logout`, `auth.logout_all`, `auth.password_reset_requested`, `auth.password_reset`, `auth.password_changed`, `authz.denied` (403 y 404 entre negocios). Cambios de membresía/rol, configuración del negocio, suspensiones y acciones admin se agregan en sus fases (por ejemplo `admin.app_version_changed`, G-17, con las versiones nueva y anterior y `downgrade` cuando se bajó una). Los eventos que acompañan un cambio de datos se escriben **en la misma transacción** (sin cambio sin rastro); los demás, en transacción propia y *best-effort* (un fallo de auditoría se registra en logs y no bloquea la autenticación). Cada fila lleva `request_id`, IP, actor y `reason`; nunca contraseñas, tokens, emails (para cuentas inexistentes, huella SHA-256 truncada `email_fp`), nombres ni user agents. `occurred_at` usa el reloj de la aplicación. Retención y consulta: Fase 12 (P30). |
| Errores | RFC 9457 sin stack traces ni mensajes internos hacia el cliente. |
| Dependencias | govulncheck, Dependabot, Trivy (ver `devsecops.md`). |

### Reseñas (ADR-0021)
Solo el cliente de la cita (otra cuenta: 404, igual que una cita inexistente); la autorización va
antes de validar el cuerpo y la consulta. En público el cliente aparece como nombre e inicial, sin
cuenta, correo ni teléfono, y sin el id de la cita. El negocio no oculta ni borra reseñas; solo un
administrador de la plataforma las oculta, con motivo, y la fila guarda quién y cuándo. Ese dato
(`hiddenAt` y `hiddenBy`) solo sale en las rutas del administrador; el negocio ve la marca y el
motivo (P-16).

### Subida de imágenes (ADR-0020)
Autorización antes de leer el archivo; `multipart/form-data` con tope de 5 MiB (el resto de la API
sigue en 1 MiB); tipo por contenido (JPEG, PNG, WebP), tope de píxeles, **nueva codificación** en
el servidor (sin metadatos ni GPS; un archivo disfrazado no sobrevive); claves generadas por el
servidor y validadas por el esquema (sin recorrido de rutas); `GET /media/{key}` solo sirve claves
con ese formato.

## 4. Datos personales

- Minimización: solo nombre, email, teléfono y datos de citas.
- El consentimiento de WhatsApp se registra con versión de política y fecha.
- Derecho de supresión: anonimización del usuario conservando citas históricas del negocio
  (❓ confirmar marco legal por país del piloto, p. ej. Ley 1581 de 2012 en Colombia, LFPDPPP en
  México, GDPR si aplica).
- Ambientes no productivos usan **solo datos sintéticos**.
