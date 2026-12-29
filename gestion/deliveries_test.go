package main

import (
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func setupDeliveryStock(t *testing.T) (*Server, string) {
	s, dir := testServer(t)
	v := productionForm(strings.Repeat("9", 32), "LOTE-ENTREGAS")
	v.Set("quantity", "100")
	if w := req(s, "POST", "/production-save", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	return s, dir
}
func deliveryForm(id, amount string) url.Values {
	return url.Values{"csrf": {"valid-csrf"}, "id": {id}, "revision": {"0"}, "client_id": {"customer"}, "stock_key": {stockToken(StockRow{ProductID: "seed-gel-bm", Lot: "LOTE-ENTREGAS", Unit: "kg"})}, "quantity": {amount}, "date": {time.Now().Format("2006-01-02")}, "reference": {"R-001"}, "notes": {"Entrega de prueba"}}
}
func TestDeliveryLifecycleAndStockPersistence(t *testing.T) {
	s, dir := setupDeliveryStock(t)
	before := s.store.snapshot()
	id := strings.Repeat("a", 32)
	v := deliveryForm(id, "25,125")
	for i := 0; i < 2; i++ {
		w := req(s, "POST", "/delivery-save", v, true)
		if w.Code != 303 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	d := s.store.snapshot()
	rows := stockRows(d)
	if len(d.Deliveries) != 1 || rows[0].Quantity != 74875 || rows[0].Produced != 100000 || rows[0].Delivered != 25125 {
		t.Fatal("stock or idempotence incorrect", rows)
	}
	if d.Deliveries[0].ClientName != "Cliente de prueba" || d.Deliveries[0].ProductName != "Tecnogel BM" {
		t.Fatal("snapshots missing")
	}
	v.Set("revision", "1")
	v.Set("quantity", "30")
	if w := req(s, "POST", "/delivery-save", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	d = s.store.snapshot()
	if stockRows(d)[0].Quantity != 70000 {
		t.Fatal("edit not reflected")
	}
	w := req(s, "POST", "/delivery-save", v, true)
	if w.Code != 400 || !strings.Contains(w.Body.String(), `value="30"`) {
		t.Fatal("stale edit accepted or draft lost")
	}
	loaded, e := openStore(dir)
	if e != nil || stockRows(loaded.db)[0].Quantity != 70000 {
		t.Fatal("restart lost stock", e)
	}
	void := url.Values{"csrf": {"valid-csrf"}, "id": {id}, "revision": {"2"}, "reason": {"Error de prueba"}}
	if w = req(s, "POST", "/delivery-void", void, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	d = s.store.snapshot()
	if !d.Deliveries[0].Voided || stockRows(d)[0].Quantity != 100000 {
		t.Fatal("void did not restore stock")
	}
	if d.Audits[len(d.Audits)-1].BeforeDelivery == nil || d.Audits[len(d.Audits)-1].AfterDelivery == nil {
		t.Fatal("missing audit")
	}
	a, _ := json.Marshal(before.Accounts)
	b, _ := json.Marshal(d.Accounts)
	if string(a) != string(b) {
		t.Fatal("delivery changed account")
	}
	a, _ = json.Marshal(before.Movements)
	b, _ = json.Marshal(d.Movements)
	if string(a) != string(b) {
		t.Fatal("delivery changed financial ledger")
	}
	a, _ = json.Marshal(before.Production)
	b, _ = json.Marshal(d.Production)
	if string(a) != string(b) {
		t.Fatal("delivery changed production")
	}
}
func TestOversellAndConcurrentDeliveries(t *testing.T) {
	s, _ := setupDeliveryStock(t)
	v := deliveryForm(strings.Repeat("b", 32), "100,001")
	w := req(s, "POST", "/delivery-save", v, true)
	if w.Code != 400 || len(s.store.snapshot().Deliveries) != 0 || !strings.Contains(w.Body.String(), "Stock insuficiente") {
		t.Fatal("oversell accepted")
	}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, id := range []string{strings.Repeat("c", 32), strings.Repeat("d", 32)} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			codes <- req(s, "POST", "/delivery-save", deliveryForm(id, "60"), true).Code
		}(id)
	}
	wg.Wait()
	close(codes)
	ok, bad := 0, 0
	for code := range codes {
		if code == 303 {
			ok++
		} else if code == 400 {
			bad++
		}
	}
	if ok != 1 || bad != 1 || stockRows(s.store.snapshot())[0].Quantity != 40000 {
		t.Fatal("concurrent oversell", ok, bad)
	}
}
func TestProductionCannotInvalidateDeliveries(t *testing.T) {
	s, _ := setupDeliveryStock(t)
	req(s, "POST", "/delivery-save", deliveryForm(strings.Repeat("e", 32), "60"), true)
	v := productionForm(strings.Repeat("9", 32), "LOTE-ENTREGAS")
	v.Set("revision", "1")
	for field, value := range map[string]string{"quantity": "50", "lot": "OTRO", "unit": "L", "product_id": "seed-tecnoplast"} {
		copy := url.Values{}
		for k, x := range v {
			copy[k] = append([]string{}, x...)
		}
		copy.Set(field, value)
		if w := req(s, "POST", "/production-save", copy, true); w.Code != 400 {
			t.Fatal("production correction invalidated stock", field, w.Code)
		}
	}
	void := url.Values{"csrf": {"valid-csrf"}, "id": {strings.Repeat("9", 32)}, "revision": {"1"}, "reason": {"Prueba de anulación"}}
	if w := req(s, "POST", "/production-void", void, true); w.Code != 400 {
		t.Fatal("delivered production voided")
	}
	if stockRows(s.store.snapshot())[0].Quantity != 40000 {
		t.Fatal("failed edit leaked")
	}
}
func TestDeliveryDateAndSelections(t *testing.T) {
	s, _ := setupDeliveryStock(t)
	base := deliveryForm(strings.Repeat("f", 32), "10")
	for field, value := range map[string]string{"date": time.Now().AddDate(0, 0, -1).Format("2006-01-02"), "client_id": "missing", "stock_key": "invalid", "quantity": "0"} {
		v := url.Values{}
		for k, x := range base {
			v[k] = append([]string{}, x...)
		}
		v.Set(field, value)
		if w := req(s, "POST", "/delivery-save", v, true); w.Code != 400 {
			t.Fatal("invalid delivery accepted", field, w.Code)
		}
	}
	v := deliveryForm(strings.Repeat("f", 32), "100")
	if w := req(s, "POST", "/delivery-save", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	d := s.store.snapshot()
	rows := stockRows(d)
	if len(rows) != 1 || rows[0].Quantity != 0 || len(rows[0].Deliveries) != 1 {
		t.Fatal("exhausted lot disappeared")
	}
	options := deliveryOptions(d, strings.Repeat("f", 32), stockToken(rows[0]))
	if len(options) != 1 || options[0].Quantity != 100000 {
		t.Fatal("edit options do not restore own amount")
	}
	if len(deliveryOptions(d, "", "")) != 0 {
		t.Fatal("exhausted lot offered for new deliveries")
	}
}
func TestDeliveryRoutesAuthExportAndEdits(t *testing.T) {
	s, _ := setupDeliveryStock(t)
	id := strings.Repeat("1", 32)
	req(s, "POST", "/delivery-save", deliveryForm(id, "10"), true)
	for _, route := range []string{"/deliveries", "/delivery-new", "/delivery-record?id=" + id, "/delivery-record?id=" + id + "&edit=1", "/delivery-export", "/stock", "/stock-lot?product=seed-gel-bm&lot=LOTE-ENTREGAS&unit=kg", "/audit"} {
		w := req(s, "GET", route, nil, true)
		if w.Code != 200 {
			t.Fatal(route, w.Code, w.Body.String())
		}
		if w = req(s, "GET", route, nil, false); w.Code != 303 {
			t.Fatal("unauthenticated access", route)
		}
	}
	v := deliveryForm(strings.Repeat("2", 32), "10")
	v.Del("csrf")
	if w := req(s, "POST", "/delivery-save", v, true); w.Code != 403 {
		t.Fatal("missing CSRF accepted")
	}
	w := req(s, "GET", "/delivery-export?q=does-not-exist", nil, true)
	if strings.Contains(w.Body.String(), "LOTE-ENTREGAS") {
		t.Fatal("export filter ignored")
	}
	w = req(s, "GET", "/backup", nil, true)
	var d Database
	if e := json.Unmarshal(w.Body.Bytes(), &d); e != nil || len(d.Deliveries) != 1 {
		t.Fatal("backup missing deliveries", e)
	}
}
