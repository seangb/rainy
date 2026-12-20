// Every month, quarter or half-year ranked by total rainfall, with the current
// period and recent periods highlighted and a selector to show a single
// calendar period (e.g. only Junes). Used by /monthcomp/, /quartercomp/ and
// /halfyearcomp/; the script tag's data-period attribute picks which.

const COMPARISON_SETTINGS = {
  month: {
    perYear: 12,
    label: i => String(i + 1).padStart(2, '0'), // "2024-06"
    optionText: i => ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun',
                      'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][i],
    allText: 'All Months',
    recentCount: 12,
    recentColor: '#DE3163',
    title: 'Monthly Totals Comparison'
  },
  quarter: {
    perYear: 4,
    label: i => `Q${i + 1}`, // "2024-Q3"
    optionText: i => `Q${i + 1}`,
    allText: 'All Quarters',
    recentCount: 4,
    recentColor: 'red',
    title: 'Quarterly Totals Comparison'
  },
  halfyear: {
    perYear: 2,
    label: i => `H${i + 1}`, // "2024-H2"
    optionText: i => `H${i + 1}`,
    allText: 'All Half-Years',
    recentCount: 4,
    recentColor: 'red',
    title: 'Half-Year Totals Comparison'
  }
};

// document.currentScript is only set while the script itself is running, so
// read the setting now rather than inside the callback.
const comparisonPeriod = document.currentScript.dataset.period;

withChartData((periodTotals, ctx) => {
  const settings = COMPARISON_SETTINGS[comparisonPeriod];
  if (!settings) {
    console.error(`Unknown comparison period "${comparisonPeriod}"`);
    return;
  }
  const monthsPerPeriod = 12 / settings.perYear;

  // Labels for the current period and the recent ones before it, e.g. "2026-Q4"
  const now = new Date();
  const periodLabel = d =>
    `${d.getFullYear()}-${settings.label(Math.floor(d.getMonth() / monthsPerPeriod))}`;
  const currentPeriod = periodLabel(now);
  const recentPeriods = new Set();
  for (let i = 0; i < settings.recentCount; i++) {
    recentPeriods.add(periodLabel(new Date(now.getFullYear(), now.getMonth() - i * monthsPerPeriod, 1)));
  }

  const barColor = label => {
    if (label === currentPeriod) return '#FFD600';
    if (recentPeriods.has(label)) return settings.recentColor;
    return '#3a6ea5';
  };

  let chart;
  function renderChart(totals) {
    const labels = totals.map(item => item.Period);
    if (chart) {
      chart.destroy();
    }
    chart = new Chart(ctx, {
      type: 'bar',
      data: {
        labels: labels,
        datasets: [
          {
            label: 'Total',
            data: totals.map(item => item.TotalMM),
            backgroundColor: labels.map(barColor),
            borderWidth: 1,
            // Draw periods with no rain (0mm) as a short stub instead of
            // nothing, so they are visible and can be hovered
            minBarLength: 3
          }
        ]
      },
      options: {
        responsive: true,
        plugins: {
          legend: { position: 'top' },
          title: { display: true, text: settings.title }
        }
      }
    });
  }

  // Selector to show only one calendar period, e.g. only Q3s. The part after
  // "YYYY-" identifies the calendar period.
  const calendarPeriod = item => item.Period.slice(5);
  const options = [{ value: '', text: settings.allText }];
  for (let i = 0; i < settings.perYear; i++) {
    options.push({ value: settings.label(i), text: settings.optionText(i) });
  }
  const selector = addChartSelector(`${comparisonPeriod}-filter`, options);
  selector.addEventListener('change', () => {
    const selected = selector.value;
    renderChart(selected ? periodTotals.filter(item => calendarPeriod(item) === selected) : periodTotals);
  });

  renderChart(periodTotals);
});
