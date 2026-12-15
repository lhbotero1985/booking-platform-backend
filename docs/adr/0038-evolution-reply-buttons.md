# ADR-0038: Botones de respuesta con Evolution API 2.4 (W2)

- **Estado:** Aceptado (2026-12-15, decisión del usuario: "hazlo con los 3 botones de respuesta",
  tras probar en QA que llegan y que la respuesta vuelve).
- **Relacionado:** ADR-0037 (Evolution como puente; esta decisión **reemplaza** su punto "enlaces en
  lugar de botones"), ADR-0009 (Meta sigue siendo el destino), T7.5 (botones de Meta), T7.7
  (enlaces de un solo uso).

## Contexto

Con Evolution 2.3.8 los botones se aceptaban (HTTP 201) pero WhatsApp los descartaba en silencio:
el mensaje iba envuelto como "ver una vez" (issue #2404 de Evolution, abierto, sin arreglo en la
rama estable). La versión **2.4.0** quita ese envoltorio. En QA, el 2026-12-15, con la
**2.4.0-rc2** activada:

- llegaron los botones de respuesta y los botones con enlace;
- al tocar "Confirmar", Evolution recibió la respuesta (`buttonsResponseMessage` con el id del
  botón).

La 2.4 trae dos condiciones nuevas:

- es una **versión preliminar** (release candidate). Es de mayo de 2026, **anterior a la 2.3.8**
  estable de noviembre;
- exige **activar una licencia gratuita** con Evolution Foundation. Sin ella responde 503 a todo,
  incluido el texto.

## Decisión

1. **Evolution 2.4.0-rc2** en QA y PROD, fijada por digest
   (`sha256:b4a18ed5213d34a0845f841ba9afae1b67940457d021b42af863eae67dc2cfbd`).
   - **Licencia:** la activa el operador con su cuenta de Evolution Foundation (correo, Google o
     GitHub). En QA se hizo de forma manual. En PROD puede ser automática con
     `EVOLUTION_OPERATOR_EMAIL`, solo en el `.env` del servidor.
   - La licencia queda guardada en la base de Evolution.
   - Evolution reporta a su servidor de licencias, cada 30 minutos, cuántos mensajes se
     enviaron, la versión, las funciones en uso y la IP del servidor. Dicen no recibir contenido
     de mensajes ni contactos. No se puede apagar.
2. **3 botones de respuesta** en los mensajes al cliente sobre una cita activa: **✅ Confirmar**
   (solo si está pendiente), **🔄 Cambiar hora** (si el negocio aún lo permite) y **❌ Cancelar**.
   Interruptor: `EVOLUTION_BUTTONS` (apagado por defecto). Con él apagado, todo sigue como en
   ADR-0037, con enlaces en el texto.
   - El id de cada botón es el **mismo código de un solo uso** que hoy va en los enlaces (T7.7).
     Se guarda solo su SHA-256, vence a la hora de la cita y está atado al número del cliente.
   - La cancelación o un mensaje para el profesional no llevan botones; van como texto.
   - Si Evolution rechaza los botones (400/422), el mismo mensaje sale como texto con los enlaces.
     Un número sin WhatsApp, una caída o una clave errada no cambian a texto: fallarían igual.
   - Evolution 2.4 permite como máximo 3 botones de respuesta, sin mezclarlos con botones de
     enlace (máximo 2). Por eso las tres acciones son de respuesta.
3. **Las respuestas** vuelven por un **webhook interno** de la API: `POST /webhooks/evolution`.
   - **Autenticación:** el secreto `EVOLUTION_WEBHOOK_TOKEN` en la cabecera
     `X-Booka-Webhook-Token`, comparado en tiempo constante.
   - **Alcance:** solo eventos de la instancia configurada. Se ignoran los mensajes propios, los
     grupos y los textos escritos. Los eventos grandes (más de 256 KB) se aceptan sin leerlos.
   - **Exposición:** Caddy responde 404 a esa ruta desde internet. Evolution la alcanza por la
     red `whatsapp`, donde la API tiene el alias `booka-api`. En PROD el nombre `api` también
     corresponde a la API de Booka Clínica.
   - **Configuración:** el worker apunta el webhook de la instancia a la API al arrancar y en cada
     revisión de 15 minutos, con el secreto. Solo el evento `MESSAGES_UPSERT`. Es idempotente y
     sobrevive a una instancia recreada.
   - **Procesamiento:** cada respuesta entra a la **misma cola y lógica de los botones de Meta**
     (T7.5): se guarda una vez, el worker la aplica en una transacción con el código y responde
     al cliente.
     - **Confirmar** gasta solo su botón y **Cancelar** gasta todos, como los enlaces del correo.
       Pasado el límite de cancelación no se gasta nada. Esto cambió la regla de T7.5 (decisión del
       usuario, 2026-12-15, tras la prueba en QA) y vale también para los botones de Meta.
     - **Cambiar hora** no cambia nada ni gasta el código: responde con el enlace de la página
       para elegir la nueva hora, que gasta el código al usarse. Si se alcanzó el límite de
       cambios del negocio o la cita ya no está activa, lo dice.
4. El pie del mensaje con botones dice "Booka · Toca un botón para responder". Los textos
   escritos por el cliente siguen sin leerse.

## Alternativas

- **Seguir con la 2.3.8 y enlaces:** estable, sin licencia, pero sin botones.
- **2 botones con enlace + 1 enlace en el texto:** no necesita webhook de entrada, pero queda
  menos uniforme y abre el navegador para todo.
- **Encuestas de WhatsApp:** sí llegaban con la 2.3.8, pero son menos claras para el cliente y
  también necesitan webhook.
- **Una imagen comunitaria parchada de la 2.3.x:** sin respaldo del proyecto, imposible de
  verificar.

## Consecuencias

- (+) El cliente confirma o cancela sin salir de WhatsApp, como con Meta. Al volver a Meta solo
  cambia la configuración.
- (−) **Versión preliminar** en PROD. Se revisa con cada versión de Evolution y se pasa a la 2.4
  estable en cuanto salga. Trivy (2026-12-15): 13 CRITICAL y 275 HIGH con arreglo, perfil parecido
  al de la 2.3.8. Mismas mitigaciones de ADR-0037.
- (−) **Dependencia de la licencia:** hay que activarla una vez por base de datos de Evolution. Si
  se restaura un respaldo anterior a la activación o se borra la base, hay que activarla de nuevo.
  Mientras tanto Evolution responde 503 y Booka reintenta los mensajes. Evolution Foundation
  recibe telemetría que no se puede apagar.
- (−) La red `whatsapp` ya no está aislada de la API: Evolution puede llamar a la API, que de todos
  modos es pública. Solo el webhook interno la diferencia, y exige el secreto.
- (−) **Datos personales en los logs de Evolution:** la 2.4 imprime el objeto de cada mensaje
  entrante (número y nombre del cliente) aunque `LOG_LEVEL` no incluya `DEBUG`. Se mitiga con la
  retención de logs del servidor. Queda como riesgo abierto mientras Evolution no permita
  apagarlo.
- (−) Los botones de respuesta se probaron en un solo celular, el del usuario. Falta comprobarlos
  en el otro sistema (Android o iPhone) y en WhatsApp Web; si no aparecen, el cliente sigue teniendo
  la app y el correo.
