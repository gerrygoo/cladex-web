package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gerrygoo/cladex-web"
)

// TestMigration0029 replays the quote-type migration over a database shaped like
// production's on 2026-10-28: five familias with series, quotes with revisions, a
// counter that ran ahead of its folios, one that lags behind them, and a CFDI counter.
func TestMigration0029(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "0029.db")
	old, err := Open(ctx, dsn, migrationsBefore(t, "0029"))
	if err != nil {
		t.Fatalf("open at 0028: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO users (username, name, password_hash, role) VALUES ('ana', 'Ana', 'x', 'admin')`,
		`INSERT INTO customers (name) VALUES ('ACME')`,
		`INSERT INTO product_families (name, series, series_label, terms) VALUES ('Alumoclad', 'QG', 'Cable Alumoclad', 'Término QG')`,
		`INSERT INTO quotes (folio, prefix, customer_id, user_id, status) VALUES
			('QA0037', 'QA', 1, 1, 'revisada'), ('QS0010', 'QS', 1, 1, 'borrador'), ('QG0007', 'QG', 1, 1, 'borrador')`,
		`INSERT INTO quotes (folio, prefix, customer_id, user_id, status, supersedes_quote_id) VALUES ('QA0037-R1', 'QA', 1, 1, 'borrador', 1)`,
		// QA ran ahead (folios were deleted); QS lags behind its own QS0010.
		`INSERT INTO folio_sequences (prefix, next_number) VALUES ('QA', 46), ('QS', 3), ('QG', 8), ('cfdi:F', 12)
			ON CONFLICT (prefix) DO UPDATE SET next_number = excluded.next_number`,
	} {
		if _, err := old.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	old.Close()

	s, err := Open(ctx, dsn, cladex.MigrationsFS)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	defer s.Close()

	type flags struct {
		family                       string
		free, hide, last, kg, copper bool
		letterhead                   string
	}
	want := map[string]flags{
		"QA": {family: "CCA", letterhead: "conduccasa"},
		"QS": {family: "CCS & AC", copper: true, letterhead: "copperclad"},
		"QI": {family: "ABASTILUM", hide: true, last: true, letterhead: "cladex_large"},
		"QL": {family: "QL", free: true, hide: true, letterhead: "cladex_large"},
		"QG": {family: "Alumoclad", kg: true, letterhead: "alumoclad"},
	}
	for prefix, w := range want {
		var got flags
		err := s.db.QueryRowContext(ctx, `
			SELECT COALESCE(f.name, ''), t.free_lines_only, t.hide_address, t.sort_last, t.kg_priced,
				t.copper_price_margin, t.letterhead
			FROM quote_types t LEFT JOIN product_families f ON f.id = t.family_id WHERE t.prefix = ?`, prefix).
			Scan(&got.family, &got.free, &got.hide, &got.last, &got.kg, &got.copper, &got.letterhead)
		if err != nil {
			t.Fatalf("quote type %s: %v", prefix, err)
		}
		if got != w {
			t.Errorf("quote type %s = %+v, want %+v", prefix, got, w)
		}
	}
	for folio, wantNum := range map[string]int64{"QA0037": 37, "QA0037-R1": 37, "QS0010": 10, "QG0007": 7} {
		q, err := s.QuoteByFolio(ctx, folio)
		if err != nil || q == nil || q.FolioNumber != wantNum || q.Prefix != folio[:2] {
			t.Errorf("%s after migration = %+v, %v; want number %d", folio, q, err, wantNum)
		}
	}
	if q, _ := s.QuoteByFolio(ctx, "QG0007"); q == nil || !q.KgPriced || q.Letterhead != "alumoclad" || q.SeriesTerms != "Término QG" {
		t.Errorf("QG0007 lost its type's behavior or terms: %+v", q)
	}
	// Counters carry over, and never point at a folio that exists.
	for prefix, want := range map[string]string{"QA": "QA0046", "QS": "QS0011", "QG": "QG0008", "QI": "QI0001"} {
		if got := nextFolioText(t, s, prefix); got != want {
			t.Errorf("next %s folio = %s, want %s", prefix, got, want)
		}
	}
	var cfdi int
	if err := s.db.QueryRowContext(ctx, `SELECT next_number FROM cfdi_folio_sequences WHERE serie = 'F'`).Scan(&cfdi); err != nil || cfdi != 12 {
		t.Errorf("CFDI counter F = %d, %v; want 12", cfdi, err)
	}
}

// TestRenamingAPrefixKeepsEverything is why the migration exists (issue #53): once a
// type's prefix changes, its old quotes keep their folios and still belong to the type,
// numbering carries on under the new prefix, and the old prefix can't be handed out again.
func TestRenamingAPrefixKeepsEverything(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	customerID, userID, _, _ := seedQuoteFixtures(t, s, ctx)
	old, err := s.CreateDraftQuote(ctx, customerID, userID, "QA")
	if err != nil {
		t.Fatal(err)
	}
	qa, _ := s.QuoteTypeByID(ctx, old.QuoteTypeID)
	qa.Prefix = "QCCA"
	if err := s.UpdateQuoteType(ctx, *qa); err != nil {
		t.Fatal(err)
	}

	again, err := s.QuoteByID(ctx, old.ID)
	if err != nil || again.Folio != old.Folio || again.SeriesFamily != "CCA" || again.Letterhead != "conduccasa" {
		t.Fatalf("old quote after the rename = %+v, %v; want %s, still CCA", again, err, old.Folio)
	}
	next, err := s.CreateDraftQuote(ctx, customerID, userID, "QCCA")
	if err != nil {
		t.Fatal(err)
	}
	if next.Folio != FolioText("QCCA", old.FolioNumber+1) || next.QuoteTypeID != old.QuoteTypeID {
		t.Errorf("first quote after the rename = %s (type %d), want QCCA%04d of type %d", next.Folio, next.QuoteTypeID, old.FolioNumber+1, old.QuoteTypeID)
	}
	dup, err := s.DuplicateQuote(ctx, old.ID, customerID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if dup.Prefix != "QCCA" {
		t.Errorf("a copy of %s = %s; copies take the type's current prefix", old.Folio, dup.Folio)
	}
	if _, err := s.CreateDraftQuote(ctx, customerID, userID, "QA"); !errors.Is(err, ErrUnknownQuoteType) {
		t.Errorf("a quote in the retired QA = %v, want ErrUnknownQuoteType", err)
	}
	if _, err := s.CreateQuoteType(ctx, QuoteType{Prefix: "QA"}); !errors.Is(err, ErrDuplicateSeries) {
		t.Errorf("a new type taking the retired QA = %v, want ErrDuplicateSeries", err)
	}
	qs, _ := s.QuoteTypeByID(ctx, mustTypeID(t, s, "QS"))
	qs.Prefix = "QA"
	if err := s.UpdateQuoteType(ctx, *qs); !errors.Is(err, ErrDuplicateSeries) {
		t.Errorf("QS taking QA's retired prefix = %v, want ErrDuplicateSeries", err)
	}
	// Going back is fine: QA's old folios are its own and its counter only moves on.
	qa.Prefix = "QA"
	if err := s.UpdateQuoteType(ctx, *qa); err != nil {
		t.Errorf("QCCA back to QA = %v", err)
	}
	if got, want := nextFolioText(t, s, "QA"), FolioText("QA", dup.FolioNumber+1); got != want {
		t.Errorf("QA after going back = %s, want %s", got, want)
	}
}

// TestIssuedQuotesKeepTheirTypesBehavior: a quote issued under one letterhead keeps
// printing it after the type changes (migration 0030), while a draft follows the type.
func TestIssuedQuotesKeepTheirTypesBehavior(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	customerID, userID, _, _ := seedQuoteFixtures(t, s, ctx)
	issued, _ := s.CreateDraftQuote(ctx, customerID, userID, "QS")
	if err := s.IssueQuote(ctx, issued.ID, testIssue("sha")); err != nil {
		t.Fatal(err)
	}
	draft, _ := s.CreateDraftQuote(ctx, customerID, userID, "QS")
	if err := s.SetQuoteTypeBehavior(ctx, issued.QuoteTypeID, QuoteTypeBehavior{HideAddress: true, Letterhead: "cladex"}); err != nil {
		t.Fatal(err)
	}
	if q, _ := s.QuoteByID(ctx, issued.ID); q.Letterhead != "copperclad" || !q.CopperPriceMargin || q.HideAddress {
		t.Errorf("issued QS after the type changed = %+v; want it as issued", q)
	}
	if q, _ := s.QuoteByID(ctx, draft.ID); q.Letterhead != "cladex" || q.CopperPriceMargin || !q.HideAddress {
		t.Errorf("draft QS after the type changed = %+v; want the type's new behavior", q)
	}
}

func mustTypeID(t *testing.T, s *Store, prefix string) int64 {
	t.Helper()
	id, err := s.QuoteTypeIDByPrefix(context.Background(), prefix)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// TestMigration0046 replays the Exceline/Astro letterhead migration (issues #60, #68)
// over production's quote types on 2026-11-16: QEXL and QAST switch to their own logos,
// the rest keep theirs, ids and counters survive the rebuild, and quotes still point at
// their type.
func TestMigration0046(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "0046.db")
	old, err := Open(ctx, dsn, migrationsBefore(t, "0046"))
	if err != nil {
		t.Fatalf("open at 0045: %v", err)
	}
	if _, err := old.db.ExecContext(ctx, `DELETE FROM quote_types WHERE id NOT IN (SELECT quote_type_id FROM quotes)`); err != nil {
		t.Fatalf("clear seeded types: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO users (username, name, password_hash, role) VALUES ('ana', 'Ana', 'x', 'admin')`,
		`INSERT INTO customers (name) VALUES ('ACME')`,
		`INSERT INTO quote_types (id, prefix, name, letterhead, next_number) VALUES
			(101, 'QABL', 'Alumbrado', 'cladex_large', 4), (102, 'QCCA', 'Cable CCA', 'conduccasa', 9),
			(105, 'QALC', 'Cable Alumoclad', 'alumoclad', 2), (106, 'QEXL', 'Exceline', 'cladex', 7),
			(107, 'QAST', 'Astro', 'cladex', 3)`,
		`INSERT INTO quotes (folio, prefix, customer_id, user_id, status, quote_type_id, folio_number) VALUES
			('QEXL0006', 'QEXL', 1, 1, 'borrador', 106, 6), ('QAST0002', 'QAST', 1, 1, 'borrador', 107, 2)`,
	} {
		if _, err := old.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	old.Close()

	s, err := Open(ctx, dsn, cladex.MigrationsFS)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	defer s.Close()

	want := map[int64]struct {
		letterhead string
		next       int
	}{101: {"cladex_large", 4}, 102: {"conduccasa", 9}, 105: {"alumoclad", 2}, 106: {"exceline", 7}, 107: {"astro", 3}}
	for id, w := range want {
		var letterhead string
		var next int
		if err := s.db.QueryRowContext(ctx, `SELECT letterhead, next_number FROM quote_types WHERE id = ?`, id).Scan(&letterhead, &next); err != nil {
			t.Fatalf("type %d: %v", id, err)
		}
		if letterhead != w.letterhead || next != w.next {
			t.Errorf("type %d = %s/%d, want %s/%d", id, letterhead, next, w.letterhead, w.next)
		}
	}
	for folio, want := range map[string]string{"QEXL0006": "exceline", "QAST0002": "astro"} {
		q, err := s.QuoteByFolio(ctx, folio)
		if err != nil || q == nil || q.Letterhead != want {
			t.Errorf("%s letterhead = %v (err %v), want %s", folio, q, err, want)
		}
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE quote_types SET letterhead = 'otro' WHERE id = 101`); err == nil {
		t.Error("the CHECK accepts an unknown letterhead")
	}
}

func TestValidUntil(t *testing.T) {
	day := time.Date(2026, 11, 18, 10, 0, 0, 0, MexicoCity())
	if got := ValidUntil(day, 0); got != "2026-11-30" {
		t.Errorf("end of month = %s", got)
	}
	if got := ValidUntil(day, 15); got != "2026-12-03" {
		t.Errorf("15 days = %s", got)
	}
}

// A type's vigencia is kept and read back; outside 0–365 days it's refused.
func TestQuoteTypeValidityDays(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id, err := s.CreateQuoteType(ctx, QuoteType{Prefix: "QEXL", Name: "Exceline", ValidityDays: 15})
	if err != nil {
		t.Fatal(err)
	}
	qt, _ := s.QuoteTypeByID(ctx, id)
	if qt.ValidityDays != 15 {
		t.Errorf("ValidityDays = %d", qt.ValidityDays)
	}
	qt.ValidityDays = 0
	if err := s.UpdateQuoteType(ctx, *qt); err != nil {
		t.Fatal(err)
	}
	if qt, _ = s.QuoteTypeByID(ctx, id); qt.ValidityDays != 0 {
		t.Errorf("back to end of month: %d", qt.ValidityDays)
	}
	qt.ValidityDays = 400
	if err := s.UpdateQuoteType(ctx, *qt); !errors.Is(err, ErrBadValidity) {
		t.Errorf("400 days: %v", err)
	}
}

// TestQuoteTypeDefaultDeliveryTime keeps a tipo's default delivery time (#98): empty to
// start, set and cleared by an admin, at most MaxDeliveryTime characters.
func TestQuoteTypeDefaultDeliveryTime(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id, err := s.CreateQuoteType(ctx, QuoteType{Prefix: "QEXL", Name: "Exceline"})
	if err != nil {
		t.Fatal(err)
	}
	qt, _ := s.QuoteTypeByID(ctx, id)
	if qt.DefaultDeliveryTime != "" {
		t.Errorf("a new tipo = %q, want empty", qt.DefaultDeliveryTime)
	}
	qt.DefaultDeliveryTime = "3 a 4 semanas"
	if err := s.UpdateQuoteType(ctx, *qt); err != nil {
		t.Fatal(err)
	}
	if qt, _ = s.QuoteTypeByID(ctx, id); qt.DefaultDeliveryTime != "3 a 4 semanas" {
		t.Errorf("set = %q", qt.DefaultDeliveryTime)
	}
	qt.DefaultDeliveryTime = strings.Repeat("á", MaxDeliveryTime) // characters, not bytes
	if err := s.UpdateQuoteType(ctx, *qt); err != nil {
		t.Errorf("%d characters: %v", MaxDeliveryTime, err)
	}
	qt.DefaultDeliveryTime += "x"
	if err := s.UpdateQuoteType(ctx, *qt); !errors.Is(err, ErrBadDeliveryTime) {
		t.Errorf("too long: %v", err)
	}
	if _, err := s.CreateQuoteType(ctx, QuoteType{Prefix: "QALB", DefaultDeliveryTime: qt.DefaultDeliveryTime}); !errors.Is(err, ErrBadDeliveryTime) {
		t.Errorf("created too long: %v", err)
	}
	qt.DefaultDeliveryTime = ""
	if err := s.UpdateQuoteType(ctx, *qt); err != nil {
		t.Fatal(err)
	}
	if qt, _ = s.QuoteTypeByID(ctx, id); qt.DefaultDeliveryTime != "" {
		t.Errorf("cleared = %q", qt.DefaultDeliveryTime)
	}
}

// TestMigration0050 fills a missing unit by brand, metres for cables and pieces for
// Exceline and Alumbrado, and leaves a unit someone chose alone.
func TestMigration0050(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "up.db")
	old, err := Open(ctx, dsn, migrationsBefore(t, "0050"))
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := old.db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT OR IGNORE INTO product_families (name) VALUES ('CCA'), ('Exceline')`)
	exec(`UPDATE quote_types SET family_id = (SELECT id FROM product_families WHERE name = 'CCA'), letterhead = 'conduccasa' WHERE prefix = 'QA'`)
	exec(`INSERT INTO quote_types (prefix, name, family_id, letterhead) VALUES ('QEXL', 'Exceline', (SELECT id FROM product_families WHERE name = 'Exceline'), 'exceline')`)
	exec(`INSERT INTO products (family_id, sku, description) VALUES
		((SELECT id FROM product_families WHERE name = 'CCA'), 'cca-1', 'Cable'),
		((SELECT id FROM product_families WHERE name = 'Exceline'), 'exl-1', 'Lámpara')`)
	exec(`INSERT INTO products (family_id, sku, description, unit_id) VALUES
		((SELECT id FROM product_families WHERE name = 'CCA'), 'cca-2', 'Rollo', (SELECT id FROM units WHERE code = 'rollo'))`)
	old.Close()

	s, err := Open(ctx, dsn, cladex.MigrationsFS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for sku, want := range map[string]string{"cca-1": "m", "exl-1": "pza", "cca-2": "rollo"} {
		var code string
		if err := s.db.QueryRowContext(ctx, `SELECT u.code FROM products p JOIN units u ON u.id = p.unit_id WHERE p.sku = ?`, sku).Scan(&code); err != nil || code != want {
			t.Errorf("%s unit = %q, %v; want %s", sku, code, err, want)
		}
	}
}
