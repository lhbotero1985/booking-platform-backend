# Asistente de WhatsApp: prueba local contra Evolution de QA

Cómo probar el asistente (BOT1+) desde el entorno DEV local usando el servidor Evolution de QA,
sin desplegar y sin tocar la API ni el worker de QA. Usado por primera vez el 2026-12-17.

> Reglas: nada de esto va a Git (`.env` está ignorado); nunca imprimir la llave de Evolution,
> el token del webhook ni números completos; **no tocar la instancia `booka-qa`** (es la de los
> recordatorios de QA). Antes de cualquier acción sobre Evolution de QA, decir qué instancia se
> toca y por qué.

## 1. Cómo se conecta

```
DEV local (api/worker)                         Servidor QA (174.138.92.121)
  api ──► host.docker.internal:18080 ──ssh -L──► Evolution (red booking-qa_whatsapp, :8080)
  api ◄── 127.0.0.1:8080 ◄──ssh -R (socket)──── booka-local-relay (socat) ◄── webhook de Evolution
```

- **Ida:** túnel `-L` desde `127.0.0.1:18080` a la IP del contenedor Evolution en la red
  `booking-qa_whatsapp` (`docker inspect booking-qa-evolution-1`).
- **Vuelta:** el sshd de QA tiene `GatewayPorts no` y el firewall bloquea contenedor → host, así
  que el túnel `-R` publica un **socket Unix** (`/home/deploy/booka-relay.sock`, solo `deploy`) y
  un contenedor temporal `booka-local-relay` (socat, sin capacidades, 32 MiB, uid de `deploy`) en
  la red de WhatsApp lo expone como `http://booka-local-relay:8099`. No se cambia la configuración
  del servidor.

## 2. Pasos

1. **`.env` local** (copia de respaldo antes). Variables, con la llave y la lista copiadas del
   `.env` de QA **sin imprimirlas** (`ssh … 'grep ^EVOLUTION_API_KEY= …' | cut -d= -f2-`) y un
   token nuevo (`openssl rand -hex 24`):
   `ASSISTANT_ENABLED=true`, `EVOLUTION_API_URL=http://host.docker.internal:18080`,
   `EVOLUTION_API_KEY=…`, `ASSISTANT_ALLOWLIST=…` (E.164, coma),
   `EVOLUTION_ASSISTANT_WEBHOOK_TOKEN=…`,
   `EVOLUTION_ASSISTANT_WEBHOOK_URL=http://booka-local-relay:8099/webhooks/evolution/assistant`.
   Si la base local está atrasada, usar una base nueva (`CREATE DATABASE booking_bot` +
   `postgis`, y `POSTGRES_DB=booking_bot`) en lugar de borrar la existente.
2. **Túnel** (en segundo plano):
   `ssh deploy@QA 'rm -f /home/deploy/booka-relay.sock'` y luego
   `ssh -N -o ExitOnForwardFailure=yes -o ServerAliveInterval=30 -L 127.0.0.1:18080:<IP evolution>:8080 -R /home/deploy/booka-relay.sock:127.0.0.1:8080 deploy@QA`.
3. **Relay en QA** (después del túnel, para que el socket exista):
   `docker run -d --rm --name booka-local-relay --network booking-qa_whatsapp --memory 32m --cap-drop ALL --read-only --user "$(id -u):$(id -g)" -v /home/deploy/booka-relay.sock:/relay.sock alpine/socat TCP-LISTEN:8099,fork,reuseaddr UNIX-CONNECT:/relay.sock`.
   Comprobar desde Evolution: `docker exec booking-qa-evolution-1 node -e 'fetch("http://booka-local-relay:8099/healthz")…'` → la versión local.
4. **DEV:** `task up`, `task migrate -- up`, reiniciar el worker; el log del worker muestra
   `"whatsapp assistant","enabled":true`.
5. **Dueño y negocio sintéticos:** registro, verificación por Mailpit, login y
   `POST /api/v1/businesses` (como `scripts/e2e-qa.sh`).
6. **Vincular:** `POST /api/v1/business/{id}/assistant/channel/link` con
   `{"acceptTerms":true,"termsVersion":"v1"}` (QR) o con `phoneNumber` (código de 8 caracteres).
   El QR vence en ~40 s y el código se renueva cada ~45 s: pedirlo cuando la persona ya tenga
   abierta la pantalla de WhatsApp. Luego `GET …/assistant/channel` hasta `CONNECTED`.
7. **Probar:** desde un número de la lista, escribir al número vinculado. Si no responde, el log
   de la API dice por qué (`assistant event ignored` / `assistant message dropped`, con `reason`).

## 3. Limpieza

1. En QA: `docker rm -f booka-local-relay`, `rm -f /home/deploy/booka-relay.sock`, y borrar la
   instancia `biz-<id>` de la prueba (`DELETE /instance/logout/…` y `/instance/delete/…`); confirmar
   con `fetchInstances` que `booka-qa` sigue igual.
2. Local: cerrar el túnel y restaurar el `.env` desde la copia.

## 4. Lo que encontró la primera prueba (2026-12-17)

- Evolution ata una instancia que espera vinculación a su primera sesión: tras un QR no da código
  hasta cerrar la sesión. Recrear la instancia no sirve (el borrado es asíncrono: 403 "ya existe").
- Tras cerrar la sesión, Evolution 2.4.0-rc2 queda con `isDeleting` y no reconecta al reinicio que
  pide WhatsApp justo después de vincular (código 515). Corregido en BOT1: la API cierra la sesión
  solo si hace falta para el código (nunca con el número ya vinculado) y, mientras el dueño vincula,
  `GET …/assistant/channel` reabre la sesión guardada si quedó cerrada.
- **Segunda prueba (BOT2a, en el celular):** ese arreglo no bastaba. `isDeleting` queda puesto para
  siempre tras el logout, así que Evolution tampoco reconecta en los cortes normales de WhatsApp
  (en los logs, más o menos cada hora), y deja `connecting` guardado: la API no lo veía. Corregido:
  la API ya no hace logout para vincular (borra y recrea la instancia, reintentando mientras
  Evolution libera el nombre), lee el estado en vivo (`connectionState`) y el monitor (cada 5
  minutos) reabre la sesión guardada de un número vinculado que quedó cerrado.

## BOT2: Claude en el montaje local

1. El usuario agrega `ANTHROPIC_API_KEY=…` a su `.env` local (nunca en Git ni en el chat). Opcional:
   `ASSISTANT_MODEL` (por defecto `claude-haiku-5-5`), `ASSISTANT_EFFORT` (`medium`).
2. `task migrate -- up` (migración 00058) y reconstruir: `docker compose … up -d --build api worker`.
3. El log del worker debe decir `"whatsapp assistant" … "ai":true`. Sin clave dice `"ai":false` y el
   asistente sigue con el menú de BOT1.
4. Cada mensaje de texto libre es una llamada facturada a Anthropic; el uso queda en
   `assistant_usage` (por negocio y mes).

## BOT3: agendar, cambiar y cancelar con botón

1. `task migrate -- up` (migraciones 00059 `created_via` y 00060 `assistant_proposals`) y
   reconstruir la API y el worker.
2. Desde el celular de prueba (número de cliente, no el del negocio): pedir una cita
   ("quiero un corte mañana a las 3"). Si el número es nuevo para el negocio, el asistente pide nombre
   y apellido. Llega el texto del modelo y después un resumen con **✅ Agendar / ✏️ Cambiar**.
3. Antes de tocar el botón no hay nada en `appointments`. Al tocar **Agendar**: cita
   `PENDING_CONFIRMATION` con `created_via = 'ASSISTANT'` y `created_by` vacío, cliente creado con el
   mismo origen, evento `CREATED` con actor `CUSTOMER` sin usuario, propuesta `ACCEPTED`. La cita se
   ve en el portal del negocio y genera las notificaciones de una reserva desde la app.
4. "Quiero cancelar mi cita" / "muévela a las 4": resumen con **Cancelar cita / No, mantenerla** o
   **Confirmar cambio / No, dejarla igual**; se aplican los plazos del negocio.
5. Verificaciones útiles (base DEV):
   `SELECT kind, result, error_code, expires_at FROM assistant_proposals ORDER BY created_at DESC LIMIT 5;`

## BOT4: bandeja del equipo

1. `task migrate -- up` (migración 00061) y reconstruir la API y el worker.
2. Desde el celular de prueba escribir **HUMANO** (o pedirle al asistente hablar con una persona).
   El asistente responde que avisó al equipo y deja de responder. En Mailpit llega el correo
   "Un cliente quiere hablar con una persona" a dueños, recepción y auxiliares (sin teléfono ni
   texto del cliente).
3. Sin el portal (lo hará el frontend), la bandeja se usa con la API y el token del dueño:
   - `GET /api/v1/business/{id}/assistant/conversations?status=WAITING` → la conversación y
     `waiting: 1`;
   - `POST …/conversations/{conv}/take` → a nombre del dueño;
   - `POST …/conversations/{conv}/messages` con `{"text":"…"}` → llega al celular desde el número
     del negocio; lo que el cliente conteste queda en `GET …/conversations/{conv}`;
   - `POST …/conversations/{conv}/release` → al cliente le llega "Te vuelve a atender el asistente"
     y el asistente responde de nuevo (y sabe lo que escribió el equipo).
4. Verificaciones útiles (base DEV):
   `SELECT status, taken_by_name, handoff_notified_at FROM assistant_conversations ORDER BY last_message_at DESC LIMIT 3;`
   `SELECT direction, author_name, left(body, 40) FROM assistant_messages ORDER BY created_at DESC LIMIT 6;`

## BOT2a: notas de voz

1. Poner `OPENAI_API_KEY=sk-…` en el `.env` local (nunca en Git ni en el chat); opcional
   `ASSISTANT_TRANSCRIBE_MODEL` (por defecto `gpt-transcribe`).
2. `task migrate -- up` (migración 00062) y reconstruir la API y el worker. En el log del worker,
   `whatsapp assistant … voice=true`.
3. Desde el celular de prueba mandar una nota de voz («quiero un corte mañana a las tres con…»):
   el asistente responde como si fuera texto. Una de más de 2 minutos recibe «dura más de 2
   minutos…».
4. Verificación (base DEV): el audio no se guarda, solo el texto, y la referencia se borra:
   `SELECT kind, transcript_state, audio_seconds, media IS NULL AS sin_referencia, left(body, 50) FROM assistant_messages WHERE kind = 'AUDIO' ORDER BY created_at DESC LIMIT 5;`
   `SELECT transcriptions, audio_seconds FROM assistant_usage;`
5. Evaluación con 60 notas sintéticas (cuesta dinero; las claves salen del `.env` sin mostrarlas):
   `go test -tags aieval -run TestVoiceEval -v -timeout 60m ./internal/modules/assistant/infrastructure/claude/`
   con `OPENAI_API_KEY`, `ANTHROPIC_API_KEY` y `EVAL_REPORT` con **ruta absoluta** (`go test` corre en la
   carpeta del paquete), p. ej. `$(pwd)/docs/testing/assistant-voice-eval-AAAA-MM-DD.md`. Los audios
   quedan en `EVAL_AUDIO_DIR` y no se vuelven a generar.

## BOT7: número de Meta en el montaje local

1. `.env` local: `WHATSAPP_ACCESS_TOKEN` (token del número de prueba, API Setup),
   `WHATSAPP_APP_SECRET`, `WHATSAPP_WEBHOOK_VERIFY_TOKEN` (aleatorio), `WHATSAPP_PHONE_NUMBER_ID`
   con un id ficticio distinto del de prueba (si fuera el mismo, el webhook lo mandaría a
   notificaciones) y `WHATSAPP_ALLOWLIST`. Nunca pegar el token ni el secreto en el chat.
2. La cuenta de prueba debe tener suscrita la app: `GET/POST /{waba}/subscribed_apps`.
3. El webhook de la app apunta al dominio de QA: con autorización, ruta temporal en
   `/opt/booking/qa/qa/Caddyfile` (`reverse_proxy /webhooks/whatsapp booka-local-relay:8099`,
   escribir con `cat > archivo` para conservar el inodo montado), `docker network connect
   booking-qa_default booka-local-relay`, `caddy validate` y reinicio de Caddy. Revertir igual.
4. Administrador sintético: `MSYS_NO_PATHCONV=1 docker exec booking-dev-api-1
   /usr/local/bin/api admin grant-platform-admin <correo>`; vincular con
   `PUT /api/v1/admin/businesses/{id}/assistant/meta-number`. El negocio necesita suscripción
   vigente para que responda la IA.
5. Desde Git Bash en Windows, enviar JSON con tildes desde Python (UTF-8), no con `curl -d`.
