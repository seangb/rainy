// Yearly totals, in year order.
withChartData((yearlyTotals, ctx) => {
  new Chart(ctx, {
    type: 'bar',
    data: {
      labels: yearlyTotals.map(item => item.Period),
      datasets: [{
        label: 'mm Totals',
        data: yearlyTotals.map(item => item.TotalMM),
        borderWidth: 1
      }]
    },
    options: {
      scales: {
        y: { beginAtZero: true }
      }
    }
  });
});
