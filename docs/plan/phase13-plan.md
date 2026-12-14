# Fase 13 — Producción en DigitalOcean (`booka.com.co`)

Estado: **En ejecución (aprobada 2026-12-12).** Orden acordado con el usuario:
primero el ambiente, después los despliegues.

## 1. Decisiones del usuario (2026-12-12)

| Tema | Decisión |
|---|---|
| Servidor | Un Droplet nuevo, `s-2vcpu-4gb` (2 vCPU, 4 GB, 80 GB de disco), `nyc3`, Ubuntu 24.04, US$ 24/mes |
| PostgreSQL | **Administrado** (DO Managed PostgreSQL 17, `db-s-1vcpu-1gb`, `nyc3`, misma VPC): cambio del usuario 2026-12-14, P18. Una base `booking` y otra `clinical` en el mismo clúster, con usuarios separados. Sin Volume |
| Respaldos | Base: backups diarios y recuperación a un punto en el tiempo (7 días) de DO. **Spaces**: copia diaria cifrada de las bases (30 días, fuera del clúster) y de las imágenes. **Backups del Droplet** (imagen semanal) |
| Correo | **Resend** por SMTP (P13) con el dominio `booka.com.co` |
| Booka Clínica | **Sale en la fase 13**, en el mismo servidor |
| Llaves Wompi de producción | Las pone el usuario en el servidor (P47) |

Medición en QA (2026-12-12, sin carga): Booka (API, worker, PostgreSQL, Caddy, 3 portales)
≈ 770 MB; Booka Clínica (API, worker, PostgreSQL, Caddy) ≈ 540 MB. 4 GB deja margen para la
caché de PostgreSQL con datos reales. Si en producción se supera el 70 % de RAM sostenido, se
pasa a `s-4vcpu-8gb` (US$ 48) con un resize de CPU/RAM (reversible).

## 2. Costo mensual estimado

| Recurso | Costo |
|---|---|
| Droplet `s-2vcpu-4gb` | US$ 24 |
| Backups del Droplet (semanal, 20 %) | US$ 4,80 |
| PostgreSQL administrado (1 GB) | US$ 15 |
| Spaces (250 GB incluidos) | US$ 5 |
| Resend | US$ 0 (plan gratis: 3.000 correos/mes, **100/día**) o US$ 20 (Pro, 50.000/mes) |
| **Total** | **≈ US$ 49** (≈ US$ 69 con Resend Pro) |

El tope de 100 correos al día del plan gratis de Resend alcanza para el piloto (3–5 negocios);
al crecer se pasa a Pro.

## 3. Topología

```mermaid
flowchart TB
    Internet -->|443/80| CADDY
    subgraph D[Droplet booking-prod · ufw: 22, 80, 443]
      CADDY[caddy · TLS Let's Encrypt] --> API[booka api]
      CADDY --> WEB[portales web: business, admin, clinical]
      CADDY --> CAPI[clinical api]
      MEDIA[(imágenes en disco)]
    end
    subgraph M[Managed PostgreSQL booking-prod-db · solo acepta booking-prod]
      PG[(base booking)]
      CPG[(base clinical)]
    end
    API --> PG
    WORKER[booka worker] --> PG
    CAPI --> CPG
    CWORKER[clinical worker] --> CPG
    API --> MEDIA
    D -->|pg_dump cifrado, diario| SPACES[(Spaces booking-prod-backups)]
    GH[GitHub Actions · release-prod manual] -->|SSH, digest validado en QA| D
```

- **Dos bases en el mismo clúster administrado** (`booking` y `clinical`), cada una con su par
  de roles (`<app>_migrator` dueño y un runtime para la aplicación: `booking_runtime`; en
  `clinical`, `app_runtime`, el nombre al que otorgan sus migraciones). Ningún rol puede
  conectarse a la base del otro ni a `defaultdb` (verificado 2026-12-14). El runtime de `clinical`
  no tiene `DELETE`. Booka nunca lee datos clínicos (ADR-0029). Conexión por la red privada con
  `sslmode=verify-full` (CA del clúster). Límite del plan de 1 GB: ≈ 22 conexiones para todo el clúster: los pools
  de API y worker de ambas aplicaciones deben sumar menos que eso.
- **Un solo Caddy** (el del stack de Booka) atiende todos los dominios; Clínica se une a su red
  Docker. En QA cada uno tiene su servidor y su Caddy; en PROD se comparte para ahorrar.
- Las imágenes son las **mismas validadas en QA** (promoción por digest, sin recompilar).

### Dominios (GoDaddy → IP del Droplet)

| Dominio | Servicio |
|---|---|
| `booka.com.co`, `www.booka.com.co` | Redirección a `app.booka.com.co` (hasta que exista una página pública) |
| `app.booka.com.co` | Portal de negocios y clientes (+ `/api/*` del mismo origen) |
| `admin.booka.com.co` | Portal de administración (sin MFA por ahora, P32) |
| `clinica.booka.com.co` | Portal de Booka Clínica |
| `api.booka.com.co` | API de Booka (app móvil, webhooks de Wompi y WhatsApp) |
| `api-clinica.booka.com.co` | API de Booka Clínica |

Correo (Resend): registros SPF/DKIM que entrega Resend (subdominio `send.booka.com.co` y
`resend._domainkey`) + DMARC (`_dmarc`, empezar en `p=none` y subir a `quarantine`).

## 4. Etapas

### 13.1 Ambiente (recursos con costo; autorizado por el usuario 2026-12-12)

| # | Tarea | Quién |
|---|---|---|
| 1 | Crear Droplet `booking-prod` (`s-2vcpu-4gb`, `nyc3`, Ubuntu 24.04, backups + monitoring, llave SSH del administrador) ✅ 2026-12-13, IP `64.225.24.107` | Claude (MCP de DigitalOcean) |
| 2 | ~~Volume~~ → PostgreSQL administrado `booking-prod-db` ✅ 2026-12-14 (Claude, `doctl`) | Claude |
| 3 | Crear Spaces `booking-prod-backups` en `nyc3` (privado) y una llave de acceso limitada a ese bucket ✅ 2026-12-14 | Claude (`doctl` 2.18 + aws-cli en el servidor) |
| 4 | Registros A en GoDaddy para los dominios de §3 ✅ 2026-12-14 | Usuario |
| 5 | Dominio en Resend (verificado ✅ 2026-12-14) y registros SPF/DKIM/DMARC en GoDaddy | Claude (conector Resend) + usuario (GoDaddy) |

### 13.2 Preparación del servidor

`deploy/server/bootstrap.sh` (el mismo de QA): usuario `deploy`, SSH solo con llave, `ufw`,
`fail2ban`, `unattended-upgrades`, Docker, 2 GB de swap. ✅ 2026-12-13. Verificación: login sin
contraseña rechazado, root por SSH rechazado, puertos abiertos solo 22/80/443.

Base administrada ✅ 2026-12-14: roles, bases y extensiones con `prod-db-setup` (one-off, desde el
servidor); contraseñas generadas en el servidor en `/opt/booking/secrets/*.env` (0600); la URI de
`doadmin` en `/opt/booking/secrets/doadmin.url` (0600). Trusted sources: solo `booking-prod`.

### 13.3 Código (PR en backend y PR en clinical-platform-backend)

Backend ✅ 2026-12-14 (rama `feature/phase13-prod-stack`; detalle y comandos en
`docs/operations/prod-deployment.md`):
- `deploy/compose/docker-compose.prod.yml`: API, worker y Caddy; sin base ni Mailpit. La base es
  el clúster administrado por la red privada con TLS `verify-full` (CA del clúster montada);
  pools 5 (API) + 4 (worker) + 2 (migraciones). Resend por SMTP (2465, TLS implícito; DO bloquea 25/465/587).
  `PAYMENT_GATEWAY=none` hasta cargar las llaves de Wompi; WhatsApp apagado hasta Meta.
- `deploy/compose/prod/Caddyfile`: los 7 dominios, HSTS con `includeSubDomains`, redirección de
  `booka.com.co`/`www` a `app`, `api-clinica` → `clinical-api:8080` (proyecto de Clínica en la
  misma red). `prod/web/docker-compose.yml` para los portales.
- La imagen lleva los stacks QA **y** PROD (`/deploy/prod`): PROD promueve la imagen de QA.
- `deploy.sh` y `web-deploy.sh`: un solo script por servidor; el ambiente sale de
  `/etc/booking/environment` (sin el archivo = QA, sin cambios para QA). En PROD el pg_dump previo
  va contra el clúster.
- `deploy/server/prod-env.sh` (`.env` con lo de la base; secretos de terceros vacíos),
  `deploy/server/backup-prod.sh` (pg_dump + imágenes, cifrado con age, Spaces, 30 días; verificación
  semanal en un contenedor desechable), `prod-db-setup.sh`.
- `.github/workflows/release-prod.yml`: manual desde `main`; exige el commit en `main` y un
  despliegue exitoso en QA; etiqueta la misma imagen `prod-<sha>` y llama a `booking-deploy`.

Clinical ✅ 2026-12-14 (rama `feature/phase13-prod-stack` de `clinical-platform-backend`, su
`docs/operations/prod-deployment.md`): compose de PROD sin Caddy ni simuladores, unido a
`booking-prod_default` con el alias `clinical-api`, puerto local 8081, `TRUSTED_PROXIES` = Caddy de
Booka (`172.30.1.10`), IHCE/MUV `off`, base `clinical` del clúster (pools 4 + 3 + 2), `deploy.sh`
QA/PROD, `prod-env.sh` (llave maestra `prod1` y firma de anclas nuevas), `backup-prod.sh` (base y
archivos cifrados con age a `clinical/` en Spaces) y `release-prod`. **Hallazgo:** sus migraciones
otorgan y quitan permisos al rol `app_runtime` y se saltan esos pasos si no existe: el runtime del
clúster se renombró de `clinical_runtime` a `app_runtime` (base vacía; verificado).
Frontend: lo despliega su propio agente con `web-deploy` (Claude no escribe en ese repo).

### 13.4 Primer despliegue

1. PR `qa` → `main` **con merge commit** (autorización del usuario); `main` lleva ~130 commits de
   atraso.
2. `release-prod` de Booka y de Clínica con los digests validados en QA.
3. Migraciones, creación del `PLATFORM_ADMIN` real (contraseña la define el usuario).
4. El usuario carga los secretos: Wompi producción, Resend, Spaces, Google Maps y WhatsApp si
   Meta ya verificó el negocio (sin eso solo sale correo).
5. El usuario registra en Wompi la URL de eventos `https://api.booka.com.co/api/v1/payments/webhooks/wompi`.

### 13.5 Validación antes de abrir

- Pruebas de humo no destructivas en PROD (salud, TLS, cabeceras, registro y correo real con
  una cuenta del usuario, pago real mínimo con Wompi y su reverso si aplica).
- **Restauración probada**: bajar el respaldo de Spaces, descifrarlo y restaurarlo en una base
  temporal.
- Monitoreo (D1 de la fase 12): alertas de DO (CPU, RAM, disco) + chequeo de disponibilidad.

## 5. Bloqueos antes de recibir usuarios reales

| Ítem | Bloquea |
|---|---|
| Fase 12 restante: B3+B4 (retención y purgas), D1 (monitoreo) | Apertura |
| **P60 (S2)**: enlace de la ficha por celular no verificado | Pacientes reales en Booka Clínica |
| P41 aviso de privacidad (Ley 1581), P53 términos de Google Maps | Apertura (legal) |
| P57/P58/P59 concepto legal de datos de salud en DO (EE. UU.) | Pacientes reales en Booka Clínica (riesgo del usuario si se omite) |
| P17 verificación de Meta | Solo WhatsApp (sin ella sale correo) |
| P39 / Fase F facturación DIAN | Cobro formal de suscripciones |

## 6. Aislamiento QA ↔ PROD

Sin recursos compartidos: Droplet, bases, volúmenes, secretos, llaves SSH, GitHub Environment,
webhooks, bucket y llaves de Wompi distintos. Ningún dato sintético en PROD ni dato real en QA.
