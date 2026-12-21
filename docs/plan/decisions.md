# Decisiones

Decisiones relevantes no arquitectónicas (las arquitectónicas tienen ADR en `docs/adr/`).

| Fecha | Decisión | Motivo | Estado |
|---|---|---|---|
| 2026-12-19 | Fidelización (FID): tarjeta de sellos «cada N servicios, 1 gratis» en todos los planes; el sello nace solo de la cita completada por el profesional; sellos y premios no vencen; si el cliente no asiste a la cita gratis el premio se devuelve; aviso de premio por correo y WhatsApp; aviso diario al profesional con sus citas sin cerrar | Decisiones del usuario (D1–D6) | ADR-0043 (propuesto), `loyalty-plan.md`; sin implementar |
| 2026-12-17 | Asistente de WhatsApp (BOT0): número de WhatsApp por negocio; incluido en los planes con topes; modelo de IA elegido en el piloto; ciclo del agente en el worker Go (API de Mensajes); conversaciones 90 días y audio sin guardar; cualquier miembro del equipo atiende; transcripción con API externa; audios hasta 2 min; solo texto; recordatorios desde el número de Booka; sin WhatsApp vinculado no hay asistente | Decisiones del usuario | ADR-0039 y ADR-0040 (aceptados 2026-12-17) |
| 2026-12-17 | Asistente (revisión de BOT0): reserva por WhatsApp sin iniciar sesión; reconoce al cliente existente (nombre e historial); con profesional pedido busca con él, sin preferencia sugiere la cita más cercana que cumpla lo pedido; cita sin confirmar (P64); topes provisionales (P65); demo incluida (P66); transcripción con OpenAI `gpt-4o-mini-transcribe`, elegido por Claude a pedido del usuario | Decisiones del usuario | ADR-0039, `assistant-plan.md` |
| 2026-12-17 | En la red compartida de PROD (`booking-prod_default`) la API de Booka se nombra **solo** `booka-api` (Caddy, Evolution, webs; la CI lo verifica); la API clínica se llama `clinical-api`; los dos `deploy.sh` hacen rollback si un alias apunta a dos contenedores (salvo `web`); `prod-uptime` comprueba cada 15 min que un negocio real de la API tenga su página y esté en el sitemap y que la landing muestre los planes | Incidente del 2026-12-17: `api` resolvía a las dos APIs y las páginas públicas respondieron 404 con `/healthz` en verde. Decisión del usuario: las cuatro medidas | Runbook PROD; backend clínico `feature/prod-service-clinical-api` |
| 2026-12-15 | Los botones de WhatsApp (Meta y Evolution) siguen la regla de los enlaces del correo: **confirmar gasta solo su botón**, cancelar gasta todos y pasado el límite de cancelación no se gasta nada. Cambia la regla de T7.5 ("se gastan los dos códigos"). | Decisión del usuario tras la prueba de W2 en QA: después de confirmar, "Cambiar hora" del mismo mensaje respondía "ya no es válido" | En `feature/whatsapp-confirm-keeps-buttons` |
| 2026-12-15 | W2, botones de respuesta con Evolution (ADR-0038):<br>• Evolution **2.4.0-rc2** (versión preliminar) en QA y PROD, con su licencia gratuita activada por el usuario (cuenta de Evolution Foundation) y la telemetría de licencia que no se puede apagar.<br>• **3 botones de respuesta**: Confirmar, Cambiar hora, Cancelar (`EVOLUTION_BUTTONS`). El máximo de la 2.4 es 2 botones con enlace o 3 de respuesta, sin mezclarlos.<br>• Decisiones técnicas: el id del botón es el código de un solo uso de los enlaces; las respuestas llegan a un webhook interno de la API (`/webhooks/evolution`, secreto en cabecera, bloqueado en Caddy) y siguen la lógica de los botones de Meta (Confirmar/Cancelar gastan todos los botones); Cambiar hora responde con el enlace de reagendar y no gasta nada; si Evolution rechaza los botones, el aviso sale con enlaces. | Decisión del usuario tras la prueba en QA (la 2.3.8 descartaba los botones; con la 2.4 llegaron y la respuesta volvió) | En `feature/whatsapp-evolution-buttons` |
| 2026-12-04 | CL5: roles `RECEPTION` y `ASSISTANT`, sin perfil de profesional ni cupo del plan. Los dos gestionan la agenda de todo el negocio (agendar, mover, cancelar, **reasignar** y citas por reasignar) y no configuran nada; el Asistente igual que Recepción (CQ41). La profesión y el documento del profesional se editan en el backend clínico, no en Booka | Decisiones del usuario | ADR-0035, migración 00054 |
| 2026-12-04 | CL3 / CQ42: Booka Clinical va **incluido en la demo y en los planes pagados** (reemplaza "se cobra aparte" del 2026-11-28); sin derecho (vencida o pendiente de pago) queda en solo lectura; la fila de `clinical_products` (que obliga a conservar el negocio) se crea en el primer uso real, no al crear el negocio | Decisiones del usuario; no conservar para siempre las demos que nunca usaron Clinical | ADR-0035, migración 00053 |
| 2026-12-04 | Fase CL (repositorio clínico): Booka Clinical deja de tener portal propio y vive en la web y la app de Booka; un tipo de negocio de salud o estética lo activa al crear el negocio (incluido en la demo; el cobro después, CQ42 del clínico); roles nuevos Recepción y Asistente, sin servicios ni cupo del plan; profesión en la ficha del profesional; de la cita al paciente sin redigitar | Decisiones del usuario: Booka Clinical ligero | ADR-0035 (propuesto) |
| 2026-12-04 | Tipos de negocio de salud: consultorio médico, medicina estética (salud, distinta de «Estética facial y corporal»), odontología, fisioterapia, psicología y nutrición, por migración (no a mano en el portal) | Decisión del usuario; base de la activación automática de Booka Clinical por tipo. La migración deja la lista igual en QA y PROD | Rama `feature/health-business-types` |
| 2026-12-03 | Se levanta "nada clínico va a QA": las ramas clínicas de Booka (C1.1, C1.5, C3.0, C3B.2, C3B.5, C6.1) van a `qa` en un PR, y `booking-qa` recibe las variables `CLINICAL_*` para Booka Clínica QA (servidor `medical-qa`, antes `delivery-qa`) | Decisión del usuario (C6.5 del repositorio clínico: despliegue de Booka Clínica a QA por CI) | Rama `feature/c6.5-clinical-qa` |
| 2026-12-02 | C3.0 (Booka Clínica): Booka es testigo del registro de accesos clínico (anclas firmadas con Ed25519, solo inserción) | CQ7 del repositorio clínico; decisión del usuario con la fase C3 | En `feature/c3.0-access-anchors`, sin PR (nada clínico va a QA) |
| 2026-12-02 | C1.5, producto Booka Clínica (ADR-0034, enmienda): tabla `clinical_products`; activación manual de `PLATFORM_ADMIN` hasta una fecha (sin cobro hasta P55); `ACTIVE` → `READ_ONLY` al vencer; token solo con producto y claim `cst` | Decisión del usuario (activación manual) | En `feature/c1.5-clinical-product`, sin PR (nada clínico va a QA) |
| 2026-12-02 | C1.5: un negocio que alguna vez tuvo Booka Clínica no se borra (ni por la retención ni por la eliminación de la cuenta del dueño); la fila del producto nunca se borra y bloquea el borrado del negocio | Decisión del usuario (P54 opción a); conservación de 15 años | Enmienda ADR-0025 y ADR-0029 |
| 2026-12-02 | C1.5: al traer `origin/qa`, el ADR clínico pasó de 0029 a **0034** y las preguntas clínicas de P52–P56 a **P54–P58** (qa ya usaba esos números) | Evitar choques de numeración | — |
| 2026-12-02 | G-17, versión mínima de las apps (ADR-0033):<br>• Cada versión publicada en la tienda obliga a actualizar (`required` vale `true` por defecto).<br>• Módulo nuevo `appversions` (aprobado).<br>• El administrador registra las versiones por endpoint, auditado.<br>• Decisiones técnicas: caché de 30 s; sin cabeceras no se bloquea; si la base falla, se usan las últimas políticas leídas o se deja pasar; el login no queda exento (cambio respecto al plan: una app vieja no gana nada iniciando sesión). | Decisiones del usuario (plan, módulo y endpoint del administrador) | En `qa` (PR #121) |
| 2026-12-02 | Lote 4 de las propuestas del frontend, P-18 y P-23 (plan aprobado):<br>• P-18: el centro se guarda en dos columnas nulas (`center_latitude`, `center_longitude`, ambas o ninguna) y no como PostGIS, porque nadie lo consulta por distancia. La migración 00048 lo carga para las 4 ciudades sembradas. El administrador lo fija o lo quita (`null`) en `POST`/`PATCH /admin/cities`.<br>• P-23: se corrigieron los cortes tempranos en promociones (la validación del dominio corre siempre; el periodo no se juzga si una fecha no se pudo leer), direcciones (un `kind` inválido o un campo obligatorio faltante ya no ocultan los demás) y registro (el nombre inválido sale con los demás campos). Servicios ya reunía todos los errores. Un campo no se repite. | Aprobación del usuario | En `qa` (PR #119) |
| 2026-12-01 | Lote 3 de las propuestas del frontend, P-2 y P-16 (plan aprobado; P-5 espera A1):<br>• P-2 sin el filtro opcional `?active`: las listas son pequeñas y el frontend filtra.<br>• P-16: `hiddenAt` y `hiddenBy` solo en las rutas del administrador (la lista nueva y las respuestas de ocultar y mostrar); el negocio sigue viendo la marca y el motivo, no quién la ocultó. La lista acepta negocios suspendidos; un negocio inexistente da 404. La lista opcional de reseñas reportadas queda fuera. | Aprobación del usuario | En `qa` (PR #117) |
| 2026-12-01 | Lote 2 de las propuestas del frontend (plan aprobado):<br>• P-3 sin `locale`: la base guarda `es`, `MeResponse` no lo expone y un enum de un valor no tendría efecto; se suma con i18n.<br>• Decisión técnica P-1: `identity` define el puerto `MembershipBusinesses` y el composition root lo implementa con `BusinessSummaries` y `EntitledAmong` (como las métricas de suscripciones); `BusinessSummary` gana `Status`; una membresía de un negocio que ya no existe no se lista.<br>• Decisión técnica P-4: esquema nuevo `StaffAppointment` (el de la agenda más versión y cancelación) en lugar de reutilizar `Appointment`, que no trae el cliente ni el profesional. | Aprobación del usuario | En `qa` (PR #115) |
| 2026-11-30 | Plan de las propuestas pendientes del frontend, en 5 lotes (ver `roadmap.md`).<br>• P-7: 30 min de inactividad y 12 h en total solo para cuentas con membresía activa en algún negocio, en la web; clientes web 12 h / 7 días; móvil sin cambio.<br>• P-3: solo el nombre; la ficha del cliente en cada negocio no cambia.<br>• P-5 después del MFA del administrador (A1).<br>• P-13 (proxy de QA) viaja con el lote 1.<br>• Decisión técnica: la membresía se evalúa al iniciar sesión y al deslizar la inactividad; una sesión abierta bajo una política más larga termina cuando la más estricta lo dice (también para una cuenta que pasa a ser administradora). | Decisiones del usuario | Lote 1 en `qa` (PR #113) |
| 2026-11-30 | Descuentos (ADR-0032):<br>• Solo porcentaje.<br>• Días de la semana opcionales, sin franjas horarias.<br>• Cuenta la fecha de la cita.<br>• Sin cupones.<br>• «Con descuento» en la tarjeta (`hasDiscount`).<br>• No se acumulan.<br>• Decisiones técnicas: viven en `catalog`; una promoción por servicio y fecha aunque sean días de la semana distintos (`EXCLUDE`); el precio se redondea al peso hacia abajo y queda fijo al reservar. | Decisiones del usuario | ADR-0032; migración 00046; en `feature/service-discounts` |
| 2026-11-30 | Favoritos del cliente (ADR-0031):<br>• Solo negocios.<br>• Hasta 100 por cuenta.<br>• Un negocio que no se puede reservar sigue en la lista como «no disponible».<br>• El dueño ve cuántos lo tienen en favoritos, nunca quiénes.<br>• Sin auditoría.<br>• Decisión técnica: vive en el módulo `businesses`; `PUT`/`DELETE /me/favorites/{businessId}` idempotentes. | Decisiones del usuario | ADR-0031; migración 00045; en `feature/business-favorites` |
| 2026-11-30 | El handler HTTP de suscripciones evalúa `entitled` con el reloj del servicio, no con `time.Now` | La prueba de contrato (reloj fijo) empezó a fallar el 2026-11-30 a las 12:00 UTC, al vencer su demo de 7 días con la hora real | En `qa` (PR #109, `d5783bd`) |
| 2026-11-29 | Plan de las bajas aprobado (T1 negocio inactivo, T2 desactivar la cuenta, T3 eliminarla, T4 cuentas desactivadas por 24 meses).<br>• Decisión técnica: una cuenta desactivada o en eliminación recibe 403 `ACCOUNT_DEACTIVATED` al iniciar sesión, sin sesión; `POST /auth/reactivate` con correo y contraseña la reactiva y abre la sesión. | Aprobación del usuario | T1–T4 en `feature/business-inactivation`; **un solo PR para T1–T4** (decisión del usuario, 2026-11-29) |
| 2026-11-29 | Direcciones del cliente (ADR-0030):<br>• Sirven para buscar negocios cerca; el domicilio sería una fase aparte.<br>• La búsqueda cercana entra en la tarea.<br>• Hasta 10 por cuenta.<br>• Se guardan las coordenadas del pin que confirma el cliente y el `placeId`; revisar los términos de Google Maps antes de PROD (P53).<br>• Decisión técnica: una `HOME` y una `WORK` por cuenta, varias `OTHER`. | Decisiones del usuario | ADR-0030; migración 00040; en `qa` (PR #104) |
| 2026-11-29 | ADR-0029 revisado, P52 resuelta:<br>• Sin reembolso al inactivar un negocio; el periodo sigue corriendo.<br>• El negocio inactivo se congela mientras tenga periodo pagado o demo vigente; **el pago manda**: vencido y sin pago se borra a los 30 días con aviso (también la demo).<br>• Registro mínimo de pagos: fecha, valor, moneda, plan y negocio. | Decisiones del usuario («quien no paga pierde sus datos a los 30 días») | ADR-0029 (decisión D corregida) |
| 2026-11-29 | Bajas (ADR-0029):<br>• Dos opciones para el cliente, el profesional y el dueño: desactivar (reversible sin límite) y eliminar (30 días para reactivar, luego anonimizar).<br>• Se descartó un «Eliminar» que solo inactiva: no cumple con Apple, Google ni la Ley 1581.<br>• El dueño puede inactivar su negocio.<br>• Decisiones A–F: reseñas anónimas; negocio borrado si el dueño eliminado no vuelve; ficha del cliente anonimizada en todos los negocios; negocio inactivo congelado sin borrar; profesional reactivado vuelve inactivo; aviso y eliminación tras 24 meses desactivada. | Decisiones del usuario (recomendaciones aceptadas) | ADR-0029; sin código, plan de tareas por presentar |
| 2026-11-29 | **Nada de Booka Clínica va a QA por ahora**: esta rama (`feature/c1.1-clinical-token`) no se propone a `qa` hasta nuevo aviso | Decisión del usuario | Vigente |
| 2026-11-29 | Token de Booka Clínica (C1.1): JWT EdDSA de 5 min por negocio, solo para miembros reales (sin rol implícito de `PLATFORM_ADMIN`), JWKS público; sin llave queda apagado en QA/PROD | Plan de C1 aprobado por el usuario; el administrador no lee historias clínicas | ADR-0034, `security.md` §1.x |
| 2026-11-29 | Booka Clínica en un **backend aparte** (`clinical-platform-backend`, repositorio privado) y no como módulo de este backend; la información fluye de Booka hacia lo clínico; se creó el esqueleto técnico (C1.0) antes de la fase C0 | Decisión del usuario; exigencias clínicas propias (datos de salud, conservación de 15 años, permisos, alojamiento, IHCE) | ADR-0034 |
| 2026-11-28 | **Booka Clínica**: la historia clínica (y la ficha estética) será un módulo aparte (`clinical`) y un producto que se cobra totalmente por aparte de los planes Solo/Pro/Premium; plan por fases C0–C8 como propuesta | Decisión del usuario; un médico independiente no debe pagar Premium y los costos clínicos son por profesional | Propuesta (`clinical-records-plan.md`); ejecución sin aprobar |
| 2026-11-29 | P-17 (foto del profesional en las citas):<br>• Se hace antes de la fase 12.<br>• `null` si el profesional ya no es reservable (inactivo o ya no es miembro activo), como el catálogo.<br>• Se actualiza el estado de la P-17 en el documento del frontend. | Decisiones del usuario | En `qa` (PR #100) |
| 2026-11-29 | Plan de la fase 12 (seguridad, endurecimiento, pruebas, operación y piloto) registrado en el roadmap; se ejecuta **antes de salir a productivo**, sin iniciar hasta aprobación | Decisión del usuario | Opciones pendientes: P50 (piloto) y P51 (bloque B) |
| 2026-11-29 | Tarea M3:<br>• Configuración completa = coordenadas + un servicio ACTIVE con un profesional reservable con horario.<br>• Primera reserva real = la primera cita no cancelada, la cree el cliente o el negocio.<br>• CAC por canal: canal opcional al crear el negocio y gasto mensual por canal y moneda que lleva el administrador.<br>• MRR histórico.<br>• Agrupación por semana. | Decisiones del usuario | ADR-0028; migración 00039; en `qa` (PR #96) |
| 2026-11-28 | Foto de perfil del profesional (tarea M2): la sube el propio profesional o el dueño; se ve en el catálogo público y en la lista del negocio; va en la misma rama que las métricas | Usuario | Migración 00038; `PUT`/`DELETE …/professionals/{id}/photo` |
| 2026-11-28 | Métricas del administrador (tarea M1): las sugeridas A1–A10, B1–B9 y C1–C6; «negocios al día» = con el pago al día; ingresos por día, mes o año seleccionable; registro de pagos y de cambios de estado que no se borra con la purga | Usuario (aprobó la lista y el registro); diseño de Claude: cada módulo mide lo suyo, zona por defecto `America/Bogota` | ADR-0027; migración 00037 |
| 2026-11-28 | **Fase 11B cerrada.** Al cancelar la renovación no hay reembolso: el dueño usa el producto hasta la fecha límite de pago (P49) | Usuario | ADR-0026; roadmap |
| 2026-11-28 | Cancelar la renovación (P-15): el plan sigue hasta el fin del período y luego `EXPIRED` con la retención de 30 días; en `PAST_DUE` vence ya; quitar la tarjeta cancela; reanudar solo durante el período y con tarjeta; un pago con tarjeta reanuda; correo de confirmación; sin reembolso del tiempo no usado | Pedido del usuario (propuesta P-15); detalles de Claude | ADR-0026; migración 00036; en `qa` (PR #92) |
| 2026-11-28 | Negocios pagados sin límite ("si paga puede tener los negocios que quiera"): se elimina `OWNED_BUSINESS_LIMIT`; una demo por cuenta y no se crea otro negocio mientras uno esté `PENDING_PAYMENT` (409 `UNPAID_BUSINESS_PENDING`, solo autoservicio); precios anuales exactos | Usuario (el bloqueo del pendiente, propuesta de Claude para no acumular negocios sin pagar) | ADR-0023 (actualización); migración 00035; en `qa` (PR #92) |
| 2026-11-28 | Demo: un solo negocio por cuenta y 5 especialistas (P46); la pasarela real y la facturación DIAN se definen al pasar a productivo (P47); se borran los negocios pendientes de pago nunca pagados (P48) | Decisiones del usuario | ADR-0023, ADR-0024, ADR-0025 |
| 2026-11-28 | Renovación (11B.3): cobro automático al vencer el período; si falla, `PAST_DUE` (visible) con 3 reintentos en 3 días y luego `EXPIRED`; borrado definitivo a los 30 días de vencida con aviso 7 días antes (también negocios pendientes de pago nunca pagados, desde su creación) | Decisiones del usuario (los negocios nunca pagados confirmados el 2026-11-28, P48) | ADR-0025; en `qa` (PR #91) |
| 2026-11-28 | Pagos (11B.2): pagar durante la demo empieza el período al vencer la demo; cambiar de plan o período con un período pagado se aplica de inmediato con prorrateo (lo no usado queda como saldo a favor); pasarela simulada solo en DEV y QA | Decisiones del usuario | ADR-0024; en `feature/payments-simulated` |
| 2026-11-28 | Planes (fase 11B): se cobra **por negocio**; Booka Solo 1 profesional activo (29.900 COP/mes), Booka Pro 5 (59.900), Booka Premium ilimitados (89.900); anual con 20 % de descuento; **una demo por cuenta** (el segundo negocio se paga desde el inicio); bajar de plan se bloquea si sobran profesionales activos; renovación con cobro automático; pasarela (Wompi o Mercado Pago) simulada mientras se negocia | Decisiones del usuario | ADR-0023; 11B.1 en `feature/subscription-plans` |
| 2026-11-28 | Texto del correo de invitación a calificar aprobado tal como está | Decisión del usuario | P45 resuelta |
| 2026-11-28 | Tipos de negocio: lista administrable por la plataforma (10 iniciales); de 1 a 3 por negocio, el principal primero; obligatorios al crear (los negocios existentes quedan sin tipo hasta que el dueño los elija); filtro `type` en la búsqueda | Decisiones del usuario | ADR-0022; aplicado en `feature/business-types` |
| 2026-11-28 | Reseñas: solo el cliente de una cita COMPLETED, una por cita, hasta 30 días después; estrellas para el negocio y para el profesional aparte y comentario opcional; el dueño responde en público y no oculta; solo el administrador oculta; correo de invitación al completar la cita | Decisiones del usuario | ADR-0021; aplicado en `feature/reviews` |
| 2026-11-27 | Imágenes: logo y portada del negocio (OWNER) y portafolio de hasta 10 imágenes por profesional (el profesional el suyo, el OWNER cualquiera); almacén en el disco del servidor detrás de `media.Store`, listo para Spaces | Decisiones del usuario | ADR-0020; aplicado en `feature/business-images` (sin PR, por pedido del usuario) |
| 2026-11-27 | P-11: hasta `OWNED_BUSINESS_LIMIT` negocios propios por cuenta (2 durante la demo), cada uno con su demo; 409 `OWNED_BUSINESS_LIMIT`; `Idempotency-Key` opcional en el alta. P-12: ocupación con el horario actual (aproximada si cambió), ausencias fuera de los minutos ocupados, profesionales inactivos con su horario, ingresos con el precio al agendar, `/me/stats` en cero sin negocios propios, sin acceso del admin | Decisiones del usuario | Aplicado en `feature/p11-multiple-businesses` (enmienda ADR-0018 para P-11) |
| 2026-11-26 | Horas libres del personal (P-9): mismas reglas que la reserva manual y el movimiento del personal (sin anticipación mínima ni requisito de publicación) **respetando el horizonte** de días; historial de un cliente (P-10) con `scope=upcoming\|past` como `/me/appointments`; un PROFESSIONAL solo ve su agenda | Decisión del usuario; una hora listada siempre se puede agendar | Aplicado (`feature/p9-p10-staff-availability-history`) |
| 2026-11-26 | Las propuestas de contrato del frontend se leen directamente de su repositorio (`docs/BACKEND_CONTRACT_PROPOSALS.md`); el backend deja de mantener una copia y solo registra el estado de cada una en `docs/plan/frontend-contract-proposals.md` | Decisión del usuario; la copia se desfasaba y exigía PR de sincronización | Aplicado |
| 2026-11-26 | Correos de cuenta (P-6) con un diseño base compartido en `internal/platform/mail/brand` (opción A); los correos de citas conservan su plantilla y podrán migrar a esa base más adelante; las horas de los avisos de cuenta en `America/Bogota` | Aprobado por el usuario; identity no puede importar notificaciones (fronteras de módulos) y no se arriesga lo ya validado de la Fase 7 | Aplicado (`feature/p6-identity-emails`) |
| 2026-11-25 | Portales web del frontend en el Droplet QA (2 GB): Caddy sirve `booka-app-qa` y `booka-admin-qa` con `/api/*` del mismo origen hacia la API; cada portal en su proyecto Compose (`qa/web`) sobre la red del backend; despliegue con script y llave de CI propios (`booka-web-deploy`), rollback por portal | Autorización del usuario (D-20 del frontend); separación de despliegues backend/frontend y mínimo privilegio | Rama `feature/qa-web-portals`; pasos de operador en `qa-deployment.md` §3B |
| 2026-11-25 | Página pública de cada negocio en la raíz del sitio (`booka.com/{slug}`, ADR-F006 del frontend): se reservan como slugs las rutas de primer nivel del portal web (`verify-email`, `reset-password`, `contacto`, `planes`, `privacidad`, `panel`…), sincronizadas con `PLATFORM_ROUTE_SEGMENTS` del frontend | Decisión del usuario; un negocio no puede tomar una URL de la plataforma | Aplicado (rama `feature/frontend-route-slugs`); solo afecta altas nuevas (`SlugFromName` antepone `negocio-`); revisar en QA que ningún slug existente use esas palabras |
| 2026-11-18 | Código e identificadores en inglés; documentación en español | Convención del ecosistema Go; documentación para el equipo | Propuesto |
| 2026-11-18 | Git en `booking-platform-backend/` → movido a la raíz (monorepo) → **devuelto al backend** | Aclaración del usuario: dos repos en GitHub (backend y frontend). ADR-0016 reemplaza a ADR-0014 | Aplicado |
| 2026-11-18 | Repositorios GitHub **privados** | Decisión del usuario (P2) | Aceptado |
| 2026-11-18 | Instalar Go y herramientas en la máquina local | Autorización del usuario (P3) | Aplicado |
| 2026-11-18 | `booking-platform.code-workspace` y `README.md` en la raíz del workspace, sin versionar | No pertenecen a ningún repo (ADR-0016) | Aplicado |
| 2026-11-18 | Fase 0 aprobada; ADR 0001–0015 aceptados (0014 luego reemplazado) | Aprobación del usuario | Aceptado |
| 2026-11-18 | Ruta del módulo Go `github.com/lhbotero1985/booking-platform-backend` | Usuario de GitHub confirmado | Aplicado |
| 2026-11-18 | Conventional Commits + trunk-based + squash merge | Historial legible, compatible con releases automáticos | Propuesto |
| 2026-11-18 | Migraciones en `db/migrations/` en lugar de `migrations/` | Agrupar con `db/queries/` de SQLC | Propuesto |
| 2026-11-18 | `Taskfile.yml` (go-task) en lugar de Makefile | Multiplataforma (desarrollo en Windows, CI en Linux) | Propuesto |
| 2026-11-18 | Integración con `testcontainers-go` (imagen postgis) | PG real y aislado por suite, igual local y CI | Propuesto |
| 2026-11-19 | Puerto DEV de PostgreSQL 55432 | PostgreSQL nativo ocupa 5432 en la máquina de desarrollo | Aplicado |
| 2026-11-19 | Trivy fijado a 0.58.1 con DB desde GHCR | mirror.gcr.io inalcanzable por IPv6 en la red local | Aplicado |
| 2026-11-19 | La API arranca sin BD; `/readyz` (BD + migraciones) decide si recibe tráfico | Resiliencia ante arranques desordenados | Aplicado |
| 2026-11-19 | `migrate down` prohibido en QA/PROD | Forward-only; revertir = restaurar backup | Aplicado |
| 2026-11-19 | El Down de 00001 no elimina postgis | Imagen/proveedor la preinstalan con extensiones dependientes | Aplicado |
| 2026-11-19 | Roles `app_migrator`/`app_runtime` diferidos a Fase 3 | Se crean con la infraestructura QA; DEV usa un solo rol | Pendiente |
| 2026-11-19 | ~~Una rama `feat/…` por tarea + PR a `main`; sin rama `qa`~~ | Reemplazado por ADR-0017 (ramas main/qa/feature/hotfix) | Reemplazado |
| 2026-11-19 | Estrategia de ramas main / qa / feature/* / hotfix/* | Decisión del usuario; ADR-0017 | Aceptado |
| 2026-11-19 | Nombres de rama `feature/…` (no `feat/…`) | ADR-0017; la rama remota `feat/t1.4-database` se renombra solo con autorización | Aceptado |
| 2026-11-19 | Dependabot: PRs contra `qa`; sin actualizaciones mayores automáticas de PostGIS/PostgreSQL | ADR-0017; un salto mayor de PG requiere migración de datos planificada | Aplicado (efectivo al llegar a `main`) |
| 2026-11-19 | Sin protección de ramas por ahora | Decisión del usuario (P23); se aplica por disciplina + CI | Aceptado |
| 2026-11-19 | Esquema de River como migración Goose `00002_river.sql` (River CLI v0.51.2, sin versión 1) | Un solo sistema de migraciones; al actualizar River se genera una migración nueva con las versiones nuevas | Aplicado |
| 2026-11-19 | El worker no arranca con migraciones pendientes | Evita errores en tablas inexistentes; el orquestador lo reinicia | Aplicado |
| 2026-11-19 | `omit_unused_structs` en sqlc | El esquema compartido no debe generar modelos ajenos en cada paquete | Aplicado |
| 2026-11-19 | Reintentos al arrancar contenedores de prueba | testcontainers en Windows falla intermitentemente al crear el provider | Aplicado |
| 2026-11-19 | Validación OpenAPI (spec + contrato) con pb33f/libopenapi en pruebas Go | Soporta 3.1; sin dependencia de imágenes externas | Aplicado |
| 2026-11-19 | 404/405 documentados como respuestas genéricas (no por operación) | Un 405 ocurre precisamente en métodos no definidos | Aplicado |
| 2026-11-19 | `task test:integration` fija `DOCKER_HOST` al endpoint del contexto Docker activo | Evita la detección intermitente de testcontainers en Windows | Aplicado |
| 2026-11-19 | Escáneres (gitleaks, Trivy) como imágenes Docker fijadas por digest en CI, no como acciones | Menor superficie de cadena de suministro | Aplicado |
| 2026-11-19 | Acciones de GitHub fijadas por SHA, versiones con ≥ 2 semanas de publicadas | Cadena de suministro | Aplicado |
| 2026-11-19 | Expiración de sesiones evaluada con el `now` de la aplicación en las consultas | Reloj inyectable y pruebas deterministas (ADR-0005) | Aplicado |
| 2026-11-19 | FK `business_id` de memberships/audit_log diferida a la Fase 4 | La tabla businesses aún no existe | Pendiente (Fase 4) |
| 2026-11-19 | Reglas depguard por módulo (frontera y dirección de dependencias) | Clean Architecture verificable en CI (ADR-0002) | Aplicado |
| 2026-11-19 | Argon2id 64 MiB / t=3 / p=2 por defecto; calibrar `ARGON2_ITERATIONS` en el Droplet QA | 71 ms en el equipo de desarrollo; el servidor será más lento; `needsRehash` permite subirlo sin migración | Aplicado (calibración pendiente Fase 3) |
| 2026-11-19 | Límites de costo al decodificar hashes y semáforo de concurrencia en Argon2 | Evitar DoS por hashes manipulados o logins masivos (64 MiB por hash) | Aplicado |
| 2026-11-19 | Verificación de email obligatoria antes del primer login | Decisión del usuario | Aplicado (T2.3) |
| 2026-11-19 | Registro y reenvío responden siempre igual (202) | Anti-enumeración de cuentas | Aplicado |
| 2026-11-19 | El token de verificación lo genera el worker al enviar; la cola solo lleva el user_id | Ningún token en claro en reposo (ni en river_job) | Aplicado |
| 2026-11-19 | Email vía SMTP genérico (stdlib); **Mailpit en DEV y QA** (ningún correo real sale de QA); TLS obligatorio solo en PROD | Decisión del usuario; independiente del proveedor (P13 abierto solo para PROD) | Aplicado |
| 2026-11-19 | La UI de Mailpit en QA no se expone públicamente (solo túnel SSH) | Muestra todos los correos, incluidos tokens de verificación | Pendiente (Fase 3) |
| 2026-11-19 | Endpoints JSON exigen `Content-Type: application/json` (415) | Bloquea POST de formularios entre sitios | Aplicado |
| 2026-11-19 | Dimensionar memoria ≥ ARGON2_MAX_CONCURRENT × ARGON2_MEMORY_KIB + margen | Evitar OOM por hashing concurrente | Aplicado |
| 2026-11-19 | Web: token solo en cookie `__Host-session` (HttpOnly, Secure, SameSite=Lax); móvil: Bearer en body | Token inaccesible a JS en web; apps nativas sin cookies | Aplicado |
| 2026-11-19 | CSRF: peticiones con cookie que cambian estado exigen `Origin` en la lista blanca | Defensa en profundidad sobre SameSite=Lax | Aplicado |
| 2026-11-19 | `EMAIL_NOT_VERIFIED` solo tras contraseña correcta; resto de fallos de login idénticos | No revelar cuentas ni su estado | Aplicado |
| 2026-11-19 | IP del cliente = par TCP; X-Forwarded-For se confiará solo desde Caddy (Fase 3) | Evitar suplantación de IP | Pendiente (Fase 3) |
| 2026-11-19 | Reset de contraseña: token `bp_pr_` 30 min, un solo uso; política validada antes de consumir el token; revoca todas las sesiones; aviso por email | security.md §1 | Aplicado |
| 2026-11-19 | Cambio autenticado de contraseña conserva la sesión actual y revoca las demás | Usabilidad sin perder seguridad | Aplicado |
| 2026-11-19 | Autorización dentro del caso de uso (`contract.Authorizer`), no como middleware de ruta | ADR-0007: políticas explícitas en la capa de aplicación; el caso de uso conoce el recurso | Aplicado (T2.6) |
| 2026-11-19 | `PLATFORM_ADMIN` sin rol implícito en negocios | Mínimo privilegio; las acciones de soporte serán casos de uso de administración auditados | ⚠️ Reemplazada 2026-11-24 (ADR-0018) |
| 2026-11-19 | Sentinelas `authz.ErrForbidden`/`ErrNotFound` en `internal/platform/authz` y mapeo único `httpx.WriteAuthzProblem` | Todos los módulos responden 403/404 igual sin importarse entre sí | Aplicado (T2.6) |
| 2026-11-19 | Rol desconocido leído de la BD → error (falla cerrado), no se ignora | Defensa ante deriva entre esquema y código | Aplicado (T2.6) |
| 2026-11-19 | Rate limiting propio en memoria (token bucket + backoff), sin dependencias nuevas | Una instancia en el MVP; código pequeño y probado con reloj inyectado | Aplicado (T2.7) |
| 2026-11-19 | Clave de cliente: IPv4 completa o prefijo IPv6 /64 | Un usuario controla un /64 completo; por dirección sería trivial rotar | Aplicado (T2.7) |
| 2026-11-19 | Tablas acotadas: al llenarse se limpian inactivas y se expulsa una entrada aleatoria | Evitar DoS de memoria sin bloquear a usuarios nuevos | Aplicado (T2.7) |
| 2026-11-19 | Backoff de login por hash(email)+IP, aplicado exista o no la cuenta, antes de Argon2 | Anti-enumeración y sin costo de CPU para el atacante bloqueado; sin bloqueo de cuenta (evita DoS a la víctima) | Aplicado (T2.7) |
| 2026-11-19 | Límite estricto compartido entre todos los endpoints de credenciales y email | Un único presupuesto por cliente impide repartir el abuso entre rutas | Aplicado (T2.7) |
| 2026-11-19 | Auditoría transaccional para eventos con cambio de datos; *best-effort* en transacción propia para fallos y denegaciones | Ningún cambio sin rastro, sin convertir la tabla de auditoría en dependencia de disponibilidad del login | Aplicado (T2.8) |
| 2026-11-19 | `platform/reqctx` transporta request ID e IP del cliente hasta la capa de aplicación | Auditar sin acoplar los casos de uso a HTTP ni cambiar todas las firmas | Aplicado (T2.8) |
| 2026-11-19 | Accesos permitidos no se auditan; solo denegaciones (`authz.denied`) | Volumen: cada petición autorizada generaría una fila | Aplicado (T2.8) |
| 2026-11-19 | `contract.Authorizer.RequirePlatformAdmin` recibe `ctx` | Necesario para auditar la denegación; sin consumidores aún | Aplicado (T2.8) |
| 2026-11-19 | `NewService` usa reloj del sistema y logger descartado si no se inyectan | Evitar pánicos en wiring parcial (pruebas, herramientas) | Aplicado (T2.8) |
| 2026-11-19 | Contraseña mínima de 8 caracteres y lista pequeña de comunes (antes 10) | Decisión del usuario (P31): mínimo NIST; excepción frente a ASVS L2 documentada; se propuso 7 y se acordó 8 tras advertir que 7 queda bajo NIST | Aplicado (T2.10) |
| 2026-11-19 | MFA para administradores y gestión de sesiones individuales en la Fase 12 | Decisión del usuario (P32, P33) | Pendiente (Fase 12) |
| 2026-11-19 | Cierre de la Fase 2 | Aprobado por el usuario | Aplicado |
| 2026-11-22 | Droplet QA creado por el usuario (`nyc3`, Ubuntu 24.04); renombrado a `booking-qa` | Autorización del usuario | Aplicado |
| 2026-11-22 | Bootstrap en dos pasos: preparar y verificar `deploy`, luego `--lock-root` | Nunca dejar al operador sin acceso | Aplicado (T3.1) |
| 2026-11-22 | Usuario único `deploy` (llave, sudo sin contraseña, grupo docker) | Simplicidad MVP; sin contraseñas que robar; llaves de CI se restringirán en T3.5 | Aplicado (T3.1) |
| 2026-11-22 | Reinicio automático por actualizaciones de seguridad a las 04:30 UTC en QA | Parches sin intervención; impacto aceptable en QA | Aplicado (T3.1) |
| 2026-11-22 | shellcheck en CI (imagen fijada por digest) y `task shellcheck` | Scripts de despliegue revisados como el código | Aplicado (T3.1) |
| 2026-11-22 | QA con 1 GB + swap; subir a 2 GB solo si las mediciones lo exigen | Decisión del usuario (P34) | Aplicado |
| 2026-11-22 | DNS de QA: DuckDNS `booking-platform-col.duckdns.org` | Decisión del usuario (P35); gratuito | Aplicado |
| 2026-11-22 | Sin Cloud Firewall de DO en QA: `ufw` + solo Caddy expuesto | Decisión del usuario (P36) | Aplicado |
| 2026-11-22 | Roles `app_migrator` (dueño, DDL) y `app_runtime` (DML vía privilegios por defecto) creados en el initdb | Mínimo privilegio; la API comprometida no puede alterar el esquema | Aplicado (T3.2) |
| 2026-11-22 | Migraciones en un servicio `migrate` aparte; api/worker nunca reciben la contraseña del migrador | Separación de credenciales | Aplicado (T3.2) |
| 2026-11-22 | `sslmode=disable` dentro de la red interna de Docker (mismo host) | Tráfico que no sale del host; TLS a la BD se reevalúa con BD gestionada (Fase 13) | Aplicado (T3.2) |
| 2026-11-23 | Fase 4: piloto Colombia; solo el administrador crea negocios; miembros por email (decisiones del usuario) | P5, P10 | Aplicado (desglose) |
| 2026-11-23 | `audit_log.business_id` sin FK a `businesses`; `memberships.business_id` con FK `RESTRICT` (T4.2) | Las denegaciones auditan IDs de negocios inexistentes (sondeos IDOR): una FK haría perder ese rastro | Aplicado (T4.2, migración 00006) |
| 2026-11-24 | Celular obligatorio **al crear la cuenta** (registro: email, contraseña, nombre y celular; email verificado antes de entrar). Aplica a toda cuenta (clientes, responsables, barberos). Las cuentas anteriores sin celular lo registran con `PUT /me/phone` antes de reservar (`PHONE_REQUIRED` sigue existiendo para ellas) | Decisión del usuario 2026-11-24 ("el cliente debe estar creado como cliente y después agendar; para crearse es obligatorio correo verificado y celular") | Aplicado (T6.4) |
| 2026-11-24 | Fase 6 aprobada por el usuario. P40: al agendar manualmente a un cliente, enviarle por WhatsApp el enlace para descargar la app (Fase 7) | Decisión del usuario 2026-11-24 | Aprobado |
| 2026-11-24 | Desglose de la Fase 7 (T7.1–T7.8) aprobado. Agendar una cita es la aceptación del cliente a recibir WhatsApp sobre ella (app y cita manual), sin casilla; el enlace de la app es configurable (aún no está en las tiendas); push se construye ahora y se valida con la app cuando exista | Decisiones del usuario 2026-11-24 | Aprobado |
| 2026-11-25 | Preferencias y costos (T7.9): preferencias del cliente **por cuenta** (todos los negocios; WhatsApp y/o correo, al menos uno; recordatorios sí/no); correos del especialista sí/no, los cambian **el especialista y el dueño**; tope mensual de WhatsApp por negocio que fija **el administrador de la plataforma**, **500 por defecto**, más tope diario global opcional; se aplican al enviar (también a recordatorios ya planificados) y el mensaje queda `SKIPPED` con su motivo; topes aproximados (sin bloqueo) | Decisión del usuario (2026-11-25); P16 | Aplicado (T7.9, migración 00026) |
| 2026-11-25 | Límite de reprogramaciones por cita (T7.8): `maxCustomerReschedules` por negocio, 0–10 (0 = sin límite), **por defecto 2** también para los negocios existentes; **solo cuentan los cambios del cliente** (app, API o enlace del correo), el negocio mueve sin límite; contador en la cita (`customer_reschedules`) bajo el bloqueo de la fila; 409 `RESCHEDULE_LIMIT_REACHED`; el límite de horas se informa primero; el correo omite "Reagendar" al llegar al límite | Decisión del usuario (2026-11-25: "2 veces", "solo los del cliente") | Aplicado (T7.8, migración 00025) |
| 2026-11-25 | Acciones desde el correo (T7.7): botones Confirmar (si está pendiente), Reagendar y Cancelar en los correos al cliente sobre citas activas; dos toques (GET muestra, POST aplica); confirmar gasta solo su enlace, cancelar o reagendar todos los del correo; los enlaces de un correo se bloquean juntos; páginas para personas siempre 200 (la regla de RFC 9457 aplica a la API); reagendar abre la página del frontend si `APPOINTMENT_RESCHEDULE_URL` existe y la API ofrece `lookup`/`apply`; `PUBLIC_API_URL` obligatorio con https fuera de DEV | Plan aprobado por el usuario (opción "dos toques") | Aplicado (T7.7) |
| 2026-11-25 | Término "especialista" en lugar de "barbero" en los textos para el cliente (Booka es multisector, P42) | Decisión del usuario | Aplicado en correos; plantilla de WhatsApp pendiente en Meta |
| 2026-11-25 | Correos de citas (T7.6): al cliente los mismos avisos que por WhatsApp más el comprobante de su propia cancelación (solo correo); al barbero solo lo que hizo el cliente (nueva, cancelada, reprogramada); dirección resuelta al enviar (ficha del negocio, si no la cuenta); diseño propio, el usuario lo aprueba en QA (encabezado morado, estado, datos, políticas, contacto, "Agendado con Booka"); remitente de QA `Booka QA` | Decisiones del usuario | Aplicado (T7.6) |
| 2026-11-25 | Replanificación de la Fase 7 (ADR-0019): push aplazada a la fase de las apps; correo con marca **Booka** al cliente (además de WhatsApp) y al barbero; acciones desde el correo en **dos toques** (también confirmar: un revisor de enlaces de Outlook o un antivirus no debe cambiar citas); canales configurables por el cliente (al menos uno obligatorio) y por el barbero; límite de reprogramaciones por negocio. Nuevas tareas T7.6–T7.10 | Decisión del usuario (ejemplo de correo de la competencia como referencia funcional, con identidad propia) | Aceptado |
| 2026-11-25 | Webhook de WhatsApp (T7.5): firma `X-Hub-Signature-256` con el App Secret; elementos únicos en `webhook_events`; estados solo hacia adelante; botones con códigos de un solo uso (solo SHA-256 guardado, número destino, vencen al inicio de la cita, los dos se gastan con la primera respuesta, bloqueo en orden fijo); la confirmación/cancelación se aplica como el cliente (con su límite) en la misma transacción que gasta el código; respuesta de sesión al cliente. El `hub.challenge` solo se devuelve si es un número. App Secret y token de verificación solo en la API | `notifications.md` §3 (diseño aprobado en la Fase 0); revisión de gosec | Aplicado (T7.5) |
| 2026-11-25 | Recordatorios (T7.4): plantilla `recordatorio_cita` con botones "Confirmar cita" / "Cancelar cita" (texto aprobado). Solo para citas pendientes de confirmar (las confirmadas, incluidas las manuales, no lo reciben); `inicio − horas del negocio`, o de inmediato si se agenda dentro de la ventana. Se planea en la transacción del cambio (job River programado) y se revalida al vencer. `BookingPolicy` expone `RemindersEnabled` y `ReminderHoursBefore`; notifications lee `businesses.contract` | Decisiones del usuario 2026-11-25 (1 sí, 2 no a confirmadas, 3 inmediato) | Aplicado (T7.4) |
| 2026-11-25 | Plantillas de la cita (T7.3): `cita_agendada`, `cita_agendada_negocio` (con botón "Descargar la app" → `/app`, P40), `cita_cancelada`, `cita_reprogramada`, `cita_cambio_barbero`; textos aprobados por el usuario y creados por él en Meta (Utilidad, `es`). Nuevo tipo `APPOINTMENT_CREATED_BY_BUSINESS` (migración 00020). `GET /app` redirige a `APP_DOWNLOAD_URL` o muestra "muy pronto". Los botones Confirmar / Cancelar van solo en el recordatorio (T7.4), no al agendar | Decisiones del usuario 2026-11-25 ("Los quiero así"; opción a) | Aplicado (T7.3) |
| 2026-11-25 | WhatsApp Cloud API (T7.2): credenciales de Meta en el `.env` del servidor de QA (no en GitHub Secrets: el token se usa en el servidor, no en CI; GitHub sería un segundo lugar y otra vía de robo sin protección de ramas, P37). Solo el worker las recibe. Fuera de producción, con token es obligatoria la lista blanca. Hasta T7.3 toda notificación usa la plantilla `hello_world`. Token rechazado se reintenta | Decisión del usuario (2026-11-25: dejar el token en el servidor) | Aplicado (T7.2) |
| 2026-11-25 | Las contraseñas de la base de QA que quedaron visibles en una captura del chat **no se rotan** | Decisión del usuario 2026-11-25. Riesgo bajo: la base no está expuesta a internet, solo se usa con acceso al servidor (llave SSH), datos sintéticos | Riesgo aceptado |
| 2026-11-25 | En QA se usa el celular del usuario como destinatario de prueba de Meta (lista blanca y E2E opcional `WHATSAPP_TEST_PHONE`) | Excepción a "sin datos reales fuera de PROD": es el número del propio desarrollador, registrado por él en Meta, para validar el envío real; nunca se imprime | Aceptado |
| 2026-11-24 | Notificaciones (T7.1): `scheduling` avisa cada cambio por el contrato `scheduling.EventListener` dentro de su transacción (sin conocer a `notifications`; enlazado con `LinkNotifications`); los mensajes y su job se graban ahí mismo. Al enviar se revalida la cita (`scheduling.Appointments.AppointmentState`). Se avisa también la reasignación de barbero (el cliente lo eligió); la cancelación del propio cliente no se avisa. Nueva ruta del personal para ver los mensajes de una cita | `notifications.md` §1 (una reserva nunca falla por una notificación; idempotencia) | Aplicado (T7.1) |
| 2026-11-24 | Coherencia de la agenda (T6.7, P11 y decisión del usuario): crear o editar una ausencia toma el bloqueo del profesional (igual que reservar) y se rechaza si su periodo se cruza con el servicio de citas activas; reemplazar el horario semanal se rechaza si deja citas activas no terminadas fuera de una franja de su día local o sobre un descanso. Ambos → 409 `AGENDA_CONFLICTS` con la lista en `conflicts` (extensión de RFC 9457). El módulo professionals consulta al de scheduling por el contrato `scheduling.AgendaGuard` dentro de su transacción (enlazado en el composition root, `LinkAgendaGuard`). Retirar o desactivar un barbero sigue permitido: sus citas activas quedan "por reasignar" (`needsReassignment` en la agenda y `GET /business/{id}/appointments/to-reassign`, solo OWNER) y el responsable las mueve con la reasignación de T6.6 | Desglose aprobado de la Fase 6 | Aplicado (T6.7) |
| 2026-11-24 | Cambios de la cita (T6.6, plan aprobado por el usuario): cliente confirma, cancela (motivo opcional) y reprograma sus citas, cancelar y reprogramar antes de los límites del negocio (`cancellationCutoffHours`, `rescheduleCutoffHours`; 409 `CUTOFF_PASSED`); el personal confirma, cancela (**motivo obligatorio**), reprograma, inicia (desde 15 min antes), completa y marca "no vino" (desde la hora de inicio), el barbero solo en su agenda; **solo el responsable pasa una cita a otro barbero**. Cancelar y reprogramar solo antes de la hora de inicio (después: completar o "no vino"). Reprogramación por el negocio: cliente con cuenta → `PENDING_CONFIRMATION`, sin cuenta → `CONFIRMED`; por el cliente: sin cambio de estado. "No vino" **libera el resto del horario al instante** (usuario). Confirmar y cancelar repetidos no cambian nada. Bloqueo de la fila de la cita + `version`; mover bloquea las agendas implicadas en **orden fijo** (sin él, deadlock demostrado por mutación). Historial completo en `appointment_events` (estado anterior, hora y barbero anteriores, motivo, cliente/negocio) | Plan de T6.6 aprobado por el usuario 2026-11-24 | Aplicado (T6.6, migración 00018) |
| 2026-11-24 | Agenda (T6.5, usuario): el barbero ve **su** agenda por día, semana (lunes a domingo), mes o año; el responsable ve la de todos los barberos o la de uno (la suya si también atiende); el cliente ve sus citas de **todos** los negocios (próximas y pasadas) y el detalle de cada una (otra → 404 idéntico a inexistente); nadie ve citas de otro negocio. Vistas en el calendario del negocio, todas las citas (cualquier estado), paginación por cursor `(inicio, id)` (100 por defecto, máx. 500). Contratos de lectura `professionals.Agenda.Roster` y `businesses.PublicBooking.BusinessSummaries` | Decisión del usuario 2026-11-24 | Aplicado (T6.5) |
| 2026-11-24 | Cita manual **rápida** (usuario: "debe ser muy fácil de agendar; nombre, celular, correo; puede o no estar registrado"): el barbero escribe el cliente en la misma cita (`customer`: nombre y celular obligatorios, correo opcional) sin crearlo antes; si ese celular ya es cliente del negocio (registrado o no) se reutiliza y se completa su correo si no tenía (nunca se sobrescribe); si no, se crea en la misma transacción (una cita fallida no deja cliente). `customerId` sigue disponible para un cliente ya elegido. Los clientes guardan correo opcional; quien reserva desde la app deja su correo verificado | Decisión del usuario 2026-11-24 | Aplicado (T6.4) |
| 2026-11-24 | Clientes del negocio y citas manuales (T6.4): tabla `customers` (módulo scheduling) con nombre y celular, **celular único por negocio** (identifica a la persona); la crean/editan OWNER y PROFESSIONAL; un cliente que reserva desde la app queda en la lista del negocio (se crea o se enlaza por celular; si ese celular ya es de otra cuenta, la cita queda sin registro de cliente). Cita manual `POST /business/{id}/appointments`: OWNER en cualquier agenda, PROFESSIONAL solo en la suya (403); nace `CONFIRMED` por defecto (`confirmed:false` → pendiente); sin antelación mínima (cliente presente) pero sí horario, descansos, ausencias, rejilla, horizonte y cero doble reserva; funciona aunque el negocio no esté visible al público. La autorización va antes de cualquier validación (otro negocio → 404 idéntico) | Desglose aprobado de T6.4 y decisión del usuario | Aplicado (T6.4, migración 00017) |
| 2026-11-24 | Reserva del cliente (T6.3): `POST /api/v1/appointments` con `Idempotency-Key` obligatoria (8–100 `[A-Za-z0-9_-]`). Una transacción: reclama la clave (`INSERT … ON CONFLICT DO NOTHING`, que espera a otra transacción con la misma clave y luego repite su resultado), toma el bloqueo de la fila del profesional mediante el contrato `professionals.Agenda.LockAgenda` en la misma transacción (`db.ContextWithTx`), revalida con el motor (citas activas incluidas) e inserta. `lock_timeout` 3 s / `statement_timeout` 5 s → 503 `AGENDA_BUSY` con `Retry-After`. Tabla `appointments` con `occupied_until` (= fin + preparación, guardado porque `timestamptz + interval` no es inmutable) y exclusion constraint en estados activos; `appointment_events` (CREATED) para la Fase 7; `idempotency_keys`. Snapshot del servicio (nombre, duración, precio, moneda) y del cliente (nombre, teléfono). Errores: 404 único, 400 `DATE_OUTSIDE_BOOKING_WINDOW`, 409 `SLOT_UNAVAILABLE`, 422 `PHONE_REQUIRED` / `IDEMPOTENCY_KEY_REUSED`. La misma clave con otro cuerpo → 422; un intento fallido no consume la clave | Desglose aprobado y ADR-0004 | Aplicado (T6.3, migración 00016) |
| 2026-11-24 | Teléfono del cliente: `PUT /api/v1/me/phone` (identity), normalizado a E.164; un móvil colombiano de 10 dígitos (3XX…) recibe +57, cualquier otro debe venir en E.164; auditado sin el número; `/me` devuelve `phone`. Contrato `identity.Customers` (`ErrPhoneRequired`) | Decisión del usuario: email verificado y teléfono obligatorio para reservar | Aplicado (T6.3) |
| 2026-11-24 | La matriz de credenciales inválidas de seguridad se arma desde OpenAPI (toda operación con `security`): la lista manual no tenía las rutas de la Fase 5 (estaban protegidas, pero fuera de esa prueba) | Revisión de T6.3 | Aplicado (T6.3) |
| 2026-11-24 | Disponibilidad pública: `GET /api/v1/businesses/{slug}/availability?serviceId=&professionalId=&date=` (módulo scheduling, sin login). Negocio no público, servicio inactivo o que el barbero no presta, y barbero no reservable o inexistente → **el mismo 404** (no revela qué falta). Fecha antes de hoy o más allá del horizonte (calendario del negocio) → 400 `DATE_OUTSIDE_BOOKING_WINDOW`. Ausencias leídas para el día local completo (medianoche a medianoche, también en días de 23/25 h). Contratos nuevos de solo lectura: `businesses.PublicBooking`, `catalog.Booking`, `professionals.Agenda` | Desglose aprobado de T6.2 | Aplicado (T6.2) |
| 2026-11-24 | Motor de disponibilidad: hora local inexistente (salto de DST) → **el instante del salto** (02:30 → 03:00), no "+1 h" como decía el diseño: así una franja que empieza en el hueco conserva solo su parte existente y la conversión nunca retrocede (Santiago lo demostró: 00:30 → 01:30 quedaba después de 01:00). Hora ambigua → primera ocurrencia. Conversión propia (`ResolveLocal`) porque `time.Date` no especifica esos casos | Pruebas de T6.1 | Aplicado (T6.1) |
| 2026-11-24 | Fase 6 (usuario): desglose aprobado; ausencia o cambio de horario sobre citas activas → rechazo con lista de conflictos (P11); sin entidad de bloqueos (una ausencia lo es); cliente reprograma → sigue `CONFIRMED`, negocio reprograma → `PENDING_CONFIRMATION` (P7); sin auto-cancelación (P8); el cliente elige barbero, obligatorio (P9); reservar exige email verificado y teléfono (P12); retirar o desactivar un barbero con citas futuras está permitido: quedan por reasignar y el responsable las reasigna a otro barbero | Decisiones del usuario 2026-11-24 | Aprobado |
| 2026-11-24 | La suite de aislamiento cubre también el IDOR dentro del propio negocio: toda operación del contrato con ids de hijos (`{professionalId}`, `{absenceId}`, `{categoryId}`, `{serviceId}`, `{userId}`) se prueba con el `businessId` propio y los ids de otro negocio (404 idéntico a inexistente), además de referencias ajenas en el cuerpo | Cierre de la Fase 5 (T5.8) | Aplicado (T5.8) |
| 2026-11-24 | Vista pública: `GET /api/v1/businesses/{slug}/catalog` (módulo catalog, sin login) con servicios ACTIVOS que presta al menos un profesional reservable, esos profesionales y las categorías activas en uso; la búsqueda pública exige además (junto a ACTIVE y demo/pago vigente) al menos un servicio activo prestado por un profesional reservable. Un negocio nuevo no aparece en la búsqueda hasta tener oferta; la ficha por slug sigue accesible. Contratos nuevos: `businesses.PublicDirectory`, `professionals.Bookable`, `catalog.Offerings`; el ciclo de construcción businesses ↔ catalog se resuelve en el composition root con `LinkPublicCatalog` (setters, antes de servir) | Desglose aprobado de T5.7 y confirmación del usuario | Aplicado (T5.7) |
| 2026-11-24 | Servicios por profesional: tabla `service_professionals` del módulo catalog con FK compuestas a `services` y `professionals` del mismo negocio; API desde el barbero (`GET/PUT …/professionals/{id}/services`, reemplazo de la lista completa; OWNER asigna, el equipo consulta); reemplazos concurrentes serializados con `pg_advisory_xact_lock` por profesional; nuevo `professionals/contract.Directory` para que catalog valide el profesional sin leer sus tablas | "El responsable indica qué servicios presta cada barbero" | Aplicado (T5.6, migración 00015) |
| 2026-11-24 | Catálogo (confirmado por el usuario): categorías opcionales; servicio con nombre único por negocio (sin distinguir mayúsculas), descripción, duración 5–480 min en múltiplos de 5 (igual para todos los barberos), precio en pesos enteros sin centavos (`priceMinor` múltiplo de 100, máx. 10.000.000) en la moneda del negocio, estado y orden. "Corte + barba" es un servicio normal: se omiten `kind`/`service_components` del diseño original. Solo OWNER gestiona; el equipo consulta. Los servicios no se borran (se desactivan); borrar una categoría deja sus servicios sin categoría (`ON DELETE SET NULL (category_id)`) | Decisiones del usuario 2026-11-24 | Aplicado (T5.5, migración 00014) |
| 2026-11-24 | Nuevo paquete `businesses/contract` con `Currencies.CurrencyOf`: catalog obtiene la moneda del negocio por contrato en lugar de leer la tabla `businesses` | Fronteras de módulo (depguard) | Aplicado (T5.5) |
| 2026-11-24 | Ausencias con fecha y hora de inicio y fin y motivo opcional (confirmado por el usuario); columnas `starts_at`/`ends_at` (UTC, `[inicio, fin)`) y exclusión `EXCLUDE USING gist (professional_id WITH =, tstzrange(starts_at, ends_at, '[)') WITH &&)` en lugar de una columna `tstzrange` (más simple con sqlc, misma garantía); máx. 366 días por ausencia; se permiten ausencias pasadas (incapacidad registrada después) | Cero solapes incluso con inserciones concurrentes (verificado con prueba de concurrencia y de mutación) | Aplicado (T5.4, migración 00013) |
| 2026-11-24 | Permisos de agenda: el OWNER define franjas y descansos de cada barbero; el barbero puede modificar sus propias franjas, descansos e incapacidades/ausencias y agendar citas manualmente (Fase 6). Ve los horarios de sus compañeros pero no los edita (403) | Decisión del usuario: "el barbero puede modificar sus franjas de trabajo, descansos, incapacidades, agregar citas manualmente" | Aplicado a horarios (T5.3); ausencias en T5.4; citas en Fase 6 |
| 2026-11-24 | Horario semanal como un solo recurso (`PUT …/schedule`) que reemplaza la semana completa en una transacción con la fila del profesional bloqueada (`FOR UPDATE`); solapes y "descanso dentro de una franja" los valida el dominio; la BD garantiza FK compuesta, día 0–6 y `start < end`. Días `MONDAY…SUNDAY` en la API, `smallint` 0 = domingo en BD; horas `HH:MM` locales sin cruzar medianoche; máx. 6 franjas y 6 descansos por día | Validación atómica de la semana; una prueba de mutación confirmó que sin el bloqueo dos reemplazos simultáneos mezclan filas | Aplicado (T5.3, migración 00012) |
| 2026-11-24 | Alta de profesional por email en una sola operación: si la cuenta no es miembro se agrega como PROFESSIONAL en la misma transacción; un miembro existente (p. ej. el OWNER que atiende) conserva su rol; un perfil por cuenta y negocio | "El responsable agrega al barbero por email"; el responsable también puede ser barbero | Aplicado (T5.2) |
| 2026-11-24 | El estado reservable del profesional se deriva: perfil `ACTIVE` y cuenta todavía miembro (`identity.ActiveMembersAmong`, una consulta) | Retirar al barbero del negocio lo deja no reservable sin que identity toque tablas de professionals | Aplicado (T5.2) |
| 2026-11-24 | Módulo `professionals` (bounded context de `overview.md`) con tabla `professionals` (FK a `businesses` y `users`, `UNIQUE (business_id, id)` para las FK compuestas de horarios y servicios) | Diseño de `database.md` | Aplicado (T5.2, migración 00011) |
| 2026-11-24 | Fase 4 aprobada por el usuario | `phase-4-closure.md` | Aplicado |
| 2026-11-24 | Actores: administrador de la plataforma, responsable (OWNER), barbero/estilista (PROFESSIONAL), cliente. **Se elimina el rol MANAGER** (decisión del usuario) | No existe la figura de gerente en el modelo del usuario | Aplicado (T5.1, migración 00010: MANAGER → PROFESSIONAL) |
| 2026-11-24 | Todo barbero tiene cuenta propia; el responsable puede ser también barbero | Decisión del usuario | Aplicado en T5.2 |
| 2026-11-24 | El responsable gestiona todo; el barbero agenda citas a clientes (Fase 6), ajusta sus descansos y registra sus ausencias | Decisión del usuario | Aplicado en T5.3/T5.4 y Fase 6 |
| 2026-11-24 | Un servicio tiene una sola duración y un solo precio para todos los barberos; los combos son servicios normales | Decisión del usuario | Aplicado en T5.5 |
| 2026-11-24 | **Todo negocio nace `ACTIVE` con demo de 7 días**, lo cree el dueño (flujo normal) o el administrador (opción de soporte); el administrador no activa nada, solo modera (suspender/reactivar) (decisión del usuario al revisar el cierre de la Fase 4) | El dueño crea su barbería y empieza la demo sin intervención | Aplicado (T4.7) |
| 2026-11-24 | Pruebas guiadas por el contrato: (a) rutas registradas = operaciones de OpenAPI en ambas direcciones; (b) aislamiento entre negocios sobre todas las operaciones `{businessId}` leídas del contrato | Un endpoint nuevo queda cubierto sin escribir otra prueba | Aplicado (T4.7) |
| 2026-11-24 | Búsqueda pública: solo `ACTIVE` + suscripción habilitada; el filtro de suscripción se pide en lote al contract de subscriptions (`EntitledAmong`), sin consultar tablas de otro módulo; hasta 5 lotes por página (una página puede traer menos que `limit` y seguir con `nextCursor`) | Respeta las fronteras de módulos sin N+1 | Aplicado (T4.6) |
| 2026-11-24 | Orden por `lower(name)` con la intercalación de la base (ñ junto a n) y cursor opaco con la clave que calcula PostgreSQL; texto con comodines `%`/`_` escapados (búsqueda literal), 2–60 caracteres; `cityId` obligatorio | Paginación estable y sin inyección de patrones | Aplicado (T4.6, migración 00009 con índice parcial) |
| 2026-11-24 | Vista pública sin datos internos: sin estado, recordatorios, intervalos ni fechas; con las reglas que el cliente necesita (antelación, horizonte, límites de cancelación y reprogramación) | Mínima exposición | Aplicado (T4.6) |
| 2026-11-24 | El responsable del negocio es el rol OWNER y **puede haber varios**; siempre al menos uno; el responsable agrega responsables, gerentes y barberos; cambio de dueño = asignar nuevo responsable (decisión del usuario) | Modelo de operación del usuario | Aplicado (T4.5, migración 00008 elimina el índice de OWNER único) |
| 2026-11-24 | "Al menos un OWNER" se garantiza bloqueando las filas OWNER del negocio (`SELECT … FOR UPDATE`) antes de quitar o degradar | Dos dueños que se retiran mutuamente a la vez no dejan el negocio sin responsable (verificado con concurrencia real) | Aplicado (T4.5) |
| 2026-11-24 | Re-agregar a un miembro retirado reactiva su fila (upsert) con el nuevo rol | La unicidad usuario-negocio se mantiene y el historial queda en `audit_log` | Aplicado (T4.5) |
| 2026-11-24 | Endpoints de miembros en el módulo identity (`/business/{id}/members`), que es dueño de las membresías | Sin que otro módulo toque la tabla | Aplicado (T4.5) |
| 2026-11-24 | Edición del negocio: cambio de ciudad solo dentro del mismo país (la moneda es del país, `CITY_OTHER_COUNTRY`) y la zona horaria sigue a la ciudad; slug, estado y moneda no editables por el dueño | Coherencia de precios y horarios; el slug es una URL pública estable | Aplicado (T4.4) |
| 2026-11-24 | PATCH con semántica "solo lo presente": `coordinates: null` elimina; políticas y recordatorios parciales; sin cambios = no-op sin auditoría | Clientes simples, auditoría con los campos realmente cambiados | Aplicado (T4.4) |
| 2026-11-24 | Una demo por cuenta: `identity.ClaimOwnership` bloquea la fila del usuario (`SELECT … FOR UPDATE`) y rechaza si ya es OWNER de un negocio activo | Dos solicitudes simultáneas no pueden crear dos demos (verificado con concurrencia real) | Aplicado (T4.3b) |
| 2026-11-24 | Todo negocio (autoservicio o creado por el admin) nace con suscripción `TRIALING` de 7 días; los negocios previos de QA reciben una demo nueva en la migración 00007 | Un único modelo; nada queda sin suscripción | Aplicado (T4.3b) |
| 2026-11-24 | `Entitled` es falso si la demo ya terminó aunque el job aún no la marque `EXPIRED`; job horario único por hora con `FOR UPDATE SKIP LOCKED` en lotes de 500 | Corte exacto sin depender de la hora del job; varios workers no se pisan | Aplicado (T4.3b) |
| 2026-11-24 | ADR-0018: alta autoservicio con demo de 7 días (con reservas reales), módulo `subscriptions` separado de la moderación, retención 30 días tras vencer, pagos en la Fase 11B (decisiones del usuario) | Modelo de negocio SaaS del usuario | Aceptado |
| 2026-11-24 | `PLATFORM_ADMIN` puede ejecutar cualquier caso de uso de cualquier negocio, auditado (decisión del usuario) | Soporte y operación de la plataforma | Aplicado (T4.4: `RequireBusinessRole` lo deja pasar con poderes de OWNER; cada caso de uso audita con el administrador como actor) |
| 2026-11-24 | MANAGER: ve la configuración del negocio pero no la edita (configuración = OWNER, security.md) | Propuesta sin objeción del usuario | Aplicado (T4.4) |
| 2026-11-24 | Un negocio nuevo nace `PENDING_REVIEW` (invisible) hasta que el administrador lo activa (decisión del usuario) | Se configura (profesionales, servicios en la Fase 5) antes de mostrarse a clientes | ⚠️ Reemplazada el mismo día: todo negocio nace `ACTIVE` con demo |
| 2026-11-24 | Transacción compartida entre módulos por `context` (`db.ContextWithTx`; `db.WithTx` se une a la transacción del contexto) | Negocio + membresía OWNER (identity) + auditoría se confirman o revierten juntos sin que un módulo toque tablas de otro | Aplicado (T4.3) |
| 2026-11-24 | `identity/contract.MemberAdder.AddMember`: autoriza PLATFORM_ADMIN u OWNER del negocio, audita `membership.granted`; email malformado = cuenta no elegible | Única puerta para crear membresías (T4.3 y T4.5) | Aplicado (T4.3) |
| 2026-11-24 | Activar exige ciudad, división y país activos (409 `LOCATION_INACTIVE`); activar/suspender son idempotentes y solo se auditan si cambian | Un negocio activo debe ser alcanzable | Aplicado (T4.3) |
| 2026-11-24 | Listado admin con paginación por clave (`cursor` = último ID, UUIDv7) y filtros `status`/`cityId`, máx. 100 | Estable bajo inserciones, sin `OFFSET` | Aplicado (T4.3) |
| 2026-11-24 | Ubicación coherente por esquema: FK compuestas `(city_id, division_id)` → cities y `(division_id, country_code)` → divisions | La ciudad pertenece a la división y la división al país aunque falle la aplicación | Aplicado (T4.2) |
| 2026-11-24 | Coordenadas como `latitude`/`longitude` y `location geography(Point)` **generada** (GIST) | Las consultas SQLC no construyen valores PostGIS; búsqueda por cercanía lista para el futuro | Aplicado (T4.2) |
| 2026-11-24 | Slug: derivado del nombre sin tildes, 3–60 `[a-z0-9-]`, sin `--`, palabras reservadas (admin, api, login, soporte…), colisión → `-2`, `-3`…; `citext` único | URLs públicas estables y sin suplantar páginas de la plataforma | Aplicado (T4.2) |
| 2026-11-24 | Teléfono con `nyaruka/phonenumbers` (v1.8.1), guardado en E.164 con región por defecto del país | Validación real de números (móvil y fijo); la imagen crece ~8 MB por los metadatos | Aplicado (T4.2) |
| 2026-11-24 | No se puede desactivar país, división ni ciudad con negocios ACTIVE (409 `IN_USE`) | Extiende el invariante de ciudades a sus padres: ocultar un área no debe dejar negocios activos inalcanzables | Aplicado (T4.2) |
| 2026-11-24 | `geography/contract.Places.PlaceOfCity`: negocios recibe solo `cityId` y obtiene división, país, zona horaria y moneda | Una sola fuente de verdad para la ubicación; el cliente no puede enviar combinaciones incoherentes | Aplicado (T4.2) |
| 2026-11-23 | Paquete `internal/platform/audit` (constructor + escritura vía `platformq`) para los módulos nuevos; identity conserva el suyo | Auditoría en la misma transacción sin depender de identity; migrar identity después es opcional | Aplicado (T4.1) |
| 2026-11-23 | `PLATFORM_ADMIN` solo con el comando de operador `api admin grant-platform-admin EMAIL` (auditado, `source=cli`), nunca por HTTP | No existía forma de crear administradores sin SQL; el acceso al servidor es la barrera | Aplicado (T4.1) |
| 2026-11-23 | Geografía: nombres únicos sin distinguir mayúsculas por padre, código ISO 3166-2 opcional y del mismo país, tipos DEPARTMENT/STATE/PROVINCE/REGION/DISTRICT, monedas permitidas COP y USD | Evitar duplicados; agregar moneda es un cambio deliberado de código | Aplicado (T4.1) |
| 2026-11-23 | Lecturas públicas de geografía: solo registros activos; país o división inactivos ocultan lo que cuelga de ellos (404) | Desactivar es la forma de retirar datos sin borrarlos | Aplicado (T4.1) |
| 2026-11-23 | `release-tag.yml`: el tag `vX.Y.Z` re-etiqueta la imagen `qa-<sha>` validada (2.º padre del merge commit) sin reconstruir y verifica el digest | ADR-0017 (mismo artefacto en PROD); la retención de GHCR conserva las versiones con tag de release | Aplicado (T3.8); se usará en la Fase 13 |
| 2026-11-23 | `qa` → `main` solo al pasar a producción (decisión del usuario); no se crea `v0.3.0` | `main` = producción; no hay PROD hasta la Fase 13 | Aplicado (T3.8) |
| 2026-11-23 | Fase 3 aprobada por el usuario | `phase-3-closure.md` | Aplicado |
| 2026-11-23 | Argon2id QA: 64 MiB, t=2, p=2 (P27) | Medido en el Droplet: 222–262 ms (objetivo 100–250 ms); t=3 = 340 ms. Supera los mínimos de OWASP (19 MiB t=2) | Aplicado (T3.7) |
| 2026-11-23 | E2E de QA como script versionado (`scripts/e2e-qa.sh`) que respeta `Retry-After` | Repetible tras cada despliegue; el límite de 10/min en autenticación es intencional | Aplicado (T3.7) |
| 2026-11-23 | Backups QA con systemd timer + `pg_dump -Fc` en el mismo Droplet (7 diarios, 4 semanales), sin cifrado local | Sin costo (decisión del usuario); en el mismo disco el cifrado no añade protección; la copia externa queda como riesgo aceptado (P38) | Aplicado (T3.6) |
| 2026-11-23 | Prueba de restauración automática semanal en base temporal (`booking-backup verify`) | Un backup no probado no es un backup; detecta archivos truncados y cambios de esquema | Aplicado (T3.6) |
| 2026-11-23 | Restauración en sitio con `pg_restore --clean --create` y dump de seguridad previo | Conserva dueño, permisos y ACL de la base (roles de mínimo privilegio) | Aplicado (T3.6) |
| 2026-11-23 | Despliegue automático a QA en cada push a `qa` (decisión del usuario) | Ciclo corto; QA solo tiene datos sintéticos; rollback automático | Aplicado (T3.5) |
| 2026-11-23 | El stack de Compose viaja dentro de la imagen; el servidor solo acepta `deploy <imagen GHCR@digest>` | La llave de CI no puede enviar archivos ni comandos: aunque se filtre, solo despliega imágenes publicadas por este repositorio | Aplicado (T3.5) |
| 2026-11-23 | Llave SSH de CI con `restrict,command=` y host key fijada en secreto; token de GHCR = `GITHUB_TOKEN` efímero por stdin | Mínimo privilegio; sin credenciales de registro persistentes en el servidor | Aplicado (T3.5) |
| 2026-11-23 | Se publica la imagen escaneada (sin reconstruir); SBOM CycloneDX con Trivy como artefacto, sin atestaciones buildx | Imagen de un solo manifiesto: la retención en GHCR borra versiones completas; las atestaciones de GitHub no están disponibles en repos privados del plan Free | Aplicado (T3.4) |
| 2026-11-23 | GHCR privado, conservar las 10 últimas `qa-*` (decisión del usuario) | Plan Free: 500 MB | Aplicado (T3.4) |
| 2026-11-23 | Versión de la imagen = commit corto; tag `qa-<sha>` | El smoke test compara `/healthz` con el commit; PROD promoverá el mismo digest | Aplicado (T3.4) |
| 2026-11-23 | Backup `pg_dump` antes de cada despliegue, 5 en el servidor | Restaurar si una migración daña datos; backups diarios en T3.6 | Aplicado (T3.5) |
| 2026-11-22 | Caddy 2.11.9 como único punto de entrada; IP fija en la red interna y `TRUSTED_PROXIES` con solo esa IP | La API no puede ser engañada por `X-Forwarded-For` de clientes ni de otros contenedores | Aplicado (T3.3) |
| 2026-11-22 | HSTS 1 año sin `includeSubDomains`/`preload` | Dominio en zona DNS compartida gratuita (DuckDNS) | Aplicado (T3.3) |
| 2026-11-22 | Sin access log en Caddy | La API ya registra cada petición con redacción; evitar duplicar datos personales | Aplicado (T3.3) |
| 2026-11-22 | Reintentos (`lb_try_duration 10s`) en lugar de health check activo | Con un único upstream, el health check activo devolvía 503 durante el arranque; los reintentos cubren reinicios en despliegues | Aplicado (T3.3) |
| 2026-11-22 | Hasta T3.4 la imagen se transfiere por SSH (`docker save \| docker load`) | Sin credenciales de registro en el servidor todavía | Temporal (T3.4) |
| 2026-11-18 | Imágenes en GHCR | Gratuito con GitHub, integrado con Actions | Propuesto |
| 2026-11-18 | Búsqueda de negocios por ciudad en MVP (PostGIS listo para cercanía futura) | Simplicidad | Propuesto |
| 2026-11-18 | Sin auto-cancelación de citas pendientes en MVP | Regla del prompt; requiere política aprobada | Propuesto |
| 2026-11-18 | Recurso de otro negocio → 404 | Evita enumeración (IDOR) | Aplicado (T2.6) |

## 2026-12-05 — Terminar una demo desde el administrador (PC-C16)

- **Decisión:** `end-trial` solo termina una demo en curso, moviendo su fin a "ahora". No vence
  suscripciones pagadas ni pendientes de pago.
- **Por qué:** es reversible (`extend-trial`), reutiliza el vencimiento que ya existe (trabajo
  horario, aviso y retención) y basta para probar en QA el solo lectura de Booka Clinical. Vencer
  un plan pagado tiene efectos de cobro y conservación que no se necesitan para esto.

## 2026-12-05 — PC-C15 y PC-C7 (decisiones del usuario)

- **PC-C15 (datos clínicos de un profesional que aún no ha entrado): opción B, se deja como
  está.** El miembro clínico nace en la primera entrada; la dueña o el profesional completan la
  profesión y el documento después. El frontend explica "disponible cuando el profesional entre
  por primera vez". Sin cambios en el backend.
- **PC-C7 (miembros de Booka para quien no es dueño): cerrada como obsoleta.** Con la fase CL el
  equipo clínico sale solo de Booka en la primera entrada de cada persona.

## 2026-12-05 — Listar membresías no cuenta como primer uso de Booka Clinical (PC-C3)

- **Decisión:** el estado de Booka Clinical en `/me/memberships` se lee con `PeekClinicalStatus`,
  que no crea la fila de `clinical_products`. Solo el primer token clínico ACTIVO cuenta como uso.
- **Por qué:** la fila conserva el negocio 15 años; abrir el selector no debe hacerlo.

## 2026-12-07 — Lote C: PC-C2, C6, C10 y C17 (decisiones del usuario)

- **PC-C2 aprobada.** Se implementó como una lista global `ProblemCode` en el contrato (88
  códigos), con `Problem.code` apuntando a ella y una prueba que exige que cada código emitido esté
  declarado y viceversa. No se listaron por operación: la descripción de cada operación ya los
  nombra, y la validación del contrato en las pruebas de integración rechaza cualquier código no
  declarado. Los códigos de campo quedan descritos, no enumerados (vienen también de las plantillas).
- **PC-C6 cerrada:** la sede es el mismo negocio; no se editan sedes.
- **PC-C10 aprobada.**
- **PC-C17:** el paciente ve sus atenciones firmadas, fórmulas, órdenes, remisiones e
  incapacidades, consentimientos, fotos y "quién vio mi historia". **No** los adjuntos (se quitó su
  descarga del portal del paciente). Entra **con su cuenta de Booka, sin código**, cuando el negocio
  lo registró como cliente con el **correo verificado** de la cuenta (elegido sobre verificar el
  celular por WhatsApp). Mismas reglas que con código: mayor de edad con fecha de nacimiento, no del
  personal, un enlace por paciente y por cuenta; un enlace terminado no se vuelve a crear. El código
  en persona sigue funcionando.
- **Riesgo aceptado:** si el negocio registra mal el correo del cliente, el dueño de ese correo vería
  la historia. **Pendiente legal (C0):** la descarga completa (ZIP) del paciente sigue en el backend
  pero la app no la muestra; el paciente tiene derecho a una copia (Ley 1581, Res. 1995), así que
  conviene confirmarlo con el asesor.

## 2026-12-12 — Fase 12 mínima y producción (decisiones del usuario)

- **Fase 12 mínima aprobada:** C1 (carga), C2 (seguridad), B3 + B4 (retención y purgas), D1
  (monitoreo) y C3 (recorrido con el frontend, cuando esté el formulario de Wompi). D2 (backups
  externos) se configura en la fase 13. A2, B1, B2 y B5 quedan para después del lanzamiento.
- **A1 (MFA de `PLATFORM_ADMIN`) aplazada:** el portal de administrador sale sin MFA por ahora
  (riesgo S7 de `security-review-2026-12.md`, aceptado).
- **Dominio de producción:** `booka.com.co` (GoDaddy). QA sigue en duckdns.
- **Correcciones de la revisión de seguridad (C2):**
  - S1, S3, S4 y S5 se corrigen antes de producción (detalle en `security-review-2026-12.md` §6):
    - topes de citas: 10 por negocio y 30 en total;
    - límite de búsqueda de miembros: 20 y luego 30 por hora.
  - **S2 queda como riesgo aceptado y pendiente (P60).**


## 2026-12-12 — Fase 13: ambiente de producción (usuario)

- Droplet único `booka-prod` `s-2vcpu-4gb` (`nyc3`) para Booka y Booka Clínica, con bases
  PostgreSQL separadas en contenedores sobre un Volume de 50 GB (P18: no Managed, por costo).
- Respaldos: Spaces (pg_dump diario cifrado, 30 días) + Backups semanales del Droplet (P38, P44).
- Correo de PROD: Resend por SMTP con `booka.com.co` (P13).
- Booka Clínica sale en la fase 13; riesgos legales y P60 registrados en `phase13-plan.md` §5.
- Orden: primero el ambiente, después los despliegues. Plan en `docs/plan/phase13-plan.md`.
- 2026-12-14 (usuario): **PostgreSQL administrado** (`booking-prod-db`, US$ 15/mes) en lugar de
  contenedor + Volume, para no perder hasta 24 h de datos (recuperación a un punto en el tiempo de
  7 días). Un clúster con dos bases y roles separados; Clínica puede pasar a su propio clúster si
  se requiere aislamiento físico. Sin Volume; total ≈ US$ 49/mes.

## 2026-12-14 · PROD arranca vacío

**Decisión del usuario:** lo que llegue a la base de PROD no debe contener ningún negocio ni nada
relacionado con las pruebas hechas en QA. **Aplicación:** no se copia la base, las imágenes ni
los respaldos de QA; PROD se crea solo con migraciones (estructura + catálogos de referencia;
verificado: los `INSERT` de las migraciones son catálogos o rellenos desde tablas vacías). El
runbook incluye una comprobación de conteos en 0 tras el primer `migrate up` (Booka y Clínica).


## 2026-12-15 · CI rápido para PR de solo documentación (usuario)

**Decisión del usuario:** acortar la espera de los PR que solo cambian documentación.
**Aplicación:** `scripts/ci-docs-only.sh` + job `changes`; en PR con cambios solo en `docs/` o
`*.md` se saltan build/race, integración, lint y trivy (de ~15 min a ~1 min); gitleaks y
govulncheck siguen. Solo aplica a `pull_request`: los push a `qa`/`main` corren todo (imagen de
QA y compuertas de PROD intactas). Detalle: `docs/architecture/devsecops.md` §4.

## 2026-12-15 · WhatsApp por Evolution API mientras Meta aprueba (usuario)

**Decisiones del usuario:** usar Evolution API como puente con un **número dedicado** de la
plataforma; **acepta el riesgo de bloqueo** del número (canal no oficial); **enlaces de un solo uso
en lugar de botones, solo con Evolution** (con Meta siguen los botones). **Aplicación:** ADR-0037;
tercer proveedor `WHATSAPP_PROVIDER=evolution`; red aislada, sin puerto, solo la sesión guardada;
Meta Cloud API sigue siendo el destino (ADR-0009). El número no se guarda en Git.

## 2026-12-15 · WhatsApp por Evolution 2.4.0-rc2 en PROD (usuario)

**Decisiones del usuario:** PROD usa la misma 2.4.0-rc2 de QA, con licencia, telemetría y botones
de respuesta (P63); el número dedicado queda solo en PROD y QA se desvincula y apaga su WhatsApp;
la API oficial de Meta (negocio "Booka" ya verificado) queda para después: por ahora sigue
Evolution. **Aplicación:** `qa → main` (PR #158) y `release-prod` de `d158456`; base `evolution`
en el clúster administrado; `.env` de PROD con secretos propios; `WHATSAPP_ENABLED` de QA
configurable desde su `.env`. Runbook `docs/operations/whatsapp-evolution.md`.

## 2026-12-17 · BOT1 — Decisiones de implementación (Claude, dentro del plan aprobado)

- **`assistant_contacts` en lugar de `assistant_optouts`:** una fila por (negocio, teléfono) guarda
  la baja (STOP) y la prueba del aviso de privacidad (versión y fecha); la baja se levanta con
  INICIAR sin borrar la prueba del aviso.
- **No se refactoriza el cliente de Evolution de `notifications`:** el asistente usa un cliente
  nuevo en `internal/platform/evolution`; los recordatorios en PROD quedan intactos. Unificarlos
  queda para cuando el asistente esté estable.
- **Menú sin datos en BOT1:** Servicios y Mis citas responden con enlaces (página pública del
  negocio y app); consultar datos y reservar llega con la IA (BOT2+).
- **Un trabajo por mensaje y envíos en orden:** `assistant.process` (único por mensaje, serializado
  por el bloqueo de la conversación) y `assistant.send` (bloqueo consultivo por conversación).
  River no permite «único mientras corre» por conversación sin perder mensajes.
- **Webhook interno con secreto propio** (`EVOLUTION_ASSISTANT_WEBHOOK_TOKEN`, distinto del de los
  recordatorios); Caddy ya responde 404 a `/webhooks/evolution*` desde internet.

## 2026-12-17 · BOT1 — Vinculación por código y reconexión (Claude, tras la prueba local)

- Si al pedir el código Evolution no lo da (la instancia quedó atada a un QR), la API cierra esa
  sesión y la inicia otra vez para el número; antes consulta el estado y **nunca** cierra la sesión
  de un número ya vinculado (lo registra como conectado). Recrear la instancia se descartó: el
  borrado de Evolution es asíncrono.
- Mientras el canal está en LINKING, `GET …/assistant/channel` reabre la sesión guardada si
  Evolution la dejó cerrada (reinicio 515 tras vincular). Solo ahí, cuando el dueño está vinculando:
  el monitor no lo hace, para no reiniciar QR de vinculaciones abandonadas.
- El webhook y el servicio registran en debug el motivo de cada mensaje descartado (sin números).
- **INICIAR devuelve la conversación al asistente** aunque el cliente haya pedido una persona
  (además de levantar la baja): es un pedido explícito del bot, y sin esto el menú que muestra no
  respondería. El mensaje de "Hablar con una persona" lo dice. Probado en el celular del usuario.

## 2026-12-17 · BOT2 — Claude en solo lectura (Claude, dentro del plan aprobado)

- **Datos del negocio en el contexto, no en herramientas:** perfil, catálogo (con precio del día y
  quién hace cada servicio) y el cliente que escribe (próximas y últimas 5 citas) van en el
  mensaje de sistema, cacheado. El plan preveía `info_negocio`, `listar_servicios`,
  `listar_profesionales`, `historial_cliente` y `mis_citas` como herramientas; cada herramienta
  es una ida y vuelta más al modelo, y la meta es p90 < 6 s. Solo quedan `buscar_horarios`
  (necesita parámetros) y `pasar_a_humano`. Tope de 60 servicios en el contexto.
- **Turno en tres pasos:** (1) transacción corta: marca los mensajes, decide y, si hace falta el
  modelo, marca la conversación ocupada (`busy_until`, 90 s) y guarda el aviso; (2) el modelo, fuera
  de toda transacción, con 60 s de tope; (3) transacción corta: guarda la respuesta (o el menú si
  el modelo falla o se niega), libera la conversación, aplica el paso a persona y suma el uso. Un
  turno que encuentra la conversación ocupada se reintenta a los 3 s (`JobSnooze`). Motivo: el
  worker tiene 4 conexiones y 5 trabajos del asistente; sostener una transacción durante la
  llamada al modelo podía agotarlas. Si el equipo tomó la conversación mientras el modelo
  respondía, la respuesta no se envía.
- **Determinista con IA:** botones, STOP/INICIAR, "humano/persona/asesor" y "menú" no pasan por
  el modelo; el resto del texto (también 1/2/3) sí. Las notas de voz siguen sin soporte (BOT2a).
- **Tope por número:** 30 mensajes por hora (`ASSISTANT_MAX_MESSAGES_PER_HOUR`); pasado el tope el
  modelo no responde (silencio, para no alimentar un bucle con otro bot) y se registra en el log.
- **Modelo:** `claude-opus-5-5` por defecto (`ASSISTANT_MODEL`), esfuerzo `low` (`ASSISTANT_EFFORT`),
  respaldo del servidor ante negativas (`fallbacks: default`). El piloto elige el modelo midiendo
  (decisión 3 del plan). La clave (`ANTHROPIC_API_KEY`) solo la usa el worker; sin clave, el
  asistente sigue con el menú de BOT1.
- **Uso por negocio y mes** en `assistant_usage` (respuestas, fallos, herramientas y tokens), para
  los topes de BOT5.

## 2026-12-17 · BOT3 — Agendar, cambiar y cancelar con botón (Claude, dentro del plan aprobado)

- **Nada se escribe sin el botón del cliente.** El modelo tiene tres herramientas nuevas
  (`proponer_cita`, `proponer_cancelacion`, `proponer_cambio`) que **no escriben en la agenda**:
  validan la propuesta (servicio y profesional del catálogo, hora ofrecida ahora por el motor, cita
  próxima del mismo número y en estado pendiente o confirmada, nombre si el cliente es nuevo) y la
  dejan para el final del turno. El servidor la guarda (`assistant_proposals`) y envía, después
  del texto del modelo, un resumen generado por el servidor (no por el modelo) con dos botones.
- **El botón lo atiende el servidor, sin el modelo**, en la transacción del turno: comprueba número,
  negocio, vigencia y uso único (bloqueo de la fila); ejecuta el cambio en un **savepoint** con el
  contrato de `scheduling`, que se une a esa transacción (`db.ContextWithTx`); marca la propuesta
  usada y responde. Una regla que lo impide (hora ocupada, plazo vencido, tope de citas, límite de
  cambios, cita ya no activa) se explica y cierra la propuesta; un error técnico deja la propuesta
  abierta para volver a tocar el botón; la agenda ocupada (`ErrBusy`) reintenta el turno. El
  savepoint deja la transacción usable tras un error de PostgreSQL, para guardar la respuesta.
- **Id del botón = id de la propuesta** (`prop:<uuid>:yes|no`), sin código secreto aparte. ADR-0038
  usa un código secreto porque sus enlaces viajan por correo y pueden reenviarse; aquí la respuesta
  al botón llega por el webhook autenticado y desde el número del cliente, y el servidor exige que
  sea el número de la propuesta. Guardar un hash no protegería nada: los botones enviados quedan
  en `assistant_messages`.
- **Una propuesta abierta por conversación:** la nueva reemplaza la anterior (`REPLACED`). Vence a
  los 30 minutos o al inicio de la cita, lo que ocurra primero.
- **Origen de citas y clientes (`created_via`):** `appointments.created_by` y
  `customers.created_by` pasan a admitir `NULL`; columna `created_via` (`APP`, `STAFF`,
  `ASSISTANT`) con `created_by` obligatorio salvo `ASSISTANT` (migración 00059, con backfill).
  **Cambio frente al texto de ADR-0039 §4:** la historia de la cita registra el actor `CUSTOMER`
  sin usuario (el cliente tocó el botón), como los botones de los recordatorios (T7.5), y no un
  actor nuevo `ASSISTANT`: el frontend y las notificaciones ya entienden `CUSTOMER`; el origen queda
  en `created_via`.
- **Reglas del cliente, contadas por número:** `BookForAssistant` (scheduling) usa la política
  pública, la hora ofrecida bajo el bloqueo de la agenda (ADR-0004) y el tope de 10 citas activas
  por negocio, contado por número y serializado con un bloqueo por negocio y número. Cliente nuevo:
  se crea con el nombre que dio en el chat; cliente conocido: se usa su ficha y su nombre (gana
  sobre el que pase el modelo). Cancelar y cambiar usan `CancelAsCustomer` / `RescheduleAsCustomer`
  (plazos y límite de cambios del negocio) tras comprobar que la cita es del número.
- **Notificaciones:** el worker usa un solo servicio de `scheduling` completo para el asistente,
  enlazado a notificaciones: una cita del asistente avisa como una reserva desde la app.
- **Límite conocido:** si Evolution rechaza los botones, la propuesta llega como texto sin botones
  y no se puede aceptar escribiendo (a propósito: solo el botón confirma); el cliente puede pedir
  una persona. Con Evolution 2.4 los botones funcionan (BOT1).

## 2026-12-17 · BOT2a — Notas de voz (aprobado por el usuario: «arranca BOT2a con OpenAI»)

- **Claude no recibe audio:** la API de Mensajes acepta texto, imágenes y PDF, no audio. Se necesita
  un paso de voz a texto; el usuario aprobó OpenAI (decisión 12).
- **Modelo de transcripción: `gpt-transcribe`** (USD 0,0045/min), no `gpt-4o-mini-transcribe`
  (USD 0,003/min) como decía el plan. OpenAI marcó `gpt-4o-mini-transcribe` como obsoleto
  (apagado el 2027-02-26); su reemplazo es `gpt-transcribe`, que además recibe pistas de
  vocabulario (`keywords[]`). Configurable con `ASSISTANT_TRANSCRIBE_MODEL`: con los modelos
  anteriores se manda el idioma y los nombres en el `prompt`.
- **Pistas:** el nombre del negocio, de sus profesionales y de sus servicios (máx. 60) van como
  `keywords[]`; idioma `es`. Los nombres propios son lo que más falla sin pistas.
- **Dónde y cuándo:** en el worker, antes del turno y **fuera de la transacción** (como el modelo).
  El webhook guarda la duración y la **referencia** para descargar el audio (la dirección cifrada
  de WhatsApp, su llave y su tipo; nunca el audio ni su vista previa). El worker la pide a Evolution
  (`POST /chat/getBase64FromMediaMessage`, con el mensaje completo: Evolution no guarda mensajes,
  `DATABASE_SAVE_DATA_NEW_MESSAGE=false`), la manda a OpenAI y la descarta: el audio vive solo en
  memoria. La referencia se borra al transcribir o al procesar el mensaje.
- **Se guarda solo el texto** (`body`) y cómo fue (`transcript_state`): `DONE`, `DOUBTFUL`
  (confianza baja), `TOO_LONG` (> 2 min, decisión 8), `LIMIT` (> 10 por hora por número, §9),
  `FAILED` (no se pudo descargar ni escuchar, o era silencio) o `SKIPPED` (sin transcriptor, o el
  asistente o el número apagados). Una nota se transcribe una sola vez aunque el job se repita.
- **Confianza baja:** media geométrica de las probabilidades de los tokens (`include[]=logprobs`)
  menor a 0,6 → `DOUBTFUL`. El modelo la recibe marcada «transcripción dudosa» y confirma servicio,
  día y hora antes de proponer. Igual nada se agenda sin el botón del cliente (BOT3).
- **La transcripción se lee como texto:** sirve para hablar con el modelo y también para los
  comandos (decir «humano» o «stop» funciona). Sin transcripción, el cliente recibe una respuesta
  fija según el motivo (más de 2 minutos, demasiadas notas, no se escuchó, o no hay notas de voz).
- **El equipo ve la transcripción** en la bandeja (`text`, `transcript`, `audioSeconds`), también
  cuando la conversación ya la atiende una persona.
- **Uso:** `assistant_usage.transcriptions` y `audio_seconds` por mes (para los topes de BOT6).
- **Sin `OPENAI_API_KEY`** el asistente sigue igual y pide escribir. Solo el worker usa la clave.

## 2026-12-17 · BOT4 — Bandeja del equipo (pasar a una persona; dentro del plan aprobado)

- **Cualquier miembro atiende** (decisión 6): la bandeja la usan todos los roles del negocio
  (`OWNER`, `PROFESSIONAL`, `RECEPTION`, `ASSISTANT`). Ver, tomar, escribir y devolver. Quien no
  es miembro recibe 404 (como el resto de rutas del negocio).
- **Tomar:** la conversación queda a nombre del miembro (`taken_by`, `taken_by_name`, `taken_at`)
  y el asistente no responde. Tomar una del asistente la pasa al equipo. Tomar la de otro miembro
  pide `force` (409 `CONVERSATION_TAKEN` sin él), para no pisarse sin querer; queda auditado con el
  miembro anterior.
- **Escribir:** sale por el número del negocio y se guarda con el nombre del miembro
  (`assistant_messages.author_user_id`, `author_name`). Escribir sin haber tomado la conversación
  la toma (si nadie la tenía). No se escribe a quien mandó STOP (409 `CUSTOMER_OPTED_OUT`), a una
  conversación cerrada ni sin número conectado. Máximo 2 000 caracteres.
- **El nombre se guarda como estaba** al tomar o escribir (no se busca después): la conversación
  se borra a los 90 días y el registro "quién escribió qué" no cambia si el miembro se va.
- **Devolver al asistente:** cualquier miembro; al cliente se le avisa ("Te vuelve a atender el
  asistente…"), salvo que haya mandado STOP. INICIAR del cliente también devuelve la conversación
  y borra quién la tenía.
- **Aviso al equipo por correo** cuando el cliente pide una persona (botón, HUMANO o el modelo con
  `pasar_a_humano`): a los roles que ven toda la agenda (`OWNER`, `RECEPTION`, `ASSISTANT`). Los
  profesionales no reciben correo (lo ven en la bandeja): un correo por cada chat del negocio sería
  ruido para ellos. **Uno por conversación cada 30 minutos** (un cliente que va y viene entre el
  asistente y una persona no llena el correo); si alguien ya la tomó, no se envía. Job de River
  `assistant.notify_handoff` en la misma transacción del cambio; el correo no lleva teléfono ni
  texto del cliente, solo el enlace a la bandeja `/b/{negocio}/whatsapp` (ruta que creará el
  frontend).
- **El modelo distingue lo que escribió el equipo:** en su historial esos mensajes van marcados
  "[Nombre, del equipo del negocio, le escribió:]" para que no los tome como propios al volver.
  Sin cambio en las instrucciones (no hizo falta correr la evaluación).
- **Lista de la bandeja:** de la más reciente a la más antigua, con cursor; filtros `OPEN`
  (defecto), `WAITING`, `HUMAN`, `CLOSED`, `ALL`; `waiting` cuenta las que nadie tomó (la insignia
  del portal; el portal consulta cada 15–30 s). Sin nombre del cliente en la lista por ahora (sería
  una consulta más a `scheduling`); se puede agregar después.
- **Nuevo contrato de identity `Team`** (`MemberName`, `MemberEmails` por roles), sin
  autorización: lo usan casos de uso que ya autorizaron.

## 2026-12-17 · BOT2a — Vinculación sin logout y reconexión del monitor (aprobado: «Sí, implementa los dos cambios»)

Hallazgo de la prueba en el celular: el teléfono decía "vinculado" y no llegaban mensajes. En el
código de Evolution (2.4.0-rc2, leído en el contenedor de QA sin cambiarlo), `logoutInstance` pone
`isDeleting = true` y nunca lo vuelve a `false`. Desde entonces, cada vez que WhatsApp cierra la
conexión (el reinicio 515 justo después de vincular y los cortes normales, que en los logs de QA
aparecieron más o menos cada hora), Evolution **no reconecta** y además **no actualiza su base**:
`fetchInstances` sigue diciendo `connecting`, así que la API y el monitor no se enteraban.

- **Reemplaza la decisión de BOT1** («cierra esa sesión y la inicia otra vez»): si Evolution no da
  el código, la API **borra la instancia y la crea de nuevo** (objeto nuevo, sin la marca), vuelve
  a poner el webhook y pide el código. Nunca hace logout para vincular. El borrado asíncrono (403
  "already in use", la razón para descartarlo en BOT1) se resuelve reintentando la creación cada
  0,5 s hasta 30 veces. Un número ya vinculado sigue sin tocarse.
- **Estado en vivo:** el adaptador lee `GET /instance/connectionState` (memoria de Evolution) además
  de `fetchInstances` (número guardado). Lo usan la vinculación, la reconexión al consultar el
  canal en LINKING y el monitor.
- **El monitor reabre la sesión guardada** (`connect` sin número, no pide código) de un canal
  CONNECTED cuya instancia está cerrada; el canal pasa a DISCONNECTED y el evento `open` de
  Evolution lo vuelve a CONNECTED. Solo una vez: si sigue cerrado, el siguiente ciclo no lo reabre
  (si el celular desvinculó Booka, la instancia solo mostraría QR). Una desconexión que avisó el
  webhook (el celular cerró la sesión) nunca se reabre.
- **El monitor pasa de 15 a 5 minutos** (`MonitorInterval`): con cortes cada hora, 15 minutos sin
  asistente era mucho. Es una consulta por canal activo.

## 2026-12-17 · BOT7 M0 — Asistente con Meta y Evolution por parámetro (pedido y recomendaciones aceptadas por el usuario)

- El usuario pidió el asistente también con la API oficial de Meta, **Evolution funcionando igual**
  y un **parámetro** que elija cuál. Aceptó: `ASSISTANT_PROVIDER` para las vinculaciones nuevas con
  el proveedor guardado por canal (cambiarlo no desconecta a nadie); número propio de cada negocio
  en Meta, con *coexistence*; el mismo asistente para los dos. Detalle en ADR-0041 (propuesto).
- **Revisión de la cuenta de Meta (solo lectura, autorizada):** negocio verificado, app con
  WhatsApp y webhook, en modo desarrollo, sin acceso avanzado; no era Tech Provider. Las 6
  plantillas aprobadas estaban solo en la cuenta de prueba de Meta.
- **El usuario pasó la app a Tech Provider** (irreversible; recomendado en el chat: Booka atiende a
  otros negocios y la app no estaba publicada) y **envió la revisión** con
  `whatsapp_business_messaging`, `whatsapp_business_management` y `public_profile`
  (`business_management` se quitó por no usarse). Facebook Login: "No" (el Embedded Signup se
  construye tras la aprobación). Encargados declarados: DigitalOcean, Anthropic, OpenAI y Resend
  (Estados Unidos); responsable en Colombia.
- Plan: parte A (M1–M3, M5–M7) sin esperar a Meta; M4 (Embedded Signup) después de la aprobación.

## 2026-12-17 · BOT7 M1 — Proveedor por canal (aprobado: «Sí, apruebo, arranca con M1»)

- `Gateway` se separa en `Linker` (Evolution) y `Messenger` (por proveedor); el canal guarda su
  proveedor y el servicio elige por canal. Evolution sin cambios de comportamiento.
- Canal Meta sin mensajería de Meta configurada: sus respuestas fallan con `PROVIDER_OFF` en lugar
  de intentar Evolution.
- `ASSISTANT_PROVIDER=meta` hoy impide la vinculación por el dueño (409
  `ASSISTANT_LINK_UNAVAILABLE`); el administrador vinculará en M5 y el negocio con Embedded Signup
  en M4.
- Con `meta` se sigue exigiendo la configuración de Evolution del asistente (canales viejos); se
  revisa en M7.

## 2026-12-17 · BOT7 M2 — Cliente Graph compartido y mensajería de Meta (aprobado: «Si arranca con M2»)

- El cliente de la Graph API se mueve a `internal/platform/meta` y lo usan notificaciones y el
  asistente; no se duplica.
- El token de Meta solo se envía a la Graph API y a hosts de medios de Meta (protección contra
  filtrado del token por una URL de medio manipulada).
- Menús de más de 3 opciones van como texto con números (WhatsApp admite 3 botones de respuesta).
- El audio se pide con `phone_number_id`: Meta rechaza un medio de otro número (aislamiento entre
  negocios).

## 2026-12-17 · BOT7 M3 — Webhook único de Meta repartido por número (aprobado: «Arranca con M3»)

- Se conserva la ruta y el manejador de notificaciones (firma y verificación sin cambios) y se
  agrega el reparto por `phone_number_id`; no se crea un segundo webhook (Meta permite una URL por
  app).
- Un cuerpo firmado pero ilegible para el asistente se acusa (200) y se registra, sin reintentos.
- La duración de las notas de Meta se calcula del archivo Ogg; si no se puede leer queda en 0 (sin
  límite previo, como una nota de Evolution sin duración).

## 2026-12-17 · BOT7 M5 — Ventana de 24 h y vinculación por el administrador (aprobado: «Arranca con M5»)

- La ventana se calcula con los mensajes guardados del cliente (sin consultar a Meta); Meta
  igual rechaza con 131047 (`WINDOW_CLOSED`) si el cálculo se desfasara.
- La vinculación por administrador no depende de `ASSISTANT_PROVIDER`: sirve para conectar
  números de la cuenta de Booka mientras Embedded Signup (M4) espera la aprobación de Meta.
- Los términos del asistente quedan aceptados por el administrador que vincula (auditado).
- Unicidad de `phone_number_id` solo entre canales activos (migración 00064) para poder
  reutilizar un número tras desvincularlo.

## 2026-12-18 · BOT7 M6 — Prueba real con Meta sin desplegar la rama

- La prueba se hizo con la API local: el usuario autorizó una ruta temporal
  `/webhooks/whatsapp` en el Caddy de QA hacia el túnel, revertida al terminar (copia en
  `/home/deploy/Caddyfile.bot7-backup`). Se mantiene un solo PR a `qa` con el bot completo.
- La app `booking-platform` quedó suscrita a la cuenta de prueba de Meta (necesario para recibir
  sus eventos; inofensivo para QA y PROD).
- Meta aprobó la revisión de la app (2026-12-18): `whatsapp_business_messaging`,
  `whatsapp_business_management` y `public_profile`. M4 queda desbloqueado (pendiente: publicar la
  app y aprobar el inicio de M4).

## 2026-12-18 · BOT7 M4 — Embedded Signup (aprobado: «Sí, apruebo con las dos opciones, arranca M4»)

- Se aceptan las dos opciones: números de la app WhatsApp Business (*coexistence*, no se
  registran) y números nuevos (registro con PIN aleatorio de 6 dígitos guardado cifrado).
- **Cambio frente a ADR-0041 §4:** la calidad roja del número solo se registra; no desconecta el
  canal (el número sigue entregando y cortarlo dejaría sin respuesta a los clientes).
- No se sincronizan historial ni contactos de la app (`smb_app_data`): el asistente no los usa.
- `account_update` (PARTNER_REMOVED) no se procesa; el monitor detecta el token revocado.
- El `worker` solo recibe `ASSISTANT_META_TOKEN_KEY`; el App Secret queda solo en la `api`.
- Las comprobaciones de "ya vinculado" y "número en uso" se hacen antes de canjear el código
  (un código sirve una vez) y de nuevo, con bloqueo, al guardar.

## 2026-12-18 · BOT7 — Riesgo aceptado: no se rota el App Secret de Meta

- El App Secret de la app `booking-platform` quedó expuesto en el chat de la sesión de trabajo
  (máquina local del usuario). El usuario decidió **no restablecerlo** («omite eso del secret yo
  confío en ti y nadie entra a este PC»). Riesgo aceptado por el usuario.
- Mitigación disponible en cualquier momento: restablecerlo en Meta (Configuración básica) y
  actualizar `WHATSAPP_APP_SECRET` en QA/PROD (`docs/operations/whatsapp-meta.md` §7). Se
  recomienda hacerlo antes de abrir el asistente a negocios reales en PROD.
- Se abre PR #169 (BOT0–BOT7) a `qa`; el PR #168 se cierra como reemplazado.

## 2026-12-18 · BOT7 — Términos `meta-v1` para números conectados con Meta (aprobado: «sí, haz la versión de términos para Meta»)

- Los términos `v1` hablan de Evolution (conexión no oficial). Con `ASSISTANT_PROVIDER=meta`,
  `currentTermsVersion` es `meta-v1`: los mismos siete puntos con el punto 1 "Conexión oficial"
  (texto en `assistant-plan.md` §8).
- `POST …/assistant/channel/meta` exige `meta-v1` (`v1` → `TERMS_VERSION_OUTDATED`); la
  vinculación por administrador registra `meta-v1`; el QR (`…/link`) sigue con `v1`.
- Sin migración: `terms_version` admite hasta 20 caracteres. Los canales ya vinculados conservan
  la versión que aceptaron.
- El portal nunca construyó el panel con QR: el frontend arranca el panel desde cero solo con Meta
  (`docs/plan/assistant-frontend-prompt.md`).

## 2026-12-18 · Recordatorios por la API oficial de Meta como alternativa a Evolution

- El parámetro ya existe: `WHATSAPP_PROVIDER` (`evolution` | `meta` | `simulated`) en el `.env`
  de cada ambiente; cambiar de proveedor es editar el `.env` y reiniciar `api` y `worker`.
- Para que `meta` funcione con el número real de Booka, se crearon (autorizado en el chat) en la
  cuenta real de Booka las cinco plantillas que faltaban, con los textos ya aprobados en la cuenta
  de prueba: `recordatorio_cita`, `cita_cambio_barbero`, `cita_reprogramada`, `cita_cancelada` y
  `cita_agendada_negocio` (`cita_agendada` ya estaba aprobada). Estado: en revisión de Meta.
- `cita_agendada_negocio` lleva el botón "Descargar la app" a `https://api.booka.com.co/app`
  (PROD), no al dominio de QA de la cuenta de prueba.
- Pendiente antes de usar `meta` en PROD: P74 (la app tiene un solo webhook, hoy en QA: las
  respuestas Confirmar/Cancelar no llegarían a PROD), confirmar si el número real es el mismo que
  usa Evolution, y el botón "Cambiar hora" (solo existe con Evolution).
## 2026-12-18 · Dos números de WhatsApp: avisos de Booka y asistente por negocio

- **Decisión (usuario):** el número de notificaciones de Booka no puede ser el del asistente de un negocio. QA: el número de prueba de Meta queda para notificaciones; el asistente de un negocio usa otro número.
- **Por qué:** el webhook único deja los mensajes del número de Booka en notificaciones (botones de los recordatorios); el asistente no los vería. La API ahora lo rechaza con `BOOKA_NUMBER`.

## 2026-12-18 · Plan Booka Gratis (fase PG, backend)

- **Decisiones del usuario:** citas manuales fuera del tope de 50 (B1); los negocios vencidos o pendientes pasan a Gratis solo en PROD, con una tarea única (B2); conversación del asistente = 1 por cliente cada 24 h (B3); silencio del asistente en Gratis (B4); inactividad en esta fase (B5).
- **Plan:** `docs/plan/free-plan.md` (PG-B1 a PG-B6). Requiere ADR que modifique ADR-0023/0025.
- **ADR-0042 (2026-12-18, PG-B1):** cada plan dice lo que incluye; Gratis es el único con precios
  0, no se compra ni se asigna (`PLAN_NOT_PURCHASABLE`); la demo incluye todo con 30
  conversaciones; la página pública lleva `poweredByBooka`.

## 2026-12-18 · Booka Gratis completo (PG-B2 a PG-B6)

- **Topes aprobados (usuario):** por mensajes del asistente y avisos de WhatsApp al mes (tabla en
  ADR-0042, actualización del 2026-12-18). Reemplazan las conversaciones de P65/B3.
- **Sin borrado por vencimiento:** la demo o el plan que terminan bajan a Gratis; la purga de 30
  días y su aviso se retiran (modifica ADR-0025). Queda solo el borrado por cuenta del dueño
  (ADR-0029), que sigue protegiendo a Booka Clínica.
- **Profesionales al bajar a Gratis:** queda el perfil del dueño (quien creó el negocio) o, si no
  tiene, el más antiguo; los demás `INACTIVE`, con sus citas.
- **Tercer negocio:** bloqueado mientras otro negocio del dueño (no el de su demo) siga en Gratis
  (P76, confirmada por el usuario el 2026-12-18).
- **Inactividad:** el acceso de un miembro se registra al autenticar (máx. una vez por hora por
  cuenta y proceso); el archivo exige 12 meses sin acceso y 30 días desde el aviso; archivar =
  no `entitled` (misma regla que ya oculta negocios de la búsqueda y su página).
- **Comando único de PROD (B2):** `api admin convert-to-free`, en seco por defecto; `--apply` sin
  correos. No se ejecuta sin autorización.

## 2026-12-18 · El asistente usa Claude Haiku 5.5 (usuario: «Cambia que el modelo sea Haiku 5.5»)

- **Decisión:** `ASSISTANT_MODEL` por defecto `claude-haiku-5-5` y `ASSISTANT_EFFORT` `medium` (antes
  `claude-opus-5-5` y `low`). QA y PROD no fijan el modelo en su `.env`: toman este valor.
- **Por qué `medium`:** evaluación del 2026-12-18 (`docs/testing/assistant-*-haiku-*.md`): texto
  140/141 (99,3 %) en `low`; voz 53/60 (88 %) en `low` y **57/60 (95 %)** en `medium`, la meta del
  usuario. Costo por conversación muy inferior a Opus (≈ USD 0,011–0,015 por corrida de 47 casos
  frente a 0,49).
- **Riesgo conocido:** en voz-17 dijo que una hora no tenía cupo cuando sí lo había (propuso otra
  hora; el cliente confirma antes de agendar). La guarda «solo horas reales» **no** está aprobada.
- Haiku 5.5 no tiene respaldo del servidor ante negativas (`fallbacks`); una negativa responde con
  el mensaje de respaldo del asistente, como hasta hoy.
- Se vuelve a Opus sin código: `ASSISTANT_MODEL=claude-opus-5-5` y `ASSISTANT_EFFORT=low` en el `.env`.

## 2026-12-19 · Lista de espera (fase LE, ADR-0044)

- Decisiones D1–D9 del usuario («Sí, dale e inicia con el backend…»): turnos de 3 sin apartar la hora
  (30 min entre turnos), franjas mañana/tarde/noche/todo el día, máximo 3 anotaciones activas por
  cliente y negocio, solo si el día no tiene horas que sirvan, avisos por cancelación, cambio de hora o
  de profesional (≥1 h antes), correo + WhatsApp `horario_disponible` (sin WhatsApp de 21:00 a 7:00,
  cuenta para el tope del plan), todos los planes, lado del negocio, asistente con botón, retención de
  30 días. Detalle en `waitlist-plan.md`.
- Técnicas: módulo nuevo `waitlist` que solo depende de los contratos de identity y scheduling;
  `notification_messages` admite como sujeto una oferta de la lista (`waitlist_offer_id`) en lugar de
  cita y evento; el asistente anota con origen `ASSISTANT` buscando o creando el cliente del número
  dentro de la transacción del botón.

## 2026-12-21 · Prospección de negocios (fase PR, ADR-0045)

- Decisiones D1–D10 del usuario: Cali, Jamundí, Yumbo y Palmira, empezando solo por Cali; todos los tipos de negocio; solo el
  administrador de la plataforma; sin mensajes automáticos (enlaces `tel:` y `wa.me` para que él
  contacte); barrido semanal y manual; tope de gasto de pocos dólares; teléfono en la lista y la ficha.
  Detalle en `prospecting-plan.md`.
- Términos de Google: las políticas de Places solo permiten guardar sin límite el `placeId`
  (coordenadas 30 días). Se le presentaron opciones (en vivo, datos abiertos, combinación); el usuario
  decidió guardar los datos para uso interno del Admin («seguir como estaba, los datos de admin solo
  son para mí»). Se recomendó un proyecto de Google Cloud aparte; el usuario eligió el mismo proyecto de la app con
  una llave de servidor propia (P84).
- Técnicas: módulo de plataforma `prospecting` sin `business_id` (protegido por `RequirePlatformAdmin`);
  descubrir con Text Search solo IDs (gratis) y detallar solo lugares nuevos (Enterprise, con tope).
- Implementación (PR-1 a PR-6): tope de 10 USD al mes (P85); primera ciudad Cali (D1); sin rol → 403
  (patrón de las demás rutas de admin, no 404); los lugares que Google da por cerrados o ya no encuentra
  se ocultan (la fila queda para no volver a pagar su detalle) en vez de borrarse; la página 3 de Text
  Search no trae `nextPageToken`, así que una celda con 60 resultados se divide aunque falte el token;
  la clave `fake` (lugares sintéticos) está prohibida en QA/PROD.
- Tras el primer barrido real en QA (usuario: «Sí, implementa las mejoras»): el tope diario de Google
  en Place Details cierra la corrida DONE con `QUOTA`; corrida diaria `DETAILS` desde las 07:00
  Bogotá; pendientes por turnos de categoría. Se usa una llave de servidor propia y no «Booka web
  QA» (restringida por referencia HTTP, visible en el frontend).
- Solo PROD corre la prospección (usuario, 2026-12-21: «En QA no debería quedar corriendo al igual que
  en dev»). El cupo diario de Place Details (300) es del proyecto de Google completo, así que QA lo
  quitaría a PROD. En QA la línea `PROSPECTING_GOOGLE_PLACES_KEY` del `.env` quedó comentada y en DEV
  se quitó la clave `fake`: sin llave el módulo queda «no configurado» (ni barrido semanal, ni diario,
  ni manual). Para reactivar QA temporalmente basta descomentar la línea y recrear `api` y `worker`.
