# Despliegue PROD

Estado: **Fase 13 en curso** (plan: `docs/plan/phase13-plan.md`). Ambiente creado 2026-12-13/14;
stack, scripts y workflow en este documento. **Datos reales**: ningún dato sintético en PROD y
ningún dato de PROD fuera de él.

## 1. Recursos (DigitalOcean, proyecto `booking-platform`)

| Recurso | Detalle |
|---|---|
| Droplet `booking-prod` | `s-2vcpu-4gb`, `nyc3`, Ubuntu 24.04, IP `64.225.24.107`, backups semanales del Droplet, monitoring |
| PostgreSQL administrado `booking-prod-db` | PostgreSQL 17, `db-s-1vcpu-1gb`, misma VPC; *trusted sources*: solo `booking-prod`. Bases `booking` y `clinical`, roles `<app>_migrator` (dueño) y runtime (DML): `booking_runtime`, y `app_runtime` en `clinical` (el nombre que usan sus migraciones; sin `DELETE`). Backups diarios y recuperación a un punto en el tiempo (7 días) de DO |
| Spaces `booking-prod-backups` | `nyc3`, privado. Llave `booking-prod-backups-rw` limitada al bucket |
| DNS (GoDaddy) | `booka.com.co`, `www`, `app`, `admin`, `clinica`, `api`, `api-clinica` → `64.225.24.107` |
| Correo | Resend, dominio `booka.com.co` verificado (DKIM `resend._domainkey`, SPF/MX en `send`), sin seguimiento de aperturas ni clics |

Secretos en el servidor (dueño `deploy`, 0600), nunca en Git ni en el chat:

| Archivo | Contenido |
|---|---|
| `/opt/booking/secrets/doadmin.url` | URI privada del administrador del clúster (solo preparación y emergencias) |
| `/opt/booking/secrets/booking-db.env`, `clinical-db.env` | Contraseñas de los roles (`deploy/server/prod-db-setup.sh`) |
| `/opt/booking/secrets/do-ca.crt` (0644) | CA del clúster: las aplicaciones conectan con `sslmode=verify-full` |
| `/opt/booking/secrets/spaces.env` | Llave limitada de Spaces |
| `/opt/booking/prod/.env` | Configuración de Booka PROD (`deploy/server/prod-env.sh`) |

## 2. Diferencias con QA

| | QA | PROD |
|---|---|---|
| Base de datos | Contenedor PostGIS | Clúster administrado, TLS `verify-full` por la red privada |
| Correo | Mailpit (nada sale) | Resend por SMTP (TLS implícito, puerto 2465: DO bloquea 25/465/587) |
| Pagos | Wompi sandbox | `none` hasta cargar las llaves de producción de Wompi; luego `wompi` |
| WhatsApp | Número de prueba + lista blanca | Apagado hasta la verificación de Meta (P17) |
| Booka Clínica | Otro servidor (`medical-qa`) | Mismo servidor, su propio proyecto Compose unido a la red `booking-prod_default`; este Caddy atiende `api-clinica` (alias `clinical-api`). Compose le da también el alias `api` en esa red, por eso Caddy, el webhook de Evolution y las webs (`API_INTERNAL_URL`) usan `booka-api` para Booka, nunca `api` (incidente del 2026-12-17). La CI rechaza `api:8080` en la pila PROD, los dos `deploy.sh` hacen rollback si un alias apunta a dos contenedores (salvo `web`) y `prod-uptime` (`public-pages`) avisa si las páginas públicas no coinciden con la API |
| Despliegue | Automático en cada merge a `qa` | **Manual** (`release-prod`), solo una versión ya validada en QA y presente en `main` |
| HSTS | Sin subdominios (DuckDNS) | `includeSubDomains` (zona propia) |
| Respaldos | Locales en el Droplet | PITR del clúster + copia diaria cifrada (age) en Spaces, 30 días |

`deploy.sh` y `web-deploy.sh` son los mismos de QA: leen el ambiente de
`/etc/booking/environment` (`prod` en este servidor; sin el archivo, `qa`).

## 3. Preparación única del servidor

Hecho: `bootstrap.sh` (usuario `deploy`, ufw 22/80/443, fail2ban, actualizaciones automáticas,
Docker, swap), `prod-db-setup.sh`, `prod-env.sh`. Falta, una sola vez:

```bash
HOST=64.225.24.107
# 1. Ambiente del servidor (root) y age para cifrar los respaldos
ssh deploy@$HOST 'sudo mkdir -p /etc/booking && echo prod | sudo tee /etc/booking/environment >/dev/null \
  && sudo apt-get install -y age'
# 2. Scripts (root, 0755): despliegue del backend, de los portales y respaldos
for pair in deploy.sh:booking-deploy web-deploy.sh:booka-web-deploy backup-prod.sh:booking-backup; do
  ssh deploy@$HOST "sudo install -m 0755 -o root -g root /dev/stdin /usr/local/bin/${pair#*:}" \
    < "deploy/server/${pair%%:*}"
done
# 3. Respaldo diario (03:15 UTC)
for u in booking-backup.service booking-backup.timer; do
  ssh deploy@$HOST "sudo install -m 0644 /dev/stdin /etc/systemd/system/$u" < deploy/server/systemd/$u
done
ssh deploy@$HOST 'sudo systemctl daemon-reload && sudo systemctl enable --now booking-backup.timer'
```

### 3.1 Llave de cifrado de los respaldos (age)

La llave **privada** la guarda el usuario fuera del servidor (gestor de contraseñas y una copia
impresa o en USB): sin ella los respaldos de Spaces no se pueden leer, y con ella sola tampoco
(hace falta la llave de Spaces). El servidor solo tiene la pública:

```bash
# En el equipo del usuario (Docker): genera la pareja; NO compartir booka-backup-key.txt
docker run --rm alpine:3.22 sh -c 'apk add -q age && age-keygen' > booka-backup-key.txt
grep -o 'age1[0-9a-z]*' booka-backup-key.txt | ssh deploy@$HOST 'cat > /opt/booking/prod/backup-recipient.txt'
# Spaces borra lo que tenga más de 30 días. La llave limitada del servidor NO puede cambiar la
# configuración del bucket (AccessDenied): ejecutarlo una vez con una llave de acceso total
# temporal (en spaces.env o con --env-file) y borrar esa llave después.
ssh deploy@$HOST 'booking-backup lifecycle'
```

### 3.2 Secretos que pone el usuario en `/opt/booking/prod/.env`

```bash
ssh -t deploy@$HOST 'nano /opt/booking/prod/.env'
```

| Variable | Origen | Obligatoria |
|---|---|---|
| `RESEND_API_KEY` | Resend → API Keys → *Sending access*, dominio `booka.com.co` | Sí (sin ella la API no arranca) |
| `WOMPI_PUBLIC_KEY`, `WOMPI_PRIVATE_KEY`, `WOMPI_EVENTS_SECRET`, `WOMPI_INTEGRITY_SECRET` + `PAYMENT_GATEWAY=wompi` | Panel de Wompi, modo producción | Para cobrar |
| `WHATSAPP_*` + `WHATSAPP_ENABLED=true` | Meta (app y número de producción) | Para WhatsApp |
| `CLINICAL_TOKEN_KEY_ID`, `CLINICAL_TOKEN_SIGNING_KEY`, `CLINICAL_ANCHOR_PUBLIC_KEY` | Generadas para PROD (`docs/operations/prod-deployment.md` de `clinical-platform-backend`, §4) | Para Booka Clínica |

Tras cambiar el `.env`: `cd /opt/booking/prod && docker compose up -d api worker`.

### 3.3 Llaves de CI

Como en QA (`qa-deployment.md` §Llave de CI), con llaves **nuevas**, exclusivas de PROD:

- Backend: `restrict,command="/usr/local/bin/booking-deploy" ssh-ed25519 … github-actions-prod-deploy`
  en `~deploy/.ssh/authorized_keys`; secretos `PROD_SSH_KEY` y `PROD_SSH_KNOWN_HOSTS` y variable
  `PROD_SSH_HOST` en el GitHub Environment **`prod`**.
- Frontend: `restrict,command="/usr/local/bin/booka-web-deploy" … github-actions-frontend-prod`
  y sus secretos en el repositorio del frontend (lo configura su agente).

## 4. Primer despliegue (manual)

`booking-deploy` exige una imagen anterior en `.env`; la primera vez se hace a mano con la imagen
**validada en QA** (`qa-<sha>` de GHCR, después de `qa → main`):

```bash
V=<sha de 7>; IMG=ghcr.io/lhbotero1985/booking-platform-backend:qa-$V
gh auth token | docker login ghcr.io -u <usuario> --password-stdin && docker pull $IMG && docker logout ghcr.io
docker save $IMG | gzip | ssh deploy@$HOST 'gunzip | docker load'
ssh deploy@$HOST "cd /opt/booking/prod && cid=\$(docker create $IMG) && docker cp \$cid:/deploy/prod/. . \
  && docker rm \$cid && sed -i 's#^API_IMAGE=.*#API_IMAGE=$IMG#' .env \
  && docker compose run --rm migrate up && docker compose up -d"
ssh deploy@$HOST 'curl -s 127.0.0.1:8080/readyz; curl -s https://api.booka.com.co/healthz'
```

**PROD arranca vacío (regla del usuario, 2026-12-14).** No se copia nada de QA: ni la base ni
las imágenes ni los respaldos. Solo se aplican las migraciones, que crean la estructura y cargan
catálogos de referencia (países, divisiones, ciudades, tipos de negocio, planes). Ningún negocio,
usuario, cliente ni cita de las pruebas de QA. Comprobación tras el primer `migrate up` (todo en 0):

```bash
ssh deploy@$HOST '. /opt/booking/secrets/booking-db.env; H=$(sed "s#.*@##; s#/.*##" /opt/booking/secrets/doadmin.url);
  PGPASSWORD=$MIGRATOR_PASSWORD docker run --rm -e PGPASSWORD -v /opt/booking/secrets/do-ca.crt:/ca.crt:ro postgres:17-alpine \
  psql "host=${H%:*} port=${H##*:} dbname=booking user=booking_migrator sslmode=verify-full sslrootcert=/ca.crt" -At \
  -c "select (select count(*) from businesses),(select count(*) from users),(select count(*) from customers),(select count(*) from appointments)"'
```

Administrador de la plataforma (la cuenta debe existir y tener el correo verificado; queda
auditado):

```bash
ssh deploy@$HOST 'cd /opt/booking/prod && docker compose exec api /usr/local/bin/api admin grant-platform-admin EMAIL'
```

## 5. Despliegues siguientes

1. La versión se valida en QA (E2E).
2. PR `qa` → `main` con **merge commit** (no *squash*: el commit desplegado en QA debe quedar en
   la historia de `main`) — requiere autorización.
3. `gh workflow run release-prod --ref main -f version=<sha de 7 del despliegue de QA>`.

`release-prod` comprueba que el commit esté en `main` y que QA tenga un despliegue exitoso de él,
etiqueta la misma imagen como `prod-<sha>` (no la recompila; GHCR la conserva) y llama a
`booking-deploy`: pg_dump previo, migraciones, reinicio, pruebas de humo y **rollback automático**.

## 6. Respaldos y recuperación

| Caso | Cómo |
|---|---|
| Error de datos reciente (≤ 7 días) | **PITR del clúster**: panel → `booking-prod-db` → *Backups* → restaurar a un momento en un clúster nuevo; revisar y cambiar `DB_HOST` |
| Antes de cada despliegue | `/opt/booking/prod/backups/predeploy-*.dump` (se conservan 5) |
| Pérdida del clúster o de la cuenta | Spaces `booking/db/daily-*.dump.age` (30 días): bajar, `age --decrypt -i booka-backup-key.txt`, `pg_restore --no-owner --no-acl` en una base nueva preparada con `prod-db-setup.sh` |
| Imágenes | Spaces `booking/media/media-*.tar.gz.age` |

`booking-backup verify` restaura el último dump en un contenedor desechable y compara tablas y
versión de migración (lo hace solo los domingos). Probar una restauración completa desde Spaces
antes de abrir (13.5).

## 7. Monitoreo

`prod-uptime` (GitHub Actions, cada 15 min, desde `main`): `/readyz` de Booka y Booka Clínica y
vigencia ≥ 14 días de los certificados de los 7 dominios. Un fallo avisa al dueño del repositorio.
WhatsApp (Evolution): el worker lo revisa cada 5 minutos y escribe a `OPS_ALERT_EMAIL` si se
desconecta y cuando vuelve (`whatsapp-evolution.md`, "Operación").
Gráficas del Droplet: monitoring de DigitalOcean. Respaldos: `last-backup` en
`/opt/{booking,clinical}/prod/backups/` y `systemctl list-timers`.

## 8. Registro

`/opt/booking/prod/deployments.log` y el resumen de cada ejecución de `release-prod`.
