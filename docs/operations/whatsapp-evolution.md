# WhatsApp con Evolution API (W1, ADR-0037; botones W2, ADR-0038)

Puente temporal mientras Meta aprueba el negocio (P17). Este backend usa **Evolution API**
(`evoapicloud/evolution-api` **2.4.0-rc2**, licencia Apache 2.0 con condiciones adicionales) para
enviar los avisos de citas por WhatsApp desde el número dedicado de la plataforma. Con
`EVOLUTION_BUTTONS=true` los mensajes llevan 3 botones de respuesta (Confirmar, Cambiar hora,
Cancelar); si no, enlaces en el texto.

- Perfil de Compose `whatsapp-evolution` (apagado por defecto), sin puerto publicado.
- Red `whatsapp`: el worker llama a Evolution y Evolution llama solo al webhook interno de la API
  (`http://booka-api:8080/webhooks/evolution`, con secreto; Caddy lo bloquea desde internet).
  Evolution no ve Caddy, Mailpit, la base de Booka ni Booka Clínica.
- **La 2.4 exige una licencia gratuita activada** (sección "Licencia"): sin ella responde 503 a
  todo y los mensajes esperan en la cola.
- Solo se guarda la sesión del dispositivo vinculado: ni mensajes, ni contactos, ni chats.
- Los secretos se generan en el servidor y nunca se imprimen: `EVOLUTION_API_KEY` (≥ 32
  caracteres; sin ella el contenedor no arranca), `EVOLUTION_DB_PASSWORD` y
  `EVOLUTION_WEBHOOK_TOKEN` (W2).

## QA (174.138.92.121, `/opt/booking/qa`)

**1. Variables en el `.env`** (0600). Los secretos se generan ahí mismo y no se muestran:

```bash
cd /opt/booking/qa
cp -p .env .env.bak-before-evolution
{
  echo "COMPOSE_PROFILES=whatsapp-evolution"
  echo "WHATSAPP_PROVIDER=evolution"
  echo "EVOLUTION_API_KEY=$(openssl rand -hex 32)"
  echo "EVOLUTION_DB_PASSWORD=$(openssl rand -hex 24)"
} >> .env
# WHATSAPP_ALLOWLIST=+57… (E.164, separados por coma): los únicos números que reciben en QA.
```

**2. Levantar** Evolution, su base y el worker con la nueva configuración:

```bash
docker compose up -d evolution-db evolution worker
docker compose logs --tail 20 evolution   # "Repository:Prisma - ON"
```

**3. Crear la instancia** (nombre `booka-qa`, el de `EVOLUTION_INSTANCE`). Solo se imprime el
código HTTP: la respuesta trae el token de la instancia.

```bash
docker compose exec -T -e INSTANCE=booka-qa evolution node -e '
fetch("http://localhost:8080/instance/create", {method: "POST",
  headers: {apikey: process.env.AUTHENTICATION_API_KEY, "Content-Type": "application/json"},
  body: JSON.stringify({instanceName: process.env.INSTANCE, integration: "WHATSAPP-BAILEYS", qrcode: false})
}).then(r => console.log("create HTTP", r.status))'
```

**4. Vincular el número** con un código de emparejamiento (sin QR). El código dura poco: se
escribe de inmediato en el celular del número dedicado, en **WhatsApp → Dispositivos vinculados
→ Vincular un dispositivo → Vincular con el número de teléfono**.

```bash
docker compose exec -T -e INSTANCE=booka-qa -e NUMBER=57XXXXXXXXXX evolution node -e '
fetch(`http://localhost:8080/instance/connect/${process.env.INSTANCE}?number=${process.env.NUMBER}`,
  {headers: {apikey: process.env.AUTHENTICATION_API_KEY}})
.then(r => r.json()).then(j => console.log("pairing code:", j.pairingCode || j.message || "-"))'
```

**5. Comprobar** el estado (`open` = vinculado) y el log del worker:

```bash
docker compose exec -T -e INSTANCE=booka-qa evolution node -e '
fetch(`http://localhost:8080/instance/connectionState/${process.env.INSTANCE}`,
  {headers: {apikey: process.env.AUTHENTICATION_API_KEY}}).then(r => r.json()).then(j => console.log(j.instance.state))'
docker compose logs worker | grep -i "whatsapp"   # "whatsapp sender" provider=evolution; "whatsapp phone linked"
```

**6. Activar la licencia** (una vez por base de Evolution; sección "Licencia").

**7. Botones de respuesta (W2).** El secreto del webhook lo leen la API y el worker:

```bash
{
  echo "EVOLUTION_BUTTONS=true"
  echo "EVOLUTION_WEBHOOK_TOKEN=$(openssl rand -hex 32)"
} >> .env
docker compose up -d api worker
docker compose logs worker | grep -i "whatsapp"   # buttons=true; sin "whatsapp webhook not configured"
```

## Licencia (Evolution 2.4)

Gratuita, con una cuenta de Evolution Foundation a nombre del operador. Queda guardada en la base
de Evolution, así que hay que repetir la activación si esa base se borra o se restaura un respaldo
anterior. Estado: `GET /license/status` (sin autenticación, solo dentro de la red).

- **Automática:** si el correo del operador ya se registró una vez, basta con poner
  `EVOLUTION_OPERATOR_EMAIL=<correo>` en el `.env` del servidor (nunca en Git) y recrear Evolution
  (`docker compose up -d evolution`).
- **Manual** (la primera vez). Desde el computador del operador, abrir un túnel al contenedor y
  pedir el enlace de registro. El enlace vence en 30 minutos:

  ```bash
  ip=$(ssh deploy@<servidor> 'docker inspect -f "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}" <proyecto>-evolution-1')
  ssh -f -N -M -S ~/.ssh/evo-lic -L 18080:$ip:8080 deploy@<servidor>
  curl -s "http://127.0.0.1:18080/license/register?redirect_uri=http%3A%2F%2Flocalhost%3A18080%2Flicense%2Factivate"
  # abrir register_url en el navegador de ese mismo computador, registrarse;
  # la página vuelve a localhost:18080/license/activate?code=… → "License activated successfully!"
  curl -s http://127.0.0.1:18080/license/status   # {"status":"active",…}
  ssh -S ~/.ssh/evo-lic -O exit deploy@<servidor>
  ```

- Evolution reporta a `license.evolutionfoundation.com.br` cada 30 minutos: cuántos mensajes
  envió, la versión, las funciones en uso y la IP del servidor. No se puede apagar (ADR-0038).

## PROD (64.225.24.107, `/opt/booking/prod`)

Solo con autorización del usuario y después de validar en QA. Diferencias:

- **Base de datos:** se crea en el clúster administrado, como base propia `evolution` con su usuario
  `evolution`. La contraseña va directo al `.env`, sin mostrarse:

  ```bash
  doctl --context booking-prod databases db create <cluster-id> evolution
  doctl --context booking-prod databases user create <cluster-id> evolution --output json \
    | jq -r '.[0].password' | ssh deploy@64.225.24.107 \
      'umask 077; read -r p; echo "EVOLUTION_DB_PASSWORD=$p" >> /opt/booking/prod/.env'
  ```

  El usuario `evolution` debe ser dueño de su base (Prisma crea el esquema `evolution_api`). Con la
  URI del administrador (`/opt/booking/secrets/doadmin.url`, sin imprimirla):
  `ALTER DATABASE evolution OWNER TO evolution`.

  Evolution usa TLS contra la CA del clúster y como máximo 3 conexiones.
- **`.env`:** `COMPOSE_PROFILES=whatsapp-evolution`, `WHATSAPP_ENABLED=true`,
  `WHATSAPP_PROVIDER=evolution` y `EVOLUTION_API_KEY` generada en el servidor. Sin lista blanca:
  en producción se escribe a cualquier cliente.
- **Instancia:** `booka` (el valor por defecto de `EVOLUTION_INSTANCE` en PROD). Los pasos 3–5 son
  los de QA, con `INSTANCE=booka`.
- **Tope diario de arranque:** `WHATSAPP_DAILY_LIMIT=200` mientras el número es nuevo.
- **Licencia:** automática con `EVOLUTION_OPERATOR_EMAIL` si el correo ya se registró; si no (así
  fue el 2026-12-15: QA se activó a mano y no guardó el correo), manual con el túnel de la sección
  "Licencia", con `<proyecto>` = `booking-prod`.
- **Botones:** paso 7 de QA, con un `EVOLUTION_WEBHOOK_TOKEN` propio de PROD (nunca el de QA).
- **Un número, una instancia:** el número dedicado se vincula solo a PROD. Si también estuviera
  vinculado a QA, la instancia de QA recibiría los toques de los clientes reales (números y nombres
  en sus logs). Desvincular QA (`DELETE /instance/logout/booka-qa`) y apagar su WhatsApp con
  `WHATSAPP_ENABLED=false` en su `.env` (`docker compose up -d api worker`).
- **Orden:** primero desplegar el código (`qa → main`, `release-prod`), luego el `.env`, levantar
  `evolution`, licencia, instancia, vincular y, al final, `WHATSAPP_ENABLED=true`
  (`docker compose up -d api worker`). Log del worker esperado: `"buttons":true`,
  "whatsapp phone linked" y nada de "webhook not configured".
- **Estado (2026-12-15):** en PROD con 2.4.0-rc2 (P63), licencia activa, instancia `booka`
  vinculada, botones encendidos, tope diario 200.

## Operación

- **Alerta por correo (2026-12-17):** el worker revisa la instancia cada 5 minutos. Si dos
  revisiones seguidas fallan (teléfono no vinculado o Evolution inaccesible), escribe una vez a
  `OPS_ALERT_EMAIL` ("[Booka production] WhatsApp desconectado", con la causa y desde cuándo), y
  otra vez cuando vuelve a funcionar. Sin repetir el aviso en cada revisión; si el correo no sale,
  lo intenta en la siguiente. El correo va por el SMTP del ambiente (Resend en PROD). Activarla:
  `OPS_ALERT_EMAIL=<correo>` en el `.env` (nunca en Git) y `docker compose up -d worker`; el log
  del worker dice `"whatsapp monitor"` con `"email_alerts":true`.
- **Teléfono desvinculado** (log del worker: `whatsapp phone not linked: scan the QR again`): los
  mensajes esperan y se reintentan (8 intentos con backoff). Repetir el paso 4. Si el motivo en el
  log de Evolution es `device_removed` (401), el dispositivo se quitó desde el celular o lo quitó
  WhatsApp (incidente del 2026-12-17: unos 6 minutos sin servicio).
- **El celular se queda en "Iniciando sesión" o dice "código incorrecto":** no pedir otro código con
  `logout` en medio. Tras emparejar, WhatsApp cierra la conexión (`stream errored out`, 515) y
  Evolution debe reconectarse; si la instancia se marcó como cerrada, lo omite ("Instance is being
  deleted/ended") y la sesión queda inválida (401). Arreglo: borrar la instancia
  (`DELETE /instance/delete/<instancia>`), crearla de nuevo (paso 3), limpiar los dispositivos
  vinculados en el celular y pedir un solo código (paso 4) con el celular listo para escribirlo.
- **El celular del número dedicado** debe conectarse a internet al menos cada 14 días; si no,
  WhatsApp desvincula los dispositivos.
- **Número bloqueado por WhatsApp:** los envíos fallan. Apagar WhatsApp (`WHATSAPP_ENABLED=false`
  y recrear el worker; el correo sigue) hasta vincular otro número.
- **Volver a Meta** (cuando apruebe): `WHATSAPP_PROVIDER=meta` con sus credenciales, quitar
  `whatsapp-evolution` de `COMPOSE_PROFILES`, `docker compose up -d --remove-orphans`. Luego, si se
  quiere, `docker compose rm -sf evolution evolution-db` y borrar sus volúmenes.
- **Respaldo:** la sesión no se respalda. Si se pierde el volumen, se repite el paso 4. La
  licencia vive en la base de Evolution; si se restaura, repetir el paso 6.
- **Evolution responde 503 `LICENSE_REQUIRED`:** la licencia no está activa (base nueva o
  restaurada). Los mensajes esperan en la cola; activar (sección "Licencia").
- **Volver a enlaces:** `EVOLUTION_BUTTONS=false` y `docker compose up -d worker`. El webhook
  queda configurado en Evolution pero ya no llegan respuestas a botones.
- **Volver a la 2.3.8:** la 2.4 cambia la base de Evolution (migraciones). Hay que restaurar un
  respaldo completo de esa base tomado antes del cambio, después de borrar su esquema
  `evolution_api`. Restaurar encima con `--clean` deja tablas de la 2.4 y hace fallar las
  migraciones al volver a la 2.4. Sin respaldo, borrar la base y vincular de nuevo (pasos 3–4).
- **Datos en los logs:** la 2.4 imprime cada mensaje entrante (número y nombre del cliente) en su
  log. No compartir los logs de Evolution; se borran con la rotación de Docker.
- **Vulnerabilidades conocidas:** Trivy (2026-12-15) encuentra en la 2.4.0-rc2 13 CRITICAL y 275
  HIGH con arreglo (dependencias de Node, librerías de Alpine y Baileys: CVE-2026-48063,
  falsificación de mensajes recibidos). Mitigación: red `whatsapp` sin la base de Booka, sin puerto,
  sin capacidades; de lo entrante solo se procesan respuestas a botones autenticadas por código.
  Pasar a la 2.4 estable cuando salga y actualizar el digest.
