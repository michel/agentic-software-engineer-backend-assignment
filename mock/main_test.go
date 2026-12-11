package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type application struct {
	ApplicationID string `json:"application_id"`
	Country       string `json:"country"`
	Company       struct {
		Name               string `json:"name"`
		RegistrationNumber string `json:"registration_number"`
	} `json:"company"`
}

func loadApplications(t *testing.T) []application {
	t.Helper()
	raw, err := os.ReadFile("../applications.json")
	if err != nil {
		t.Fatal(err)
	}
	var apps []application
	if err := json.Unmarshal(raw, &apps); err != nil {
		t.Fatal(err)
	}
	if len(apps) != 18 {
		t.Fatalf("want 18 applications, got %d", len(apps))
	}
	return apps
}

func call(t *testing.T, srv *httptest.Server, method, path, body string, wantStatus int) map[string]any {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != wantStatus {
		t.Fatalf("%s %s: want %d, got %d", method, path, wantStatus, res.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("%s %s: body is not a JSON object: %v", method, path, err)
	}
	return out
}

// field walks a dotted path through nested objects.
func field(t *testing.T, doc map[string]any, path string) any {
	t.Helper()
	var cur any = doc
	for _, key := range strings.Split(path, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("%s: %q is not an object", path, key)
		}
		if cur, ok = obj[key]; !ok {
			t.Fatalf("missing field %s", path)
		}
	}
	return cur
}

func requireFields(t *testing.T, doc map[string]any, paths ...string) {
	t.Helper()
	for _, p := range paths {
		field(t, doc, p)
	}
}

func screen(t *testing.T, srv *httptest.Server, name string) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"search_term": name, "filters": map[string]any{"types": []string{"sanction"}}})
	res := call(t, srv, http.MethodPost, "/complyadvantage/searches", string(body), http.StatusOK)
	requireFields(t, res, "content.data.match_status", "content.data.total_hits", "content.data.hits")
	return res
}

func TestEveryApplicationHasItsProviderData(t *testing.T) {
	srv := httptest.NewServer(newMux())
	defer srv.Close()
	for _, app := range loadApplications(t) {
		t.Run(app.ApplicationID, func(t *testing.T) {
			reg := app.Company.RegistrationNumber
			switch app.Country {
			case "NL":
				kvk := call(t, srv, http.MethodGet, "/kvk/api/v1/basisprofielen/"+reg, "", http.StatusOK)
				requireFields(t, kvk, "naam", "formeleRegistratiedatum", "materieleRegistratie.datumAanvang")
				creditsafeReport(t, srv, "NL", reg)
			case "UK":
				ch := call(t, srv, http.MethodGet, "/companies-house/company/"+reg, "", http.StatusOK)
				requireFields(t, ch, "company_status", "date_of_creation")
				creditsafeReport(t, srv, "GB", reg)
			case "IT":
				it := call(t, srv, http.MethodGet, "/openapi-company/IT-full/"+reg, "", http.StatusOK)
				requireFields(t, it, "data.companyStatus.activityStatus.code", "data.companyDates.registrationDate")
				cerved := call(t, srv, http.MethodGet, "/cerved/v1/entities/"+reg+"/score", "", http.StatusOK)
				requireFields(t, cerved, "probabilitaDefault12m")
				cr := call(t, srv, http.MethodGet, "/bancaditalia/cr/v1/soggetti/"+reg, "", http.StatusOK)
				requireFields(t, cr, "sofferenze.presente", "sofferenze.importo")
			default:
				t.Fatalf("unknown country %q", app.Country)
			}
			screen(t, srv, app.Company.Name)
		})
	}
}

func creditsafeReport(t *testing.T, srv *httptest.Server, country, reg string) {
	t.Helper()
	search := call(t, srv, http.MethodGet, "/creditsafe/v1/companies?countries="+country+"&regNo="+reg, "", http.StatusOK)
	companies := field(t, search, "companies").([]any)
	if len(companies) != 1 {
		t.Fatalf("search %s %s: want 1 company, got %d", country, reg, len(companies))
	}
	id := companies[0].(map[string]any)["id"].(string)
	if strings.Contains(id, reg) {
		t.Fatalf("connectId %s is derived from the registration number", id)
	}
	report := call(t, srv, http.MethodGet, "/creditsafe/v1/companies/"+id, "", http.StatusOK)
	requireFields(t, report, "report.creditScore.currentCreditRating.pod")
}

func TestUnknownIdentifiersAnswer404(t *testing.T) {
	srv := httptest.NewServer(newMux())
	defer srv.Close()
	for _, path := range []string{
		"/kvk/api/v1/basisprofielen/12345678",
		"/companies-house/company/00000000",
		"/openapi-company/IT-full/00000000000",
		"/creditsafe/v1/companies/NL-X-000000000",
		"/cerved/v1/entities/00000000000/score",
		"/bancaditalia/cr/v1/soggetti/00000000000",
		"/kvk/api/v1/basisprofielen/..%2F..%2Fmain.go",
	} {
		t.Run(path, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
			res, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != http.StatusNotFound {
				t.Fatalf("want 404, got %d", res.StatusCode)
			}
		})
	}
}

func TestCreditsafeSearchWithoutResults(t *testing.T) {
	srv := httptest.NewServer(newMux())
	defer srv.Close()
	res := call(t, srv, http.MethodGet, "/creditsafe/v1/companies?countries=NL&regNo=12345678", "", http.StatusOK)
	if field(t, res, "totalSize") != float64(0) {
		t.Fatalf("want totalSize 0, got %v", res["totalSize"])
	}
	call(t, srv, http.MethodGet, "/creditsafe/v1/companies?regNo=12345678", "", http.StatusBadRequest)
}

func TestComplyAdvantage(t *testing.T) {
	srv := httptest.NewServer(newMux())
	defer srv.Close()
	t.Run("unknown name is no_match", func(t *testing.T) {
		res := screen(t, srv, "Nobody In Particular B.V.")
		if field(t, res, "content.data.match_status") != "no_match" || field(t, res, "content.data.total_hits") != float64(0) {
			t.Fatalf("want an empty no_match, got %v", res)
		}
	})
	t.Run("name matching ignores case and surrounding spaces", func(t *testing.T) {
		for _, app := range loadApplications(t) {
			want := screen(t, srv, app.Company.Name)
			got := screen(t, srv, "  "+strings.ToUpper(app.Company.Name)+" ")
			if field(t, got, "content.data.total_hits") != field(t, want, "content.data.total_hits") {
				t.Fatalf("%s: case-insensitive search differs", app.ApplicationID)
			}
		}
	})
	t.Run("missing search_term is 400", func(t *testing.T) {
		call(t, srv, http.MethodPost, "/complyadvantage/searches", `{"client_ref":"x"}`, http.StatusBadRequest)
	})
}

func TestHealth(t *testing.T) {
	srv := httptest.NewServer(newMux())
	defer srv.Close()
	if call(t, srv, http.MethodGet, "/health", "", http.StatusOK)["status"] != "ok" {
		t.Fatal("health is not ok")
	}
}

func TestDocsPageLoadsTheSpec(t *testing.T) {
	srv := httptest.NewServer(newMux())
	defer srv.Close()
	for path, want := range map[string]string{"/docs": "/openapi.yaml", "/openapi.yaml": "openapi: 3.1"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), want) {
			t.Fatalf("%s: status %d, body does not contain %q", path, resp.StatusCode, want)
		}
	}
}

func TestRootRedirectsToDocs(t *testing.T) {
	srv := httptest.NewServer(newMux())
	defer srv.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/docs" {
		t.Fatalf("GET /: status %d, Location %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}
