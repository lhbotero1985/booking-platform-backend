# ADR-0033: Versión mínima de las apps móviles (G-17)

- Estado: Aceptado (plan aprobado por el usuario, 2026-12-02) · Fecha: 2026-12-02
- Lote 5 de las propuestas del frontend (G-17). No es parte de la fase 12.

## Contexto

El frontend tiene dos apps móviles en Expo: `customer-mobile` (`com.booka.customer`) y
`specialist-mobile` (`com.booka.specialist`). Los cambios que son solo de JavaScript llegan por EAS
Update sin pasar por la tienda. Un binario nuevo en la tienda, en cambio, no se puede imponer: si
una versión tiene un error grave, las instaladas siguen funcionando contra la API.

El usuario pidió (2026-12-02) que **cada vez que se publique una versión en las tiendas, los
usuarios tengan que actualizar**. Aprobó el plan con un módulo nuevo y con el endpoint del
administrador para registrar las versiones.

## Decisión

### Módulo `appversions` (contexto nuevo, aprobado por el usuario)

No encaja en los módulos existentes: no es identidad, ni negocio, ni notificaciones. No expone
`contract` porque ningún otro módulo lo necesita. Sigue las capas habituales y tiene sus reglas de
depguard.

### Modelo (migración 00049)

`app_versions(app, platform, min_version, latest_version, store_url, updated_at, updated_by)`, con
clave `(app, platform)`:
- `app` ∈ `customer`, `specialist`; `platform` ∈ `android`, `ios`.
- Versiones `MAJOR.MINOR.PATCH` (cada parte 0–9999, sin ceros a la izquierda).
- `CHECK` numérico de que la mínima no supera la última (`1.10.0 > 1.9.0`).
- `store_url` https. El dominio oficial de cada tienda se valida en el dominio.
- **La tabla nace vacía**: sin fila no se bloquea nada.

### Cómo se bloquea

- Las apps envían `X-App-Name`, `X-App-Platform` y `X-App-Version` en cada petición.
- Un middleware, el último de la cadena (antes del router), responde **426 `UPGRADE_REQUIRED`** si
  la versión es menor que la mínima. El problema RFC 9457 lleva `minVersion`, `latestVersion` y
  `storeUrl`.
- Sin las tres cabeceras la petición pasa. Así pasan la web, los webhooks y las apps de antes de
  G-17, y desplegar esto no rompe nada.
- Con cabeceras presentes pero inválidas: 400 `INVALID_REQUEST` que nombra la cabecera.
- Siempre pasan: `/healthz`, `/readyz`, `/app`, `/media/*`, `GET /api/v1/app-versions` y
  `OPTIONS`.
- **Cambio respecto al plan:** el login no queda exento. Una app vieja no gana nada iniciando
  sesión, y la nueva envía su versión, así que entra normalmente.
- No se envía la cabecera `Upgrade` que RFC 9110 asocia al 426, porque no hay protocolo al que
  cambiar. El 426 se usa como lo pidió el frontend; las apps leen el `code`.

### Caché

- Las políticas se guardan en memoria **30 segundos**, para no consultar la base en cada
  petición.
- Un cambio hecho en el mismo proceso aplica de inmediato. QA y PROD tienen una sola API, así que
  en la práctica es inmediato.
- Si la base no responde, se siguen aplicando las últimas políticas leídas. Si nunca se leyeron, la
  petición pasa: un fallo de la base no debe bloquear todas las apps. La caída se ve en `/readyz` y
  en los logs.

### Registro de una versión

`PUT /api/v1/admin/app-versions/{app}/{platform}` (`PLATFORM_ADMIN`, auditado como
`admin.app_version_changed`):
- `required` vale `true` por defecto, como pidió el usuario: la mínima pasa a ser `latestVersion`.
  Con `false` la mínima se mantiene y la app solo muestra un aviso.
- Bajar la mínima o la última exige `allowDowngrade: true`; si no, 409 `VERSION_DOWNGRADE`. Sirve
  para deshacer un error.
- Una petición que no cambia nada no se escribe ni se audita.
- Concurrencia: la fila se bloquea (`FOR UPDATE`).

`GET /api/v1/app-versions?app=&platform=&version=` es público: la app lo consulta al abrir y
recibe `status` (`UP_TO_DATE`, `UPDATE_AVAILABLE`, `UPDATE_REQUIRED`).

## Consecuencias

- **Hay que registrar la versión solo cuando la tienda ya la tenga publicada.** Apple y Google
  tardan entre horas y días en revisar; si se registra antes, la gente queda bloqueada sin poder
  actualizar. La documentación del endpoint lo dice.
- Sin MFA (A1, fase 12), una cuenta de administrador robada podría fijar una mínima imposible y
  bloquear todas las apps. Se deshace en segundos con `allowDowngrade`, y es otra razón para hacer
  A1.
- Le toca al frontend:
  - enviar las cabeceras desde las apps;
  - la pantalla de bloqueo ante un 426 y al abrir;
  - el aviso de `UPDATE_AVAILABLE`;
  - la pantalla del administrador.
  
  Forzar las actualizaciones de EAS Update es solo del frontend.
- G-02 (registro de dispositivos para push) queda para otra tarea.
