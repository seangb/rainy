// Running rainfall total through the year, one line per year, up to today's
// date. The current year is drawn in black on top of the others.
withChartData((yearProgressTotals, ctx) => {
  const currentYear = new Date().getFullYear();

  // Buttons to switch between all years and the last 10
  const canvas = document.getElementById('chart');
  const buttonsContainer = document.createElement('div');
  buttonsContainer.id = 'chart-buttons';
  buttonsContainer.style.marginBottom = '10px';
  buttonsContainer.style.textAlign = 'center';
  canvas.parentNode.insertBefore(buttonsContainer, canvas);

  const filterButton = document.createElement('button');
  filterButton.textContent = 'Show Last 10 Years';
  filterButton.style.marginRight = '10px';
  filterButton.style.padding = '5px 10px';
  filterButton.style.cursor = 'pointer';

  const resetButton = document.createElement('button');
  resetButton.textContent = 'Show All Years';
  resetButton.style.padding = '5px 10px';
  resetButton.style.cursor = 'pointer';

  buttonsContainer.appendChild(filterButton);
  buttonsContainer.appendChild(resetButton);

  // A distinct color for each year; black for the current year
  function getColor(index, isCurrent) {
    if (isCurrent) return 'rgba(0, 0, 0, 1)';
    const hue = (index * 60) % 360;
    return `hsl(${hue}, 70%, 50%)`;
  }

  let chart;
  function createChart(years) {
    const allPeriods = new Set();
    years.forEach(yearData => {
      yearData.Totals.forEach(item => allPeriods.add(item.Period));
    });
    const labels = Array.from(allPeriods).sort();

    let datasets = years.map((yearData, idx) => ({
      label: yearData.Year,
      data: yearData.Totals.map(item => item.TotalMM),
      borderColor: getColor(idx, yearData.Year === currentYear),
      borderWidth: yearData.Year === currentYear ? 4 : 3,
      backgroundColor: 'rgba(255, 255, 255, 0.0)',
      fill: true,
      tension: 0.4, // Smooth the line
      pointRadius: 0, // No circles for data points
      pointHoverRadius: 6,
      pointHitRadius: 12,
    }));

    // Draw the current year last so it appears on top
    datasets = datasets.sort((a, b) => (a.label === currentYear ? 1 : b.label === currentYear ? -1 : 0));

    if (chart) {
      chart.destroy();
    }
    chart = new Chart(ctx, {
      type: 'line',
      data: {
        labels: labels,
        datasets: datasets,
      },
      options: {
        responsive: true,
        interaction: {
          mode: 'nearest',
          intersect: false,
        },
        hover: {
          mode: 'nearest',
          intersect: false,
        },
        plugins: {
          title: {
            display: true,
            text: 'Year Progress Chart'
          },
          tooltip: {
            enabled: true,
            mode: 'nearest',
            intersect: false,
            padding: 10,
            displayColors: false,
            callbacks: {
              title: (items) => items.length ? `Period: ${items[0].label}` : '',
              label: (item) => `${item.dataset.label}: ${item.formattedValue} mm`,
            },
          }
        },
        scales: {
          y: {
            beginAtZero: true
          }
        }
      }
    });
  }

  createChart(yearProgressTotals);

  filterButton.addEventListener('click', () => {
    const firstYear = currentYear - 9; // last 10 years inclusive
    createChart(yearProgressTotals.filter(yearData => yearData.Year >= firstYear));
    filterButton.disabled = true;
    resetButton.disabled = false;
  });

  resetButton.addEventListener('click', () => {
    createChart(yearProgressTotals);
    filterButton.disabled = false;
    resetButton.disabled = true;
  });

  resetButton.disabled = true;
});
