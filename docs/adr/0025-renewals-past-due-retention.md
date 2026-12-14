# ADR-0025: Renovación automática, pago atrasado, avisos y retención de 30 días

- Estado: Aceptado (decisiones del usuario, 2026-11-28) · Fecha: 2026-11-28
- Fase 11B, tarea 11B.3. Completa ADR-0018 (vencimiento y retención), ADR-0023 (planes) y
  ADR-0024 (pagos).
- Enmienda (2026-12-02, C1.5, ADR-0034): un negocio que alguna vez tuvo Booka Clínica no se avisa
  ni se borra: sus historias clínicas se conservan 15 años (P54).

## Contexto
Con la 11B.2 el dueño paga un plan y la pasarela guarda la tarjeta. Falta cobrar cada período,
qué pasa si el cobro falla, avisar al dueño y la eliminación de datos que fijó el ADR-0018
("sin pago, los datos se conservan 30 días y luego se eliminan"). Decisiones del usuario
(2026-11-28):

1. **Reintentos:** 3 reintentos en 3 días (uno diario) antes de vencer.
2. **Retención:** borrado definitivo a los 30 días de vencida, con aviso por correo 7 días antes.

## Decisión

### Renovación (job `subscriptions.billing`, cada hora y al arrancar el worker)
- Cuando termina un período pagado se cobra el siguiente del mismo plan y período, al precio
  vigente del plan; el saldo a favor paga primero (si cubre todo, no se llama a la pasarela).
- El cobro (`PaymentGateway.Charge` con el token) se hace **fuera** de las transacciones: la
  primera registra el pago `RENEWAL` y deja la renovación "en curso" por una hora (`next_charge_at`,
  así otra ejecución simultánea no cobra dos veces; probado con dos ejecuciones a la vez); la
  segunda aplica la respuesta. Una respuesta `PENDING` la decide después el evento de la pasarela.
- Aprobado: el nuevo período empieza donde terminó el anterior (o ahora si el worker estuvo caído
  más de un período).

### Pago atrasado y vencimiento
- Cobro rechazado, error, o sin tarjeta → `PAST_DUE` (el negocio **sigue visible**) y reintento a
  las 24 h; cada fallo avisa al dueño con la fecha del próximo intento. Si falla el **tercer
  reintento** → `EXPIRED` (deja de ser visible) y aviso de vencimiento.
- El dueño puede pagar en cualquier momento (`checkout`): vuelve a `ACTIVE` con un período desde
  ese momento y se olvidan los reintentos.

### Avisos al dueño (correo, job `subscriptions.notice` encolado en la misma transacción)
| Aviso | Cuándo |
|---|---|
| La demo termina | 2 días antes del fin de la demo (una vez) |
| No pudimos cobrar | En cada cobro fallido, con la fecha del reintento |
| Venció | Al vencer la demo o al agotar los reintentos |
| Tus datos se eliminarán | 7 días antes del borrado (una vez) |

Se envían a todos los OWNER activos del negocio, con un botón al portal (`PUBLIC_APP_URL`). La
fecha se muestra en la zona horaria del negocio. Usan "especialistas" (P42).

### Retención y borrado definitivo
- Plazo: 30 días desde que venció; para un negocio **pendiente de pago que nunca se pagó**, 30 días
  desde que se creó (confirmado por el usuario, P48).
- El aviso sale a los 23 días; si sale tarde (negocios que ya llevaban más tiempo vencidos al
  desplegar), el borrado se corre para que siempre haya **al menos 7 días** entre el aviso y el
  borrado. Si el negocio paga o el administrador lo reactiva, no se borra y el aviso se olvida.
- El borrado es **una sola transacción** que recorre los módulos (cada uno borra sus propias tablas
  con `PurgeBusiness` en su store, unido a la transacción): notificaciones (mensajes y enlaces),
  agenda (citas, eventos, reseñas, claves de idempotencia, clientes), identidad (membresías) y el
  negocio, que arrastra por `ON DELETE CASCADE` profesionales, horarios, ausencias, portafolio,
  catálogo, suscripción, pagos y ajustes. Después se borran sus imágenes del disco. Queda solo la
  auditoría (`business.purged`). Las cuentas de usuario **no** se borran (pueden usar otros
  negocios).
- El worker monta el volumen de imágenes (`MEDIA_DIR`) para poder borrarlas (cambio en el compose
  de DEV y QA).

### Simulación
La pasarela simulada aprueba todos los cobros, salvo los de la tarjeta del botón «Aprobar con
tarjeta que fallará al renovar» (`APPROVED_CARD_FAILS`), para probar `PAST_DUE` y el vencimiento.

## Consecuencias
- Migración 00034: `renewal_failures`, `next_charge_at`, `trial_notice_at`, `deletion_notice_at` e
  índices para los recorridos del job.
- Riesgo aceptado: si el proceso cae entre el cobro y su registro, el pago queda `PENDING` y, pasada
  la hora de reserva, podría intentarse otro cobro; las pasarelas reales usan la referencia como
  llave de idempotencia (se verificará con la pasarela elegida, P47).
- El borrado es irreversible; el respaldo diario de la base de datos permite recuperar un negocio
  borrado por error dentro de su ventana de retención de respaldos.
