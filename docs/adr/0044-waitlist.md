# ADR-0044: Lista de espera (módulo `waitlist`)

- **Estado:** Aceptado (2026-12-19, decisiones D1–D9 del usuario; `docs/plan/waitlist-plan.md`).
- **Relacionado:** ADR-0004 (concurrencia de la reserva), ADR-0042 (planes), ADR-0043 (patrón del
  módulo `loyalty`), ADR-0009 / ADR-0037 (WhatsApp).

## Contexto

Las cancelaciones dejan horas vacías que nadie se entera de que existen. Los clientes que no
encontraron hora no tienen cómo pedir que les avisen.

## Decisión

1. **Módulo nuevo `waitlist`** (dominio → aplicación → infraestructura/interfaces) con su paquete
   `contract`. Escucha los cambios de citas de `scheduling` (`contract.EventListener`, en la
   transacción de la cita) y lee la disponibilidad a través de un puerto que implementa `internal/app`
   con el mismo motor que la página pública.
2. **Anotación** (`waitlist_entries`): cliente (cuenta o ficha del negocio), servicio, profesional o
   cualquiera, día local y franja guardada también como rango UTC; estados `ACTIVE`, `BOOKED`,
   `EXPIRED`, `CANCELLED`. Máximo 3 activas por cliente y negocio; solo si ese día no hay horas que
   le sirvan.
3. **Sin apartar horas (D1).** Un trabajo del worker por negocio (único por negocio mientras está en
   cola) recalcula las horas libres de cada anotación activa y crea **ofertas**
   (`waitlist_offers`: anotación, profesional, hora) por turnos: como máximo 3 ofertas abiertas
   (menos de 30 minutos) por negocio y día; a los 30 minutos vuelve a correr. Una anotación no
   recibe dos veces la misma hora. La reserva sigue siendo la única garantía contra la doble
   reserva (ADR-0004).
4. **Avisos por `notifications`.** `notification_messages` admite mensajes de una oferta de la lista
   (`waitlist_offer_id`) además de los de una cita; así se reusan los topes de WhatsApp por plan, las
   preferencias, la lista de números de QA, el estado de entrega y las cifras. Al enviar,
   `notifications` pregunta a `waitlist` (contrato) si la anotación sigue activa y la hora libre;
   si no, el mensaje se omite (`CHANGED`).
5. **Cierre:** reservar (cliente o personal) una hora del mismo servicio dentro de la franja marca
   la anotación `BOOKED` con la cita (cifras de horas recuperadas); al terminar el día pasa a
   `EXPIRED`; las terminadas se borran a los 30 días.
6. **Aislamiento:** todas las tablas llevan `business_id` y toda consulta filtra por él; el cliente
   ve sus anotaciones de todos los negocios solo por su cuenta.

## Consecuencias

- Cancelar, cambiar de hora o de profesional encola un trabajo más (insert en la transacción).
- El cálculo de horas por anotación usa el motor de disponibilidad: costo acotado por el máximo de
  anotaciones activas y por el debounce por negocio.
- Puede haber más avisados que horas: el aviso lo dice («el primero que reserve se la queda»).
- Sin push, el aviso llega por correo y WhatsApp.
