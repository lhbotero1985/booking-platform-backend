# ADR-0035: Booka Clinical dentro de Booka (parte de Booka)

- **Estado:** Propuesto (2026-12-04, decisiones del usuario; fase CL por aprobar).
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

**Producto incluido en la demo.**
- Un negocio con un tipo clínico tiene Booka Clinical durante la demo de Booka.
- Después de la demo, el cobro está por definir (CQ42 del repositorio clínico). La decisión del
  2026-11-28 es cobrarlo aparte de los planes.
- Sin demo ni pago, queda en solo lectura.
- La activación manual del administrador (`clinical_products`) se conserva para los casos de
  soporte.

**Roles nuevos, sin servicios.** Dos roles se suman a Propietario y Profesional:

| | Recepción | Asistente |
|---|---|---|
| Para qué | Secretaria | Auxiliar clínico |
| Agenda de Booka | Ve la de todos y crea, mueve y cancela citas | Por definir (CQ41 del repositorio clínico) |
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
