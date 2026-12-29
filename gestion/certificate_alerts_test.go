package main

import (
	"strings"
	"testing"
	"time"
)

func TestCertificateAlertsCalendarBoundaries(t *testing.T) {
	now := time.Date(2026, 12, 28, 23, 59, 0, 0, time.FixedZone("Argentina", -3*3600))
	var docs []Document
	for _, d := range []struct{ id, date string }{{"later", "2027-01-28"}, {"boundary", "2027-01-27"}, {"tomorrow", "2026-12-29"}, {"today", "2026-12-28"}, {"expired", "2026-12-27"}, {"empty", ""}, {"invalid", "bad"}} {
		docs = append(docs, Document{ID: d.id, Title: d.id, ExpiryDate: d.date, Category: "certificate"})
	}
	docs = append(docs, Document{ID: "archived", Category: "certificate", ExpiryDate: "2020-01-01", Archived: true}, Document{ID: "other", Category: "technical", ExpiryDate: "2020-01-01"})
	alerts, expired, expiring := certificateAlerts(docs, now)
	if expired != 1 || expiring != 3 || len(alerts) != 4 {
		t.Fatalf("counts: %d %d %v", expired, expiring, alerts)
	}
	for i, want := range []string{"expired", "today", "tomorrow", "boundary"} {
		if alerts[i].ID != want {
			t.Fatal(alerts)
		}
	}
	if alerts[1].Status != "Vence hoy" || alerts[2].Status != "Vence mañana" || alerts[3].Status != "Vence en 30 días" {
		t.Fatal(alerts)
	}
}
func TestDashboardCertificateNotices(t *testing.T) {
	s, _ := testServer(t)
	w := req(s, "GET", "/", nil, true)
	if w.Code != 200 || strings.Contains(w.Body.String(), "Certificados: vencimientos por atender") {
		t.Fatal("unexpected initial alert", w.Code)
	}
	today := time.Now()
	if err := s.store.change(func(d *Database) error {
		d.Documents = []Document{
			{ID: "expired-notice", Title: "Certificado vencido prueba", Category: "certificate", ExpiryDate: today.AddDate(0, 0, -1).Format("2006-01-02")},
			{ID: "due-notice", Title: "Certificado próximo prueba", Category: "certificate", ExpiryDate: today.Format("2006-01-02"), Reviewed: true},
			{ID: "archived-notice", Title: "No mostrar archivado", Category: "certificate", ExpiryDate: "2000-01-01", Archived: true},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w = req(s, "GET", "/", nil, true)
	body := w.Body.String()
	for _, want := range []string{"Certificados: vencimientos por atender", "1 vencidos · 1 por vencer", "Vencido", "Vence hoy", "/document?id=expired-notice", "Datos por revisar"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s: %d %s", want, w.Code, body)
		}
	}
	if strings.Contains(body, "No mostrar archivado") {
		t.Fatal("archived certificate shown")
	}
	if w := req(s, "GET", "/", nil, false); w.Code != 303 {
		t.Fatal("dashboard not protected")
	}
}
