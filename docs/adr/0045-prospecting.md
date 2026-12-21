# ADR-0045: Prospección de negocios con Google Places (módulo `prospecting`)

- **Estado:** Aceptado (2026-12-21, decisiones D1–D10 del usuario; `docs/plan/prospecting-plan.md`).
- **Relacionado:** ADR-0030 (direcciones con Google Maps: `placeId`, términos de Google), ADR-0042
  (planes), ADR-0044 (patrón de módulo nuevo).

## Contexto

Booka necesita clientes. En Cali, Jamundí, Yumbo y Palmira hay cientos de barberías, peluquerías,
salones de belleza, centros de uñas, spas y centros de estética que reciben citas por teléfono,
Instagram o WhatsApp, sin página web ni sistema de reservas. El dueño de Booka quiere verlos en el
Admin, ordenados por qué tan buen prospecto son (primera instancia: solo Cali; las demás ciudades se
agregan a la lista del barrido), con el teléfono para llamarlos él mismo.

Google Places API (New) es la fuente con mejor cobertura (teléfono, web, calificación y número de
reseñas). Booka ya usa Google Maps en el frontend para las direcciones (ADR-0030), pero no hay
integración desde el servidor.

## Decisión

1. **Módulo nuevo `prospecting`** (dominio → aplicación → infraestructura/interfaces) con su paquete
   `contract`. Es un módulo **de plataforma**: sus datos no pertenecen a ningún negocio, no llevan
   `business_id` y solo los ve el administrador de la plataforma (`RequirePlatformAdmin`, igual que
   `appversions` y las métricas de suscripciones; 403 para los demás). Quedan en la auditoría el
   barrido lanzado, cada ficha abierta, cada cambio de estado o marca y cada nota.
2. **Cliente de Google Places API (New) en el servidor** (`infrastructure/googleplaces`), HTTP de la
   stdlib, máscara de campos explícita en cada llamada y llave propia del servidor
   (`PROSPECTING_GOOGLE_PLACES_KEY`, restringida por IP y a Places API). Sin llave, el módulo queda
   apagado: el Admin muestra «sin configurar» y el barrido no corre.
3. **Barrido en dos pasos para gastar poco:**
   - *Descubrir* con Text Search pidiendo solo `places.id` (SKU «IDs Only», sin costo) por cuadrícula
     de cada ciudad × consulta de cada tipo. Una celda que devuelve el máximo (60) se divide en 4 y se
     vuelve a consultar, hasta un tamaño mínimo.
   - *Detallar* con Place Details (Enterprise: nombre, dirección, coordenadas, teléfono, web,
     calificación, reseñas, horario, estado, tipos, enlace de Maps) **solo los lugares nuevos** y al
     abrir una ficha (el teléfono se refresca). Tope de gasto mensual (D6): al alcanzarlo, los lugares
     pendientes esperan al mes siguiente.
4. **Datos guardados (D7).** Se guardan el `placeId` (permitido sin límite) y los datos del detalle.
   Las políticas de Google Places limitan guardar contenido distinto del `placeId` (coordenadas: 30
   días); el usuario conoce el riesgo y decidió guardarlos para uso interno del Admin
   (2026-12-21, «seguir como estaba, los datos de admin solo son para mí»). El usuario eligió usar el
   **mismo proyecto** de Google Cloud de la app, con una llave de servidor propia (P84; una
   suspensión del proyecto afectaría también el mapa de la app). Mitigaciones: datos que nunca salen del Admin (no hay API
   pública, exportación ni mensajes automáticos), atribución «Datos de Google Maps» en la pantalla y
   un prospecto que Google da por cerrado o ya no encuentra se oculta del Admin (su fila queda solo
   para no volver a pagar su detalle).
5. **Puntaje 0–100 calculado en el servidor** al detallar, con las razones guardadas para mostrarlas:
   sin web, web que es una red social o un enlace de WhatsApp, reseñas, calificación, horario
   publicado; los que usan un sistema de reservas competidor quedan abajo con su etiqueta; los que ya
   están en Booka (mismo teléfono normalizado o mismo nombre y ciudad) se excluyen.
6. **Seguimiento propio del administrador:** estado (Nuevo, Interesante, Contactado, Cliente,
   Descartado, No contactar), notas con fecha, marca «usa IA / no usa IA / sin verificar». «No
   contactar» se respeta en los barridos siguientes (Ley 2300 de 2023).
7. **Sin mensajes automáticos (D4).** El Admin entrega enlaces `tel:` y `https://wa.me/<número>`
   para que el administrador llame o escriba desde su propio teléfono. El número de WhatsApp de Booka
   nunca se usa para prospección.
8. **Barrido semanal** (lunes 06:00 `America/Bogota`) con un trabajo periódico de River y lanzamiento a
   mano desde el Admin; uno a la vez (trabajo único), con registro de llamadas por SKU y costo
   estimado. **Corrida diaria de detalle** (desde las 07:00, sin búsquedas) mientras haya lugares
   pendientes y presupuesto del mes: Google limita Place Details a unas 300 llamadas por día en el
   proyecto (visto en el primer barrido real en QA, 2026-12-21); llegar a ese tope cierra la corrida
   como DONE con `QUOTA`, no como fallo. Los pendientes se detallan alternando categorías.

## Consecuencias

- Positivas: lista priorizada de prospectos de las 4 ciudades, con teléfono, sin trabajo manual;
  costo bajo (descubrir es gratis; se detalla una vez cada lugar nuevo).
- Negativas: riesgo de incumplir las políticas de Google Places al guardar contenido (asumido por el
  usuario, D7); si Google suspende el proyecto, se afecta también el mapa y las direcciones de la app
  (mismo proyecto, P84); pasar a un proyecto aparte solo requiere cambiar la llave. La primera carga puede costar algunas decenas de dólares o repartirse en
  varios meses con el tope.
- Excepción documentada a «toda consulta filtra por `business_id`»: son datos de plataforma,
  protegidos por el rol de administrador de la plataforma y probados en `tests/security`.
- Los teléfonos se tratan como dato sensible: no van a los logs, solo los ve el administrador, y en
  DEV/QA solo hay respuestas simuladas o un barrido real chico autorizado.
