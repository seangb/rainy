// Every year ranked by total rainfall, with the current year highlighted.
withChartData((yearTotals, ctx) => {
  const currentYear = String(new Date().getFullYear());
  const labels = yearTotals.map(item => item.Period);

  new Chart(ctx, {
    type: 'bar',
    data: {
      labels: labels,
      datasets: [
        {
          label: 'Total',
          data: yearTotals.map(item => item.TotalMM),
          backgroundColor: labels.map(label => label === currentYear ? 'red' : '#3a6ea5'),
          borderWidth: 1
        }
      ]
    },
    options: {
      responsive: true,
      plugins: {
        legend: { position: 'top' },
        title: { display: true, text: 'Yearly Totals Comparison' }
      }
    }
  });
});
