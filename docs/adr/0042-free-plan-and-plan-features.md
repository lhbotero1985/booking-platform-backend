# ADR-0042: Plan Booka Gratis y lo que incluye cada plan

- **Estado:** Aceptado (2026-12-18, decisiones B1–B5 del usuario; `docs/plan/free-plan.md`).
- **Modifica:** ADR-0023 (planes) y ADR-0025 (vencimiento y borrado). **Relacionado:** ADR-0039
  (asistente), ADR-0009 (WhatsApp).

## Contexto

Hasta ahora un plan solo limitaba profesionales y precio; un negocio sin demo ni pago vigente
quedaba oculto y se borraba 30 días después (ADR-0025). Se quiere un plan gratuito permanente
que retenga negocios pequeños y lleve la marca de Booka.

## Decisión

1. Cada plan dice lo que incluye: `monthly_appointments` (citas en línea al mes, nulo =
   ilimitadas; las manuales no cuentan, B1), `whatsapp_notifications`, `assistant_conversations`
   (al mes; una por cliente cada 24 horas, B3; 0 = sin asistente) y `powered_by_booka`. Los edita
   el administrador. La demo (sin plan) incluye todo, con 30 conversaciones del asistente.
2. Plan `gratis` ("Booka Gratis"): 1 profesional, 50 citas en línea, sin WhatsApp (solo correo),
   sin asistente, "Hecho con Booka" en la página pública. Es el único con precios 0 (la base lo
   exige: ambos 0 o ambos en los rangos pagos).
3. Gratis no se compra ni lo asigna el administrador (409 `PLAN_NOT_PURCHASABLE`): un negocio
   llega a él cuando vence su demo o su plan pago, y el segundo negocio de un dueño empieza en él
   (PG-B3), en lugar de quedar oculto y borrarse a los 30 días. Los negocios ya vencidos o
   pendientes pasan a Gratis con una tarea única **solo en PROD** (B2).
4. El asistente de un negocio Gratis guarda silencio ante los mensajes (B4); en los planes pagos
   deja de responder al llegar a su tope de conversaciones hasta el mes siguiente (B3).
5. Inactividad (B5): aviso al dueño a los 6 meses sin acceso de sus miembros; a los 12 el negocio
   se archiva y se recupera cuando un miembro entra.

## Actualización 2026-12-18 (topes aprobados, PG-B2 a PG-B6)

El usuario aprobó topes por **mensajes** en lugar de conversaciones («sí, apruebo esos topes»):

| Plan | Mensajes del asistente al mes | Avisos de WhatsApp al mes | Citas en línea al mes |
|---|---|---|---|
| Solo | 250 | 500 | ilimitadas |
| Pro | 400 | 1.200 | ilimitadas |
| Premium | 550 | 2.000 | ilimitadas |
| Gratis | 0 | 0 | 50 |

- Columnas reales: `whatsapp_messages` y `assistant_messages` (00066), no `*_conversations`. Una
  nota de voz cuenta un mensaje por cada 30 segundos empezados. Al llegar al tope el asistente
  responde una vez al cliente que el negocio lo atenderá directamente y avisa una vez al dueño
  (00067). Sin plan (demo) no hay topes.
- Tope de citas en línea (PG-B2): se cuenta en la zona del negocio dentro de la transacción de la
  reserva con un bloqueo por negocio (00068); 409 `PLAN_APPOINTMENT_LIMIT`.
- Bajar a Gratis (PG-B3): el fin de la demo, una renovación fallida o un plan cancelado dejan el
  negocio `ACTIVE` en `gratis`; **no se borra nada** (desaparecen el aviso de borrado y la purga de
  los 30 días). Los profesionales que no caben pasan a `INACTIVE` (queda el perfil del dueño o,
  si no tiene, el más antiguo) sin perder sus citas. El historial de métricas registra el
  pseudoestado `FREE` (00069). Mientras un negocio del dueño (que no sea el de su demo) siga en
  Gratis, un tercero es 409 `UNPAID_BUSINESS_PENDING`. Comando único
  `api admin convert-to-free [--apply]` para PROD (B2), en seco por defecto.
- Booka Clínica no está incluida en Gratis (decisión D7 del frontend).
- Inactividad (PG-B6): `last_member_access_at`, `inactivity_notice_at`, `archived_at` en
  `subscriptions` (00070). Aviso `INACTIVE` a los 6 meses sin que un miembro entre; archivo a los
  12 (y al menos 30 días después del aviso): el negocio deja de estar `entitled` (fuera de la
  búsqueda, su página 404). Al autenticarse un miembro (como mucho una vez por hora) se limpia el
  aviso y el archivo. Los planes pagos y las demos nunca se archivan.

## Consecuencias

- PG-B1 a PG-B6 hechos en `feature/pg-b1-free-plan` (2026-12-18). ADR-0025 queda sin la purga
  por vencimiento: el único borrado que queda es el del negocio cuyo único dueño borra su cuenta
  (ADR-0029), que sigue protegiendo a los negocios con Booka Clínica.
- El `PATCH` de un plan pago con precio 0 se rechaza (`INVALID_PRICE`), ahora tras leer el plan.
- Textos legales (términos y política) se ajustan antes de PROD (lote PG5 del frontend).
