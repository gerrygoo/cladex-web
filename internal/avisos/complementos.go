package avisos

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gerrygoo/cladex-web/internal/jobs"
	"github.com/gerrygoo/cladex-web/internal/notify"
	"github.com/gerrygoo/cladex-web/internal/store"
)

// The supplier complementos still missing (#94 B): on day 5 of each month at 9:00, the
// supplier's deadline for the complementos of the month before, everyone with
// complemento_proveedor on (admins only) gets the payments made before that month on a
// P.P.D. factura of a supplier that still have no complemento. A month with none sends
// nothing. One job per month, each queueing the next; one that runs more than
// complementosLateLimit late sends nothing.

// ComplementosJobKind is the monthly job; its payload names the month it is sent in.
const ComplementosJobKind = "avisos_complemento_proveedor"

const complementosLateLimit = 3 * 24 * time.Hour

// complementosSlot is when month's aviso goes out: day 5 at 9:00.
func complementosSlot(month time.Time, loc *time.Location) time.Time {
	return time.Date(month.Year(), month.Month(), 5, 9, 0, 0, 0, loc)
}

// ScheduleComplementos queues the aviso due next: this month's, unless it is more than
// complementosLateLimit past, then next month's.
func (s *Service) ScheduleComplementos(ctx context.Context) error {
	now := s.now().In(s.loc)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, s.loc)
	if now.Sub(complementosSlot(month, s.loc)) > complementosLateLimit {
		month = month.AddDate(0, 1, 0)
	}
	return s.scheduleComplementos(ctx, month)
}

func (s *Service) scheduleComplementos(ctx context.Context, month time.Time) error {
	key := month.Format(monthLayout)
	_, err := s.jobs.Enqueue(ctx, store.NewJob{
		Kind:      ComplementosJobKind,
		Payload:   fmt.Sprintf(`{"month":%q}`, key),
		DedupeKey: key,
		RunAt:     complementosSlot(month, s.loc),
	})
	return err
}

// HandleComplementos is a month's aviso. It queues next month's first.
func (s *Service) HandleComplementos(ctx context.Context, job store.Job) (string, error) {
	var p struct{ Month string }
	if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
		return "", jobs.Permanent(fmt.Errorf("payload: %w", err))
	}
	month, err := time.ParseInLocation(monthLayout, p.Month, s.loc)
	if err != nil {
		return "", jobs.Permanent(fmt.Errorf("payload: %w", err))
	}
	if err := s.scheduleComplementos(ctx, month.AddDate(0, 1, 0)); err != nil {
		return "", err
	}
	if late := s.now().Sub(complementosSlot(month, s.loc)); late > complementosLateLimit {
		return fmt.Sprintf("No se envió: el aviso corrió %s tarde.", late.Round(time.Hour)), nil
	}
	missing, err := s.store.MissingSupplierComplements(ctx, month.Format("2006-01-02"))
	if err != nil {
		return "", err
	}
	if len(missing) == 0 {
		return "Sin complementos de proveedor pendientes.", nil
	}
	recipients, err := s.store.AvisoRecipients(ctx, store.AvisoComplementoProveedor)
	if err != nil {
		return "", err
	}
	var ns []store.NewNotification
	for _, r := range recipients {
		if !r.NotifyEmail || r.Email == "" {
			continue
		}
		subject, text, html := s.complementosMessage(r, missing)
		ns = append(ns, store.NewNotification{Kind: store.AvisoComplementoProveedor, Channel: store.ChannelEmail,
			UserID: r.UserID, Address: r.Email, Subject: subject, BodyText: text, BodyHTML: html})
	}
	done, err := s.store.QueueAvisoRound(ctx, "complementos "+p.Month, ns, s.now())
	if err != nil {
		return "", err
	}
	if done {
		return "Este aviso ya se había enviado.", nil
	}
	return fmt.Sprintf("%d avisos en cola (%d pagos sin complemento).", len(ns), len(missing)), nil
}

func (s *Service) complementosMessage(r store.AvisoRecipient, missing []store.MissingComplement) (subject, text, html string) {
	count := "1 pago a proveedores no tiene"
	if len(missing) > 1 {
		count = fmt.Sprintf("%d pagos a proveedores no tienen", len(missing))
	}
	paras := []string{"Hola, " + r.Name + ".",
		count + " su complemento de pago. Los proveedores debían emitirlo a más tardar el día 5 del mes siguiente al pago. Pídeselo y súbelo en la cuenta por pagar de la orden de compra:"}
	for _, m := range missing {
		factura := ""
		if m.InvoiceFolio != "" {
			factura = " · factura " + m.InvoiceFolio
		}
		paras = append(paras, fmt.Sprintf("%s · %s · proyecto %s%s · pago de %s %s del %s\n%s/proyectos/%s/ordenes-de-compra/%d#cuenta-por-pagar",
			m.SupplierName, m.PONumber, m.ProjectFolio, factura, m.Amount, m.Moneda, day(mustDay(m.PaidOn)), s.baseURL, m.ProjectFolio, m.PurchaseOrderID))
	}
	paras = append(paras, footer)
	text, html = notify.Email(paras...)
	return "Complementos de pago de proveedores pendientes", text, html
}

// mustDay is a YYYY-MM-DD day as a time; the zero time if it isn't one.
func mustDay(d string) time.Time {
	t, _ := time.Parse("2006-01-02", d)
	return t
}
