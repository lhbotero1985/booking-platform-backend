# Prompt para el frontend: Booka Prospectos (fase PR, PR-FE)

Para pegar en la sesión del repositorio `booking-platform-frontend`. Cubre lo que el backend dejó
listo en PR-1 a PR-6 (ADR-0045), en el PR de `feature/prospecting` a `qa`. Es una sola pantalla del
`admin-web` (administrador de la plataforma); ninguna otra app cambia.

```text
Tarea: implementar "Prospectos" en admin-web: la lista de negocios de belleza de Cali encontrados en
Google Maps, ordenados por qué tan buenos clientes de Booka serían, con su teléfono para llamar o
escribir por WhatsApp y el seguimiento del administrador. Backend terminado (QA:
https://booking-platform-col.duckdns.org, cuando el PR de feature/prospecting esté desplegado).

Fuentes (léelas completas antes de empezar):
- ../booking-platform-backend/docs/plan/prospecting-plan.md (decisiones D1–D10, diseño) y
  ../booking-platform-backend/docs/adr/0045-prospecting.md.
- ../booking-platform-backend/api/openapi.yaml, tag Prospecting:
  GET /api/v1/admin/prospects, GET /api/v1/admin/prospects/summary,
  GET y POST /api/v1/admin/prospects/sweeps,
  GET y PATCH /api/v1/admin/prospects/{prospectId}, POST /api/v1/admin/prospects/{prospectId}/notes;
  esquemas Prospect, ProspectPage, ProspectCard, ProspectNote, ProspectSummary, ProspectSweep,
  ProspectSweepList, ProspectStatus, ProspectCategory, UpdateProspectRequest y ProspectNoteRequest.
- Genera los tipos desde el OpenAPI y pon el cliente de estos endpoints en el paquete compartido (packages/).

Reglas que la interfaz debe respetar:
- Solo el administrador de la plataforma (el mismo rol de las demás pantallas de admin-web). Para los
  demás el backend responde 403: la opción del menú no se muestra.
- No hay mensajes automáticos: el administrador llama o escribe desde su propio teléfono con los enlaces
  que da el backend (telUrl = "tel:+57…", whatsappUrl = "https://wa.me/57…"). Si vienen null (sin
  teléfono, o un fijo para WhatsApp) el botón no aparece. Nunca construyas los enlaces en el cliente.
- Atribución obligatoria de Google: el texto "Datos de Google Maps" visible en la lista y en la ficha,
  y el enlace "Ver en Google Maps" (mapsUrl) en la ficha. No mezcles estos datos con otros mapas.
- Los datos son internos: sin exportar, copiar en lote ni compartir la lista.
- Estado "No contactar" (DO_NOT_CONTACT): muéstralo destacado y oculta o desactiva los botones de llamar y
  WhatsApp en ese prospecto (Ley 2300 de 2023, "dejen de fregar").
- Diálogos propios (no window.confirm ni alertas nativas) y textos en español de Colombia.

A. Resumen (arriba de la pantalla) · GET /api/v1/admin/prospects/summary
 1. Si configured = false: aviso "Prospección sin configurar: falta la llave de Google Places en el
    servidor" y nada más (los demás endpoints responden 409 PROSPECTING_NOT_CONFIGURED en el barrido).
 2. Tarjetas: total, sin web (noWebsite), con teléfono (withPhone), puntaje ≥ 80 (scoreAtLeast80),
    pendientes de detalle (pending), ya en Booka (inBooka), cerrados (closed); conteos por estado,
    tipo y ciudad (byStatus, byCategory, byCity).
 3. Gasto del mes: monthDetailCalls de 1.000 gratis y monthCostMicros / 1e6 en USD contra el tope
    budgetMicros / 1e6 (barra de progreso). Cuando el tope se agota, los pendientes esperan al mes
    siguiente: dilo así.
 4. Último barrido (lastSweep, puede ser null): estado, fecha, encontrados, nuevos, detallados y
    pendientes; error si FAILED. DONE con error QUOTA no es un fallo: "Google limita las consultas
    diarias; los pendientes siguen mañana".
 5. Las opciones de los filtros de ciudad y tipo salen de cities y categories ({key, name}); no las
    escribas a mano. Por ahora solo Cali.

B. Barridos
 1. Botón "Buscar ahora" → POST /api/v1/admin/prospects/sweeps (202 con el barrido RUNNING). Mientras
    haya uno RUNNING, el botón queda desactivado con "Buscando…" y la pantalla consulta
    GET /api/v1/admin/prospects/sweeps cada 10 s hasta DONE o FAILED; luego recarga resumen y lista.
 2. 409 SWEEP_RUNNING: "Ya hay una búsqueda en curso". 409 PROSPECTING_NOT_CONFIGURED: el aviso de A.1.
 3. Historial (pestaña o panel): GET /sweeps, los últimos con disparo (SCHEDULED = automático
    del lunes, MANUAL = "Buscar ahora", DETAILS = corrida diaria que solo completa datos de los
    pendientes, sin buscar), duración, conteos y costo estimado. Los conteos se guardan al terminar:
    mientras está RUNNING muestra "En curso" en vez de ceros.

C. Lista · GET /api/v1/admin/prospects
 1. Filtros (query): city, category, status, noWebsite=true, withPhone=true, minRating (0–5),
    minReviews, minScore (0–100), q (busca en el nombre, máx. 100 caracteres), sort
    (score por defecto, reviews, rating, recent), limit (1–100, 50 por defecto) y offset. Paginado con
    total. Guarda los filtros en la URL.
 2. Filas: nombre, tipo (categoryName), dirección corta, puntaje (insignia de color), razones
    (scoreReasons, ver E), web (websiteKind, ver E), calificación y número de reseñas, estado y marca de
    IA, y los botones Llamar (telUrl) y WhatsApp (whatsappUrl) a la vista, sin abrir la ficha.
 3. 400 con errors[] (INVALID_CITY, INVALID_CATEGORY, INVALID_STATUS, INVALID_SORT, INVALID_NUMBER
    —también fuera de rango—, TOO_LONG): marca el filtro.

D. Ficha · GET /api/v1/admin/prospects/{prospectId}
 1. Abrirla refresca el teléfono y los datos si tienen más de un día (refreshed = true: "Datos
    actualizados de Google"); cuesta una consulta, así que no la abras en segundo plano ni la
    precargues.
 2. Muestra todos los campos de Prospect: teléfono, web (enlace externo con rel="noopener noreferrer"),
    horario publicado (hasHours), estado en Google (OPERATIONAL, CLOSED_TEMPORARILY), "Ver en Google
    Maps", primera vez visto, y el puntaje con sus razones.
 3. Estado (NEW Nuevo, INTERESTING Interesante, CONTACTED Contactado, CUSTOMER Cliente, DISCARDED
    Descartado, DO_NOT_CONTACT No contactar) y marca "¿Usa IA para responder?" (UNKNOWN Sin verificar,
    YES Sí, NO No) → PATCH con {status} y/o {aiUse}; responde el prospecto actualizado; 400
    INVALID_STATUS / INVALID_AI_USE.
 4. Notas: lista con fecha (notes, más recientes primero) y un campo para agregar (1–2.000 caracteres)
    → POST …/notes (201). 400 REQUIRED / TOO_LONG en body.
 5. 404: "Este prospecto ya no existe".

E. Textos de los códigos
 - websiteKind: NONE "Sin web", SOCIAL "Solo redes sociales", WHATSAPP "Solo WhatsApp", OWN "Web
   propia", COMPETITOR "Usa otro sistema de reservas", BOOKA "Ya usa Booka", UNKNOWN "Sin datos".
 - scoreReasons: NO_WEBSITE "Sin página web", SOCIAL_WEBSITE "Su web es una red social",
   WHATSAPP_WEBSITE "Su web es un enlace de WhatsApp", OWN_WEBSITE "Tiene web propia", USES_COMPETITOR
   "Usa otro sistema de reservas", MANY_REVIEWS "Muchas reseñas", GOOD_RATING "Buena calificación",
   PUBLISHED_HOURS "Horario publicado", NO_PHONE "Sin teléfono", CLOSED_TEMPORARILY "Cerrado
   temporalmente". Muestra un código desconocido tal cual (el backend puede añadir más).

Pruebas: unitarias de los textos de códigos y de los filtros en la URL; de componente para lista,
ficha (sin teléfono → sin botones; No contactar → sin botones) y barrido en curso; e2e contra QA con el
administrador sintético cuando exista la llave en QA. Ejecuta lint, typecheck y pruebas antes de cerrar.
```
