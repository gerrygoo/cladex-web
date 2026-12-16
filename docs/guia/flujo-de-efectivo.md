# Flujo de efectivo

**Proyectos → Flujo de efectivo** (solo administradores) junta en una sola página lo que va
a entrar de los clientes ([Cuentas por cobrar](facturas.md#cuentas-por-cobrar)) y lo que va a
salir a los proveedores ([Cuentas por pagar](ordenes-de-compra.md#cuentas-por-pagar)), para
saber cómo viene el efectivo.

La página tiene tres bloques, en este orden:

1. **Cuentas por cobrar**: lo que nos deben los clientes.
2. **Cuentas por pagar**: lo que les debemos a los proveedores.
3. **Flujo**: donde se cruzan. Los totales por cobrar, por pagar y el neto, el **saldo en
   bancos** y el **resumen** por semana y por mes.

Los filtros de arriba aplican a los tres bloques.

## Cuentas por cobrar y cuentas por pagar

Cada bloque tiene una línea por cada cuenta con saldo pendiente:

- El **cliente** (en cuentas por cobrar) o el **proveedor** (en cuentas por pagar), y el
  **proyecto**.
- La **factura**: la que emitimos al cliente o la que subimos del proveedor. Haz clic en
  ella para abrir la factura o la cuenta y registrar un pago.
- La **moneda** y, en esa moneda, el **total** y el **saldo**. Las cuentas por cobrar traen
  además la **retención de ISR** y la **retención de IVA**.
- El **vencimiento** y el **estado**: *Vencido*, *Por vencer* (vence en 7 días o menos) o
  *Al corriente*. Una cuenta por cobrar de **Contado** no tiene vencimiento: se cuenta como
  de esta semana.

En cada bloque, lo **vencido** va separado y hasta arriba. Después sigue todo lo demás, del
vencimiento más cercano al más lejano. Abajo, el **Total por cobrar** (o **Total por
pagar**) de cada moneda.

El aviso de las órdenes de compra que todavía no tienen la factura del proveedor sale en el
bloque de cuentas por pagar.

Al registrar un pago, en el Cobro del proyecto o en la cuenta por pagar, la línea baja su
saldo; con el último pago, desaparece.

## Flujo

Arriba del bloque, una tabla con lo **por cobrar**, lo **por pagar** y el **neto** (lo por
cobrar menos lo por pagar) de cada moneda.

### Saldo en bancos

Es opcional. Abre **Actualizar el saldo en bancos** y escribe el saldo total en pesos (la
suma de todas las cuentas en pesos), el saldo total en dólares, o los dos, con la **fecha**
del saldo, y haz clic en **Guardar saldo**. Deja vacío el que no cambió. Un sobregiro se
escribe con signo menos (-1,500.00).

Junto a cada saldo se ve su fecha (*actualizado el 01/12/2026*). Si tiene **más de 7 días**,
se marca como **Saldo desactualizado**. Cada saldo que guardas queda en el **Historial del
saldo**, con quién lo capturó y cuándo.

### Resumen por semana y por mes

Por cada moneda, una tabla por semana (de lunes a domingo) con lo **por cobrar**, lo **por
pagar** y el **neto** (lo por cobrar menos lo por pagar). La primera fila, **Vencido**, junta
lo que ya se debía. **Por mes, en MXN** (o USD) abre la misma tabla por mes.

Si capturaste el saldo en bancos, cada fila trae además el **Saldo al cierre**: el saldo en
bancos, más lo que entra, menos lo que sale, semana tras semana, empezando por lo vencido.
Una semana que cierra en negativo se marca con **Te quedas corto**, para verlo con
anticipación. Sin saldo capturado, el resumen muestra solo el neto.

El resumen suma lo que se ve con los filtros. Con un filtro de **Tipo** o de **Estado** no
proyecta el saldo, porque ya no es todo lo que entra y sale.

## De dónde salen los montos

Siempre de las **facturas** y de los **pagos registrados**, nunca de la cotización ni de la
orden de compra:

- Por cobrar: el total de la factura que emitimos. Una factura capturada antes de facturar
  en la app usa el total del proyecto y dice *Sin factura en el sistema*.
- Por pagar: el total de la factura del proveedor. Una orden de compra cuyo proveedor
  todavía no manda factura **no entra** al flujo; un aviso arriba dice cuántas hay, con un
  enlace a Cuentas por pagar para verlas.

Las retenciones de ISR y de IVA se toman del XML de cada factura. El **saldo ya viene con
ellas descontadas**, porque eso es lo que realmente entra o sale del banco.

## Filtros

Arriba elige el **Periodo** (todo, o las próximas 4 u 8 semanas, o 3 meses), el **Tipo**,
el **Estado** y la **Moneda**, y haz clic en **Filtrar**. Aplican a los tres bloques. El
periodo cuenta semanas de lunes a domingo; lo vencido siempre aparece, porque ya se debe. Con
el **Tipo** en *Por cobrar*, el bloque de cuentas por pagar dice *Oculto por el filtro de
tipo* (y al revés). **Quitar filtros** regresa a la página completa.

Pesos y dólares van siempre **por separado**: la app no convierte; si necesitas todo en
pesos, haz la conversión por fuera.

## Exportar a Excel

**Exportar a Excel**, debajo de los filtros, descarga un archivo con lo mismo que ves en
pantalla, con los filtros aplicados. Sirve, por ejemplo, para mandárselo al contador como
evidencia. Trae cuatro hojas, con la misma separación que la página:

- **Por cobrar** y **Por pagar**: una línea por cuenta, primero lo vencido, con el total por
  moneda.
- **Por semana** y **Por mes**: el resumen, separado en pesos y en dólares, con el saldo al
  cierre si capturaste el saldo en bancos.

Los montos son números y las fechas son fechas, así que en Excel se pueden sumar, filtrar y
ordenar. Arriba de cada hoja dice la fecha del día y los filtros que se usaron.
