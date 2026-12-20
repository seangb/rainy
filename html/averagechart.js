// Average rainfall for each period (month, quarter or half-year) compared with
// the total for its most recent occurrence. Used by /monthly/, /quarterly/ and
// /halfyear/.
withChartData((periods, ctx) => {
  new Chart(ctx, {
    type: 'bar',
    data: {
      labels: periods.map(item => item.Period),
      datasets: [
        {
          label: 'Average',
          data: periods.map(item => item.Average),
          borderWidth: 1
        },
        {
          label: 'Last Total',
          data: periods.map(item => item.LastTotal),
          borderWidth: 1
        }
      ]
    },
    options: {
      scales: {
        y: { beginAtZero: true }
      }
    }
  });
});
