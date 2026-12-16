# Proyectos

Al [emitir una cotización](cotizaciones.md#emitir-la-cotización) se abre su
[[proyecto]]: el negocio al que se le da seguimiento desde que el cliente recibe la
cotización hasta que se entrega y se cobra. Lleva el folio de la cotización que lo
abrió (`QA0012`) y sigue siendo el mismo aunque la cotización se
[revise](cotizaciones.md#revisar-una-cotización-emitida) (`QA0012-R1`).

Un proyecto está en una de estas etapas:

| Etapa | Qué significa |
|---|---|
| [[prospecto]] | El cliente ya tiene la cotización y todavía no manda su orden de compra. |
| [[en curso]] | El cliente mandó su orden de compra (*Orden colocada 100%*) y [se capturaron sus datos](#recibir-la-orden-de-compra-del-cliente). |
| [[Cerrado]] · Ganado | Ya está facturado, entregado y pagado. No se marca a mano: llega solo. |
| [[perdido]] | El cliente no compró: se [marcó como perdido](#marcar-un-proyecto-como-perdido) mientras era prospecto. |
| [[cancelado]] | El pedido se cayó después de recibir la orden de compra: lo [canceló un administrador](#cancelar-un-proyecto-o-deshacer-la-orden-de-compra). |

Mientras está en curso, el proyecto tiene tres estados que se calculan solos con lo que se
registra en él, cada uno por su lado (un pedido puede estar entregado y pendiente de
facturar, o al revés):

| Estado | Valores | Cambia con |
|---|---|---|
| [[Estado de facturación]] | Pendiente, Pendiente complemento de pago, Facturada | la factura y, si es P.P.D., sus comprobantes de pago |
| [[Estado de entrega]] | Sin emitir O.C., En proceso de entrega, Entregado | las [órdenes de compra al proveedor](ordenes-de-compra.md) confirmadas y su [entrega](#marcar-la-entrega) |
| [[Estado de cobro]] | Pendiente de pago, Pago parcial, Pagado, Vencido | los pagos del cliente que se registran y, si se dio crédito, su [vencimiento](#condiciones-de-pago-contado-o-crédito) |

Cuando los tres están completos (*Facturada*, *Entregado* y *Pagado*), el proyecto queda
**Cerrado · Ganado**. Si después algo deja de cumplirse (por ejemplo, se cancela su factura
o se borra un pago registrado por error), regresa solo a **En curso**.

Mientras está **En curso**, junto a la etapa dice qué le falta para cerrarse, con un
enlace a la sección donde se hace. Por ejemplo: *"En curso · Falta: marcar entrega;
registrar pago (saldo $42,000.00)"* o *"En curso · Falta: complemento de pago de
$42,000.00 (pago del 19/11/2026)"*. En la lista de proyectos, lo mismo aparece al pasar
el cursor sobre la columna **Etapa**.

## Buscar un proyecto

1. En el menú **Proyectos**, elige **Ver proyectos**.
2. Escribe el folio, el nombre del cliente o el [nombre del proyecto](#ponerle-nombre-a-un-proyecto) en
   *"Buscar por folio, cliente o nombre del proyecto…"*.
3. Para ordenar, haz clic en el encabezado de cualquier columna. Otro clic invierte el
   orden. Sin ordenar, van del más reciente al más antiguo, y los **Perdidos** y
   **Cancelados** al final (también del más reciente al más antiguo).
   - Si en **Etapa** eliges **solo** *Cerrado · Ganado*, van del que se cerró más
     recientemente al más antiguo. El día de cierre es el último de estos: la fecha de su
     factura, la de su última entrega y la de su último pago (complementos de pago
     incluidos).
4. Para acotar más, [filtra por columna](README.md#filtrar-las-tablas) con el embudo de
   **Proyecto**, **Cliente**, **Vendedor**, **Etapa**, **Probabilidad de cierre** o
   **Cobro**. Por ejemplo, en **Etapa** elige *Prospecto* para ver todos los prospectos, y
   en **Probabilidad de cierre** elige *Alta* e *Inminente* para ver solo los
   [[relevante para pronóstico|relevantes para pronóstico]].
5. Haz clic en el folio para abrir el proyecto.

También llegas a un proyecto desde las listas de **Proyectos totales** y **Sin seguimiento** de la
[página de inicio](README.md#la-página-de-inicio) y desde cualquiera de sus cotizaciones: en el resumen de la cotización, **Proyecto**
tiene el enlace.

La lista muestra los proyectos de todas las etapas, con las mismas columnas que el
[pronóstico](#revisar-el-pronóstico) más **Etapa** y **Cobro**:

1. **Proyecto**: el folio y su nombre, con enlace. Queda fijo a la izquierda si la tabla
   se desliza de lado.
2. **Cliente**.
3. **Vendedor**, con sus iniciales (por ejemplo *RFM*); al pasar el mouse se ve el nombre
   completo. Las iniciales salen del nombre del usuario en **Usuarios**, una letra por palabra.
4. **Etapa**.
5. **Probabilidad de cierre**, en dos renglones: el nombre arriba y el porcentaje abajo
   (*Inicial* / *10%*). Un proyecto en curso dice *Orden colocada* / *100%*.
6. **Próximo seguimiento**, **O.C. esperada** y **Vigencia** de la cotización vigente.
7. **Días sin actualizar**, **Costo sin IVA**, **Precio de venta sin IVA**, **Utilidad** y
   **Margen**, como en el pronóstico.
8. **Cobro**: el [[estado de cobro]] de los proyectos en curso; *Vencido* sale resaltado. Al
   filtrar, un proyecto vencido con un pago parcial sale tanto en *Vencido* como en *Pago
   parcial*.
9. **Último comentario**.

- **Probabilidad de cierre** y las tres fechas se llenan en los proyectos [[prospecto|prospectos]]
  y [[en curso]]. En un prospecto, lo que necesita atención se marca con una palabra en
  rojo, igual que en el pronóstico (*Vencido*, *Sin fecha*, *Vencida*, *Vence en N días*).
  En un proyecto en curso solo se ve la fecha, sin aviso.
- En los proyectos **Cerrado · Ganado**, **Perdido** y **Cancelado** esas columnas llevan
  una raya (—), porque ya no tienen seguimiento.
- Al ordenar por una fecha, primero van las más cercanas, luego los proyectos sin fecha y
  al final los cerrados.
- Los borradores que nunca se emitieron no tienen proyecto, así que no aparecen aquí.

## Ponerle nombre a un proyecto

Para reconocer un proyecto rápido, sobre todo cuando un cliente tiene varios, ponle un
nombre o referencia, p. ej. *Capuchinas*. Es opcional y cualquiera lo puede poner o cambiar
en cualquier momento.

1. Abre el proyecto.
2. Debajo del cliente, en **Nombre del proyecto (opcional)**, escribe el nombre (hasta 40
   caracteres; el contador de al lado dice cuántos llevas).
3. Haz clic en **Guardar nombre**. Para quitarlo, borra el texto y guarda.

El nombre aparece junto al folio, p. ej. **QCCA0053 · Capuchinas**: en el título del
proyecto, en la lista de proyectos, en el pronóstico, en la página de inicio, en los
dashboards y en los avisos por correo.

## Ver el detalle de un proyecto

Debajo del folio y del cliente verás este resumen:

- **Etapa** del proyecto.
- **Probabilidad**: la [[probabilidad de cierre]] y cuándo se actualizó por última vez
  (solo mientras es prospecto). Si dice *Relevante para pronóstico*, es de los que el
  equipo revisa en el [pronóstico](#revisar-el-pronóstico).
- **O.C. esperada** y **Próximo seguimiento**: las fechas que anotaste (solo mientras
  es prospecto).
- **Vendedor**: quien creó la cotización que abrió el proyecto.
- **Abierto**: cuándo se emitió esa cotización.
- **Cotización vigente**: la más reciente del proyecto, con enlace. Si dice *"revisión
  en borrador, aún sin emitir"*, alguien la está revisando.
- **Total con IVA** y **Precio de venta sin IVA**: los de la cotización vigente.
- **Costo sin IVA**, **Utilidad** (precio sin IVA menos costo) y **Margen** (utilidad
  entre precio): los de la cotización vigente, igual que en el
  [pronóstico](#revisar-el-pronóstico). No aparecen mientras la vigente es una revisión en
  borrador.
- **Estado de facturación**, **Estado de entrega** y **Estado de cobro**: solo mientras el
  proyecto está en curso. Se calculan solos; ver
  [Los estados de un proyecto en curso](#los-estados-de-un-proyecto-en-curso).

Lo que sigue depende de la etapa.

**En Orden colocada 100%** (*En curso* o *Cerrado · Ganado*), las secciones siguen el orden
de la venta:

1. **Seguimiento**: la probabilidad, fija en *Orden colocada 100%*. Como ya no cambia,
   está plegada: haz clic en **Ver la probabilidad de cierre** para consultarla.
2. **Orden de compra del cliente recibida**. En cuanto se confirma una orden de compra al
   proveedor, se pliega: queda a la vista su número y fecha, y el resto (archivo, quién la
   registró) se ve con **Ver la orden de compra**.
3. **Facturación**.
4. **Cobro**.
5. En un proyecto **QL**, **Cotización del proveedor**.
6. **Orden de compra al proveedor** (ver
   [Órdenes de compra a proveedor](ordenes-de-compra.md)).
7. **Entrega** (desde que se confirma una orden de compra al proveedor).
8. **Cotizaciones**: la vigente y las que fueron revisadas, cada una con su enlace.
9. **Administración** (solo administradores).
10. **Comentarios e historial**: el cuadro para comentar y, debajo, el historial.

**En las demás etapas**, primero está **Seguimiento y comentarios** (la probabilidad y las
fechas, el comentario y, justo debajo, el historial). Siguen **Facturación**, **Orden de
compra al proveedor** y **Cobro**, si tienen algo registrado, y **Cotizaciones**. En un
proyecto **QL**, antes de **Cotizaciones** está la **Cotización del proveedor**.

La **Cotización del proveedor** tiene el proveedor, su número de cotización y los
archivos, los mismos que en la cotización (ver [Cotización del proveedor en
QL](cotizaciones.md#cotización-del-proveedor-en-ql)). Aquí también puedes corregir el
proveedor y el número y agregar más archivos; los archivos no se eliminan desde aquí.

## Dar seguimiento a un proyecto

Todo el seguimiento se hace en la página del proyecto: mientras es prospecto, en
**Seguimiento y comentarios**; en Orden colocada 100%, en **Comentarios e historial**, al
final.
Así el equipo sabe en qué punto está cada uno y el resumen de la
[página de inicio](README.md#la-página-de-inicio) se mantiene al día.

### Anotar el seguimiento

Mientras el proyecto es prospecto, anota qué tan cerca está de cerrarse y qué sigue:

1. Abre el proyecto.
2. En **Probabilidad de cierre**, elige un paso: **Inicial**, **Baja**, **Media**,
   **Alta** o **Inminente**. El porcentaje junto a cada uno es solo una referencia.
   Más a la derecha ves **Orden colocada 100%** (no se elige: el proyecto llega ahí
   solo al [recibir la orden de compra](#recibir-la-orden-de-compra-del-cliente)) y
   **Perdida** (para [marcar el proyecto como perdido](#marcar-un-proyecto-como-perdido)).
3. Si elegiste **Inminente**, aparece **O.C. esperada**: pon la fecha en que esperas la
   orden de compra del cliente. Con las demás probabilidades no se muestra. Con la
   probabilidad guardada en Inminente, justo debajo de las fechas aparece también
   [**Recibir la orden de compra**](#recibir-la-orden-de-compra-del-cliente).
4. En **Próximo seguimiento**, pon la fecha en que hay que volver a buscar al cliente.
   Es obligatoria y tiene que ser posterior a hoy.
5. Escribe en **Comentario** qué pasó y cuáles son los siguientes pasos. Es obligatorio.
6. Haz clic en **Guardar**.

Las dos fechas ya vienen con las que tiene el proyecto. Si solo quieres dejar un
comentario y el próximo seguimiento todavía no llega, escribe el comentario y guarda; si
ya llegó o pasó, pon una fecha nueva.

En el historial, justo debajo, aparece una línea por cada cosa que cambió, como *"Probabilidad: Baja
→ Alta."*, *"O.C. esperada: 15/10/2026."* o *"Próximo seguimiento: 09/10/2026."*, y
debajo tu nota.

- Desde **Alta**, el proyecto es [[relevante para pronóstico]]. No hay que marcarlo
  aparte.
- Un proyecto nuevo empieza en **Inicial** y sin fechas. Actualiza el seguimiento cada
  vez que haya noticias del cliente.
- **O.C. esperada** es opcional y solo se ve en **Inminente**. Para quitarla, bórrala y
  guarda. Si bajas la probabilidad, la fecha que tenía se conserva aunque no se vea.
- Sin comentario o sin una fecha de próximo seguimiento posterior a hoy, el seguimiento
  no se guarda, aunque no hayas cambiado la probabilidad.
- Cuando llega el día del **Próximo seguimiento**, el resumen del proyecto dice *"toca
  darle seguimiento"* y la [página de inicio](README.md#la-página-de-inicio) lo cuenta
  en **Sin seguimiento**. Si el día pasa sin un comentario nuevo, el vendedor recibe
  un [aviso por correo](acceso.md#recibir-avisos), si lo tiene prendido en Mi cuenta.

### Recibir la orden de compra del cliente

Cuando el cliente manda su orden de compra, el proyecto pasa de [[prospecto]] a
[[en curso]] (**Orden colocada 100%**). Para eso hay que capturar los datos de la
orden. La sección **Recibir la orden de compra** solo aparece cuando la probabilidad está
en **Inminente 90%**, justo debajo de **O.C. esperada** y **Próximo seguimiento**:

1. Abre el proyecto y, si hace falta, [sube su probabilidad](#anotar-el-seguimiento) a
   Inminente.
2. En **Recibir la orden de compra**, escribe el **No. de O.C.** del cliente.
3. Revisa la **Fecha de la O.C.** (viene con la fecha de hoy; cámbiala si la orden es de
   otro día).
4. En **Archivo de la O.C.**, adjunta la orden (obligatorio): un PDF, JPG o PNG de hasta
   10 MB.
5. Haz clic en **Pasar a En curso**.

El proyecto queda **En curso**, con sus tres estados al principio: facturación *Pendiente*,
entrega *Sin emitir O.C.* y cobro *Pendiente de pago*, y sus secciones pasan al orden de la venta:

- En **Seguimiento**, la **Probabilidad de cierre** queda fija en **Orden colocada 100%**: los demás pasos se
  ven con **Ver la probabilidad de cierre**, pero ya no se pueden elegir.
- **O.C. esperada** y **Próximo seguimiento** ya no aparecen.
- En lugar de **Recibir la orden de compra** está **Orden de compra del cliente recibida**: el número,
  la fecha, el archivo (haz clic en su nombre para abrirlo o en **Descargar** para
  guardarlo) y en **Registró**, quién la capturó y cuándo.
- El **Comentario** está al final, en **Comentarios e historial**, para agregar notas (por ejemplo, *"Se mandó el comprobante
  de pago al proveedor"*): escríbelo y haz clic en **Guardar**. Ya no pide fecha de
  seguimiento.

En el historial aparece *"Pasó a En curso."* con los datos de la orden.

- El número, la fecha y el archivo son obligatorios para pasar a En curso. Después, para
  corregir los datos, un archivo nuevo es opcional.
- El [[método de pago]] (P.U.E. o P.P.D.) ya no se pide aquí: es el de la factura, al
  [registrarla](#registrar-la-factura) o al timbrarla.
- Si el cliente todavía pide cambios,
  [revisa la cotización](cotizaciones.md#revisar-una-cotización-emitida) **antes** de
  recibir la orden. Con la orden recibida la cotización ya no se puede revisar: la
  orden responde a esa cotización.
- Si hay una revisión en borrador, en lugar del formulario verás *"primero emite la
  revisión"* con un enlace a ella. Emítela y vuelve al proyecto.
- ¿Te equivocaste en un dato o llegó una orden corregida? Mientras el proyecto no tenga
  factura, haz clic en **Corregir la orden de compra**, en **Orden de compra del cliente
  recibida**, y luego en **Guardar O.C.** Si adjuntas otro archivo, el anterior se
  conserva y el nuevo queda marcado como *el vigente*.
- Con la factura registrada, los datos de la orden ya no se pueden cambiar.
- ¿La orden se capturó en el proyecto equivocado, o no era una orden? Un administrador
  puede [deshacerla](#cancelar-un-proyecto-o-deshacer-la-orden-de-compra).
- Un proyecto que pasó a En curso antes de que se pidieran estos datos lo dice ahí mismo:
  captúralos para poder facturarlo.

### Registrar la factura

> Con la facturación configurada en el servidor, la factura y el comprobante de pago
> también se pueden timbrar desde la app: ver [Facturas](facturas.md). Lo que sigue es
> para registrar una factura hecha fuera de la app, por ejemplo en el portal de
> Facturoporti.

Se hace en la sección **Facturación** del proyecto, que aparece al recibir la orden de
compra. Solo los **administradores** registran facturas; los vendedores ven el estado.

1. Abre el proyecto, que está [[en curso]].
2. Haz clic en **Registrar una factura**: se abre el formulario. Sube el **XML de la
   factura** (obligatorio) y, si quieres, su **PDF**.
3. Si la factura es **P.P.D.**, revisa los **Días de crédito**: vienen los del proyecto.
   Déjalo vacío si es de contado. Al registrarla se guardan en el proyecto, como en
   [Condiciones de pago](#condiciones-de-pago-contado-o-crédito).
4. Si la factura es **P.U.E.**, marca **Ya se cobró** y escribe la **fecha del pago**. Es
   obligatorio: una factura P.U.E. solo se emite cuando el cliente ya pagó. Si no se ha
   cobrado, la factura debe ser P.P.D.
5. Haz clic en **Registrar factura**.

Del XML se toman el folio fiscal, la serie y el folio, la fecha, el total, el RFC del
cliente y el [[método de pago]]. Se abre la página de la factura, y:

- Con **P.U.E.**, el [[estado de facturación]] pasa a *Facturada* y el pago queda
  registrado en [Cobro](#registrar-un-pago) con la fecha que escribiste (por lo que falte
  pagar, si ya habías registrado un anticipo). En el historial queda *"Pagado el … ·
  Factura … registrada"* con el folio fiscal.
- Con **P.P.D.**, pasa a *Pendiente complemento de pago*. Los pagos se registran en Cobro.
- Si el total del XML no es el de la cotización, o su RFC no es el del cliente, la
  página de la factura lo avisa en **Revisa la factura**. La factura se registra de todos
  modos, porque es la que tiene el SAT: si está mal, cancélala y registra la buena.
- La etapa no cambia, y con la factura registrada los datos de la orden de compra ya no
  se pueden cambiar.

#### Registrar los complementos de pago (P.P.D.)

Una factura P.P.D. se cubre con uno o varios complementos de pago, uno por cada pago del
cliente. Se registran en la página de la factura (ábrela desde **Facturación** o desde su
folio fiscal en **Facturas**), en **Complementos de pago**:

1. Sube el **XML del complemento** (obligatorio) y, si quieres, su **PDF**.
2. En **¿Este pago ya está registrado en Cobro?**, si ya habías registrado ese pago a mano
   (por ejemplo, un anticipo), elígelo: el complemento se liga a él y no se cuenta dos
   veces. Tiene que ser del mismo monto. Si no, elige **No**: el pago se registra en Cobro
   con la fecha y el monto del complemento.
3. Haz clic en **Registrar complemento**.

Del XML se toman la fecha del pago y lo que paga de esta factura. La página muestra los
complementos y el **saldo pendiente** de la factura; cuando los complementos cubren el
total, el proyecto queda *Facturada*. Un complemento no puede pagar más que el saldo.

Un complemento cancelado fuera de la app se marca igual que una factura (en su página,
**Marcar como cancelado**): deja de contar para el saldo, y el pago se queda en Cobro.

#### Si la factura se canceló

Si cancelaste la factura fuera de la app, márcala aquí: en su página, en **Cancelar**,
elige el **motivo**, escribe **por qué se canceló** y haz clic en **Marcar como
cancelada**. El estado de facturación regresa a *Pendiente* hasta que registres la que la
sustituye. Los pagos registrados se quedan, porque el dinero sí llegó. Una factura con
complementos de pago vigentes no se puede marcar como cancelada: primero marca los
complementos.

### Marcar la entrega

La entrega se marca **por cada orden de compra al proveedor** confirmada, en la sección
**Entrega** del proyecto en curso. La sección aparece en cuanto un administrador confirma la
primera [orden de compra al proveedor](ordenes-de-compra.md#confirmar-y-descargar); mientras
no hay ninguna confirmada (*Sin emitir O.C.*), no aparece. Pueden marcarla el vendedor del
proyecto y los administradores.

1. Abre el proyecto y baja a **Entrega**. Cada orden aparece con su número (con enlace),
   el proveedor y su **Estado de entrega**: *En proceso de entrega* o *Entregado*.
2. En la orden que llegó, haz clic en **Marcar como entregado**.
3. Revisa la **Fecha de entrega**: viene con la de hoy y no puede ser futura.
4. En **¿Quieres subir un comprobante de entrega?**, deja **No**, o elige **Sí** y adjunta el
   **Comprobante de entrega** (PDF, JPG o PNG de hasta 10 MB, como el archivo de la O.C.).
   Con **Sí**, el archivo es obligatorio.
5. Haz clic en **Guardar**.

La orden queda *Entregado* con su fecha, **Marcó** (quién y cuándo) y el **Comprobante**
(con enlace, o *Sin comprobante*). En el historial queda *"Marcado como entregado el
[fecha] por [usuario]: orden de compra OC-…"*, con *"con comprobante"* si se subió.

- **Subir el comprobante después.** Si se marcó sin comprobante, en la orden aparece
  **Subir comprobante de entrega**: adjunta el archivo y haz clic en **Guardar**. En el
  historial queda *"Comprobante de entrega agregado por [usuario]: orden de compra OC-…"*.
  Una vez subido, ya no se cambia.
- **Varias órdenes (QL).** El proyecto queda *Entregado* cuando **todas** sus órdenes
  confirmadas lo están. Mientras falte alguna, el resumen dice, por ejemplo, *"En proceso
  de entrega · 1 de 2 entregadas"*.
- **Revisiones.** La entrega es de la orden, no de una revisión: si después se confirma
  una revisión (-R1), sigue entregada, y el enlace del resumen lleva a la revisión vigente.
- Una orden [cancelada](ordenes-de-compra.md#cancelar-una-orden-confirmada) ya no cuenta.
  Si no queda ninguna otra confirmada, la entrega regresa a *Sin emitir O.C.*

:::admin
**Regresar a En proceso de entrega.** Si una orden se marcó como entregada por error, en
su bloque de **Entrega** haz clic en **Regresar a En proceso de entrega**, escribe el
**Motivo** (obligatorio), haz clic en **Regresar a En proceso** y confirma. En el historial
queda *"Se regresó la orden de compra OC-… a En proceso de entrega."* con el motivo. Su
comprobante, si tenía, se conserva con los archivos del proyecto, y la orden se puede
volver a marcar.
:::

### Registrar un pago

Cada pago del cliente (un anticipo, una parte, el total) se registra en la sección
**Cobro** del proyecto en curso, después de **Facturación**. Pueden hacerlo el vendedor del proyecto y los
administradores.

1. Abre el proyecto y baja a **Cobro**.
2. Haz clic en **Registrar pago**.
3. Revisa la **Fecha de pago**: viene con la de hoy y no puede ser futura.
4. Revisa el **Monto (con IVA)**: viene con el saldo pendiente. Tiene que ser mayor a $0 y
   no mayor al saldo.
5. Elige la **Forma de pago** con que pagó el cliente (por ejemplo, *03 - Transferencia
   electrónica de fondos*). Es obligatoria, y su complemento de pago, si la factura es
   P.P.D., ya viene con ella.
6. En **¿Quieres subir un comprobante de pago?**, deja **No**, o elige **Sí** y adjunta el
   **Comprobante de pago** (PDF, JPG o PNG de hasta 10 MB, como el archivo de la O.C.).
   Con **Sí**, el archivo es obligatorio.
7. Haz clic en **Guardar**.

El [[estado de cobro]] cambia solo: *Pago parcial* mientras los pagos no cubren el total
(el resumen dice, por ejemplo, *"Pago parcial · Pagado $7,467.98 de $14,935.95 · Saldo
$7,467.97"*) y *Pagado*, con la fecha del último pago, cuando lo cubren. Entonces
**Registrar pago** ya no aparece.

**Cobro** muestra la tabla de pagos (**Fecha de pago**, **Monto**, **Forma de pago**, **Comprobante**, con
enlace si se subió, y **Registró**, quién y cuándo) y debajo el **Total del proyecto (con
IVA)**, lo **Pagado** y el **Saldo pendiente**. En el historial queda *"Pago registrado: $X
el [fecha] por [usuario]."*, y *"con comprobante"* si se subió.

Si el proyecto tiene una factura P.P.D. timbrada, la tabla tiene además la columna
**Complemento de pago**: el folio fiscal del complemento que cubre ese pago (abre el
complemento), *Complemento: Borrador* si ya se empezó, o *Sin complemento*.

:::admin
**Emitir el complemento de pago de un pago.** Con una factura P.P.D. timbrada, cada pago
lleva su propio complemento sobre esa misma factura. En la fila del pago, haz clic en
**Emitir complemento de pago**: se abre el complemento en borrador con la fecha y el monto
de ese pago, y el saldo anterior y el saldo insoluto ya calculados. Sigue en
[Emitir el complemento de pago de una factura P.P.D.](facturas.md#emitir-el-complemento-de-pago-de-una-factura-ppd).

**Eliminar un pago registrado por error.** En su fila, haz clic en **Eliminar**, escribe
el **Motivo** (obligatorio), haz clic en **Eliminar pago** y confirma. El pago deja de
contar, el estado de cobro se recalcula y en el historial queda *"Pago eliminado: $X del
[fecha]."* con el motivo. Su comprobante se conserva con los archivos del proyecto. Si el
pago tenía un complemento en borrador, el borrador se descarta. Un pago con un complemento
timbrado no se puede eliminar: primero cancela el complemento.
:::

### Condiciones de pago: contado o crédito

Un proyecto es de **Contado** mientras no se indique otra cosa. Si se le dio crédito al
cliente, regístralo en **Cobro**, en **Condiciones de pago**, o en la factura P.P.D. al
hacerla o registrarla. Solo los **administradores** pueden hacerlo, mientras el proyecto no
esté *Pagado*. Los demás ven los términos, pero no el formulario.

1. Marca **Se dio crédito**.
2. Escribe los **Días de crédito**: un número entero, p. ej. `30`.
3. Haz clic en **Guardar**.

Ya con crédito, **Condiciones de pago** muestra solo los términos (p. ej. *"Crédito 30
días · Vence 12/12/2026"*); para cambiarlos, haz clic en **Cambiar las condiciones de
pago**. Para regresarlo a Contado, desmarca **Se dio crédito** y haz clic en **Guardar**. Cada
cambio queda en el historial: *"Condiciones de pago: crédito 30 días, registrado por
[usuario] el [fecha]."*

- **Vencimiento**: la fecha de la factura más los días de crédito. La fecha de la factura
  es la de emisión que trae su XML, no la de timbrado. Mientras no se facture, dice *"Vence
  30 días después de facturar"*.
- Si la factura se cancela, el proyecto vuelve a quedar sin fecha de vencimiento. La
  factura que la sustituye cuenta los días desde su propia fecha.
- **Vencido**: aparece desde el **día siguiente** al vencimiento (hora de la Ciudad de
  México) si el proyecto no está *Pagado*. Si ya hay pagos, también dice cuánto: *"Vencido ·
  Pagado $X de $Y · Saldo $Z"*. Un proyecto de Contado nunca aparece *Vencido*.
- Con crédito, la factura normalmente es P.P.D. Si es P.U.E., la app lo avisa en el
  proyecto y en la factura, pero no impide facturar: confírmalo con el contador.
- Si se elimina un pago y queda saldo, las condiciones se pueden volver a cambiar.
- Si un administrador [deshace la O.C.
  recibida](#cancelar-un-proyecto-o-deshacer-la-orden-de-compra), el proyecto regresa a
  Contado.

### Los estados de un proyecto en curso

En el resumen del proyecto en curso, debajo de **Margen**, se ven sus tres estados. Ninguno
se escoge: cada uno sale de lo que está registrado.

- **Estado de facturación**: *Pendiente* hasta que hay factura. Con una factura P.U.E.
  timbrada (o registrada a mano), *Facturada*. Con una P.P.D. timbrada, *Pendiente
  complemento de pago* hasta que sus complementos de pago timbrados cubren el total; luego
  *Facturada*. Si se cancela la factura, regresa a *Pendiente*.
- **Estado de entrega**: *Sin emitir O.C.* hasta que un administrador confirma la
  [orden de compra al proveedor](ordenes-de-compra.md); entonces *En proceso de entrega*,
  con el número de la orden y su enlace (con varias órdenes, *"En proceso de entrega · 1 de
  2 entregadas"*). Cuando todas están [marcadas como entregadas](#marcar-la-entrega),
  *Entregado*, con la fecha de la última entrega y, si el proyecto tiene una sola orden con
  comprobante, **Ver comprobante**. Si se cancelan todas sus órdenes, regresa a *Sin emitir
  O.C.*
- **Estado de cobro**: *Pendiente de pago* sin pagos; *Pago parcial · Pagado $X de $Y ·
  Saldo $Z* mientras no cubren el total con IVA; *Pagado*, con la fecha del último pago,
  cuando lo cubren. Ver [Registrar un pago](#registrar-un-pago). Si se dio crédito y ya pasó
  el vencimiento, *Vencido*. Debajo están las [condiciones de
  pago](#condiciones-de-pago-contado-o-crédito): *Contado* o *Crédito 30 días · Vence
  [fecha]*.

## Revisar el pronóstico

El [[pronóstico]] es la página para la junta en que el equipo repasa lo que está por
cerrar. En el menú **Proyectos**, elige **Pronóstico**.

Es una tabla con un prospecto por fila que muestra los prospectos
[[relevante para pronóstico|relevantes para pronóstico]] (probabilidad Alta o Inminente).
Las columnas, en orden:

1. **No. de proyecto**: el folio, con enlace al proyecto. Queda fijo a la izquierda si la
   tabla se desliza de lado.
2. **Cliente** y **Vendedor** (con sus iniciales, como en Proyectos).
3. **Probabilidad de cierre**, con el nombre arriba y el porcentaje abajo.
4. **Próximo seguimiento**, **O.C. esperada** y **Vigencia** de la cotización vigente.
5. **Días sin actualizar**: cuántos días hace del último movimiento del proyecto (su
   último comentario o cambio).
6. **Costo sin IVA**, **Precio de venta sin IVA**, **Utilidad** (precio menos costo) y
   **Margen** (utilidad entre precio).
7. **Último comentario**: el más reciente del historial, con quién lo escribió y cuándo
   debajo. Se ven hasta dos renglones; si es más largo, la orilla de abajo se desvanece y
   el resto se lee deslizando dentro de la celda (con la rueda del mouse, o con las
   flechas después de llegar a la celda con Tab). Quién y cuándo se ven siempre.

En una laptop se ven sin deslizar de lado las columnas desde **No. de proyecto** hasta
**Precio de venta sin IVA**; las demás, deslizando la tabla a la derecha.

La fila **Total** suma costo, precio y utilidad; su margen es la suma de las utilidades
entre la suma de los precios, no un promedio de márgenes.

Lo que necesita atención se marca con una palabra en rojo, no solo con color:

- **Próximo seguimiento**: *Vencido* si es hoy o ya pasó, y *Sin fecha* si no tiene.
- **O.C. esperada**: *Vencida* si esa fecha ya pasó.
- **Vigencia**: *Vence en N días* (de 5 días o menos), *Vence hoy* o *Vencida*.

Aquí no se edita nada. Para cambiar la probabilidad o las fechas, o para comentar, abre
el proyecto desde su número y hazlo en **Seguimiento**.

- Haz clic en el encabezado de cualquier columna para ordenar; otro clic invierte el
  orden. Sin ordenar, van por **O.C. esperada**: primero la más próxima y al final los que
  no tienen fecha.
- Para ver solo los de un vendedor, usa el embudo del encabezado **Vendedor**, como en
  [Proyectos](#buscar-un-proyecto).
- Para ver todos los prospectos, no solo los relevantes, ve a [Proyectos](#buscar-un-proyecto)
  y en el embudo de **Etapa** elige *Prospecto*: tiene las mismas columnas.
- Si le bajas la probabilidad a un proyecto, deja de aparecer en la lista corta.

## Marcar un proyecto como perdido

Cuando el cliente ya no va a comprar. Se puede mientras el proyecto es [[prospecto]]. Si el
pedido se cae después de recibir la orden de compra, el proyecto no se pierde: un
administrador lo [cancela](#cancelar-un-proyecto-o-deshacer-la-orden-de-compra).
Perder el proyecto es lo mismo que perder su cotización: no hay que marcar nada en la
cotización.

1. Abre el proyecto.
2. En **Probabilidad de cierre** elige **Perdida** y escribe el **Motivo** (obligatorio):
   por qué se perdió.
3. Haz clic en **Guardar**.

Qué pasa al perderlo:

- Su etapa pasa a [[perdido]] y la página muestra **Proyecto perdido** (la única vez que
  aparece esa sección) con el motivo,
  cuándo se perdió y en qué etapa estaba.
- En el historial queda una línea *"Se perdió."* con el motivo.
- Deja de contar en la tabla de vendedores de la [página de inicio](README.md#la-página-de-inicio)
  y en el pronóstico.
- Su cotización ya no se puede revisar.
- Para verlos todos, en **Proyectos** filtra la columna **Etapa** por *Perdido*.

Si el proyecto revive, cualquier usuario puede reabrirlo con el botón **Reabrir como …**
de la página del proyecto perdido, que lo regresa a la etapa en que estaba. Es obligatorio escribir un **Comentario**. Si estaba en
prospecto, también elige con qué **Probabilidad de cierre** vuelve (Inicial a Inminente;
trae la que tenía); uno que se perdió ya en curso, antes de que existiera *Cancelado*,
vuelve a En curso. Queda un comentario *"Se reabrió como …"* y el motivo original se
conserva en el historial.

## Cancelar un proyecto o deshacer la orden de compra

Solo un administrador, desde la sección **Administración** al final de la página del
proyecto. Las dos cosas piden un **Motivo**, que queda en el historial.

:::admin
**Cancelar proyecto.** Para un pedido que se cae (también un prospecto). Escribe el
**Motivo**, haz clic en **Cancelar proyecto** y confirma. El proyecto queda
[[cancelado|Cancelado]]: la página muestra **Proyecto cancelado** con el motivo, cuándo se
canceló y en qué etapa estaba, y en el historial queda *"Se canceló."* con el motivo. No se
puede cancelar mientras tenga una factura vigente o una orden de compra al proveedor
confirmada: primero hay que cancelar esas (ver [Cancelar una orden
confirmada](ordenes-de-compra.md#cancelar-una-orden-confirmada)); la sección lo dice en
lugar del botón. Las órdenes ya canceladas no lo impiden.

**Reactivar.** En la página del proyecto cancelado, escribe el **Motivo** y haz clic en
**Reactivar como …**: regresa a la etapa en que estaba, y en el historial queda *"Se
reactivó como …"*.

**Deshacer O.C. recibida.** Para una orden de compra capturada por error (otro archivo u
otro proyecto). Escribe el **Motivo**, haz clic en **Deshacer O.C. recibida** y confirma.
El proyecto regresa a prospecto en **Inminente 90%**, sin el número ni la fecha de la orden
(quedan en el historial: *"Se deshizo la O.C. recibida (O.C. …)."*), y su cotización se
puede volver a revisar. Los archivos de la orden se conservan. No se puede si el proyecto
ya tiene factura (timbrada o registrada a mano) o una orden de compra al proveedor
confirmada (las canceladas no cuentan).
:::

## Reasignar o eliminar un proyecto

Solo un administrador. Al final de la página del proyecto está la sección
**Administración**.

:::admin
**Reasignar.** Elige el **Vendedor responsable** y haz clic en **Reasignar**. El proyecto
y todas sus cotizaciones pasan a ese vendedor, que es quien le da seguimiento y quien
lo ve como suyo. En el historial queda *"Se reasignó de … a …"*. El PDF de sus
cotizaciones, también las ya emitidas, dice el nombre del nuevo vendedor; en la página de
la cotización, **Emitió** sigue diciendo quién la emitió y **Vendedor** dice a quién se
asignó.

**Eliminar.** Sirve, por ejemplo, para limpiar cotizaciones de prueba. Haz clic en
**Eliminar proyecto** y confirma. Se borra el proyecto con todas sus cotizaciones y
revisiones, su historial, la orden de compra, sus órdenes de compra al proveedor (también
las confirmadas) y sus facturas sin timbrar. **No se puede deshacer**, y los folios
borrados no se vuelven a usar.

Un proyecto con una factura timbrada (o en proceso de timbrarse) no se puede eliminar:
es un documento fiscal. En su lugar la página explica por qué.

Un borrador que nunca se emitió no tiene proyecto: se reasigna o se elimina desde su
propia página de [cotización](cotizaciones.md#reasignar-o-eliminar-un-borrador).
:::

## Comentar un proyecto

El historial, en **Seguimiento y comentarios** (o en **Comentarios e historial**, al final,
en Orden colocada 100%), junta los comentarios de todas las
cotizaciones del proyecto, los cambios de etapa y los de probabilidad. Los más nuevos
van arriba, y cada uno dice quién lo escribió, cuándo y en qué cotización quedó.

Hay una sola caja para escribir, arriba del historial:

- Mientras el proyecto es prospecto, es el **Comentario** del seguimiento (ver
  [Anotar el seguimiento](#anotar-el-seguimiento)).
- Después, es una caja **Comentario** con su botón **Guardar**, que no pide fecha.

Este es el único lugar donde se comenta: las cotizaciones muestran los comentarios pero no
tienen caja para escribir. El comentario se guarda en la cotización vigente, así que también
se ve en la página de esa cotización. Cualquier usuario puede comentar. Los comentarios no se editan ni se
borran.
