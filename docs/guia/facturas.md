# Facturas

La app timbra las facturas de los proyectos y sus comprobantes de pago con Facturoporti, el
proveedor de certificación (PAC) de Cladex. Una factura timbrada es un CFDI ante el SAT: ya
no se edita, solo se cancela o se sustituye. Crear, timbrar y cancelar facturas es **solo
para administradores**; cualquier usuario puede verlas y descargarlas desde su proyecto o
desde la tabla de **Proyectos → Facturas**.

Una factura hecha fuera de la app (por ejemplo, en el portal de Facturoporti) se registra
subiendo su XML: ver [Registrar la factura](proyectos.md#registrar-la-factura). Es la forma
de facturar mientras la app no timbre, y queda siempre como respaldo.

## La tabla de Facturas

**Proyectos → Facturas** muestra todos los proyectos con la orden de compra del cliente
recibida y su **Estado de facturación**:

- **Pendiente**: tiene orden de compra y todavía no tiene factura.
- **Pendiente complemento de pago**: tiene factura P.P.D. y le falta su comprobante de pago.
- **Facturada**: tiene factura P.U.E., o factura P.P.D. con su comprobante de pago.

Por cada proyecto se ven el cliente, el costo, el precio de venta sin IVA, la utilidad y el
margen, el vendedor, el número y la fecha de la orden de compra, los **días pendiente**
(desde la fecha de la orden de compra, mientras la factura esté pendiente) y el **folio
fiscal** de su factura, que la abre. Abajo, los totales sin IVA.

Si un proyecto *Pendiente complemento de pago* tiene un pago en Cobro sin su complemento,
su estado avisa cuando se acerca o ya pasó la fecha límite del SAT, el **día 5 del mes
siguiente al pago**: *"Complemento vence el …"* o *"Complemento vencido (…)"*.

La columna **Condiciones de pago** dice *Contado*, *Crédito 30 días · Vence [fecha]* o, si
todavía no hay factura, *Vence 30 días después de facturar*. Si ya venció y no está pagado,
dice **Vencido**, resaltado. Se registran en el proyecto: ver [Condiciones de
pago](proyectos.md#condiciones-de-pago-contado-o-crédito). Al ordenar, primero va Contado y
luego los créditos, del vencimiento más antiguo al más reciente.

Primero salen los pendientes, luego los que esperan su comprobante de pago y al final los
facturados, cada grupo del más antiguo al más reciente. Como en el Pronóstico, haz clic en
un encabezado para ordenar y usa el embudo de **Estado de facturación**, **Condiciones de pago**, **Cliente** o
**Vendedor** para filtrar. Para facturar, abre el proyecto desde su número.

:::admin
## Cuentas por cobrar

**Proyectos → Cuentas por cobrar** (solo administradores) junta todo lo que nos deben los
clientes: cada proyecto **facturado** que todavía tiene **saldo** en su Cobro. Al registrar
el último pago, el proyecto sale de la lista.

Por cada proyecto se ven su número (con su nombre), el cliente, el vendedor, la factura (su
folio y su fecha), la **moneda** (MXN o USD) y, en esa moneda, el **total** con IVA, lo
**pagado** y el **saldo**. El total es el de la **factura**, no el de la cotización; si la
factura trae retenciones de ISR o de IVA, ya vienen descontadas, porque eso es lo que paga
el cliente. Una factura capturada antes de facturar en la app usa el total del proyecto.
También su **vencimiento**: la fecha de la factura más los días de crédito del proyecto (ver
[Condiciones de pago](proyectos.md#condiciones-de-pago-contado-o-crédito)). Un proyecto de
**Contado** no tiene vencimiento.

El **Estado** de cada cuenta:

- **Vencido**: desde el día siguiente al vencimiento, con los días de atraso.
- **Por vencer**: vence en 7 días o menos (*vence hoy*, *vence mañana*, *en 5 días*).
- **Al corriente**: falta más de una semana para su vencimiento, o es de Contado.

Primero salen los vencidos y luego el resto, del vencimiento más cercano al más lejano. Haz
clic en un encabezado para ordenar y usa el embudo de **Cliente**, **Vendedor**, **Moneda** o
**Estado** para filtrar. **Ver cobro** abre el Cobro del proyecto para registrar un pago.

Abajo hay un **total por moneda**: uno en pesos y otro en dólares. La app **no convierte**
dólares a pesos; si necesitas el total en pesos, haz la conversión con el tipo de cambio del
día por fuera.
:::

## Antes de facturar

Una sola vez, en **Configuración del sistema** (administradores):

1. En **Facturación → Emisor**, los datos de Cladex como están en su constancia de
   situación fiscal: RFC, razón social (sin «S.A. de C.V.»), régimen fiscal, código postal
   del lugar de expedición y las series (*F* para facturas y *P* para pagos, si no se
   cambian).
2. En cada producto, sus **Datos para facturar (SAT)**: la clave de producto y la clave de
   unidad ([Productos](productos.md#datos-para-facturar-sat)). En **Productos**, el botón
   **Sin datos para facturar** muestra los que aún no las tienen.
3. En **Familias**, la **clave de producto SAT** de cada familia (8 dígitos, confírmala con
   el contador): la usan las líneas libres y los productos que aún no tienen la suya.
4. En **Unidades**, la **clave de unidad SAT** de cada unidad (*MTR* metro, *KGM* kilogramo y
   *H87* pieza ya vienen puestas): la usan los productos que aún no tienen la suya.

Y para cada cliente que se va a facturar, sus **datos fiscales** en su ficha: RFC, razón
social, régimen fiscal, código postal fiscal y uso de CFDI
([Clientes](clientes.md#dar-de-alta-un-cliente)).

## Crear una factura

1. Abre el proyecto. Tiene que estar **En curso**, con su orden de compra.
2. En **Facturación**, haz clic en **Crear factura**.

La factura empieza como **borrador** con las partidas de la cotización emitida: cantidades,
precios e importes no cambian. Revisa y completa:

- **Uso de CFDI**: viene el **uso de CFDI predeterminado** del cliente, si tiene uno, y se
  puede cambiar. La lista solo ofrece los usos que el SAT permite para el **régimen fiscal**
  del cliente (por ejemplo, un cliente en *605 - Sueldos y salarios* no puede recibir
  *G01 - Adquisición de mercancías*); si el elegido no es válido para su régimen, la factura
  no se valida y dice por qué.
- **Método de pago**: **PUE** (el cliente ya pagó) o **PPD** (el pago se completa después
  con un comprobante de pago). Viene elegido si el proyecto ya tenía uno guardado, de
  cuando se pedía al recibir la orden de compra; si no, dice *Sin elegir* y hay que
  elegirlo.
- Con PUE, la **forma de pago** con que pagó el cliente. Una factura PPD lleva forma de
  pago *99 - Por definir*; si cambias el método, haz clic en **Guardar borrador** para que
  la página pida (o quite) la forma de pago.
- Con PPD, los **Días de crédito**: vienen los del proyecto (vacío si es de contado). Si
  los cambias aquí, se cambian en el proyecto y quedan en su historial, como en
  [Condiciones de pago](proyectos.md#condiciones-de-pago-contado-o-crédito). La factura
  dice *"Condiciones de crédito: 30 días naturales a partir de la fecha de emisión
  (Vencimiento: …)"*, con la fecha de vencimiento calculada desde la fecha de la factura.
- **Condiciones comerciales** (opcional), hasta 500 caracteres, p. ej. *"2% de descuento
  si se paga dentro de 10 días"*. Es solo texto: no cambia los montos.

  Los días de crédito y las condiciones comerciales van en el XML de la factura (en sus
  *Condiciones de pago*) y en su PDF, debajo del total.
- **Enviar por correo a**: Facturoporti manda el XML y el PDF a estas direcciones al
  timbrarla. Puedes dejarlo vacío y mandarla tú.
- En cada partida, la **clave de producto SAT**, la **clave de unidad SAT**, la unidad y la
  descripción. Empiezan con las claves del producto; si el producto no las tiene, con la
  clave de su familia y la de su unidad. Las líneas libres de una QL se capturan aquí.
- **Facturar en kilos.** En las cotizaciones por metro y peso (QS, QG), un producto cuya
  clave de unidad SAT es *KGM* sale en **kilos**: la cantidad son los kilos que calculó la
  cotización y el precio unitario es el importe de la partida entre esos kilos. El importe
  y el total no cambian. Por ejemplo, 1,000 m de un cable de 0.6078 kg/m por $123,811.11
  salen como 607.80 KGM a $203.703702. Un producto con *MTR* sale en metros, como se
  cotizó.

**Si faltan datos para facturar,** el borrador lo dice arriba:

- *"Faltan datos fiscales del cliente: …"* (RFC, razón social, código postal fiscal o
  régimen fiscal) con el botón **Completar datos del cliente**. En el cliente siguen siendo
  opcionales para cotizar; solo se piden al facturar.
- *"Faltan datos para facturar en: …"*, con cada partida cuyo producto no tiene su clave de
  producto o de unidad SAT y el enlace **Completar sus claves SAT**.

En los dos casos, al guardar regresas a la factura, y las claves del producto ya quedan en
el borrador.

Haz clic en **Guardar borrador** para seguir después, o en **Guardar y validar**. Si falta
algo, la página dice qué (*"Para validarla falta: …"*), p. ej. una clave que no existe en
el catálogo del SAT.

### Ver el PDF antes de timbrar

Para revisar cómo va a quedar, haz clic en **Guardar y ver PDF**: guarda el borrador y abre
en otra pestaña una **vista previa** en PDF, con las partidas, los totales y los datos del
emisor y del cliente tal como se mandarán a timbrar. Dice **VISTA PREVIA · SIN TIMBRAR**: no
es un CFDI ni tiene validez fiscal, y no lleva folio fiscal, sellos ni código QR (se agregan
al timbrar). Ya validada, o si Facturoporti la rechazó, la vista previa está en **Ver PDF
(vista previa, sin timbrar)**.

## Timbrar una factura

Validada, la factura queda **lista para timbrar**, con su serie y folio (p. ej. *F-12*).

1. Revisa las partidas y el total; si quieres verla impresa, abre **Ver PDF (vista previa,
   sin timbrar)**.
2. Haz clic en **Timbrar** y confirma.

Si sale bien queda **timbrada**: ves su **folio fiscal (UUID)**, y el
[Estado de facturación](proyectos.md#los-estados-de-un-proyecto-en-curso) del proyecto
cambia solo (P.U.E.: *Facturada*; P.P.D.: *Pendiente complemento de pago*). La etapa del
proyecto no cambia, y en su historial queda *"Factura … timbrada"* con el folio fiscal. Para
cambiar algo antes de timbrar, usa **Regresar a borrador para corregir**.

### Si queda «Timbrado incierto»

Pasa cuando Facturoporti no contesta a tiempo o contesta algo que no se entiende: no se sabe
si se timbró. Haz clic en **Reintentar con la misma solicitud**. Es seguro: se manda
exactamente lo mismo, y a una solicitud idéntica Facturoporti responde con el timbre que ya
hizo, así que nunca se timbra dos veces.

### Si Facturoporti la rechaza

La factura queda **Rechazada** con el motivo que dio el SAT o Facturoporti (por ejemplo, un
RFC o régimen del cliente que no coincide con el SAT). No se timbró nada. Corrige el dato (en
la ficha del cliente o en el borrador), haz clic en **Regresar a borrador para corregir** y
valídala otra vez.

## Descargar el XML y el PDF

En una factura timbrada, **Descargar PDF** y **Descargar XML**. El XML es el documento
legal; el PDF es su representación impresa (con el código QR para verificarla en el SAT) y
siempre se genera a partir del XML.

## Emitir el complemento de pago de una factura P.P.D.

Cada pago del cliente lleva su propio complemento de pago, siempre sobre la misma factura
P.P.D. Si el cliente paga todo de una vez, es un solo complemento.

1. Registra el pago en la sección **Cobro** del proyecto
   ([Registrar un pago](proyectos.md#registrar-un-pago)).
2. En la fila de ese pago, haz clic en **Emitir complemento de pago**. Se abre el
   complemento en borrador con la **fecha** y el **monto** del pago, su número de
   **parcialidad**, el **saldo anterior** de la factura y el **saldo insoluto** (lo que
   queda después de este pago).
3. Revisa la **forma de pago**: viene con la que se eligió al registrar el pago. Sin ella
   el complemento no pasa la validación.
4. Haz clic en **Guardar y ver PDF** para revisarlo. Todavía no se timbra.
5. **Validar**, y luego **Timbrar**.

Al timbrarlo, la fila del pago en Cobro muestra el folio fiscal del complemento. Cuando los
complementos cubren el total de la factura, el Estado de facturación del proyecto queda
*Facturada*.

- La fecha y el monto son los del pago. Si están mal, elimina el pago en Cobro (el
  borrador se descarta con él) y regístralo de nuevo.
- Se hace un complemento a la vez: si otro pago tiene su complemento en borrador,
  termínalo primero.
- Un pago no puede ser mayor que el saldo pendiente de la factura.
- La página de la factura lista sus complementos y su saldo pendiente.

## Corregir una factura timbrada

Una factura timbrada no se edita: se **sustituye**.

1. En la factura, haz clic en **Crear factura que la sustituye**. Sale un borrador con sus
   mismos datos.
2. Corrígelo, valídalo y tímbralo.
3. Regresa a la factura original y cancélala con el motivo **01 - Comprobante emitido con
   errores con relación**: la app indica sola cuál la sustituye.

## Cancelar una factura

En la factura timbrada, en **Corregir o cancelar**, elige el **motivo** y haz clic en
**Cancelar ante el SAT**. Según el caso, el SAT la cancela en el momento o espera a que el
receptor acepte (**Cancelación en espera**); en ese caso usa **Consultar el estado en el
SAT** más tarde. Si el receptor la rechaza, la factura sigue vigente.

> Una factura con un comprobante de pago timbrado no se cancela hasta cancelar antes el
> pago. Cancelar una factura no regresa el proyecto de etapa: si hace falta, un
> administrador lo regresa a mano.

## Facturas de prueba

En el [ambiente de pruebas](administracion.md#ambiente-de-pruebas) las facturas se timbran
con el servidor de pruebas de Facturoporti: dicen **Pruebas: sin validez fiscal** y su PDF
lleva la marca *SIN VALIDEZ FISCAL*. Nunca se confunden con las reales.
