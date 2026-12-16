# Leads

Un **lead** es una persona que pide precios sin que todavía haya un proyecto: alguien que
quiere conocer los precios de una familia, o un contacto nuevo que todavía no pide nada
concreto. Los leads tienen su propia lista y su propio seguimiento, y **no cuentan** en
Proyectos, Pronóstico ni en el Dashboard. Cuando el lead pide algo concreto, lo
[agregas como cliente](#agregar-un-lead-como-cliente) y le haces una cotización normal.

Todos ven todos los leads. Los avisos de seguimiento vencido le llegan solo al vendedor
responsable.

## Ver los leads

1. En el menú **Leads**, elige **Ver leads**.
2. La lista muestra primero los **Abiertos**, con el seguimiento más atrasado arriba. Una
   fecha vencida dice *toca darle seguimiento*; uno sin fecha dice *sin seguimiento*.
3. Arriba de la tabla puedes ver los **Perdidos**, los **Cerrados** (ya son
   clientes), los **Convertidos en proyecto** o **Todos**, y
   **Ver solo los míos**.

Haz clic en el nombre del contacto para abrir el lead.

## Dar de alta un lead

1. En el menú **Leads**, elige **Nuevo lead**.
2. Escribe el **Nombre del contacto**.
3. Si trabaja en un **cliente que ya existe** (p. ej. otra persona de Sonepar), elígelo en
   la lista. Si no, escribe la **Empresa**, o déjala vacía si es una persona.
4. Escribe su **Teléfono** o su **Correo** (al menos uno).
5. Elige el **Vendedor responsable**: a él le llegan los avisos de seguimiento.
6. Opcional: el **Próximo seguimiento** y **Qué pidió**, que queda como el primer
   comentario del historial.
7. Haz clic en **Guardar lead**.

## Dar seguimiento a un lead

En la página del lead, en **Seguimiento y comentarios**:

1. Escribe un **Comentario**: qué pasó y cuál es el siguiente paso.
2. Cambia el **Próximo seguimiento** si hace falta.
3. Haz clic en **Guardar seguimiento**.

Si pasa el día de seguimiento sin que se registre nada, el vendedor responsable recibe
el aviso *Seguimiento vencido*, como con los proyectos (si lo tiene activado en
[Mi cuenta](acceso.md#recibir-avisos)). Cualquier comentario los detiene.

Para cambiar el contacto, la empresa o el vendedor, abre **Editar datos del lead**, haz
los cambios y haz clic en **Guardar datos**. Un cambio de vendedor queda en el historial.

## Marcar un lead como perdido

1. En la página del lead, abre **Marcar como perdido**.
2. Escribe el **Motivo** y haz clic en **Marcar como perdido**.

Ya no recibe avisos. Si vuelve a interesarse, haz clic en **Reabrir lead**.

## Agregar un lead como cliente

Cuando el lead pide algo concreto, dalo de alta como [cliente](clientes.md) sin volver a
escribir sus datos. Al final de la página del lead, en **Agregar como cliente**, haz clic
en **Agregar como cliente**:

- Si el lead **no es de un cliente que ya existe**, se crea el cliente con su empresa (o
  su nombre), contacto, teléfono y correo. Si hay clientes parecidos, primero te los
  muestra: con **Usar este cliente** la persona se agrega como contacto de ese cliente, y
  con **Sí, darlo de alta de todos modos** se crea uno nuevo.
- Si **ya es de un cliente** (p. ej. otra persona de Sonepar), se agrega como un contacto
  más. El contacto principal del cliente no cambia; los demás salen en la página del
  cliente, en **Otros contactos**.

Después, haz clic en **Nueva cotización para este cliente**, o créala desde
[Cotizaciones](cotizaciones.md). El [proyecto](proyectos.md) se abre al emitirla, como
cualquier otro.

El lead **sigue abierto**, con su seguimiento y sus avisos. Cuando ya no lo necesite, haz
clic en **Cerrar lead**: queda como *Cerrado · ya es cliente* y se detienen sus avisos.
Con **Reabrir lead** vuelve a estar abierto.

Los leads que antes se convirtieron en proyecto siguen como *Convertido en proyecto*, con
el enlace a su cotización y su proyecto.

## Cotización informativa

Cuando el lead pide solo algunos productos (p. ej. 1,000 m de calibre 14 y 1,000 m de
calibre 12), mándale una **cotización informativa**: un PDF con esos productos, su
vigencia y los términos y condiciones de su tipo de cotización. Se calcula y se guarda
igual que una [lista de precios](#listas-de-precios). No lleva folio, no crea un proyecto
y no cuenta en Pronóstico.

1. En la página del lead, en **Cotización informativa**, elige la **Familia (tipo de
   cotización)** y haz clic en **Crear cotización informativa**.
2. En **Agregar productos**, haz clic en cada producto que pidió. Para encontrar uno,
   escribe en el buscador y haz clic en **Buscar**.
3. Escribe la cantidad de cada producto. Para quitar uno, haz clic en **Quitar**.
4. Elige el **Margen**: uno de los predeterminados de la familia u **Otro margen**.
5. Si los términos de ese tipo llevan tiempo de entrega, escríbelo. Si un administrador le
   puso un [tiempo de entrega predeterminado](administracion.md#cambiar-un-tipo-de-cotización),
   ya viene escrito y lo puedes cambiar.
6. Los precios se recalculan solos al cambiar el margen o una cantidad. Revísalos y haz
   clic en **Generar PDF**.

Queda en el historial del lead y en su sección **Cotización informativa**, de donde
descargas el PDF.

## Listas de precios

Una **lista de precios** es un PDF con todos los productos de una familia, con su precio
al margen que elijas, su vigencia y los términos y condiciones de su tipo de cotización.
Puedes usar los márgenes predeterminados de la familia u **Otro margen**, y los precios
se calculan igual que en una cotización de ese tipo. Todo va en pesos (MXN).

- **CCA**: precio por metro.
- **CCS y Alumoclad**: precio por metro y su equivalente en kilos, con el precio por kilo
  de **Configuración del sistema**, como en sus cotizaciones.
- **Astro**: precio por caja. **Exceline y Alumbrado**: precio por pieza.

La cantidad de cada producto sale con su unidad (`1 m`, `1 pza`, `1 caja`). Si un
producto no tiene unidad en el catálogo, la página lo avisa y un administrador se la pone
en [Productos](productos.md).

Una lista vale lo que diga la vigencia de su tipo de cotización: **hasta el último día
del mes** en que se hace, salvo que un administrador le haya puesto un número de días
(ver [Administración](administracion.md)). El PDF se guarda tal
como salió: aunque después cambie el precio por kilo o un margen, la lista ya enviada no
cambia.

En el menú **Leads**, **Listas de precios** muestra todas las que se han hecho, con su
PDF. Las de un lead también aparecen en su página.

### Armar una lista de precios

1. Desde la página de un lead (sección **Listas de precios**) o desde **Leads → Listas de
   precios**, elige la **Familia (tipo de cotización)** y haz clic en **Armar lista de
   precios**.
2. Todos los productos de la familia salen con cantidad 1. Cambia la cantidad de los que
   quieras (p. ej. `1000` metros) para que la lista muestre ese total; pon `0` para
   quitar un producto.
3. Elige el **Margen**. Para uno que no está en la lista, elige **Otro margen** y escribe
   el porcentaje en **Otro margen (%)**, que aparece al elegirlo. En las listas de CCS y
   Alumoclad, junto al margen siempre ves el **precio por kg** que resulta (p. ej.
   *Precio CCS 30% ($/kg)*), y con **Otro margen** puedes escribir el **Margen (%)** o ese
   precio: el otro se calcula solo y los precios salen exactos con el que escribiste. Si
   los productos de Alumoclad de la lista tienen distinto costo por kg, solo se puede
   escribir el margen. El PDF no muestra el margen ni el precio por kg.
4. Si los términos de ese tipo llevan tiempo de entrega, escríbelo. Si un administrador le
   puso un [tiempo de entrega predeterminado](administracion.md#cambiar-un-tipo-de-cotización),
   ya viene escrito y lo puedes cambiar.
5. Revisa **Para** (desde un lead ya viene su nombre). Los precios se recalculan solos al
   cambiar el margen o una cantidad.
6. Haz clic en **Generar PDF**. Si es para un lead, queda en su historial (y cuenta como
   seguimiento) y en su sección **Listas de precios**, de donde descargas el PDF.
