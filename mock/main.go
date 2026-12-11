// Command mock serves static fixtures that imitate the external data providers of the lease scoring assignment.
package main

import (
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
)

//go:embed fixtures
var fixtures embed.FS

//go:embed openapi.yaml
var openAPI []byte

//go:embed docs.html
var docsPage []byte

var safeID = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// lookup is one provider resource: a fixture directory and the body to answer when the id has no fixture.
type lookup struct {
	dir      string
	param    string
	notFound string
}

var lookups = map[string]lookup{
	"GET /kvk/api/v1/basisprofielen/{kvkNummer}": {"kvk", "kvkNummer",
		`{"fout":[{"code":"IPD0005","omschrijving":"Het KVK-nummer is niet gevonden"}]}`},
	"GET /companies-house/company/{company_number}": {"companies-house", "company_number",
		`{"errors":[{"error":"company-profile-not-found","type":"ch:service"}]}`},
	"GET /openapi-company/IT-full/{vatCode}": {"openapi-company", "vatCode",
		`{"data":null,"success":false,"message":"company not found","error":null}`},
	"GET /creditsafe/v1/companies/{connectId}": {"creditsafe/reports", "connectId",
		`{"messages":[{"type":"Error","code":"ReportUnavailableOnline","text":"Report is not available online"}]}`},
	"GET /cerved/v1/entities/{codiceFiscale}/score": {"cerved", "codiceFiscale",
		`{"errore":{"codice":"SOGGETTO_NON_TROVATO","messaggio":"Nessun soggetto per il codice fiscale indicato"}}`},
	"GET /bancaditalia/cr/v1/soggetti/{codiceFiscale}": {"bancaditalia", "codiceFiscale",
		`{"errore":{"codice":"SOGGETTO_NON_CENSITO","messaggio":"Soggetto non presente in Centrale dei Rischi"}}`},
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8091"
	}
	log.Printf("mock providers listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, newMux()))
}

func newMux() *http.ServeMux {
	mux := http.NewServeMux()
	for pattern, l := range lookups {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			serveFixture(w, l.dir+"/"+r.PathValue(l.param)+".json", l.notFound)
		})
	}
	mux.HandleFunc("GET /creditsafe/v1/companies", creditsafeSearch)
	mux.HandleFunc("POST /complyadvantage/searches", complyAdvantageSearch)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, []byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		write(w, "application/yaml", http.StatusOK, openAPI)
	})
	mux.Handle("GET /{$}", http.RedirectHandler("/docs", http.StatusFound))
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, _ *http.Request) {
		write(w, "text/html; charset=utf-8", http.StatusOK, docsPage)
	})
	return mux
}

// serveFixture answers a fixture when the name is a plain id that exists in the embedded set, and notFound otherwise.
func serveFixture(w http.ResponseWriter, path, notFound string) {
	if body, ok := readFixture(path); ok {
		writeJSON(w, http.StatusOK, body)
		return
	}
	writeJSON(w, http.StatusNotFound, []byte(notFound))
}

func readFixture(path string) ([]byte, bool) {
	slash := strings.LastIndex(path, "/")
	if !safeID.MatchString(strings.TrimSuffix(path[slash+1:], ".json")) || !fs.ValidPath(path) {
		return nil, false
	}
	body, err := fixtures.ReadFile("fixtures/" + path)
	return body, err == nil
}

func creditsafeSearch(w http.ResponseWriter, r *http.Request) {
	countries, regNo := strings.ToUpper(r.URL.Query().Get("countries")), r.URL.Query().Get("regNo")
	if countries == "" || regNo == "" {
		writeJSON(w, http.StatusBadRequest, []byte(`{"message":"Bad Request","details":"countries and regNo are required"}`))
		return
	}
	for _, c := range strings.Split(countries, ",") {
		if body, ok := readFixture("creditsafe/search/" + strings.TrimSpace(c) + "-" + regNo + ".json"); ok {
			writeJSON(w, http.StatusOK, body)
			return
		}
	}
	writeJSON(w, http.StatusOK,
		[]byte(`{"totalSize":0,"companies":[],"messages":[{"type":"Information","code":"NoResults","text":"No results found"}]}`))
}

func complyAdvantageSearch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SearchTerm string `json:"search_term"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.SearchTerm) == "" {
		writeJSON(w, http.StatusBadRequest, []byte(`{"status":"failure","message":"search_term is required"}`))
		return
	}
	slug := strings.Trim(nonAlnum.ReplaceAllString(strings.ToLower(strings.TrimSpace(req.SearchTerm)), "-"), "-")
	if body, ok := readFixture("complyadvantage/" + slug + ".json"); ok {
		writeJSON(w, http.StatusOK, body)
		return
	}
	body, _ := fixtures.ReadFile("fixtures/complyadvantage/no_match.json")
	writeJSON(w, http.StatusOK, body)
}

func writeJSON(w http.ResponseWriter, status int, body []byte) {
	write(w, "application/json", status, body)
}

func write(w http.ResponseWriter, contentType string, status int, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
