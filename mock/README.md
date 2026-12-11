# Mock data providers

1. Start the mock from the repository root: `docker compose up`. It listens on http://localhost:8091.
2. Check it in a second terminal: `curl http://localhost:8091/health` returns `{"status":"ok"}`.
3. Open http://localhost:8091/docs to browse the endpoints and schemas, and to send test requests. http://localhost:8091/ redirects there.

The docs page is a [Scalar](https://scalar.com/) API reference. It loads Scalar from a CDN, so it needs an internet connection. The mock itself does not. `GET /openapi.yaml` returns the raw file. Every example value on the page is a real test company.

The mock returns fixed JSON files that copy the shape of the external providers. `openapi.yaml` describes every endpoint and field, with units. It is the source of truth.

Optional, needs Go 1.25 or newer:

- Run without Docker on another port: `cd mock && PORT=9000 go run .`
- Run the tests: `cd mock && go test ./...`

## Endpoints

| Provider | Country | Method and path | Use |
|---|---|---|---|
| KVK | NL | `GET /kvk/api/v1/basisprofielen/{kvkNummer}` | Register status and registration date |
| Companies House | UK | `GET /companies-house/company/{company_number}` | Register status and registration date |
| Openapi Company (InfoCamere) | IT | `GET /openapi-company/IT-full/{vatCode}` | Register status and registration date |
| Creditsafe | NL, UK | `GET /creditsafe/v1/companies?countries=NL\|GB&regNo=...` | Find the connectId of a company |
| Creditsafe | NL, UK | `GET /creditsafe/v1/companies/{connectId}` | Credit report with the default probability |
| Cerved | IT | `GET /cerved/v1/entities/{codiceFiscale}/score` | Credit score with the default probability |
| Banca d'Italia Centrale dei Rischi | IT | `GET /bancaditalia/cr/v1/soggetti/{codiceFiscale}` | Exposures and bad debt (sofferenze) |
| ComplyAdvantage | NL, UK, IT | `POST /complyadvantage/searches` | Sanctions screening by company name |

Creditsafe uses country code `GB` for UK companies. For Italian companies the partita IVA is also the codice fiscale. Unknown identifiers answer 404 in each provider's error shape. Paths with no route answer a plain-text 404. Authorization headers are accepted and ignored.

## Examples

KVK:

```sh
curl http://localhost:8091/kvk/api/v1/basisprofielen/90000101
```

Companies House:

```sh
curl http://localhost:8091/companies-house/company/99000101
```

Openapi Company:

```sh
curl http://localhost:8091/openapi-company/IT-full/99000010159
```

Creditsafe, search and then report:

```sh
curl "http://localhost:8091/creditsafe/v1/companies?countries=NL&regNo=90000101"
curl http://localhost:8091/creditsafe/v1/companies/NL-X-614276900
```

Cerved:

```sh
curl http://localhost:8091/cerved/v1/entities/99000010159/score
```

Banca d'Italia Centrale dei Rischi:

```sh
curl http://localhost:8091/bancaditalia/cr/v1/soggetti/99000010159
```

ComplyAdvantage:

```sh
curl -X POST http://localhost:8091/complyadvantage/searches \
  -H 'Content-Type: application/json' \
  -d '{"search_term": "Brouwer Transport B.V.", "filters": {"types": ["sanction"]}}'
```

## Units to watch

1. Creditsafe `pod` is a percentage. 0.8 means 0.8 %.
2. Cerved `probabilitaDefault12m` is a fraction. 0.008 means 0.8 %.
3. KVK dates are `YYYYMMDD` strings. `materieleRegistratie.datumEinde` is absent while the company is registered.
4. Creditsafe `providerValue` and `creditLimit.value` are strings.

## Layout

1. `main.go` maps each route to a fixture directory under `fixtures/`. It also serves `openapi.yaml` and `docs.html`.
2. `fixtures/<provider>/` holds one JSON file per response.
3. `main_test.go` checks every application in `../applications.json` against the endpoints of its country.
