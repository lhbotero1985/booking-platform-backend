# ADR-0035: Booka Clinical dentro de Booka (parte de Booka)

- **Estado:** Aceptado (2026-12-04, decisiones del usuario; fase CL aprobada).
- **Relacionado:** ADR-0034 (backend clínico separado). En el repositorio clínico, ADR-0041 (la
  decisión completa) y ADR-0034 (frontend clínico propio, reemplazado).

## Contexto

El usuario decidió que Booka Clinical deje de tener portal propio y sea una sección de Booka: del
portal del negocio, de la app "Booka Profesionales" y, para el paciente, de la web y la app de
clientes. También pidió que un negocio de salud o estética quede en Booka Clinical al crearse, sin
configuración. Las historias siguen en el backend clínico. Este ADR dice qué cambia en Booka.

## Decisión

**Tipos de negocio.**
- Cada tipo de negocio dice si activa Booka Clinical:
  - *salud*: consultorio médico, medicina estética, odontología, fisioterapia, psicología y
    nutrición;
  - *estética*: estética facial y corporal;
  - *ninguno*: el resto.
- También dice la profesión que sugiere.
- Lo gestiona el administrador de la plataforma.

**Producto incluido en la suscripción** (CQ42 resuelta el 2026-12-04: incluido en la demo y en
los planes pagados; reemplaza la decisión del 2026-11-28 de cobrarlo aparte).
- Un negocio con un tipo clínico tiene Booka Clinical mientras su suscripción dé derecho (demo o
  plan pagado vigente).
- Sin ese derecho (vencida o pendiente de pago) queda en **solo lectura** (decisión del usuario).
- **La fila de `clinical_products` se crea en el primer uso real** (el primer token clínico
  ACTIVO), marcada `included`. Desde entonces el negocio se conserva (retención de 15 años) y
  no pierde el producto si cambia sus tipos. Una demo que nunca lo usó no se conserva.
- La activación manual del administrador (`clinical_products`) se conserva para los casos de
  soporte.

**Roles nuevos, sin servicios.** Dos roles se suman a Propietario y Profesional:

| | Recepción | Asistente |
|---|---|---|
| Para qué | Secretaria | Auxiliar clínico |
| Agenda de Booka | Ve la de todos y crea, mueve, cancela y reasigna citas; citas por reasignar | Igual que Recepción (CQ41, decisión del usuario) |
| Booka Clinical | Administrativo | Asistente |

Ninguno de los dos tiene perfil de profesional:
- no tiene servicios;
- no aparece al público ni se le reserva;
- **no ocupa cupo del plan**.

**Profesión en la ficha del profesional.**
- En un negocio con Booka Clinical, el profesional lleva su profesión y su documento.
- Booka se los entrega al backend clínico, que crea o actualiza el miembro clínico solo.

**De la cita a la historia.**
- Booka entrega al backend clínico, de forma verificable, la cita y los datos del cliente.
- Con eso se crea o reconoce al paciente sin volver a digitar.
- Nunca entra a Booka un dato clínico. Como mucho, entra si la cita fue atendida.

## Consecuencias

- (+) Barberías y salones también ganan el rol Recepción.
- (−) Cambian los permisos de Booka. Hay que revisar, uno por uno, los puntos donde hoy "no
  propietario" significa "profesional", para que Recepción y Asistente no hereden nada de más. Cada
  caso lleva su prueba.
- (−) La web y la app de Booka pasan a mostrar datos clínicos, con las reglas de seguridad del
  ADR-0041 del repositorio clínico.
- El detalle y el orden de las tareas está en el `roadmap.md` del repositorio clínico (fase CL).

**CL4 (2026-12-04).** El token clínico de un negocio de tipo clínico lleva `ck` (`HEALTH` o
`AESTHETIC`), `bn` (el nombre del negocio) y `cp` (la profesión sugerida). Con ellos, el backend
clínico inscribe el negocio en la primera entrada de su propietario. Un negocio sin tipo clínico no
los lleva.

**CL5 (2026-12-04).**
- Roles `RECEPTION` y `ASSISTANT` (migración 00054).
- El alcance de agenda de todo el negocio se decide con `Role.WholeAgenda()` (dueño, recepción y
  asistente).
- Estadísticas y reseñas: `RolesWithProfile` (dueño y profesional).
- El token clínico lleva `nm` (el nombre completo de la cuenta), con el que el backend clínico crea
  el miembro en su primera entrada.
- La profesión y el documento del profesional **no se guardan en Booka**: la ficha del frontend
  único los edita en el backend clínico.

**CL6 (2026-12-04).** Pase de atención: `POST /business/{id}/appointments/{citaId}/clinical-pass`.
- Lo puede pedir quien puede ver el detalle de la cita, y solo con Booka Clinical ACTIVO.
- Es un JWT corto, firmado con la llave de los tokens clínicos y con la audiencia
  `booka-clinical-pass`.
- Lleva la cita y su cliente (id, nombre, teléfono y correo), para que el backend clínico cree o
  reconozca al paciente sin volver a digitar y sin llamar a Booka.
- Se audita (`clinical.pass_issued`).

