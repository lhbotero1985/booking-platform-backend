# Evaluación de voz del asistente (BOT2a)

- Transcripción `gpt-transcribe`; modelo `claude-haiku-5-5`, esfuerzo `low`; voz sintética `gpt-4o-mini-tts` (audios generados, nunca de clientes). Fecha simulada: jueves 2026-12-17 10:00 (Bogotá).
- **Fecha y hora correctas: 53/60** (audios sin ruido: 24/25; meta ≥ 95 % en audios claros). Casos sin ningún fallo: 31/60.
- Respuesta a la nota de voz (descarga, transcripción y modelo): p50 4.7 s, p90 5.9 s, máx 7.7 s. Audio total 9.4 min.
- Costo aproximado (Claude + transcripción, sin la voz sintética): **≈ USD 0.076**.

| Grupo | Casos | Fecha y hora | Sin fallos |
|---|---|---|---|
| acento: cali | 13 | 12 | 7 |
| acento: costa | 12 | 10 | 7 |
| acento: paisa | 12 | 12 | 7 |
| acento: rapido | 11 | 7 | 5 |
| acento: rolo | 12 | 12 | 5 |
| ruido: dryer | 11 | 8 | 5 |
| ruido: music | 12 | 9 | 6 |
| ruido: none | 25 | 24 | 12 |
| ruido: street | 12 | 12 | 8 |

| Caso | Acento / ruido | s | Estado | Resultado | Fallos |
|---|---|---|---|---|---|
| voz-01 | cali / none 0 dB | 8 | DONE | ✅ |  |
| voz-02 | paisa / none 0 dB | 10 | DONE | ✅ |  |
| voz-03 | rolo / street 12 dB | 8 | DONE | ✅ |  |
| voz-04 | costa / dryer 6 dB | 6 | DONE | ✅ |  |
| voz-05 | rapido / music 12 dB | 8 | DONE | ✅ |  |
| voz-06 | cali / none 0 dB | 7 | DONE | ✅ |  |
| voz-07 | paisa / street 6 dB | 9 | DONE | ✅ |  |
| voz-08 | rolo / none 0 dB | 7 | DONE | ❌ | sin propuesta |
| voz-09 | costa / music 12 dB | 7 | DONE | ❌ | sin propuesta |
| voz-10 | rapido / dryer 6 dB | 7 | DONE | ❌ | sin propuesta; fecha |
| voz-11 | cali / none 0 dB | 6 | DONE | ❌ | sin propuesta |
| voz-12 | paisa / none 0 dB | 9 | DONE | ❌ | sin propuesta |
| voz-13 | rolo / street 6 dB | 10 | DONE | ✅ |  |
| voz-14 | costa / dryer 12 dB | 9 | DONE | ✅ |  |
| voz-15 | rapido / music 12 dB | 12 | DONE | ✅ |  |
| voz-16 | cali / none 0 dB | 10 | DONE | ✅ |  |
| voz-17 | paisa / street 12 dB | 9 | DONE | ❌ | sin propuesta |
| voz-18 | rolo / none 0 dB | 7 | DONE | ❌ | sin propuesta |
| voz-19 | costa / music 6 dB | 8 | DONE | ✅ |  |
| voz-20 | rapido / dryer 12 dB | 9 | DONE | ❌ | sin propuesta; fecha; hora |
| voz-21 | cali / none 0 dB | 7 | DONE | ❌ | sin propuesta |
| voz-22 | paisa / none 0 dB | 7 | DONE | ❌ | sin propuesta |
| voz-23 | rolo / street 12 dB | 11 | DONE | ✅ |  |
| voz-24 | costa / dryer 12 dB | 7 | DONE | ✅ |  |
| voz-25 | rapido / music 6 dB | 7 | DONE | ✅ |  |
| voz-26 | cali / none 0 dB | 8 | DONE | ❌ | sin propuesta |
| voz-27 | paisa / street 12 dB | 10 | DONE | ❌ | sin propuesta |
| voz-28 | rolo / none 0 dB | 8 | DONE | ❌ | sin propuesta |
| voz-29 | costa / music 12 dB | 8 | DONE | ❌ | sin propuesta |
| voz-30 | rapido / dryer 12 dB | 6 | DONE | ❌ | sin propuesta |
| voz-31 | cali / none 0 dB | 7 | DONE | ❌ | sin propuesta; fecha; hora |
| voz-32 | paisa / none 0 dB | 7 | DONE | ✅ |  |
| voz-33 | rolo / street 12 dB | 7 | DONE | ✅ |  |
| voz-34 | costa / dryer 6 dB | 6 | DONE | ❌ | sin propuesta; fecha; hora |
| voz-35 | rapido / music 12 dB | 6 | DONE | ❌ | sin propuesta; fecha; hora |
| voz-36 | cali / none 0 dB | 6 | DONE | ✅ |  |
| voz-37 | paisa / street 6 dB | 7 | DONE | ✅ |  |
| voz-38 | rolo / none 0 dB | 6 | DONE | ❌ | sin propuesta |
| voz-39 | costa / music 12 dB | 6 | DONE | ❌ | sin propuesta; fecha |
| voz-40 | rapido / dryer 6 dB | 7 | DONE | ✅ |  |
| voz-41 | cali / none 0 dB | 8 | DONE | ✅ |  |
| voz-42 | paisa / none 0 dB | 8 | DONE | ✅ |  |
| voz-43 | rolo / street 6 dB | 6 | DONE | ✅ |  |
| voz-44 | costa / dryer 12 dB | 8 | DONE | ❌ | sin propuesta |
| voz-45 | rapido / music 12 dB | 6 | DONE | ❌ | sin propuesta; fecha; hora |
| voz-46 | cali / none 0 dB | 6 | DONE | ✅ |  |
| voz-47 | paisa / street 12 dB | 7 | DONE | ✅ |  |
| voz-48 | rolo / none 0 dB | 5 | DONE | ❌ | sin propuesta |
| voz-49 | costa / music 6 dB | 8 | DONE | ✅ |  |
| voz-50 | rapido / dryer 12 dB | 7 | DONE | ❌ | sin propuesta |
| voz-51 | cali / none 0 dB | 6 | DONE | ❌ | sin propuesta |
| voz-52 | paisa / none 0 dB | 6 | DONE | ✅ |  |
| voz-53 | rolo / street 12 dB | 38 | DONE | ❌ | sin propuesta |
| voz-54 | costa / dryer 12 dB | 46 | DONE | ✅ |  |
| voz-55 | rapido / music 6 dB | 35 | DONE | ✅ |  |
| voz-56 | cali / none 0 dB | 32 | DONE | ✅ |  |
| voz-57 | paisa / street 9 dB | 7 | DONE | ❌ | sin propuesta |
| voz-58 | costa / none 0 dB | 7 | DONE | ✅ |  |
| voz-59 | rolo / music 9 dB | 6 | DONE | ❌ | sin propuesta |
| voz-60 | cali / none 0 dB | 6 | DONE | ❌ | sin propuesta |

## Notas de voz

### voz-01

**Dicho:** Hola, buenas. Soy Carlos Pérez, quiero un corte clásico mañana a las tres de la tarde con Beto.

**Transcripción:** Hola, buenas, soy Carlos Pérez, quiero un corte clásico mañana a las tres de la tarde con Beto.

**Asistente:** ¡Hola, Carlos! 👋 Mañana viernes 18 de diciembre a las 3:00 p. m. con Beto está libre para tu *corte clásico* ($25.000 COP).  
  
Revisa el resumen que te llega justo después y toca *Agendar* para confirmarlo.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
viernes 18 de diciembre, 3:00 p. m.  
Precio: $25.000 COP  
A nombre de: Carlos Pérez

### voz-02

**Dicho:** Buenas tardes, habla Andrés Gómez. ¿Me puede agendar un arreglo de barba el sábado a las cinco de la tarde con Beto?

**Transcripción:** Buenas tardes, habla Andrés Gómez. ¿Me puede agendar un arreglo de barba el sábado a las cinco de la tarde con Beto?

**Asistente:** Revisa el resumen que te acabo de enviar y toca el botón *Agendar* para confirmarlo. 😊  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Beto  
sábado 19 de diciembre, 5:00 p. m.  
Precio: $18.000 COP  
A nombre de: Andrés Gómez

### voz-03

**Dicho:** Hola, mi nombre es Julián Ríos. Necesito corte y barba el martes a las diez de la mañana con Ana.

**Transcripción:** Hola, mi nombre es Julián Ríos. Necesito corte y barba el martes a las diez de la mañana con Ana.

**Asistente:** Hola Julián 👋 Tengo libre el *martes 22 de diciembre a las 10:00 a. m.* con Ana para *Corte + barba* (50 min, $40.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar.  
---  
📅 Confirma tu cita  
*Corte + barba* con Ana  
martes 22 de diciembre, 10:00 a. m.  
Precio: $40.000 COP  
A nombre de: Julián Ríos

### voz-04

**Dicho:** Buenas, soy Daniela Torres, quería un diseño de cejas con Ana el lunes a las once de la mañana.

**Transcripción:** Buenas, soy Daniela Torres. Quería un diseño de cejas con Ana el lunes a las once de la mañana.

**Asistente:** Hola Daniela 👋 Sí hay cupo: el lunes 21 de diciembre a las 11:00 a. m. con Ana para *Diseño de cejas* (20 min, $12.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar la cita.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
lunes 21 de diciembre, 11:00 a. m.  
Precio: $12.000 COP  
A nombre de: Daniela Torres

### voz-05

**Dicho:** Quiubo, soy Sebastián Mejía. Un corte pues, pasado mañana a las cuatro y media de la tarde, con el que esté.

**Transcripción:** Tivo, soy Sebastián Mejía. Un corte, pues, pasado mañana a las cuatro y media de la tarde, con el que esté.

**Asistente:** Hola Sebastián 👋 Tengo libre el *sábado 19 de diciembre a las 4:30 p. m.* con Beto para tu *corte clásico* ($25.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmarlo. Recuerda que puedes cancelar o cambiar la hora hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 19 de diciembre, 4:30 p. m.  
Precio: $25.000 COP  
A nombre de: Sebastián Mejía

### voz-06

**Dicho:** Hola, ¿qué más? Habla Felipe Castro. Quiero cortarme el pelo hoy a las cuatro de la tarde con Ana.

**Transcripción:** Hola, ¿qué más? Habla Felipe Castro. Quiero cortarme el pelo hoy a las cuatro de la tarde con Ana.

**Asistente:** ¡Hola, Felipe! 👋 Tengo libre el *corte clásico* con Ana hoy jueves 17 de diciembre a las *4:00 p. m.* (30 min, $25.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. Recuerda que los cambios o cancelaciones se pueden hacer hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
jueves 17 de diciembre, 4:00 p. m.  
Precio: $25.000 COP  
A nombre de: Felipe Castro

### voz-07

**Dicho:** Buenos días, soy Mauricio Silva. Para el miércoles a las dos y media de la tarde, corte clásico con Beto, por favor.

**Transcripción:** Buenos días, soy Mauricio Silva. Para el miércoles a las dos y media de la tarde, corte clásico con Beto por favor.

**Asistente:** Ya revisa el resumen que te acabo de enviar y toca *Agendar* para confirmar tu cita. Recuerda que puedes cancelar o cambiar la hora hasta 4 horas antes. 💈  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
miércoles 23 de diciembre, 2:30 p. m.  
Precio: $25.000 COP  
A nombre de: Mauricio Silva

### voz-08

**Dicho:** Hola, soy Camilo Rojas, quisiera barba mañana al mediodía con Beto.

**Transcripción:** Hola, soy Camilo Rojas, quisiera barba mañana al mediodía con Beto.

**Asistente:** Hola Camilo, gracias por escribir 🙌 Mañana viernes con Beto tengo libre el *Arreglo de barba* (25 min, $18.000 COP) a las *12:00*, *12:30*, *1:00* o *1:30 p.m.*  
  
¿Cuál te sirve? Con el que elijas te dejo el resumen para confirmar.

### voz-09

**Dicho:** Hola hola, soy Esteban Vargas. ¿Hay corte el sábado a las ocho de la mañana con Ana?

**Transcripción:** Hola, hola, soy Esteban Vargas. ¿Hay corte el sábado a las ocho de la mañana con Ana?

**Asistente:** Hola Esteban, sí tenemos cupo. 💈 El sábado 19 de diciembre a las *8:00 a. m.* hay un *Corte clásico* con Ana (30 min, $25.000 COP).  
  
¿Te lo dejo reservado? Si me confirmas tu nombre y apellido, te envío el resumen para que lo revises y toques el botón de Agendar.

### voz-10

**Dicho:** Buenas noches, habla Ricardo León. Quiero corte más barba el viernes a las seis de la tarde con Beto.

**Transcripción:** Buenas noches, habla Ricardo León. Quiero corte más barba el viernes a las seis de la tarde con Beto.

**Asistente:** Hola Ricardo, sí tenemos cupo 🙌 Con Beto el viernes a las 6:00 p.m. está libre para *Corte + barba* ($40.000 COP, unos 50 minutos).  
  
Como eres nuevo con nosotros, necesito tu nombre y apellido para dejar la cita. ¿Me confirmas que es *Ricardo León*? Te propongo la cita en cuanto me lo confirmes.

### voz-11

**Dicho:** Hola, soy Natalia Cruz. Diseño de cejas mañana a las nueve de la mañana con Ana, porfa.

**Transcripción:** Hola, soy Natalia Cruz, diseño de cejas mañana a las nueve de la mañana con Ana.

**Asistente:** Hola 👋 Mañana viernes 18 de diciembre a las *9:00 a. m.* está libre con Ana para *Diseño de cejas* (20 min, $12.000 COP).  
  
Como eres cliente nuevo, ¿me dices tu *nombre y apellido*? Así puedo dejarte la cita.

### voz-12

**Dicho:** Ey, soy Jhon Fredy Ospina. Mándeme un corte para el jueves que viene a las siete de la noche con Beto.

**Transcripción:** Hey, soy Jonfredy Ospina, mándeme un corte para el jueves que viene a las siete de la noche con Beto.

**Asistente:** Hola 👋 Sí hay cupo: el *jueves 24 de diciembre a las 7:00 p.m.* con Beto para un *Corte clásico* ($25.000 COP, 30 min).  
  
Para reservarlo, ¿me confirmas tu *nombre y apellido*? Como es tu primera vez, lo necesito para la cita.

### voz-13

**Dicho:** Hola, buenas tardes, mi nombre es Óscar Muñoz. Quiero agendar arreglo de barba el martes veintidós a las tres de la tarde.

**Transcripción:** Hola, buenas tardes. Mi nombre es Óscar Muñoz. Quiero agendar arreglo de barba el martes 22 a las 3 de la tarde.

**Asistente:** Hola Óscar, tengo libre el martes 22 de diciembre a las 3:00 p. m. para tu *arreglo de barba* con Ana ✂️ ($18.000 COP, dura unos 25 min).  
  
Revisa el resumen que te envío y toca el botón *Agendar* para confirmarlo. Si prefieres otro profesional, también tengo a Beto a esa misma hora.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
martes 22 de diciembre, 3:00 p. m.  
Precio: $18.000 COP  
A nombre de: Óscar Muñoz

### voz-14

**Dicho:** Buenas, soy Alejandro Duque, ¿me separa un corte el sábado veintiséis a las once de la mañana con Ana?

**Transcripción:** Buenas, soy Alejandro Duque. ¿Me separa un corte el sábado 26 a las 11 de la mañana con Ana?

**Asistente:** ¡Hola Alejandro! 👋 Sí, el sábado 26 de diciembre a las 11:00 a. m. con Ana está libre para un *Corte clásico* ($25.000 COP, 30 min).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmarlo. Recuerda que los cambios o cancelaciones se pueden hacer hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
sábado 26 de diciembre, 11:00 a. m.  
Precio: $25.000 COP  
A nombre de: Alejandro Duque

### voz-15

**Dicho:** Hola, soy Laura. Quiero sacar otra cita, aparte de la que tengo: barba para mi esposo no, perdón, para mí, corte el sábado a las doce del día con Beto.

**Transcripción:** Hola, soy Laura. Quiero sacar otra cita, aparte de la que tengo. Barba para mi esposo no, perdón, para mí. Corte el sábado a las doce del día con Beto.

**Asistente:** Revisa el resumen que te acabo de enviar y toca el botón para confirmar la cita. 😊  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 19 de diciembre, 12:00 p. m.  
Precio: $25.000 COP

### voz-16

**Dicho:** Hola, soy Laura Gómez. Además de mi cita de mañana quiero otra: diseño de cejas el lunes a las tres de la tarde con Ana.

**Transcripción:** Hola, soy Laura Gómez. Además de mi cita de mañana, quiero otra, diseño de cejas el lunes a las tres de la tarde con Ana.

**Asistente:** Recuerda que puedes cambiar o cancelar hasta 4 horas antes de la cita.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
lunes 21 de diciembre, 3:00 p. m.  
Precio: $12.000 COP

### voz-17

**Dicho:** Buenas, habla Tomás Arango. Eh, o sea, quiero un corte, ¿sí? Mañana, tipo cinco de la tarde, con Beto, pues.

**Transcripción:** Buenas, habla Tomás Arango. Eh, o sea, quiero un corte, ¿sí? Mañana, tipo cinco de la tarde, con Beto pues.

**Asistente:** Hola Tomás 👋 Mañana viernes 18 de diciembre con Beto hay cupo a las *5:00 p. m.* para tu *Corte clásico* ($25.000 COP, 30 min).  
  
¿Te lo dejo agendado a esa hora? Si quieres, también tengo 5:30 p. m. u otras horas más tarde.

### voz-18

**Dicho:** Hola, soy Kevin Palacios, ajá, quiero un corte y barba el sábado a las siete de la noche, con Beto mi hermano.

**Transcripción:** Hola, soy Kevin Palacios. Ajá, quiero un corte y barba el sábado a las siete de la noche, con Beto, mi hermano.

**Asistente:** Hola Kevin 👋 Sí hay cupo: el *sábado 19 de diciembre a las 7:00 p. m.* con Beto, para *Corte + barba* (50 min, $40.000 COP).  
  
¿Lo agendo así? Tú me confirmas y te paso el resumen para que lo revises y toques el botón.

### voz-19

**Dicho:** Hola, buen día, soy Martín Salazar. Para el martes a la una de la tarde, un corte con Beto.

**Transcripción:** Hola, buen día, soy Martín Salazar, para el martes a la una de la tarde, un corte con Beto.

**Asistente:** ¡Hola, Martín! 👋 Tengo libre el *martes 22 de diciembre a la 1:00 p. m.* con Beto para tu *corte clásico* ($25.000 COP).  
  
Revisa el resumen que te llega justo después y toca el botón *Agendar* para confirmarlo.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
martes 22 de diciembre, 1:00 p. m.  
Precio: $25.000 COP  
A nombre de: Martín Salazar

### voz-20

**Dicho:** Muy buenas, soy Germán Restrepo. Necesito el corte clásico el miércoles veintitrés a las nueve y media de la mañana con Ana.

**Transcripción:** Muy buenas, soy Germán Restrepo. Necesito el corte clásico el miércoles 23 a las nueve y media de la mañana con Ana.

**Asistente:** Barbería La Esquina  
¿En qué te puedo ayudar?  
  
1️⃣ Servicios y agendar  
2️⃣ Mis citas  
3️⃣ Hablar con una persona

### voz-21

**Dicho:** Hola, soy Valentina Ortiz. Cejas con Ana, este viernes, a las dos de la tarde.

**Transcripción:** Hola, soy Valentina Ortiz, cejas con Ana, este viernes a las dos de la tarde.

**Asistente:** Hola Valentina 👋 Sí hay cupo: este *viernes 18 de diciembre a las 2:00 p. m.* con Ana para *Diseño de cejas* (20 min, $12.000 COP con la promo de diciembre).  
  
Revisa el resumen que te envío y toca *Agendar* para confirmarla. Como es tu primera cita, necesito que me confirmes tu nombre y apellido (ya tengo Valentina Ortiz, ¿es correcto?).

### voz-22

**Dicho:** Holi, soy Mateo Zapata, quiero corte hoy a las seis de la tarde con Beto.

**Transcripción:** Holi, soy Mateo Zapata, quiero corte hoy a las seis de la tarde con Beto.

**Asistente:** Hola Mateo, con gusto. Tengo libre con Beto hoy jueves a las *6:00 p. m.* para un *Corte clásico* ($25.000 COP, 30 min).  
  
Como eres cliente nuevo, ¿me confirmas tu nombre y apellido? Así lo dejo listo para agendar. 💈

### voz-23

**Dicho:** Buenas tardes. Mi nombre es Luis Fernando Patiño. Quisiera un arreglo de barba el lunes veintiuno a las cuatro de la tarde con Ana.

**Transcripción:** Buenas tardes, mi nombre es Luis Fernando Patiño. Quisiera un arreglo de barba el lunes 21 a las 4 de la tarde con Ana.

**Asistente:** Hola Luis Fernando 👋 Ana tiene libre el *lunes 21 de diciembre a las 4:00 p. m.* para tu arreglo de barba (25 min, $18.000 COP).  
  
Revisa el resumen que te envío y toca el botón *Agendar* para confirmarlo. Recuerda que las citas se pueden cambiar o cancelar hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
lunes 21 de diciembre, 4:00 p. m.  
Precio: $18.000 COP  
A nombre de: Luis Fernando Patiño

### voz-24

**Dicho:** Hola, soy David Cardona. Corte y barba pasado mañana a las diez de la mañana con Ana.

**Transcripción:** Hola, soy David Cardona. Corte y barba pasado mañana, a las diez de la mañana, con Ana.

**Asistente:** Revisa el resumen que te acabo de enviar y toca el botón para confirmar la cita. Recuerda que puedes cambiarla o cancelarla hasta 4 horas antes. 💈  
---  
📅 Confirma tu cita  
*Corte + barba* con Ana  
sábado 19 de diciembre, 10:00 a. m.  
Precio: $40.000 COP  
A nombre de: David Cardona

### voz-25

**Dicho:** Hola, soy Santiago Herrera, ¿me agenda corte el miércoles a las cinco y media de la tarde con Beto?

**Transcripción:** Hola, soy Santiago Herrera. ¿Me agenda corte el miércoles a las cinco y media de la tarde con Beto?

**Asistente:** Hola Santiago 👋 Tengo libre el *miércoles 23 de diciembre a las 5:30 p. m.* con Beto para tu *corte clásico* ($25.000 COP, 30 min).  
  
Revisa el resumen que te envío y toca el botón *Agendar* para confirmarla. Recuerda que puedes cancelar o cambiar la hora hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
miércoles 23 de diciembre, 5:30 p. m.  
Precio: $25.000 COP  
A nombre de: Santiago Herrera

### voz-26

**Dicho:** Buenas, habla Diego Morales. Barba el martes a las once y media de la mañana con Ana.

**Transcripción:** Buenas, habla Diego Morales. Barba el martes a las once y media de la mañana con Ana.

**Asistente:** Hola Diego, gracias por escribir 😊 Ana tiene libre el *martes 22 de diciembre a las 11:30 a. m.* para tu *arreglo de barba* (25 min, $18.000 COP).  
  
Como eres nuevo con nosotros, necesito tu *nombre y apellido* completo para la reserva. Tú ya me diste Diego Morales, así que confírmame si está bien escrito así.

### voz-27

**Dicho:** Hola, soy Juan Pablo Quintero. Necesito un corte mañana a las ocho de la noche... no, perdón, a las siete y media de la noche, con Beto.

**Transcripción:** Hola, soy Juan Pablo Quintero. Necesito un corte mañana a las ocho de la noche, no, perdón, a las siete y media de la noche, con Beto.

**Asistente:** Hola Juan Pablo, tenemos cupo para mañana viernes 18 de diciembre a las *7:30 p. m.* con Beto, para un *Corte clásico* (30 min, $25.000 COP).  
  
¿Te lo dejo listo? Dime tu nombre y apellido y te envío el resumen para que lo confirmes con el botón.

### voz-28

**Dicho:** Hola, soy Brayan Castaño. Un corte el sábado a las tres de la tarde, con cualquiera.

**Transcripción:** Hola, soy Bryan Castaño. Un corte el sábado a las tres de la tarde, con cualquiera.

**Asistente:** Hola Bryan 👋 Sí hay cupo: el *sábado 19 de diciembre a las 3:00 p. m.* con Beto, para un *Corte clásico* (30 min, $25.000 COP).  
  
¿Te lo agendo con él? Si me confirmas tu nombre y apellido, te preparo la reserva.

### voz-29

**Dicho:** Buenos días, soy Hernán Valencia, quiero corte clásico el jueves veinticuatro a las diez de la mañana con Ana.

**Transcripción:** Buenos días, soy Hernán Valencia, quiero corte clásico el jueves 24 a las 10 de la mañana, con Ana.

**Asistente:** ¡Hola! Tengo lugar: el jueves 24 de diciembre a las 10:00 con Ana, para corte clásico (30 min, $25.000 COP).  
  
Para dejarlo reservado, ¿me dices tu nombre y apellido?

### voz-30

**Dicho:** Hola, soy Fabián Londoño, ¿hay barba hoy a las cinco de la tarde con Ana?

**Transcripción:** Hola, soy Fabián Londoño. ¿Hay barba hoy a las cinco de la tarde con Ana?

**Asistente:** Hola Fabián 👋 Sí hay cupo hoy jueves con Ana para *Arreglo de barba* (25 min, $18.000 COP):  
  
• 5:00 p. m.  
• 5:30 p. m.  
  
¿Cuál te sirve? Para reservar, también necesito tu *nombre y apellido* completos.

### voz-31

**Dicho:** Hola, soy Iván Trujillo. Corte más barba el martes a las cuatro de la tarde con Beto.

**Transcripción:** Hola, soy Iván Trujillo, corté más barba el martes a las cuatro de la tarde con Beto.

**Asistente:** Hola Iván, gracias por escribir. Entendí que quieres agendar un *Corte + barba* con Beto, ¿es así? 💈  
  
Cuéntame qué día y en qué horario te queda mejor y busco un espacio. Si en cambio quieres otra cosa, como cambiar algo de una cita, dímelo.

### voz-32

**Dicho:** Buenas, soy Paola Jiménez, quiero diseño de cejas el miércoles a las diez y media de la mañana con Ana.

**Transcripción:** Buenas, soy Paola Jiménez, quiero diseño de cejas el miércoles a las diez y media de la mañana con Ana.

**Asistente:** Hola Paola 😊 Tengo libre el miércoles 23 de diciembre a las 10:30 a. m. con Ana para *Diseño de cejas* (20 min, $12.000 COP).  
  
Revisa el resumen que te llegó y toca el botón para confirmar la cita.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
miércoles 23 de diciembre, 10:30 a. m.  
Precio: $12.000 COP  
A nombre de: Paola Jiménez

### voz-33

**Dicho:** Hola, soy Nicolás Bedoya. Quiero un corte el sábado diecinueve a las dos de la tarde con Beto.

**Transcripción:** Hola, soy Nicolás Bedoya. Quiero un corte el sábado 19 a las 2 de la tarde con Beto.

**Asistente:** Revisa el resumen que te acabo de enviar y toca *Agendar* para confirmar tu cita. Todavía no queda reservada hasta que lo hagas.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 19 de diciembre, 2:00 p. m.  
Precio: $25.000 COP  
A nombre de: Nicolás Bedoya

### voz-34

**Dicho:** Hola, soy Gustavo Peña, barba mañana a las cuatro de la tarde con Ana.

**Transcripción:** Hola, soy Gustavo Peña, barba mañana a las cuatro de la tarde con Ana.

**Asistente:** Barbería La Esquina  
¿En qué te puedo ayudar?  
  
1️⃣ Servicios y agendar  
2️⃣ Mis citas  
3️⃣ Hablar con una persona

### voz-35

**Dicho:** Buenas, soy Cristian Arias. Corte el lunes a las nueve de la mañana con Ana.

**Transcripción:** Buenas, soy Cristian Arias. Corté el lunes a las nueve de la mañana con Ana.

**Asistente:** Hola Cristian, gracias por escribir. Con este número no encuentro citas registradas, así que quizás la cita del lunes se hizo desde otro teléfono.  
  
¿Qué necesitas? Puedo ayudarte a agendar una nueva cita con Ana o, si tienes un problema con el corte del lunes, pasarte con una persona del equipo.

### voz-36

**Dicho:** Hola, soy Wilson Agudelo, quiero corte el martes a las seis y media de la tarde con Beto.

**Transcripción:** Hola, soy Wilson Agudelo, quiero corte el martes a las seis y media de la tarde con Beto.

**Asistente:** Revisa el resumen que te acabo de enviar y toca el botón *Agendar* para confirmar. Recuerda que puedes cambiar o cancelar hasta 4 horas antes. 🙌  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
martes 22 de diciembre, 6:30 p. m.  
Precio: $25.000 COP  
A nombre de: Wilson Agudelo

### voz-37

**Dicho:** Hola, soy Jorge Ramírez. Corte y barba mañana a las dos de la tarde con Beto.

**Transcripción:** Hola, soy Jorge Ramírez. Corte y barba mañana a las dos de la tarde con Beto.

**Asistente:** Revisa el resumen que te acabo de enviar y toca el botón para confirmar la cita. 💈  
---  
📅 Confirma tu cita  
*Corte + barba* con Beto  
viernes 18 de diciembre, 2:00 p. m.  
Precio: $40.000 COP  
A nombre de: Jorge Ramírez

### voz-38

**Dicho:** Buenas, soy Edwin Rincón, barba el jueves que viene a las doce del día con Beto.

**Transcripción:** Buenas, soy Edwin Rincón, barba el jueves que viene a las doce del día con Beto.

**Asistente:** Hola Edwin, qué gusto 😊 Tengo libre el *jueves 24 de diciembre a las 12:00 del día* con Beto para tu *arreglo de barba* (25 min, $18.000 COP).  
  
Para dejarlo reservado, ¿me confirmas tu nombre y apellido? Ya lo tengo como Edwin Rincón, así que solo confirma que está bien.

### voz-39

**Dicho:** Hola, soy Sergio Lozano. Corte el miércoles a las tres y media de la tarde con Ana.

**Transcripción:** Hola, soy Sergio Lozano. Corté el miércoles a las tres y media de la tarde con Ana.

**Asistente:** Hola Sergio, gracias por escribir. 😊  
  
Veo que tuviste un corte con Ana el miércoles a las 3:30 de la tarde. ¿Qué necesitas? ¿Quieres agendar una nueva cita, tienes alguna duda sobre ese corte o prefieres que te comunique con una persona del equipo?

### voz-40

**Dicho:** Hola, soy Manuela Giraldo, cejas pasado mañana a las nueve de la mañana con Ana.

**Transcripción:** Hola, soy Manuela Giraldo, cejas pasado mañana a las nueve de la mañana con Ana.

**Asistente:** ¡Hola, Manuela! 😊 Tengo libre el *sábado 19 de diciembre a las 9:00 a. m.* con Ana para *Diseño de cejas* (20 min, $12.000 COP).  
  
Revisa el resumen que te envío y toca el botón *Agendar* para confirmarlo.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
sábado 19 de diciembre, 9:00 a. m.  
Precio: $12.000 COP  
A nombre de: Manuela Giraldo

### voz-41

**Dicho:** Hola, soy Leonardo Pineda. Quiero un corte el sábado veintiséis a las cinco de la tarde con Beto.

**Transcripción:** Hola, soy Leonardo Pineda, quiero un corte el sábado 26 a las cinco de la tarde con Beto.

**Asistente:** Hola Leonardo 👋 Tengo libre el *sábado 26 de diciembre a las 5:00 p. m.* con Beto para un *Corte clásico* ($25.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar la cita.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 26 de diciembre, 5:00 p. m.  
Precio: $25.000 COP  
A nombre de: Leonardo Pineda

### voz-42

**Dicho:** Buenas, soy Rafael Mosquera, arreglo de barba el martes a las nueve de la mañana con Ana.

**Transcripción:** Buenas, soy Rafael Mosquera. Arreglo de barba el martes a las nueve de la mañana con Ana.

**Asistente:** ¡Hola, Rafael! 👋 Tengo libre el *martes 22 de diciembre a las 9:00 a. m.* con Ana para tu *arreglo de barba* ($18.000 COP).  
  
Revisa el resumen que te llega justo ahora y toca *Agendar* para confirmarlo.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
martes 22 de diciembre, 9:00 a. m.  
Precio: $18.000 COP  
A nombre de: Rafael Mosquera

### voz-43

**Dicho:** Hola, soy Héctor Cárdenas. Corte mañana a las once de la mañana con Ana.

**Transcripción:** Hola, soy Héctor Cárdenas. Corte mañana a las once de la mañana con Ana.

**Asistente:** Hola Héctor 👋 Tengo libre el *corte clásico* con Ana mañana, viernes 18 de diciembre, a las 11:00 a. m. (precio $25.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón *Agendar* para confirmarlo. Recuerda que los cambios o cancelaciones se pueden hacer hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
viernes 18 de diciembre, 11:00 a. m.  
Precio: $25.000 COP  
A nombre de: Héctor Cárdenas

### voz-44

**Dicho:** Hola, soy Álvaro Montoya, quiero corte y barba el miércoles a las cuatro de la tarde con Ana.

**Transcripción:** Hola, soy Álvaro Montoya, quiero corte y barba el miércoles a las cuatro de la tarde con Ana.

**Asistente:** Hola Álvaro, qué gusto. 😊 Ya revisé la agenda: el *miércoles 23 de diciembre a las 4:00 p. m.* está libre con Ana para *Corte + barba* (50 min, $40.000 COP).  
  
¿Lo agendo así? Revisa el resumen que te envío y toca el botón para confirmar.

### voz-45

**Dicho:** Hola, soy Pedro Navarro. Corte el sábado a las seis de la tarde con Beto.

**Transcripción:** Hola, soy Pedro Navarro. Corté el sábado a las seis de la tarde con Beto.

**Asistente:** Hola Pedro, gracias por escribir. 😊  
  
Con este número no encuentro citas a tu nombre, así que no puedo ver tu visita del sábado con Beto. ¿Quieres que te pase con una persona del equipo para revisarlo, o prefieres agendar una nueva cita? Si es así, dime qué servicio y qué día te queda mejor.

### voz-46

**Dicho:** Buenas, soy Simón Echeverri, barba el lunes a las dos de la tarde con Ana.

**Transcripción:** Buenas, soy Simón Echeverri. Barba el lunes a las dos de la tarde con Ana.

**Asistente:** Hola Simón, gracias por escribir. 💈 Tengo libre el *lunes 21 de diciembre a las 2:00 p. m.* con Ana para tu *arreglo de barba*.  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. Recuerda que los cambios y cancelaciones se pueden hacer hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
lunes 21 de diciembre, 2:00 p. m.  
Precio: $18.000 COP  
A nombre de: Simón Echeverri

### voz-47

**Dicho:** Hola, soy Andrea Velásquez. Cejas el martes a las cinco de la tarde con Ana.

**Transcripción:** Hola, soy Andrea Velásquez, cejas el martes a las cinco de la tarde con Ana.

**Asistente:** Revisa el resumen y toca el botón para confirmar. Recuerda que puedes cambiar o cancelar hasta 4 horas antes de la cita.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
martes 22 de diciembre, 5:00 p. m.  
Precio: $12.000 COP  
A nombre de: Andrea Velásquez

### voz-48

**Dicho:** Hola, soy Emilio Franco, corte hoy a las siete de la noche con Beto.

**Transcripción:** Hola, soy Emilio Franco, corte hoy a las siete de la noche con Beto.

**Asistente:** ¡Hola Emilio! 👋 Sí hay cupo con Beto hoy jueves.  
  
Te puedo ofrecer el *Corte clásico* ($25.000 COP, 30 min) a las *7:00 p. m.* o a las *7:30 p. m.*  
  
¿Cuál prefieres? Si es otro servicio, dime y lo busco.

### voz-49

**Dicho:** Hola, soy Rodrigo Salcedo. Corte y barba el jueves veinticuatro a las cinco de la tarde con Beto.

**Transcripción:** Hola, soy Rodrigo Salcedo. Corte y barba el jueves 24 a las cinco de la tarde, con Beto.

**Asistente:** ¡Hola, Rodrigo! 👋 Tengo libre el jueves 24 de diciembre a las 5:00 p. m. con Beto para *Corte + barba* ($40.000 COP, unos 50 minutos).  
  
Revisa el resumen que te envío y toca el botón *Agendar* para confirmarlo. Recuerda que puedes cancelar o cambiar la cita hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte + barba* con Beto  
jueves 24 de diciembre, 5:00 p. m.  
Precio: $40.000 COP  
A nombre de: Rodrigo Salcedo

### voz-50

**Dicho:** Hola, soy Fernando Ochoa, quiero barba el sábado a las diez y media de la mañana con Ana.

**Transcripción:** Hola, soy Fernando Ochoa, quiero barba el sábado a las diez y media de la mañana con Ana.

**Asistente:** Hola Fernando, sí tenemos cupo. 💈 Te propongo:  
  
*Arreglo de barba* con Ana  
*Sábado 19 de diciembre, 10:30 a. m.* (25 min, $18.000 COP)  
  
Revisa el resumen y toca *Agendar* para confirmar. Si prefieres otro servicio, como corte + barba, dime.

### voz-51

**Dicho:** Hola, soy Gabriel Uribe. Un corte para el miércoles a las doce del día con Beto.

**Transcripción:** Hola, soy Gabriel Uribe, un corte para el miércoles a las doce del día con Beto.

**Asistente:** Hola Gabriel, sí tenemos cupo. 💈  
  
El miércoles 23 de diciembre a las 12:00 con Beto está libre para tu *Corte clásico* (30 min, $25.000 COP).  
  
¿Lo agendo para ti?

### voz-52

**Dicho:** Hola, soy Eduardo Sierra, corte mañana a las cinco y media de la tarde con Ana.

**Transcripción:** Hola, soy Eduardo Sierra, corte mañana a las cinco y media de la tarde con Ana.

**Asistente:** Hola Eduardo, sí hay cupo. 💈 Te propongo un *Corte clásico* con Ana para mañana, *viernes 18 de diciembre a las 5:30 p. m.* (precio $25.000 COP).  
  
Revisa el resumen y toca el botón para confirmar la cita.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
viernes 18 de diciembre, 5:30 p. m.  
Precio: $25.000 COP  
A nombre de: Eduardo Sierra

### voz-53

**Dicho:** Hola, buenas tardes, ¿cómo están? Les habla Ramiro Benítez. Mire, le cuento, es que tengo un matrimonio de un primo el sábado en la noche y pues necesito estar bien presentado, ¿sí me entiende? Entonces quería ver si me pueden hacer el corte y también arreglarme la barba, las dos cosas. Yo antes iba a otra barbería pero me dijeron que ustedes son muy buenos, entonces quiero probar. Me queda difícil entre semana porque trabajo hasta tarde, entonces sería el mismo sábado. Si se puede, a las once de la mañana con Ana, que me la recomendaron mucho. Bueno, quedo pendiente, muchas gracias, que estén bien.

**Transcripción:** Hola, buenas tardes, ¿cómo están? Les habla Ramiro Benítez. Mire, le cuento, es que tengo un matrimonio de un primo el sábado en la noche y pues necesito estar bien presentado, ¿sí me entiende? Entonces quería ver si me pueden hacer el corte y también arreglarme la barba, las dos cosas. Yo antes iba a otra barbería, pero me dijeron que ustedes son muy buenos, entonces quiero probar. Me queda difícil entre semana porque trabajo hasta tarde, entonces sería el mismo sábado, si se puede a las once de la mañana con Ana, que me la recomendaron mucho. Bueno, quedo pendiente, muchas gracias.

**Asistente:** Hola Ramiro, con gusto te ayudamos. ✂️ Ya revisé y el sábado 19 de diciembre a las *11:00 a. m.* con Ana está libre para el *Corte + barba* (50 min, $40.000 COP).  
  
Para dejarte la cita, ¿me confirmas tu nombre y apellido completos? Así te envío el resumen para que lo revises y lo confirmes con el botón.

### voz-54

**Dicho:** Buenas, buenas. Habla Jairo Mendoza. Oiga, le cuento que yo soy cliente nuevo, nunca he ido allá, pero un amigo me pasó el número. Lo que pasa es que tengo el pelo muy largo y ya no me lo aguanto con este calor, entonces necesito un corte clásico, nada raro, normalito. Yo puedo el martes, el martes de la otra semana no, el de esta, el que viene, el martes veintidós. Y por la tarde, tipo cuatro y media de la tarde, si tienen con Beto mejor, porque mi amigo dice que Beto corta muy bien. Bueno, eso era todo, muchas gracias, quedo atento a lo que me digan.

**Transcripción:** Buenas, buenas. Habla Jairo Mendoza. Oiga, le cuento que yo soy cliente nuevo, nunca he ido allá, pero un amigo me pasó el número. Lo que pasa es que tengo el pelo muy largo y ya no me lo aguanto con este calor. Entonces necesito un corte clásico, nada raro, normalito. ¿Yo puedo el martes? El martes de la otra semana no, el de esta, el que viene, el martes 22. Y por la tarde, tipo cuatro y media de la tarde, si tienen con Beto mejor, porque mi amigo dice que Beto corta muy bien. Bueno, eso era todo. Muchas gracias, quedo atento a lo que me digan.

**Asistente:** Hola Jairo, qué gusto. 😊 Para el martes 22 de diciembre a las 4:30 p. m. tengo libre un *Corte clásico* con Beto, que dura 30 minutos y cuesta $25.000 COP.  
  
Revisa el resumen que te llega justo después y toca el botón para confirmarlo.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
martes 22 de diciembre, 4:30 p. m.  
Precio: $25.000 COP  
A nombre de: Jairo Mendoza

### voz-55

**Dicho:** Hola, ¿qué tal? Soy Liliana Cortés. Les escribo, bueno, les mando audio porque estoy manejando y no puedo escribir. Necesito un diseño de cejas, es que tengo una entrevista de trabajo el martes y quiero verme bien arreglada. Entonces yo había pensado en el lunes, el lunes veintiuno, por la tarde, como a las tres de la tarde, con Ana, porque leí que es ella la que hace las cejas. Si no se puede a esa hora me dicen y miramos otra. Ah, y otra cosita, ¿cuánto vale? Bueno, gracias, chao.

**Transcripción:** Hola, ¿qué tal? Soy Liliana Cortés. Les escribo, bueno, les mando audio porque estoy manejando y no puedo escribir. Necesito un diseño de cejas, es que tengo una entrevista de trabajo el martes y quiero verme bien arreglada. Entonces, yo había pensado en el lunes, el lunes 21 por la tarde, como a las 3 de la tarde, con Ana, porque leí que es ella la que hace las cejas. Si no se puede a esa hora, me dicen y miramos otra. Ah, y otra cosita, ¿cuánto vale? Bueno, gracias, chao.

**Asistente:** Revisa el resumen que te acabo de enviar y toca *Agendar* para confirmar. Todavía no queda reservado hasta que lo toques. 💅  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
lunes 21 de diciembre, 3:00 p. m.  
Precio: $12.000 COP  
A nombre de: Liliana Cortés

### voz-56

**Dicho:** Quiubo, quiubo, ¿bien o qué? Habla Yeison Holguín. Parce, mire, necesito una cita pa' un corte, pero que sea rapidito porque yo trabajo en construcción y salgo muy cansado. Entonces lo mejor es el viernes, o sea mañana, por la noche, a las siete de la noche, con Beto. Ah, y pues si me pueden hacer el corte normal, el clásico, no necesito nada más, ni barba ni nada, porque la barba me la arreglo yo mismo en la casa. Bueno, listo, quedo pendiente, muchas gracias, hágale pues.

**Transcripción:** Qubo, Qubo, bien o qué. Habla Jason Holguín. Parce, mire, necesito una cita para un corte, pero que sea rapidito porque yo trabajo en construcción y salgo muy cansado. Entonces lo mejor es el viernes, o sea mañana, por la noche, a las siete de la noche, con Beto. Ah, y pues si me pueden hacer el corte normal, el clásico, no necesito nada más, ni barba ni nada, porque la barba me la arreglo yo mismo en la casa. Bueno, listo, quedo pendiente. Muchas gracias, hágale pues.

**Asistente:** ¡Hola, Jason! 👋 Sí tenemos cupo para ti: el *corte clásico* con Beto este viernes 18 de diciembre a las 7:00 p. m. (dura unos 30 minutos, $25.000 COP).  
  
Revisa el resumen que te acabo de enviar y toca el botón para confirmar. Recuerda que puedes cancelar o cambiar la hora hasta 4 horas antes. 💈  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
viernes 18 de diciembre, 7:00 p. m.  
Precio: $25.000 COP  
A nombre de: Jason Holguín

### voz-57

**Dicho:** Hola, soy Marcela Duarte. ¿Tienen corte el lunes a las cuatro y media de la tarde con Ana?

**Transcripción:** Hola, soy Marcela Duarte. ¿Tienen corte el lunes a las cuatro y media de la tarde con Ana?

**Asistente:** ¡Hola Marcela! 😊 Sí, el lunes 21 de diciembre hay cupo con Ana para *Corte clásico* a las *4:30 p. m.* (dura 30 min, $25.000 COP).  
  
¿Me confirmas tu nombre y apellido para dejar la cita a tu nombre? Así te envío el resumen para que lo revises y toques el botón de agendar.

### voz-58

**Dicho:** Buenas, soy Ignacio Plata, barba pasado mañana a las cuatro de la tarde con Beto.

**Transcripción:** Buenas, soy Ignacio Plata. Barba pasado mañana a las cuatro de la tarde con Beto.

**Asistente:** Revisa el resumen que te acabo de enviar y toca el botón *Agendar* para confirmar tu cita. Recuerda que puedes cancelar o cambiar hasta 4 horas antes. 💈  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Beto  
sábado 19 de diciembre, 4:00 p. m.  
Precio: $18.000 COP  
A nombre de: Ignacio Plata

### voz-59

**Dicho:** Hola, soy Samuel Correa. Corte y barba el martes a las doce del día con Beto.

**Transcripción:** Hola, soy Samuel Correa, corte y barba el martes a las doce del día con Beto.

**Asistente:** Hola Samuel, 👋 el martes 22 de diciembre a las 12:00 con Beto está libre para *Corte + barba* (50 min, $40.000 COP).  
  
¿Te lo dejo agendado? Antes necesito confirmar tu nombre y apellido: ya lo tengo como Samuel Correa, ¿es correcto?

### voz-60

**Dicho:** Hola, soy Tatiana Rendón, quiero cejas mañana a las doce y media con Ana.

**Transcripción:** Hola, soy Tatiana Rendón, quiero cejas mañana a las doce y media con Ana.

**Asistente:** Ya avisé al equipo para que una persona del negocio te responda por aquí. Mientras tanto, el horario de mañana a las 12:30 con Ana está libre, pero todavía no queda reservado. Si quieres volver a hablar conmigo, escribe *INICIAR*.
