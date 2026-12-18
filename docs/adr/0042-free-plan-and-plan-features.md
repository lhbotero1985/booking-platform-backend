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

## Consecuencias

- PG-B1 (esta decisión en datos y API) y PG-B5 (`poweredByBooka` en `GET /businesses/{slug}`)
  quedan hechos; siguen PG-B4 (sin WhatsApp y asistente según el plan), PG-B2 (tope de citas en
  línea), PG-B3 (bajar a Gratis), PG-B6 (inactividad).
- El `PATCH` de un plan pago con precio 0 se rechaza (`INVALID_PRICE`), ahora tras leer el plan.
- Textos legales (términos y política) se ajustan antes de PROD (lote PG5 del frontend).
