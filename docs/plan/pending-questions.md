# Preguntas pendientes

Cada pregunta tiene una **propuesta por defecto**. Si el usuario no indica otra cosa al aprobar
la Fase 0, se adopta la propuesta.

## Bloqueantes para Fase 1

| # | Pregunta | Propuesta por defecto |
|---|---|---|
| P1 | ~~¿Polyrepo o monorepo?~~ | ✅ **Respondida 2026-11-18:** workspace local único, dos repos en GitHub (backend y frontend) — ADR-0016. |
| P2 | ~~¿Privado o público?~~ | ✅ **Respondida: privado.** Pendiente: usuario/organización de GitHub (define la ruta del módulo Go), plan Free o Pro/Team (protección de ramas), URL del repo vacío y autorización para el push. |
| P22 | ¿La infraestructura QA/PROD va en el repo backend (`deploy/`)? | Sí (ADR-0016); confirmar en Fase 3. |
| P3 | ~~¿Instalar Go?~~ | ✅ **Respondida: autorizado.** |
| P4 | ¿Actualizar Git local (2.30.1, de 2021)? | Sí, recomendado. |
| P21 | ~~Aprobación de la Fase 0~~ | ✅ Aprobada 2026-11-18. |

## Bloqueantes para Fases 4–7 (pueden responderse más tarde)

| # | Pregunta | Propuesta por defecto |
|---|---|---|
| P5 | País(es) y moneda(s) del piloto | ✅ Decidido 2026-11-23: **Colombia** (COP, `America/Bogota`, Ley 1581). Datos iniciales: Valle del Cauca (Cali, Yumbo) y Antioquia (Medellín, Itagüí); el administrador agrega más. |
| P6 | Reservas con < 24 h de antelación | Ver `booking-lifecycle.md` §6: mensaje de creación con botón de confirmar, sin recordatorio D-1; antelación mínima 60 min. |
| P7 | Estado tras reprogramar | ✅ Decidido 2026-11-24: cliente reprograma → mantiene `CONFIRMED` si lo estaba; negocio reprograma → `PENDING_CONFIRMATION`. |
| P8 | ¿Auto-cancelación de pendientes no confirmadas? | ✅ Decidido 2026-11-24: no en MVP. |
| P9 | ¿Opción "cualquier profesional" al reservar? | ✅ Decidido 2026-11-24: no; el cliente elige barbero y es obligatorio. |
| P10 | ¿Negocio nuevo queda `ACTIVE` al registrarse o requiere revisión admin? | ✅ Actualizado 2026-11-24 (ADR-0018): **el dueño crea su negocio** (autoservicio) con demo de 7 días en la que ya recibe reservas; también el administrador puede crearlo (nace `PENDING_REVIEW`). Sin pago al vencer: no visible y datos eliminados a los 30 días. Pagos en la Fase 11B. Miembros por email de un usuario registrado. |
| P11 | Crear una ausencia/bloqueo sobre citas existentes | ✅ Implementado en T6.7 (409 `AGENDA_CONFLICTS` con la lista). Decidido 2026-11-24: rechazar con lista de citas en conflicto (también cambios de horario); no hay entidad de bloqueos, una ausencia lo es. Retirar o desactivar un barbero sí se permite: sus citas quedan por reasignar. |
| P12 | ¿El cliente necesita cuenta para reservar? | ✅ Decidido 2026-11-24: sí, con email verificado y teléfono obligatorio; el negocio puede crear clientes sin cuenta en citas manuales. |
| P13 | Proveedor de email para PROD | ✅ **Resend por SMTP (usuario, 2026-12-12).** **QA usa Mailpit** (decisión 2026-11-19). Para PROD elegir proveedor con SMTP+TLS antes de la Fase 13 (p. ej. Amazon SES, Resend, Postmark, Brevo); requiere dominio con SPF/DKIM. |
| P14 | ¿Los portales Next.js llaman a la API directamente (cookie + CORS) o mediante BFF? | Directamente con cookie `__Host-` en subdominio común; reevaluar en Fase 8. |
| P15 | Dominio para QA/PROD | ✅ **PROD: `booka.com.co`** (GoDaddy, usuario 2026-12-12). QA sigue en duckdns. Subdominios y DNS en la fase 13. |
| P16 | ¿Quién asume el costo de WhatsApp? ¿Tope por negocio? | ✅ 2026-11-25 (T7.9): la plataforma; tope mensual por negocio que fija el administrador de Booka (por defecto 500, `WHATSAPP_MONTHLY_LIMIT`) y tope diario global opcional (`WHATSAPP_DAILY_LIMIT`). Al llegar al tope no sale WhatsApp; el correo sí. |
| P17 | ¿Meta Business Manager verificado disponible? | 2026-12-15: **negocio "Booka" verificado** en Meta; perfil completo, app `booking-platform` conectada (en desarrollo, webhook de QA). Falta: número real (no hay; solo el de prueba), cuenta real de WhatsApp, publicar la app, medio de pago, token del usuario del sistema y crear las plantillas en la cuenta real. El usuario decidió seguir con Evolution por ahora. 2026-11-25: app "booking-platform" creada, número de prueba funcionando ("Hello World" recibido), token permanente de usuario del sistema cargado en QA. **Pendiente:** verificación del negocio (RUT / Cámara de Comercio) y número real. 2026-11-24: el usuario **no tenía** cuenta de Meta Business; se le explicaron los pasos. Iniciar el trámite antes de la Fase 7 (la verificación puede tardar). |
| P18 | PROD: PostgreSQL en Droplet o DO Managed PostgreSQL | ✅ **Administrado (usuario, 2026-12-14): `booking-prod-db`.** Decidir en Fase 13; recomendación: Managed. |
| P19 | ¿Commits firmados obligatorios? | Recomendado (SSH signing), no bloqueante. |
| P20 | ~~¿`booking-platform.code-workspace` en la raíz?~~ | ✅ Creado en la raíz del workspace, sin versionar. |

## Nuevas (2026-11-19, estrategia de ramas ADR-0017)

| # | Pregunta | Propuesta por defecto |
|---|---|---|
| P23 | ~~Protección de ramas en repo privado~~ | ✅ Respondida 2026-11-19: **sin protección** por ahora (disciplina + CI). |
| P24 | ~~Crear `qa` desde `main`~~ | ✅ Hecho 2026-11-19. |
| P25 | ~~Renombrar `feat/t1.4-database`~~ | ✅ Hecho 2026-11-19 (`feature/t1.4-database`, ya fusionada y borrada). |
| P26 | ~~GitHub CLI~~ | ✅ `gh` 2.105.0 instalado y autenticado (lhbotero1985). |
| P27 | Calibración final de Argon2id en el Droplet QA (objetivo 100–250 ms) | ✅ Resuelto 2026-11-23 (T3.7): 64 MiB, **t=2**, p=2 → 222–262 ms en el Droplet de 1 vCPU (t=3 → 335–347 ms). `ARGON2_ITERATIONS=2` en el compose QA; los hashes existentes se ajustan al iniciar sesión. PROD se recalibra en su hardware (Fase 13). |
| P28 | Ataques distribuidos de contraseña (muchas IP contra una cuenta) | El backoff es por cuenta+IP para no permitir bloquear a la víctima. Propuesta Fase 12: límite global suave por cuenta con CAPTCHA o aviso por email, no bloqueo. |
| P31 | ~~Política de contraseñas frente a ASVS L2~~ | ✅ Respondida 2026-11-19: **mínimo 8** y lista pequeña (excepción ASVS documentada; T2.10). |
| P32 | MFA para PLATFORM_ADMIN | ✅ Decidido 2026-11-19: Fase 12. **Cambio 2026-12-12 (usuario): el portal de administrador sale sin MFA por ahora; A1 aplazada para después del lanzamiento.** |
| P33 | Listado y cierre selectivo de sesiones (ASVS V3.3.4) | ✅ Decidido 2026-11-19: **Fase 12** (`GET /me/sessions`, `DELETE /me/sessions/{id}`). |
| P38 | Copia externa de los backups QA | Hoy solo en el mismo Droplet (sin costo). Si se pierde el Droplet se pierden datos de QA (sintéticos). Opciones: (a) aceptar en QA (recomendado); (b) descarga manual periódica (`scp`); (c) DO Spaces (US$ 5/mes) u otro almacenamiento, obligatorio para PROD. |
| P40 | Invitar a la app al cliente agendado a mano | ✅ **Decidido 2026-11-24 (usuario):** apenas el barbero lo inscribe manualmente, se le envía por WhatsApp el enlace para descargar la app (Fase 7). Propuesta original: en la Fase 7, al crear una cita manual, enviar por WhatsApp al celular del cliente la cita y un enlace para descargar la app; si se registra con ese celular queda enlazado a su ficha (ya funciona). Alternativa: invitación por correo si el barbero lo escribió (no verificado). Enlace configurable mientras la app no está en las tiendas: `GET /app` (`APP_DOWNLOAD_URL`), implementado en T7.3 con la plantilla `cita_agendada_negocio`. |
| P42 | Palabra "barbero" en los correos y plantillas | ✅ **Decidido 2026-11-25 (usuario): "especialista".** Aplicado en los correos (T7.6). Pendiente: la plantilla de WhatsApp `cita_cambio_barbero` vive en Meta; cambiarla exige crear una nueva (p. ej. `cita_cambio_especialista`) y que Meta la apruebe; se hará junto con las demás plantillas. Los textos futuros (frontend, T7.7) usan "especialista". |
| P41 | Autorización de tratamiento de datos (Ley 1581 de 2012, habeas data) para WhatsApp | El usuario decidió (2026-11-24) que agendar es la aceptación. Recomendación: antes de PROD, revisar con un asesor legal el aviso de privacidad y el texto que la app y el barbero muestran al agendar ("recibirás mensajes de tu cita por WhatsApp"). No bloquea QA. |
| P39 | Proveedor de pagos, planes y precios | Fase 11B: Wompi, Mercado Pago o PayU (Colombia); precio mensual por negocio vs por profesional; facturación electrónica DIAN (validar con el contador). Requiere autorización de costos. |
| P37 | Protección de las ramas `qa`/`main` | ✅ Decidido 2026-11-23: **seguir así** (regla de proceso: solo merges de PR). El repo es privado en el plan Free: GitHub no aplica protección de ramas ni rulesets (verificado 2026-11-23: `qa` sin protección). Hoy la regla es de proceso (solo merges de PR). Como cada push a `qa` despliega, opciones: (a) seguir así; (b) GitHub Pro (US$ 4/mes) para protección y aprobadores; (c) repo público (no recomendado). |
| P34 | Tamaño del Droplet QA | ✅ Decidido 2026-11-22: **seguir con 1 GB + 2 GB de swap y validar**; subir a 2 GB (`s-1vcpu-2gb-intel`, US$ 14/mes) solo si las mediciones lo exigen. Medición T3.2: 650 MB usados, 28 MB de swap. |
| P35 | DNS gratuito para QA | ✅ Decidido 2026-11-22: **DuckDNS** `booking-platform-col.duckdns.org` → `174.138.92.121` (verificado). |
| P36 | Cloud Firewall de DigitalOcean | ✅ Decidido 2026-11-22: **solo firewall propio (`ufw`)**; Caddy será el único servicio expuesto (80/443). |
| P30 | Retención y acceso a `audit_log` | Propuesta Fase 12: 12 meses en línea, consulta solo PLATFORM_ADMIN (auditada), purga programada con River; revisar requisitos legales de protección de datos (Colombia, Ley 1581). |
| P29 | Límites por IP detrás de NAT (p. ej. wifi de un salón) | 10/min en endpoints de credenciales es holgado para pocos dispositivos; revisar con datos reales de QA. Requiere IP real vía Caddy (Fase 3). |

## Nuevas (2026-11-25, integración con el frontend)

| # | Pregunta | Propuesta por defecto |
|---|---|---|
| P42 | Contratos que pide el frontend (`docs/plan/frontend-contract-proposals.md`): P-1 membresías con datos del negocio, P-2 lecturas admin de geografía inactiva, P-3 `PATCH /me`, P-4 detalle de cita para el personal e historial por cliente, P-5 usuarios y auditoría para el admin | ✅ El usuario aprobó llevarlas al backend (2026-11-25). Propuesta: P-1 y P-3 como tareas cortas tras la Fase 7; P-2 y P-4 antes de las fases 8–11 del portal; P-5 junto con MFA de administradores (P32, Fase 12). Requiere priorización del usuario. |
| P45 | Reseñas (ADR-0021): aprobar el texto del correo «¿Cómo te fue en …?» y definir la página del frontend para calificar (`APPOINTMENT_REVIEW_URL`, recibe `?appointmentId=`) | ✅ Resuelta (2026-11-28): página `https://booka-app-qa.duckdns.org/citas/calificar`, configurada en QA; texto del correo aprobado por el usuario. |
| P46 | Planes (ADR-0023): ¿subir `OWNED_BUSINESS_LIMIT` (hoy 2 negocios propios por cuenta) ahora que cada negocio adicional se paga? ¿Confirmar 5 profesionales activos durante la demo y en un negocio pendiente de pago? ¿Precio anual exacto (287.040 / 575.040 / 862.080) o redondeado? | **Resuelta en parte (usuario, 2026-11-28):** en la demo, un solo negocio por cuenta y 5 especialistas (ya implementado así). **Completada el mismo día:** "si paga puede tener los negocios que quiera" → se eliminó `OWNED_BUSINESS_LIMIT`; negocios pagados sin límite, uno pendiente de pago a la vez (409 `UNPAID_BUSINESS_PENDING`); precio anual **exacto**. |
| P47 | Pasarela real (ADR-0024): Wompi o Mercado Pago; cuenta del negocio, comisiones, modo sandbox, URL del webhook y secreto; facturación electrónica DIAN (P39) | **Resuelta (usuario, 2026-12-12): Wompi, cuenta de Booka, solo para la suscripción; renovación con fuente de pago (opción B). ADR-0036.** Siguen abiertas la comisión (comercial) y la facturación DIAN (P39). |
| P49 | Cancelar la renovación (ADR-0026): ¿reembolso del tiempo no usado al cancelar? | **Resuelta (usuario, 2026-11-28):** sin reembolso; si el dueño cancela, usa el producto hasta la fecha límite de pago (fin del período pagado). Así está implementado. |
| P48 | Retención (ADR-0025): ¿borrar también, a los 30 días de creados, los negocios **pendientes de pago que nunca se pagaron**? Se implementó así (con aviso 7 días antes) | **Resuelta (usuario, 2026-11-28): correcto**, se borran a los 30 días de creados con aviso 7 días antes (ya implementado). |
| P44 | Imágenes en PROD (ADR-0020): seguir en el disco del servidor con respaldo del volumen `media`, o pasar a DigitalOcean Spaces (unos USD 5 al mes, lo crea el usuario) | Pendiente. En QA quedan en el disco (decisión del usuario, 2026-11-27); el volumen no entra en el respaldo diario. Decidir antes de PROD. |
| P43 | Portales web en QA (ADR-F003 del frontend): Caddy enruta `app`/`admin` QA a sus contenedores y `/api/*` del mismo origen al backend; `CORS_ALLOWED_ORIGINS` y `PUBLIC_APP_URL` con las URL de los portales QA | Se propondrá con detalle en la Fase F2 del frontend (cambio en `deploy/`, requiere autorización). El Droplet QA ya tiene 2 GB (`s-1vcpu-2gb-70gb-intel`). |
| P50 | Fase 12: ¿cómo se hace el piloto? | Propuesta (2026-11-29): (1) **recomendada:** en PROD, tras la fase 13, con 3–5 negocios de Cali o Medellín; (2) piloto interno en QA solo con datos de prueba y el real después. El usuario pidió dejar el plan de la fase 12 y ejecutarlo antes de productivo; **pendiente elegir y aprobar el inicio**. |
| P51 | Fase 12, bloque B: ¿qué tareas de endurecimiento se hacen? | Propuestas: B1 cifrar `payment_token`, B2 límite suave por cuenta (P28), B3 retención de `audit_log` (P30), B4 purga programada, B5 reevaluar Row-Level Security. **Pendiente de elegir.** |
| P52 | Bajas (ADR-0029): ¿cómo se resuelven estos tres puntos? | ✅ **Resuelta (2026-11-29):** (1) sin reembolso al inactivar; el periodo sigue corriendo. (2) El negocio inactivo se congela sin límite, pero **el pago manda**: vencido y sin pago (también la demo), se borra a los 30 días con aviso, igual que uno activo. (3) Se conserva el registro mínimo de pagos (fecha, valor, moneda, plan y negocio). |
| P53 | Direcciones (ADR-0030): ¿los términos de Google Maps permiten guardar las coordenadas del pin? | Se guardan las coordenadas del pin que el cliente confirma en el mapa (dato que él aporta) y el `placeId` (Google permite guardarlo sin límite). Las coordenadas que devuelven los servicios de Google solo admiten caché temporal. **Revisar con el contrato de Google Maps de Booka antes de salir a producción.** |

## Nuevas (2026-11-28, Booka Clínica — `clinical-records-plan.md`)

| # | Pregunta | Propuesta por defecto |
|---|---|---|
| P54 | ✅ **Resuelta en parte (usuario, 2026-12-02, C1.5):** opción (a): un negocio que tuvo Booka Clínica no se borra y queda en solo lectura (ADR-0034). Falta la tarifa de custodia. — Historias clínicas de un negocio que deja de pagar: deben conservarse 15 años (Res. 839 de 2017) y hoy se borra todo a los 30 días (ADR-0018, ADR-0025) | (a) pasan a solo lectura y se conservan (el consultorio consulta y exporta; tarifa baja de custodia), recomendada; (b) entrega obligatoria exportada y luego borrado, con validación legal. Modifica ADR-0018/0025 |
| P55 | Cobro de Booka Clínica: ¿por profesional de salud habilitado (ReTHUS) o tarifa fija por negocio? Precio | Por profesional habilitado; precio por definir |
| P56 | Especialidad del primer piloto clínico (estética médica, medicina general, odontología, psicología…) | Por definir con el usuario |
| P57 | Asesoría legal en derecho sanitario y datos (fase C0): concepto sobre RDA/IHCE para consultorios pequeños, contrato de transmisión, firma electrónica | Contratarla antes de C1 (tiene costo, decide el usuario) |
| P58 | Alojamiento de datos de salud: ¿DigitalOcean (EE. UU., transferencia internacional, Ley 1581) o proveedor con centro de datos en Colombia? ¿Construir o integrar con un software de historia clínica existente? | Decidir en C0 con el concepto legal |
| P59 | Booka Clínica (C1.5): si el dueño elimina su cuenta y era el único miembro, el negocio se conserva pero nadie puede pedir tokens para leer las historias. ¿Se bloquea la eliminación de la cuenta del custodio, se exige otro miembro, o la plataforma entrega una exportación? | Por definir con la asesoría legal (C0) |
| P60 | Fase 12, S2: enlace de la ficha de cliente por un celular no verificado (`security-review-2026-12.md` §3.2) | **Riesgo aceptado por el usuario (2026-12-12), queda pendiente.** Opciones para cerrarlo: (a) código por WhatsApp/SMS antes de enlazar (costo por mensaje; depende de P17); (b) no enlazar automáticamente: lo confirma el negocio, o se enlaza solo por el correo verificado. En todo caso: no copiar el correo de la cuenta a la ficha y que Booka Clínica use solo el correo verificado por el paciente. Revisar antes de abrir Booka Clínica a pacientes reales. |
| P61 | Evolution API (W1): ¿qué números reciben WhatsApp en QA (`WHATSAPP_ALLOWLIST`)? | **Respondida (2026-12-15):** dos celulares de prueba del usuario, solo en el `.env` del servidor de QA (no en Git). |
| P62 | Licencia de Evolution API: pide informar a los administradores que se usa. Hoy está en ADR-0037, en el runbook y en `notifications.md`. ¿Se agrega también un aviso en el portal de administración (frontend)? | Pendiente (usuario) |
| P63 | Evolution 2.4 (W2) es versión preliminar y su licencia reporta conteos de mensajes y la IP del servidor a Evolution Foundation (sin apagado). ¿Se acepta también para PROD (hoy WhatsApp por Evolution no está encendido allí), o PROD se queda en la 2.3.8 con enlaces hasta la 2.4 estable (habría que fijar la imagen por ambiente)? | **Respondida (2026-12-15):** 2.4.0-rc2 también en PROD, con licencia y botones. En PROD desde ese día. |
| P64 | Asistente (BOT3): ¿la cita agendada por el asistente queda `CONFIRMED` o `PENDING_CONFIRMATION`? | ✅ **Respondida (2026-12-17): sin confirmar** (`PENDING_CONFIRMATION`), como en la app. |
| P65 | Asistente (BOT0): topes provisionales de conversaciones al mes: demo 30, Solo 300, Pro 1 000, Premium 3 000 (`assistant-plan.md` §9). | ✅ **Respondida (2026-12-17): aceptados** como provisionales; se fijan en BOT5. |
| P66 | Asistente (BOT0): ¿la demo de 7 días incluye el asistente? | ✅ **Respondida (2026-12-17): sí**, tope de 30 conversaciones. |
| P67 | Asistente (BOT0): prueba de capacidad (§6) necesita un segundo número de prueba vinculado en QA, además del de QA. ¿Cuál? | ✅ **Respondida (2026-12-17):** el usuario vincula otro celular. |
| P68 | Asistente (BOT0): los textos legales (§8) y el ajuste de la política de privacidad necesitan revisión legal antes de PROD (BOT6). | ✅ **Respondida (2026-12-17): revisar y ajustar.** Ajustados en §8 (roles responsable/encargado, transmisión internacional, autorización por conducta inequívoca, versiones). Se recomienda una revisión final de un abogado antes de BOT6. |
| P69 | BOT7: aprobar ADR-0041 y el plan §13 (Meta y Evolution por `ASSISTANT_PROVIDER`). | ✅ **Respondida (2026-12-17): aprobado** («Sí, apruebo, arranca con M1»). |
| P70 | BOT7: la revisión de Meta (Tech Provider) está en curso; al aprobarse, publicar la app y construir el Embedded Signup (M4). | ✅ **Respondida (2026-12-18):** revisión aprobada, app publicada, M4 (backend) hecho. |
| P71 | Las 5 plantillas que faltan en la cuenta real de Booka (`cita_agendada_negocio`, `cita_cancelada`, `cita_reprogramada`, `cita_cambio_barbero`, `recordatorio_cita`) antes de usar Meta en PROD. | ⏳ Usuario (Claude pasa los textos). |
| P72 | ¿Redactar la política interna para solicitudes de autoridades (declarada en la revisión de Meta)? | ⏳ Pendiente del usuario. |
| P73 | Evolution: el código de vinculación cambia cada ~45 s; el portal debería mostrar siempre el vigente. | ⏳ Por decidir (backend + frontend). |
| P74 | BOT7: la app de Meta tiene una sola URL de webhook y hoy apunta a QA. Para PROD: (a) una segunda app de Meta solo para QA (su propia revisión) y la actual apuntando a PROD, o (b) la actual apunta a PROD y QA reenvía o pierde los eventos de Meta. ADR/`environments.md` piden credenciales separadas por ambiente. | ✅ Decidido 2026-12-18 (usuario): opción (a). App de QA `booking-platform-qa` (1911516813497016, config de Embedded Signup 1972597520787279) con el número de prueba, webhook a la API de QA. Pendiente: apuntar el webhook de `booking-platform` a PROD cuando PROD pase a Meta. |
| P75 | BOT7: rotar `ASSISTANT_META_TOKEN_KEY` sin que los dueños reconecten requiere un comando que vuelva a cifrar con la clave nueva (`key_version`). ¿Se construye antes de PROD o se acepta reconectar si la clave se compromete? | ⏳ Por decidir. |

## Nuevas (2026-12-18, fase PG — Booka Gratis)

| # | Pregunta | Propuesta por defecto |
|---|---|---|
| P76 | ✅ **Respondida (2026-12-18): se deja así (usuario).** Tercer negocio (PG-B3): mientras otro negocio del dueño (no el de su demo) siga en Booka Gratis, crear uno más es 409 `UNPAID_BUSINESS_PENDING` (antes: mientras uno estuviera `PENDING_PAYMENT`). ¿Se acepta, o se permiten varios negocios Gratis por cuenta? | Implementado así (un solo negocio Gratis "extra" por cuenta); cambiarlo es una línea de SQL. |
| P77 | ✅ **Respondida (2026-12-18): textos aprobados por el usuario.** Textos de los correos: `EXPIRED` «<negocio> pasó a Booka Gratis» (sigue visible, 50 reservas en línea al mes, un especialista, sin WhatsApp ni asistente; botón «Ver los planes»); `INACTIVE` «<negocio> lleva 6 meses sin actividad en Booka» (si nadie entra antes de la fecha se archiva; no se borra nada; botón «Entrar a Booka»); `TRIAL_ENDING` y `RENEWAL_CANCELED` mencionan Booka Gratis. | Aprobados. |
| P78 | Contrato con el frontend (P-28): el frontend propuso `available:false` con motivo `PLAN` y `monthlyConversations` en `AssistantChannel`; el backend implementó `plan: {included, monthlyMessages, usedMessages}` (mensajes, no conversaciones) y, en lo público, `acceptingBookings` + `bookingsClosedReason` (`PLAN_LIMIT`). | ⏳ Confirmar con el frontend al empezar PG1. |
| P79 | Comando único de PROD (B2): `api admin convert-to-free` cuenta en seco; `--apply` convierte los negocios `EXPIRED`/`PENDING_PAYMENT` a Booka Gratis (sin correo) y ajusta sus profesionales. | ⏳ Ejecutar en PROD solo con autorización explícita, después del despliegue. |
| P80 | Fidelización (FID-2): canal y hora del aviso diario al profesional con sus citas sin cerrar. | ✅ **Respondida (2026-12-19): aprobada la propuesta (usuario).** correo a las 20:00 hora del negocio, al profesional si tiene cuenta y si no al dueño; WhatsApp solo si el usuario lo pide (consume el tope del plan). ⏳ Usuario. |
| P81 | Fidelización (FID-5): textos del aviso «Ganaste un servicio gratis» por correo y de la plantilla `premio_fidelidad` de WhatsApp. | ✅ **Respondida (2026-12-19): textos aprobados por el usuario** (`docs/architecture/notifications.md`, «Aviso de premio de fidelización»). Meta aprobó `premio_fidelidad` como MARKETING; el usuario pidió una de utilidad: `tarjeta_sellos_completa` (2026-12-19, texto informativo sin «gratis»), **aprobada por Meta como UTILITY**. |

## Nuevas (2026-12-19, fase LE — Lista de espera)

| # | Pregunta | Propuesta por defecto |
|---|---|---|
| P82 | Textos del aviso «Se liberó un horario» (correo y Evolution, implementados) y de la plantilla de Meta `horario_disponible` (UTILITY, 5 parámetros; texto propuesto en `notifications.md`, «Aviso de lista de espera»). | ⏳ El usuario revisa los textos y confirma la vista previa antes de crear la plantilla en la cuenta real. |
| P83 | Enlace del aviso: `PUBLIC_APP_URL/{slug}?date=…&professionalId=…&serviceId=…`. El frontend debe leer esos parámetros para dejar elegidos servicio, profesional y día en la página del negocio. | ⏳ Confirmar con el frontend (`waitlist-frontend-prompt.md`). |

## Nuevas (2026-12-21, fase PR — Prospección)

| # | Pregunta | Propuesta por defecto |
|---|---|---|
| P84 | ¿La llave de Google Places del servidor va en un proyecto de Google Cloud aparte del que usa el frontend para las direcciones? | ✅ **Respondida (2026-12-21): mismo proyecto de la app** (usuario: «mismo proyecto»), con una llave de servidor propia. Se le explicó que una suspensión del proyecto afectaría también el mapa y las direcciones de la app; cambiar de proyecto después solo requiere cambiar la llave. |
| P85 | Tope de gasto mensual de prospección (`PROSPECTING_MONTHLY_BUDGET_USD`). La primera carga de las 4 ciudades puede costar ~30 USD (≈2.500 lugares × 0,02 USD; 1.000 gratis al mes). | ✅ **Respondida (2026-12-21): 10 USD al mes** (usuario: «Sí, tope 10 USD»). Valor por defecto de `PROSPECTING_MONTHLY_BUDGET_USD`. Con Cali sola (D1) la primera carga cabe casi entera en el cupo gratis. |
