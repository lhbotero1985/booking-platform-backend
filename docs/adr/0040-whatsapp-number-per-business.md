# ADR-0040: Un número de WhatsApp por negocio para el asistente

- **Estado:** Aceptado (2026-12-17, aprobado por el usuario en BOT0).
- **Relacionado:** ADR-0039 (asistente), ADR-0037 y ADR-0038 (Evolution con el número de Booka),
  ADR-0009 (Meta, destino final). Plan: `docs/plan/assistant-plan.md`.

## Contexto

Hoy Booka usa **una sola instancia** de Evolution (`EVOLUTION_INSTANCE`, `booka` en PROD) para los
recordatorios y sus botones. El usuario decidió (2026-12-17) que el asistente responda desde el
**número de cada negocio**, que los **recordatorios sigan saliendo del número de Booka** y que un
negocio sin WhatsApp vinculado **no tenga asistente**.

## Decisión

### 1. Dos usos de Evolution, separados

| | Número de Booka (existente) | Número del negocio (nuevo) |
|---|---|---|
| Uso | Recordatorios y sus botones (notificaciones) | Asistente: conversación con los clientes |
| Instancia | `EVOLUTION_INSTANCE` | Una por negocio: `biz-<id del negocio>` |
| Módulo | `notifications` | `assistant` |
| Webhook | `POST /webhooks/evolution` (sin cambios) | `POST /webhooks/evolution/assistant` (secreto propio) |
| Mensajes de entrada | Solo botones | Texto, botones y audio |

El mismo contenedor de Evolution aloja todas las instancias. El cliente HTTP de Evolution se mueve a
un paquete compartido (`internal/platform/evolution`) que usan los dos módulos.

### 2. Canal del negocio (`assistant_channels`)

Una fila por negocio: instancia, estado, número vinculado (E.164), fecha de vinculación, aceptación
de los términos (quién y cuándo) y si el asistente está activo.

Estados:

```
SIN_VINCULAR → VINCULANDO (código QR o de emparejamiento en el portal)
            → CONECTADO ⇄ DESCONECTADO (aviso al negocio, reconectar)
            → DESVINCULADO (el dueño lo quita o la cuenta se cancela: se borra la instancia)
```

- Solo el **dueño** vincula o desvincula el número y acepta los términos; cualquier miembro del
  equipo atiende las conversaciones (ADR-0039).
- El worker revisa el estado de cada instancia cada 15 minutos (como el monitor actual) y avisa al
  negocio si se desconectó. *Actualización 2026-12-17 (BOT2a): cada 5 minutos, con el estado en
  vivo de Evolution, y reabre la sesión guardada de un número vinculado que Evolution dejó cerrado
  (ver `docs/plan/decisions.md`).*
- El webhook de cada instancia se configura al vincular y en cada revisión, con el evento
  `MESSAGES_UPSERT`.
- El nombre de la instancia se deriva del negocio y se valida al recibir: un evento de una
  instancia desconocida o desvinculada se descarta.

### 3. Términos que acepta el negocio

Al activar, el dueño acepta en el portal: Evolution no es un canal oficial de WhatsApp, el número
puede ser bloqueado, se recomienda un número dedicado (no el personal), y los mensajes los procesan
Booka y sus proveedores de IA y transcripción. Texto en `assistant-plan.md` §8.

### 4. Capacidad

Cada instancia mantiene una conexión de WhatsApp Web abierta. Antes de BOT1 se mide en QA cuántas
instancias vinculadas aguanta el servidor actual (`assistant-plan.md` §6). Si hace falta más
servidor, se consulta el costo al usuario. Tope de instancias configurable.

### 5. Migración a Meta (BOT7)

El asistente usa la interfaz de canal, no Evolution directamente. Con Meta, cada negocio registra
su número en la Cloud API (o Booka como proveedor tecnológico) y aplican la ventana de 24 horas y
las plantillas.

## Alternativas

- **Número de Booka para todos los negocios:** un solo número que vincular y vigilar, pero el
  cliente no habla con "su" negocio y un bloqueo afectaría a todos. El usuario lo descartó.
- **Un contenedor de Evolution por negocio:** aislamiento mayor, pero mucha más memoria.

## Consecuencias

- (+) El cliente escribe al número que ya conoce del negocio.
- (+) Un bloqueo afecta a un solo negocio.
- (−) **El riesgo de bloqueo pasa al número del negocio**; por eso los términos y la recomendación de
  número dedicado.
- (−) Evolution ahora **lee mensajes de entrada** de clientes (texto y audio). Cambia lo dicho en
  ADR-0037 ("sin leer mensajes entrantes") para estas instancias: más datos personales en un
  componente de terceros con vulnerabilidades conocidas. Se mantiene: red aislada, sin puerto
  público, sin guardar mensajes en su base (`DATABASE_SAVE_DATA_*` apagado) y retención corta de
  logs.
- (−) Más memoria en el servidor según el número de negocios vinculados.
- (−) La licencia de Evolution reporta conteos de mensajes de todas las instancias (ADR-0038).
