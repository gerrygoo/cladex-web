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

## Aprobación

Un gasto queda **Pendiente de aprobación** hasta que alguien con el [permiso para aprobar
gastos](administracion.md#permiso-para-aprobar-gastos) lo aprueba o lo rechaza. Los gastos
que sube alguien con ese permiso se **aprueban solos**.

## Ver los gastos del mes

Abajo del formulario están los gastos del mes, del día más antiguo al más reciente. Cada uno
muestra su fecha, quién lo subió, la categoría, el emisor, el concepto, el subtotal, el IVA,
el total, cómo se pagó, su estado, el comentario y sus archivos (**XML** y **PDF**). Usa
**Mes anterior** y **Mes siguiente** para cambiar de mes.

Un gasto entra al mes de la **fecha de su factura**.

## Cierre de mes

Cada mes **se cierra solo** al terminar su último día (a las 11:59 p.m., hora de la Ciudad
de México). Con el mes cerrado, solo alguien con el permiso para aprobar gastos puede subir
una factura olvidada de ese mes.
