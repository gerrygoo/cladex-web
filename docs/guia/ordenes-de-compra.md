# Órdenes de compra a proveedor

Cuando llega la orden de compra del cliente, el proyecto arma la **orden de compra al
proveedor** con las partidas de su cotización, a costo y sin margen, en el formato
"Orden de Compra" de Cladex. Primero es un **borrador**; un administrador la
**confirma**, con lo que recibe su número y su PDF queda fijo, y la descarga para
mandarla al proveedor. La app no manda correos: el PDF se envía por fuera.

| Quién | Qué puede hacer |
|---|---|
| El vendedor del proyecto | Generar, editar, ver y eliminar el borrador, y [marcar la entrega](proyectos.md#marcar-la-entrega) de una orden confirmada |
| Un administrador | Todo lo anterior, y además confirmar y descargar, crear revisiones, cancelar una orden confirmada, regresar una entrega a En proceso y dar de alta un proveedor desde la orden (QL) |
| Cualquier otro usuario | Ver las órdenes y sus PDF |

El PDF nunca muestra el precio de venta ni el margen.

## Generar la orden de compra

1. Abre el proyecto. Desde que está **En curso** (la orden del cliente ya se
   [recibió](proyectos.md#recibir-la-orden-de-compra-del-cliente)) aparece la sección
   **Orden de compra al proveedor**.
2. Haz clic en **Generar orden de compra**. Se abre el borrador con todo precargado.

La sección lista todas las órdenes del proyecto con su **Número**, **Proveedor**,
**Estado** (*Borrador*, *Confirmada*, *Reemplazada* o *Cancelada*), **Total** y **Ver PDF**.
Cada orden confirmada aparece también en la sección **Entrega**, donde se
[marca como entregada](proyectos.md#marcar-la-entrega); su página dice su **Estado de
entrega**.

En **QA, QS, QI y QALC** el proyecto lleva una sola orden de compra: una vez generada, el
botón ya no aparece (una orden confirmada se corrige con una
[revisión](#corregir-una-orden-confirmada)). En **QL** puede llevar varias (ver
[Varias órdenes en QL](#varias-órdenes-en-ql)).

## Llenar el borrador

El borrador tiene estas partes, en orden:

- **Proveedor**: en QA, QS, QI y QALC llega el
  [proveedor predeterminado de la familia](proveedores.md) del
  proyecto; puedes cambiarlo. Si la familia no tiene uno, elígelo de la lista.
- **Partidas**: las de la cotización vigente, con la cantidad del proyecto y el **costo
  sin margen** con el que se cotizó (no el del catálogo de hoy: si el costo cambió
  después, la orden respeta el de la cotización). Ver [Cómo se calculan las
  partidas](#cómo-se-calculan-las-partidas).
- **Dirección de entrega**: el **Domicilio** (obligatorio para confirmar) y las
  **Referencias** (opcional), escritos a mano en cada orden.
- **Condiciones**: la **Moneda** y la **Forma de pago** (ver
  [Condiciones](#condiciones)).
- **Datos de facturación**: el **Uso de CFDI** con que el proveedor debe facturar esta
  compra (obligatorio para confirmar). Empieza con el predeterminado de Configuración; si
  la compra es otro tipo de gasto, elige otro (p. ej. *G03 - Gastos en general*). Los demás
  son los de Cladex (razón social, RFC, régimen fiscal y domicilio fiscal) y no se capturan
  en cada orden: un administrador los mantiene en
  [Configuración del sistema](administracion.md#datos-de-facturación-en-órdenes-de-compra).
  Una revisión empieza con el uso de CFDI de la orden que corrige.

Haz clic en **Guardar borrador**; verás *"Borrador guardado."* Los totales se actualizan
al guardar. El borrador se puede dejar incompleto y terminar después.

### Cómo se calculan las partidas

- **Productos por metro o por pieza** (QA, QI, QL): Partida · Descripción · Cantidad ·
  Precio unitario · Total. El precio unitario es el costo sin margen, al centavo (p. ej.
  CCA calibre 14 a **$5.54**), y el total es cantidad × precio unitario.
- **Productos por kilo** (QS y QALC): además, **Cantidad (m)**, **Kg por metro**, **Kg** y
  **Precio por kg** (el costo sin margen por kilo). El precio unitario por metro es precio
  por kg × kg por metro, al centavo, y el total es cantidad × ese precio. Por ejemplo,
  Alumoclad 7#8: 111 m, 0.3896 kg/m, 43.25 kg, $95.00/kg → **$37.01** por metro → total
  **$4,108.11**.
- Debajo van **Subtotal**, **IVA 16%** y **Total**. En el ejemplo de QA0037 (seis partidas
  de 200 m a $5.54, $7.77 y $12.30), subtotal $10,244.00, IVA $1,639.04 y total
  $11,883.04.

Una línea libre sin costo en la cotización dice *"Sin costo en la cotización: no se puede
comprar desde aquí."* y no se puede incluir.

### Condiciones

- **Moneda**: MXN (la predeterminada) o USD. Sale como *"Precios en pesos mexicanos (MXN),
  más IVA."* o *"Precios en dólares americanos (USD), más IVA."* No se convierte ningún
  precio.
- **Forma de pago**:
  - **Transferencia electrónica por adelantado** (la predeterminada): *"Forma de pago:
    transferencia electrónica, por adelantado conforme a la cotización de referencia."*
  - **Pago de contado**: *"Forma de pago: de contado, contra entrega."*
  - **Crédito**: aparece **Días de crédito**, con los del proveedor si los tiene en su
    ficha (si no, vacío). Es obligatorio para confirmar. Sale como *"Forma de pago:
    crédito a 30 días."*
  - **Otra**: aparece un campo de texto, obligatorio para confirmar, que sale tal cual lo
    escribas (p. ej. *"50% anticipo y 50% contra entrega."*).
- Siempre salen también *"La mercancía se recibe sujeta a revisión de cantidad y
  calidad."* y *"Favor de emitir el CFDI con los datos de facturación indicados en esta
  orden."*

## Ver el PDF

En el borrador, **Ver PDF** guarda lo que escribiste y abre en otra pestaña el PDF tal
como saldrá, con la marca **BORRADOR** y, en lugar del número, *"Se asigna al
confirmar"*. Lleva el logo de Cladex.

## Confirmar y descargar

Solo un administrador confirma la orden de compra. En el borrador, un vendedor ve *"Un
administrador confirma la orden de compra y la descarga para mandarla al proveedor."*

:::admin
1. En el borrador, revisa los datos y haz clic en **Confirmar y descargar**, y acepta
   *"¿Confirmar la orden de compra? Se le asigna su número con la fecha de hoy y ya no se
   puede editar."*
2. Verás *"Orden de compra confirmada: OC-QA0037-301026."* y se descarga el PDF final,
   sin la marca de borrador. Si la descarga no empieza sola, usa el enlace
   *"descarga el PDF aquí"*.
3. Manda el PDF al proveedor por correo, por fuera de la app.

El número es **OC-** el folio del proyecto **-** la fecha de confirmación (día, mes y año
de dos cifras, hora de la Ciudad de México): confirmada el 30/10/2026, la de QA0037 es
**OC-QA0037-301026**. La fecha del PDF es la de confirmación, y el **Vendedor** es el
responsable del proyecto.

Una orden confirmada ya no se edita. Su PDF queda fijo: aunque después cambien los datos
del proveedor o de Cladex, se vuelve a descargar igual, con **Descargar PDF** en su
página.

No se puede confirmar si falta algo; la orden se queda en borrador y el campo dice qué:

| Mensaje | Qué hacer |
|---|---|
| *Elige el proveedor.* | Elige uno de la lista. |
| *Escribe el domicilio de entrega.* | Escribe el **Domicilio** en Dirección de entrega. |
| *Elige al menos una partida.* | Marca alguna partida. |
| *Escribe los días de crédito.* | Con **Crédito**, escribe los días. |
| *Escribe la forma de pago.* | Con **Otra**, escribe el texto. |
| *Elige el uso de CFDI con que el proveedor debe facturar.* | Elige el **Uso de CFDI** en Datos de facturación. |
| *Faltan datos de facturación de Cladex…* | Complétalos en [Configuración del sistema](administracion.md#datos-de-facturación-en-órdenes-de-compra). |

:::

## Tiempo de entrega del proveedor

Un administrador anota cuánto tarda el proveedor en entregar, en **días** o en **semanas**,
contados desde que se confirma la orden. Los días se cuentan de lunes a viernes, sin los
[días inhábiles](administracion.md#días-inhábiles), y una semana son 5 de esos días. Se
puede anotar en el borrador o después de confirmarla.

1. En la orden de compra, en **Tiempo de entrega del proveedor**, escribe el **Mínimo**.
   Si el proveedor da un rango («de 2 a 3 semanas»), escribe también el **Máximo**;
   si da un solo número («5 días»), deja el máximo vacío.
2. En **En**, elige **días** o **semanas**.
3. Haz clic en **Guardar tiempo de entrega**.

Una orden confirmada muestra la fecha esperada, p. ej. confirmada el lunes 04/01/2027:

- de 5 a 10 días: *Entrega esperada: del 11/01/2027 al 18/01/2027*;
- 5 días: *Entrega esperada: 11/01/2027*;
- de 2 a 3 semanas: *Entrega esperada: del 18/01/2027 al 25/01/2027*.

Cada cambio queda en el historial del proyecto con quién lo hizo. Para quitarlo, deja los
dos campos vacíos y guarda. Una revisión conserva el tiempo de entrega y lo sigue contando
desde la confirmación de la orden original. Sin tiempo de entrega no hay aviso de entrega
atrasada.

## Corregir una orden confirmada

Una orden confirmada se corrige con una revisión, que solo crea un administrador. La
anterior queda como **Reemplazada**.

:::admin
1. Abre la orden confirmada (su número en la sección del proyecto).
2. En **Crear revisión**, escribe el **Motivo** (obligatorio, p. ej. *"Se corrigió la
   dirección de entrega"*) y haz clic en **Crear revisión**. El motivo queda en el
   historial del proyecto: *"Revisión de la orden de compra OC-QA0037-301026. Motivo: …"*
3. Se abre un borrador con los datos de la anterior. Corrige y haz clic en **Confirmar y
   descargar**.

La revisión recibe el número de la original con **-R1** (luego -R2, …), p. ej.
**OC-QA0037-301026-R1**: el número conserva la fecha original y el campo **Fecha** del PDF
dice la de la revisión. La anterior queda como **Reemplazada** y se puede seguir
consultando y descargando. Mientras la revisión es borrador, la original sigue
**Confirmada**; si eliminas el borrador de la revisión, no cambia nada.

Una revisión no cambia la entrega: si la orden ya estaba entregada, la revisión confirmada
sigue entregada.
:::

## Cancelar una orden confirmada

Para no comprarle a ese proveedor (por ejemplo, para cambiar de proveedor), un
administrador cancela la orden. No se corrige: para corregirla se usa una
[revisión](#corregir-una-orden-confirmada).

:::admin
1. Abre la orden confirmada (su número en la sección del proyecto).
2. En **Cancelar orden de compra**, escribe el **Motivo** (obligatorio) y haz clic en
   **Cancelar orden de compra**, y confirma.
3. Verás *"Orden de compra cancelada."* La orden queda como **Cancelada**, con quién la
   canceló, cuándo y el **Motivo de la cancelación**, y en el historial del proyecto queda
   *"Se canceló la orden de compra OC-…"* con el motivo.

- Una orden cancelada se sigue consultando y descargando, pero ya no cuenta: sus partidas
  quedan libres para otra orden (en QA, QS, QI y QALC vuelve a aparecer **Generar orden de
  compra**; la nueva lleva el siguiente sufijo, p. ej. **OC-QA0037-051126-2**), y si el
  proyecto no tiene otra orden confirmada su [[estado de entrega]] regresa a *Sin emitir
  O.C.*
- Una orden **entregada** no se puede cancelar: su página dice *"No se puede cancelar: ya
  está entregada."* Si se marcó por error, primero
  [regrésala a En proceso de entrega](proyectos.md#marcar-la-entrega).
- Si la orden tenía una revisión en borrador, esa revisión se elimina con ella.
- No se puede deshacer.
:::

## Varias órdenes en QL

En un proyecto **QL** cada orden es para un proveedor, con las partidas que le tocan:

- Si en la cotización se capturó el proveedor en la
  [Cotización del proveedor](cotizaciones.md#cotización-del-proveedor-en-ql) y coincide
  con uno del catálogo (por nombre comercial o razón social), llega preseleccionado.
- En **Partidas**, marca las que van en esta orden. Una partida que ya está en otra orden
  del proyecto dice *"Ya está en OC-…"* (o *"Ya está en un borrador."*) y llega sin
  marcar.
- Para otro proveedor, haz clic en **Generar otra orden de compra**: trae las partidas que
  ninguna otra orden tiene. A partir de la segunda, el número lleva un sufijo:
  **OC-QL0010-301026-2**, **-3**, etc.

:::admin
Si el proveedor no está en el catálogo, un administrador lo da de alta sin salir de la
orden: abre **Dar de alta un proveedor nuevo**, llena **Nombre comercial**, **RFC**,
**Razón social** y la dirección fiscal (y, si quieres, **Régimen fiscal** y **Días de
crédito**) y haz clic en **Dar de alta y elegir**. Se guarda el borrador, se crea el
proveedor y queda elegido: *"Proveedor dado de alta y elegido."* Sus contactos y datos
bancarios se completan después en [Proveedores](proveedores.md). Si se parece a uno que
ya existe, la app lo avisa; elige el existente o marca *"Es un proveedor distinto: darlo
de alta de todos modos"*.
:::

Un vendedor ve *"Si el proveedor no está en la lista, pide a un administrador que lo dé
de alta."*

## Eliminar un borrador

En el borrador, haz clic en **Eliminar borrador** y confirma. Solo se eliminan
borradores; una orden confirmada se queda.

## Proveedores con órdenes de compra

Un proveedor con órdenes de compra (en cualquier estado) ya no se puede eliminar del
catálogo; un administrador puede marcarlo como inactivo (ver [Proveedores](proveedores.md)).

:::admin
## Cuentas por pagar

Cada orden de compra que se confirma abre su **cuenta por pagar**: lo que se le debe al
proveedor por esa orden. Solo los administradores la ven y la llenan. Las órdenes
confirmadas antes de que existieran las cuentas por pagar no tienen una.

La cuenta está en la página de la orden de compra, en **Cuenta por pagar**. En la tabla
**Orden de compra al proveedor** del proyecto se ve su estado y su saldo.

- **Monto**: el total de la factura del proveedor. Mientras no llega, el de la orden de
  compra.
- **Condición**: **Contado** o **Crédito** con sus días. Empieza con los días de crédito
  de la orden de compra, si su forma de pago es crédito.
- **Vencimiento**: la fecha de la factura más los días de crédito (con contado, la misma
  fecha de la factura).
- **Estado**: **Pendiente de factura**, **Por pagar**, **Pagado parcial**, **Falta
  complemento**, **Pagado** o **Vencido** (desde el día siguiente al vencimiento, con los
  días de atraso).

Si se corrige la orden con una revisión, la cuenta pasa a la revisión, con su factura y sus
pagos. Si se cancela, ya no se le registra nada.

### Cambiar la condición o el vencimiento

Haz clic en **Cambiar condición o vencimiento**. Escribe los **Días de crédito** (0 para
contado) y, si el proveedor dio otra fecha, el **Vencimiento**. Vacío, se calcula solo.
Haz clic en **Guardar**. El cambio queda en el historial del proyecto.

### Subir la factura del proveedor

1. Haz clic en **Subir la factura del proveedor**.
2. Sube el **XML de la factura** (obligatorio) y, si quieres, su **PDF**.
3. Haz clic en **Subir factura**.

Del XML se toman el folio fiscal, la fecha, el emisor, el subtotal, el IVA, las
retenciones (la de ISR y la de IVA por separado), el total, la moneda y si es PUE o PPD. No se captura nada a mano. Una factura
ya registrada no se puede subir otra vez.

Al subirla, la app la revisa ante el SAT (a través de Facturoporti):

- **Cancelada** ante el SAT: no se puede subir. Pide al proveedor la vigente.
- **Vigente**: lo dice junto a la fecha en que se revisó.
- Si el SAT **todavía no la encuentra** (puede tardar unas horas en aparecer) o no se pudo
  revisar, se guarda igual y aparece **Revisar de nuevo ante el SAT**.

También revisa si el emisor está en la **lista negra del SAT (EFOS)**, la de empresas que
facturan operaciones simuladas. Si aparece como presunto o definitivo, la app lo avisa en
grande: sus facturas podrían no ser deducibles; confírmalo con el contador. No impide nada.

La app avisa, sin impedir nada, si la factura no es para Cladex, si la emitió otro que no
es el proveedor de la orden, o si está en otra moneda. Si su total no coincide con el de la
orden de compra, dice *"La factura tiene una diferencia de $X contra la orden de compra"*:

- Si la diferencia está bien (por ejemplo, unos pesos por decimales), haz clic en
  **Ignorar la diferencia**. Queda registrado quién la aceptó.
- Si la factura está mal, haz clic en **Quitar la factura**, escribe el motivo y sube la
  correcta. Los pagos se quedan.

### Registrar un pago al proveedor

1. Haz clic en **Registrar pago al proveedor**.
2. Escribe la **Fecha de pago**, el **Monto** (en la moneda de la cuenta) y la **Forma de
   pago**.
3. Si tienes el comprobante, elige **Sí** y súbelo (PDF, JPG o PNG). Es opcional.
4. Haz clic en **Guardar pago**.

El monto no puede pasar del saldo. Se puede pagar antes de que llegue la factura. Un pago
registrado por error se quita con **Eliminar**, con el motivo.

### Complementos de pago del proveedor

Si la factura del proveedor es **PPD**, por cada pago el proveedor emite un complemento de
pago, a más tardar el día 5 del mes siguiente al pago. Mientras no se sube, el pago dice
**Falta complemento del proveedor**, con la fecha en que debía llegar. Una cuenta pagada
por completo a la que le falta algún complemento queda como **Falta complemento**, no como
Pagado.

1. En **Complementos de pago del proveedor**, haz clic en **Subir complemento de pago**.
2. Sube el **XML del complemento** (obligatorio) y, si quieres, su **PDF**.
3. Haz clic en **Subir complemento**.

El complemento se liga solo al pago que cubre: el que tiene el mismo monto (si hay varios,
el del mismo día). Si ese pago no estaba registrado, se registra con la fecha y el monto
del complemento. Las partes del complemento que pagan otras facturas no cuentan en esta
cuenta; súbelo también en la cuenta de esas otras órdenes de compra.

Un complemento **cancelado** ante el SAT no se puede subir. La columna **Ante el SAT** de
la tabla dice si cada uno está vigente; si no se pudo revisar, tiene el botón **Revisar**.

Un complemento subido por error se quita con **Quitar**, con el motivo: sus pagos vuelven
a quedar sin complemento.

Los administradores que lo pidan en [Mi cuenta](acceso.md#recibir-avisos) reciben un correo
el día 5 de cada mes con los complementos que faltan, y otro cada día a las 9:00 con las
cuentas que vencen en 5, 3 o 1 días, las que vencen ese día y las vencidas sin pagar.

### Cuadre de costos

En el proyecto, debajo de la tabla **Orden de compra al proveedor**, el **Cuadre de costos
(sin IVA)** compara el **Costo registrado** (el de la cotización) con lo que suman las
**Órdenes de compra** y las **Facturas de proveedores**. En QL se suman todos sus
proveedores. La **Diferencia** es facturas menos costo registrado.

- Mientras falte la factura de alguna orden, dice **Faltan facturas de proveedor** con el
  proveedor y la orden, para que no parezca descuadre.
- Una factura en dólares no se suma: aparece en **Pendiente de cuadrar a mano**.
- La diferencia se marca como **descuadre** si alguna factura no coincide con su orden de
  compra y nadie aceptó la diferencia (**Ignorar la diferencia**). Si todas coinciden, lo
  que queda viene de las órdenes de compra contra la cotización (por ejemplo, centavos
  por redondeo) y no se marca.

Solo aparece cuando todas las órdenes confirmadas del proyecto tienen cuenta por pagar.

### La lista de cuentas por pagar

En **Proyectos** → **Cuentas por pagar** están todas: proveedor, orden de compra,
proyecto, factura, moneda, monto, pagado, saldo, vencimiento y estado. Primero las
vencidas y luego por vencimiento. Por omisión muestra las **Pendientes** (todas menos las
pagadas); arriba se filtran por estado y por moneda. El filtro **Falta complemento**
muestra todas las que tienen algún pago sin complemento, estén pagadas o no.

Hasta abajo está el saldo en pesos y el saldo en dólares, por separado. La app no
convierte dólares a pesos.
:::
