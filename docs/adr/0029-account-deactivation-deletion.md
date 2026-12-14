# ADR-0029: Desactivar y eliminar la cuenta; inactivar el negocio

- Estado: Aceptado en lo conceptual (decisiones del usuario, 2026-11-29) · Fecha: 2026-11-29
- Revisión 2026-11-29: el pago manda sobre el congelamiento (decisión D corregida) y se cierra P52.
- Enmienda (2026-12-02, C1.5, ADR-0034): un negocio que alguna vez tuvo Booka Clínica no se borra
  al eliminar la cuenta de su dueño (ni por la retención): sus historias se conservan (P54, P59).
- Tarea aparte: «Bajas». Se implementa antes de la fase 12. El plan de tareas se presenta después de
  este ADR, y no hay código todavía.

## Contexto
Apple y Google Play piden que cualquier persona pueda eliminar su cuenta por sí misma, desde la app.
- **Apple (App Store Review Guidelines 5.1.1(v)):** ofrecer solo desactivar o deshabilitar la cuenta
  no es suficiente.
- **Google Play:** pide además un enlace web para solicitarlo y declarar el borrado en el formulario
  de seguridad de datos.
- **Ley 1581 de 2012:** da al titular el derecho a la supresión de sus datos.

Hasta ahora en Booka:
- La cuenta solo se podía suspender, y solo lo hacía el administrador.
- El dueño no podía inactivar su negocio.
- El profesional no podía darse de baja: solo el dueño lo sacaba del negocio.

Hay una restricción técnica: citas, reseñas, clientes y auditoría apuntan a la cuenta del usuario,
sin borrado en cascada. Además, esa historia también es de los negocios: agenda, estadísticas e
ingresos.

Para llegar a esto se consideraron dos opciones:
1. **Un botón «Eliminar» que en realidad solo inactiva.** Se descartó porque no cumple con Apple ni
   con Google, expone a sanciones de la SIC y engaña al usuario.
2. **Eliminar con anonimización.** Conserva la historia de los negocios sin los datos de la persona.
   Se eligió esta, junto con una opción reversible para quien solo quiere una pausa.

## Decisión

### Dos opciones para cada actor
El cliente, el profesional y el dueño tienen las mismas dos opciones en su perfil.

| Opción | Qué es | Reversible |
|---|---|---|
| **Desactivar mi cuenta** | Pausa: la cuenta se oculta y se conserva todo | Sí, sin límite de tiempo (salvo la regla de 24 meses, abajo) |
| **Eliminar mi cuenta** | Supresión: 30 días para arrepentirse y luego se anonimiza | Solo durante los 30 días |

Reglas de las dos opciones:
- **Confirmación:** las dos piden la contraseña. Antes de confirmar se le explican las
  consecuencias, por ejemplo cuántas citas futuras se cancelarán.
- **Correo:** las dos envían un correo de confirmación. El de la eliminación trae la fecha del
  borrado definitivo y un enlace para reactivar.
- **Auditoría:** las dos se auditan.

### Estados de la cuenta
| Estado | Significado | Iniciar sesión |
|---|---|---|
| `ACTIVE` | Normal | Sí |
| `DEACTIVATED` | La desactivó el usuario | Solo para reactivarla: inicia sesión y confirma «Reactivar» |
| `PENDING_DELETION` | La eliminó el usuario y está en el plazo de 30 días | Solo para reactivarla, igual que la desactivada |
| `DELETED` | Anonimizada al día 30 | No: ya no tiene correo ni contraseña |
| `SUSPENDED` | La suspendió el administrador (existente) | No |

- Mientras la cuenta esté `DEACTIVATED` o `PENDING_DELETION`, el correo sigue reservado: no se puede
  registrar otra cuenta con él.
- Cuando la cuenta pasa a `DELETED`, el correo queda libre para una cuenta nueva.
- Una cuenta suspendida puede pedir la eliminación, porque la supresión es un derecho, pero no se
  puede reactivar por su cuenta.

### Al desactivar o eliminar (efectos inmediatos, iguales en las dos opciones)

**Para todos los actores:**
- Se cierran todas las sesiones.
- La cuenta deja de aparecer y deja de recibir avisos.

**Cliente:**
- Se cancelan sus citas futuras y se avisa a cada negocio.
- Al reactivar recupera su cuenta, su historial y sus reseñas. Las citas canceladas no vuelven.

**Profesional:**
- Queda inactivo en todos sus negocios.
- Sus citas futuras pasan a «por reasignar», con el mecanismo de T6.7, y se avisa a cada dueño.
- **Al reactivar vuelve inactivo en cada negocio y lo reactiva el dueño (decisión E).** El dueño
  controla su equipo, y el profesional cuenta para el límite de su plan (ADR-0023).

**Dueño:**
- Los negocios donde es el **único dueño** se inactivan con su cuenta (ver «Negocio inactivo»).
- En los negocios con otro dueño, conserva su membresía mientras la cuenta esté desactivada o en
  plazo de eliminación. Al anonimizarse, sale de ellos.
- Al reactivar, él mismo reactiva sus negocios. Si la suscripción venció, debe pagar.

### Negocio inactivo
El dueño puede inactivar un negocio sin tocar su cuenta, y reactivarlo cuando quiera. Es un estado
nuevo, `INACTIVE`, distinto de `SUSPENDED`, que lo pone el administrador.

Mientras está inactivo:
- No sale en el directorio ni en el catálogo y no recibe reservas.
- Se cancelan sus citas futuras y se avisa a los clientes.
- Se detiene la renovación: no hay cobros.
- **No hay reembolso:** el periodo pagado, o la demo, sigue corriendo (P52).

**El pago manda sobre el congelamiento (decisión D, revisada el 2026-11-29).** Lo pidió el usuario:
quien no paga pierde sus datos a los 30 días.
- El negocio inactivo se congela, sin límite de tiempo, **mientras tenga periodo pagado o demo
  vigente**. En ese tiempo el dueño lo reactiva sin pagar.
- Cuando la suscripción o la demo vence, sigue inactivo y para reactivarlo hay que pagar.
- **Vencido y sin pago, se borra a los 30 días** con el borrado de ADR-0025: aviso el día 23 y
  borrado el día 30, conservando el registro mínimo de pagos. Es la misma regla de un negocio
  activo, y aplica igual a la demo.
- Así no se puede inactivar un negocio para conservar los datos sin pagar.

Ejemplo, plan mensual pagado hasta el 30 de diciembre:

| Fecha | Qué pasa |
|---|---|
| 10 de dic. | El dueño lo inactiva: se oculta, no recibe reservas y no hay más cobros |
| 10 al 30 de dic. | Lo puede reactivar cuando quiera, sin pagar |
| 30 de dic. | Vence la suscripción: sigue inactivo y para reactivarlo debe pagar |
| 22 de ene. (día 23) | Correo de aviso: «tus datos se borrarán el 29 de enero» |
| 29 de ene. (día 30) | Se borra, conservando el registro mínimo de pagos |

La regla es del negocio, no de la cuenta:
- Las cuentas personales (clientes, profesionales y la propia cuenta del dueño) no pagan y siguen
  sus reglas: la cuenta desactivada se conserva hasta el aviso de los 24 meses (decisión F).
- Si un dueño desactiva su cuenta, sus negocios inactivos se borran igual cuando vencen sin pago,
  y su cuenta se conserva.
- Si elimina su cuenta y no vuelve, sus negocios se borran al día 30 de la eliminación
  (decisión B), o antes si vencen sin pago.

### Al día 30 de la eliminación: anonimización
Desaparece todo lo que identifica a la persona y se conserva la historia, sin datos personales.

| Información | Qué pasa |
|---|---|
| Cuenta: nombre, correo, celular, contraseña, sesiones, preferencias, verificaciones | Se borran. La fila queda `DELETED`, sin datos personales |
| Mensajes que se le enviaron (correo, WhatsApp) y enlaces de un solo uso | Se borran |
| **Ficha del cliente en cada negocio** | **Se anonimiza en todos los negocios (decisión C)**, aunque el negocio la haya creado a mano: «Cliente eliminado», sin celular ni correo |
| Citas pasadas (fecha, servicio, precio, estado) | Se conservan para el negocio, sin datos de la persona |
| **Reseñas del cliente** | **Se conservan la calificación y el texto, con autor «Cliente de Booka» (decisión A)** |
| Perfil del profesional | Se borran la foto, el portafolio y los horarios. El perfil queda inactivo como «Profesional anterior», y sus citas pasadas quedan sin su nombre |
| Membresías | Se eliminan |
| Direcciones de la cuenta (ADR-0030) | Se borran. Al desactivar la cuenta se conservan |
| **Negocio del que era el único dueño** | **Se borra con sus datos, con el borrado de ADR-0025 (decisión B)**, conservando el registro mínimo de pagos |

Las estadísticas, los ingresos y las calificaciones de los negocios no cambian.

Las fichas de clientes sin cuenta en Booka, creadas por el negocio, no se tocan: esas personas nunca
tuvieron cuenta. Sus solicitudes bajo la Ley 1581 las atiende el negocio, que es el responsable de
esos datos.

### Lo que se conserva siempre, por obligación legal o de seguridad
- **Auditoría:** solo guarda identificadores, que tras la anonimización ya no llevan a una persona.
- **Registro mínimo de pagos (P52, confirmado por el usuario):** fecha, valor, moneda, plan y
  negocio, sin datos de la tarjeta. Los soportes contables se guardan 5 años; cuando exista la
  facturación de la DIAN (P47), también la factura.
- **Copias de respaldo:** en PROD hay 30 diarias y 12 mensuales. Los datos borrados permanecen hasta
  12 meses dentro de las copias, sin modificarlas, hasta que vencen. Si se restaura una copia, se
  vuelven a aplicar las eliminaciones pendientes. Se informa en la política de privacidad.

### Cuentas desactivadas que no vuelven (decisión F)
- A los **24 meses** de desactivada, se envía un correo de aviso.
- Si no la reactiva en 30 días, se aplica la eliminación: anonimización y, si es dueño, la
  decisión B.
- Así no se guardan datos más tiempo del necesario (principio de finalidad de la Ley 1581).

### Lo que hace el frontend (propuesta para su documento)
- Las dos opciones en el perfil de las apps y de la web, con la explicación de las consecuencias.
- La pantalla «Tu cuenta está desactivada o en eliminación: ¿reactivarla?» al iniciar sesión.
- Una página web pública para pedir la eliminación (requisito de Google Play), que inicia sesión y
  usa el mismo endpoint.
- La política de privacidad con estos plazos.

## Implementación

### T1 · Negocio inactivo (2026-11-29)
- **Endpoints:** `POST /business/{id}/inactivate` y `/reactivate`, solo el OWNER y con su contraseña.
  - La contraseña la confirma `identity` (contrato `Passwords`), con el mismo freno de intentos que
    el cambio de contraseña (429).
  - Códigos: `INVALID_PASSWORD`, `BUSINESS_NOT_ACTIVE`, `BUSINESS_NOT_INACTIVE` y
    `PAYMENT_REQUIRED` (reactivar sin plan vigente).
- **Estado:** `INACTIVE` (migración 00041). La búsqueda, el detalle público y las reservas de
  clientes ya excluían todo lo que no fuera `ACTIVE`.
- **Citas futuras:** `scheduling.CancelFutureAppointments` las cancela una por una con la
  cancelación normal del negocio, a nombre del OWNER y con un motivo visible para el cliente; cada
  cliente recibe su aviso.
  - Se ejecuta después de guardar el estado. Repetir la inactivación sobre un negocio `INACTIVE`
    cancela lo que haya quedado (reintento si algo falló).
  - La respuesta trae `canceledAppointments`.
- **Personal:** con el negocio pausado no puede agendar ni mover citas (409 `BUSINESS_INACTIVE`).
  Sí puede cancelar.
- **Renovación:** el cobro automático no cobra a un negocio pausado. El plan vence al final del
  periodo pagado (`reason: business_inactive`) y se avisa al dueño. Después aplica el borrado del
  ADR-0025, que no filtra por estado del negocio.
- **Registro mínimo de pagos:** ya lo conserva `billing_ledger` (tarea M1), que sobrevive al
  borrado: fecha, valor, moneda, plan y negocio, sin datos de la tarjeta.
- **Contrato:** `INACTIVE` es un valor nuevo en el estado del negocio. `oasdiff` lo marca como
  advertencia (valor nuevo de enum en respuestas): el frontend debe mostrarlo.

### T2 · Desactivar y reactivar la cuenta (2026-11-29)
- **Desactivar:** `POST /me/deactivate` con `{"password"}`; los tres actores usan el mismo.
  - Código de contraseña incorrecta: `INVALID_PASSWORD`, el mismo que en T1.
  - Estado `DEACTIVATED` con `deactivated_at` (migración 00042), que usará T4.
- **Efectos en los otros módulos:** se coordinan desde la raíz de composición (`LinkAccountDeactivation`)
  y corren **antes** de cerrar la cuenta. Si fallan, la cuenta sigue activa y el usuario reintenta;
  todos se pueden repetir sin daño.
  - **scheduling:** cancela, como cliente y sin el plazo de cancelación de cada negocio, las citas
    futuras de la cuenta; cada negocio recibe el aviso.
  - **professionals:** sus perfiles `ACTIVE` pasan a `INACTIVE` en todos los negocios (auditado);
    sus citas quedan por reasignar.
  - **businesses:** pausa, como en T1, los negocios donde la cuenta es el único OWNER.
- **Después de los efectos:**
  - Se revocan todas las sesiones.
  - Un correo confirma la desactivación (trabajo de River `identity.send_account_notice`).
  - Los dueños de los negocios donde la cuenta era PROFESSIONAL reciben un correo: sus citas
    quedaron por reasignar.
- **Iniciar sesión:** con la contraseña correcta responde 403 `ACCOUNT_DEACTIVATED`, sin crear
  sesión. Con una contraseña incorrecta la respuesta sigue siendo la genérica.
- **Reactivar:** `POST /auth/reactivate`, con el mismo cuerpo y la misma respuesta del inicio de
  sesión, pone la cuenta en `ACTIVE` y abre la sesión.
  - Los negocios pausados siguen pausados: el dueño los reactiva.
  - Los perfiles siguen inactivos: el OWNER los activa (decisión E).
- **Enlace de verificación viejo:** no reactiva una cuenta desactivada.

### T3 · Eliminar la cuenta (2026-11-29)
- **Pedir la eliminación:** `POST /me/delete` con `{"password"}`.
  - Tiene los mismos efectos inmediatos que desactivar (T2).
  - Estado `PENDING_DELETION` con `deletion_requested_at` (migración 00043).
  - Un correo con la fecha del borrado definitivo y cómo volver.
- **Iniciar sesión dentro del plazo:** 403 `ACCOUNT_DELETION_PENDING`. `POST /auth/reactivate`
  la recupera dentro de los 30 días.
- **Al día 30:** el trabajo `identity.purge_deleted_accounts` (cada hora, en el worker):
  1. Borra los negocios donde la cuenta era el único OWNER (decisión B), con el borrado del
     ADR-0025 (`subscriptions.PurgeOwnedBusiness`); el historial de pagos se conserva.
  2. Anonimiza la cuenta **en una sola transacción entre módulos** (`accountPurger`, el mismo
     patrón del ADR-0025):

| Módulo | Qué hace |
|---|---|
| identity | Bloquea la cuenta y verifica que el borrado siga vencido (si volvió, no hace nada). Nombre «Cuenta eliminada», correo `deleted-<id>@deleted.invalid` (queda libre para una cuenta nueva), sin celular ni contraseña utilizable; borra sesiones, tokens y direcciones; revoca las membresías; audita `account.deleted` |
| notifications | Borra los mensajes dirigidos a la persona (como cliente o como profesional), sus enlaces y sus preferencias |
| scheduling | Reseñas con autor «Cliente de Booka» (calificación y texto se conservan, decisión A). Citas y fichas de cliente con nombre «Cliente eliminado», sin correo y desvinculadas de la cuenta (decisión C) |
| professionals | Perfiles como «Profesional anterior», inactivos, sin foto, presentación, portafolio ni horario; las imágenes se borran después del commit |
| businesses | Borra sus claves de creación de negocios |

- **Teléfono de las fichas y citas anonimizadas:** la columna es obligatoria, E.164 y única por
  negocio, así que se reemplaza por un número ficticio del código +999, reservado por la UIT y sin
  asignar. Se deriva del id de la fila y no es un dato personal.
- **Alcance de la decisión C:** se anonimizan las fichas vinculadas a la cuenta. Una ficha que el
  negocio creó a mano y nunca se vinculó a la cuenta es dato del negocio: la atiende él.

### T4 · Cuentas desactivadas por 24 meses (2026-11-29)
- **Mecanismo:** reutiliza la T3, sin columnas nuevas; la migración 00044 solo agrega un índice
  sobre `deactivated_at`.
- **El trabajo de cada hora:** antes de anonimizar, pasa las cuentas desactivadas hace 24 meses o
  más a `PENDING_DELETION`, con la fecha de hoy.
  - Audita `account.deletion_scheduled` con `reason: inactivity`.
  - Envía el aviso «Tu cuenta lleva dos años desactivada», con la fecha del borrado.
- **Decisión F:** la cuenta todavía puede volver durante 30 días; si no vuelve, la anonimización de
  la T3 la elimina.
- **Dueños:** no se les escribe de nuevo, porque ya recibieron el aviso cuando la cuenta se
  desactivó.

### Resumen del contrato (T1–T4)
- **Endpoints nuevos:**
  - `POST /business/{id}/inactivate` y `/reactivate`.
  - `POST /me/deactivate` y `/me/delete`.
  - `POST /auth/reactivate`.
- **Códigos nuevos:**
  - 403 `ACCOUNT_DEACTIVATED` y `ACCOUNT_DELETION_PENDING`.
  - 409 `BUSINESS_INACTIVE`, `BUSINESS_NOT_ACTIVE`, `BUSINESS_NOT_INACTIVE`, `PAYMENT_REQUIRED` y
    `ACCOUNT_NOT_ACTIVE`.
  - Campo `password`: `INVALID_PASSWORD`.
- **Estados nuevos en las respuestas:** `INACTIVE` (negocio), `DEACTIVATED` y `PENDING_DELETION`
  (cuenta). `oasdiff`: 0 errores; las advertencias son por esos valores nuevos.

## Consecuencias
- **Nuevos estados:** `DEACTIVATED`, `PENDING_DELETION` y `DELETED` en la cuenta, e `INACTIVE` en el
  negocio. Implica una migración y cambios en el inicio de sesión, el directorio, las reservas y las
  notificaciones.
- **Trabajos programados en River:**
  - Anonimizar al día 30 de la eliminación.
  - Avisar y eliminar las cuentas desactivadas por 24 meses.
- **El borrado de ADR-0025 cambia:**
  - Deja de borrar los pagos: conserva el registro mínimo.
  - Incluye los negocios `INACTIVE`: vencidos y sin pago se borran a los 30 días, igual que los
    activos.
  - Además borra el negocio del dueño eliminado al día 30 (decisión B).
- **La anonimización es irreversible.** Pasados los 30 días, solo una copia de respaldo puede
  recuperar los datos, y no se hace para devolver una cuenta.
- **P52 resuelta (2026-11-29):**
  1. Sin reembolso: el periodo sigue corriendo.
  2. El negocio inactivo se congela sin límite, mientras tenga periodo pagado o demo vigente.
  3. Se conserva el registro mínimo de pagos.
