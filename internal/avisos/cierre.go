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

// The supplier complementos before the month closes (#100 A.9): on each of the last 3
// días hábiles of a month, at 9:00, everyone with complemento_proveedor_cierre on
// (admins only) gets the payments made that month on a P.P.D. factura of a supplier that
// still have no complemento, due on day 5 of the next month. Días hábiles follow the
// días inhábiles calendar as it is on the day, so a puente marked after the job was
// queued still counts. The job runs every weekday at 9:00 and sends only on those days;
// one that runs more than cierreLateLimit late sends nothing.

// CierreJobKind is the weekday job; its payload names its day.
const CierreJobKind = "avisos_complemento_proveedor_cierre"

const cierreLateLimit = 3 * time.Hour

// cierreDays is how many of the month's last días hábiles get the aviso.
const cierreDays = 3

// ScheduleCierre queues the next weekday's run: today's, unless it is more than
// cierreLateLimit past.
func (s *Service) ScheduleCierre(ctx context.Context) error {
	now := s.now().In(s.loc)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.loc)
	if now.Sub(vencimientosSlot(day, s.loc)) > cierreLateLimit {
		day = day.AddDate(0, 0, 1)
	}
	return s.scheduleCierre(ctx, nextWeekday(day))
}

// nextWeekday is day, or the Monday after it when it falls on a weekend.
func nextWeekday(day time.Time) time.Time {
	for !store.IsWeekday(day) {
		day = day.AddDate(0, 0, 1)
	}
	return day
}

func (s *Service) scheduleCierre(ctx context.Context, day time.Time) error {
	key := day.Format(dayLayout)
	_, err := s.jobs.Enqueue(ctx, store.NewJob{
		Kind:      CierreJobKind,
		Payload:   fmt.Sprintf(`{"day":%q}`, key),
		DedupeKey: key,
		RunAt:     vencimientosSlot(day, s.loc),
	})
	return err
}

// HandleCierre is a weekday's run. It queues the next weekday's first.
func (s *Service) HandleCierre(ctx context.Context, job store.Job) (string, error) {
	var p struct{ Day string }
	if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
		return "", jobs.Permanent(fmt.Errorf("payload: %w", err))
	}
	day, err := time.ParseInLocation(dayLayout, p.Day, s.loc)
	if err != nil {
		return "", jobs.Permanent(fmt.Errorf("payload: %w", err))
	}
	if err := s.scheduleCierre(ctx, nextWeekday(day.AddDate(0, 0, 1))); err != nil {
		return "", err
	}
	if late := s.now().Sub(vencimientosSlot(day, s.loc)); late > cierreLateLimit {
		return fmt.Sprintf("No se envió: el aviso corrió %s tarde.", late.Round(time.Hour)), nil
	}
	cal, err := s.store.LoadCalendar(ctx, day.Year(), day.Year())
	if err != nil {
		return "", err
	}
	last := cal.LastWorkdays(day.Year(), day.Month(), cierreDays)
	which := 0
	for i, d := range last {
		if d.Format(dayLayout) == p.Day {
			which = i + 1
		}
	}
	if which == 0 {
		return "Hoy no es uno de los últimos 3 días hábiles del mes.", nil
	}
	monthStart := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, s.loc)
	missing, err := s.store.MissingSupplierComplementsBetween(ctx, monthStart.Format(dayLayout), monthStart.AddDate(0, 1, 0).Format(dayLayout))
	if err != nil {
		return "", err
	}
	if len(missing) == 0 {
		return "Sin pagos del mes sin complemento.", nil
	}
	recipients, err := s.store.AvisoRecipients(ctx, store.AvisoComplementoCierre)
	if err != nil {
		return "", err
	}
	limit := time.Date(day.Year(), day.Month()+1, 5, 0, 0, 0, 0, s.loc)
	var ns []store.NewNotification
	for _, r := range recipients {
		if !r.NotifyEmail || r.Email == "" {
			continue
		}
		subject, text, html := s.cierreMessage(r, missing, limit)
		ns = append(ns, store.NewNotification{Kind: store.AvisoComplementoCierre, Channel: store.ChannelEmail,
			UserID: r.UserID, Address: r.Email, Subject: subject, BodyText: text, BodyHTML: html})
	}
	done, err := s.store.QueueAvisoRound(ctx, "cierre complementos "+p.Day, ns, s.now())
	if err != nil {
		return "", err
	}
	if done {
		return "Este aviso ya se había enviado.", nil
	}
	return fmt.Sprintf("%d avisos en cola (%d pagos sin complemento; día hábil %d de los últimos %d).", len(ns), len(missing), which, cierreDays), nil
}

func (s *Service) cierreMessage(r store.AvisoRecipient, missing []store.MissingComplement, limit time.Time) (subject, text, html string) {
	count := "1 pago a proveedores de este mes no tiene"
	if len(missing) > 1 {
		count = fmt.Sprintf("%d pagos a proveedores de este mes no tienen", len(missing))
	}
	paras := []string{"Hola, " + r.Name + ".",
		count + " su complemento de pago. El proveedor debe emitirlo a más tardar el " + day(limit) + ". Pídeselo antes del cierre de mes y súbelo en la cuenta por pagar de la orden de compra:"}
	for _, m := range missing {
		factura := ""
		if m.InvoiceFolio != "" {
			factura = " · factura " + m.InvoiceFolio
		}
		paras = append(paras, fmt.Sprintf("%s · %s · proyecto %s%s · pago de %s %s del %s · límite %s\n%s/proyectos/%s/ordenes-de-compra/%d#cuenta-por-pagar",
			m.SupplierName, m.PONumber, m.ProjectFolio, factura, m.Amount, m.Moneda, day(mustDay(m.PaidOn)), day(limit), s.baseURL, m.ProjectFolio, m.PurchaseOrderID))
	}
	paras = append(paras, footer)
	text, html = notify.Email(paras...)
	return "Complementos de pago de proveedores antes del cierre de mes", text, html
}
