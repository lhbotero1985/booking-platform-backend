# booking-platform-backend

Backend (Go) de una plataforma SaaS multiempresa de reservas para barberías, salones de belleza
y negocios de servicios con cita.

> Estado: Fases 0 a 7 aprobadas y en QA (`docs/plan/roadmap.md`); Fase 8 (portal del negocio)
> en el repositorio del frontend. Detalle de cada tarea en `docs/plan/progress.md`.

## Qué hace hoy

- **Cuentas y seguridad:** registro con correo verificado, sesiones (Bearer y cookie con CSRF),
  roles por negocio (OWNER, PROFESSIONAL) y administrador de la plataforma, auditoría.
- **Planes (fase 11B, ADR-0023):** Booka Solo, Pro y Premium, mensual o anual, cobrados por
  negocio; el plan limita los profesionales activos; una demo de 7 días por cuenta; **pago con la
  pasarela** (simulada mientras se negocia Wompi o Mercado Pago, ADR-0024), con prorrateo al
  cambiar de plan; **renovación automática**, pago atrasado con 3 reintentos, avisos por correo y
  borrado de los datos a los 30 días de vencida (ADR-0025); el dueño puede **cancelar la
  renovación** o quitar la tarjeta (ADR-0026).
- **Foto de perfil del profesional:** la sube el propio profesional o el dueño y se ve en el
  catálogo público.
- **Métricas del administrador:** suscripciones, ingresos y crecimiento por día, mes o año con la
  zona horaria a elegir, negocios por estado, tipo y lugar, actividad y mensajes (ADR-0027); la
  historia de pagos y estados sobrevive a la purga.
  - También: agrupación por semana, configuración completa, primera reserva real, MRR histórico y
    CAC por canal (ADR-0028).
  - El administrador registra el gasto de adquisición y cada negocio nuevo puede decir de qué canal
    llegó.
- **Negocios:** alta autoservicio con demo de 7 días (ADR-0018; una por cuenta, ADR-0023), hasta
  negocios pagados sin límite (uno pendiente de pago a la vez, ADR-0023), ubicación por ciudad, políticas de reserva, **logo y portada**
  (ADR-0020), **tipos de negocio** (barbería, spa, uñas…; de 1 a 3 por negocio, lista que
  administra la plataforma, ADR-0022), búsqueda por ciudad, texto y tipo, y página pública.
- **Profesionales y catálogo:** horarios, descansos, ausencias, servicios con precio y duración,
  **portafolio de hasta 10 imágenes** por profesional (ADR-0020).
- **Reservas:** motor de disponibilidad, citas sin doble reserva (ADR-0004), estados,
  reprogramación con límite, agenda, citas manuales, clientes del negocio, estadísticas (P-12).
- **Reseñas (ADR-0021):** el cliente de una cita completada califica al negocio y al profesional
  (1 a 5) con comentario, hasta 30 días después; el dueño responde; solo el administrador oculta;
  promedios en la página pública, la búsqueda y el catálogo; correo de invitación al completar la
  cita.
- **Notificaciones:** WhatsApp (Meta Cloud API) y correo, recordatorios, enlaces de confirmar,
  reagendar y cancelar, preferencias y topes de WhatsApp (ADR-0019).

El contrato completo está en `api/openapi.yaml` (134 operaciones).

## Documentación

- Punto de entrada para colaboradores y Claude Code: [CLAUDE.md](CLAUDE.md)
- Arquitectura: [docs/architecture/overview.md](docs/architecture/overview.md)
- Decisiones (ADR): [docs/adr/](docs/adr/)
- Roadmap y progreso: [docs/plan/](docs/plan/)
- Política de seguridad: [SECURITY.md](SECURITY.md)

Repositorio independiente. El frontend vive en su propio repositorio (`booking-platform-frontend`)
y consume el contrato `api/openapi.yaml` de este repositorio.

## Stack

Go · PostgreSQL/PostGIS · pgx · SQLC · Goose · River · OpenAPI 3.1 · Docker · GitHub Actions ·
DigitalOcean.
