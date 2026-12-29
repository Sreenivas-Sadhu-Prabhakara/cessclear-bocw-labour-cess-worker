# CessClear — Construction Welfare Cess & Worker Register

Part of **Open MSME**, a set of free, open-source tools for micro and small businesses in India and the
Philippines: <https://sreenivas-sadhu-prabhakara.github.io/openmsme/>

## What it does

- Works out the **construction workers' welfare cess**: the rate (1% by default) times the cost of
  construction **less the cost of land and employee compensation**, on each self-assessment and on each
  running bill, and the running total. It warns when billed work passes your self-assessment and counts
  the higher figure as owed.
- Handles **both collection routes**: you pay in advance on a self-assessment certified by a chartered
  engineer, or a government or PSU client deducts the cess from your bills. Short deductions and
  deductions with no deposit proof are named, with amounts.
- Works out **interest** at 1% per month or part of a month from each due date you record. Cess that
  has no due date yet is shown as *not dated*, never as interest-free.
- Keeps the **worker register** for State Board registration (name, trade, Aadhaar, date of birth,
  daily wage, days of building work), checks each condition of section 106, flags duplicate Aadhaar
  numbers and look-alike names, and prints a registration sheet.
- Prints **working sheets** for Forms XV, XVI, XVII and XVIII, a payment (challan) worksheet and the
  worker registration sheet.
- Lists **what falls due when** across all projects: Form XV, advance and final cess, the client's
  deposit of deducted cess, Forms XVII and XVIII, the appeal window, and workers to register.

Everything is an append-only register: corrections and withdrawals are new entries, both versions stay
in the history, and every total is replayed from the entries.

## Who it's for

Civil contractors, developers and PMCs in India engaging construction labour. Related Open MSME tools:
RAbill (MSME-044) for running-account bills, MusterSite (MSME-300) for attendance and wages,
SubLedger (MSME-302) for sub-contractors. CessClear does not keep wage or attendance registers.

## How it could mislead you, and what it does about it

| Risk | What the tool does | Test |
|---|---|---|
| Cess worked on a figure that still holds land or compensation, or a typed `1,5` read as 15 | Base shown as cost − land − compensation; exclusions above the cost refused; commas accepted only as Indian or international thousands grouping | `TestCessBaseLeavesOutLandAndCompensation`, `TestParseAmountCommas` |
| Self-assessment left at an old estimate while bills run past it; a corrected bill counted twice | Owed = the higher of assessed and billed, gap named; corrections replace; same bill typed another way refused; replay order does not change totals | `TestLiabilityFollowsBilledWorkAboveTheEstimate`, `TestReplayOrderDoesNotChangeTheAnswer` |
| Interest understated: days late read as nothing, a broken month dropped, undated cess read as interest-free | Month or part of a month counted; undated cess says "not worked out" | `TestMonthsLateCountsPartOfAMonth`, `TestOpenInterestRunsToAsOf` |
| A client deduction read as paid in full when it was short or never reached the Board | Per-bill shortfall in rupees; deposit-proof deadline at deduction + 30 days | `TestClientDeductionShortAndUnproven` |
| Central figures used for a State whose rules differ; a corrected rate leaving old entries at the old one | Nothing that prices cess can be recorded until the figures are confirmed for a State; sheets DRAFT otherwise; entries at old figures named | `TestUnconfirmedFiguresBlockAndStaleEntriesAreNamed` |
| A scope exclusion or a worker's eligibility shown as a bare yes/no | The rule is quoted beside the figures, "confirm with the assessing officer", never "exempt"; s. 106 shown condition by condition; duplicate Aadhaar refused, look-alikes flagged | `TestScopeIsNeverAVerdict`, `TestWorkerRegistrationChecksAndLookAlikes` |

## The named rules it implements

All figures are editable on the Figures tab and must be confirmed for your State before cess can be
recorded. The central rules bind central-sphere work; most work follows its State's rules.

| Rule or figure | Value used by default | Source | Read |
|---|---|---|---|
| Cess rate, Code on Social Security 2020, s. 100(1); notified by S.O. 2322(E) | 1% of cost of construction (law allows 1% to 2%) | Code: <https://prsindia.org/files/bills_acts/acts_parliament/2020/Code%20On%20Social%20Security,%202020.pdf>; rate: <https://www.cyrilshroff.com/wp-content/uploads/2026/05/Client-Alert-Labour-Codes-Implementation-of-Rules.pdf> | 29 Dec 2026 (Code text read; rate per law_check 22 Dec 2026) |
| Cost excludes land and compensation under Chapter VII, s. 100(1) Explanation | applied to every assessment and bill | Code (above) | 29 Dec 2026 |
| Scope: work employing less than ten workers in the preceding 12 months, or own-residence work up to ₹50 lakh, or related to a factory or mine, is not "building or other construction work", s. 2(6) | shown as notes, never as a decision | Code (above) | 29 Dec 2026 |
| Final cess within 60 days of completion, adjusting the advance, s. 103(1) | completion + 60 days | Code (above) | 29 Dec 2026 |
| Worker registration: 18 or over, under 60, 90 days of building work in the preceding 12 months, s. 106; cessation at 60, s. 107 | checked per worker | Code (above) | 29 Dec 2026 |
| Form XV within 60 days of commencement or payment of cess, rule 41(1)(a), Social Security (Central) Rules 2026 | the earlier of commencement and first payment + 60 days | <https://prsindia.org/files/bills_acts/bills_parliament/2026/Social_Security_(Central)_Rules_2026.pdf> | 29 Dec 2026 |
| Advance cess on a self-assessment certified by a chartered engineer, rule 41(2)(a)-(c); year by year for projects over a year, proviso to 41(2)(c) | due date typed by you | Rules (above) | 29 Dec 2026 |
| Government or PSU client deducts from bills and deposits within 30 days, rule 41(2)(d) | deduction + 30 days | Rules (above) | 29 Dec 2026 |
| Form XVII within 60 days of stoppage or reduction, rule 41(2)(e); Form XVIII within 60 days of completion, rule 41(2)(f) | event + 60 days | Rules (above) | 29 Dec 2026 |
| Scrutiny only where self-assessed cess exceeds ₹10 lakh; deemed final if no order in 180 days, rule 41(4)(a) | note on the project | Rules (above) | 29 Dec 2026 |
| Date of payment = deposit date or date of deduction at source, rule 42(1) | deductions count as paid on their date | Rules (above) | 29 Dec 2026 |
| Interest 1% per month or part from the due date, rule 42(2) | per entry, snapshot at recording | Rules (above) | 29 Dec 2026 |
| Appeal in Form XIX within 90 days of receiving the order, rule 44(1) | order received + 90 days, optional | Rules (above) | 29 Dec 2026 |
| Item lists of Forms XV, XVI, XVII, XVIII | the working sheets, all in `internal/cess/forms.go` | Rules (above), Forms annexed | 29 Dec 2026 |
| Labour Codes in force; BOCW Act and BOCW Cess Act 1996 repealed | 21 Nov 2025; earlier work is marked | law_check (Cyril Amarchand Mangaldas client alert, May 2026) | 22 Dec 2026 |
| Aadhaar Verhoeff check digit | refuses mistyped numbers | the Verhoeff algorithm (textbook example 236 → 3 is tested) | n/a |
| Look-ahead 30 days; days-count re-check after 30 days | prompts only | this tool's own convention | n/a |

## Install and run

```sh
go build -o cessclear-bocw-labour-cess-worker .
./cessclear-bocw-labour-cess-worker            # http://127.0.0.1:8080/
./cessclear-bocw-labour-cess-worker -addr 127.0.0.1:8137 -data ~/cessclear.json
go test ./...
```

Go 1.25 or later, standard library only. The explainer page is in `docs/`.

## Your data, and who can read it

One JSON file at the `-data` path, written atomically and readable by your own user account only (mode
0600). It holds workers' **Aadhaar numbers, dates of birth and wages**, so anyone who can sign in as you,
an administrator of the computer, or anyone who gets a backup copy can read them. The interface masks
Aadhaar numbers except on a worker's registration sheet; the backup download is named by date only. No
outbound network call is made; the server answers only on a loopback host name and refuses
cross-origin writes. A damaged, empty or cut-off data file is refused at start-up.

## Scope and accuracy (what it does NOT do)

- It does not decide whether work is outside the cess, register any worker, file any form, or pay
  anything. It never claims anyone is compliant or exempt.
- The Form XV–XVIII sheets follow the central item lists; your State's forms and numbers may differ.
  The payment worksheet and the worker registration sheet are this tool's own layout.
- It does not know your State's rules: every figure is a default you must check and confirm.
- The incurred cost on Forms XVII and XVIII is taken from your recorded bills; replace it with the
  certified figure if they differ. It takes no view on whether GST belongs in the cost.
- Interest runs from the due dates you record. Rule 42(2) runs it from the date in the assessment
  order; the officer's figure decides.
- For work begun before 21 November 2025, the periods before that date fell under the repealed BOCW
  Cess Act 1996 and 1998 Rules (interest was 2% a month). The tool marks such work but works everything
  at the current figures.
- Due dates for later years of a multi-year project are typed by you; the central rules do not state
  them plainly.
- The days of building work for registration are what you type; this tool keeps no attendance.
- Not legal advice.

## Licence

MIT. See `LICENSE`.
