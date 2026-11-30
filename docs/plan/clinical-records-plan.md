# Booka Clínica — plan de historia clínica (propuesta)

Estado: **propuesta, no aprobada para ejecución** (2026-11-28). Aprobado por el usuario: el nombre
**Booka Clínica**, que sea un **módulo aparte** y que se **cobre totalmente por aparte** de los
planes Solo / Pro / Premium (ADR-0023). Ninguna fase de este documento empieza sin aprobación
explícita (regla 2), y cada decisión de arquitectura lleva su ADR (regla 8).

## 1. Objetivo

Permitir que negocios de salud y estética (consultorios, estética médica, odontología, psicología,
centros de estética) lleven la historia clínica o la ficha del paciente, receten medicamentos,
emitan órdenes de exámenes y adjunten resultados y fotos de diagnóstico, cumpliendo la normativa
colombiana.

Con este módulo la plataforma pasa a tratar **datos de salud** (datos sensibles): las exigencias de
seguridad, conservación y responsabilidad son mayores que en el resto del producto.

## 2. Marco normativo (a validar con abogado en derecho sanitario)

La regulación la fijan el Ministerio de Salud, la Supersalud, las secretarías de salud
(habilitación) y la SIC (datos personales); la Federación Médica Colombiana es un gremio.

| Tema | Norma |
|---|---|
| Historia clínica: contenido, custodia, confidencialidad, correcciones | Res. 1995 de 1999; **proyecto de resolución nueva de historia clínica (julio 2026)**, seguirlo |
| Conservación (15 años desde la última atención) | Res. 839 de 2017 |
| Historia clínica electrónica interoperable y RDA | Ley 2015 de 2020, Res. 866 de 2021, Res. 1888 de 2025 (RDA), Res. 1799 de 2026 (RDA de dispensación), Circular 0019 de 2026 |
| Fórmula médica | Decreto 2200 de 2005 (compilado en el Decreto 780 de 2016); control especial: recetario del FNE |
| Firma electrónica | Ley 527 de 1999, Decreto 2364 de 2012 |
| Datos sensibles y transferencia internacional | Ley 1581 de 2012, Decreto 1377 de 2013 |
| Habilitación del prestador | Res. 3100 de 2019 (responsabilidad del prestador) |
| Ética y secreto profesional | Ley 23 de 1981; psicología: Ley 1090 de 2006 |
| Facturación a EPS (si aplica) | RIPS, Res. 2275 de 2023 |
| Catálogos | CIE-10 / CIE-11, CUPS, CUM |

Puntos sin confirmar: desde cuándo es obligatorio el RDA para consultorios pequeños y el estado del
proyecto de resolución de historia clínica.

## 3. Dos líneas según el tipo de negocio

| Línea | Negocios | Alcance | Riesgo |
|---|---|---|---|
| **Ficha estética** | Spa, depilación, cosmetología (estética no médica) | Ficha del cliente, consentimientos informados firmados, fotos antes/después. No es historia clínica | Bajo |
| **Historia clínica** | Estética médica, consultorio médico, odontología, psicología | Historia clínica completa, fórmula, órdenes, adjuntos, firma, RDA / IHCE | Alto |

## 4. Modelo comercial (aprobado)

- **Booka Clínica es un producto aparte**: se contrata además de cualquier plan y se cobra por
  separado; no va incluido en Premium ni con descuento por paquete.
- Propuesta de cobro: **por profesional de salud habilitado** (verificado en ReTHUS). Precio por
  definir.
- Solo pueden activarlo negocios de tipo salud o estética y después de firmar el contrato de
  transmisión de datos (la plataforma es **encargada** del tratamiento; el prestador es el
  responsable y custodio de la historia).

## 5. Diseño técnico propuesto

> **Actualización 2026-11-29 (ADR-0029):** lo clínico vive en un **backend aparte**,
> `clinical-platform-backend`, y no en un módulo `clinical` de este backend. Los principios de
> abajo siguen vigentes; la estructura está en `clinical-platform-backend/docs/architecture/overview.md`.

- **Nuevo bounded context `clinical`**, con su `contract`; se vincula a la cita por su ID y el motor
  de reservas no conoce la historia clínica.
- **Habilitación**: `subscriptions` expone el derecho a la función (p. ej.
  `HasFeature(businessID, FeatureClinical)`), con suscripción propia de Booka Clínica, separada de
  la del plan.
- **Aislamiento reforzado**: esquema propio en PostgreSQL, cifrado por campo con llaves por negocio
  (DigitalOcean no ofrece KMS administrado: decidir el manejo de llaves), filtros por `business_id`
  como en el resto.
- **Auditoría de cada lectura**, no solo de los cambios; acceso de emergencia controlado y auditado.
- **Registros inmutables**: una atención firmada no se edita; las correcciones son notas nuevas.
- **Adjuntos** (resultados, fotos): almacenamiento de objetos cifrado (DO Spaces, con costo; ver
  P44), antivirus, tipos y tamaños permitidos, sin metadatos EXIF/GPS, enlaces temporales.
- **Conservación**: 15 años; choca con el borrado a los 30 días de un negocio vencido (ADR-0018,
  ADR-0025). Ver P52.

## 6. Fases propuestas

Se ejecutan después del MVP de reservas (Fase 13); solo C0 puede ir en paralelo.

| Fase | Objetivo | Entregables |
|---|---|---|
| **C0** Diagnóstico legal y de producto | Saber qué hay que cumplir | Concepto del abogado, matriz norma → requisito → funcionalidad, especialidad del piloto, alojamiento de datos, construir vs integrar con un software de historia clínica existente, ADR del módulo |
| **C1** Base de seguridad clínica | Infraestructura para datos sensibles | Módulo `clinical`, cifrado por campo, auditoría de lecturas, roles clínicos, verificación ReTHUS, respaldo y conservación de 15 años |
| **C2** Ficha estética | Primera entrega vendible, bajo riesgo | Ficha, consentimientos firmados, fotos antes/después con consentimiento propio |
| **C3** Historia clínica | Núcleo médico | Paciente, atenciones (motivo, anamnesis, examen, diagnóstico CIE-10, plan), plantillas por especialidad, correcciones como notas, firma al cerrar, vínculo con la cita |
| **C4** Fórmula y órdenes | Documentos para el paciente | Fórmula (CUM, dosis, vía, frecuencia, duración), órdenes CUPS, remisiones, incapacidades, PDF firmado con código de verificación; sin control especial al inicio |
| **C5** Resultados y adjuntos | Exámenes e imágenes | Carga cifrada, antivirus, vínculo con la orden |
| **C6** Derechos del paciente | Habeas data | Ver y descargar su historia, autorizar compartirla, registro de accesos |
| **C7** Interoperabilidad | Ministerio de Salud | RDA (HL7 FHIR según guía del Ministerio) hacia la IHCE; RIPS si atienden por EPS |
| **C8** Cierre y piloto | Salida real | Pruebas de penetración, revisión legal, política de datos de salud, contratos, piloto con 1–2 consultorios |

Orden recomendado: C0 ahora → C1 + C2 tras PROD → C3–C8 con el concepto legal.

## 7. Preguntas abiertas

P52–P56 en `pending-questions.md`.

## Fuentes

- Resolución 1888 de 2025 (RDA): https://www.minsalud.gov.co/sites/rid/Lists/BibliotecaDigital/RIDE/DE/DIJ/resolucion-1888-de-2025.pdf
- Normatividad IHCE: https://www.minsalud.gov.co/ihce/Paginas/Normatividad.aspx
- Documento Maestro IHCE: https://www.minsalud.gov.co/ihce/Manuales/Documento_Maestro_IHCE.pdf
- Proyecto de resolución de historia clínica (julio 2026): https://minsalud.gov.co/Normativa/proyactadm/PR%20HISTORIA%20CLINICAAJUSTADO22072026_20260722151143.pdf
- Resolución 1799 de 2026: https://consultorsalud.com/wp-content/uploads/2026/08/Resolucion-1799-de-2026.pdf
- Circular Externa 0019 de 2026: https://www2.minsalud.gov.co/Normatividad_Nuevo/Circular%20Externa%20No%200019%20de%202026.pdf
