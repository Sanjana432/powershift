const field = (id) => document.getElementById(id);
const form = field('controls');
const run = form.querySelector('button');
const status = field('status');
const money = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 5 });
const number = new Intl.NumberFormat('en-US');
const energy = (value) => number.format(value) + ' Wh';

function make(tag, text, role) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (role) node.className = role;
  return node;
}

function draw(report) {
  const canvas = field('battery');
  const context = canvas.getContext('2d');
  const { width, height } = canvas;
  const left = 70, right = width - 24, top = 17, bottom = height - 36;
  const x = (index) => left + index / report.steps.length * (right - left);
  const y = (stored) => bottom - stored / report.capacityWh * (bottom - top);
  context.clearRect(0, 0, width, height);
  context.font = '14px system-ui';
  context.fillStyle = '#384f58';
  context.strokeStyle = '#d7e3e5';
  context.lineWidth = 1;
  for (let index = 0; index <= 4; index++) {
    const stored = report.capacityWh * index / 4;
    const line = y(stored);
    context.beginPath();
    context.moveTo(left, line);
    context.lineTo(right, line);
    context.stroke();
    context.fillText(energy(stored), 6, line + 5);
  }
  const levels = [report.initialAndFinalWh, ...report.steps.map(({ toWh }) => toWh)];
  context.beginPath();
  levels.forEach((stored, index) => {
    if (index === 0) context.moveTo(x(index), y(stored));
    else context.lineTo(x(index), y(stored));
  });
  context.lineWidth = 3;
  context.strokeStyle = '#186267';
  context.stroke();
  for (const [index, step] of report.steps.entries()) {
    if (index % 2 === 0) context.fillText(step.label, x(index) - 12, height - 12);
  }
  context.fillText('24:00', right - 24, height - 12);
  canvas.setAttribute('aria-label', 'Stored energy starts and ends at ' + energy(report.initialAndFinalWh) +
    '. Capacity is ' + energy(report.capacityWh) + '. Exact values are in the interval schedule.');
}

function render(report) {
  const values = { 'Without storage': report.baselineMilliCents, 'Optimized import': report.optimizedMilliCents, Savings: report.savingsMilliCents };
  field('summary').replaceChildren(...Object.entries(values).map(([label, amount]) => {
    const item = make('article');
    item.append(make('span', label), make('strong', money.format(amount / 100000)));
    return item;
  }));
  field('chart-note').textContent = energy(report.initialAndFinalWh) + ' at both endpoints · ' +
    energy(report.lossWh) + ' conversion loss · ' + report.efficiencyPercent + '% efficiency per direction.';
  field('steps').replaceChildren(...report.steps.map((step) => {
    const row = make('tr', undefined, step.chargeGridWh ? 'charge' : step.dischargeLoadWh ? 'discharge' : '');
    const time = make('th', step.label);
    time.scope = 'row';
    row.append(time, make('td', step.rateCentsPerKwh + '¢ / kWh'), make('td', energy(step.loadWh)),
      make('td', energy(step.chargeGridWh)), make('td', energy(step.dischargeLoadWh)),
      make('td', energy(step.gridWh)), make('td', energy(step.toWh)));
    return row;
  }));
  const reconciled = report.gridWh === report.loadWh + report.lossWh;
  status.dataset.error = String(!reconciled);
  status.textContent = reconciled ? 'Energy reconciles. Grid import equals load plus conversion losses.' : 'Energy flows do not reconcile.';
  field('report').hidden = false;
  draw(report);
}

async function load() {
  run.disabled = true;
  status.dataset.error = 'false';
  status.textContent = 'Optimizing the schedule…';
  const query = new URLSearchParams({ tariff: field('tariff').value, capacity: field('capacity').value,
    efficiency: field('efficiency').value });
  try {
    const response = await fetch('/api/plan?' + query);
    const report = await response.json();
    if (!response.ok) throw new Error(report.error || 'Unable to compute a plan.');
    render(report);
  } catch (error) {
    status.dataset.error = 'true';
    status.textContent = error.message;
  } finally {
    run.disabled = false;
  }
}

form.addEventListener('submit', (event) => { event.preventDefault(); load(); });
load();
