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
  de roles (`<app>_migrator` dueño, `<app>_runtime` de la aplicación). Ningún rol puede conectarse
  a la base del otro ni a `defaultdb` (verificado 2026-12-14). El runtime de `clinical` no tiene
  `DELETE`. Booka nunca lee datos clínicos (ADR-0029). Conexión por la red privada con
  `sslmode=require`. Límite del plan de 1 GB: ≈ 22 conexiones para todo el clúster: los pools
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
| 4 | Registros A en GoDaddy para los dominios de §3 | Usuario (Claude entrega la tabla exacta con la IP) |
| 5 | Dominio en Resend y registros SPF/DKIM/DMARC en GoDaddy | Usuario (el MCP de Resend requiere autenticarse primero) |

### 13.2 Preparación del servidor

`deploy/server/bootstrap.sh` (el mismo de QA): usuario `deploy`, SSH solo con llave, `ufw`,
`fail2ban`, `unattended-upgrades`, Docker, 2 GB de swap. ✅ 2026-12-13. Verificación: login sin
contraseña rechazado, root por SSH rechazado, puertos abiertos solo 22/80/443.

Base administrada ✅ 2026-12-14: roles, bases y extensiones con `prod-db-setup` (one-off, desde el
servidor); contraseñas generadas en el servidor en `/opt/booking/secrets/*.env` (0600); la URI de
`doadmin` en `/opt/booking/secrets/doadmin.url` (0600). Trusted sources: solo `booking-prod`.

### 13.3 Código (PR en backend y PR en clinical-platform-backend)

Backend:
- `deploy/compose/docker-compose.prod.yml`: sin Mailpit; SMTP Resend; volúmenes sobre
  `DATABASE_URL` al clúster administrado (host privado, `sslmode=require`, pools pequeños); imágenes
  en un volumen Docker del disco del servidor; límites de memoria ajustados a 4 GB;
  `PAYMENT_GATEWAY=wompi`.
- `deploy/compose/prod/Caddyfile`: dominios de §3, HSTS con `includeSubDomains` (dominio propio),
  ruta a la API de Clínica.
- `deploy/server/prod-env.sh`: genera `/opt/booking/prod/.env` (0600) con contraseñas aleatorias
  y **deja vacíos** los secretos que pone el usuario (Wompi, Resend, WhatsApp, Spaces, Maps).
- `deploy/server/backup.sh` con destino Spaces: `pg_dump` diario de **ambas** bases, cifrado
  (`age`) antes de salir del servidor, retención 30 días; la llave privada de descifrado la
  guarda el usuario fuera del servidor.
- `.github/workflows/release-prod.yml`: solo `workflow_dispatch` desde `main`; recibe el digest
  ya desplegado y validado en QA; GitHub Environment `prod` con sus propios secretos; mismo
  `deploy.sh` (respaldo previo, migraciones, reinicio, pruebas de humo, rollback automático).
- `deploy/server/web-deploy.sh` en modo PROD para los portales del frontend.

Clinical: compose de PROD sin su Caddy, unido a la red del stack de Booka, y su `release-prod`.
Frontend: lo despliega su propio agente con `web-deploy` (Claude no escribe en ese repo).

### 13.4 Primer despliegue

1. PR `qa` → `main` (autorización del usuario); `main` lleva ~130 commits de atraso.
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
