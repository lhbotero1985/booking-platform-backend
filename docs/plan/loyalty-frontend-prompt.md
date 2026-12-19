# Prompt para el frontend: tarjeta de sellos (fidelización, FID-FE)

Para pegar en la sesión del repositorio `booking-platform-frontend`. Cubre lo que el backend dejó
listo en FID-1 a FID-4 (ADR-0043). Los avisos al cliente (FID-5) y el asistente (FID-6) son otra
tarea.

```text
Tarea: implementar la tarjeta de sellos de fidelización ("cada N servicios, 1 gratis") en el portal del negocio
(business-web) y en la app del cliente (la que muestra "Mis citas"), contra el backend ya terminado.

Fuentes (léelas completas antes de empezar):
- ../booking-platform-backend/docs/plan/loyalty-plan.md (reglas D1–D6 y fases) y
  ../booking-platform-backend/docs/adr/0043-loyalty-stamp-card.md.
- ../booking-platform-backend/api/openapi.yaml, tag Loyalty: getLoyaltyProgram, putLoyaltyProgram,
  getMyLoyaltyCards, getPublicLoyaltyProgram, getCustomerLoyaltyCard, adjustCustomerLoyaltyStamps; esquemas
  LoyaltyProgram, LoyaltyProgramRequest, MyLoyaltyCard, CustomerLoyaltyCard, LoyaltyMovement,
  LoyaltyAdjustmentRequest, PublicLoyaltyProgram. Además `useLoyaltyReward` en POST /api/v1/appointments y en
  POST /api/v1/business/{businessId}/appointments, y `loyaltyReward` en Appointment, AgendaItem,
  StaffAppointment y MyAppointment.

Reglas que la interfaz debe respetar:
- Disponible en todos los planes. Un sello por cita COMPLETADA por el profesional; los sellos no vencen.
- La cita gratis cuesta 0 (priceMinor 0, loyaltyReward true, listPriceMinor = precio del servicio: muéstralo
  tachado con la etiqueta "Gratis por fidelización"). No suma sello.
- Si la cita gratis se cancela o el cliente no asiste, el premio vuelve a estar disponible.
- Programa pausado (active=false): no suma sellos nuevos, pero los premios ganados se pueden usar.

1. business-web · Configuración "Fidelización" (menú del negocio; editar solo OWNER, los demás miembros leen):
   - GET .../loyalty-program → { program: null | LoyaltyProgram }. Sin programa: explicación y botón "Crear programa".
   - Formulario: sellos necesarios (2–50), interruptor "Activo", "Servicios que suman sello" y "Servicios que se
     pueden pedir gratis", cada uno con la opción "Todos los servicios" (envía null) o una lista (máximo 50).
   - PUT .../loyalty-program con TODOS los campos. Errores de campo (400): REQUIRED, INVALID_STAMPS_REQUIRED,
     INVALID_SERVICES, SERVICE_NOT_FOUND; muéstralos junto a cada campo.
   - Aviso al bajar el número de sellos: "Los clientes que ya tengan ese número de sellos reciben su premio
     al guardar."

2. business-web · Tarjeta en la ficha del cliente:
   - GET .../customers/{customerId}/loyalty → CustomerLoyaltyCard. Muestra "S de N sellos", premios disponibles,
     apartados y usados, y el historial (máx. 20): "+1 · cita del <fecha>" cuando trae appointmentId;
     "+1/−1 · <motivo>" cuando es un ajuste a mano. Sin programa (program null): "Este negocio no tiene
     programa de fidelización" y enlace a la configuración (solo OWNER).
   - Solo OWNER: botones "Sumar sello" y "Quitar sello" que abren un modal propio (no window.confirm) con el
     motivo obligatorio (3–200 caracteres) → POST .../loyalty/adjustments { delta: 1 | -1, reason }. Responde la
     tarjeta actualizada. Errores: 400 INVALID_DELTA / INVALID_REASON, 409 LOYALTY_PROGRAM_NOT_FOUND,
     409 LOYALTY_NO_STAMPS ("No hay sellos en la tarjeta en curso; un premio ganado no se quita").

3. business-web · Agenda (reserva manual) y detalle de la cita:
   - En el formulario de reserva manual, cuando el cliente elegido tiene availableRewards > 0 (lee su tarjeta),
     casilla "Usar servicio gratis (N disponibles)" → useLoyaltyReward: true.
   - 409 LOYALTY_REWARD_UNAVAILABLE: "El cliente no tiene premios disponibles."
     409 LOYALTY_SERVICE_NOT_ELIGIBLE: "Este servicio no se puede pedir gratis."
   - En la agenda y el detalle, las citas con loyaltyReward true llevan la etiqueta "Gratis por fidelización".

4. App del cliente · "Mis sellos":
   - GET /api/v1/me/loyalty → { cards: MyLoyaltyCard[] } (lista vacía sin tarjetas). Por negocio: nombre (enlace a
     su página con business.slug), barra o círculos "S de N", premios disponibles, apartados, y los servicios que
     puede pedir gratis (rewardServices). Si active es false: "El negocio pausó su programa; tus premios siguen
     disponibles." Estado vacío: "Cuando un negocio con tarjeta de sellos complete tus citas, verás tu progreso aquí."
   - Botón "Reservar gratis" por tarjeta con availableRewards > 0: abre la reserva del negocio con el servicio
     limitado a rewardServices.

5. App del cliente · Reserva:
   - Si el cliente tiene premios en ese negocio y el servicio elegido está en rewardServices, casilla "Usar mi
     servicio gratis" → useLoyaltyReward: true en POST /api/v1/appointments. Errores 409 como en el punto 3
     (redacta los textos para el cliente). La confirmación muestra el precio tachado y "Gratis".
   - Ojo con la idempotencia: el mismo Idempotency-Key con otro valor de useLoyaltyReward es 422
     IDEMPOTENCY_KEY_REUSED; genera una llave nueva si el cliente cambia la casilla.

6. Página pública del negocio:
   - GET /api/v1/businesses/{slug}/loyalty-program (sin sesión) → { program: null | PublicLoyaltyProgram }.
     Con programa: bloque "Tarjeta de sellos: cada {stampsRequired} servicios, 1 gratis", con los servicios que
     suman (earnServices) y los que se pueden pedir gratis (rewardServices). Sin programa: no muestres nada.

7. Panel del negocio · Cifras de la tarjeta (solo OWNER; FID-7):
   - GET /api/v1/business/{businessId}/loyalty/metrics → LoyaltyMetrics: rewardsEarned, rewardsAvailable,
     rewardsReserved, rewardsRedeemed, appointmentStamps, customersWithStamps, returningCustomers (totales desde
     que existe el programa; ceros sin programa). Para el profesional es 403: no muestres la sección.
   - Tarjetas o fila de cifras en la pantalla del programa: "Premios ganados" (con el desglose disponibles /
     apartados / usados), "Clientes con sellos", "Clientes que volvieron" (los que vinieron otra vez después de
     su primer sello) y "Sellos entregados".

8. Lo que no requiere pantalla nueva:
   - FID-5: al completar la tarjeta, el cliente recibe por correo y WhatsApp «¡Ganaste un servicio gratis en
     {negocio}!» con el botón «Reservar mi servicio gratis» hacia PUBLIC_APP_URL/{slug}: esa página debe dejar
     reservar con el premio (punto 5) cuando el cliente inicia sesión. En la lista de mensajes de una cita
     (staff) aparece el tipo LOYALTY_REWARD_EARNED: muéstralo como «Premio de fidelización».
   - FID-6: el asistente de WhatsApp ya explica el programa, consulta la tarjeta y agenda el servicio gratis.

Pruebas: unitarias de los componentes y del manejo de errores (400/409), y una prueba de punta a punta en
QA cuando el backend esté desplegado: crear programa con N=2, completar dos citas, ver "1 premio", reservar
gratis, cancelar y ver el premio de vuelta.
```
