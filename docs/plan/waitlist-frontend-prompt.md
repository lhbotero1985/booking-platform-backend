# Prompt para el frontend: lista de espera (fase LE, LE-FE)

Para pegar en la sesión del repositorio `booking-platform-frontend`. Cubre lo que el backend dejó
listo en LE-1 a LE-6 (ADR-0044), en el PR de `feature/waitlist` a `qa`. Va organizado por app:
`business-web` (portal del negocio, portal web del cliente y página pública),
`specialist-mobile` (app del personal: dueño y profesionales) y `customer-mobile` (app del
cliente).

```text
Tarea: implementar la lista de espera ("avísame si se libera un horario ese día") en todas las apps del
monorepo, contra el backend terminado (QA: https://booking-platform-col.duckdns.org, cuando el PR de
feature/waitlist esté desplegado).

Fuentes (léelas completas antes de empezar):
- ../booking-platform-backend/docs/plan/waitlist-plan.md (decisiones D1–D9 y fases) y
  ../booking-platform-backend/docs/adr/0044-waitlist.md.
- ../booking-platform-backend/api/openapi.yaml, tag Waitlist:
  POST/GET /api/v1/me/waitlist, DELETE /api/v1/me/waitlist/{entryId},
  GET (con ?date=AAAA-MM-DD) y POST /api/v1/business/{businessId}/waitlist,
  DELETE /api/v1/business/{businessId}/waitlist/{entryId},
  GET /api/v1/business/{businessId}/waitlist/metrics;
  esquemas WaitlistWindow, WaitlistRequest, WaitlistEntry, WaitlistEntries y WaitlistMetrics.
  Problem.conflicts ahora es oneOf: el conflicto de agenda de siempre o {professionalId, startAt} (las horas
  libres de WAITLIST_SLOTS_AVAILABLE).
- Genera los tipos desde el OpenAPI y pon el cliente de estos endpoints en el paquete compartido (packages/).

Reglas que toda interfaz debe respetar:
- Disponible en todos los planes (también Booka Gratis).
- La anotación es: servicio, profesional o "Cualquiera" (professionalId null), un día y una franja:
  Mañana (antes de 12:00), Tarde (12:00–18:00), Noche (desde 18:00) o Todo el día (MORNING, AFTERNOON,
  EVENING, ALL_DAY). Vence al terminar ese día. Máximo 3 anotaciones activas por cliente y negocio.
- Solo se puede anotar si ese día no hay horas libres que le sirvan: si las hay, el backend responde 409
  WAITLIST_SLOTS_AVAILABLE con `conflicts` = [{professionalId, startAt}]: muéstralas para que reserve una
  ("Hay horarios libres ese día") en lugar de anotarse.
- No es una reserva: cuando se libera una hora (cancelación, cambio de hora o de profesional) se avisa por
  correo y WhatsApp a hasta 3 personas de la lista y gana quien reserve primero; a los 30 minutos, a las 3
  siguientes. Dilo así en la interfaz ("Te avisamos si se libera un horario; no es una cita").
- Reservar cualquier cita de ese servicio dentro de la franja cierra la anotación como BOOKED.
- Errores: 409 WAITLIST_LIMIT ("Ya tienes 3 listas de espera en este negocio"), 409 WAITLIST_DUPLICATE
  ("Ya estás en esta lista"), 409 WAITLIST_ENTRY_NOT_ACTIVE (al quitar una que ya terminó), 422
  PHONE_REQUIRED (pedir el celular con PUT /api/v1/me/phone y reintentar), 400 con errors[] (REQUIRED,
  INVALID, DATE_OUT_OF_RANGE en date o window), 404.
- Permisos (los aplica el backend; la interfaz solo oculta lo que no corresponde): el personal (OWNER y
  PROFESSIONAL) ve la lista del día, anota a un cliente del negocio y quita anotaciones; solo OWNER ve las
  cifras (403 para los demás). El cliente: las suyas.
- Diálogos propios (no window.confirm ni alertas nativas genéricas) y textos en español de Colombia.

A. Enlace del aviso (business-web · página pública /{slug})
 1. El correo y el WhatsApp del aviso llevan a PUBLIC_APP_URL/{slug}?date=AAAA-MM-DD&professionalId=…&serviceId=…
    Al abrir la página con esos parámetros, deja elegidos el servicio, el profesional y el día, y muestra
    las horas libres de ese día para reservar en un paso. Si la hora ya se ocupó, muestra las demás del día
    y la opción de volver a anotarse.

B. business-web · Página pública y portal web del cliente
 1. En el selector de horas, cuando el día elegido no tiene horas (o ninguna en la franja que busca), botón
    "Avísame si se libera un horario": diálogo con profesional (el elegido o "Cualquiera"), franja y
    confirmación. Sin sesión: pide iniciar sesión y vuelve al mismo paso.
 2. "Mis listas de espera" en el portal del cliente: GET /api/v1/me/waitlist (solo activas), con negocio,
    servicio, profesional o "Cualquiera", día y franja, y el botón "Salir de la lista"
    (DELETE /api/v1/me/waitlist/{entryId}).

C. business-web · Portal del negocio (/b/[businessId])
 1. En la agenda del día: "Lista de espera (N)" con GET ...?date=; cada anotación muestra cliente (nombre y
    teléfono), servicio, profesional o "Cualquiera", franja, origen (Cliente, Negocio, Asistente) y estado.
 2. "Anotar cliente": elegir un cliente del negocio (customerId, obligatorio), servicio, profesional, día y
    franja (POST /api/v1/business/{businessId}/waitlist). Mismo 409 WAITLIST_SLOTS_AVAILABLE: ofrecer
    agendar en una de esas horas.
 3. Quitar una anotación (DELETE) con confirmación.
 4. Cifras (solo OWNER, en la sección de reportes): anotaciones, activas, avisadas, reservadas, reservadas
    después del aviso ("horas recuperadas"), vencidas y canceladas (GET .../waitlist/metrics; el JSON usa
    "cancelled").

D. specialist-mobile
 1. La lista de espera del día en la agenda (como C.1), anotar un cliente (C.2) y quitar (C.3).
 2. Cifras solo para OWNER (C.4).

E. customer-mobile
 1. Como B.1 en el flujo de reservar, y "Mis listas de espera" (B.2) en el perfil.
 2. Deep link del aviso: el mismo de A (si la app abre los enlaces de la página pública).

Criterios de aceptación:
- Anotarse en un día sin horas libres y verla en "Mis listas de espera"; en un día con horas, ver las horas
  que devuelve el 409 y poder reservar una.
- El personal ve la anotación en la agenda del día, anota a un cliente y la quita; un PROFESSIONAL no ve
  las cifras.
- Abrir el enlace del aviso deja elegidos servicio, profesional y día.
- Tipos generados desde el OpenAPI; pruebas de los componentes nuevos; sin textos en inglés.
```
