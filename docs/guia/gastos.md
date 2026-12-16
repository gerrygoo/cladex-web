# Gastos

**Gastos** junta los gastos de operación de CLADEX (gasolina, comidas, casetas, hospedaje y
otros) con su factura. Todos los usuarios pueden subir gastos y ver los de todos. Un gasto
no se liga a ningún proyecto ni cliente: en un mismo viaje se visita al fabricante y a
varios clientes.

## Subir un gasto

1. En el menú **Gastos**, elige **Subir un gasto**.
2. Elige el **XML de la factura** (obligatorio) y, si quieres, su **PDF**.
3. Elige la **Categoría**: Gasolina, Alimentos, Casetas, Hospedaje u Otros.
4. Contesta **¿Cómo pagaste?**: Efectivo, Transferencia, Tarjeta de débito de CLADEX,
   Tarjeta de débito personal o Tarjeta de crédito personal.
5. Si quieres, escribe un **comentario**, por ejemplo *"Desayuno en Querétaro, visita a
   Copperclad y clientes"*.
6. Haz clic en **Subir gasto**.

Del XML se toman solos la fecha, el emisor (razón social y RFC), el concepto, el subtotal,
el IVA, el total, la forma de pago, el método de pago y el uso de CFDI. **Nadie captura
montos a mano.**

No se puede subir dos veces la misma factura (el mismo folio fiscal), ni una factura que ya
está en la app como factura a un cliente o de un proveedor.

Si algo está mal, la página lo dice arriba y conserva lo que elegiste; solo vuelve a elegir
los archivos.

## Revisiones al subir la factura

En cuanto subes el XML, la app lo revisa y te explica qué está mal y por qué.

- **Datos de CLADEX incorrectos → no se puede subir.** Si el RFC, la razón social, el código
  postal o el régimen fiscal de CLADEX vienen mal en la factura, no se guarda.
- **Factura en PPD → no se puede subir.** Los gastos ya están pagados, así que siempre deben
  venir en **PUE**.
- **Uso de CFDI distinto de G03 → se pide confirmación:** *"¿Estás seguro de que quieres
  subir la factura así?"*. Elige **Cancelar y pedir refacturación**, o **Subirla de todas
  formas: No me permitieron refacturar**. En ese caso el gasto queda marcado así. No tienes
  que volver a elegir los archivos.
- **Forma de pago distinta de lo que contestaste** (por ejemplo, pagaste con débito y la
  factura dice crédito) → el gasto **se guarda**, con un aviso y una refacturación
  pendiente. Se compara por tipo: efectivo (01), transferencia (03), tarjeta de débito (28)
  y tarjeta de crédito (04).
- **Efectivo de $2,000 o más** → aviso de **posiblemente no deducible**: los pagos de más
  de $2,000 deben hacerse con transferencia, cheque o tarjeta. No impide guardarlo.
  Una caseta en efectivo por menos de $2,000 pasa sin aviso.
- **Ante el SAT:** una factura **cancelada** no se puede subir. Si el emisor está en la
  **lista negra del SAT (EFOS)**, el gasto se guarda con un aviso.
- No se puede subir dos veces la misma factura.

Las reglas finales de deducibilidad se confirman con el contador.

### Pedir refacturación

Cuando la factura no se puede subir, cuando cancelas por el uso de CFDI, o cuando la forma
de pago no coincide, se te crea en [Mis pendientes](dashboard.md) un pendiente con
prioridad **muy alta**: **Pedir refacturación**, con el emisor, la fecha, el monto y la
razón exacta. Por ejemplo: *"Viene en PPD; debe ser PUE."* o *"El código postal de CLADEX
viene mal"*.

El pendiente **se completa solo** cuando subes la factura correcta: la que sustituye a la
anterior (la factura nueva la menciona), o una del mismo emisor por el mismo total. Si la
anterior ya estaba guardada, la nueva la **reemplaza**.

## Aprobación

Un gasto queda **Pendiente de aprobación** hasta que alguien con el [permiso para aprobar
gastos](administracion.md#permiso-para-aprobar-gastos) lo aprueba o lo rechaza. Los gastos
que sube alguien con ese permiso se **aprueban solos**.

Si tienes el permiso, arriba de la tabla del mes ves **Por aprobar**: los gastos que
esperan, de cualquier mes, con su botón **Aprobar**. Para rechazar uno, ábrelo (haz clic en
el emisor), escribe el **motivo del rechazo** y pulsa **Rechazar**. Un gasto rechazado se
puede aprobar después, si fue un error.

## Reembolsos

Un gasto pagado con **dinero propio** (efectivo, tarjeta de débito personal o tarjeta de
crédito personal) queda como **Reembolso pendiente** en cuanto se aprueba. Si tienes el
permiso, ves en **Reembolsos pendientes** cuánto se le debe a cada persona y el total.

Cuando se le paga, abre el gasto, escribe la **fecha** en que se pagó y, si quieres, sube el
**comprobante** (PDF o imagen), y pulsa **Marcar como reembolsado**. Un gasto pagado por
CLADEX (transferencia o tarjeta de débito de CLADEX) nunca queda como reembolso pendiente.

## Corregir o eliminar un gasto

Si tienes el permiso, en la página del gasto puedes:

- **Corregir** su categoría, cómo se pagó o su comentario. Los montos y los datos de la
  factura no se corrigen: vienen del XML. Si cambias cómo se pagó, se vuelve a comparar con
  la factura: si ahora coincide, la refacturación pendiente se completa; si no, se crea una.
- **Eliminar** el gasto, con su motivo. Deja de contar en la tabla y en los totales, pero se
  conserva con su historial.

Un gasto ya reembolsado no se puede rechazar, corregir ni eliminar.

## Historial

Cada gasto tiene su **historial** al final de su página: quién lo subió, aprobó, rechazó,
corrigió, eliminó o marcó como reembolsado, y cuándo. También quedan las diferencias de
forma de pago, las facturas subidas con "No me permitieron refacturar" y la refacturación
que lo reemplazó. Lo que se hace con el mes ya cerrado lleva la etiqueta **después del
cierre**.

## Ver los gastos del mes

Abajo del formulario están los gastos del mes, del día más antiguo al más reciente. Cada uno
muestra su fecha, quién lo subió, la categoría, el emisor, el concepto, el subtotal, el IVA,
el total, cómo se pagó, su estado, el comentario y sus archivos (**XML** y **PDF**). Usa
**Mes anterior** y **Mes siguiente** para cambiar de mes. Haz clic en el emisor para abrir
el gasto. Un gasto eliminado, o reemplazado por su refacturación, ya no aparece.

Un gasto entra al mes de la **fecha de su factura**.

## Cierre de mes

Cada mes **se cierra solo** al terminar su último día (a las 11:59 p.m., hora de la Ciudad
de México). Con el mes cerrado, solo alguien con el permiso para aprobar gastos puede subir
una factura olvidada de ese mes.
