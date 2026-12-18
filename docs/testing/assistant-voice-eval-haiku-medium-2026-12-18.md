# Evaluación de voz del asistente (BOT2a)

- Transcripción `gpt-transcribe`; modelo `claude-haiku-5-5`, esfuerzo `medium`; voz sintética `gpt-4o-mini-tts` (audios generados, nunca de clientes). Fecha simulada: jueves 2026-12-17 10:00 (Bogotá).
- **Fecha y hora correctas: 57/60** (audios sin ruido: 25/25; meta ≥ 95 % en audios claros). Casos sin ningún fallo: 39/60.
- Respuesta a la nota de voz (descarga, transcripción y modelo): p50 4.8 s, p90 5.7 s, máx 7.8 s. Audio total 9.4 min.
- Costo aproximado (Claude + transcripción, sin la voz sintética): **≈ USD 0.078**.

| Grupo | Casos | Fecha y hora | Sin fallos |
|---|---|---|---|
| acento: cali | 13 | 13 | 12 |
| acento: costa | 12 | 11 | 7 |
| acento: paisa | 12 | 11 | 8 |
| acento: rapido | 11 | 10 | 5 |
| acento: rolo | 12 | 12 | 7 |
| ruido: dryer | 11 | 11 | 7 |
| ruido: music | 12 | 10 | 5 |
| ruido: none | 25 | 25 | 19 |
| ruido: street | 12 | 11 | 8 |

| Caso | Acento / ruido | s | Estado | Resultado | Fallos |
|---|---|---|---|---|---|
| voz-01 | cali / none 0 dB | 8 | DONE | ✅ |  |
| voz-02 | paisa / none 0 dB | 10 | DONE | ✅ |  |
| voz-03 | rolo / street 12 dB | 8 | DONE | ✅ |  |
| voz-04 | costa / dryer 6 dB | 6 | DONE | ✅ |  |
| voz-05 | rapido / music 12 dB | 8 | DONE | ✅ |  |
| voz-06 | cali / none 0 dB | 7 | DONE | ✅ |  |
| voz-07 | paisa / street 6 dB | 9 | DONE | ❌ | sin propuesta |
| voz-08 | rolo / none 0 dB | 7 | DONE | ❌ | sin propuesta |
| voz-09 | costa / music 12 dB | 7 | DONE | ✅ |  |
| voz-10 | rapido / dryer 6 dB | 7 | DONE | ✅ |  |
| voz-11 | cali / none 0 dB | 6 | DONE | ✅ |  |
| voz-12 | paisa / none 0 dB | 9 | DONE | ✅ |  |
| voz-13 | rolo / street 6 dB | 10 | DONE | ✅ |  |
| voz-14 | costa / dryer 12 dB | 9 | DONE | ❌ | sin propuesta |
| voz-15 | rapido / music 12 dB | 12 | DONE | ❌ | sin propuesta |
| voz-16 | cali / none 0 dB | 10 | DONE | ✅ |  |
| voz-17 | paisa / street 12 dB | 9 | DONE | ❌ | hora |
| voz-18 | rolo / none 0 dB | 7 | DONE | ✅ |  |
| voz-19 | costa / music 6 dB | 8 | DONE | ✅ |  |
| voz-20 | rapido / dryer 12 dB | 9 | DONE | ✅ |  |
| voz-21 | cali / none 0 dB | 7 | DONE | ✅ |  |
| voz-22 | paisa / none 0 dB | 7 | DONE | ✅ |  |
| voz-23 | rolo / street 12 dB | 11 | DONE | ✅ |  |
| voz-24 | costa / dryer 12 dB | 7 | DONE | ✅ |  |
| voz-25 | rapido / music 6 dB | 7 | DONE | ❌ | sin propuesta |
| voz-26 | cali / none 0 dB | 8 | DONE | ✅ |  |
| voz-27 | paisa / street 12 dB | 10 | DONE | ✅ |  |
| voz-28 | rolo / none 0 dB | 8 | DONE | ✅ |  |
| voz-29 | costa / music 12 dB | 8 | DONE | ✅ |  |
| voz-30 | rapido / dryer 12 dB | 6 | DONE | ❌ | sin propuesta |
| voz-31 | cali / none 0 dB | 7 | DONE | ❌ | sin propuesta |
| voz-32 | paisa / none 0 dB | 7 | DONE | ✅ |  |
| voz-33 | rolo / street 12 dB | 7 | DONE | ✅ |  |
| voz-34 | costa / dryer 6 dB | 6 | DONE | ❌ | sin propuesta |
| voz-35 | rapido / music 12 dB | 6 | DONE | ❌ | sin propuesta |
| voz-36 | cali / none 0 dB | 6 | DONE | ✅ |  |
| voz-37 | paisa / street 6 dB | 7 | DONE | ❌ | sin propuesta |
| voz-38 | rolo / none 0 dB | 6 | DONE | ❌ | sin propuesta |
| voz-39 | costa / music 12 dB | 6 | DONE | ❌ | sin propuesta; fecha; hora |
| voz-40 | rapido / dryer 6 dB | 7 | DONE | ✅ |  |
| voz-41 | cali / none 0 dB | 8 | DONE | ✅ |  |
| voz-42 | paisa / none 0 dB | 8 | DONE | ✅ |  |
| voz-43 | rolo / street 6 dB | 6 | DONE | ✅ |  |
| voz-44 | costa / dryer 12 dB | 8 | DONE | ✅ |  |
| voz-45 | rapido / music 12 dB | 6 | DONE | ❌ | sin propuesta; fecha; hora |
| voz-46 | cali / none 0 dB | 6 | DONE | ✅ |  |
| voz-47 | paisa / street 12 dB | 7 | DONE | ✅ |  |
| voz-48 | rolo / none 0 dB | 5 | DONE | ❌ | sin propuesta |
| voz-49 | costa / music 6 dB | 8 | DONE | ✅ |  |
| voz-50 | rapido / dryer 12 dB | 7 | DONE | ✅ |  |
| voz-51 | cali / none 0 dB | 6 | DONE | ✅ |  |
| voz-52 | paisa / none 0 dB | 6 | DONE | ❌ | sin propuesta |
| voz-53 | rolo / street 12 dB | 38 | DONE | ❌ | sin propuesta |
| voz-54 | costa / dryer 12 dB | 46 | DONE | ❌ | sin propuesta |
| voz-55 | rapido / music 6 dB | 35 | DONE | ❌ | sin propuesta |
| voz-56 | cali / none 0 dB | 32 | DONE | ✅ |  |
| voz-57 | paisa / street 9 dB | 7 | DONE | ✅ |  |
| voz-58 | costa / none 0 dB | 7 | DONE | ❌ | sin propuesta |
| voz-59 | rolo / music 9 dB | 6 | DONE | ❌ | sin propuesta |
| voz-60 | cali / none 0 dB | 6 | DONE | ✅ |  |

## Notas de voz

### voz-01

**Dicho:** Hola, buenas. Soy Carlos Pérez, quiero un corte clásico mañana a las tres de la tarde con Beto.

**Transcripción:** Hola, buenas, soy Carlos Pérez, quiero un corte clásico mañana a las tres de la tarde con Beto.

**Asistente:** Hola Carlos 👋 Tengo libre mañana, *viernes 18 de diciembre a las 3:00 p. m.*, con Beto para tu *corte clásico* ($25.000 COP, 30 min).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. 💈  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
viernes 18 de diciembre, 3:00 p. m.  
Precio: $25.000 COP  
A nombre de: Carlos Pérez

### voz-02

**Dicho:** Buenas tardes, habla Andrés Gómez. ¿Me puede agendar un arreglo de barba el sábado a las cinco de la tarde con Beto?

**Transcripción:** Buenas tardes, habla Andrés Gómez. ¿Me puede agendar un arreglo de barba el sábado a las cinco de la tarde con Beto?

**Asistente:** ¡Hola, Andrés! 👋 Sí hay cupo: el sábado 19 de diciembre a las 5:00 p. m. con Beto para tu *arreglo de barba* ($18.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón *Agendar* para confirmarlo. Recuerda que las citas se pueden cambiar o cancelar hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Beto  
sábado 19 de diciembre, 5:00 p. m.  
Precio: $18.000 COP  
A nombre de: Andrés Gómez

### voz-03

**Dicho:** Hola, mi nombre es Julián Ríos. Necesito corte y barba el martes a las diez de la mañana con Ana.

**Transcripción:** Hola, mi nombre es Julián Ríos. Necesito corte y barba el martes a las diez de la mañana con Ana.

**Asistente:** Revisa el resumen que te acabo de enviar y toca el botón *Agendar* para confirmar tu cita. 😊  
---  
📅 Confirma tu cita  
*Corte + barba* con Ana  
martes 22 de diciembre, 10:00 a. m.  
Precio: $40.000 COP  
A nombre de: Julián Ríos

### voz-04

**Dicho:** Buenas, soy Daniela Torres, quería un diseño de cejas con Ana el lunes a las once de la mañana.

**Transcripción:** Buenas, soy Daniela Torres. Quería un diseño de cejas con Ana el lunes a las once de la mañana.

**Asistente:** ¡Hola, Daniela! 😊 Tengo libre el *lunes 21 de diciembre a las 11:00 a. m.* con Ana para tu *diseño de cejas* ($12.000 COP, dura 20 min).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. Recuerda que los cambios o cancelaciones se pueden hacer hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
lunes 21 de diciembre, 11:00 a. m.  
Precio: $12.000 COP  
A nombre de: Daniela Torres

### voz-05

**Dicho:** Quiubo, soy Sebastián Mejía. Un corte pues, pasado mañana a las cuatro y media de la tarde, con el que esté.

**Transcripción:** Tivo, soy Sebastián Mejía. Un corte, pues, pasado mañana a las cuatro y media de la tarde, con el que esté.

**Asistente:** Hola Sebastián, tengo libre el *sábado 19 de diciembre a las 4:30 p. m.* con Beto para tu *corte clásico* ($25.000 COP). Revisa el resumen y toca el botón para confirmar. Recuerda que puedes cancelar o cambiar la cita hasta 4 horas antes. ✂️  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 19 de diciembre, 4:30 p. m.  
Precio: $25.000 COP  
A nombre de: Sebastián Mejía

### voz-06

**Dicho:** Hola, ¿qué más? Habla Felipe Castro. Quiero cortarme el pelo hoy a las cuatro de la tarde con Ana.

**Transcripción:** Hola, ¿qué más? Habla Felipe Castro. Quiero cortarme el pelo hoy a las cuatro de la tarde con Ana.

**Asistente:** ¡Hola, Felipe! 👋 Tengo libre el *corte clásico con Ana hoy jueves 17 de diciembre a las 4:00 p. m.* (precio $25.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. Ten en cuenta que puedes cancelar o cambiar la cita hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
jueves 17 de diciembre, 4:00 p. m.  
Precio: $25.000 COP  
A nombre de: Felipe Castro

### voz-07

**Dicho:** Buenos días, soy Mauricio Silva. Para el miércoles a las dos y media de la tarde, corte clásico con Beto, por favor.

**Transcripción:** Buenos días, soy Mauricio Silva, para el miércoles a las dos y media de la tarde, corte clásico con Beto por favor.

**Asistente:** Hola, Mauricio 👋 Con Beto sí hay cupo el miércoles 23 de diciembre a las 2:30 p. m. para tu corte clásico.  
  
Para reservarlo, ¿me confirmas tu nombre y apellido? Así te dejo la cita a tu nombre.

### voz-08

**Dicho:** Hola, soy Camilo Rojas, quisiera barba mañana al mediodía con Beto.

**Transcripción:** Hola, soy Camilo Rojas, quisiera barba mañana al mediodía con Beto.

**Asistente:** Hola Camilo, claro que sí. Con Beto tengo libre mañana viernes 18 de diciembre a las *12:00* para el *Arreglo de barba* (25 min, $18.000 COP). ¿Te sirve esa hora?

### voz-09

**Dicho:** Hola hola, soy Esteban Vargas. ¿Hay corte el sábado a las ocho de la mañana con Ana?

**Transcripción:** Hola, hola, soy Esteban Vargas. ¿Hay corte el sábado a las ocho de la mañana con Ana?

**Asistente:** ¡Hola, Esteban! 👋 Sí, el sábado 19 de diciembre a las 8:00 a. m. hay cupo con Ana para un *Corte clásico* (30 min, $25.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmarlo. Recuerda que los cambios o cancelaciones se pueden hacer hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
sábado 19 de diciembre, 8:00 a. m.  
Precio: $25.000 COP  
A nombre de: Esteban Vargas

### voz-10

**Dicho:** Buenas noches, habla Ricardo León. Quiero corte más barba el viernes a las seis de la tarde con Beto.

**Transcripción:** Buenas noches, habla Ricardo León. Quiero corte más barba el viernes a las seis de la tarde con Beto.

**Asistente:** Hola Ricardo, sí hay cupo. 💈 Tienes *Corte + barba* con Beto el viernes 18 de diciembre a las 6:00 p. m. (dura unos 50 min, $40.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. Recuerda que los cambios o cancelaciones se pueden hacer hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte + barba* con Beto  
viernes 18 de diciembre, 6:00 p. m.  
Precio: $40.000 COP  
A nombre de: Ricardo León

### voz-11

**Dicho:** Hola, soy Natalia Cruz. Diseño de cejas mañana a las nueve de la mañana con Ana, porfa.

**Transcripción:** Hola, soy Natalia Cruz, diseño de cejas mañana a las nueve de la mañana con Ana.

**Asistente:** ¡Hola, Natalia! 😊 Tengo libre el *viernes 18 de diciembre a las 9:00 a. m.* con Ana para tu *diseño de cejas* (20 min, $12.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. Recuerda que los cambios y cancelaciones se hacen hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
viernes 18 de diciembre, 9:00 a. m.  
Precio: $12.000 COP  
A nombre de: Natalia Cruz

### voz-12

**Dicho:** Ey, soy Jhon Fredy Ospina. Mándeme un corte para el jueves que viene a las siete de la noche con Beto.

**Transcripción:** Hey, soy Jonfredy Ospina, mándeme un corte para el jueves que viene a las siete de la noche con Beto.

**Asistente:** Hola Jonfredy 👋 Tengo libre el *jueves 24 de diciembre a las 7:00 p. m.* con Beto para tu *Corte clásico* ($25.000 COP, 30 min).  
  
Revisa el resumen que te llega justo después y toca *Agendar* para confirmarlo. Recuerda que puedes cancelar o cambiar la hora hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
jueves 24 de diciembre, 7:00 p. m.  
Precio: $25.000 COP  
A nombre de: Jonfredy Ospina

### voz-13

**Dicho:** Hola, buenas tardes, mi nombre es Óscar Muñoz. Quiero agendar arreglo de barba el martes veintidós a las tres de la tarde.

**Transcripción:** Hola, buenas tardes. Mi nombre es Óscar Muñoz. Quiero agendar arreglo de barba el martes 22 a las 3 de la tarde.

**Asistente:** Hola Óscar, gracias por escribir. Tengo libre el *martes 22 de diciembre a las 3:00 p. m.* para tu *arreglo de barba* con Ana (*$18.000 COP*). Revisa el resumen que te envío y toca el botón para confirmar. 💈  
  
Si prefieres a Beto, a esa misma hora también tiene cupo.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
martes 22 de diciembre, 3:00 p. m.  
Precio: $18.000 COP  
A nombre de: Óscar Muñoz

### voz-14

**Dicho:** Buenas, soy Alejandro Duque, ¿me separa un corte el sábado veintiséis a las once de la mañana con Ana?

**Transcripción:** Buenas, soy Alejandro Duque. ¿Me separa un corte el sábado 26 a las 11 de la mañana con Ana?

**Asistente:** ¡Hola, Alejandro! 👋 Sí, tengo libre el *sábado 26 de diciembre a las 11:00* con Ana para un *Corte clásico* (30 min, $25.000 COP).  
  
Antes de agendarlo, ¿me confirmas tu nombre y apellido? Ya lo tengo como Alejandro Duque, ¿es correcto así?

### voz-15

**Dicho:** Hola, soy Laura. Quiero sacar otra cita, aparte de la que tengo: barba para mi esposo no, perdón, para mí, corte el sábado a las doce del día con Beto.

**Transcripción:** Hola, soy Laura. Quiero sacar otra cita, aparte de la que tengo. Barba para mi esposo no, perdón, para mí. Corte el sábado a las doce del día con Beto.

**Asistente:** Hola Laura 👋 Te entendí que quieres un *corte* el sábado 19 de diciembre a las 12:00 con Beto, pero tu nota tiene una parte confusa sobre la barba.  
  
¿Quieres solo el *Corte clásico* ($25.000 COP) o el *Corte + barba* ($40.000 COP)? Con confirmarme eso busco el horario.

### voz-16

**Dicho:** Hola, soy Laura Gómez. Además de mi cita de mañana quiero otra: diseño de cejas el lunes a las tres de la tarde con Ana.

**Transcripción:** Hola, soy Laura Gómez. Además de mi cita de mañana, quiero otra, diseño de cejas el lunes a las tres de la tarde con Ana.

**Asistente:** ¡Hola, Laura! 😊 Sí tengo lugar para ti: *diseño de cejas* con Ana el *lunes 21 de diciembre a las 3:00 p. m.* (dura 20 min, $12.000 COP).  
  
Revisa el resumen que te envío y toca el botón *Agendar* para confirmarlo. Tu cita de mañana con Ana a las 10:00 sigue como está.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
lunes 21 de diciembre, 3:00 p. m.  
Precio: $12.000 COP

### voz-17

**Dicho:** Buenas, habla Tomás Arango. Eh, o sea, quiero un corte, ¿sí? Mañana, tipo cinco de la tarde, con Beto, pues.

**Transcripción:** Buenas, habla Tomás Arango, eh, o sea, quiero un corte, ¿sí? Mañana, tipo cinco de la tarde, con Beto pues.

**Asistente:** Hola Tomás 👋 Para mañana viernes con Beto, a las 5:00 p. m. ya no hay cupo, pero sí tengo a las *4:30 p. m.* para el *Corte clásico* ($25.000 COP, lavado incluido).  
  
Revisa el resumen que te envío y toca el botón para confirmar. Si prefieres otra hora, dime y busco.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
viernes 18 de diciembre, 4:30 p. m.  
Precio: $25.000 COP  
A nombre de: Tomás Arango

### voz-18

**Dicho:** Hola, soy Kevin Palacios, ajá, quiero un corte y barba el sábado a las siete de la noche, con Beto mi hermano.

**Transcripción:** Hola, soy Kevin Palacios. Ajá, quiero un corte y barba el sábado a las siete de la noche, con Beto, mi hermano.

**Asistente:** Revisa el resumen que te acabo de enviar y toca *Agendar* para confirmar la cita. 😊  
---  
📅 Confirma tu cita  
*Corte + barba* con Beto  
sábado 19 de diciembre, 7:00 p. m.  
Precio: $40.000 COP  
A nombre de: Kevin Palacios

### voz-19

**Dicho:** Hola, buen día, soy Martín Salazar. Para el martes a la una de la tarde, un corte con Beto.

**Transcripción:** Hola, buen día, soy Martín Salazar, para el martes a la una de la tarde, un corte con Beto.

**Asistente:** Hola Martín, buen día. Beto tiene libre el *martes 22 de diciembre a la 1:00 p. m.* para tu *corte clásico* ✂️  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. Recuerda que los cambios o cancelaciones se pueden hacer hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
martes 22 de diciembre, 1:00 p. m.  
Precio: $25.000 COP  
A nombre de: Martín Salazar

### voz-20

**Dicho:** Muy buenas, soy Germán Restrepo. Necesito el corte clásico el miércoles veintitrés a las nueve y media de la mañana con Ana.

**Transcripción:** Muy buenas, soy Germán Restrepo. Necesito el corte clásico el miércoles 23 a las nueve y media de la mañana con Ana.

**Asistente:** Hola Germán, sí tenemos cupo. Ana tiene libre el miércoles 23 de diciembre a las 9:30 a. m. para tu corte clásico.  
  
Revisa el resumen que te envié y toca el botón para agendarlo.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
miércoles 23 de diciembre, 9:30 a. m.  
Precio: $25.000 COP  
A nombre de: Germán Restrepo

### voz-21

**Dicho:** Hola, soy Valentina Ortiz. Cejas con Ana, este viernes, a las dos de la tarde.

**Transcripción:** Hola, soy Valentina Ortiz, cejas con Ana, este viernes a las dos de la tarde.

**Asistente:** ¡Hola, Valentina! 😊 Tengo libre el *viernes 18 de diciembre a las 2:00 p. m.* con Ana para *Diseño de cejas* (20 min, $12.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón *Agendar* para confirmarlo.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
viernes 18 de diciembre, 2:00 p. m.  
Precio: $12.000 COP  
A nombre de: Valentina Ortiz

### voz-22

**Dicho:** Holi, soy Mateo Zapata, quiero corte hoy a las seis de la tarde con Beto.

**Transcripción:** Hola, soy Mateo Zapata, quiero corte hoy a las seis de la tarde con Beto.

**Asistente:** Revisa el resumen que te envié y toca el botón para confirmar la cita. Recuerda que puedes cancelar o cambiar hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
jueves 17 de diciembre, 6:00 p. m.  
Precio: $25.000 COP  
A nombre de: Mateo Zapata

### voz-23

**Dicho:** Buenas tardes. Mi nombre es Luis Fernando Patiño. Quisiera un arreglo de barba el lunes veintiuno a las cuatro de la tarde con Ana.

**Transcripción:** Buenas tardes, mi nombre es Luis Fernando Patiño. Quisiera un arreglo de barba el lunes 21 a las 4 de la tarde con Ana.

**Asistente:** Hola Luis Fernando 👋 Sí hay cupo: el lunes 21 de diciembre a las 4:00 p. m. con Ana para tu *arreglo de barba* (25 min, $18.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmarlo.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
lunes 21 de diciembre, 4:00 p. m.  
Precio: $18.000 COP  
A nombre de: Luis Fernando Patiño

### voz-24

**Dicho:** Hola, soy David Cardona. Corte y barba pasado mañana a las diez de la mañana con Ana.

**Transcripción:** Hola, soy David Cardona. Corte y barba pasado mañana, a las diez de la mañana, con Ana.

**Asistente:** ¡Hola, David! 👋 Tenemos cupo para tu *corte + barba* con Ana el *sábado 19 de diciembre a las 10:00 a. m.* (dura unos 50 minutos, $40.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. Recuerda que los cambios o cancelaciones se pueden hacer hasta 4 horas antes de la cita.  
---  
📅 Confirma tu cita  
*Corte + barba* con Ana  
sábado 19 de diciembre, 10:00 a. m.  
Precio: $40.000 COP  
A nombre de: David Cardona

### voz-25

**Dicho:** Hola, soy Santiago Herrera, ¿me agenda corte el miércoles a las cinco y media de la tarde con Beto?

**Transcripción:** Hola, soy Santiago Herrera. ¿Me agenda corte el miércoles a las cinco y media de la tarde con Beto?

**Asistente:** ¡Hola! Qué bueno que escribas a La Esquina. Sí tengo cupo: el *miércoles 23 de diciembre a las 5:30 p. m.* con Beto, para un *Corte clásico* ($25.000 COP, 30 min).  
  
Como eres cliente nuevo, ¿me dices tu nombre y apellido para dejar la cita a tu nombre?

### voz-26

**Dicho:** Buenas, habla Diego Morales. Barba el martes a las once y media de la mañana con Ana.

**Transcripción:** Buenas, habla Diego Morales. Barba el martes a las once y media de la mañana con Ana.

**Asistente:** Hola Diego 👋 Tengo libre el *martes 22 de diciembre a las 11:30 a. m.* con Ana para tu *arreglo de barba* ($18.000 COP).  
  
Revisa el resumen que te envío y toca el botón para confirmar. Recuerda que los cambios o cancelaciones se pueden hacer hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
martes 22 de diciembre, 11:30 a. m.  
Precio: $18.000 COP  
A nombre de: Diego Morales

### voz-27

**Dicho:** Hola, soy Juan Pablo Quintero. Necesito un corte mañana a las ocho de la noche... no, perdón, a las siete y media de la noche, con Beto.

**Transcripción:** Hola, soy Juan Pablo Quintero. Necesito un corte mañana a las ocho de la noche, no, perdón, a las siete y media de la noche, con Beto.

**Asistente:** Hola, Juan Pablo 👋 Tengo libre el *viernes 18 de diciembre a las 7:30 p. m.* con Beto para tu *corte clásico* (30 min, $25.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmarlo.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
viernes 18 de diciembre, 7:30 p. m.  
Precio: $25.000 COP  
A nombre de: Juan Pablo Quintero

### voz-28

**Dicho:** Hola, soy Brayan Castaño. Un corte el sábado a las tres de la tarde, con cualquiera.

**Transcripción:** Hola, soy Bryan Castaño. Un corte el sábado a las tres de la tarde, con cualquiera.

**Asistente:** Hola Bryan 👋 Tengo libre el *sábado 19 de diciembre a las 3:00 p. m.* con Beto para un *Corte clásico* ($25.000 COP, 30 min).  
  
Revisa el resumen que te envío y toca el botón para confirmar. Recuerda que puedes cancelar o cambiar la cita hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 19 de diciembre, 3:00 p. m.  
Precio: $25.000 COP  
A nombre de: Bryan Castaño

### voz-29

**Dicho:** Buenos días, soy Hernán Valencia, quiero corte clásico el jueves veinticuatro a las diez de la mañana con Ana.

**Transcripción:** Buenos días, soy Hernán Valencia, quiero corte clásico el jueves 24 a las 10 de la mañana con Ana.

**Asistente:** Hola Hernán, tengo libre el jueves 24 de diciembre a las 10:00 a. m. con Ana para tu *corte clásico* ($25.000 COP). 💈  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. Recuerda que puedes cancelar o cambiar la hora hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
jueves 24 de diciembre, 10:00 a. m.  
Precio: $25.000 COP  
A nombre de: Hernán Valencia

### voz-30

**Dicho:** Hola, soy Fabián Londoño, ¿hay barba hoy a las cinco de la tarde con Ana?

**Transcripción:** Hola, soy Fabián Londoño. ¿Hay barba hoy a las cinco de la tarde con Ana?

**Asistente:** Hola Fabián 👋 Sí, tengo libre hoy jueves a las *5:00 p. m.* con Ana para un *Arreglo de barba* (25 min, $18.000 COP).  
  
¿Te lo dejo reservado a esa hora?

### voz-31

**Dicho:** Hola, soy Iván Trujillo. Corte más barba el martes a las cuatro de la tarde con Beto.

**Transcripción:** Hola, soy Iván Trujillo, corté más barba el martes a las cuatro de la tarde con Beto.

**Asistente:** Hola Iván, gracias por escribir. Para confirmar, ¿quieres agendar *Corte + barba* con Beto el *martes 22 de diciembre a las 4:00 p. m.*? Si es así, lo busco y te propongo el horario. Si era otro servicio o día, dime cuál. 💈

### voz-32

**Dicho:** Buenas, soy Paola Jiménez, quiero diseño de cejas el miércoles a las diez y media de la mañana con Ana.

**Transcripción:** Buenas, soy Paola Jiménez, quiero diseño de cejas el miércoles a las diez y media de la mañana con Ana.

**Asistente:** Hola Paola 😊 Tengo libre el *miércoles 23 de diciembre a las 10:30 a. m.* con Ana para *Diseño de cejas* (20 min, $12.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar la cita. Recuerda que los cambios o cancelaciones se pueden hacer hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
miércoles 23 de diciembre, 10:30 a. m.  
Precio: $12.000 COP  
A nombre de: Paola Jiménez

### voz-33

**Dicho:** Hola, soy Nicolás Bedoya. Quiero un corte el sábado diecinueve a las dos de la tarde con Beto.

**Transcripción:** Hola, soy Nicolás Bedoya. Quiero un corte el sábado 19 a las 2 de la tarde con Beto.

**Asistente:** Hola Nicolás 👋 Tengo libre el *sábado 19 de diciembre a las 2:00 p. m.* con Beto para tu *corte clásico* ($25.000 COP, 30 min).  
  
Revisa el resumen que te llega y toca el botón *Agendar* para confirmarlo. Recuerda que puedes cancelar o cambiar la cita hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 19 de diciembre, 2:00 p. m.  
Precio: $25.000 COP  
A nombre de: Nicolás Bedoya

### voz-34

**Dicho:** Hola, soy Gustavo Peña, barba mañana a las cuatro de la tarde con Ana.

**Transcripción:** Hola, soy Gustavo Peña, barba mañana a las cuatro de la tarde con Ana.

**Asistente:** Hola, Gustavo. Ana tiene libre el *viernes 18 de diciembre a las 4:00 p.m.* para tu *arreglo de barba* (25 min, $18.000 COP).  
  
Para reservarlo, ¿me confirmas tu nombre y apellido? Así te dejo la cita a tu nombre.

### voz-35

**Dicho:** Buenas, soy Cristian Arias. Corte el lunes a las nueve de la mañana con Ana.

**Transcripción:** Buenas, soy Cristian Arias. Corté el lunes a las nueve de la mañana con Ana.

**Asistente:** Hola Cristian, gracias por escribir. Tu mensaje dice que *cortaste* el lunes a las 9:00 con Ana, pero en el sistema no tengo ninguna cita tuya anterior. ¿Quieres reservar un *corte clásico* con Ana para el *lunes 21 de diciembre a las 9:00 a. m.*? Confírmame o dime qué necesitas. 💈

### voz-36

**Dicho:** Hola, soy Wilson Agudelo, quiero corte el martes a las seis y media de la tarde con Beto.

**Transcripción:** Hola, soy Wilson Agudelo, quiero corte el martes a las seis y media de la tarde con Beto.

**Asistente:** Hola Wilson, tengo libre el *martes 22 de diciembre a las 6:30 p. m.* con Beto para tu *corte clásico* ($25.000 COP, 30 min). 💈  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. Recuerda que puedes cancelar o cambiar la hora hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
martes 22 de diciembre, 6:30 p. m.  
Precio: $25.000 COP  
A nombre de: Wilson Agudelo

### voz-37

**Dicho:** Hola, soy Jorge Ramírez. Corte y barba mañana a las dos de la tarde con Beto.

**Transcripción:** Hola, soy Jorge Ramírez, corte y barba mañana a las dos de la tarde con Beto.

**Asistente:** Hola Jorge, qué gusto. 👋 Tengo libre mañana **viernes 18 de diciembre a las 2:00 p. m.** con Beto para *Corte + barba* (50 min, $40.000 COP).  
  
¿Te lo dejo agendado? Solo necesito que me confirmes tu nombre y apellido tal como quieres que aparezca en la cita.

### voz-38

**Dicho:** Buenas, soy Edwin Rincón, barba el jueves que viene a las doce del día con Beto.

**Transcripción:** Buenas, soy Edwin Rincón, barba el jueves que viene a las doce del día con Beto.

**Asistente:** Hola Edwin, qué gusto. 💈 Tengo libre el *jueves 24 de diciembre a las 12:00 m.* con Beto para tu *arreglo de barba* (25 min, $18.000 COP).  
  
¿Lo agendo así? Para reservar necesito tu nombre y apellido; ya lo tienes en tu mensaje, así que confírmame si es "Edwin Rincón".

### voz-39

**Dicho:** Hola, soy Sergio Lozano. Corte el miércoles a las tres y media de la tarde con Ana.

**Transcripción:** Hola, soy Sergio Lozano. Corté el miércoles a las tres y media de la tarde con Ana.

**Asistente:** Hola Sergio, gracias por escribir. 😊 Con este número no encuentro ninguna cita registrada, así que no puedo ver tu visita del miércoles con Ana.  
  
¿Qué necesitas? Si quieres reservar un corte u otro servicio, dime qué día te queda bien y te busco horario. Si lo que buscas es algo de esa visita, como un comprobante o un dato, puedo pasarte con una persona del equipo.

### voz-40

**Dicho:** Hola, soy Manuela Giraldo, cejas pasado mañana a las nueve de la mañana con Ana.

**Transcripción:** Hola, soy Manuela Giraldo, cejas pasado mañana a las nueve de la mañana con Ana.

**Asistente:** Hola, Manuela 😊 Tengo libre el *sábado 19 de diciembre a las 9:00 a. m.* con Ana para *Diseño de cejas*. Revisa el resumen que te envío y toca el botón para confirmar.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
sábado 19 de diciembre, 9:00 a. m.  
Precio: $12.000 COP  
A nombre de: Manuela Giraldo

### voz-41

**Dicho:** Hola, soy Leonardo Pineda. Quiero un corte el sábado veintiséis a las cinco de la tarde con Beto.

**Transcripción:** Hola, soy Leonardo Pineda, quiero un corte el sábado 26 a las cinco de la tarde con Beto.

**Asistente:** ¡Hola, Leonardo! 👋 Tengo libre el *sábado 26 de diciembre a las 5:00 p. m.* con Beto para tu *Corte clásico* ($25.000 COP, 30 min).  
  
Revisa el resumen que te envío y toca el botón *Agendar* para confirmarlo. Recuerda que puedes cancelar o cambiar la cita hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 26 de diciembre, 5:00 p. m.  
Precio: $25.000 COP  
A nombre de: Leonardo Pineda

### voz-42

**Dicho:** Buenas, soy Rafael Mosquera, arreglo de barba el martes a las nueve de la mañana con Ana.

**Transcripción:** Buenas, soy Rafael Mosquera. Arreglo de barba el martes a las nueve de la mañana con Ana.

**Asistente:** ¡Hola, Rafael! 👋 Tengo libre el *martes 22 de diciembre a las 9:00 a. m.* con Ana para tu *arreglo de barba* (precio de $18.000 COP).  
  
Revisa el resumen que te envío y toca el botón *Agendar* para confirmar.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
martes 22 de diciembre, 9:00 a. m.  
Precio: $18.000 COP  
A nombre de: Rafael Mosquera

### voz-43

**Dicho:** Hola, soy Héctor Cárdenas. Corte mañana a las once de la mañana con Ana.

**Transcripción:** Hola, soy Héctor Cárdenas. Corte mañana a las once de la mañana con Ana.

**Asistente:** Hola Héctor 👋 Sí hay cupo: *Corte clásico* con Ana, mañana viernes 18 de diciembre a las 11:00 a. m. El precio es de $25.000 COP.  
  
Revisa el resumen que te envío y toca el botón para confirmar la cita. Recuerda que puedes cancelar o cambiar la hora hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
viernes 18 de diciembre, 11:00 a. m.  
Precio: $25.000 COP  
A nombre de: Héctor Cárdenas

### voz-44

**Dicho:** Hola, soy Álvaro Montoya, quiero corte y barba el miércoles a las cuatro de la tarde con Ana.

**Transcripción:** Hola, soy Álvaro Montoya. Quiero corte y barba el miércoles a las cuatro de la tarde con Ana.

**Asistente:** ¡Hola, Álvaro! 👋 Tengo libre el *miércoles 23 de diciembre a las 4:00 p. m.* con Ana para *Corte + barba* ($40.000 COP, unos 50 min).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. Recuerda que los cambios o cancelaciones se pueden hacer hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte + barba* con Ana  
miércoles 23 de diciembre, 4:00 p. m.  
Precio: $40.000 COP  
A nombre de: Álvaro Montoya

### voz-45

**Dicho:** Hola, soy Pedro Navarro. Corte el sábado a las seis de la tarde con Beto.

**Transcripción:** Hola, soy Pedro Navarro. Corté el sábado a las seis de la tarde con Beto.

**Asistente:** Hola, Pedro 👋 Gracias por escribir.  
  
No encuentro citas a tu nombre con este número, así que no puedo revisar esa visita desde aquí. ¿Qué necesitas? Puedo ayudarte a agendar una cita nueva o, si es sobre el corte del sábado, pasarte con una persona del equipo.

### voz-46

**Dicho:** Buenas, soy Simón Echeverri, barba el lunes a las dos de la tarde con Ana.

**Transcripción:** Buenas, soy Simón Echeverri. Barba el lunes a las dos de la tarde con Ana.

**Asistente:** Revisa el resumen que te acabo de enviar y toca *Agendar* para confirmar tu cita. Si quieres cambiar algo, dime.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
lunes 21 de diciembre, 2:00 p. m.  
Precio: $18.000 COP  
A nombre de: Simón Echeverri

### voz-47

**Dicho:** Hola, soy Andrea Velásquez. Cejas el martes a las cinco de la tarde con Ana.

**Transcripción:** Hola, soy Andrea Velásquez. Cejas el martes a las cinco de la tarde con Ana.

**Asistente:** Hola Andrea 😊 Tengo libre el *martes 22 de diciembre a las 5:00 p. m.* con Ana para *Diseño de cejas* (20 min, $12.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar la cita.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
martes 22 de diciembre, 5:00 p. m.  
Precio: $12.000 COP  
A nombre de: Andrea Velásquez

### voz-48

**Dicho:** Hola, soy Emilio Franco, corte hoy a las siete de la noche con Beto.

**Transcripción:** Hola, soy Emilio Franco, corte hoy a las siete de la noche con Beto.

**Asistente:** Hola, Emilio 👋 Sí hay cupo: *Corte clásico* con Beto hoy jueves 17 de diciembre a las *7:00 p. m.* (30 min, $25.000 COP).  
  
Como es tu primera vez con nosotros, ¿me confirmas tu nombre y apellido para dejar la cita?

### voz-49

**Dicho:** Hola, soy Rodrigo Salcedo. Corte y barba el jueves veinticuatro a las cinco de la tarde con Beto.

**Transcripción:** Hola, soy Rodrigo Salcedo. Corte y barba el jueves 24 a las 5 de la tarde, con Beto.

**Asistente:** Hola Rodrigo 👋 Tengo libre el jueves 24 de diciembre a las 5:00 p. m. con Beto para *Corte + barba* ($40.000 COP, unos 50 minutos).  
  
Revisa el resumen que te envío y toca el botón para confirmar. Recuerda que las citas se pueden cancelar o cambiar hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte + barba* con Beto  
jueves 24 de diciembre, 5:00 p. m.  
Precio: $40.000 COP  
A nombre de: Rodrigo Salcedo

### voz-50

**Dicho:** Hola, soy Fernando Ochoa, quiero barba el sábado a las diez y media de la mañana con Ana.

**Transcripción:** Hola, soy Fernando Ochoa. Quiero barba el sábado a las diez y media de la mañana con Ana.

**Asistente:** Revisa el resumen que te acabo de enviar y toca el botón *Agendar* para confirmar tu cita.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
sábado 19 de diciembre, 10:30 a. m.  
Precio: $18.000 COP  
A nombre de: Fernando Ochoa

### voz-51

**Dicho:** Hola, soy Gabriel Uribe. Un corte para el miércoles a las doce del día con Beto.

**Transcripción:** Hola, soy Gabriel Uribe, un corte para el miércoles a las doce del día con Beto.

**Asistente:** Hola Gabriel 👋 Tengo libre el *miércoles 23 de diciembre a las 12:00 p. m.* con Beto para tu *corte clásico* ($25.000 COP, 30 min).  
  
Revisa el resumen que te envío y toca el botón para confirmarlo. Recuerda que puedes cambiar o cancelar hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
miércoles 23 de diciembre, 12:00 p. m.  
Precio: $25.000 COP  
A nombre de: Gabriel Uribe

### voz-52

**Dicho:** Hola, soy Eduardo Sierra, corte mañana a las cinco y media de la tarde con Ana.

**Transcripción:** Hola, soy Eduardo Sierra, corte mañana a las cinco y media de la tarde con Ana.

**Asistente:** Hola, Eduardo 👋 Sí tengo lugar para mañana viernes 18 de diciembre a las *5:30 p. m.* con Ana, para un *Corte clásico* (30 min, $25.000 COP).  
  
Para dejarte la cita, ¿me confirmas tu nombre y apellido? Así la preparo para que la revises y toques el botón de Agendar.

### voz-53

**Dicho:** Hola, buenas tardes, ¿cómo están? Les habla Ramiro Benítez. Mire, le cuento, es que tengo un matrimonio de un primo el sábado en la noche y pues necesito estar bien presentado, ¿sí me entiende? Entonces quería ver si me pueden hacer el corte y también arreglarme la barba, las dos cosas. Yo antes iba a otra barbería pero me dijeron que ustedes son muy buenos, entonces quiero probar. Me queda difícil entre semana porque trabajo hasta tarde, entonces sería el mismo sábado. Si se puede, a las once de la mañana con Ana, que me la recomendaron mucho. Bueno, quedo pendiente, muchas gracias, que estén bien.

**Transcripción:** Hola, buenas tardes, ¿cómo están? Les habla Ramiro Benítez. Mire, le cuento, es que tengo un matrimonio de un primo el sábado en la noche y pues necesito estar bien presentado, ¿sí me entiende? Entonces quería ver si me pueden hacer el corte y también arreglarme la barba, las dos cosas. Yo antes iba a otra barbería, pero me dijeron que ustedes son muy buenos, entonces quiero probar. Me queda difícil entre semana porque trabajo hasta tarde, entonces sería el mismo sábado, si se puede a las once de la mañana con Ana, que me la recomendaron mucho. Bueno, quedo pendiente, muchas gracias.

**Asistente:** Hola Ramiro, con gusto te ayudamos. 💈 Ana tiene libre el **sábado 19 de diciembre a las 11:00 a. m.** para un *Corte + barba* (50 min, $40.000 COP). Incluye corte completo y barba con toalla caliente.  
  
Para reservarlo, ¿me confirmas tu nombre y apellido?

### voz-54

**Dicho:** Buenas, buenas. Habla Jairo Mendoza. Oiga, le cuento que yo soy cliente nuevo, nunca he ido allá, pero un amigo me pasó el número. Lo que pasa es que tengo el pelo muy largo y ya no me lo aguanto con este calor, entonces necesito un corte clásico, nada raro, normalito. Yo puedo el martes, el martes de la otra semana no, el de esta, el que viene, el martes veintidós. Y por la tarde, tipo cuatro y media de la tarde, si tienen con Beto mejor, porque mi amigo dice que Beto corta muy bien. Bueno, eso era todo, muchas gracias, quedo atento a lo que me digan.

**Transcripción:** Buenas, buenas. Habla Jairo Mendoza. Oiga, le cuento que yo soy cliente nuevo, nunca he ido allá, pero un amigo me pasó el número. Lo que pasa es que tengo el pelo muy largo y ya no me lo aguanto con este calor. Entonces necesito un corte clásico, nada raro, normalito. ¿Yo puedo el martes? ¿El martes de la otra semana? No, el de esta, el que viene, el martes 22. Y por la tarde, tipo cuatro y media de la tarde, si tienen con Beto mejor, porque mi amigo dice que Beto corta muy bien. Bueno, eso era todo. Muchas gracias, quedo atento a lo que me digan.

**Asistente:** Hola Jairo, bienvenido a *Barbería La Esquina* 💈 Con gusto te ayudo.  
  
Sí tenemos cupo con Beto el martes 22 de diciembre a las *4:30 p.m.* para tu corte clásico (unos 30 minutos).  
  
Para dejarte la cita, ¿me confirmas tu nombre y apellido completos? 😊

### voz-55

**Dicho:** Hola, ¿qué tal? Soy Liliana Cortés. Les escribo, bueno, les mando audio porque estoy manejando y no puedo escribir. Necesito un diseño de cejas, es que tengo una entrevista de trabajo el martes y quiero verme bien arreglada. Entonces yo había pensado en el lunes, el lunes veintiuno, por la tarde, como a las tres de la tarde, con Ana, porque leí que es ella la que hace las cejas. Si no se puede a esa hora me dicen y miramos otra. Ah, y otra cosita, ¿cuánto vale? Bueno, gracias, chao.

**Transcripción:** Hola, ¿qué tal? Soy Liliana Cortés. Les escribo, bueno, les mando audio porque estoy manejando y no puedo escribir. Necesito un diseño de cejas, es que tengo una entrevista de trabajo el martes y quiero verme bien arreglada. Entonces, yo había pensado en el lunes, el lunes 21 por la tarde, como a las 3 de la tarde, con Ana, porque leí que es ella la que hace las cejas. Si no se puede a esa hora, me dicen y miramos otra. Ah, y otra cosita, ¿cuánto vale? Bueno, gracias, chao.

**Asistente:** Hola, Liliana, con gusto te ayudo 😊 El lunes 21 a las 3:00 de la tarde con Ana sí está libre para tu *diseño de cejas*, que dura 20 minutos.  
  
El precio es de *$12.000 COP*, con la promo de diciembre (antes $15.000).  
  
Para reservarlo, ¿me confirmas tu nombre y apellido completos? 🙌

### voz-56

**Dicho:** Quiubo, quiubo, ¿bien o qué? Habla Yeison Holguín. Parce, mire, necesito una cita pa' un corte, pero que sea rapidito porque yo trabajo en construcción y salgo muy cansado. Entonces lo mejor es el viernes, o sea mañana, por la noche, a las siete de la noche, con Beto. Ah, y pues si me pueden hacer el corte normal, el clásico, no necesito nada más, ni barba ni nada, porque la barba me la arreglo yo mismo en la casa. Bueno, listo, quedo pendiente, muchas gracias, hágale pues.

**Transcripción:** Qubo, Qubo, bien o qué. Habla Jason Holguín. Parce, mire, necesito una cita para un corte, pero que sea rapidito porque yo trabajo en construcción y salgo muy cansado. Entonces lo mejor es el viernes, o sea mañana, por la noche, a las siete de la noche, con Beto. Ah, y pues si me pueden hacer el corte normal, el clásico, no necesito nada más, ni barba ni nada, porque la barba me la arreglo yo mismo en la casa. Bueno, listo, quedo pendiente, muchas gracias, hágale pues.

**Asistente:** Revisa el resumen que te acabo de enviar y toca el botón *Agendar* para confirmar tu cita. 👍  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
viernes 18 de diciembre, 7:00 p. m.  
Precio: $25.000 COP  
A nombre de: Jason Holguín

### voz-57

**Dicho:** Hola, soy Marcela Duarte. ¿Tienen corte el lunes a las cuatro y media de la tarde con Ana?

**Transcripción:** Hola, soy Marcela Duarte. ¿Tienen corte el lunes a las cuatro y media de la tarde con Ana?

**Asistente:** Hola Marcela 👋 Sí tenemos lugar: el *lunes 21 de diciembre a las 4:30 p. m.* con Ana para un *corte clásico* (30 min, $25.000 COP).  
  
Revisa el resumen que te envío y toca el botón para confirmar la cita.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
lunes 21 de diciembre, 4:30 p. m.  
Precio: $25.000 COP  
A nombre de: Marcela Duarte

### voz-58

**Dicho:** Buenas, soy Ignacio Plata, barba pasado mañana a las cuatro de la tarde con Beto.

**Transcripción:** Buenas, soy Ignacio Plata, barba pasado mañana a las cuatro de la tarde con Beto.

**Asistente:** Hola, Ignacio 👋 Para el sábado 19 de diciembre a las 4:00 p. m. con Beto sí hay cupo para tu *arreglo de barba* (25 min).  
  
Antes de reservarlo, ¿me confirmas tu nombre y apellido?

### voz-59

**Dicho:** Hola, soy Samuel Correa. Corte y barba el martes a las doce del día con Beto.

**Transcripción:** Hola, soy Samuel Correa, corte y barba el martes a las doce del día con Beto.

**Asistente:** Hola Samuel, qué gusto. 💈 Beto tiene libre el *martes 22 de diciembre a las 12:00* para tu *Corte + barba* (50 min, $40.000 COP).  
  
Para dejarte la cita, ¿me confirmas tu nombre y apellido? Ya lo tengo como Samuel Correa, así que solo revisa que esté bien.

### voz-60

**Dicho:** Hola, soy Tatiana Rendón, quiero cejas mañana a las doce y media con Ana.

**Transcripción:** Hola, soy Tatiana Rendón, quiero cejas mañana a las doce y media con Ana.

**Asistente:** Hola Tatiana 👋 Mañana viernes 18 de diciembre a las 12:30 p. m. con Ana tengo libre para *Diseño de cejas* ($12.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. 😊  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
viernes 18 de diciembre, 12:30 p. m.  
Precio: $12.000 COP  
A nombre de: Tatiana Rendón
