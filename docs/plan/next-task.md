# Siguiente tarea

**Fase PR — Prospección de negocios** (`docs/plan/prospecting-plan.md`, ADR-0045): backend en QA
(`1907172`) con la llave real; primer barrido de Cali: 5.104 lugares, 330 detallados (cuota diaria de
Google: 300 detalles). Sigue: (1) PR `feature/prospecting-daily-details` → `qa` (corrida diaria de
detalle, tope de Google como DONE `QUOTA`, categorías por turnos) y merge con autorización; (2) revisar
en QA las corridas diarias (~300 por día; Cali completa en unas 3 semanas, casi todo en el cupo gratis);
(3) frontend con `docs/plan/prospecting-frontend-prompt.md`; (4) PROD con autorización aparte (la llave
ya admite la IP de PROD; poner `PROSPECTING_GOOGLE_PLACES_KEY` en su `.env`). Opcional: pedir a Google
más cuota diaria de Place Details.

**Fase LE — Lista de espera** (`docs/plan/waitlist-plan.md`, ADR-0044): backend LE-0 a LE-6 hecho en
`feature/waitlist` (2026-12-19) y probado en DEV (LE-7 local). Sigue: (1) PR `feature/waitlist` → `qa`
(autorizado por el usuario: un solo PR) y CI; merge a `qa` solo con autorización; (2) prueba en QA;
(3) P82: el usuario revisa los textos y confirma la vista previa de la plantilla `horario_disponible`
antes de crearla en Meta; (4) frontend con `docs/plan/waitlist-frontend-prompt.md` (P83);
(5) PROD con autorización aparte.

**Fase FID — Fidelización de clientes** (`docs/plan/loyalty-plan.md`, ADR-0043 aceptado): FID-0 a
FID-7 y el prompt del frontend (`loyalty-frontend-prompt.md`) hechos en `feature/loyalty-plan`
(2026-12-19). Prueba local en DEV ✅ (migraciones arriba, abajo y arriba; 37 comprobaciones de los
endpoints, 0 fallos). PR #178 unido a `qa` y desplegado en QA
(2026-12-19, versión `0a9316c`, migración 77). Sigue: probar en QA los endpoints, el asistente con premio y el WhatsApp del aviso; luego el frontend (prompt de fidelización) y el paso a PROD (PR `qa` → `main`, con autorización). P81: textos aprobados; plantilla `premio_fidelidad` aprobada como MARKETING; a pedido del usuario se reemplaza por `tarjeta_sellos_completa` (aprobada por Meta como UTILITY, 2026-12-19). El aviso diario de citas sin cerrar va a todos los negocios (decisión del usuario).

**Fase PG — Plan Booka Gratis** (`docs/plan/free-plan.md`, ADR-0042). **PG-B1 a PG-B6 hechas** en
`feature/pg-b1-free-plan` (2026-12-18), con los topes por plan aprobados. Siguen: (1) el usuario
revisa los textos de los correos (P77) y la regla del tercer negocio (P76); (2) PR a `qa` y
despliegue en QA (requiere autorización); (3) el frontend empieza PG1 y confirma el contrato
(P78); (4) en PROD, tras desplegar: `api admin convert-to-free` en seco y luego `--apply` solo con
autorización (P79); (5) textos legales PG5 del frontend antes de PROD.

## Última tarea completada
**2026-12-18 — PG-B4, PG-B2, PG-B3 y PG-B6 en `feature/pg-b1-free-plan`:** topes por plan
(mensajes del asistente y avisos de WhatsApp), tope de citas en línea, bajar a Gratis sin borrar,
profesionales ajustados, comando único para PROD e inactividad (aviso a 6 meses, archivo a 12).
`task check` ✅; integración ver `test-results.md`.

**2026-12-18 — BOT7 en QA (PR #169, #170, #171):** asistente desplegado en QA con Meta como
proveedor; términos `meta-v1`; worker arreglado (`CheckAPI`); app de Meta separada para QA
(`booking-platform-qa`, P74) con webhook y suscripción verificados; el número de notificaciones de
Booka no puede ser el de un asistente (`BOOKA_NUMBER`). Plantillas de recordatorios creadas en la
cuenta real (en revisión de Meta). Detalle en `progress.md`.

**Siguiente (en orden):**
1. **Frontend:** implementar el panel solo Meta (`docs/plan/assistant-frontend-prompt.md`) y
   desplegarlo en QA (repositorio del frontend; no se toca desde aquí).
2. **Prueba M4 real en QA:** el usuario conecta con Embedded Signup el número de su portafolio
   "Prowellnes Colombia" a un negocio de prueba; luego prueba de ida y vuelta del asistente
   (mensaje, IA, respuesta). Ojo: si ese número tiene clientes reales, sus mensajes llegan a QA.
3. **Plantillas de la cuenta real:** confirmar la aprobación de las 5 plantillas.
4. **Notificaciones por Meta en QA:** `WHATSAPP_PROVIDER=meta` con el número de prueba y
   documentar el cambio de proveedor en `docs/operations/whatsapp-meta.md`.
5. **Antes de PROD:** apuntar el webhook de la app `booking-platform` a PROD, configurar el `.env`
   de PROD y rotar el App Secret viejo y la llave de OpenAI (riesgos aceptados).
6. **Mejoras anotadas:** la verificación del despliegue debe cubrir el worker; llaves sintéticas
   que gitleaks vuelve a marcar en cada squash; alerta cuando fallan los envíos de Meta.

**2026-12-18 — BOT7 M7 en `feature/bot7-assistant-meta`:** guía `docs/operations/whatsapp-meta.md`
(variables, clave de los tokens, configuración en Meta, encendido por ambiente, App Secret,
diagnóstico). Meta configurado: dominios del portal y Embedded Signup `1995714888066649`.
`task check` ✅. **BOT7 completo en backend.**
**Sigue:** (1) el usuario restablece el App Secret y se actualiza QA y local (guía §7); (2) el
frontend implementa el Embedded Signup; (3) decidir P74 (webhook QA/PROD) y P75 (rotación de la
clave); (4) PR único del bot a `qa` (requiere autorización) y prueba real de M4 en QA.

**2026-12-18 — BOT7 M4 (backend) en `feature/bot7-assistant-meta`:** el dueño conecta su propio
número con Embedded Signup (`POST …/assistant/channel/meta`): números de la app WhatsApp Business
y números nuevos; token y PIN cifrados (00065); envío con el token del negocio; desvincular y
monitor. `task check`, `sqlc:check`, integración, contrato y seguridad ✅. Especificación y prompt
del frontend: `docs/plan/assistant-embedded-signup-frontend.md`.
**Sigue:** M7 — guía de variables y secretos (`META_APP_ID`, `META_EMBEDDED_SIGNUP_CONFIG_ID`,
`ASSISTANT_META_TOKEN_KEY`, suscripción de la app). Tareas del usuario: crear la configuración de
Embedded Signup en Meta, agregar los dominios del portal, restablecer el App Secret. Luego, con el
botón del frontend, la prueba real de M4 y un solo PR a `qa` (requiere autorización).

**2026-12-18 — BOT7 M6 en `feature/bot7-assistant-meta`:** prueba real con el número de prueba de
Meta y la API local: recibir, botones, paso a persona, IA, nota de voz, bandeja y cita agendada
con botón ✅. Arreglo de compose: la `api` recibe `WHATSAPP_ACCESS_TOKEN` y
`WHATSAPP_PHONE_NUMBER_ID`. QA revertido. Meta aprobó la revisión de la app.
**Sigue:** M7 — variables, secretos y guía de operación (incluida la suscripción de la app a cada
cuenta de WhatsApp). Luego M4 (Embedded Signup) con aprobación del usuario.

**2026-12-17 — BOT7 M5 en `feature/bot7-assistant-meta`:** la bandeja de un canal Meta solo
responde dentro de las 24 h del último mensaje del cliente (409 `WINDOW_CLOSED`); el
administrador de la plataforma vincula un número de la cuenta de Booka a un negocio
(`PUT /api/v1/admin/businesses/{businessId}/assistant/meta-number`, verificado en Graph,
auditado); migración 00064 permite reutilizar un número desvinculado. `task check`,
`sqlc:check`, integración y contrato ✅.
**Sigue:** M6 — contrato/integración/seguridad y QA con el número de prueba de Meta (requiere
autorizar el despliegue a QA). M4 espera a Meta; M7 documentación de variables.

**2026-12-17 — BOT7 M3 en `feature/bot7-assistant-meta`:** el webhook de Meta
(`/webhooks/whatsapp`) verifica la firma una vez y reparte por número: Booka → notificaciones,
número de un negocio → asistente (una vez por `wamid`; número desconocido ignorado). Duración de
las notas de Meta leída del audio. `task check`, `sqlc:check` e integración ✅.
**Sigue:** M5 — ventana de 24 h en la bandeja (409 `WINDOW_CLOSED`) y vinculación de un número
de Meta por el administrador de la plataforma.

**2026-12-17 — BOT7 M2 en `feature/bot7-assistant-meta`:** cliente Graph compartido
(`internal/platform/meta`) usado por notificaciones y por el asistente; mensajería del asistente
por Meta (texto, botones, audio). `task check` e integración ✅.
**Sigue:** M3 — webhook único `/webhooks/whatsapp` enrutado por `phone_number_id` (número de
Booka → notificaciones; número de un negocio → asistente), firma verificada una vez,
idempotencia por `wamid`.

**2026-12-17 — BOT7 M1 en `feature/bot7-assistant-meta`:** cada canal guarda su proveedor
(migración 00063); `Gateway` separado en `Linker` y `Messenger`; `ASSISTANT_PROVIDER`
(evolution|meta, defecto evolution); con `meta` el dueño recibe 409
`ASSISTANT_LINK_UNAVAILABLE` hasta M5. Evolution sin cambios. `task check`, `sqlc:check` e
integración ✅.
**Sigue:** M2 — `internal/platform/meta` (cliente Graph movido desde notificaciones) y la
mensajería de Meta (texto, botones, audio) con servidor simulado. M4 espera a Meta.

**2026-12-17 — BOT7 M0 en `feature/bot7-assistant-meta`:** ADR-0041 (propuesto) y plan §13: el
asistente también por la API oficial de Meta, elegido con `ASSISTANT_PROVIDER` y recordado por
canal; Evolution igual. Meta: app pasada a Tech Provider y revisión enviada (hasta ~20 días).
**Sigue:** el usuario aprueba ADR-0041 y §13 (P69) → M1 (separar `Gateway` en vinculación y
mensajería, parámetro y migración del proveedor). M4 (Embedded Signup) espera a Meta.
Pendiente de BOT2a: ver en el celular la reconexión sola (otro día), P73 y revocar la clave de
OpenAI expuesta.

**2026-12-17 — BOT2a (notas de voz) en `feature/bot2a-assistant-voice` (nace de BOT4):** el
worker descarga la nota de Evolution, la transcribe con OpenAI `gpt-transcribe` (pistas con los
nombres del negocio), guarda solo el texto y responde como si fuera escrita; límites de 2 min y
10 por hora; confianza baja marcada para que el modelo confirme. Bandeja con la transcripción.
`task check` e integración ✅.
Evaluación con 60 notas sintéticas: fecha y hora 60/60, p90 7,2 s, ≈ USD 1,13
(`docs/testing/assistant-voice-eval-2026-12-17.md`).
**Sigue:** prueba en el celular (nota de voz real, ogg/opus). Revocar la clave de OpenAI que se pegó
en el chat al terminar las pruebas locales.
Después, con autorización: el PR único a `qa` (BOT0–BOT4 + BOT2a), despliegue en QA con las dos
claves y limpieza del montaje local. El frontend ya tiene su prompt (canal y bandeja).

**2026-12-17 — BOT4 (bandeja del equipo) en `feature/bot4-assistant-inbox`:** cuando el cliente
pide una persona se avisa por correo al equipo (uno por conversación cada 30 min); cualquier miembro
ve la bandeja, toma la conversación, escribe desde el número del negocio (con su nombre) y la
devuelve al asistente. API documentada en OpenAPI; aislamiento entre negocios en la suite de
seguridad. `task check`, `sqlc:check`, integración ✅.
Probado en el celular: tomar, responder y devolver ✅.
**Sigue:** prompt para el frontend
(bandeja en el portal, ruta `/b/{negocio}/whatsapp`); con autorización: BOT2a, o el PR único a
`qa`, despliegue en QA y limpieza del montaje.

**2026-12-17 — BOT3 (agendar, cambiar y cancelar con botón) en `feature/bot3-assistant-booking`:**
el modelo propone y el cliente confirma con un botón que atiende el servidor; nada se escribe sin
el botón. `task check`, `sqlc:check`, integración (concurrencia incluida) ✅ y evaluación 47/47
con Claude real. PR #168 (BOT0–BOT2) abierto con CI en verde, **sin merge** (el usuario quiere un
solo PR a `qa` al final).
Probado en el celular del usuario: agendar, cambiar y cancelar ✅.
**Sigue:** aprobación de BOT4 o BOT2a; al terminar las fases locales, un PR a `qa`,
despliegue en QA y limpieza del montaje (todo con autorización).

**2026-12-17 — BOT2 (Claude en solo lectura) en `feature/bot2-assistant-ai`:** responde el texto
libre con los datos del negocio, busca horarios reales con `buscar_horarios`, pasa a una persona
con `pasar_a_humano`, cae al menú si el modelo falla; tope por hora y uso mensual. `task check`,
`sqlc:check` e integración ✅ (modelo simulado).
Probado en el celular del usuario con Claude real (horarios iguales al motor, sin datos
inventados, paso a persona, ≈ USD 0,01 por respuesta).
Evaluación de texto: 41/41, p90 4,2 s, ≈ USD 0,37 por corrida
(`docs/testing/assistant-eval-2026-12-17.md`). El usuario decidió no rotar la llave por ahora.
**Sigue:** PR a `qa` (BOT0 + BOT1 + BOT2) abierto; con autorización: merge, despliegue en QA con
`ANTHROPIC_API_KEY` en el `.env` del servidor y prueba con el número de QA;
luego un PR a `qa` con BOT0 + BOT1 + BOT2 (autorización) y aprobación de BOT2a.

**2026-12-17 — BOT1 (canal del asistente, sin IA) listo en `feature/bot1-assistant-channel`:**
módulo `assistant`, cliente `platform/evolution`, migración 00057, endpoints del dueño (vincular
por QR o código con términos, estado, encender/apagar, desvincular), webhook interno, aviso +
menú, STOP/INICIAR, monitor y retención; `task check` e integración ✅.
**Sigue (cada paso con autorización):** un PR a `qa` con BOT0 + BOT1; en QA `.env` con
`ASSISTANT_ENABLED=true`, `ASSISTANT_ALLOWLIST` y `EVOLUTION_ASSISTANT_WEBHOOK_TOKEN` (generado en el
servidor), vincular un número de prueba y probar el menú; prompt para el frontend (panel del
dueño); luego aprobación de BOT2a.

**2026-12-17 — BOT0 cerrado:** ADR-0039, ADR-0040 y `assistant-plan.md` aprobados; prueba de
capacidad en QA hecha (≈ 34 MiB por número vinculado; tope del piloto `ASSISTANT_MAX_INSTANCES = 5`;
≈ 25 negocios en el servidor actual; `assistant-plan.md` §6.1).
**Sigue:** PR de `feature/b0-whatsapp-assistant` a `qa` (autorización) y aprobación de BOT1. La
cuenta de OpenAI hace falta recién en BOT2a.

**2026-12-17 — Incidente de páginas públicas en 404, cerrado** (Booka `05a3def`, clínico
`332a2c5`): las webs y todo lo de Booka en la red compartida usan `booka-api`; la API clínica se
llama `clinical-api`; la CI rechaza `api:8080` en la pila PROD; los dos scripts de despliegue
(reinstalados en el servidor) hacen rollback ante alias repetidos; `prod-uptime` vigila las
páginas públicas. **Sigue:** lo pendiente de abajo (prueba de WhatsApp en PROD, DIVIPOLA,
Dependabot #139–#142).

**2026-12-15 — WhatsApp por Evolution 2.4.0-rc2 en PROD** (`d158456`): licencia activa, número
dedicado vinculado a la instancia `booka`, botones encendidos, tope diario 200. QA desvinculado y
con WhatsApp apagado desde su `.env`. **Sigue:** prueba real del usuario en PROD (una cita suya en
un negocio real: Confirmar, Cambiar hora y cancelar); luego DIVIPOLA cuando el frontend confirme,
Dependabot (#139–#142) y, más adelante, la API oficial de Meta (P17: negocio ya verificado).

**2026-12-15 — Confirmar ya no gasta los demás botones:** en QA (`728e4dd`) y validado por el
usuario en su celular (confirmar, cambiar hora después de confirmar, cancelar, botón gastado).
**Sigue:** W1/W2 a PROD con autorización, tras responder P63 (Evolution 2.4.0-rc2 con licencia y
telemetría, o 2.3.8 sin botones). Pasos en `docs/operations/whatsapp-evolution.md`.

**2026-12-15 — W2, botones de respuesta con Evolution 2.4** en `feature/whatsapp-evolution-buttons`
(ADR-0038). **Sigue:** PR a `qa` (autorización); en QA poner `EVOLUTION_BUTTONS=true` y
`EVOLUTION_WEBHOOK_TOKEN` (generado en el servidor), quitar el override
`docker-compose.evo-rc2-test.yml`, desplegar, revisar el log del worker ("buttons":true, sin
"webhook not configured") y probar cada botón (Confirmar, Cambiar hora, Cancelar) en el celular de
prueba; idealmente también en un iPhone o Android distinto. Luego PROD con autorización.

**2026-12-15 — W1 validado en QA** (6 avisos enviados y recibidos). Evolution de QA ya corre la
2.4.0-rc2 activada (override local hasta desplegar W2).

**2026-12-15 — W1, WhatsApp por Evolution API** en `feature/whatsapp-evolution` (ADR-0037).
**Sigue:** PR a `qa` (autorización); en QA, `.env` y vínculo del número dedicado
(`docs/operations/whatsapp-evolution.md`) con los números de prueba que reciben (P61); probar los
avisos y los enlaces; luego PROD con autorización.

**2026-12-15 — Ciudades públicas y teléfonos internacionales en PROD (`e858bf8`).** **Sigue:**
G1 paso 2, migración DIVIPOLA en `feature/colombia-divipola` (`e567aec`), cuando el frontend
confirme que su tarea 1 (sitemap y ayudas de QA con `GET /api/v1/businesses/cities`) está en `qa`;
el frontend también hace el selector de indicativo (tarea 2).

**2026-12-14 — Booka en PROD con portales, Wompi producción y administrador:** arreglo
`booka-api` en PROD (`a44069a`); portales del frontend desplegados; Wompi producción activo
(webhook configurado); cuenta del usuario con `platform_admin`. **Sigue:** primer pago real del
usuario; antes de abrir, B3+B4 y D1 (plan y aprobación) y C3; antes de pacientes reales en
Clínica, P60 y los conceptos legales (P57–P59, P41, P53). Sugerido: regenerar las llaves
privadas de Wompi producción (pasaron por el chat).

**2026-12-14 — G1 paso 1:** `GET /api/v1/businesses/cities` (ciudades con negocios públicos) en
`feature/public-cities-with-businesses`. **Sigue:** en QA, el usuario pasa el prompt al frontend
(sitemap y ayudas de QA usan el endpoint); luego G1 paso 2, migración DIVIPOLA (33 departamentos,
1.122 municipios, `cities.code` DANE), con plan aprobado.

**2026-12-14 — P-24 en PROD (`843a84f`) e incidente `api`:** Caddy de PROD mandaba
`api.booka.com.co` a la API clínica (alias `api` que le pone Compose). Mitigado en el servidor;
arreglo permanente en `feature/prod-api-alias` (alias `booka-api`). **Sigue:** PR a `qa`, `qa → main`
y `release-prod` (autorización). **No desplegar Clínica en PROD antes.**

**2026-12-14 — P-24 backend:** la etiqueta de la tarjeta sale de lo que Wompi devuelve al crear la
fuente (`bin` → marca, `last_four`) en `feature/p24-card-label`. **Sigue:** PR a `qa`
(autorización) y validar en QA guardando una tarjeta sandbox sin `brand`/`lastFour`.
El frontend no necesita cambios.

**2026-12-14 — Fase 13 · 13.4: Booka y Booka Clínica en PROD** (`c13de02` / `4c3559f`), base
vacía verificada, respaldos cifrados en Spaces funcionando. **Sigue:** el usuario pone
`RESEND_API_KEY` (hoy un marcador); PR `feature/backup-verify-init-race`
en los dos repositorios; portales web (agente del frontend); cuenta de administrador; 13.5.

**2026-12-14 — Fase 13 (producción), ambiente y 13.3 del backend:** Droplet `booking-prod`
(`64.225.24.107`), PostgreSQL administrado `booking-prod-db` (bases `booking` y `clinical`),
Spaces `booking-prod-backups`, DNS de `booka.com.co` y Resend verificados. Stack PROD, scripts y
`release-prod` en `feature/phase13-prod-stack` (`docs/operations/prod-deployment.md`).
Booka Clínica: su stack PROD en `feature/phase13-prod-stack` de `clinical-platform-backend`
(`9285d59`); runtime clínico renombrado a `app_runtime` (lo exigen sus migraciones).
**Sigue:** PR de las dos ramas (autorización); 13.4 (preparación única
del servidor, llave age de respaldos, llaves de CI, `RESEND_API_KEY`, `qa → main` con merge commit,
primer despliegue); fase 12 restante (B3+B4, D1) antes de abrir.
**Para el usuario:** dejar un solo registro DMARC en GoDaddy.

**2026-12-12 — Fase 12 mínima: C1 y C2** en `feature/phase12-load-security`: k6 contra QA (cero
dobles reservas, p95 104 ms) y revisión OWASP (`docs/testing/security-review-2026-12.md`).
Corregidos S1, S3, S4 y S5 en la misma rama; S2 queda como riesgo aceptado (P60).
**Sigue (con autorización):** merge del PR a `qa` y E2E; luego B3 + B4 (retención y purgas) y D1
(monitoreo). A1 (MFA) aplazada por el usuario.
**Para el frontend:**
- nuevo 409 `ACTIVE_APPOINTMENTS_LIMIT` al reservar;
- 429 `RATE_LIMITED` al agregar muchos miembros o profesionales seguidos;
- las PNG de 16 bits de más de 12 MP se rechazan (400 con `IMAGE_TOO_BIG` en el campo `image`, el mismo error de siempre).

**2026-12-12 — 11B.4 W5 Wompi en QA:** PR #134 en `qa` (`451d27c`), QA con Wompi sandbox; prueba
real 0 fallos (Nequi aprobado y rechazado, cobro en checkout, Web Checkout firmado). **Falta:** URL
de eventos en el panel de Wompi, un pago por Web Checkout en el navegador, el formulario del
frontend y rotar las llaves de prueba.

**2026-12-12 — 11B.4 Wompi (W0–W4)** en `feature/wompi-gateway` (ADR-0036; P47 resuelta): adaptador
Wompi (Web Checkout firmado, eventos con checksum, cobro con fuente de pago), conciliación cada
15 minutos, guardar el método de pago (`GET …/payment-method/setup`, `PUT …/payment-method`) y
cobro del método guardado en el checkout. Go 1.27.5 (fallas de seguridad de la biblioteca estándar).
**Sigue (con autorización):** PR a `qa`; luego **W5**: secretos de sandbox en el `.env` de QA
(rotar los que se expusieron), URL de eventos en el panel de Wompi y validación manual. Verificar
en el sandbox lo pendiente del ADR-0036 (aceptación en cobros con fuente, formato de la consulta
por referencia, `recurrent`).
**Para el frontend:** formulario de tarjeta/Nequi con tokenización directa en Wompi, casillas de
aceptación y `checkoutUrl: null` en el checkout (ver ADR-0036 y el contrato).

**2026-12-07 — Lote C en QA:** PR #131 (aquí) y #18 (clínico) fusionados y desplegados; prueba
real 36/36. **Para el frontend:** el paciente entra con su cuenta (sin código) cuando el negocio lo
registró con el correo verificado de la cuenta; sin adjuntos; exportaciones del día y enlace nuevo;
`ProblemCode` en el contrato clínico. **Siguiente:** CL10 cuando el frontend termine CL9.

**2026-12-07 — Lote C** en `feature/cl-batch-c`: PC-C17 aquí (el token de paciente trae las fichas
con el correo verificado de la cuenta); en el backend clínico PC-C2, PC-C10 y el resto de PC-C17.
**Sigue:** PR a `qa`, con autorización.

**2026-12-06 — Lote B en QA:** PR #129 (aquí) y #16 (clínico) fusionados y desplegados; prueba
real 30/30. **Para el frontend:** ya están en QA `clinical` en `/me/memberships`, el directorio
del equipo, mis borradores, el registro de accesos y la búsqueda por los 16 tipos de documento.
**Siguiente (con aprobación):** PC-C2, C6, C10 y PC-C17.

**2026-12-05 — Lote B (PC-C3 aquí)** en `feature/cl-batch-b`: `clinical` en `/me/memberships` y
el rol de las membresías con los cuatro valores. El resto del lote (PC-C1, C4, C5, C9) está en el
backend clínico. **Sigue:** PR a `qa`, con autorización.
**Para el frontend:** el selector de negocios usa `clinical` en vez de pedir un token por
negocio; directorio del equipo, mis borradores, registro de accesos y búsqueda por los 16 tipos de
documento en el backend clínico.

**2026-12-05 — Lote A en QA:** PR #127 (aquí) y #14 (clínico) fusionados y desplegados; prueba
real 24/24. PC-C15: opción B (sin cambios); PC-C7: cerrada. **Siguiente (con aprobación):** lote
B — PC-C1 (directorio del equipo), PC-C3 (estado de Clinical en `/me/memberships`, aquí), PC-C4
(borradores), PC-C5 (registro de accesos) y PC-C9 (búsqueda por tipo de documento).
**Para el frontend:** PC-C11, C12, C13, C14 y C16 ya están en QA; PC-C8 no se reproduce; PC-C15
se queda con el texto "disponible cuando el profesional entre"; PC-C7 cerrada.

**2026-12-05 — Lote A de las propuestas clínicas del frontend (PC-C13 y PC-C16 aquí)**, en
`feature/cl-batch-a` (junto con la validación en QA de la fase CL). Aprobado por el usuario.
- PC-C16: `POST /api/v1/admin/businesses/{id}/subscription/end-trial` termina una demo en curso
  ya (409 `NOT_TRIALING` si no hay demo en curso); el negocio pierde el derecho al instante
  (Booka Clinical usado queda `READ_ONLY`) y el trabajo horario lo marca `EXPIRED`;
  `extend-trial` lo reabre. Auditado `subscription.trial_ended`.
- PC-C13: `clinicalProfession` en `GET /api/v1/business-types`.
- Sigue: PR a `qa` con autorización (el del backend clínico lleva PC-C8, C11, C12, C14 y el texto
  del PDF).
**Para el frontend:** en QA, terminar la demo de un negocio clínico de prueba (que ya usó Booka
Clinical) con `end-trial` para probar el solo lectura; `clinicalProfession` en los tipos públicos.

**2026-12-04 — Fase CL validada en QA:** PR #126 (aquí) y #13 (clínico) fusionados y desplegados;
prueba real 42/42. Sigue CL9 (frontend, otro agente) y CL10 (seguridad y E2E con el frontend).

**2026-12-04 — CL7 y CL8**, solo en el backend clínico (sin cambios en Booka). Con eso termina el
backend de la fase CL. Sigue el PR único de la fase en los dos repositorios, con autorización.
**Para el frontend:**
- botón "Historia en PDF" en la ficha del paciente: `GET /api/v1/patients/{id}/record.pdf` del
  backend clínico (no para Recepción);
- el portal web llama a la API clínica desde `booka-app-qa` (CORS); la CSP del portal debe permitir
  ese origen en `connect-src`.

**2026-12-04 — CL6:** pase de atención (`clinical-pass`) para atender una cita en Booka Clinical,
en `feature/cl6-attend-from-appointment`. Se acumula.
**Para el frontend:** botón "Atender" en la cita. Pide el pase, llama a
`POST /api/v1/appointments/attend` del backend clínico (si responde `PATIENT_DATA_REQUIRED`, pide
solo el documento) y abre la atención o la sesión con `bookaAppointmentId`.

**2026-12-04 — CL5:** roles Recepción y Asistente (agenda de todo el negocio, sin configurar nada,
fuera del plan) y `nm` en el token clínico, en `feature/cl5-team-from-booka`. Se acumula.
**Para el frontend:**
- invitar con `RECEPTION` o `ASSISTANT`;
- agenda completa para esos roles;
- ocultarles estadísticas, reseñas, equipo, servicios y horarios.

**2026-12-04 — CL4:** el token clínico de un negocio de tipo clínico lleva `ck`, `bn` y `cp`, y el
backend clínico lo inscribe solo. Se acumula en `feature/cl3-clinical-by-type`.

**2026-12-04 — CL3 (tipo de negocio → Booka Clinical)** en `feature/cl3-clinical-by-type`:
incluido en la demo y en los planes pagados, solo lectura sin derecho, la fila de conservación en
el primer uso. Se acumula con el resto de la fase CL para un solo PR (decisión del usuario).
**Para el frontend:**
- `clinical` en la lista de tipos;
- `included` y los campos que pueden venir en `null` en `clinical-product`;
- `clinical` y `clinicalProfession` en la API de tipos del administrador.

**2026-12-04 — Booka Clinical dentro de Booka (fase CL del repositorio clínico):** plan aprobado
(ADR-0035). Del lado de Booka: CL3 (tipo de negocio → Clinical), CL5 (Recepción,
Asistente y profesión) y CL6 (de la cita al paciente). Los tipos de negocio de salud ya están en
QA (PR #125, `5f652e4`).

Mantenimiento — Tipos de negocio de salud (2026-12-04): consultorio médico, medicina estética, odontología,
fisioterapia, psicología y nutrición (migración 00052), en `feature/health-business-types`.
**Para el frontend:** nada que cambiar; la lista sale de `GET /api/v1/business-types`.
**Por diseñar (con aprobación):** activación automática de Booka Clinical por tipo de negocio, y
el rol Recepción (personal sin servicios).

Anterior: Fase 11B, tarea 11B.3 — Renovación automática, pago atrasado, avisos y retención (2026-11-28,
ADR-0025), en `qa` (PR #91) y validada en QA: E2E 289/289. **Para el frontend:** mostrar `PAST_DUE` («no pudimos cobrar, actualiza tu
pago») con el botón de pagar, y `EXPIRED` con la fecha de borrado.

**Después:** 11B.4 — negocios pagados sin límite (uno pendiente de pago a la vez, 409
`UNPAID_BUSINESS_PENDING`): en `qa` (PR #92), E2E 297/297.

**Después:** 11B.5 — cancelar la renovación automática (P-15, ADR-0026) en `feature/cancel-renewal`
(incluye 11B.4): en `qa` (PR #92) y validada en QA, E2E 297/297.

**Fase 11B cerrada (2026-11-28, aprobación del usuario).** P46, P48 y P49 resueltas; P47
(pasarela real y DIAN) aplazada a productivo.

**Después:** Tarea M1 — Métricas del administrador (ADR-0027) y tarea M2 — foto de perfil del
profesional: en `qa` (PR #94, `4668c14`) y validadas en QA, E2E 302/302. **Para el frontend:**
tablero del portal administrador (`/admin/metrics/*`) y «Cambiar foto» del profesional
(`photoUrl` en el catálogo).

**Después:** Tarea M3, indicadores de adquisición y configuración (ADR-0028): en `qa` (PR #96,
`a6183ef`) y validada en QA. E2E 334/334 con el bloque de administrador (PR #97 corrigió el
script).
**Para el frontend:**
- Selector «¿cómo nos conociste?» (`acquisitionChannel`) al crear un negocio.
- Pantalla del gasto de adquisición en el portal del administrador.
- Tableros de configuración, primera reserva, CAC y MRR histórico.

**Después:** Tarea P-17, foto del profesional en las citas (propuesta del frontend, aprobada
2026-11-29): en `qa` (PR #100, `89bf32f`) y validada en QA, E2E 338/338. **Para el frontend:** usar `professional.photoUrl` en «Mis
citas» y `professionalPhotoUrl` en la agenda, y quitar las consultas al catálogo y a la lista del
equipo.

**Después:** Direcciones del cliente y búsqueda cercana (ADR-0030, aprobada 2026-11-29), en
`qa` (PR #104, `cbb5bdc`) y validada en QA: E2E 351/351. El PR #105 corrigió la fecha de Bogotá
del script. **Para el frontend:**
- Pantallas de direcciones con Google Maps (`/me/addresses`).
- Búsqueda «Cerca de» con `lat`, `lng` y `radiusKm`, mostrando `distanceMeters`.

**Después:** Bajas (ADR-0029), en un solo PR desde `feature/business-inactivation` (decisión del
usuario): en `qa` (PR #107, `20de93d`), migraciones 00041–00044 aplicadas en QA, E2E 373/373.

**Para el frontend, T3:**
- «Eliminar mi cuenta» con la contraseña, explicando los 30 días.
- Ante el 403 `ACCOUNT_DELETION_PENDING`, la pantalla «Tu cuenta se eliminará: ¿reactivarla?».
- La página web de eliminación que pide Google, con este mismo endpoint.

**Para el frontend, T2:**
- «Desactivar mi cuenta» con la contraseña.
- Ante el 403 `ACCOUNT_DEACTIVATED` al iniciar sesión, la pantalla «¿Reactivar tu cuenta?», que
  llama a `POST /auth/reactivate`.

**Para el frontend, T1:**
- Opción «Pausar negocio» con la contraseña, que muestre cuántas citas se cancelaron.
- Mostrar el estado `INACTIVE` y la opción «Reactivar» (o pagar si sale `PAYMENT_REQUIRED`).
- El 409 `BUSINESS_INACTIVE` en la agenda.

**Después:** Favoritos del cliente (ADR-0031, aprobado 2026-11-30): en `qa` (PR #110, `11aec9a`) y
validada en QA, E2E 386/386. **Para el frontend** (P-21):
- «Mis favoritos» en la página de inicio de la web y de la app (`GET /me/favorites`), con los no
  disponibles marcados.
- El corazón en la búsqueda y en la página del negocio (`PUT`/`DELETE /me/favorites/{businessId}`),
  y el aviso de `FAVORITE_LIMIT`.
- El número `favoritesCount` en el panel del dueño.

**Después:** Descuentos en los servicios (ADR-0032, aprobado 2026-11-30): en `qa` (PR #111,
`63f3fda`), migraciones 00045 y 00046 aplicadas en QA, E2E 386/386. **Para el frontend** (P-22):
- Portal del dueño: «Promociones» (`/business/{id}/discounts`): crear, cambiar, terminar; estados.
- Catálogo: precio tachado y nombre de la promoción (`discount`); «Con descuento» (`hasDiscount`).
- Reserva: el precio del día elegido (`price` de la disponibilidad).
- Citas: `listPriceMinor`, `discountPercent` y lo pagado; estadísticas: `discountsMinor`.

**Después:** Propuestas del frontend, lote 1 (P-14, P-7, P-13; plan de 5 lotes aprobado
2026-11-30, ver `roadmap.md`), en `qa` (PR #113, `51f63a8`), migración 00047 y Caddyfile aplicados, E2E 389/389. **Para el frontend:** marcar P-7,
P-13 y P-14 como implementadas; el personal web verá vencer la sesión a los 30 min sin uso.

**Después:** Propuestas del frontend, lote 2 (P-1, P-3, P-8, P-4; plan aprobado 2026-12-01) en
`qa` (PR #115, `fa07931`), E2E 399/399.
**Para el frontend:**
- Selector de negocio con `business` de `GET /me/memberships` (sin una llamada por negocio).
- «Editar mi nombre» con `PATCH /me`.
- Reprogramar con `serviceId` de la cita, no por el nombre del servicio.
- Abrir una cita (`GET /business/{id}/appointments/{appointmentId}`) y la ficha del cliente
  (`GET /business/{id}/customers/{customerId}`) desde un enlace.

**Después:** lote 3, P-2 y P-16 (plan aprobado 2026-12-01), en `qa` (PR #117, `a0781c6`),
E2E 406/406. **Para el frontend:**
- Geografía del administrador con `GET /admin/countries`, `…/countries/{code}/divisions` y
  `…/divisions/{id}/cities`, que incluyen los inactivos para reactivarlos.
- Moderación de reseñas con `GET /admin/businesses/{id}/reviews?hidden=true`, también para negocios
  suspendidos. Esa lista trae `hiddenAt` y `hiddenBy`.

**Después:** lote 4, P-18 y P-23 (plan aprobado 2026-12-02), en `qa` (PR #119, `1113af1`),
migración 00048 aplicada en QA, E2E 408/408. **Para el frontend:**
- Usar `City.center` para centrar el mapa y sesgar las sugerencias, y quitar la consulta a Google
  Places.
- Marcar todos los campos de `errors[]` de un 400, no solo el primero.

**Después:** G-17, versión mínima de las apps (lote 5, ADR-0033, plan aprobado 2026-12-02), en
`qa` (PR #121, `9fc48ea`), migración 00049 aplicada en QA, E2E 417/417. **Para el frontend:**
- Enviar `X-App-Name`, `X-App-Platform` y `X-App-Version` desde las apps móviles.
- Mostrar la pantalla de bloqueo ante un 426 `UPGRADE_REQUIRED` (botón a `storeUrl`) y al abrir con
  `GET /app-versions`; mostrar un aviso con `UPDATE_AVAILABLE`.
- En el portal del administrador, la pantalla «Versiones de las apps» (`GET`/`PUT
  /admin/app-versions`). La versión se registra cuando la tienda ya la publicó.

**Siguiente:** P-5 después de A1 (MFA); G-02 cuando el frontend escriba su propuesta.
Después, fase 12, pruebas integrales y piloto. El plan está en `roadmap.md` y se ejecuta
antes de salir a productivo (decisión del usuario, 2026-11-29). **No iniciar sin aprobación
explícita.** Al aprobarse, se empieza por A1 (MFA de administradores) presentando su plan antes de
implementar. Opciones abiertas: P50 (piloto) y P51 (endurecimiento).

Anterior: Fase 11B, tarea 11B.2 — Pago de planes con pasarela simulada (ADR-0024), en `qa` (PR #90) y
validada en QA: E2E 289/289.

Anterior: Fase 11B, tarea 11B.1 — Planes, una demo por cuenta y límite de profesionales (ADR-0023), en
`qa` (PR #89) y validada en QA: E2E 280/280.

Anterior: Tipos de negocio y filtro de la búsqueda (2026-11-28, ADR-0022), en `qa` (PR #86) y validados en
QA: E2E 275/275. **El frontend debe enviar
`types` al crear un negocio** (ahora obligatorio), mostrar `types` y usar `GET /business-types`
para el selector y el filtro `type` de la búsqueda.

Anterior: Reseñas y calificaciones de negocios y profesionales (2026-11-28, ADR-0021), en `qa` (PR #84) y
validadas en QA: E2E 266/266. El frontend debe crear la página para calificar (recibe
`?appointmentId=`), mostrar `rating` en la página pública, la búsqueda y el catálogo, y la lista de
reseñas. `APPOINTMENT_REVIEW_URL` ya apunta en QA a `/citas/calificar` y el texto del correo está
aprobado (P45 resuelta).

Anterior: Imágenes del negocio (logo, portada) y portafolio de los profesionales (2026-11-27), en `qa`
(PR #82, 2026-11-28) y validadas en QA: E2E 257/257. El frontend puede usar `logoUrl`, `coverUrl`,
el portafolio y las subidas `multipart/form-data` (campo `image`). Antes de PROD: P44 (respaldo
del volumen `media` o Spaces).

Anterior: P-11 y P-12 — Más negocios por dueño y estadísticas (2026-11-27), en `qa` (PR #80) y validadas
en QA: E2E 248/248. El frontend debe enviar `Idempotency-Key` en «Crear otro negocio», explicar
`OWNED_BUSINESS_LIMIT` y registrar P-11 y P-12 como implementadas en su documento.

Anterior: Operación QA (2026-11-27): botón «Reagendar» de los correos hacia
`https://booka-app-qa.duckdns.org/citas/reagendar`, en `qa` (PR #78) y validado en QA (E2E 239
PASS, 0 fallos, con `RESCHEDULE_URL`).

Anterior: P-9 y P-10 — Horas libres del personal y citas de un cliente (2026-11-26), en `qa` (PR #76) y
validadas en QA: E2E 241/241 (con `APP_URL=https://booka-app-qa.duckdns.org`).

Anterior: P-6 — Correos de identidad con la marca Booka (2026-11-26), en `qa` (PR #73) y validada en
Mailpit de QA. Fase 7 aprobada por el usuario (2026-11-25).

## Flujo de ramas (ADR-0017)

`feature/*` (nace de `qa`) → PR → `qa` → despliegue automático a QA → validación. `qa` → `main`
solo al pasar a producción.

## Próxima tarea

El usuario se dedica al frontend (otro agente). En el backend no hay tarea autorizada:
1. **No iniciar otra fase sin aprobación explícita.** Candidata de backend: Fase 11B
   (suscripciones y pagos, aprobada en alcance el 2026-11-24, sin iniciar).
2. Atender lo que el frontend necesite del contrato de la API (fuente: `booking-platform-frontend/docs/BACKEND_CONTRACT_PROPOSALS.md`, solo lectura;
   seguimiento en `docs/plan/frontend-contract-proposals.md`).
3. Cuando Meta apruebe las plantillas: prueba real de mensajes y botones de WhatsApp; plantilla
   nueva con "especialista" (P42).
