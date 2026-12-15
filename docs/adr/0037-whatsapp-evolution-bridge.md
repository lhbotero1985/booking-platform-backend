# ADR-0037: Evolution API como puente de WhatsApp mientras Meta aprueba

- **Estado:** Aceptado (2026-12-15, decisiones del usuario: número dedicado, acepta el riesgo de
  bloqueo, enlaces en lugar de botones solo con Evolution). El punto "enlaces en lugar de botones"
  y la versión 2.3.8 quedan reemplazados por ADR-0038 (botones de respuesta con Evolution 2.4) cuando
  `EVOLUTION_BUTTONS=true`.
- **Relacionado:** ADR-0009 (WhatsApp Cloud API con número central: **sigue siendo el destino**),
  ADR-0019 (correo y enlaces de un solo uso), P17 (verificación de Meta pendiente).

## Contexto

Las notificaciones de WhatsApp están listas para la Cloud API de Meta (T7.2–T7.5), pero la
verificación del negocio en Meta y la aprobación de las plantillas siguen pendientes (P17). Mientras
tanto, los clientes solo reciben correo. El usuario quiere WhatsApp ya.

## Decisión

Agregar **Evolution API** (gateway de WhatsApp Web, código abierto, alojado por nosotros) como un
**tercer proveedor** del canal `WHATSAPP`, junto a Meta y al simulado, elegido por ambiente con
`WHATSAPP_PROVIDER=evolution`. Es un **puente temporal**: cuando Meta apruebe, se vuelve a Meta
cambiando variables, sin tocar código.

- **Número dedicado** de la plataforma (SIM propia, no personal ni el que se registrará en Meta),
  vinculado como dispositivo con un código de emparejamiento. QA y PROD pueden vincular el mismo
  número como dos dispositivos distintos.
- **Texto libre** en lugar de plantillas, con los textos aprobados (notifications.md §9) y
  "especialista" (P42).
- **Enlaces en lugar de botones** (solo con Evolution): los botones de respuesta rápida no funcionan
  de forma fiable por WhatsApp Web. Los mensajes al cliente llevan los **mismos enlaces de un solo
  uso del correo** (T7.7: confirmar, reagendar, cancelar; dos toques). No hace falta webhook de
  entrada; el webhook de Meta no cambia.
- **Protección del número:** un envío a la vez, pausa mínima configurable
  (`EVOLUTION_SEND_INTERVAL_SECONDS`, 4 s) más una parte aleatoria; solo mensajes de citas; topes
  mensual y diario existentes (T7.9); lista blanca obligatoria fuera de producción.
- **Servidor:** contenedor `evoapicloud/evolution-api:v2.3.8` fijado por digest, en el mismo
  Droplet (sin costo nuevo), **sin puerto publicado**, en el perfil de Compose
  `whatsapp-evolution` (apagado por defecto). **Red `whatsapp` aislada**: solo el worker lo
  alcanza y Evolution no ve la API, Caddy, Mailpit, la base de Booka ni Booka Clínica. Base de
  datos propia: un PostgreSQL aparte en QA y una base y un usuario propios en el clúster de PROD.
  Solo guarda la sesión: sin mensajes, contactos ni chats; sin telemetría, webhooks, Redis, panel
  ni documentación. Sin capacidades y sin nuevos privilegios (la imagen corre como root). Si falta
  la API key, o tiene menos de 32 caracteres, el contenedor no arranca.
- **Vigilancia:** el worker revisa el estado de la instancia al arrancar y cada 15 minutos; si el
  teléfono no está vinculado, registra un error. Mientras tanto los mensajes se reintentan.

## Alternativas

- **Esperar a Meta:** sin riesgo, pero sin WhatsApp hasta la aprobación.
- **Evolution con la integración oficial de Meta (`WHATSAPP-BUSINESS`):** requiere la misma
  aprobación de Meta; no resuelve el problema.
- **BSP comercial (Twilio, 360dialog…):** también exige la verificación de Meta, y cobra por
  mensaje.

## Consecuencias

- (+) WhatsApp de inmediato, sin cambiar la lógica de notificaciones (mismos eventos, cola,
  reintentos, topes, preferencias e historial).
- (−) **No es un canal oficial.** WhatsApp no permite este uso; el **número puede ser bloqueado**,
  sobre todo si los destinatarios lo reportan. Si pasa, los clientes dejan de recibir WhatsApp
  (el correo sigue) hasta vincular otro número. El usuario aceptó este riesgo.
- (−) Componente de terceros con acceso a internet en el servidor (≈180–260 MB de RAM), que
  procesa lo que cualquiera escribe al número. **Su imagen trae vulnerabilidades conocidas**
  (Trivy, 2026-12-15: 16 CRITICAL y 359 HIGH con arreglo; dependencias de Node, ffmpeg y Baileys,
  CVE-2026-48063: falsificación de mensajes recibidos). Mitigado con la red aislada, sin puerto,
  sin capacidades y sin leer mensajes entrantes; se revisa con cada versión estable nueva. Es una
  excepción a la regla de Trivy de ADR-0013, que aplica a la imagen propia. El
  teléfono debe conectarse a internet al menos cada 14 días o WhatsApp desvincula el dispositivo.
- (−) Sin estados de entrega (entregado/leído) en esta etapa: el historial muestra `SENT`.
- **Licencia:** Apache 2.0 con condiciones adicionales de Evolution API. Una de ellas pide
  **informar a los administradores que se usa Evolution API**. Este ADR, el runbook y la
  documentación de notificaciones lo indican; queda pendiente mostrarlo también en el portal de
  administración (frontend).
- Cambiar de proveedor: `WHATSAPP_PROVIDER=meta` (o vacío con las credenciales de Meta), quitar
  `whatsapp-evolution` de `COMPOSE_PROFILES` y recrear el worker.
