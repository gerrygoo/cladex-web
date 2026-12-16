# Flujo de efectivo

**Proyectos → Flujo de efectivo** (solo administradores) junta en una sola lista lo que va a
entrar de los clientes ([Cuentas por cobrar](facturas.md#cuentas-por-cobrar)) y lo que va a
salir a los proveedores ([Cuentas por pagar](ordenes-de-compra.md#cuentas-por-pagar)), para
saber cómo viene el efectivo.

## Qué se ve

Una línea por cada cuenta con saldo pendiente:

- **Tipo**: *Por cobrar* (un cliente nos debe) o *Por pagar* (le debemos a un proveedor).
- El **cliente o proveedor** y el **proyecto**.
- La **factura**: la que emitimos al cliente o la que subimos del proveedor. Haz clic en
  ella para abrir la factura o la cuenta y registrar un pago.
- La **moneda** y, en esa moneda, el **total**, la **retención de ISR**, la **retención de
  IVA** y el **saldo**.
- El **vencimiento** y el **estado**: *Vencido*, *Por vencer* (vence en 7 días o menos) o
  *Al corriente*. Una cuenta por cobrar de **Contado** no tiene vencimiento: se cuenta como
  de esta semana.

Lo **vencido** de los dos lados va separado y hasta arriba. Después sigue todo lo demás, del
vencimiento más cercano al más lejano.

Al registrar un pago, en el Cobro del proyecto o en la cuenta por pagar, la línea baja su
saldo; con el último pago, desaparece.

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
el **Estado** y la **Moneda**, y haz clic en **Filtrar**. El periodo cuenta semanas de lunes
a domingo; lo vencido siempre aparece, porque ya se debe. **Quitar filtros** regresa a la
lista completa.

## Totales

Abajo hay, por moneda, lo **por cobrar**, lo **por pagar** y el **neto** (lo por cobrar
menos lo por pagar) de las líneas que se ven. Pesos y dólares van **por separado**: la app no
convierte; si necesitas todo en pesos, haz la conversión por fuera.
