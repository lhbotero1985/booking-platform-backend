# Siguiente tarea

## Última tarea completada
Fase 11B, tarea 11B.2 — Pago de planes con pasarela simulada (2026-11-28, ADR-0024), en
`feature/payments-simulated` con commit y push. Falta autorizar: PR, merge, despliegue y E2E en QA.
**Para el frontend:** página de planes con «Pagar» (`POST /business/{id}/subscription/checkout` →
redirigir a `checkoutUrl`), página `/pagos/resultado?businessId=&paymentId=` que consulta el pago,
y mostrar período, fecha de renovación, saldo y tarjeta en `GET /business/{id}`.

**Siguiente (requiere autorización):** 11B.3 — cobro automático con la tarjeta al vencer el
período, `PAST_DUE` con reintentos, avisos por correo, vencimiento y retención de 30 días.

Anterior: Fase 11B, tarea 11B.1 — Planes, una demo por cuenta y límite de profesionales (ADR-0023), en
`qa` (PR #89) y validada en QA: E2E 280/280.

Anterior: Tipos de negocio y filtro de la búsqueda (2026-11-28, ADR-0022), en `qa` (PR #86) y validados en
QA: E2E 275/275. **El frontend debe enviar
`types` al crear un negocio** (ahora obligatorio), mostrar `types` y usar `GET /business-types`
para el selector y el filtro `type` de la búsqueda.

Anterior: Reseñas y calificaciones de negocios y profesionales (2026-11-28, ADR-0021), en `qa` (PR #84) y
validadas en QA: E2E 266/266. El frontend debe crear la página para calificar (recibe
`?appointmentId=`), mostrar `rating` en la página pública, la búsqueda y el catálogo, y la lista de
reseñas. `APPOINTMENT_REVIEW_URL` ya apunta en QA a `/citas/calificar` y el texto del correo está
aprobado (P45 resuelta).

Anterior: Imágenes del negocio (logo, portada) y portafolio de los profesionales (2026-11-27), en `qa`
(PR #82, 2026-11-28) y validadas en QA: E2E 257/257. El frontend puede usar `logoUrl`, `coverUrl`,
el portafolio y las subidas `multipart/form-data` (campo `image`). Antes de PROD: P44 (respaldo
del volumen `media` o Spaces).

Anterior: P-11 y P-12 — Más negocios por dueño y estadísticas (2026-11-27), en `qa` (PR #80) y validadas
en QA: E2E 248/248. El frontend debe enviar `Idempotency-Key` en «Crear otro negocio», explicar
`OWNED_BUSINESS_LIMIT` y registrar P-11 y P-12 como implementadas en su documento.

Anterior: Operación QA (2026-11-27): botón «Reagendar» de los correos hacia
`https://booka-app-qa.duckdns.org/citas/reagendar`, en `qa` (PR #78) y validado en QA (E2E 239
PASS, 0 fallos, con `RESCHEDULE_URL`).

Anterior: P-9 y P-10 — Horas libres del personal y citas de un cliente (2026-11-26), en `qa` (PR #76) y
validadas en QA: E2E 241/241 (con `APP_URL=https://booka-app-qa.duckdns.org`).

Anterior: P-6 — Correos de identidad con la marca Booka (2026-11-26), en `qa` (PR #73) y validada en
Mailpit de QA. Fase 7 aprobada por el usuario (2026-11-25).

## Flujo de ramas (ADR-0017)

`feature/*` (nace de `qa`) → PR → `qa` → despliegue automático a QA → validación. `qa` → `main`
solo al pasar a producción.

## Próxima tarea

El usuario se dedica al frontend (otro agente). En el backend no hay tarea autorizada:
1. **No iniciar otra fase sin aprobación explícita.** Candidata de backend: Fase 11B
   (suscripciones y pagos, aprobada en alcance el 2026-11-24, sin iniciar).
2. Atender lo que el frontend necesite del contrato de la API (fuente: `booking-platform-frontend/docs/BACKEND_CONTRACT_PROPOSALS.md`, solo lectura;
   seguimiento en `docs/plan/frontend-contract-proposals.md`).
3. Cuando Meta apruebe las plantillas: prueba real de mensajes y botones de WhatsApp; plantilla
   nueva con "especialista" (P42).
