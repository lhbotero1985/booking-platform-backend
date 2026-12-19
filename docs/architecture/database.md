# Modelo de datos (PostgreSQL)

Estado: **Propuesta — Fase 0.** El DDL definitivo se escribe como migraciones Goose en las fases
correspondientes. Lo siguiente es un **boceto de diseño**, no una migración.

## 1. Principios

- PostgreSQL (versión estable vigente al iniciar Fase 1; mínimo 16) + extensiones `postgis`,
  `btree_gist`, `citext`.
- PK `uuid` (UUIDv7 generado en la app) — ordenable por tiempo, sin enumeración.
- Fechas: `timestamptz` (siempre UTC en la app). Horarios semanales: `time` + `smallint` día.
- Dinero: `bigint` en unidades menores + `char(3)` moneda.
- Estados: `text` + `CHECK` (más fácil de migrar que `ENUM`).
- Toda tabla de datos de negocio tiene `business_id NOT NULL` con índice; las FK compuestas
  `(business_id, id)` garantizan que no se mezclen recursos de negocios distintos.
- `created_at`, `updated_at` en todas las tablas mutables; `version int` en agregados con
  concurrencia (citas).
- Un esquema por defecto (`public`); prefijo de tabla por módulo no es necesario. River usa sus
  propias tablas (`river_*`).

## 2. Tablas por módulo

### Identity & Access
```sql
users(id uuid pk, email citext unique not null, phone text, password_hash text not null,
      full_name text not null, status text not null, is_platform_admin bool not null default false,
      locale text not null default 'es', deactivated_at timestamptz, created_at, updated_at)
  -- (ADR-0029, migración 00042) estado DEACTIVATED, la pausa del dueño de la cuenta;
  -- deactivated_at va con él (CHECK) y cuenta los 24 meses de T4
  -- (migración 00043) PENDING_DELETION con deletion_requested_at (CHECK; 30 días para volver) y
  -- DELETED: la fila anonimizada se conserva para el historial
sessions(id uuid pk, user_id uuid fk, token_hash bytea unique not null, client_type text,
         created_at, last_seen_at, idle_expires_at timestamptz, absolute_expires_at timestamptz,
         revoked_at timestamptz, ip inet, user_agent text)
password_reset_tokens(token_hash bytea pk, user_id uuid fk, expires_at, used_at)
memberships(id uuid pk, user_id fk, business_id fk, role text, status text,
            unique(user_id, business_id))
  -- (T4.5, migración 00008) varios OWNER por negocio; "al menos uno" se garantiza en los casos de uso
audit_log(id uuid pk, occurred_at, actor_user_id, business_id null, action text,
          resource_type text, resource_id uuid, ip inet, outcome text, metadata jsonb)
customer_addresses(id uuid pk, user_id fk on delete cascade, kind text, label text,
          address_line text, details text, latitude, longitude, location geography(Point) generated,
          place_id text null, is_default bool, created_at, updated_at)
  -- (ADR-0030, migración 00040) hasta 10 por cuenta; índices únicos parciales: una HOME, una WORK
  -- y una principal por cuenta; dato personal: nunca visible para los negocios
```

### Geography
```sql
-- Implementado en 00005_geography.sql (T4.1): CHECK de formatos, nombres únicos por padre
-- (lower(name)), código ISO 3166-2 único y del mismo país, created_at/updated_at.
countries(code char(2) pk, name, phone_code, default_currency char(3), active)
administrative_divisions(id uuid pk, country_code fk, code text null, name, type, active)
cities(id uuid pk, division_id fk, name, time_zone text not null, active,
       center_latitude, center_longitude)  -- P-18: ambos o ninguno, con rango (00048)
```

### Businesses
Implementado en `00006_businesses.sql` (T4.2): estados `PENDING_REVIEW`/`ACTIVE`/`SUSPENDED`
(`INACTIVE`, la pausa del dueño, desde la migración 00041, ADR-0029),
`latitude`/`longitude` + `location` generada, FK compuestas de ubicación, CHECK de todos los
rangos de la política, recordatorios (`reminders_enabled`, `reminder_hours_before` 1–72), FK
`memberships.business_id → businesses` (RESTRICT). Diseño original:
```sql
businesses(id uuid pk, name, slug citext unique, status text, contact_phone, description,
           country_code fk, division_id fk, city_id fk, address_line text,
           location geography(Point, 4326) null, time_zone text not null, currency char(3),
           slot_interval_minutes smallint check (in (5,10,15,20)) default 10,
           buffer_minutes smallint check (between 0 and 60) default 0,
           min_lead_minutes int, max_advance_days int,
           cancellation_cutoff_hours int, reschedule_cutoff_hours int,
           require_customer_confirmation bool, reminder_hours_before int default 24,
           created_at, updated_at)
  -- GIST sobre location para búsquedas por cercanía (futuro); búsqueda MVP por city_id.
```

Favoritos del cliente (migración 00045, ADR-0031):
```sql
business_favorites(user_id fk users on delete cascade,
                   business_id fk businesses on delete cascade,
                   created_at timestamptz, primary key (user_id, business_id))
  -- índices (user_id, created_at desc) y (business_id); límite de 100 por cuenta con
  -- pg_advisory_xact_lock; se borran al anonimizar la cuenta (ADR-0029).
```

Descuentos en los servicios (migración 00046, ADR-0032, módulo `catalog`):
```sql
service_discounts(id, business_id fk, name, percent smallint 1..90, starts_on date, ends_on date,
                  weekdays smallint 1..127 (bit n = día n, domingo 0), ended_at, created_at, updated_at)
service_discount_services(business_id, discount_id fk, service_id fk, period daterange, ended bool,
  EXCLUDE USING gist (service_id WITH =, period WITH &&) WHERE (NOT ended))
appointments + list_price_minor bigint, discount_percent smallint
  -- CHECK list_price_minor >= price_minor; 0% si no hay rebaja
```

Slugs reservados del portal (migración 00047, P-14): un negocio que ya tuviera `cliente`,
`reportes`, `pagos` o `eliminar-cuenta` pasa a `<palabra>-<12 primeros hex de su id>`.

### Professionals
```sql
professionals(id uuid pk, business_id fk, user_id null, display_name, bio, status, sort_order,
              unique(business_id, id), unique(business_id, user_id))
professional_working_hours(id, business_id, professional_id, weekday smallint 0-6,
                           start_time time, end_time time, check (start_time < end_time))
professional_breaks(id, business_id, professional_id, weekday, start_time, end_time)
  -- T5.3 (00012): FK compuesta (business_id, professional_id) → professionals ON DELETE CASCADE;
  -- weekday 0 = domingo … 6 = sábado; solapes y contención validados por el dominio con la
  -- fila del profesional bloqueada (reemplazo de la semana completa en una transacción).
professional_absences(id, business_id, professional_id, starts_at, ends_at, reason, created_by,
                      exclude using gist (professional_id with =,
                                          tstzrange(starts_at, ends_at, '[)') with &&))
  -- T5.4 (00013): FK compuesta → professionals ON DELETE CASCADE; starts_at < ends_at;
  -- máx. 366 días; motivo ≤ 200.
```

### Catalog
```sql
service_categories(id, business_id, name, status, sort_order, unique(business_id, id))
  -- índice único (business_id, lower(name))
services(id, business_id, category_id null, name, description,
         price_minor bigint check (0..1e9 y % 100 = 0), currency char(3),
         duration_minutes int check (5..480 y % 5 = 0), status, sort_order,
         unique(business_id, id))
  -- T5.5 (00014): índice único (business_id, lower(name)); FK compuesta (business_id,
  -- category_id) → service_categories ON DELETE SET NULL (category_id). Sin kind ni
  -- service_components: un combo es un servicio normal (decisión 2026-11-24).
service_professionals(business_id, service_id, professional_id, created_at,
                      primary key(service_id, professional_id))
  -- T5.6 (00015): FK compuestas (business_id, service_id) → services y
  -- (business_id, professional_id) → professionals, ON DELETE CASCADE; reemplazo de la lista
  -- con pg_advisory_xact_lock por profesional.
```

### Scheduling
```sql
business_clients(id, business_id, user_id null, full_name, phone null, email null, notes,
                 unique(business_id, user_id), unique(business_id, phone))
appointments(
  id uuid pk, business_id, professional_id, client_id, booked_by_user_id, channel text,
  service_id, service_name text, price_minor bigint, currency char(3), duration_minutes int,
  start_at timestamptz not null, end_at timestamptz not null, buffer_minutes smallint not null,
  occupied tstzrange generated always as
           (tstzrange(start_at, end_at + make_interval(mins => buffer_minutes), '[)')) stored,
  status text not null, version int not null default 1,
  cancelled_by text, cancellation_reason text, cancelled_at timestamptz,
  notes text, created_at, updated_at,
  check (end_at > start_at),
  constraint appointments_no_overlap exclude using gist (
     professional_id with =, occupied with &&
  ) where (status in ('PENDING_CONFIRMATION','CONFIRMED','IN_PROGRESS'))
)
appointment_events(id, appointment_id, business_id, type, from_status, to_status,
                   old_start_at, new_start_at, actor_user_id, actor_kind, occurred_at, metadata jsonb)
time_blocks(id, business_id, professional_id, period tstzrange, reason, created_by,
            exclude using gist (professional_id with =, period with &&))
agenda_share_links(id, business_id, professional_id, scope, resource_ref, token_hash bytea unique,
                   expires_at, revoked_at, created_by)
idempotency_keys(user_id, key text, request_hash bytea, response_status int, response_body jsonb,
                 created_at, primary key(user_id, key))  -- TTL 24 h, limpiado por job
```

Índices clave: `appointments(business_id, start_at)`, `appointments(professional_id, start_at)`,
`appointments(client_id, start_at desc)`.

Dueño de la suscripción y cancelación (00035 y 00036, ADR-0023 y ADR-0026):
```sql
subscriptions.owner_id uuid              -- cuenta que creó el negocio; índice parcial (PENDING_PAYMENT)
subscriptions.cancel_at_period_end boolean NOT NULL DEFAULT false
```

Adquisición y configuración (00039, ADR-0028). Las dos tablas de adquisición no tienen llave
foránea y sobreviven a la purga:
```sql
businesses.setup_completed_at timestamptz   -- lo sella el job horario; nunca vuelve a NULL
business_acquisitions (business_id PK, channel … | UNKNOWN, registered_at)
acquisition_spend (id PK, month date (día 1), channel, currency, amount_minor ≥ 0, note,
                   UNIQUE (month, channel, currency))
```

Foto de perfil del profesional (00038, M2):
```sql
professionals.photo_key text  -- photos/{business}/{id}.jpg|png; NULL sin foto
```

Historia de las métricas (00037, ADR-0027), sin llave foránea a `businesses` (sobrevive a la purga)
y sin datos personales:
```sql
billing_ledger (payment_id PK, business_id, kind, plan_key, billing_period, price_minor,
                credit_applied_minor, amount_minor, currency, status APPROVED|DECLINED|ERROR, decided_at)
subscription_status_changes (id PK, business_id, from_status NULL = creación,
                             to_status … | PURGED, occurred_at)
```

Renovación y retención (00034, ADR-0025):
```sql
subscriptions.renewal_failures (0–10), next_charge_at, trial_notice_at, deletion_notice_at
-- índices parciales: period_end (ACTIVE, PAST_DUE) y expired_at (EXPIRED)
```
Borrado de un negocio: una transacción; cada módulo borra sus filas (`db/queries/*/purge.sql`) y
`businesses` arrastra el resto por `ON DELETE CASCADE`; `audit_log` se conserva.

Pagos (00033, ADR-0024):
```sql
subscriptions.billing_period, period_start, period_end, period_amount_minor  -- período pagado (completo o nulo)
subscriptions.credit_minor (>= 0), payment_token, payment_method_label
payments(id, business_id, reference único, kind, plan_key, billing_period, price_minor,
         credit_applied_minor, amount_minor  -- price = credit + amount
         currency, status PENDING|APPROVED|DECLINED|ERROR, gateway, gateway_transaction (único por
         pasarela), checkout_url, payment_method_label, created_by, created_at, updated_at, decided_at)
payment_events(gateway, event_id) pk, reference, status, received_at  -- cada evento se aplica una vez
```

Planes (00032, ADR-0023):
```sql
plans(key text pk, name 2–60 (único sin mayúsculas), max_professionals int null (1–10000; nulo =
      ilimitados), monthly_price_minor, annual_price_minor, currency, sort_order 0–1000, active,
      created_at, updated_at)  -- solo, pro, premium
subscriptions.plan_key text null → plans(key)
subscriptions.trial_owner_id uuid null  -- índice único parcial: una demo por cuenta
subscriptions.status  -- + 'PENDING_PAYMENT'
```

Lo que incluye cada plan (00066, ADR-0042), por mes calendario:
```sql
plans.monthly_appointments int null      -- citas en línea al mes (1–100000; nulo = ilimitadas)
plans.whatsapp_messages int              -- avisos de WhatsApp al mes (0–100000; 0 = solo correo)
plans.assistant_messages int             -- mensajes del asistente al mes (0–1000000; 0 = sin asistente)
plans.powered_by_booka bool              -- "Hecho con Booka" en la página pública
plans_prices_valid: ambos precios 0 (solo 'gratis') o ambos en los rangos pagos
-- gratis: 1 profesional, 50 citas, 0 WhatsApp, 0 asistente, Hecho con Booka
-- solo 250/500, pro 400/1200, premium 550/2000 (asistente/WhatsApp); citas ilimitadas
```

Topes del asistente (00067, PG-B4):
```sql
assistant_usage.messages int              -- mensajes contados del mes (nota de voz: 1 por 30 s)
assistant_usage.limit_notified_at         -- aviso al dueño del tope, una vez al mes
assistant_contacts.limit_reply_at         -- respuesta de tope a ese cliente, una vez al mes
```

Citas en línea del mes (00068, PG-B2):
```sql
CREATE INDEX appointments_online_created_idx ON appointments (business_id, created_at)
    WHERE created_via <> 'STAFF'   -- conteo dentro de la reserva, con pg_advisory_xact_lock por negocio
```

Booka Gratis en vez de vencer (00069, PG-B3):
```sql
subscription_status_changes: from_status/to_status admiten 'FREE' (ACTIVE en 'gratis')
-- el fin de la demo o del plan deja ACTIVE + plan_key 'gratis'; ya no hay purga por vencimiento
```

Inactividad de Booka Gratis (00070, PG-B6):
```sql
subscriptions.last_member_access_at timestamptz NOT NULL DEFAULT now()  -- al crear = created_at
subscriptions.inactivity_notice_at timestamptz   -- aviso a los 6 meses sin acceso
subscriptions.archived_at timestamptz            -- archivo a los 12 (≥ 30 días tras el aviso): no entitled
CREATE INDEX subscriptions_free_access_idx ON subscriptions (last_member_access_at)
    WHERE status = 'ACTIVE' AND plan_key = 'gratis'
```

Fidelización, programa del negocio (00071, FID-1, ADR-0043):
```sql
loyalty_programs (business_id PK → businesses, stamps_required 2–50, earn_all, reward_all,
    active, activated_at NULL salvo activo, created_at, updated_at)
loyalty_program_services (business_id → loyalty_programs, kind 'EARN' | 'REWARD', service_id,
    PK (business_id, kind, service_id), FK (business_id, service_id) → services ON DELETE CASCADE)
-- earn_all / reward_all = todos los servicios; si no, la lista (puede quedar vacía si se borran)
```

Fidelización, sellos y premios (00072, FID-2, ADR-0043):
```sql
loyalty_cards (PK (business_id, customer_id) → customers ON DELETE CASCADE, stamps ≥ 0 (en curso),
    total_stamps ≥ 0 (histórico), created_at, updated_at)
loyalty_stamps (id, business_id, customer_id → loyalty_cards CASCADE, appointment_id NULL
    → appointments CASCADE, delta ±1, reason, created_by → users, created_at)
    -- CHECK: sello de cita = delta 1 sin motivo; ajuste manual = motivo 3–200 y autor
    -- único parcial por appointment_id: una cita nunca sella dos veces
loyalty_rewards (id, business_id, customer_id → loyalty_cards CASCADE, status
    'AVAILABLE' | 'RESERVED' | 'REDEEMED', appointment_id → appointments ON DELETE CASCADE,
    earned_at, redeemed_at, updated_at)
    -- CHECK: AVAILABLE sin cita; RESERVED/REDEEMED con cita. Único parcial por appointment_id.
    -- CASCADE hacia appointments porque la purga de un negocio borra las citas antes que los clientes.
```

Servicio gratis de un premio (00074, FID-3, ADR-0043):
```sql
appointments.loyalty_reward boolean NOT NULL DEFAULT false
-- CHECK appointments_loyalty_reward_free: con premio, price_minor = 0 y discount_percent = 0;
-- appointments_discount_valid admite list_price_minor > price_minor cuando es premio (guarda el
-- precio del servicio para mostrar el ahorro y medir el programa).
```

Premio en una propuesta del asistente (00077, FID-6):
```sql
assistant_proposals.use_loyalty_reward boolean NOT NULL DEFAULT false
CHECK (NOT use_loyalty_reward OR kind = 'BOOK')
```

Aviso de premio de fidelización (00076, FID-5):
```sql
-- notification_messages.kind admite LOYALTY_REWARD_EARNED (WhatsApp y correo al cliente).
```

Tarjetas de un cliente en todos sus negocios (00075, FID-4):
```sql
customers_user_idx ON customers (user_id) WHERE user_id IS NOT NULL
```

Aviso diario de citas sin cerrar (00073, FID-2, P80):
```sql
staff_digests (PK (business_id, professional_id, local_date) → professionals CASCADE,
    appointments > 0, sent_at)  -- un aviso por profesional y día local
appointments_open_end_idx ON appointments (end_at) WHERE status IN
    ('PENDING_CONFIRMATION', 'CONFIRMED', 'IN_PROGRESS')
```

Tipos de negocio (00031, ADR-0022):
```sql
business_types(key text pk ^[a-z0-9]+(-[a-z0-9]+)*$ 2–40, name 2–60 (único sin mayúsculas),
               sort_order 0–1000, active, created_at, updated_at)  -- 10 tipos iniciales
businesses.type_keys text[] not null default '{}'  -- CHECK cardinality ≤ 3; índice GIN
```

Reseñas (00030, ADR-0021):
```sql
appointment_reviews(id, business_id, appointment_id unique, professional_id, customer_user_id → users,
                    author_name, service_name, business_rating 1–5, professional_rating 1–5,
                    comment ≤1000, reply ≤1000, replied_at, replied_by, hidden_at, hidden_by,
                    hidden_reason ≤200, created_at, updated_at,
                    fk (business_id, appointment_id) → appointments on delete cascade,
                    fk (business_id, professional_id) → professionals)
-- CHECK: respuesta y su fecha/autor juntos; hidden_at y hidden_by juntos. Índices
-- (business_id, created_at desc, id desc) y (business_id, professional_id, created_at desc, id desc).
-- notification_messages.kind admite APPOINTMENT_REVIEW_REQUEST.
```

### Notifications
```sql
devices(id, user_id, platform, app_kind, push_token text unique, last_seen_at, revoked_at)
consents(id, subject_type, subject_id, channel, phone, granted bool, source, policy_version,
         granted_at, revoked_at)
notification_preferences(subject_type, subject_id, event_type, channel, enabled)
-- Implementada en T7.1 (migración 00019):
notification_messages(id, business_id, appointment_id, event_id → appointment_events, kind,
                      channel, recipient_role, recipient, professional_id, start_at, status,
                      skip_reason, error_code, provider_message_id, attempts, created_at,
                      updated_at, sent_at, unique(event_id, channel, recipient_role))
-- 00020–00022: tipos nuevos, send_at, unique(event_id, kind, channel, recipient_role).
-- 00023 (T7.6): canal EMAIL, tipo APPOINTMENT_CANCELLED_BY_CUSTOMER; recipient vacío solo para
-- EMAIL hasta enviarlo (la dirección se resuelve al enviar), hasta 254 caracteres.
-- 00024 (T7.7): appointment_action_tokens.action admite RESCHEDULE (enlaces del correo).
-- 00025 (T7.8): businesses.max_customer_reschedules smallint 0–10 (def. 2; 0 = sin límite) y
--   appointments.customer_reschedules smallint ≥ 0 (veces que el cliente la movió; se lee y
--   escribe bajo el bloqueo de la fila). La migración lo reconstruye desde appointment_events
--   (RESCHEDULED con actor_role CUSTOMER).
-- 00026 (T7.9): customer_notification_preferences(user_id pk → users, whatsapp, email, reminders,
--   CHECK whatsapp OR email); professional_notification_preferences((business_id,
--   professional_id) pk → professionals, email); business_whatsapp_limits(business_id pk →
--   businesses, monthly_limit 0–100000). Sin fila = valores por defecto (todo activo; tope del
--   ambiente). Índice parcial notification_messages(business_id, sent_at) WHERE WHATSAPP enviado
--   para contar el consumo del mes y del día.
appointment_action_tokens(token_hash bytea pk, appointment_id, appointment_version, action,
                          phone, expires_at, used_at)
webhook_events(provider text, event_id text, received_at, processed_at, payload_hash bytea,
               primary key(provider, event_id))
```

### App versions (G-17, ADR-0033)
```sql
-- 00049: una fila por app y plataforma; sin fila no se bloquea nada (la tabla nace vacía).
app_versions(app ∈ customer|specialist, platform ∈ android|ios, min_version, latest_version
             (MAJOR.MINOR.PATCH, CHECK min <= latest comparado numéricamente), store_url (https),
             updated_at, updated_by, primary key(app, platform))
```

## 3. Garantía contra doble reserva

`appointments_no_overlap` es la **última línea de defensa**: aunque el código tenga un error,
PostgreSQL rechaza (SQLSTATE `23P01`) dos citas activas del mismo profesional cuyos rangos
ocupados (`[inicio, fin + preparación)`) se crucen. Detalle en `availability-engine.md` §6 y
ADR-0004.

## 4. Migraciones

- Goose, SQL puro, embebidas (`embed.FS`), numeración secuencial (`00001_...sql`).
- Solo hacia adelante en QA/PROD; los `-- +goose Down` existen para DEV.
- Cambios incompatibles con patrón **expand → migrate → contract** en releases separados para
  permitir rollback de la aplicación sin rollback del esquema.
- La migración corre como paso explícito del despliegue (`api migrate up`), no al arrancar.

## 5. Aislamiento multiempresa a nivel de datos

- MVP: filtro obligatorio `business_id` en cada consulta SQLC (revisado en code review y probado
  con suites cross-tenant).
- Row-Level Security de PostgreSQL queda **diferido** (ADR-0007) — se reevaluará en Fase 12.

## 6. Usuarios de base de datos

| Rol | Uso | Permisos |
|---|---|---|
| `app_migrator` | Migraciones | DDL sobre el esquema |
| `app_runtime` | API y worker | DML (SELECT/INSERT/UPDATE/DELETE), sin DDL |

Implementación QA (T3.2): `deploy/compose/qa/initdb/10-app-roles.sh` (privilegios por defecto de `app_migrator` hacia `app_runtime`; extensiones creadas por el superusuario). Ver `docs/operations/qa-deployment.md` §2.
| `app_readonly` | Soporte/diagnóstico | SELECT |
