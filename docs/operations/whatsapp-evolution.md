# WhatsApp con Evolution API (W1, ADR-0037)

Puente temporal mientras Meta aprueba el negocio (P17). Este backend usa **Evolution API**
(`evoapicloud/evolution-api` 2.3.8, licencia Apache 2.0 con condiciones adicionales) para enviar
los avisos de citas por WhatsApp desde el número dedicado de la plataforma.

- Perfil de Compose `whatsapp-evolution` (apagado por defecto), sin puerto publicado.
- Red `whatsapp` aislada: solo el worker llega a Evolution. Evolution no ve la API, Caddy, Mailpit,
  la base de Booka ni Booka Clínica.
- Solo se guarda la sesión del dispositivo vinculado: ni mensajes, ni contactos, ni chats.
- Los secretos se generan en el servidor y nunca se imprimen: `EVOLUTION_API_KEY` (≥ 32
  caracteres; sin ella el contenedor no arranca) y `EVOLUTION_DB_PASSWORD`.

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

  Evolution usa TLS contra la CA del clúster y como máximo 3 conexiones.
- **`.env`:** `COMPOSE_PROFILES=whatsapp-evolution`, `WHATSAPP_ENABLED=true`,
  `WHATSAPP_PROVIDER=evolution` y `EVOLUTION_API_KEY` generada en el servidor. Sin lista blanca:
  en producción se escribe a cualquier cliente.
- **Instancia:** `booka` (el valor por defecto de `EVOLUTION_INSTANCE` en PROD). Los pasos 3–5 son
  los de QA, con `INSTANCE=booka`.
- **Tope diario de arranque:** `WHATSAPP_DAILY_LIMIT=200` mientras el número es nuevo.

## Operación

- **Teléfono desvinculado** (log del worker: `whatsapp phone not linked: scan the QR again`): los
  mensajes esperan y se reintentan (8 intentos con backoff). Repetir el paso 4.
- **El celular del número dedicado** debe conectarse a internet al menos cada 14 días; si no,
  WhatsApp desvincula los dispositivos.
- **Número bloqueado por WhatsApp:** los envíos fallan. Apagar WhatsApp (`WHATSAPP_ENABLED=false`
  y recrear el worker; el correo sigue) hasta vincular otro número.
- **Volver a Meta** (cuando apruebe): `WHATSAPP_PROVIDER=meta` con sus credenciales, quitar
  `whatsapp-evolution` de `COMPOSE_PROFILES`, `docker compose up -d --remove-orphans`. Luego, si se
  quiere, `docker compose rm -sf evolution evolution-db` y borrar sus volúmenes.
- **Respaldo:** la sesión no se respalda. Si se pierde el volumen, se repite el paso 4.
- **Vulnerabilidades conocidas:** Trivy (2026-12-15) encuentra 16 CRITICAL y 359 HIGH con arreglo
  en la imagen 2.3.8 (dependencias de Node, ffmpeg de Alpine y Baileys:
  CVE-2026-48063, falsificación de mensajes recibidos). Mitigación: red aislada, sin puerto, sin
  capacidades, sin leer mensajes entrantes. Revisar cada nueva versión estable de Evolution y
  actualizar el digest.
