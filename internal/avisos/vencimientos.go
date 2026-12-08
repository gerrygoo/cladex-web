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

// The cuentas por pagar falling due (#94 C): every day at 9:00, everyone with
// vencimiento_proveedor on (admins only) gets one email with the cuentas with something
// still to pay that fall due in 5, 3 or 1 days, that fall due that day, or that are
// overdue (these every day until paid). A day with none sends nothing. One job per day,
// each queueing the next; one that runs more than vencimientosLateLimit late sends nothing.

// VencimientosJobKind is the daily job; its payload names its day.
const VencimientosJobKind = "avisos_vencimiento_proveedor"

const vencimientosLateLimit = 3 * time.Hour

const dayLayout = "2006-01-02"

// vencimientosSlot is when day's aviso goes out: 9:00.
func vencimientosSlot(day time.Time, loc *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, loc)
}

// ScheduleVencimientos queues the aviso due next: today's, unless it is more than
// vencimientosLateLimit past, then tomorrow's.
func (s *Service) ScheduleVencimientos(ctx context.Context) error {
	now := s.now().In(s.loc)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.loc)
	if now.Sub(vencimientosSlot(day, s.loc)) > vencimientosLateLimit {
		day = day.AddDate(0, 0, 1)
	}
	return s.scheduleVencimientos(ctx, day)
}

func (s *Service) scheduleVencimientos(ctx context.Context, day time.Time) error {
	key := day.Format(dayLayout)
	_, err := s.jobs.Enqueue(ctx, store.NewJob{
		Kind:      VencimientosJobKind,
		Payload:   fmt.Sprintf(`{"day":%q}`, key),
		DedupeKey: key,
		RunAt:     vencimientosSlot(day, s.loc),
	})
	return err
}

// dueSoon is a cuenta in the aviso and how many days it has left (negative: overdue).
type dueSoon struct {
	p    store.Payable
	days int
}

// vencimientosDue picks the cuentas the aviso of today names, overdue first.
func vencimientosDue(all []store.Payable, today time.Time) []dueSoon {
	var overdue, soon []dueSoon
	for _, p := range all {
		due := p.DueOn()
		if p.Invoice == nil || p.Balance() <= 0 || due == "" || p.POStatus != store.POConfirmada {
			continue
		}
		d, err := time.ParseInLocation(dayLayout, due, today.Location())
		if err != nil {
			continue
		}
		n := int(d.Sub(today).Hours()/24 + 0.5)
		if d.Before(today) {
			n = -int(today.Sub(d).Hours()/24 + 0.5)
		}
		switch {
		case n < 0:
			overdue = append(overdue, dueSoon{p, n})
		case n == 0 || n == 1 || n == 3 || n == 5:
			soon = append(soon, dueSoon{p, n})
		}
	}
	return append(overdue, soon...)
}

// HandleVencimientos is a day's aviso. It queues the next day's first.
func (s *Service) HandleVencimientos(ctx context.Context, job store.Job) (string, error) {
	var p struct{ Day string }
	if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
		return "", jobs.Permanent(fmt.Errorf("payload: %w", err))
	}
	day, err := time.ParseInLocation(dayLayout, p.Day, s.loc)
	if err != nil {
		return "", jobs.Permanent(fmt.Errorf("payload: %w", err))
	}
	if err := s.scheduleVencimientos(ctx, day.AddDate(0, 0, 1)); err != nil {
		return "", err
	}
	if late := s.now().Sub(vencimientosSlot(day, s.loc)); late > vencimientosLateLimit {
		return fmt.Sprintf("No se envió: el aviso corrió %s tarde.", late.Round(time.Minute)), nil
	}
	all, err := s.store.ListPayables(ctx)
	if err != nil {
		return "", err
	}
	due := vencimientosDue(all, day)
	if len(due) == 0 {
		return "Sin cuentas por pagar por vencer.", nil
	}
	recipients, err := s.store.AvisoRecipients(ctx, store.AvisoVencimientoProveedor)
	if err != nil {
		return "", err
	}
	var ns []store.NewNotification
	for _, r := range recipients {
		if !r.NotifyEmail || r.Email == "" {
			continue
		}
		subject, text, html := s.vencimientosMessage(r, due)
		ns = append(ns, store.NewNotification{Kind: store.AvisoVencimientoProveedor, Channel: store.ChannelEmail,
			UserID: r.UserID, Address: r.Email, Subject: subject, BodyText: text, BodyHTML: html})
	}
	done, err := s.store.QueueAvisoRound(ctx, "vencimientos "+p.Day, ns, s.now())
	if err != nil {
		return "", err
	}
	if done {
		return "Este aviso ya se había enviado.", nil
	}
	return fmt.Sprintf("%d avisos en cola (%d cuentas por pagar).", len(ns), len(due)), nil
}

// whenText says when a cuenta falls due, from the aviso's day.
func whenText(n int) string {
	switch {
	case n < -1:
		return fmt.Sprintf("venció hace %d días", -n)
	case n == -1:
		return "venció ayer"
	case n == 0:
		return "vence hoy"
	case n == 1:
		return "vence mañana"
	}
	return fmt.Sprintf("vence en %d días", n)
}

func (s *Service) vencimientosMessage(r store.AvisoRecipient, due []dueSoon) (subject, text, html string) {
	overdue := 0
	for _, d := range due {
		if d.days < 0 {
			overdue++
		}
	}
	paras := []string{"Hola, " + r.Name + "."}
	if overdue > 0 {
		paras = append(paras, fmt.Sprintf("Hay %d cuentas por pagar vencidas y %d por vencer. Siguiente paso: pagarle al proveedor y registrar el pago en la cuenta por pagar de la orden de compra.", overdue, len(due)-overdue))
	} else {
		paras = append(paras, fmt.Sprintf("Hay %d cuentas por pagar por vencer. Siguiente paso: pagarle al proveedor y registrar el pago en la cuenta por pagar de la orden de compra.", len(due)))
	}
	for _, d := range due {
		paras = append(paras, fmt.Sprintf("%s · %s · proyecto %s · saldo %s %s · %s (%s)\n%s/proyectos/%s/ordenes-de-compra/%d#cuenta-por-pagar",
			d.p.SupplierName, d.p.PONumber, d.p.ProjectFolio, d.p.Balance(), d.p.Currency(), whenText(d.days),
			day(mustDay(d.p.DueOn())), s.baseURL, d.p.ProjectFolio, d.p.PurchaseOrderID))
	}
	paras = append(paras, footer)
	text, html = notify.Email(paras...)
	subject = "Cuentas por pagar por vencer"
	if overdue > 0 {
		subject = "Cuentas por pagar vencidas y por vencer"
	}
	return subject, text, html
}
