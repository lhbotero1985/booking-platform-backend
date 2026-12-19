# ADR-0043: Fidelización de clientes con tarjeta de sellos (módulo `loyalty`)

- **Estado:** Aceptado (2026-12-19, decisiones D1–D6 del usuario; `docs/plan/loyalty-plan.md`). FID-1
  construida el mismo día.
- **Relacionado:** ADR-0042 (lo que incluye cada plan), ADR-0009 (WhatsApp), ADR-0039 (asistente).

## Contexto

Los negocios quieren premiar a sus clientes frecuentes: «por cada N servicios, uno gratis». El
cliente debe ver cuánto lleva en cada negocio. Hoy una cita guarda su cliente (`customers`, ficha
por negocio) y su precio, y solo el profesional o el negocio la marca como `COMPLETED`.

## Decisión

1. **Módulo nuevo `loyalty`** (dominio → aplicación → infraestructura/interfaces), con su paquete
   `contract`. `scheduling` lo llama a través del contrato, enlazado con un setter como
   `subscriptions`, y **en la misma transacción** de la cita (`db.ContextWithTx`): completar,
   cancelar, `NO_SHOW` y reservar con canje no pueden quedar a medias.
2. **Un programa por negocio**, disponible en todos los planes, incluido Booka Gratis (D1): N sellos
   de 2 a 50, servicios que suman y servicios que se piden gratis (todos o una lista), activo o en
   pausa.
3. **El sello nace solo de una cita `COMPLETED`** (D2), una vez por cita (índice único por
   `appointment_id`); la cita gratis no suma. El sistema no completa citas por su cuenta; un aviso
   diario al profesional lista sus citas terminadas sin cerrar (D6).
4. **Sellos y premios no vencen** (D3); al llegar a N se crea un premio y la tarjeta vuelve a
   empezar; los premios se acumulan.
5. **Canje al reservar:** la cita queda con precio 0 y el premio `RESERVED` para ella (bloqueo de
   fila, un premio por cita); `COMPLETED` lo pasa a `REDEEMED`; cancelar o `NO_SHOW` lo devuelve a
   `AVAILABLE` (D4).
6. **Avisos:** premio ganado por correo y WhatsApp (D5); WhatsApp consume el tope del plan y, si el
   plan no lo incluye o está agotado, sale solo por correo.
7. **Aislamiento:** todas las tablas llevan `business_id` y toda consulta filtra por él; el cliente
   ve sus tarjetas de todos los negocios solo a través de las fichas enlazadas a su cuenta.

## Consecuencias

- Completar, cancelar, `NO_SHOW` y reservar tocan una tabla más dentro de su transacción (costo
  bajo; índices por negocio y cliente).
- El valor del programa depende de que las citas se cierren; el aviso diario lo mitiga.
- Un cliente que cambia de celular queda con dos fichas y dos tarjetas en el mismo negocio; unir
  fichas queda fuera de alcance.
- No se crean descuentos parciales, puntos ni varios programas por negocio; se podrán agregar sobre
  este modelo si se piden.
