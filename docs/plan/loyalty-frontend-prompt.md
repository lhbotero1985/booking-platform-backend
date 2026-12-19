# Prompt para el frontend: tarjeta de sellos (fidelización, FID-FE)

Para pegar en la sesión del repositorio `booking-platform-frontend`. Cubre lo que el backend dejó
listo en FID-1 a FID-7 (ADR-0043), ya desplegado en QA (PR #178, 2026-12-19). Va organizado por
app: `business-web` (portal del negocio, portal web del cliente y página pública),
`specialist-mobile` (app del personal: dueño y profesionales), `customer-mobile` (app del cliente)
y `admin-web` (panel de Booka).

```text
Tarea: implementar la tarjeta de sellos de fidelización ("cada N servicios, 1 gratis") en todas las apps del
monorepo, contra el backend ya terminado y desplegado en QA (https://booking-platform-col.duckdns.org).

Fuentes (léelas completas antes de empezar):
- ../booking-platform-backend/docs/plan/loyalty-plan.md (reglas D1–D6 y fases) y
  ../booking-platform-backend/docs/adr/0043-loyalty-stamp-card.md.
- ../booking-platform-backend/api/openapi.yaml, tag Loyalty: getLoyaltyProgram, putLoyaltyProgram,
  getMyLoyaltyCards, getPublicLoyaltyProgram, getCustomerLoyaltyCard, adjustCustomerLoyaltyStamps y la ruta
  GET /api/v1/business/{businessId}/loyalty/metrics; esquemas LoyaltyProgram, LoyaltyProgramRequest,
  MyLoyaltyCard, CustomerLoyaltyCard, LoyaltyMovement, LoyaltyAdjustmentRequest, PublicLoyaltyProgram y
  LoyaltyMetrics. Además `useLoyaltyReward` en POST /api/v1/appointments y en
  POST /api/v1/business/{businessId}/appointments, y `loyaltyReward` en Appointment, AgendaItem,
  StaffAppointment y MyAppointment.
- Genera los tipos desde el OpenAPI y pon el cliente de estos endpoints en el paquete compartido (packages/),
  para que business-web, specialist-mobile y customer-mobile usen el mismo código.

Reglas que toda interfaz debe respetar:
- Disponible en todos los planes (también Booka Gratis). Un sello por cita COMPLETADA; los sellos y los premios
  no vencen.
- La cita gratis cuesta 0 (priceMinor 0, loyaltyReward true, listPriceMinor = precio del servicio). Muestra el
  precio tachado con la etiqueta "Gratis por fidelización". No suma sello.
- Si la cita gratis se cancela o el cliente no asiste, el premio vuelve a estar disponible.
- Programa pausado (active=false): no suma sellos nuevos, pero los premios ganados se pueden usar.
- Permisos (los aplica el backend; la interfaz solo oculta lo que no corresponde):
  OWNER: todo. PROFESSIONAL: ve el programa, la tarjeta del cliente y la etiqueta en sus citas, y reserva con
  premio en SU propia agenda; NO edita el programa, NO ajusta sellos y NO ve las cifras (403).
  Cliente: sus tarjetas y reservar con su premio. Sin sesión: solo el programa público.
- Diálogos propios (no window.confirm ni alertas nativas genéricas) y textos en español de Colombia.

A. business-web · Portal del negocio (/b/[businessId])
 1. Configuración "Fidelización" (menú del negocio; editar solo OWNER, el resto lee):
    - GET .../loyalty-program → { program: null | LoyaltyProgram }. Sin programa: explicación y botón
      "Crear programa" (solo OWNER).
    - Formulario: sellos necesarios (2–50), interruptor "Activo", "Servicios que suman sello" y "Servicios que se
      pueden pedir gratis", cada uno con la opción "Todos los servicios" (envía null) o una lista (máximo 50).
    - PUT .../loyalty-program con TODOS los campos. Errores de campo (400): REQUIRED, INVALID_STAMPS_REQUIRED,
      INVALID_SERVICES, SERVICE_NOT_FOUND; muéstralos junto a cada campo.
    - Aviso al bajar el número de sellos: "Los clientes que ya tengan ese número de sellos reciben su premio
      al guardar."
 2. Cifras del programa (solo OWNER, en la misma pantalla):
    - GET /api/v1/business/{businessId}/loyalty/metrics → rewardsEarned, rewardsAvailable, rewardsReserved,
      rewardsRedeemed, appointmentStamps, customersWithStamps, returningCustomers (totales desde que existe el
      programa; ceros sin programa).
    - Tarjetas: "Premios ganados" (desglose disponibles / apartados / usados), "Clientes con sellos",
      "Clientes que volvieron" (vinieron otra vez después de su primer sello) y "Sellos entregados".
 3. Tarjeta en la ficha del cliente:
    - GET .../customers/{customerId}/loyalty → CustomerLoyaltyCard: "S de N sellos", premios disponibles,
      apartados y usados, e historial (máx. 20): "+1 · cita del <fecha>" con appointmentId; "+1/−1 · <motivo>"
      si es ajuste a mano. Sin programa (program null): "Este negocio no tiene programa de fidelización" y
      enlace a la configuración (solo OWNER).
    - Solo OWNER: "Sumar sello" / "Quitar sello" con modal y motivo obligatorio (3–200 caracteres) →
      POST .../loyalty/adjustments { delta: 1 | -1, reason }; responde la tarjeta actualizada. Errores: 400
      INVALID_DELTA / INVALID_REASON, 409 LOYALTY_PROGRAM_NOT_FOUND, 409 LOYALTY_NO_STAMPS ("No hay sellos en la
      tarjeta en curso; un premio ganado no se quita").
 4. Agenda (reserva manual) y detalle de la cita:
    - En la reserva manual, si el cliente elegido tiene availableRewards > 0 (lee su tarjeta), casilla
      "Usar servicio gratis (N disponibles)" → useLoyaltyReward: true.
    - 409 LOYALTY_REWARD_UNAVAILABLE: "El cliente no tiene premios disponibles."
      409 LOYALTY_SERVICE_NOT_ELIGIBLE: "Este servicio no se puede pedir gratis."
    - En la agenda y el detalle, las citas con loyaltyReward true llevan la etiqueta "Gratis por fidelización".
    - En la lista de mensajes de una cita aparece el tipo LOYALTY_REWARD_EARNED: muéstralo como
      "Premio de fidelización".

B. business-web · Página pública del negocio (/[slug])
 5. GET /api/v1/businesses/{slug}/loyalty-program (sin sesión) → { program: null | PublicLoyaltyProgram }.
    Con programa: bloque "Tarjeta de sellos: cada {stampsRequired} servicios, 1 gratis", con los servicios que
    suman (earnServices) y los que se pueden pedir gratis (rewardServices). Sin programa: no muestres nada.
 6. Esta página es el destino del botón "Reservar mi servicio gratis" del correo y del WhatsApp del premio
    (PUBLIC_APP_URL/{slug}). Con el cliente con sesión y premio en ese negocio, la reserva ofrece la casilla
    "Usar mi servicio gratis" (igual que el punto 9). Sin sesión, al reservar pide iniciar sesión y vuelve a
    la misma reserva.

C. business-web · Portal web del cliente (/cliente)
 7. Sección "Mis sellos" con el mismo contenido que el punto 8 (misma fuente de datos y textos que la app).
    En "Mis citas", las citas gratis llevan la etiqueta "Gratis por fidelización" y el precio tachado.

D. customer-mobile · App del cliente
 8. "Mis sellos":
    - GET /api/v1/me/loyalty → { cards: MyLoyaltyCard[] } (vacía sin tarjetas). Por negocio: nombre (enlace a
      su página con business.slug), barra o círculos "S de N", premios disponibles y apartados, y los servicios
      que puede pedir gratis (rewardServices). Si active es false: "El negocio pausó su programa; tus premios
      siguen disponibles." Estado vacío: "Cuando un negocio con tarjeta de sellos complete tus citas, verás tu
      progreso aquí."
    - Botón "Reservar gratis" por tarjeta con availableRewards > 0: abre la reserva del negocio con el servicio
      limitado a rewardServices y la casilla ya marcada.
    - En la página del negocio dentro de la app, el bloque del programa público (punto 5).
 9. Reserva:
    - Si el cliente tiene premios en ese negocio y el servicio elegido está en rewardServices, casilla "Usar mi
      servicio gratis" → useLoyaltyReward: true en POST /api/v1/appointments. Errores 409 como en el punto 4
      (textos para el cliente). La confirmación muestra el precio tachado y "Gratis".
    - Idempotencia: el mismo Idempotency-Key con otro valor de useLoyaltyReward es 422
      IDEMPOTENCY_KEY_REUSED; genera una llave nueva si el cliente cambia la casilla.
    - "Mis citas" y el detalle: etiqueta "Gratis por fidelización" y precio tachado.

E. specialist-mobile · App del personal (dueño y profesionales)
10. Agenda y detalle de la cita: etiqueta "Gratis por fidelización" en las citas con loyaltyReward true. Al
    completar una cita no hay nada nuevo que pedir (el sello lo pone el backend).
11. Ficha del cliente: su tarjeta como en el punto 3 (lectura para todos; ajustes solo OWNER).
12. Reserva manual: casilla "Usar servicio gratis" como en el punto 4 (el PROFESSIONAL solo en su agenda).
13. Solo OWNER (menú del negocio): configuración del programa (punto 1) y cifras (punto 2). Para el
    PROFESSIONAL no muestres esas entradas.

F. admin-web · Panel de Booka
14. Sin cambios: el backend no expone fidelización al administrador de la plataforma y el programa está en
    todos los planes. No agregues nada en "planes" ni en "negocios".

Lo que no requiere pantalla nueva:
- Aviso del premio (FID-5): al completar la tarjeta, el cliente recibe por correo y WhatsApp «¡Ganaste un
  servicio gratis en {negocio}!» con el botón hacia PUBLIC_APP_URL/{slug} (punto 6).
- Asistente de WhatsApp (FID-6): ya explica el programa, consulta la tarjeta y agenda el servicio gratis.
- Aviso diario al personal de citas sin cerrar (FID-2): es un correo del backend.

Pruebas: unitarias de los componentes, permisos por rol (OWNER / PROFESSIONAL / cliente) y manejo de errores
(400/409/422) en cada app; y de punta a punta en QA: crear programa con N=2 (business-web), completar dos
citas (specialist-mobile), ver "1 premio" en customer-mobile y en /cliente, reservar gratis desde el enlace del
correo, cancelar y ver el premio de vuelta, y revisar las cifras del dueño.
```
