package views

import "github.com/gerrygoo/cladex-web/internal/store"

// HelpTopic is a user-guide URL (/ayuda/<página>#<sección>) that a screen's "?" link
// opens. Every topic a view uses must be one of these constants and listed in
// HelpTopics, where a test checks it against the rendered guide — so renaming a guide
// heading without updating the link fails the build instead of landing on the top of
// the page.
type HelpTopic string

const (
	HelpInicio                HelpTopic = "/ayuda#la-página-de-inicio"
	HelpMisPendientes         HelpTopic = "/ayuda/dashboard#mis-pendientes"
	HelpMiCuenta              HelpTopic = "/ayuda/acceso#cambiar-tu-contraseña"
	HelpAvisos                HelpTopic = "/ayuda/acceso#recibir-avisos"
	HelpClientes              HelpTopic = "/ayuda/clientes"
	HelpClienteNuevo          HelpTopic = "/ayuda/clientes#dar-de-alta-un-cliente"
	HelpClienteEditar         HelpTopic = "/ayuda/clientes#editar-un-cliente"
	HelpCotizaciones          HelpTopic = "/ayuda/cotizaciones"
	HelpCotizacionNueva       HelpTopic = "/ayuda/cotizaciones#crear-una-cotización"
	HelpCotizacionBorrador    HelpTopic = "/ayuda/cotizaciones#agregar-productos-por-sku"
	HelpCotizacionEmitida     HelpTopic = "/ayuda/cotizaciones#descargar-y-enviar-el-pdf"
	HelpProyectos             HelpTopic = "/ayuda/proyectos"
	HelpLeads                 HelpTopic = "/ayuda/leads"
	HelpLeadNuevo             HelpTopic = "/ayuda/leads#dar-de-alta-un-lead"
	HelpListasDePrecios       HelpTopic = "/ayuda/leads#listas-de-precios"
	HelpListaDePreciosArmar   HelpTopic = "/ayuda/leads#armar-una-lista-de-precios"
	HelpCotizacionInformativa HelpTopic = "/ayuda/leads#cotización-informativa"
	HelpProyecto              HelpTopic = "/ayuda/proyectos#dar-seguimiento-a-un-proyecto"
	HelpPronostico            HelpTopic = "/ayuda/proyectos#revisar-el-pronóstico"
	HelpCotizacionRevisada    HelpTopic = "/ayuda/cotizaciones#revisar-una-cotización-emitida"
	HelpCotizacionDuplicar    HelpTopic = "/ayuda/cotizaciones#duplicar-una-cotización"
	HelpProductos             HelpTopic = "/ayuda/productos"
	HelpProductoNuevo         HelpTopic = "/ayuda/productos#dar-de-alta-un-producto"
	HelpProductoEditar        HelpTopic = "/ayuda/productos#editar-un-producto"
	HelpConversiones          HelpTopic = "/ayuda/productos#conversiones-de-unidades"
	HelpProductoMateriales    HelpTopic = "/ayuda/productos#materiales-de-un-producto"
	HelpProductoSAT           HelpTopic = "/ayuda/productos#datos-para-facturar-sat"
	HelpDocumentos            HelpTopic = "/ayuda/documentos"
	HelpFacturas              HelpTopic = "/ayuda/facturas"
	HelpFactura               HelpTopic = "/ayuda/facturas#timbrar-una-factura"
	HelpProveedores           HelpTopic = "/ayuda/proveedores"
	HelpOrdenCompra           HelpTopic = "/ayuda/ordenes-de-compra"
	HelpCuentasPorPagar       HelpTopic = "/ayuda/ordenes-de-compra#cuentas-por-pagar"
	HelpCuentasPorCobrar      HelpTopic = "/ayuda/facturas#cuentas-por-cobrar"
	HelpFlujoDeEfectivo       HelpTopic = "/ayuda/flujo-de-efectivo"
	HelpGastos                HelpTopic = "/ayuda/gastos"

	// Admin-only screens link to the admin-only guide page.
	HelpAjustes        HelpTopic = "/ayuda/administracion#márgenes"
	HelpMateriales     HelpTopic = "/ayuda/administracion#materiales"
	HelpUsuarios       HelpTopic = "/ayuda/administracion#cambiar-el-rol-de-un-usuario"
	HelpUnidades       HelpTopic = "/ayuda/administracion#unidades"
	HelpDiasInhabiles  HelpTopic = "/ayuda/administracion#días-inhábiles"
	HelpFamilias       HelpTopic = "/ayuda/administracion#familias-y-tipos-de-cotización"
	HelpFamiliaEditar  HelpTopic = "/ayuda/administracion#editar-una-familia"
	HelpTipoNuevo      HelpTopic = "/ayuda/administracion#crear-un-tipo-de-cotización"
	HelpTipoEditar     HelpTopic = "/ayuda/administracion#cambiar-un-tipo-de-cotización"
	HelpTrabajos       HelpTopic = "/ayuda/administracion#trabajos-en-segundo-plano"
	HelpNotificaciones HelpTopic = "/ayuda/administracion#notificaciones"
	HelpEquipo         HelpTopic = "/ayuda/dashboard#equipo"

	// Only admins open a supplier's form; its sections are admin-only in the guide.
	HelpProveedorNuevo  HelpTopic = "/ayuda/proveedores#dar-de-alta-un-proveedor"
	HelpProveedorEditar HelpTopic = "/ayuda/proveedores#editar-un-proveedor"
)

// HelpTopics lists every topic with whether it is only linked from admin screens.
var HelpTopics = map[HelpTopic]bool{
	HelpInicio:                false,
	HelpMisPendientes:         false,
	HelpMiCuenta:              false,
	HelpAvisos:                false,
	HelpClientes:              false,
	HelpClienteNuevo:          false,
	HelpClienteEditar:         false,
	HelpCotizaciones:          false,
	HelpCotizacionNueva:       false,
	HelpCotizacionBorrador:    false,
	HelpCotizacionEmitida:     false,
	HelpProyectos:             false,
	HelpLeads:                 false,
	HelpLeadNuevo:             false,
	HelpCotizacionInformativa: false,
	HelpListasDePrecios:       false,
	HelpListaDePreciosArmar:   false,
	HelpProyecto:              false,
	HelpPronostico:            false,
	HelpCotizacionRevisada:    false,
	HelpCotizacionDuplicar:    false,
	HelpProductos:             false,
	HelpProductoNuevo:         false,
	HelpProductoEditar:        false,
	HelpConversiones:          false,
	HelpProductoMateriales:    false,
	HelpProductoSAT:           false,
	HelpDocumentos:            false,
	HelpFacturas:              false,
	HelpFactura:               false,
	HelpProveedores:           false,
	HelpOrdenCompra:           false,
	HelpCuentasPorPagar:       true,
	HelpCuentasPorCobrar:      true,
	HelpAjustes:               true,
	HelpMateriales:            true,
	HelpUsuarios:              true,
	HelpUnidades:              true,
	HelpDiasInhabiles:         true,
	HelpFamilias:              true,
	HelpFamiliaEditar:         true,
	HelpTipoNuevo:             true,
	HelpTipoEditar:            true,
	HelpProveedorNuevo:        true,
	HelpProveedorEditar:       true,
	HelpTrabajos:              true,
	HelpNotificaciones:        true,
	HelpEquipo:                true,
}

func quoteHelpTopic(status string) HelpTopic {
	switch status {
	case store.QuoteEmitida:
		return HelpCotizacionEmitida
	case store.QuoteRevisada:
		return HelpCotizacionRevisada
	}
	return HelpCotizacionBorrador
}
