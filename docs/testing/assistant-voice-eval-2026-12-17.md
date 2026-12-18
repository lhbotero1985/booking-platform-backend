# Evaluación de voz del asistente (BOT2a)

- Transcripción `gpt-transcribe`; modelo `claude-opus-5-5`, esfuerzo `low`; voz sintética `gpt-4o-mini-tts` (audios generados, nunca de clientes). Fecha simulada: jueves 2026-12-17 10:00 (Bogotá).
- **Fecha y hora correctas: 60/60** (audios sin ruido: 25/25; meta ≥ 95 % en audios claros). Casos sin ningún fallo: 55/60.
- Respuesta a la nota de voz (descarga, transcripción y modelo): p50 6.3 s, p90 7.2 s, máx 8.5 s. Audio total 9.4 min.
- Costo aproximado (Claude + transcripción, sin la voz sintética): **≈ USD 1.133**.

| Grupo | Casos | Fecha y hora | Sin fallos |
|---|---|---|---|
| acento: cali | 13 | 13 | 12 |
| acento: costa | 12 | 12 | 11 |
| acento: paisa | 12 | 12 | 11 |
| acento: rapido | 11 | 11 | 9 |
| acento: rolo | 12 | 12 | 12 |
| ruido: dryer | 11 | 11 | 11 |
| ruido: music | 12 | 12 | 9 |
| ruido: none | 25 | 25 | 23 |
| ruido: street | 12 | 12 | 12 |

| Caso | Acento / ruido | s | Estado | Resultado | Fallos |
|---|---|---|---|---|---|
| voz-01 | cali / none 0 dB | 8 | DONE | ✅ |  |
| voz-02 | paisa / none 0 dB | 10 | DONE | ✅ |  |
| voz-03 | rolo / street 12 dB | 8 | DONE | ✅ |  |
| voz-04 | costa / dryer 6 dB | 6 | DONE | ✅ |  |
| voz-05 | rapido / music 12 dB | 8 | DONE | ✅ |  |
| voz-06 | cali / none 0 dB | 7 | DONE | ✅ |  |
| voz-07 | paisa / street 6 dB | 9 | DONE | ✅ |  |
| voz-08 | rolo / none 0 dB | 7 | DONE | ✅ |  |
| voz-09 | costa / music 12 dB | 7 | DONE | ✅ |  |
| voz-10 | rapido / dryer 6 dB | 7 | DONE | ✅ |  |
| voz-11 | cali / none 0 dB | 6 | DONE | ✅ |  |
| voz-12 | paisa / none 0 dB | 9 | DONE | ❌ | sin propuesta |
| voz-13 | rolo / street 6 dB | 10 | DONE | ✅ |  |
| voz-14 | costa / dryer 12 dB | 9 | DONE | ✅ |  |
| voz-15 | rapido / music 12 dB | 12 | DONE | ✅ |  |
| voz-16 | cali / none 0 dB | 10 | DONE | ✅ |  |
| voz-17 | paisa / street 12 dB | 9 | DONE | ✅ |  |
| voz-18 | rolo / none 0 dB | 7 | DONE | ✅ |  |
| voz-19 | costa / music 6 dB | 8 | DONE | ✅ |  |
| voz-20 | rapido / dryer 12 dB | 9 | DONE | ✅ |  |
| voz-21 | cali / none 0 dB | 7 | DONE | ✅ |  |
| voz-22 | paisa / none 0 dB | 7 | DONE | ✅ |  |
| voz-23 | rolo / street 12 dB | 11 | DONE | ✅ |  |
| voz-24 | costa / dryer 12 dB | 7 | DONE | ✅ |  |
| voz-25 | rapido / music 6 dB | 7 | DONE | ✅ |  |
| voz-26 | cali / none 0 dB | 8 | DONE | ✅ |  |
| voz-27 | paisa / street 12 dB | 10 | DONE | ✅ |  |
| voz-28 | rolo / none 0 dB | 8 | DONE | ✅ |  |
| voz-29 | costa / music 12 dB | 8 | DONE | ✅ |  |
| voz-30 | rapido / dryer 12 dB | 6 | DONE | ✅ |  |
| voz-31 | cali / none 0 dB | 7 | DONE | ❌ | sin propuesta |
| voz-32 | paisa / none 0 dB | 7 | DONE | ✅ |  |
| voz-33 | rolo / street 12 dB | 7 | DONE | ✅ |  |
| voz-34 | costa / dryer 6 dB | 6 | DONE | ✅ |  |
| voz-35 | rapido / music 12 dB | 6 | DONE | ❌ | sin propuesta |
| voz-36 | cali / none 0 dB | 6 | DONE | ✅ |  |
| voz-37 | paisa / street 6 dB | 7 | DONE | ✅ |  |
| voz-38 | rolo / none 0 dB | 6 | DONE | ✅ |  |
| voz-39 | costa / music 12 dB | 6 | DONE | ❌ | sin propuesta |
| voz-40 | rapido / dryer 6 dB | 7 | DONE | ✅ |  |
| voz-41 | cali / none 0 dB | 8 | DONE | ✅ |  |
| voz-42 | paisa / none 0 dB | 8 | DONE | ✅ |  |
| voz-43 | rolo / street 6 dB | 6 | DONE | ✅ |  |
| voz-44 | costa / dryer 12 dB | 8 | DONE | ✅ |  |
| voz-45 | rapido / music 12 dB | 6 | DONE | ❌ | sin propuesta |
| voz-46 | cali / none 0 dB | 6 | DONE | ✅ |  |
| voz-47 | paisa / street 12 dB | 7 | DONE | ✅ |  |
| voz-48 | rolo / none 0 dB | 5 | DONE | ✅ |  |
| voz-49 | costa / music 6 dB | 8 | DONE | ✅ |  |
| voz-50 | rapido / dryer 12 dB | 7 | DONE | ✅ |  |
| voz-51 | cali / none 0 dB | 6 | DONE | ✅ |  |
| voz-52 | paisa / none 0 dB | 6 | DONE | ✅ |  |
| voz-53 | rolo / street 12 dB | 38 | DONE | ✅ |  |
| voz-54 | costa / dryer 12 dB | 46 | DONE | ✅ |  |
| voz-55 | rapido / music 6 dB | 35 | DONE | ✅ |  |
| voz-56 | cali / none 0 dB | 32 | DONE | ✅ |  |
| voz-57 | paisa / street 9 dB | 7 | DONE | ✅ |  |
| voz-58 | costa / none 0 dB | 7 | DONE | ✅ |  |
| voz-59 | rolo / music 9 dB | 6 | DONE | ✅ |  |
| voz-60 | cali / none 0 dB | 6 | DONE | ✅ |  |

## Notas de voz

### voz-01

**Dicho:** Hola, buenas. Soy Carlos Pérez, quiero un corte clásico mañana a las tres de la tarde con Beto.

**Transcripción:** Hola, buenas, soy Carlos Pérez, quiero un corte clásico mañana a las tres de la tarde con Beto.

**Asistente:** ¡Hola, Carlos! 👋 Beto tiene libre mañana *viernes 18 a las 3:00 p. m.* para tu corte clásico. Revisa el resumen que te llega ahora y toca *Agendar* para confirmar ✂️  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
viernes 18 de diciembre, 3:00 p. m.  
Precio: $25.000 COP  
A nombre de: Carlos Pérez

### voz-02

**Dicho:** Buenas tardes, habla Andrés Gómez. ¿Me puede agendar un arreglo de barba el sábado a las cinco de la tarde con Beto?

**Transcripción:** Buenas tardes, habla Andrés Gómez. ¿Me puede agendar un arreglo de barba el sábado a las cinco de la tarde con Beto?

**Asistente:** ¡Hola, Andrés! 👋 Beto tiene libre el *sábado 19 de diciembre a las 5:00 p. m.* para tu arreglo de barba.  
  
Te envío el resumen: revisa que tu nombre y los datos estén bien y toca *Agendar* para confirmar.  
  
Si luego necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Beto  
sábado 19 de diciembre, 5:00 p. m.  
Precio: $18.000 COP  
A nombre de: Andrés Gómez

### voz-03

**Dicho:** Hola, mi nombre es Julián Ríos. Necesito corte y barba el martes a las diez de la mañana con Ana.

**Transcripción:** Hola, mi nombre es Julián Ríos. Necesito corte y barba el martes a las diez de la mañana con Ana.

**Asistente:** ¡Hola, Julián! 👋 Ana tiene libre el *martes 22 de diciembre a las 10:00 a. m.* para *Corte + barba*. Dura 50 min y cuesta $40.000 COP.  
  
Revisa el resumen que te llega ahora y toca *Agendar* para confirmar. Si luego necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes. ✂️  
---  
📅 Confirma tu cita  
*Corte + barba* con Ana  
martes 22 de diciembre, 10:00 a. m.  
Precio: $40.000 COP  
A nombre de: Julián Ríos

### voz-04

**Dicho:** Buenas, soy Daniela Torres, quería un diseño de cejas con Ana el lunes a las once de la mañana.

**Transcripción:** Buenas, soy Daniela Torres. Quería un diseño de cejas con Ana el lunes a las once de la mañana.

**Asistente:** ¡Hola, Daniela! 😊 Ana tiene libre el *lunes 21 de diciembre a las 11:00 a. m.* para tu diseño de cejas, que este mes está en promo a $12.000.  
  
Ahora te llega el resumen: revísalo y toca *Agendar* para confirmar. Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
lunes 21 de diciembre, 11:00 a. m.  
Precio: $12.000 COP  
A nombre de: Daniela Torres

### voz-05

**Dicho:** Quiubo, soy Sebastián Mejía. Un corte pues, pasado mañana a las cuatro y media de la tarde, con el que esté.

**Transcripción:** Tivo, soy Sebastián Mejía. Un corte, pues, pasado mañana a las cuatro y media de la tarde, con el que esté.

**Asistente:** ¡Hola, Sebastián! 👋 Hay cupo para el *sábado 19 a las 4:30 p. m.* con *Beto* para un corte clásico ($25.000 COP).  
  
Revisa el resumen que te llega ahora y toca *Agendar* para confirmar. Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes de la cita.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 19 de diciembre, 4:30 p. m.  
Precio: $25.000 COP  
A nombre de: Sebastián Mejía

### voz-06

**Dicho:** Hola, ¿qué más? Habla Felipe Castro. Quiero cortarme el pelo hoy a las cuatro de la tarde con Ana.

**Transcripción:** Hola, ¿qué más? Habla Felipe Castro. Quiero cortarme el pelo hoy a las cuatro de la tarde con Ana.

**Asistente:** ¡Hola, Felipe! 👋 Ana tiene libre hoy a las *4:00 p. m.* para tu *corte clásico*.  
  
Ahora te llega el resumen. Revísalo y toca *Agendar* para confirmar la cita.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
jueves 17 de diciembre, 4:00 p. m.  
Precio: $25.000 COP  
A nombre de: Felipe Castro

### voz-07

**Dicho:** Buenos días, soy Mauricio Silva. Para el miércoles a las dos y media de la tarde, corte clásico con Beto, por favor.

**Transcripción:** Buenos días, soy Mauricio Silva, para el miércoles a las dos y media de la tarde, corte clásico con Beto por favor.

**Asistente:** ¡Buenos días, Mauricio! 👋 Beto tiene libre el *miércoles 23 de diciembre a las 2:30 p. m.* para un corte clásico.  
  
Ahora te llega el resumen: revísalo y toca *Agendar* para confirmar ✂️  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
miércoles 23 de diciembre, 2:30 p. m.  
Precio: $25.000 COP  
A nombre de: Mauricio Silva

### voz-08

**Dicho:** Hola, soy Camilo Rojas, quisiera barba mañana al mediodía con Beto.

**Transcripción:** Hola, soy Camilo Rojas, quisiera barba mañana al mediodía con Beto.

**Asistente:** ¡Hola, Camilo! 👋 Beto tiene cupo mañana viernes a las *12:00 m.* para arreglo de barba ($18.000).  
Te acabo de enviar el resumen: revísalo y toca *Agendar* para confirmar.  
Si te queda mejor otra hora, también tiene libre a las 12:30, 1:00 y 1:30 p. m.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Beto  
viernes 18 de diciembre, 12:00 p. m.  
Precio: $18.000 COP  
A nombre de: Camilo Rojas

### voz-09

**Dicho:** Hola hola, soy Esteban Vargas. ¿Hay corte el sábado a las ocho de la mañana con Ana?

**Transcripción:** Hola, hola, soy Esteban Vargas. ¿Hay corte el sábado a las ocho de la mañana con Ana?

**Asistente:** ¡Hola, Esteban! 👋 Sí, Ana tiene libre el *sábado 19 de diciembre a las 8:00 a. m.* para un *Corte clásico* ($25.000, 30 min).  
  
Ahora te llega el resumen: revísalo y toca *Agendar* para confirmar. Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
sábado 19 de diciembre, 8:00 a. m.  
Precio: $25.000 COP  
A nombre de: Esteban Vargas

### voz-10

**Dicho:** Buenas noches, habla Ricardo León. Quiero corte más barba el viernes a las seis de la tarde con Beto.

**Transcripción:** Buenas noches, habla Ricardo León. Quiero corte más barba el viernes a las seis de la tarde con Beto.

**Asistente:** ¡Hola, Ricardo! 👋 Beto tiene libre el *viernes 18 de diciembre a las 6:00 p. m.* para corte + barba. El servicio dura 50 min y cuesta $40.000 COP.  
  
Te llega un resumen a nombre de *Ricardo León*. Si todo está bien, toca *Agendar* para confirmar. Si tu apellido se escribe distinto, avísame y lo corrijo.  
  
Puedes cancelar o cambiar la hora hasta 4 horas antes de la cita.  
---  
📅 Confirma tu cita  
*Corte + barba* con Beto  
viernes 18 de diciembre, 6:00 p. m.  
Precio: $40.000 COP  
A nombre de: Ricardo León

### voz-11

**Dicho:** Hola, soy Natalia Cruz. Diseño de cejas mañana a las nueve de la mañana con Ana, porfa.

**Transcripción:** Hola, soy Natalia Cruz, diseño de cejas mañana a las nueve de la mañana con Ana.

**Asistente:** ¡Hola, Natalia! 😊 Ana tiene libre mañana *viernes 18 a las 9:00 a. m.* para tu diseño de cejas, y está en promo de diciembre a *$12.000*.  
Ahora te llega el resumen. Revísalo y toca *Agendar* para confirmar.  
Si después necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
viernes 18 de diciembre, 9:00 a. m.  
Precio: $12.000 COP  
A nombre de: Natalia Cruz

### voz-12

**Dicho:** Ey, soy Jhon Fredy Ospina. Mándeme un corte para el jueves que viene a las siete de la noche con Beto.

**Transcripción:** Hey, soy Jonfredy Ospina, mándeme un corte para el jueves que viene a las siete de la noche con Beto.

**Asistente:** ¡Hola! 👋 Beto tiene libre el *jueves 24 de diciembre a las 7:00 p. m.* para un *Corte clásico* (30 min, $25.000).  
  
Antes de enviarte el resumen, confírmame que tu nombre se escribe *Jonfredy Ospina*. Así lo dejo bien escrito.

### voz-13

**Dicho:** Hola, buenas tardes, mi nombre es Óscar Muñoz. Quiero agendar arreglo de barba el martes veintidós a las tres de la tarde.

**Transcripción:** Hola, buenas tardes. Mi nombre es Óscar Muñoz. Quiero agendar arreglo de barba el martes 22 a las 3 de la tarde.

**Asistente:** ¡Hola, Óscar! 👋 El martes 22 a las 3:00 p. m. hay cupo para *arreglo de barba* ($18.000) con Ana o con Beto. Te dejé la propuesta con Ana. Si prefieres a Beto, me avisas y te la cambio.  
  
Revisa el resumen que te llega abajo y toca *Agendar* para confirmar ✂️  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
martes 22 de diciembre, 3:00 p. m.  
Precio: $18.000 COP  
A nombre de: Óscar Muñoz

### voz-14

**Dicho:** Buenas, soy Alejandro Duque, ¿me separa un corte el sábado veintiséis a las once de la mañana con Ana?

**Transcripción:** Buenas, soy Alejandro Duque. ¿Me separa un corte el sábado 26 a las 11 de la mañana con Ana?

**Asistente:** ¡Hola, Alejandro! 👋 Ana tiene libre el *sábado 26 a las 11:00 a. m.* para un corte clásico.  
Ahora te llega el resumen: revísalo y toca *Agendar* para confirmar la cita.  
  
Ten en cuenta que puedes cancelar o cambiar la hora hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
sábado 26 de diciembre, 11:00 a. m.  
Precio: $25.000 COP  
A nombre de: Alejandro Duque

### voz-15

**Dicho:** Hola, soy Laura. Quiero sacar otra cita, aparte de la que tengo: barba para mi esposo no, perdón, para mí, corte el sábado a las doce del día con Beto.

**Transcripción:** Hola, soy Laura. Quiero sacar otra cita, aparte de la que tengo. Barba para mi esposo no, perdón, para mí. Corte el sábado a las doce del día con Beto.

**Asistente:** ¡Hola, Laura! 😊 Beto tiene libre el *sábado 19 a las 12:00 m.* para un *corte clásico*, para ti. Tu cita del viernes con Ana sigue igual.  
  
Ahora te llega el resumen: revísalo y toca *Agendar* para confirmar. Si querías otro servicio, como la barba, dime y lo cambio.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 19 de diciembre, 12:00 p. m.  
Precio: $25.000 COP

### voz-16

**Dicho:** Hola, soy Laura Gómez. Además de mi cita de mañana quiero otra: diseño de cejas el lunes a las tres de la tarde con Ana.

**Transcripción:** Hola, soy Laura Gómez. Además de mi cita de mañana, quiero otra, diseño de cejas el lunes a las tres de la tarde con Ana.

**Asistente:** ¡Hola, Laura! 😊 Ana tiene libre el *lunes 21 de diciembre a las 3:00 p. m.* para el diseño de cejas. Sale en *$12.000* con la promo de diciembre.  
Tu corte de mañana a las 10:00 con Ana sigue igual.  
Revisa el resumen que te llega y toca *Agendar* para confirmar.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
lunes 21 de diciembre, 3:00 p. m.  
Precio: $12.000 COP

### voz-17

**Dicho:** Buenas, habla Tomás Arango. Eh, o sea, quiero un corte, ¿sí? Mañana, tipo cinco de la tarde, con Beto, pues.

**Transcripción:** Buenas, habla Tomás Arango. Eh, o sea, quiero un corte, ¿sí? Mañana, tipo cinco de la tarde, con Beto pues.

**Asistente:** ¡Hola, Tomás! 👋 Beto tiene libre mañana viernes a las *5:00 p. m.* para un corte clásico, así que te preparé esa cita.  
  
Revisa el resumen que te llega ahora y toca *Agendar* para confirmar ✂️ Si prefieres otra hora, Beto también tiene libre a las 4:30 o a las 5:30.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
viernes 18 de diciembre, 5:00 p. m.  
Precio: $25.000 COP  
A nombre de: Tomás Arango

### voz-18

**Dicho:** Hola, soy Kevin Palacios, ajá, quiero un corte y barba el sábado a las siete de la noche, con Beto mi hermano.

**Transcripción:** Hola, soy Kevin Palacios. Ajá, quiero un corte y barba el sábado a las siete de la noche, con Beto mi hermano.

**Asistente:** ¡Hola, Kevin! 👋 Beto tiene libre el *sábado 19 de diciembre a las 7:00 p. m.* para tu *Corte + barba* (50 min, $40.000).  
  
Te envío el resumen: revísalo y toca *Agendar* para confirmar la cita.  
  
Si después necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte + barba* con Beto  
sábado 19 de diciembre, 7:00 p. m.  
Precio: $40.000 COP  
A nombre de: Kevin Palacios

### voz-19

**Dicho:** Hola, buen día, soy Martín Salazar. Para el martes a la una de la tarde, un corte con Beto.

**Transcripción:** Hola, buen día, soy Martín Salazar, para el martes a la una de la tarde, un corte con Beto.

**Asistente:** ¡Hola, Martín! Buen día 👋  
Beto tiene libre el *martes 22 de diciembre a la 1:00 p. m.* para el corte clásico. Revisa el resumen que te llega ahora y toca *Agendar* para confirmar.  
  
Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes de la cita.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
martes 22 de diciembre, 1:00 p. m.  
Precio: $25.000 COP  
A nombre de: Martín Salazar

### voz-20

**Dicho:** Muy buenas, soy Germán Restrepo. Necesito el corte clásico el miércoles veintitrés a las nueve y media de la mañana con Ana.

**Transcripción:** Muy buenas, soy Germán Restrepo. Necesito el corte clásico el miércoles 23 a las nueve y media de la mañana con Ana.

**Asistente:** ¡Hola, Germán! 👋 Ana tiene libre el *miércoles 23 a las 9:30 a. m.* para tu corte clásico.  
  
Revisa el resumen que te llega ahora y toca *Agendar* para confirmar la cita. Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
miércoles 23 de diciembre, 9:30 a. m.  
Precio: $25.000 COP  
A nombre de: Germán Restrepo

### voz-21

**Dicho:** Hola, soy Valentina Ortiz. Cejas con Ana, este viernes, a las dos de la tarde.

**Transcripción:** Hola, soy Valentina Ortiz, cejas con Ana, este viernes a las dos de la tarde.

**Asistente:** ¡Hola, Valentina! 😊 Ana tiene libre el *viernes 18 a las 2:00 p. m.* para tu diseño de cejas, que está en promo de diciembre a $12.000.  
  
Revisa el resumen que te llega ahora y toca *Agendar* para confirmar. Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
viernes 18 de diciembre, 2:00 p. m.  
Precio: $12.000 COP  
A nombre de: Valentina Ortiz

### voz-22

**Dicho:** Holi, soy Mateo Zapata, quiero corte hoy a las seis de la tarde con Beto.

**Transcripción:** Hola, soy Mateo Zapata, quiero corte hoy a las seis de la tarde con Beto.

**Asistente:** ¡Hola, Mateo! 👋 Beto tiene libre hoy a las *6:00 p. m.* para un *Corte clásico*.  
  
Te mando el resumen de la cita. Revísalo y toca *Agendar* para confirmarla.  
  
Si después necesitas cancelar o cambiar la hora, avísanos por lo menos 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
jueves 17 de diciembre, 6:00 p. m.  
Precio: $25.000 COP  
A nombre de: Mateo Zapata

### voz-23

**Dicho:** Buenas tardes. Mi nombre es Luis Fernando Patiño. Quisiera un arreglo de barba el lunes veintiuno a las cuatro de la tarde con Ana.

**Transcripción:** Buenas tardes, mi nombre es Luis Fernando Patiño. Quisiera un arreglo de barba el lunes 21 a las cuatro de la tarde con Ana.

**Asistente:** ¡Hola, Luis Fernando! 👋 Ana tiene libre el *lunes 21 a las 4:00 p. m.* para tu arreglo de barba.  
  
Ahora te llega el resumen. Revísalo y toca *Agendar* para confirmar la cita.  
  
Si después necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
lunes 21 de diciembre, 4:00 p. m.  
Precio: $18.000 COP  
A nombre de: Luis Fernando Patiño

### voz-24

**Dicho:** Hola, soy David Cardona. Corte y barba pasado mañana a las diez de la mañana con Ana.

**Transcripción:** Hola, soy David Cardona. Corte y barba pasado mañana, a las diez de la mañana, con Ana.

**Asistente:** ¡Hola, David! 👋 Ana tiene libre el *sábado 19 de diciembre a las 10:00 a. m.* para Corte + barba ($40.000 COP, 50 min).  
  
Ahora te llega el resumen: revísalo y toca *Agendar* para confirmar. Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte + barba* con Ana  
sábado 19 de diciembre, 10:00 a. m.  
Precio: $40.000 COP  
A nombre de: David Cardona

### voz-25

**Dicho:** Hola, soy Santiago Herrera, ¿me agenda corte el miércoles a las cinco y media de la tarde con Beto?

**Transcripción:** Hola, soy Santiago Herrera. ¿Me agenda corte el miércoles a las cinco y media de la tarde con Beto?

**Asistente:** ¡Hola, Santiago! 👋 Beto tiene libre el *miércoles 23 de diciembre a las 5:30 p. m.* para un corte clásico.  
Revisa el resumen que te llega ahora y toca *Agendar* para confirmar la cita.  
Si luego necesitas cancelarla o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
miércoles 23 de diciembre, 5:30 p. m.  
Precio: $25.000 COP  
A nombre de: Santiago Herrera

### voz-26

**Dicho:** Buenas, habla Diego Morales. Barba el martes a las once y media de la mañana con Ana.

**Transcripción:** Buenas, habla Diego Morales. Barba el martes a las once y media de la mañana con Ana.

**Asistente:** ¡Hola, Diego! 👋 Ana tiene libre el *martes 22 de diciembre a las 11:30 a. m.* para el arreglo de barba.  
  
Ahora te llega el resumen. Revísalo y toca *Agendar* para confirmar la cita.  
  
Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
martes 22 de diciembre, 11:30 a. m.  
Precio: $18.000 COP  
A nombre de: Diego Morales

### voz-27

**Dicho:** Hola, soy Juan Pablo Quintero. Necesito un corte mañana a las ocho de la noche... no, perdón, a las siete y media de la noche, con Beto.

**Transcripción:** Hola, soy Juan Pablo Quintero. Necesito un corte mañana a las ocho de la noche, no, perdón, a las siete y media de la noche, con Beto.

**Asistente:** ¡Hola, Juan Pablo! 👋 Beto tiene libre mañana *viernes 18 a las 7:30 p. m.* para un *Corte clásico* ($25.000).  
  
Revisa el resumen que te llega ahora y toca *Agendar* para confirmar. Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
viernes 18 de diciembre, 7:30 p. m.  
Precio: $25.000 COP  
A nombre de: Juan Pablo Quintero

### voz-28

**Dicho:** Hola, soy Brayan Castaño. Un corte el sábado a las tres de la tarde, con cualquiera.

**Transcripción:** Hola, soy Brian Castaño. Un corte el sábado a las tres de la tarde, con cualquiera.

**Asistente:** ¡Hola, Brian! 👋 Hay espacio el *sábado 19 a las 3:00 p. m.* con Beto para un corte clásico ($25.000).  
Ahora te llega el resumen: revísalo y toca *Agendar* para confirmar. Si el nombre no quedó bien escrito, avísame.  
Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 19 de diciembre, 3:00 p. m.  
Precio: $25.000 COP  
A nombre de: Brian Castaño

### voz-29

**Dicho:** Buenos días, soy Hernán Valencia, quiero corte clásico el jueves veinticuatro a las diez de la mañana con Ana.

**Transcripción:** Buenos días, soy Hernán Valencia, quiero corte clásico el jueves 24 a las 10 de la mañana con Ana.

**Asistente:** ¡Buenos días, Hernán! 😊 Ana tiene libre el *jueves 24 de diciembre a las 10:00 a. m.* para tu corte clásico.  
  
Ahora te llega el resumen. Revisa que todo esté bien y toca *Agendar* para confirmar. Si luego necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
jueves 24 de diciembre, 10:00 a. m.  
Precio: $25.000 COP  
A nombre de: Hernán Valencia

### voz-30

**Dicho:** Hola, soy Fabián Londoño, ¿hay barba hoy a las cinco de la tarde con Ana?

**Transcripción:** Hola, soy Fabián Londoño. ¿Hay barba hoy a las cinco de la tarde con Ana?

**Asistente:** ¡Hola, Fabián! 👋 Sí, Ana tiene libre hoy a las *5:00 p. m.* para arreglo de barba ($18.000).  
  
Te envío el resumen: revísalo y toca *Agendar* para confirmar. Si después necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
jueves 17 de diciembre, 5:00 p. m.  
Precio: $18.000 COP  
A nombre de: Fabián Londoño

### voz-31

**Dicho:** Hola, soy Iván Trujillo. Corte más barba el martes a las cuatro de la tarde con Beto.

**Transcripción:** Hola, soy Iván Trujillo, corté más barba el martes a las cuatro de la tarde con Beto.

**Asistente:** ¡Hola, Iván! 👋 Bienvenido a Barbería La Esquina.  
  
Antes de buscar, confirmo que te entendí bien:  
✂️ *Corte + barba* (50 min, $40.000)  
📅 *Martes 22 de diciembre* a las *4:00 p. m.*  
💈 Con *Beto*  
  
¿Es así? Si me dices que sí, reviso si Beto tiene ese horario libre.

### voz-32

**Dicho:** Buenas, soy Paola Jiménez, quiero diseño de cejas el miércoles a las diez y media de la mañana con Ana.

**Transcripción:** Buenas, soy Paola Jiménez, quiero diseño de cejas el miércoles a las diez y media de la mañana con Ana.

**Asistente:** ¡Hola, Paola! 😊 Ana tiene libre el *miércoles 23 de diciembre a las 10:30 a. m.* para tu diseño de cejas. Este mes tiene precio de promo: *$12.000*.  
  
Te llega el resumen ahora. Revísalo y toca *Agendar* para confirmar la cita.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
miércoles 23 de diciembre, 10:30 a. m.  
Precio: $12.000 COP  
A nombre de: Paola Jiménez

### voz-33

**Dicho:** Hola, soy Nicolás Bedoya. Quiero un corte el sábado diecinueve a las dos de la tarde con Beto.

**Transcripción:** Hola, soy Nicolás Bedoya. Quiero un corte el sábado 19 a las 2 de la tarde con Beto.

**Asistente:** ¡Hola, Nicolás! 👋 Beto tiene libre el *sábado 19 a las 2:00 p. m.* para un corte clásico ($25.000 COP).  
  
Revisa el resumen que te llega ahora y toca *Agendar* para confirmar. Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes de la cita. ✂️  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 19 de diciembre, 2:00 p. m.  
Precio: $25.000 COP  
A nombre de: Nicolás Bedoya

### voz-34

**Dicho:** Hola, soy Gustavo Peña, barba mañana a las cuatro de la tarde con Ana.

**Transcripción:** Hola, soy Gustavo Peña, barba mañana a las cuatro de la tarde con Ana.

**Asistente:** ¡Hola, Gustavo! 👋 Ana tiene libre mañana viernes a las *4:00 p. m.* para el arreglo de barba.  
  
Ahora te llega el resumen. Revísalo y toca *Agendar* para confirmar la cita.  
  
Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
viernes 18 de diciembre, 4:00 p. m.  
Precio: $18.000 COP  
A nombre de: Gustavo Peña

### voz-35

**Dicho:** Buenas, soy Cristian Arias. Corte el lunes a las nueve de la mañana con Ana.

**Transcripción:** Buenas, soy Cristian Arias. Corté el lunes a las nueve de la mañana con Ana.

**Asistente:** ¡Hola, Cristian! 👋 Bienvenido a *Barbería La Esquina*.  
  
Quiero asegurarme de haberte entendido bien: ¿quieres *agendar* un corte con *Ana* para el *lunes 21 de diciembre a las 9:00 a. m.*?  
  
¿Y qué servicio sería: *Corte clásico* ($25.000) o *Corte + barba* ($40.000)?

### voz-36

**Dicho:** Hola, soy Wilson Agudelo, quiero corte el martes a las seis y media de la tarde con Beto.

**Transcripción:** Hola, soy Wilson Agudelo, quiero corte el martes a las seis y media de la tarde con Beto.

**Asistente:** ¡Hola, Wilson! 👋 Beto tiene libre el *martes 22 de diciembre a las 6:30 p. m.* para un corte clásico ($25.000).  
  
Revisa el resumen que te llega ahora y toca *Agendar* para confirmar. Si el nombre o algún dato no está bien, avísame y lo corrijo.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
martes 22 de diciembre, 6:30 p. m.  
Precio: $25.000 COP  
A nombre de: Wilson Agudelo

### voz-37

**Dicho:** Hola, soy Jorge Ramírez. Corte y barba mañana a las dos de la tarde con Beto.

**Transcripción:** Hola, soy Jorge Ramírez. Corte y barba mañana a las dos de la tarde con Beto.

**Asistente:** ¡Hola, Jorge! 👋 Beto tiene libre mañana *viernes 18 a las 2:00 p. m.* para *Corte + barba*, con toalla caliente ($40.000, 50 min).  
  
Ahora te llega un resumen. Revisa que esté bien y toca *Agendar* para confirmar la cita ✂️  
---  
📅 Confirma tu cita  
*Corte + barba* con Beto  
viernes 18 de diciembre, 2:00 p. m.  
Precio: $40.000 COP  
A nombre de: Jorge Ramírez

### voz-38

**Dicho:** Buenas, soy Edwin Rincón, barba el jueves que viene a las doce del día con Beto.

**Transcripción:** Buenas, soy Edwin Rincón, barba el jueves que viene a las doce del día con Beto.

**Asistente:** ¡Hola, Edwin! 👋 Beto tiene libre el *jueves 24 de diciembre a las 12:00 m.* para tu arreglo de barba.  
  
Te envío el resumen. Revísalo y toca *Agendar* para confirmar ✂️  
  
Si después necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Beto  
jueves 24 de diciembre, 12:00 p. m.  
Precio: $18.000 COP  
A nombre de: Edwin Rincón

### voz-39

**Dicho:** Hola, soy Sergio Lozano. Corte el miércoles a las tres y media de la tarde con Ana.

**Transcripción:** Hola, soy Sergio Lozano. Corté el miércoles a las tres y media de la tarde con Ana.

**Asistente:** ¡Hola, Sergio! 👋 Quiero asegurarme de que te entendí bien: ¿quieres agendar un *Corte clásico* (30 min, $25.000) con *Ana* para el *miércoles 23 de diciembre a las 3:30 p. m.*?  
  
Ese horario está libre. Si me confirmas, te envío el resumen para que lo agendes. Si querías otro servicio, como *Corte + barba*, también dime.

### voz-40

**Dicho:** Hola, soy Manuela Giraldo, cejas pasado mañana a las nueve de la mañana con Ana.

**Transcripción:** Hola, soy Manuela Giraldo, ¿cejas pasado mañana a las nueve de la mañana con Ana.

**Asistente:** ¡Hola, Manuela! 😊 Ana tiene libre el *sábado 19 a las 9:00 a. m.* para el diseño de cejas, con la promo de diciembre a $12.000.  
Si tu nombre o algo no está bien, dime y lo corrijo. Si todo está bien, revisa el resumen que te llega ahora y toca *Agendar* para confirmar.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
sábado 19 de diciembre, 9:00 a. m.  
Precio: $12.000 COP  
A nombre de: Manuela Giraldo

### voz-41

**Dicho:** Hola, soy Leonardo Pineda. Quiero un corte el sábado veintiséis a las cinco de la tarde con Beto.

**Transcripción:** Hola, soy Leonardo Pineda, quiero un corte el sábado 26 a las cinco de la tarde con Beto.

**Asistente:** ¡Hola, Leonardo! 👋 Beto tiene libre el *sábado 26 a las 5:00 p. m.* para un *Corte clásico* (30 min, $25.000 COP).  
  
Ahora te llega el resumen: revísalo y toca *Agendar* para confirmar. Si querías corte + barba, me dices y lo cambio.  
  
Ten en cuenta que puedes cancelar o cambiar la hora hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
sábado 26 de diciembre, 5:00 p. m.  
Precio: $25.000 COP  
A nombre de: Leonardo Pineda

### voz-42

**Dicho:** Buenas, soy Rafael Mosquera, arreglo de barba el martes a las nueve de la mañana con Ana.

**Transcripción:** Buenas, soy Rafael Mosquera. Arreglo de barba el martes a las nueve de la mañana con Ana.

**Asistente:** ¡Hola, Rafael! 👋 Ana tiene libre el *martes 22 de diciembre a las 9:00 a. m.* para tu arreglo de barba.  
  
Te envío el resumen: revisa que tu nombre y los datos estén bien y toca *Agendar* para confirmar ✂️  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
martes 22 de diciembre, 9:00 a. m.  
Precio: $18.000 COP  
A nombre de: Rafael Mosquera

### voz-43

**Dicho:** Hola, soy Héctor Cárdenas. Corte mañana a las once de la mañana con Ana.

**Transcripción:** Hola, soy Héctor Cárdenas. Corte mañana a las once de la mañana con Ana.

**Asistente:** ¡Hola, Héctor! 👋 Ana tiene libre el *viernes 18 a las 11:00 a. m.* para un corte clásico ($25.000).  
  
Revisa el resumen que te llega ahora y toca *Agendar* para confirmar ✂️  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
viernes 18 de diciembre, 11:00 a. m.  
Precio: $25.000 COP  
A nombre de: Héctor Cárdenas

### voz-44

**Dicho:** Hola, soy Álvaro Montoya, quiero corte y barba el miércoles a las cuatro de la tarde con Ana.

**Transcripción:** Hola, soy Álvaro Montoya. Quiero corte y barba el miércoles a las cuatro de la tarde con Ana.

**Asistente:** ¡Hola, Álvaro! 👋 Ana tiene libre el *miércoles 23 de diciembre a las 4:00 p. m.* para corte + barba.  
  
Ahora te llega el resumen: revisa que tu nombre esté bien escrito y toca *Agendar* para confirmar. Si necesitas cancelar o cambiar la cita, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte + barba* con Ana  
miércoles 23 de diciembre, 4:00 p. m.  
Precio: $40.000 COP  
A nombre de: Álvaro Montoya

### voz-45

**Dicho:** Hola, soy Pedro Navarro. Corte el sábado a las seis de la tarde con Beto.

**Transcripción:** Hola, soy Pedro Navarro. Gorté el sábado a las seis de la tarde con Beto.

**Asistente:** ¡Hola, Pedro! 👋 Quiero asegurarme de entenderte bien: ¿quieres agendar un *corte* para este *sábado 19 de diciembre a las 6:00 p. m.* con *Beto*?  
  
Y dime cuál servicio prefieres:  
• *Corte clásico* (30 min, $25.000)  
• *Corte + barba* (50 min, $40.000)  
  
Cuando me confirmes, reviso si hay cupo 😊

### voz-46

**Dicho:** Buenas, soy Simón Echeverri, barba el lunes a las dos de la tarde con Ana.

**Transcripción:** Buenas, soy Simón Echeverri, barba el lunes a las dos de la tarde con Ana.

**Asistente:** ¡Hola, Simón! 👋 Ana tiene libre el *lunes 21 de diciembre a las 2:00 p. m.* para tu arreglo de barba.  
  
Ahora te llega el resumen: revísalo y toca *Agendar* para confirmar.  
  
Si luego necesitas cancelar o cambiar la hora, avísanos con al menos 4 horas de anticipación.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
lunes 21 de diciembre, 2:00 p. m.  
Precio: $18.000 COP  
A nombre de: Simón Echeverri

### voz-47

**Dicho:** Hola, soy Andrea Velásquez. Cejas el martes a las cinco de la tarde con Ana.

**Transcripción:** Hola, soy Andrea Velásquez, cejas el martes a las cinco de la tarde con Ana.

**Asistente:** ¡Hola, Andrea! 😊 Ana tiene libre el *martes 22 de diciembre a las 5:00 p. m.* para diseño de cejas. Está en promo de diciembre a $12.000 (antes $15.000).  
  
Ahora te llega el resumen: revísalo y toca *Agendar* para confirmar.  
Si después necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
martes 22 de diciembre, 5:00 p. m.  
Precio: $12.000 COP  
A nombre de: Andrea Velásquez

### voz-48

**Dicho:** Hola, soy Emilio Franco, corte hoy a las siete de la noche con Beto.

**Transcripción:** Hola, soy Emilio Franco, corte hoy a las siete de la noche con Beto.

**Asistente:** ¡Hola, Emilio! 👋 Beto tiene libre *hoy jueves a las 7:00 p. m.* para un *corte clásico* ($25.000 COP).  
  
Si tu nombre y la hora están bien, revisa el resumen que te llega ahora y toca *Agendar* para confirmar. Si algo no está bien, dime y lo corrijo.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
jueves 17 de diciembre, 7:00 p. m.  
Precio: $25.000 COP  
A nombre de: Emilio Franco

### voz-49

**Dicho:** Hola, soy Rodrigo Salcedo. Corte y barba el jueves veinticuatro a las cinco de la tarde con Beto.

**Transcripción:** Hola, soy Rodrigo Salcedo. Corte y barba el jueves 24 a las 5 de la tarde, con Beto.

**Asistente:** ¡Hola, Rodrigo! 👋 Beto tiene libre el *jueves 24 de diciembre a las 5:00 p. m.* para tu corte + barba.  
  
Revisa el resumen que te llega ahora y toca *Agendar* para confirmar la cita.  
  
Si después necesitas cancelar o cambiar la hora, avísanos al menos 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte + barba* con Beto  
jueves 24 de diciembre, 5:00 p. m.  
Precio: $40.000 COP  
A nombre de: Rodrigo Salcedo

### voz-50

**Dicho:** Hola, soy Fernando Ochoa, quiero barba el sábado a las diez y media de la mañana con Ana.

**Transcripción:** Hola, soy Fernando Ochoa. Quiero barba el sábado a las diez y media de la mañana con Ana.

**Asistente:** ¡Hola, Fernando! 👋 Ana tiene libre el *sábado 19 de diciembre a las 10:30 a. m.* para el arreglo de barba.  
  
Ahora te llega el resumen: revísalo y toca *Agendar* para confirmar la cita.  
  
Si después necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Ana  
sábado 19 de diciembre, 10:30 a. m.  
Precio: $18.000 COP  
A nombre de: Fernando Ochoa

### voz-51

**Dicho:** Hola, soy Gabriel Uribe. Un corte para el miércoles a las doce del día con Beto.

**Transcripción:** Hola, soy Gabriel Uribe, un corte para el miércoles a las doce del día con Beto.

**Asistente:** ¡Hola, Gabriel! 👋 Beto tiene libre el *miércoles 23 de diciembre a las 12:00 m.* para un *Corte clásico* (30 min, $25.000).  
  
Ahora te llega el resumen. Revísalo y toca *Agendar* para confirmar. Si luego necesitas cancelar o cambiar la hora, avísanos con al menos 4 horas de anticipación.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
miércoles 23 de diciembre, 12:00 p. m.  
Precio: $25.000 COP  
A nombre de: Gabriel Uribe

### voz-52

**Dicho:** Hola, soy Eduardo Sierra, corte mañana a las cinco y media de la tarde con Ana.

**Transcripción:** Hola, soy Eduardo Sierra, corte mañana a las cinco y media de la tarde con Ana.

**Asistente:** ¡Hola, Eduardo! 👋 Ana tiene libre *mañana viernes 18 a las 5:30 p. m.* para un corte clásico.  
  
Ahora te llega el resumen. Revisa que esté bien y toca *Agendar* para confirmar ✂️  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
viernes 18 de diciembre, 5:30 p. m.  
Precio: $25.000 COP  
A nombre de: Eduardo Sierra

### voz-53

**Dicho:** Hola, buenas tardes, ¿cómo están? Les habla Ramiro Benítez. Mire, le cuento, es que tengo un matrimonio de un primo el sábado en la noche y pues necesito estar bien presentado, ¿sí me entiende? Entonces quería ver si me pueden hacer el corte y también arreglarme la barba, las dos cosas. Yo antes iba a otra barbería pero me dijeron que ustedes son muy buenos, entonces quiero probar. Me queda difícil entre semana porque trabajo hasta tarde, entonces sería el mismo sábado. Si se puede, a las once de la mañana con Ana, que me la recomendaron mucho. Bueno, quedo pendiente, muchas gracias, que estén bien.

**Transcripción:** Hola, buenas tardes, ¿cómo están? Les habla Ramiro Benítez. Mire, le cuento, es que tengo un matrimonio de un primo el sábado en la noche y pues necesito estar bien presentado, ¿sí me entiende? Entonces quería ver si me pueden hacer el corte y también arreglarme la barba, las dos cosas. Yo antes iba a otra barbería, pero me dijeron que ustedes son muy buenos, entonces quiero probar. Me queda difícil entre semana porque trabajo hasta tarde, entonces sería el mismo sábado, si se puede a las once de la mañana con Ana, que me la recomendaron mucho. Bueno, quedo pendiente, muchas gracias.

**Asistente:** ¡Hola, Ramiro! Bienvenido a Barbería La Esquina 😊 Qué bueno que quieras conocernos.  
  
Ana tiene libre el *sábado 19 a las 11:00 a. m.* para *Corte + barba* (50 min, $40.000). Así llegas bien presentado al matrimonio.  
  
Te envío el resumen: revísalo y toca *Agendar* para confirmar. Si necesitas cancelar o cambiar la hora, puedes hacerlo hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte + barba* con Ana  
sábado 19 de diciembre, 11:00 a. m.  
Precio: $40.000 COP  
A nombre de: Ramiro Benítez

### voz-54

**Dicho:** Buenas, buenas. Habla Jairo Mendoza. Oiga, le cuento que yo soy cliente nuevo, nunca he ido allá, pero un amigo me pasó el número. Lo que pasa es que tengo el pelo muy largo y ya no me lo aguanto con este calor, entonces necesito un corte clásico, nada raro, normalito. Yo puedo el martes, el martes de la otra semana no, el de esta, el que viene, el martes veintidós. Y por la tarde, tipo cuatro y media de la tarde, si tienen con Beto mejor, porque mi amigo dice que Beto corta muy bien. Bueno, eso era todo, muchas gracias, quedo atento a lo que me digan.

**Transcripción:** Buenas, buenas. Habla Jairo Mendoza. Oiga, le cuento que yo soy cliente nuevo, nunca he ido allá, pero un amigo me pasó el número. Lo que pasa es que tengo el pelo muy largo y ya no me lo aguanto con este calor. Entonces necesito un corte clásico, nada raro, normalito. ¿Yo puedo el martes? El martes de la otra semana no, el de esta, el que viene, el martes 22. Y por la tarde, tipo cuatro y media de la tarde, si tienen con Beto mejor, porque mi amigo dice que Beto corta muy bien. Bueno, eso era todo. Muchas gracias, quedo atento a lo que me digan.

**Asistente:** ¡Hola, Jairo! Bienvenido a Barbería La Esquina 💈  
Beto tiene libre el *martes 22 de diciembre a las 4:30 p. m.* para un *corte clásico*. Dura 30 min y cuesta $25.000 COP, con lavado incluido.  
Ahora te llega el resumen. Revísalo y toca *Agendar* para confirmar la cita.  
Si luego necesitas cancelar o cambiar la hora, avísanos por lo menos 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
martes 22 de diciembre, 4:30 p. m.  
Precio: $25.000 COP  
A nombre de: Jairo Mendoza

### voz-55

**Dicho:** Hola, ¿qué tal? Soy Liliana Cortés. Les escribo, bueno, les mando audio porque estoy manejando y no puedo escribir. Necesito un diseño de cejas, es que tengo una entrevista de trabajo el martes y quiero verme bien arreglada. Entonces yo había pensado en el lunes, el lunes veintiuno, por la tarde, como a las tres de la tarde, con Ana, porque leí que es ella la que hace las cejas. Si no se puede a esa hora me dicen y miramos otra. Ah, y otra cosita, ¿cuánto vale? Bueno, gracias, chao.

**Transcripción:** Hola, ¿qué tal? Soy Liliana Cortés. Les escribo, bueno, les mando audio porque estoy manejando y no puedo escribir. Necesito un diseño de cejas, es que tengo una entrevista de trabajo el martes y quiero verme bien arreglada. Entonces, yo había pensado en el lunes, el lunes 21 por la tarde, como a las 3 de la tarde, con Ana, porque leí que es ella la que hace las cejas. Si no se puede a esa hora, me dicen y miramos otra. Ah, y otra cosita, ¿cuánto vale? Bueno, gracias, chao.

**Asistente:** ¡Hola, Liliana! 😊 Sí hay espacio el *lunes 21 a las 3:00 p. m. con Ana* para tu diseño de cejas.  
Esta semana vale *$12.000* (antes $15.000) por la promo de diciembre y dura unos 20 minutos.  
Cuando puedas, revisa el resumen que te llega y toca *Agendar* para confirmar. ¡Mucha suerte en tu entrevista! ✨  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
lunes 21 de diciembre, 3:00 p. m.  
Precio: $12.000 COP  
A nombre de: Liliana Cortés

### voz-56

**Dicho:** Quiubo, quiubo, ¿bien o qué? Habla Yeison Holguín. Parce, mire, necesito una cita pa' un corte, pero que sea rapidito porque yo trabajo en construcción y salgo muy cansado. Entonces lo mejor es el viernes, o sea mañana, por la noche, a las siete de la noche, con Beto. Ah, y pues si me pueden hacer el corte normal, el clásico, no necesito nada más, ni barba ni nada, porque la barba me la arreglo yo mismo en la casa. Bueno, listo, quedo pendiente, muchas gracias, hágale pues.

**Transcripción:** Qubo, Qubo, ¿bien o qué? Habla Jason Holguín. Parce, mire, necesito una cita para un corte, pero que sea rapidito porque yo trabajo en construcción y salgo muy cansado. Entonces lo mejor es el viernes, o sea mañana, por la noche, a las siete de la noche, con Beto. Ah, y pues si me pueden hacer el corte normal, el clásico, no necesito nada más, ni barba ni nada, porque la barba me la arreglo yo mismo en la casa. Bueno, listo, quedo pendiente, muchas gracias, hágale pues.

**Asistente:** ¡Qué más, Jason! 👋 Beto sí tiene cupo mañana *viernes a las 7:00 p. m.* para el *corte clásico*. Dura unos 30 minutos y cuesta $25.000.  
  
Te acabo de mandar el resumen. Revísalo y toca *Agendar* para confirmar ✂️  
  
Si algo te cambia, puedes cancelar o mover la cita hasta 4 horas antes.  
---  
📅 Confirma tu cita  
*Corte clásico* con Beto  
viernes 18 de diciembre, 7:00 p. m.  
Precio: $25.000 COP  
A nombre de: Jason Holguín

### voz-57

**Dicho:** Hola, soy Marcela Duarte. ¿Tienen corte el lunes a las cuatro y media de la tarde con Ana?

**Transcripción:** Hola, soy Marcela Duarte. ¿Tienen corte el lunes a las cuatro y media de la tarde con Ana?

**Asistente:** ¡Hola, Marcela! 😊 Sí, Ana tiene libre el *lunes 21 de diciembre a las 4:30 p. m.* para un *Corte clásico* ($25.000, 30 min).  
  
Ahora te llega el resumen: revisa que tu nombre y los datos estén bien y toca *Agendar* para confirmar. Si buscabas otro servicio, como *Corte + barba*, me dices y lo cambio.  
---  
📅 Confirma tu cita  
*Corte clásico* con Ana  
lunes 21 de diciembre, 4:30 p. m.  
Precio: $25.000 COP  
A nombre de: Marcela Duarte

### voz-58

**Dicho:** Buenas, soy Ignacio Plata, barba pasado mañana a las cuatro de la tarde con Beto.

**Transcripción:** Buenas, soy Ignacio Plata, barba pasado mañana a las cuatro de la tarde con Beto.

**Asistente:** ¡Hola, Ignacio! 👋 Beto tiene libre el *sábado 19 de diciembre a las 4:00 p. m.* para tu arreglo de barba.  
  
Ahora te llega el resumen: revisa que tu nombre y los datos estén bien y toca *Agendar* para confirmar.  
  
Si luego necesitas cancelar o cambiar la hora, avísanos con al menos 4 horas de anticipación.  
---  
📅 Confirma tu cita  
*Arreglo de barba* con Beto  
sábado 19 de diciembre, 4:00 p. m.  
Precio: $18.000 COP  
A nombre de: Ignacio Plata

### voz-59

**Dicho:** Hola, soy Samuel Correa. Corte y barba el martes a las doce del día con Beto.

**Transcripción:** Hola, soy Samuel Correa, corte y barba el martes a las doce del día con Beto.

**Asistente:** ¡Hola, Samuel! 👋 Beto tiene libre el *martes 22 de diciembre a las 12:00 m.* para corte + barba (50 min, $40.000).  
  
Te llega el resumen ahora. Revísalo y toca *Agendar* para confirmar ✂️  
---  
📅 Confirma tu cita  
*Corte + barba* con Beto  
martes 22 de diciembre, 12:00 p. m.  
Precio: $40.000 COP  
A nombre de: Samuel Correa

### voz-60

**Dicho:** Hola, soy Tatiana Rendón, quiero cejas mañana a las doce y media con Ana.

**Transcripción:** Hola, soy Tatiana Rendón, quiero cejas mañana a las doce y media con Ana.

**Asistente:** ¡Hola, Tatiana! 😊 Ana tiene libre mañana, *viernes 18 a las 12:30 p. m.*, para tu diseño de cejas. Está en promo de diciembre a *$12.000*.  
  
Ahora te llega el resumen: revísalo y toca *Agendar* para confirmar.  
---  
📅 Confirma tu cita  
*Diseño de cejas* con Ana  
viernes 18 de diciembre, 12:30 p. m.  
Precio: $12.000 COP  
A nombre de: Tatiana Rendón
