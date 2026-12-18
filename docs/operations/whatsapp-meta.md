# Asistente de WhatsApp por la API oficial de Meta (BOT7, ADR-0041)

Guía de operación: variables y secretos, configuración en Meta, activación en QA y PROD,
rotación de secretos y diagnóstico. Evolution (`whatsapp-evolution.md`) sigue funcionando igual;
esta guía cubre solo lo que agrega Meta.

## 1. Piezas

| Pieza | Dónde | Para qué |
|---|---|---|
| App de Meta `booking-platform` (id `1198691366441065`) | developers.facebook.com, portafolio de Booka | Tech Provider aprobado (2026-12-18) y publicada |
| Token de sistema de Booka | Usuario del sistema en el Business Manager de Booka | Notificaciones y números de la cuenta de Booka (vinculados por el administrador) |
| Webhook único `/webhooks/whatsapp` | API | Recibe todo; reparte por `phone_number_id` (número de Booka → notificaciones, número de un negocio → asistente) |
| Embedded Signup (configuración `1995714888066649`) | Facebook Login for Business → Configuraciones | El dueño conecta su propio número desde el portal |
| Tokens de los negocios | Tabla `assistant_meta_credentials` (cifrados) | Enviar y vigilar los números que conectaron los dueños |

## 2. Variables

Todas van en el `.env` del servidor (`/opt/booking/qa/.env` o `/opt/booking/prod/.env`, permisos
`600`, dueño `deploy`). Nunca en Git, en GitHub ni en el chat. Editar con `nano` para que los
valores no queden en el historial de la consola.

| Variable | api | worker | Secreta | Valor |
|---|:-:|:-:|:-:|---|
| `ASSISTANT_ENABLED` | ✓ | ✓ | | `true` para encender el asistente |
| `ASSISTANT_PROVIDER` | ✓ | ✓ | | `evolution` (defecto) o `meta`: proveedor de los números **nuevos**. Cada canal recuerda el suyo |
| `ASSISTANT_ALLOWLIST` | ✓ | ✓ | | Fuera de PROD, obligatorio: únicos clientes (E.164, coma) que el asistente atiende |
| `WHATSAPP_ACCESS_TOKEN` | ✓ | ✓ | ✓ | Token permanente del usuario del sistema de Booka (§5) |
| `WHATSAPP_PHONE_NUMBER_ID` | ✓ | ✓ | | Número de Booka para notificaciones (id, no el teléfono) |
| `WHATSAPP_ALLOWLIST` | ✓ | ✓ | | Fuera de PROD, obligatorio con token |
| `WHATSAPP_APP_SECRET` | ✓ | | ✓ | Configuración de la app → Básica → Clave secreta. Verifica la firma del webhook y canjea el código del Embedded Signup |
| `WHATSAPP_WEBHOOK_VERIFY_TOKEN` | ✓ | | ✓ | 16–200 caracteres, generado en el servidor (`openssl rand -hex 24`) |
| `META_APP_ID` | ✓ | | | `1198691366441065` |
| `META_EMBEDDED_SIGNUP_CONFIG_ID` | ✓ | | | `1995714888066649` |
| `ASSISTANT_META_TOKEN_KEY` | ✓ | ✓ | ✓ | 32 bytes en base64, **la misma en api y worker**, distinta por ambiente (§3) |

Reglas que valida el arranque (si fallan, el proceso no arranca y dice qué falta, sin mostrar
valores):

- `META_APP_ID` y `META_EMBEDDED_SIGNUP_CONFIG_ID` van juntos, son numéricos y exigen
  `ASSISTANT_META_TOKEN_KEY` y `WHATSAPP_APP_SECRET`.
- `ASSISTANT_META_TOKEN_KEY` debe decodificar a 32 bytes exactos.
- `ASSISTANT_PROVIDER=meta` exige `WHATSAPP_ACCESS_TOKEN` y `WHATSAPP_PHONE_NUMBER_ID`; con el
  asistente encendido, el `api` (solo él) exige además `WHATSAPP_APP_SECRET`. El `worker` arranca
  sin el App Secret (2026-12-18: antes se le exigía y quedaba reiniciándose).

Los compose de dev, QA y PROD ya pasan estas variables (vacías por defecto). El `worker` no
recibe `META_APP_ID` ni el App Secret: solo vigila y envía con tokens ya guardados.

El botón "Conectar con WhatsApp" del portal solo aparece si se cumplen las tres cosas:
`ASSISTANT_PROVIDER=meta`, el app id y el config id definidos, y la clave definida.

## 3. La clave de los tokens (`ASSISTANT_META_TOKEN_KEY`)

- **Generarla en el propio servidor** y agregarla sin que pase por la pantalla:

  ```bash
  echo "ASSISTANT_META_TOKEN_KEY=$(openssl rand -base64 32)" >> /opt/booking/<amb>/.env
  ```

- Una por ambiente: la de QA nunca se usa en PROD.
- **Guardar una copia** en el gestor de contraseñas de Booka. Sin la clave, los tokens guardados
  no se pueden abrir: todos los negocios conectados por Embedded Signup tendrían que conectar de
  nuevo. Un respaldo de la base sin la clave no expone los tokens; por eso respaldo y clave se
  guardan por separado.
- Cada valor queda atado a su negocio: un token copiado a otra fila no se abre.
- **Rotación:** la columna `key_version` está prevista, pero el backend solo usa la versión 1. No
  hay todavía un comando para volver a cifrar con una clave nueva (P75). Si la clave se
  compromete:
  1. Poner una clave nueva y reiniciar `api` y `worker`.
  2. Pedir a los dueños con número de Meta propio que desvinculen y conecten de nuevo.
  3. Mientras no lo hagan, sus envíos fallan con `TOKEN_UNAVAILABLE` (se reintentan y quedan en
     el log). El monitor no los desconecta: registra `assistant meta token not opened`.

## 4. Configuración en Meta

Hecho el 2026-12-18 (verificado con la API de Meta):

- **Facebook Login for Business → Configuración:** activos el inicio de sesión del cliente OAuth,
  OAuth web, HTTPS obligatorio, OAuth de navegador integrado, modo estricto y SDK para
  JavaScript.
  - **URI de redireccionamiento:** `https://booka-app-qa.duckdns.org/` y
    `https://app.booka.com.co/`.
  - **Dominios del SDK:** los mismos dos.
  - Si el portal cambia de dominio, agregarlo en los dos campos. Si no, el Embedded Signup no
    devuelve el código.
- **Configuración "Booka WhatsApp Embedded Signup"** (`1995714888066649`): variante de registro
  insertado de WhatsApp, producto WhatsApp Cloud API (sin mensajes de marketing), token **sin
  vencimiento**, solo cuentas de WhatsApp, permisos `whatsapp_business_management` y
  `whatsapp_business_messaging`. No se puede editar: para cambiarla, crear otra y cambiar
  `META_EMBEDDED_SIGNUP_CONFIG_ID`.
- **Webhook** (caso de uso WhatsApp → Configuración):
  - URL: `https://booking-platform-col.duckdns.org/webhooks/whatsapp` (QA).
  - Campos: `messages` y `account_update`, entre otros.
  - Una app tiene **una sola URL de webhook**: ver P74 antes de encender PROD.

## 5. Token de sistema de Booka

1. Business Manager de Booka → Configuración del negocio → Usuarios del sistema → crear
   uno (rol administrador), o usar el existente.
2. Asignarle la app `booking-platform` y la cuenta de WhatsApp de Booka (control total).
3. Generar token: app `booking-platform`, vencimiento **Nunca**, permisos
   `whatsapp_business_messaging` y `whatsapp_business_management`.
4. Pegarlo con `nano` en `WHATSAPP_ACCESS_TOKEN` del servidor.

Los tokens temporales del panel de WhatsApp (24 h) sirven solo para pruebas locales.

## 6. Encender el asistente por Meta en un ambiente

Requiere la rama del bot desplegada en ese ambiente (un PR a `qa`, con autorización).

1. Variables de §2 en el `.env` (la clave con el comando de §3).
2. `cd /opt/booking/<amb> && docker compose --env-file .env -f <stack>/docker-compose.yml up -d api worker`.
3. Comprobar en el log de arranque de la `api` y del `worker`:

   ```bash
   docker logs <proyecto>-api-1 2>&1 | grep '"whatsapp assistant"' | tail -1
   ```

   Debe mostrar `"meta":true`, y en la api `"meta_signup":true` y `"provider":"meta"`. Verificar
   variables solo por nombre: `grep -E '^(META_|ASSISTANT_)' .env | cut -d= -f1`.
4. En el portal, un dueño de un negocio de prueba (con suscripción activa) ve "Conectar con
   WhatsApp" y conecta un número de la lista blanca.

### Números de la cuenta de Booka (vinculados por el administrador)

`PUT /api/v1/admin/businesses/{id}/assistant/meta-number` asocia un número que ya está en la
cuenta de Booka. **Nunca el número de notificaciones** (`WHATSAPP_PHONE_NUMBER_ID`): el webhook
deja sus mensajes en notificaciones (respuestas de los recordatorios) y el asistente no los
vería; la API lo rechaza con `BOOKA_NUMBER` (también en el Embedded Signup). Se necesitan dos
números: el de Booka para avisos y uno propio por negocio para su asistente. Para que lleguen sus mensajes, la app debe estar suscrita a esa cuenta **una
vez**. El Embedded Signup lo hace solo; para la cuenta de Booka se hace a mano:

```bash
# En el servidor; el token se lee del .env sin mostrarlo.
TOKEN=$(grep '^WHATSAPP_ACCESS_TOKEN=' /opt/booking/<amb>/.env | cut -d= -f2-)
curl -s -X POST -H "Authorization: Bearer $TOKEN" \
  "https://graph.facebook.com/v23.0/<WABA_ID>/subscribed_apps"   # → {"success":true}
unset TOKEN
```

## 7. Restablecer el App Secret

Se debe hacer ahora: el actual quedó expuesto en un chat. Hay que actualizarlo en todos lados
de inmediato, porque con el secreto viejo:

- el webhook rechaza los eventos (la firma no coincide);
- el canje del Embedded Signup falla.

1. Meta → Configuración de la app → Básica → Clave secreta → **Restablecer**.
2. Copiar la nueva y pegarla con `nano` en `WHATSAPP_APP_SECRET` de:
   - `/opt/booking/qa/.env` (QA la usa hoy para el webhook de notificaciones);
   - el `.env` local;
   - `/opt/booking/prod/.env` cuando PROD use Meta (hoy vacío).
3. `docker compose … up -d api` en QA.
4. Comprobar que los eventos llegan, por ejemplo con el estado de un mensaje de prueba. En el
   log de la API no deben aparecer rechazos de firma en `/webhooks/whatsapp`.

## 8. Diagnóstico

| Síntoma | Causa probable | Qué hacer |
|---|---|---|
| El portal no muestra "Conectar con WhatsApp" | `ASSISTANT_PROVIDER` no es `meta`, o falta app id, config id o clave | Revisar §2 y el log `meta_signup` |
| El Embedded Signup no devuelve código | Dominio del portal no registrado, o no es HTTPS | §4 |
| 400 `INVALID_CODE` | Código vencido (5 min) o usado | Abrir el flujo otra vez; el frontend envía el código al instante |
| 502 al conectar, log `assistant meta signup failed` con `step` | Meta falló en ese paso (`exchange`, `number`, `subscribe`, `register`); el campo `code` dice la clase | Si falla siempre en `exchange` (y no es `INVALID_CODE`), revisar el App Secret (§7) |
| No llegan mensajes de un número | La app no está suscrita a la cuenta (§6), número fuera de la lista blanca, o webhook apuntando a otro ambiente | `subscribed_apps`, `ASSISTANT_ALLOWLIST`, P74 |
| Canal `DISCONNECTED` solo | El dueño quitó a Booka en Meta o en la app WhatsApp Business, o Meta restringió el número | El dueño conecta de nuevo |
| Envíos con `TOKEN_UNAVAILABLE` | La clave cambió o la base no responde | §3 |
| La bandeja responde 409 `WINDOW_CLOSED` | Pasaron 24 h desde el último mensaje del cliente | Esperado con Meta (sin plantillas) |

## 9. Datos y bajas

- Desvincular (portal o API) borra el token y el PIN del negocio en la misma transacción y quita
  la suscripción de la app a su cuenta.
- Borrar un negocio borra sus credenciales (`ON DELETE CASCADE`).
- Nunca se registran tokens, PIN, App Secret ni teléfonos completos en logs.
