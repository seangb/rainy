# Rainy

A small web app for exploring daily rainfall records: yearly totals, how this
year is tracking against previous years, and monthly, quarterly and half-yearly
averages and rankings. It also has a script that finds the longest dry spells.

## Running the web app

You need Go 1.23 or later.

Run the server **from the repository root**. It loads `rainfall_data.json` and
the page templates in `html/` from the current directory.

```sh
go run .
```

Then open <http://localhost:6655>.

| Flag    | Default        | Description                                |
| ------- | -------------- | ------------------------------------------ |
| `-addr` | `0.0.0.0:6655` | Address to listen on                       |
| `-dir`  | `.`            | Directory containing the `html/` folder that `/html/` static files are served from |

For example, to listen only on this machine: `go run . -addr 127.0.0.1:6655`.

The default address listens on all network interfaces, so other devices on
your network can open the app.

The charts load Chart.js from a public CDN, so the browser needs internet
access.

### Pages

| Path              | Shows                                                       |
| ----------------- | ----------------------------------------------------------- |
| `/`               | Total rainfall for each year                                |
| `/yearcomp/`      | Years ranked by total rainfall                              |
| `/yearprogress/`  | Running total through the year, compared across years       |
| `/monthly/`       | Average rainfall for each month vs. the most recent month   |
| `/monthcomp/`     | Every month ranked by total, filterable by calendar month   |
| `/quarterly/`     | Average for each quarter vs. the most recent quarter        |
| `/quartercomp/`   | Every quarter ranked by total                               |
| `/halfyear/`      | Average for each half-year vs. the most recent half-year    |
| `/halfyearcomp/`  | Every half-year ranked by total                             |

Averages include every complete period in the data, counting periods with no
rain as 0 mm. The current, unfinished period isn't included in the average; it's
shown as the comparison value instead.

## Data

All rainfall data is in `rainfall_data.json`. It's an object keyed by year, and
each year holds a list of the days it rained:

```json
{
  "2026": [
    { "date": "2026-01-20", "rainfall_mm": 7.0 },
    { "date": "2026-01-21", "rainfall_mm": 1.0 }
  ]
}
```

- Only `date` (`YYYY-MM-DD`) and `rainfall_mm` are used. Other fields in the
  file (`day`, `month`, `month_number`) are ignored.
- Days that aren't listed count as dry.
- Include a year with an empty list (`"2027": []`) for a year with no rain yet,
  so it still counts as 0 mm in the totals and averages.

The server reloads the file automatically when it changes, so you don't need
to restart it after adding records. If an edited file can't be parsed, the
server logs a warning and keeps serving the last good copy.

## Dry spells

`analyze_dry_periods.py` lists the 25 longest periods with no rain, the 10
longest in the past year, and some totals. It needs Python 3 and no extra
packages. Run it from the repository root:

```sh
python3 analyze_dry_periods.py         # any recorded rain ends a dry spell
python3 analyze_dry_periods.py -m l    # only days with 2 mm or more end a dry spell
```

The current dry spell is counted up to and including today.

## Tests

```sh
go test ./...
```
