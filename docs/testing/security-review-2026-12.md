# Revisión de seguridad tipo OWASP — Fase 12, C2 (2026-12-12)

Alcance: el backend de Booka en `qa` (`b4415be`). Referencias: OWASP Top 10 2021 y OWASP API
Security Top 10 2023. Booka Clínica (otro repositorio) queda fuera, salvo donde Booka le entrega
datos.

## 1. Método

1. **Revisión de código** en tres frentes en paralelo:
   - identidad y plataforma (sesiones, límites, CORS, cabeceras, archivos, configuración);
   - datos por negocio (negocios, profesionales, catálogo, geografía, versiones de la app);
   - reservas, notificaciones y suscripciones/pagos.

   Los hallazgos altos y medios se verificaron leyendo el código señalado.
2. **Pruebas desde afuera contra QA** con `tests/load/security_probe_qa.py`, con cuentas
   sintéticas: **38/38 OK** (ver `test-results.md`).
3. **Pruebas automáticas existentes**: `tests/security` (aislamiento entre negocios guiado por el
   OpenAPI, fuerza bruta, tiempos de respuesta, IP real) y las pruebas de contrato, que corren en
   cada CI.

## 2. Resultado general

- No hay fallas de inyección, de firma de webhooks, de aislamiento entre negocios ni de
  permisos por rol.
- **Dos hallazgos altos son de lógica de negocio** y conviene corregirlos antes de producción.

## 3. Hallazgos

| # | Severidad | Hallazgo | Estado |
|---|---|---|---|
| S1 | **Alta** | Crédito reutilizable en pagos pendientes | ✅ Corregido (§6) |
| S2 | **Alta** | Toma de la ficha de cliente de otra persona con un celular no verificado | ⚠️ Riesgo aceptado por el usuario, pendiente (P60) |
| S3 | Media | Sin tope de citas activas por cliente | ✅ Corregido (§6) |
| S4 | Media | Agregar miembros o profesionales sin consentimiento revela qué correos tienen cuenta | ✅ Mitigado con un límite (§6); la invitación con aceptación queda pendiente |
| S5 | Media | Decodificar imágenes grandes puede agotar la memoria de la API | ✅ Corregido (§6) |
| S6 | Media | El freno de intentos de login es por correo **e IP**; un ataque desde muchas IP no se frena por cuenta | Verificado (es la tarea B2) |
| S7 | Media | El administrador de la plataforma solo tiene contraseña | Aceptado por el usuario: sale sin MFA (A1 aplazada) |
| S8 | Media | Si los portales web llaman a la API desde su servidor, todos los usuarios comparten una IP para los límites | Por confirmar con el frontend |
| S9 | Baja | Una aprobación posterior a un rechazo, con la misma referencia, se descarta | Por confirmar en el sandbox |
| S10 | Baja | Cualquier rol del personal ve el crédito y el método de pago del negocio en `GET /business/{id}` | Verificado |
| S11 | Baja | Sin topes de servicios, categorías ni descuentos por negocio; el catálogo público los devuelve todos | Verificado |
| S12 | Baja | Varios puntos de endurecimiento | Ver §3.5 |

### 3.1 S1 — Crédito reutilizable en pagos pendientes (alta)

**Código:**
- `subscriptions/application/payments.go`: el checkout congela `CreditApplied`.
- `subscriptions/domain/billing.go`: `Quote` y `ApplyPayment`.

**Qué pasa:**
- Al crear el checkout se calcula el crédito, que incluye la parte no usada del periodo, y se
  guarda en el pago pendiente.
- Al llegar la aprobación, `ApplyPayment` resta ese crédito del saldo **de ese momento** y lo deja
  en 0 si queda negativo.
- Un pago pendiente no vence, la URL de Wompi no tiene vencimiento y nada reserva el crédito.

**Ataque:**
1. La dueña paga Pro mensual.
2. Ese mismo día abre un cambio a Premium: paga solo la diferencia, porque el mes de Pro cuenta
   como crédito.
3. Deja el enlace sin pagar y lo paga el día 29.
4. Recibe un mes completo de Premium pagando solo la diferencia; el crédito ya casi no existía.

Varios checkouts pendientes también pueden usar el mismo crédito.

**Corrección propuesta:**
- Recalcular el precio al aprobar. Si lo pagado no cubre el precio actual, guardar lo pagado como
  crédito y no cambiar el plan (auditado).
- Vencer los pagos pendientes a las 24 h y enviar `expiration-time` a Wompi.
- Un solo pago pendiente de suscripción por negocio: uno nuevo anula el anterior.

### 3.2 S2 — Toma de la ficha de cliente con un celular no verificado (alta)

**Código:**
- `scheduling/application/customers.go` (`customerForBooking`);
- `PUT /me/phone`;
- `CustomersByEmail` y `LinkPatientCustomers` (PC-C17).

**Qué pasa:**
- Al reservar desde la app, la ficha que el negocio creó a mano con ese celular (sin cuenta) se
  enlaza a la cuenta que reserva (decisión de la T6.4).
- Si la ficha no tenía correo, recibe el de la cuenta.
- El celular de la cuenta **no se verifica**.

**Ataque:**
1. Alguien pone en su cuenta el celular de otra persona y reserva una vez en su negocio.
2. Desde ahí:
   - ve, cancela y reprograma las citas que el negocio le agende a esa persona;
   - recibe sus correos con los enlaces de acción;
   - **en un negocio con Booka Clínica, el token de paciente incluye la ficha de la víctima**, lo
     que probablemente da acceso a su historia clínica en el otro backend.

**Opciones (decisión del usuario):**
- **(a)** Verificar el celular con un código por WhatsApp o SMS antes de enlazar. Tiene costo por
  mensaje.
- **(b)** No enlazar automáticamente: el negocio confirma el enlace, o se enlaza solo por el
  correo verificado.
- **En todo caso:** no copiar el correo de la cuenta a la ficha, y que la parte clínica use solo el
  correo verificado por el propio paciente, no el que el personal escribe en la ficha.

### 3.3 Medios

- **S3 — Sin tope de citas por cliente.** Un script puede llenar la agenda de un competidor con
  citas pendientes. Propuesta: un tope de citas activas futuras por cuenta (y por cuenta y
  negocio) y un límite por usuario en `POST /appointments`.
- **S4 — Miembros y profesionales sin consentimiento.** `POST /business/{id}/members` y
  `/professionals` responden 201 o 400 `ACCOUNT_NOT_ELIGIBLE` según exista la cuenta; cualquiera
  puede crear un negocio demo y probar correos. La persona queda como miembro sin aceptarlo.
  Propuesta: invitación que la persona acepta y una respuesta igual exista o no la cuenta; como
  mínimo, un límite por dueño.
- **S5 — Imágenes.** Se aceptan hasta 24 MP con 2 decodificaciones a la vez. Una PNG de 16 bits
  de 24 MP ocupa unos 192 MB al decodificarse, y la API de QA tiene 320 MB. Propuesta: una
  decodificación a la vez, un máximo de unos 12 MP y estimar la memoria antes de decodificar.
- **S6 — Freno por cuenta.** Es la tarea B2 de la fase 12, no incluida en la versión mínima.
- **S8 — Portales.** Confirmar con el frontend que el navegador llama a la API por `/api/*` de
  Caddy y no desde el servidor de Next.js.

### 3.4 Bajos

- **S9:** si Wompi aprueba una segunda transacción con la misma referencia después de un rechazo,
  el pago queda rechazado aunque el dinero entró. Confirmar en el sandbox cómo reintenta Wompi.
- **S10:** mostrar el crédito y el método de pago solo a la dueña, como ya se hace con
  `favoritesCount`.
- **S11:** topes por negocio (por ejemplo, 500 servicios, 100 categorías, 200 descuentos
  activos).

### 3.5 Endurecimiento (bajo o informativo)

- En los eventos de Wompi, exigir que `transaction.id`, `status` y `amount_in_cents` estén entre
  las propiedades firmadas.
- El personal puede cambiar el correo de una ficha y así redirigir los correos de un cliente.
- `AppointmentByID` y `LockAppointment` no filtran por `business_id` en SQL; se verifica después
  en el código.
- `PortfoliosOf` tampoco filtra por `business_id`.
- Un cliente web puede pedir una sesión `MOBILE` de 90 días; el personal debería tener siempre la
  política de 30 min / 12 h.
- `ResetPassword` calcula el hash Argon2 antes de validar el token.
- La política de contraseñas usa una lista de unas 70 prohibidas; conviene una lista grande.
- No hay espera por destinatario para los reenvíos de verificación y recuperación (inundar un
  buzón).
- La tabla de límites, cuando se llena, borra una entrada al azar.
- La huella `email_fp` de la auditoría es SHA-256 sin clave.
- `TRUSTED_PROXIES` no es obligatorio en QA y producción.
- `CORS_ALLOWED_ORIGINS` de QA no incluye el portal clínico.

## 4. Verificado como correcto

- **Sesiones:**
  - tokens de 32 bytes aleatorios, guardados como SHA-256;
  - un token nuevo en cada login;
  - expiración por inactividad y absoluta, aplicada en SQL;
  - cerrar sesión, cerrar todas, y revocación al cambiar o recuperar la contraseña.
- **Enumeración:** login con hash ficticio para correos desconocidos, y registro, recuperación y
  reenvío con 202 siempre.
- **Cookies y CSRF:** `__Host-`, HttpOnly, Secure, SameSite=Lax, y Origin exacto en las
  peticiones con cookie.
- **Cabeceras y transporte:** HSTS de 1 año, nosniff, DENY, CSP `none`, no-referrer; TLS 1.0 y
  1.1 rechazados; HTTP→HTTPS con 308; sin cabecera `Server`.
- **Cuerpos:** límites (1 MiB en la API, 2 MB en Caddy), `DisallowUnknownFields` y errores sin
  detalles internos.
- **IP real:** solo desde Caddy, y Caddy sobrescribe `X-Forwarded-For`.
- **Aislamiento entre negocios:** todas las consultas de datos de negocio filtran por
  `business_id` (con las excepciones de §3.5, protegidas en el código); otro negocio responde 404.
- **Permisos por rol:** verificados en cada ruta. El personal solo actúa sobre lo suyo donde
  corresponde, y el administrador solo se otorga por línea de comandos.
- **Reservas:**
  - bloqueo por profesional y restricción de exclusión `appointments_no_overlap`, confirmados con
    k6 (C1): cero dobles reservas;
  - idempotencia por usuario y clave.
- **Enlaces de los correos:** 32 bytes, guardados como SHA-256, de un solo uso y con vencimiento;
  GET no cambia nada.
- **Webhooks:**
  - WhatsApp: HMAC sobre el cuerpo crudo, comparación en tiempo constante, sin registrar el
    cuerpo;
  - Wompi: checksum en tiempo constante, monto y moneda verificados, eventos deduplicados.
- **Pagos:** solo la dueña paga o gestiona el método; los datos de la tarjeta nunca llegan al
  servidor.
- **Logs:** teléfonos enmascarados y secretos redactados por clave.

## 5. Recomendación antes de producción

1. **Corregir S1**: es dinero real con Wompi.
2. **Decidir y corregir S2**: toca la historia clínica.
3. **Corregir S3, S4 y S5**: son cambios pequeños.
4. **S8:** confirmarlo con el frontend.
5. El resto, después del lanzamiento o junto con el bloque B.

## 6. Correcciones (2026-12-12, aprobadas por el usuario)

- **S1 — el crédito se cuenta de nuevo al aprobar** (`domain/billing.go`, `ApplyPayment`).
  - Si el crédito con el que contaba el checkout ya no existe (se gastó en otro pago o la parte
    no usada del periodo se fue agotando), el pago cubre menos que el precio. Entonces el nuevo
    periodo dura solo la parte cubierta (monto pagado más crédito disponible), y su valor base
    para un cambio posterior es lo pagado.
  - La auditoría `subscription.paid` registra el faltante (`shortfall`).
  - Dos checkouts pendientes del mismo crédito, ambos pagados, conservan el valor: lo que el
    negocio tiene (periodo más crédito) es lo que pagó.
  - No se agregó el vencimiento del enlace de Wompi (`expiration-time`): exige incluirlo en la
    firma y no está probado en el sandbox. Es una mejora opcional.
- **S3 — tope de citas activas** (`scheduling/application/booking.go`).
  - Una cuenta tiene como máximo **10 citas pendientes o confirmadas futuras por negocio y 30 en
    total** reservadas desde la app; más → 409 `ACTIVE_APPOINTMENTS_LIMIT`.
  - Las citas que agenda el personal no cuentan para el tope.
  - El conteo corre bajo un bloqueo por cliente (`pg_advisory_xact_lock`), tomado antes del de la
    agenda, para que el tope se cumpla también con peticiones simultáneas.
- **S4 — límite por dueño** al buscar cuentas por correo para agregarlas
  (`POST …/members` y `POST …/professionals`, compartido): **20 de una vez y luego 30 por
  hora**; más → 429 `RATE_LIMITED`. El administrador de la plataforma queda exento. La invitación
  que la persona acepta (consentimiento) queda pendiente.
- **S5 — imágenes.**
  - Se decodifica **una imagen a la vez**.
  - Se estima la memoria según el tipo de imagen (1 a 8 bytes por píxel) con un tope de 96 MB.
    Una foto de 24 MP de celular sigue entrando, y una PNG de 16 bits se limita a 12 MP.
  - No se bajó el máximo de 24 MP para no rechazar fotos normales de celulares actuales.

