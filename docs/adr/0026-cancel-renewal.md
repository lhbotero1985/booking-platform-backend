# ADR-0026: Cancelar la renovación automática y quitar la tarjeta

- Estado: Aceptado (pedido del usuario, 2026-11-28: propuesta P-15 del frontend) · Fecha: 2026-11-28
- Fase 11B. Completa ADR-0024 (pagos) y ADR-0025 (renovación y retención).

## Contexto
Con la 11B.3 el plan se renueva solo con la tarjeta guardada, pero el dueño no tenía cómo
**cancelar la renovación** ni **quitar la tarjeta**. La Ley 1480 de 2011 (Estatuto del Consumidor)
y la revisión legal pendiente (L-2 del frontend) probablemente lo exijan, y es una pregunta
frecuente. La propuesta P-15 del frontend define los endpoints.

## Decisión

### Operaciones (solo el OWNER; 204 sin cuerpo, el estado nuevo en `GET /business/{id}`)
| Operación | Efecto |
|---|---|
| `POST /business/{id}/subscription/cancel` | En un período pagado (`ACTIVE`): `cancelAtPeriodEnd = true`; el plan sigue hasta `periodEnd` y no se vuelve a cobrar. En `PAST_DUE` (el período ya terminó): **vence ya** (`EXPIRED`), sin más reintentos. Sin renovación (demo, pendiente de pago, vencida, cortesía sin período) → 409 `NOT_RENEWING`. Repetirla no cambia nada. |
| `POST /business/{id}/subscription/resume` | Deshace la cancelación mientras el período siga vigente; necesita la tarjeta (409 `PAYMENT_METHOD_REQUIRED`); período terminado o no `ACTIVE` → 409 `NOT_RESUMABLE` (se paga un plan). Sin cancelación no cambia nada. |
| `DELETE /business/{id}/subscription/payment-method` | Borra el token y la etiqueta de la tarjeta y cancela la renovación como `cancel`. Sin tarjeta no cambia nada. |

`SubscriptionSummary.cancelAtPeriodEnd` (boolean) permite mostrar «Tu plan termina el …; no se
renovará».

### Al terminar el período
El job `subscriptions.billing` ve el período vencido, **no cobra** y pasa la suscripción a
`EXPIRED` con `expired_at = period_end`; siguen el aviso de vencimiento, el aviso de borrado y la
retención de 30 días del ADR-0025. Se reutiliza `EXPIRED` (no `CANCELED`) para que el frontend y
la retención traten igual un plan que terminó.

### Volver a pagar
Un pago **con tarjeta** por la pasarela (checkout de un plan) quita la cancelación: el dueño sigue.
Un cambio de plan pagado por completo con el saldo a favor **no** la quita (no guarda tarjeta y la
renovación fallaría), y una renovación que ya estaba en curso al cancelar tampoco.

### Registro y aviso
Auditoría: `subscription.renewal_canceled`, `subscription.renewal_resumed`,
`subscription.payment_method_removed` y, al terminar, `subscription.expired` con
`reason=renewal_canceled`. Los OWNER reciben un correo de confirmación («Cancelaste la renovación
de …; tu plan sigue activo hasta el …»), útil como constancia para el consumidor.

## Consecuencias
- Migración 00036: `subscriptions.cancel_at_period_end boolean NOT NULL DEFAULT false`.
- Riesgo aceptado: si el dueño cancela mientras un cobro de renovación ya está en curso (segundos,
  dentro de la reserva de una hora), ese cobro puede aprobarse; el período nuevo conserva la
  cancelación y termina sin otro cobro. Los reembolsos quedan para la pasarela real (P47).
- No hay reembolso del tiempo no usado al cancelar: el plan se usa hasta el fin del período
  (confirmado por el usuario, P49, 2026-11-28).
