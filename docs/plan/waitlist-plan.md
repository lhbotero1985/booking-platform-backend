# Plan — Lista de espera (fase LE)

- **Estado:** aprobado por el usuario el 2026-12-19 con las recomendaciones D1–D9 («Sí, dale e
  inicia con el backend… prueba en local y cuando termines todo un solo PR a QA»).
- **ADR:** `docs/adr/0044-waitlist.md`.
- **Rama:** `feature/waitlist` (nace de `qa`); un solo PR a `qa` al terminar el backend.
- **Avance (2026-12-19):** LE-0 a LE-6 hechas en `feature/waitlist`; LE-7: prueba local en DEV ✅
  (41 comprobaciones, 0 fallos; migraciones 00078–00080 arriba, abajo y arriba). Sigue: PR a `qa`,
  prueba en QA y la plantilla `horario_disponible` en Meta (con confirmación del usuario).
  Prompt del frontend: `docs/plan/waitlist-frontend-prompt.md`.

## Objetivo

Cuando un día no tiene horas libres que le sirvan, el cliente se anota en la lista de espera de
ese día (servicio, profesional o «cualquiera», franja). Si se libera una hora que le sirve, le
llega un aviso con el enlace para reservarla. El negocio recupera horas que hoy quedan vacías.

## Decisiones (usuario, 2026-12-19)

| # | Decisión |
|---|---|
| D1 | **Por turnos, sin apartar la hora.** Se avisa a los 3 primeros de la lista a los que les sirve la hora; el primero que reserve se la queda (la reserva normal garantiza que no haya doble reserva). Si a los 30 minutos la hora sigue libre, se avisa a los 3 siguientes. |
| D2 | La anotación es: servicio, profesional o «cualquiera» (cualquiera de los que hacen el servicio), un día y una franja: mañana (antes de las 12:00), tarde (12:00–18:00), noche (desde las 18:00) o todo el día. Máximo 3 anotaciones activas por cliente y negocio. Vence al terminar ese día. |
| D3 | Solo se puede anotar si ese día no hay horas libres que le sirvan (409 `WAITLIST_SLOTS_AVAILABLE`, con las horas para que reserve). |
| D4 | Hora liberada = cancelación, cambio de hora o cambio de profesional. Solo se avisa de horas que empiezan al menos 1 hora después. Ampliar el horario o quitar un bloqueo queda para después. |
| D5 | Aviso por correo y WhatsApp (plantilla de utilidad nueva `horario_disponible`); el WhatsApp cuenta para el tope del plan. Sin WhatsApp entre las 21:00 y las 7:00 del negocio (queda para las 7:00 si la hora sigue libre). |
| D6 | Disponible en todos los planes, incluido Booka Gratis. |
| D7 | El personal ve la lista del día, anota a un cliente que llamó y quita anotaciones; el dueño ve cifras (horas recuperadas). |
| D8 | El asistente de WhatsApp ofrece anotar al cliente cuando no hay horas, con botón de confirmación. |
| D9 | Las anotaciones terminadas se borran a los 30 días; cada aviso dice cómo salir de la lista. |

## Fases

| Fase | Contenido |
|---|---|
| LE-0 | Este plan y ADR-0044. |
| LE-1 | Módulo `waitlist` (dominio, aplicación, Postgres, HTTP), migración 00078 (`waitlist_entries`, `waitlist_offers`). Cliente: anotarse, ver y quitar sus anotaciones (`/api/v1/me/waitlist`). Reglas D2/D3, aislamiento por negocio. |
| LE-2 | Detección: `scheduling` avisa de cada cancelación, cambio de hora o de profesional (en la transacción) y la lista encola un trabajo del worker por negocio. El trabajo calcula las horas libres de cada anotación activa y crea los avisos por turnos (D1). Reservar una hora que cumple la anotación la marca `BOOKED`; vencimiento y retención (D9) cada hora. |
| LE-3 | Avisos por el módulo `notifications` (tipo `WAITLIST_SLOT_AVAILABLE`, migración 00079): correo, WhatsApp (Meta: plantilla `horario_disponible`; Evolution: texto con enlace), topes del plan, preferencias del cliente, horario sin WhatsApp (D5). Al enviar se revisa que la anotación siga activa y la hora libre. |
| LE-4 | Lado del negocio: lista del día, anotar a un cliente del negocio y quitar anotaciones (`/api/v1/business/{businessId}/waitlist`). |
| LE-5 | Asistente de WhatsApp: ofrece la lista cuando no hay horas; botón para confirmar (D8). Herramienta `proponer_lista_espera` (servicio, profesional opcional, fecha, franja; nombre si el cliente es nuevo), propuesta `WAITLIST` (migración 00080) con botones «✅ Anotarme» / «No, gracias»; al aceptar se busca o crea el cliente del número y se anota con origen `ASSISTANT`. |
| LE-6 | Cifras del dueño (`/api/v1/business/{businessId}/waitlist/metrics`) y prompt del frontend por app. |
| LE-7 | Prueba local en DEV, un PR a `qa` (autorizado), prueba en QA. PROD con autorización aparte. |

## Fuera de alcance (por ahora)

- Apartar la hora para una persona (D1).
- Avisar cuando el negocio amplía su horario o quita un bloqueo (D4).
- Avisos push de las apps (no hay canal push en el backend).
