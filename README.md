# Lease scoring engine: take-home assignment

Feed this page and this repository to your coding agent. That is the whole point of the assignment. We want to see how you work with agents, so the page is written for both of you.

1. Start the mock data providers. This takes about 1 minute.

   ```sh
   docker compose up
   ```

2. Check them in a second terminal. The answer is `{"status":"ok"}`.

   ```sh
   curl http://localhost:8091/health
   ```

3. Open http://localhost:8091/docs in a browser. It shows every provider endpoint and schema in a [Scalar](https://scalar.com/) API reference. Click "Test Request" on an endpoint to call the mock. No authentication is needed.

4. Read this page. It takes about 12 minutes.

## What matters most

A good design that you understand and can explain matters more than a finished solution.

We would rather see a clear design with half the engine built than a complete engine you cannot explain. The review call is about your design and your reasoning.

## The assignment in five lines

1. Design a scoring engine that decides on lease applications in the Netherlands, the United Kingdom and Italy.
2. Build as much of it as fits in the time, on top of the mock providers in this repository.
3. Use coding agents. We want to see how you make them produce code that you trust and approve.
4. Hand in the design, the code, your quality setup and a results file, in a private repository. Do not fork this one: a fork is public.
5. Walk us through it in a review call.

## Time

Spend at most 5 hours. There is no clock and no deadline. We know this is a lot to ask, and we respect your time.

A complete engine is not the goal. Spend the time on the design; be able to explain things over a complete and working engine.

## The role

This assignment is for the Senior Software Engineer role (backend focus, AI-native) at DLX. You would build backend features with coding agents, and you are responsible for the code they produce.

`MANIFESTO.md` describes how we work. Read it first. It takes about 10 minutes. Its "business logic" flow is this assignment: define the decision, formalize the rules, challenge edge cases, simulate, let a person validate.

## The problem

DLX finances equipment. A customer applies for a lease, and an engine decides: approve, decline, or refer to a person.

The assignment keeps three hard parts of the real engine, at small scale.

1. **Rules read external data.** A rule needs a company register, a credit bureau or a sanctions screening.
2. **Countries differ.** Each country has its own providers, its own response shapes and units, and sometimes its own rules and thresholds.
3. **Risk appetite changes.** The business must be able to try a changed rule set on many applications before adopting it.

Your solution should take into account that it needs to support extension in three ways:

1. **Configuration.** Thresholds, bands and cutoffs change per country.
2. **More countries.** A new country brings its own providers and sometimes its own rules.
3. **More rules.** A new rule can read a provider that no rule reads today.

## What is in this repository

| Path | What it is |
|---|---|
| `mock/` | The mock providers: a small Go service, its fixtures, its tests and `mock/openapi.yaml` |
| http://localhost:8091/docs | The same OpenAPI file as browsable Scalar docs, with test requests |
| `applications.json` | 18 lease applications, 6 per country |
| `expected-decisions.json` | The correct decision for 12 of the 18 |
| `MANIFESTO.md` | How we work at DLX |

`mock/openapi.yaml` is the source of truth for every provider response. The shapes are simplified versions of the real provider APIs. The Cerved and Centrale dei Rischi shapes are illustrative.

The mocks always answer, and every application has data at every provider its country uses. You do not need retries or failure handling for this assignment. All companies are fictional.

## The rules

Evaluate every rule for every application. A decision lists every rule that fired. Always compute and report the score, even when a decline rule fires.

### Rules that decline or refer

| Reason code | Fires when | Effect | Countries |
|---|---|---|---|
| `AMOUNT_OUT_OF_RANGE` | `requested_amount` is below 5,000 or above 1,000,000 | Decline | All |
| `COMPANY_NOT_ACTIVE` | The company register says the company is not active | Decline | All |
| `BAD_DEBT_ON_RECORD` | The central credit register reports a bad debt (sofferenza) | Decline | IT only |
| `SANCTIONS_POTENTIAL_MATCH` | The highest sanctions hit score is 85 or higher | Refer | All |
| `SCORE_BELOW_CUTOFF` | The score is below the country's approve cutoff | Decline | All |

Amounts are in the application's currency. The same limits apply in EUR and GBP. Both limits are inclusive: 5,000 and 1,000,000 are in range.

For sanctions, search with `company.name` from the application. Every hit counts.

"Not active" per register:

- NL: the profile has an end date (`materieleRegistratie.datumEinde`).
- UK: `company_status` is anything other than `active`.
- IT: the activity status code is anything other than `A`.

### Rules that score

The score is the sum of three parts. It is a whole number from 0 to 100.

| Part | Input | Points |
|---|---|---|
| Default probability | 12-month probability of default from the credit bureau | below 0.5% → 50, below 1% → 40, below 2% → 30, below 3.5% → 20, below 5% → 10, otherwise 0 |
| Loan-to-value | `requested_amount / asset_value` | up to 70% → 30, up to 85% → 20, up to 100% → 10, otherwise 0 |
| Company age | Full years from the registration date to the application's `assessment_date` | under 1 → 0, under 3 → 8, under 5 → 14, 5 or more → 20 |

"Below" and "under" exclude the limit: a default probability of exactly 1% scores 30. "Up to" includes it: a loan-to-value of exactly 70% scores 30.

The registration date field per register is in the table under "Data sources per country".

A year is full on its anniversary: a company registered on 2020-06-15 is 5 full years old on 2025-06-15.

Use `assessment_date`, never today's date.

### Approve cutoff

| Country | Cutoff |
|---|---|
| NL | 60 |
| UK | 60 |
| IT | 65 |

A score equal to the cutoff passes.

### Decision

1. Any decline reason → `DECLINE`.
2. Otherwise, any refer reason → `REFER`.
3. Otherwise → `APPROVE`.

## Data sources per country

| Input | NL | UK | IT |
|---|---|---|---|
| Company status and registration date | KVK | Companies House | Registro Imprese (via Openapi) |
| Default probability | Creditsafe | Creditsafe | Cerved |
| Sanctions hits | ComplyAdvantage | ComplyAdvantage | ComplyAdvantage |
| Bad debt | not applicable | not applicable | Banca d'Italia Centrale dei Rischi |

### The field each rule reads

| Provider endpoint | Country | Field | Rule |
|---|---|---|---|
| `GET /kvk/api/v1/basisprofielen/{kvkNummer}` | NL | `materieleRegistratie.datumEinde` | Company not active |
| | | `formeleRegistratiedatum` | Company age |
| `GET /companies-house/company/{company_number}` | UK | `company_status` | Company not active |
| | | `date_of_creation` | Company age |
| `GET /openapi-company/IT-full/{vatCode}` | IT | `data.companyStatus.activityStatus.code` | Company not active |
| | | `data.companyDates.registrationDate` | Company age |
| `GET /creditsafe/v1/companies?countries=..&regNo=..` | NL, UK | `companies[].id` | Finds the id for the report below |
| `GET /creditsafe/v1/companies/{connectId}` | NL, UK | `report.creditScore.currentCreditRating.pod` | Default probability |
| `GET /cerved/v1/entities/{codiceFiscale}/score` | IT | `probabilitaDefault12m` | Default probability |
| `POST /complyadvantage/searches` | All | `content.data.hits[].score` | Sanctions |
| `GET /bancaditalia/cr/v1/soggetti/{codiceFiscale}` | IT | `sofferenze.presente` | Bad debt |

Each provider returns more fields than the rules read. `registration_number` in an application is the KVK number (NL), the Companies House number (UK) or the partita IVA (IT). The partita IVA is also the codice fiscale that Cerved and the Centrale dei Rischi ask for.

Read the units in `mock/openapi.yaml`. Providers do not agree on them.

## Worked examples

All three are published cases. The values are what the mock returns.

### Approve: APP-NL-01

The application asks for 45,000 EUR on an asset worth 55,000 EUR. The company is `90000101`, and the assessment date is 2026-12-01.

| Step | Data | Result |
|---|---|---|
| Amount in range | 45,000 is between 5,000 and 1,000,000 | No reason |
| Company active | KVK: no `materieleRegistratie.datumEinde` | No reason |
| Bad debt | Not an Italian application | Rule does not apply |
| Sanctions | ComplyAdvantage: no hits | No reason |
| Default probability | Creditsafe: `pod` is 0.8, which is 0.8% | Below 1% → 40 points |
| Loan-to-value | 45,000 / 55,000 = 81.8% | Up to 85% → 20 points |
| Company age | KVK: `formeleRegistratiedatum` is `20120301`, so 14 full years | 5 or more → 20 points |
| Score | 40 + 20 + 20 = 80 | 80 is at or above the NL cutoff of 60 |

No rule fired, so the decision is `APPROVE` with score 80 and no reasons.

### Decline: APP-IT-02

The application asks for 50,000 EUR on an asset worth 70,000 EUR. The company is `99000020158`, and the assessment date is 2026-12-01.

| Step | Data | Result |
|---|---|---|
| Amount in range | 50,000 is between 5,000 and 1,000,000 | No reason |
| Company active | Registro Imprese: activity status code is `A` | No reason |
| Bad debt | Centrale dei Rischi: `sofferenze.presente` is `true` | `BAD_DEBT_ON_RECORD` |
| Sanctions | ComplyAdvantage: no hits | No reason |
| Default probability | Cerved: `probabilitaDefault12m` is 0.045, which is 4.5% | Below 5% → 10 points |
| Loan-to-value | 50,000 / 70,000 = 71.4% | Up to 85% → 20 points |
| Company age | Registro Imprese: registered on 2008-10-20, so 18 full years | 5 or more → 20 points |
| Score | 10 + 20 + 20 = 50 | Below the IT cutoff of 65 → `SCORE_BELOW_CUTOFF` |

Two decline rules fired, so the decision is `DECLINE` with score 50. Both reasons are listed. The score is still computed and reported.

### Refer: APP-NL-04

The application asks for 80,000 EUR on an asset worth 120,000 EUR. The company is `90000104`, and the assessment date is 2026-12-01.

| Step | Data | Result |
|---|---|---|
| Amount in range | 80,000 is between 5,000 and 1,000,000 | No reason |
| Company active | KVK: no `materieleRegistratie.datumEinde` | No reason |
| Bad debt | Not an Italian application | Rule does not apply |
| Sanctions | ComplyAdvantage: two hits, scores 62 and 91. The highest is 91 | 85 or higher → `SANCTIONS_POTENTIAL_MATCH` |
| Default probability | Creditsafe: `pod` is 0.6, which is 0.6% | Below 1% → 40 points |
| Loan-to-value | 80,000 / 120,000 = 66.7% | Up to 70% → 30 points |
| Company age | KVK: `formeleRegistratiedatum` is `20160901`, so 10 full years | 5 or more → 20 points |
| Score | 40 + 30 + 20 = 90 | At or above the NL cutoff of 60 |

No decline rule fired and one refer rule fired, so the decision is `REFER` with score 90. A person now decides.

## Test applications

`applications.json` holds 18 applications. `expected-decisions.json` holds the correct result for 12 of them. Use those as acceptance tests.

The other 6 have no published result. We compare your engine's output for those with ours.

Write your engine's result for all 18 to `results.json` in the repository root, in this shape:

```json
[
  { "application_id": "APP-NL-01", "decision": "APPROVE", "score": 80, "reasons": [] },
  { "application_id": "APP-IT-02", "decision": "DECLINE", "score": 50, "reasons": ["BAD_DEBT_ON_RECORD", "SCORE_BELOW_CUTOFF"] }
]
```

The order of `reasons` does not matter. If your engine does not cover a country yet, leave those applications out.

## What to hand in

1. **A design.** Any format: markdown with diagrams, a Claude artifact, a presentation. It must respect the reader's time and be easy to understand. Put it in your repository. If the format lives elsewhere, such as a Claude artifact, add a link in your README that both reviewers can open.
2. **Code.** Any language. As much of the engine as fits in the time.
3. **Your quality setup.** Whatever makes you and your agents confident the code is right: agent instructions, tests, linting, CI. This repository ships none for the engine on purpose. `.github/workflows/mock.yml` only tests the mock.
4. **`results.json`.** See above.

### Questions your design must answer

1. How do you add a rule, a country and a data source? What changes and what stays untouched?
2. How does a threshold change for one country? How do you know which version of the rules made a given decision?
3. How would simulation work: trying a changed rule set on many applications before adopting it?
4. What does a decision record, so that a person can explain it to a customer or an auditor a year later?
5. What did you reject or leave out on purpose, and why?

Design for all three countries, even if your code covers fewer.

### Stretch goal: simulation

Run the 18 applications under two versions of the rule set, for example an NL cutoff of 60 and of 55. Show how the decisions shift per country, in any format. `results.json` holds the result under the rules on this page.

Skip this if the time is up. Question 3 above still needs an answer.

### What not to build

No user interface, no authentication, no deployment. Add persistence only if your design needs it.

## How we assess

In this order:

1. **Design and reasoning.** Is the design short and clear? Can you explain each choice? Does it extend to the next rule, country and data source?
2. **Verification and agent setup.** How do you and your agents know the code is right before a person looks at it?
3. **Quality of the code that exists.** Is it correct on money and dates, readable, and easy to change?
4. **Completeness.** This comes last. A clear design with one working country scores higher than three countries that nobody can explain.

We read your commit history. Commit as you work.

## How to hand in

**Your repository must be private. Do not fork this one.** A fork of a public repository is always public, so other candidates could read your solution. A public submission does not count.

1. Create a **private** GitHub repository from this one. Click "Use this template" and choose "Private", or clone it and push to a new private repository.
2. Do your work there.
3. Invite `michel` and `angelo-dlx` as collaborators.
4. Tell the person who sent you this assignment that it is ready.

## The review call

After we have read your submission, we invite you to a call of 45 to 60 minutes.

You walk us through the design. We ask about your decisions, what you delegated to agents, how you verified the result, and what you would do next.

## Questions

Ask the person who sent you this assignment. If a rule is unclear and no answer comes in time, write down your assumption and continue.
