// Shared setup for every chart page. The page layout renders the chart's data
// as JSON into <pre id="chart-data"> and provides <canvas id="chart">.

// Calls render(data, ctx) once the page has loaded, with the parsed chart data
// and the canvas's 2D context. Logs an error and skips rendering if anything
// the chart needs is missing.
function withChartData(render) {
  document.addEventListener('DOMContentLoaded', () => {
    if (typeof Chart === 'undefined') {
      console.error('Chart.js is not loaded.');
      return;
    }
    const canvas = document.getElementById('chart');
    const pre = document.getElementById('chart-data');
    if (!canvas || !pre) {
      console.error('Page is missing the #chart canvas or #chart-data element.');
      return;
    }
    const ctx = canvas.getContext('2d');
    if (!ctx) {
      console.error('Could not get the canvas 2D context.');
      return;
    }
    let data;
    try {
      data = JSON.parse(pre.textContent);
    } catch (e) {
      console.error('Failed to parse chart data:', e);
      return;
    }
    render(data, ctx);
  });
}

// Inserts a <select> before the chart canvas and returns it.
function addChartSelector(id, options) {
  const selector = document.createElement('select');
  selector.id = id;
  for (const { value, text } of options) {
    const option = document.createElement('option');
    option.value = value;
    option.textContent = text;
    selector.appendChild(option);
  }
  const canvas = document.getElementById('chart');
  canvas.parentNode.insertBefore(selector, canvas);
  return selector;
}

// Marks the nav link for the current page.
document.addEventListener('DOMContentLoaded', () => {
  for (const link of document.querySelectorAll('nav a')) {
    if (link.getAttribute('href') === window.location.pathname) {
      link.setAttribute('aria-current', 'page');
    }
  }
});
