const state = {
  currentRunId: null,
  runs: [],
  anomaliesCache: [],
  resolveItemId: null,
  stagingSource: 'trans',
  stagingOffset: 0,
  stagingLimit: 100,
};

async function api(path, opts = {}) {
  const res = await fetch(path, opts);
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function $(sel) { return document.querySelector(sel); }
function $all(sel) { return document.querySelectorAll(sel); }

function showView(name) {
  $all('.view').forEach(v => v.classList.remove('active'));
  $all('.nav-btn').forEach(b => b.classList.remove('active'));
  const view = document.getElementById('view-' + name);
  const btn = document.querySelector(`[data-view="${name}"]`);
  if (view) view.classList.add('active');
  if (btn) btn.classList.add('active');

  if (name === 'dashboard') loadDashboard();
  if (name === 'history') loadHistory();
  if (name === 'anomalies') loadAnomalies();
  if (name === 'cheques') loadEvents();
  if (name === 'open-items') loadOpenItems();
  if (name === 'parametros') loadParametros();
  if (name === 'datos') { loadDataDays(); loadStagingRecords(); }
}

function fmtMoney(v) {
  if (v == null) return '—';
  const n = parseFloat(v);
  if (isNaN(n)) return v;
  return n.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

function severityBadge(sev) {
  return `<span class="badge ${sev}">${sev}</span>`;
}

async function loadRuns() {
  state.runs = await api('/api/runs');
  const sel = $('#run-select');
  sel.innerHTML = state.runs.map(r =>
    `<option value="${r.id}">${r.fecha_str} (ID ${r.id})</option>`
  ).join('');
  if (state.runs.length && !state.currentRunId) {
    state.currentRunId = state.runs[0].id;
  }
  if (state.currentRunId) sel.value = state.currentRunId;
}

async function loadDashboard() {
  if (!state.currentRunId) {
    $('#kpi-grid').innerHTML = '<p class="muted">No hay corridas. Ejecuta una conciliacion.</p>';
    return;
  }
  const run = await api(`/api/runs/${state.currentRunId}`);
  $('#dashboard-run-label').textContent = `Run #${run.id} — ${run.fecha_str}`;

  const banner = $('#brecha-banner');
  banner.classList.remove('hidden', 'ok', 'bad');
  if (run.brecha_ok) {
    banner.classList.add('ok');
    banner.textContent = 'Cuadre OK — brecha dentro de tolerancia';
  } else {
    banner.classList.add('bad');
    banner.textContent = `Brecha: ${fmtMoney(run.brecha)} USD — requiere revision`;
  }

  const t = run.totals;
  $('#kpi-grid').innerHTML = `
    <div class="kpi"><div class="label">Cargos trans</div><div class="value">${fmtMoney(t.total_cargos_trans)}</div></div>
    <div class="kpi"><div class="label">Abonos rechazo</div><div class="value">${fmtMoney(t.total_abonos_rechazo)}</div></div>
    <div class="kpi"><div class="label">Saldo vivo</div><div class="value">${fmtMoney(t.saldo_vivo_contable)}</div></div>
    <div class="kpi"><div class="label">Ckscan total</div><div class="value">${fmtMoney(t.total_ckscan_registrado)}</div></div>
    <div class="kpi"><div class="label">SICOM aceptado</div><div class="value">${fmtMoney(t.total_sicom_aceptado)}</div></div>
    <div class="kpi"><div class="label">Brecha</div><div class="value">${fmtMoney(t.brecha)}</div></div>
    <div class="kpi"><div class="label">Anomalias</div><div class="value">${run.anomaly_count}</div></div>
  `;

  const counts = run.anomaly_counts || {};
  const sevs = ['Critica', 'Alta', 'Media', 'Baja'];
  $('#severity-counts').innerHTML = sevs.map(s =>
    `<div class="sev-chip ${s}">${s}: ${counts[s] || 0}</div>`
  ).join('') || '<p class="muted">Sin anomalias</p>';
}

async function loadHistory() {
  const runs = await api('/api/runs');
  $('#history-body').innerHTML = runs.map(r => `
    <tr>
      <td>${r.id}</td>
      <td>${r.fecha_str}</td>
      <td>${fmtMoney(r.totals.total_cargos_trans)}</td>
      <td>${fmtMoney(r.totals.saldo_vivo_contable)}</td>
      <td>${fmtMoney(r.brecha)} ${r.brecha_ok ? '✓' : '⚠'}</td>
      <td>${r.anomaly_count}</td>
      <td>${r.created_at || '—'}</td>
      <td><button class="btn small secondary" onclick="selectRun(${r.id})">Ver</button></td>
    </tr>
  `).join('') || '<tr><td colspan="8" class="muted">Sin corridas</td></tr>';
}

window.selectRun = function(id) {
  state.currentRunId = id;
  $('#run-select').value = id;
  showView('dashboard');
};

async function loadAnomalies() {
  if (!state.currentRunId) return;
  const q = $('#filter-anomaly-q').value;
  const sev = $('#filter-anomaly-severity').value;
  let url = `/api/runs/${state.currentRunId}/anomalies?`;
  if (sev) url += `severity=${encodeURIComponent(sev)}&`;
  if (q) url += `q=${encodeURIComponent(q)}`;
  state.anomaliesCache = await api(url);
  $('#anomalies-body').innerHTML = state.anomaliesCache.map(a => `
    <tr>
      <td>${severityBadge(a.Severity || a.severity)}</td>
      <td><code>${a.Code || a.code}</code></td>
      <td>${esc(a.Message || a.message)}</td>
      <td><small>${esc(a.EntityID || a.entity_id)}</small></td>
      <td>${a.EntityType || a.entity_type}</td>
    </tr>
  `).join('') || '<tr><td colspan="5" class="muted">Sin anomalias</td></tr>';
}

async function loadEvents() {
  if (!state.currentRunId) return;
  const q = $('#filter-event-q').value;
  const lc = $('#filter-event-lifecycle').value;
  let url = `/api/runs/${state.currentRunId}/events?`;
  if (q) url += `q=${encodeURIComponent(q)}&`;
  if (lc) url += `lifecycle=${encodeURIComponent(lc)}`;
  const events = await api(url);
  $('#events-body').innerHTML = events.map(e => `
    <tr>
      <td>${e.num_cheque}</td>
      <td>${esc(e.cuenta_receptor)}</td>
      <td>${fmtMoney(e.monto)}</td>
      <td>${e.estado_ck}</td>
      <td>${e.lifecycle}</td>
      <td>${e.niu || '—'}</td>
      <td>${e.sicom_estado || '—'}</td>
      <td>${e.trans_cargo ? '✓' : '—'} / ${e.trans_rechazo ? 'R' : '—'}</td>
      <td>${e.anomaly_count || 0}</td>
    </tr>
  `).join('') || '<tr><td colspan="9" class="muted">Sin cheques</td></tr>';
}

async function loadOpenItems() {
  const items = await api('/api/open-items');
  $('#open-items-body').innerHTML = items.map(it => `
    <tr>
      <td>${it.ID || it.id}</td>
      <td>${it.FechaOp ? new Date(it.FechaOp).toISOString().slice(0,10) : (it.fecha_op || '—')}</td>
      <td><code>${it.Codigo || it.codigo}</code></td>
      <td><small>${esc(it.EntityID || it.entity_id)}</small></td>
      <td>${fmtMoney(String(it.Monto || it.monto))}</td>
      <td>${esc(it.Descripcion || it.descripcion)}</td>
      <td><button class="btn small primary" onclick="openResolveModal(${it.ID || it.id}, '${escAttr(it.Descripcion || it.descripcion)}')">Resolver</button></td>
    </tr>
  `).join('') || '<tr><td colspan="7" class="muted">Sin saldos abiertos</td></tr>';
}

function esc(s) {
  if (!s) return '';
  const d = document.createElement('div');
  d.textContent = s;
  return d.innerHTML;
}

function escAttr(s) {
  return (s || '').replace(/'/g, "\\'").replace(/"/g, '&quot;');
}

window.openResolveModal = function(id, desc) {
  state.resolveItemId = id;
  $('#modal-desc').textContent = desc;
  $('#resolve-nota').value = '';
  $('#modal').classList.remove('hidden');
};

async function confirmResolve() {
  const nota = $('#resolve-nota').value.trim();
  if (!nota) return;
  await api(`/api/open-items/${state.resolveItemId}/resolve`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ nota }),
  });
  $('#modal').classList.add('hidden');
  loadOpenItems();
}

function exportAnomaliesCSV() {
  if (!state.anomaliesCache.length) return;
  const rows = [['severity','code','message','entity_id','entity_type']];
  state.anomaliesCache.forEach(a => {
    rows.push([
      a.Severity || a.severity,
      a.Code || a.code,
      a.Message || a.message,
      a.EntityID || a.entity_id,
      a.EntityType || a.entity_type,
    ]);
  });
  const csv = rows.map(r => r.map(c => `"${String(c||'').replace(/"/g,'""')}"`).join(',')).join('\n');
  const blob = new Blob([csv], { type: 'text/csv' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = `anomalias_run_${state.currentRunId}.csv`;
  a.click();
}

async function loadParametros() {
  const data = await api('/api/parametros');
  const p = data.parametros;
  $('#param-cuenta-comp').value = p.cuentas.compensacion;
  $('#param-cuenta-rech').value = p.cuentas.rechazos;
  $('#param-tipos-comp').value = (p.reglas_trans.compensacion.tipos_movimiento || []).join(',');
  $('#param-codigos-comp').value = (p.reglas_trans.compensacion.codigos_transaccion || []).join(',');
  $('#param-tipos-rech').value = (p.reglas_trans.rechazos.tipos_movimiento || []).join(',');
  $('#param-codigos-rech').value = (p.reglas_trans.rechazos.codigos_transaccion || []).join(',');
  $('#param-tolerancia').value = p.tolerancia_monto;
  $('#param-liq-default').value = (p.liquidacion && p.liquidacion.dias_habiles_post_efectivo) || 1;
  $('#param-liq-agencias').value = formatAgenciasLiquidacion(p.liquidacion && p.liquidacion.agencias);
}

function formatAgenciasLiquidacion(agencias) {
  if (!agencias) return '';
  return Object.entries(agencias).map(([k, v]) => {
    const nota = v.nota ? ',' + v.nota : '';
    return `${k},${v.dias_habiles_post_efectivo || 1}${nota}`;
  }).join('\n');
}

function parseAgenciasLiquidacion(text) {
  const out = {};
  if (!text || !text.trim()) return out;
  for (const line of text.split('\n')) {
    const parts = line.split(',').map(s => s.trim()).filter(Boolean);
    if (parts.length < 2) continue;
    const agencia = parts[0];
    const dias = parseInt(parts[1], 10);
    if (isNaN(dias) || dias < 1) continue;
    out[agencia] = {
      dias_habiles_post_efectivo: dias,
      nota: parts.slice(2).join(',').trim(),
    };
  }
  return out;
}

function parseIntList(str) {
  if (!str || !str.trim()) return [];
  return str.split(',').map(s => parseInt(s.trim(), 10)).filter(n => !isNaN(n));
}

function parseStrList(str) {
  if (!str || !str.trim()) return [];
  return str.split(',').map(s => s.trim().toUpperCase()).filter(Boolean);
}

function buildParametrosPayload() {
  return {
    cuentas: {
      compensacion: $('#param-cuenta-comp').value.trim(),
      rechazos: $('#param-cuenta-rech').value.trim(),
    },
    reglas_trans: {
      compensacion: {
        tipos_movimiento: parseIntList($('#param-tipos-comp').value),
        codigos_transaccion: parseStrList($('#param-codigos-comp').value),
      },
      rechazos: {
        tipos_movimiento: parseIntList($('#param-tipos-rech').value),
        codigos_transaccion: parseStrList($('#param-codigos-rech').value),
      },
    },
    tolerancia_monto: parseFloat($('#param-tolerancia').value) || 0.01,
    liquidacion: {
      dias_habiles_post_efectivo: parseInt($('#param-liq-default').value, 10) || 1,
      agencias: parseAgenciasLiquidacion($('#param-liq-agencias').value),
    },
  };
}

async function saveParametros(e) {
  e.preventDefault();
  const status = $('#parametros-status');
  status.className = 'status-msg';
  status.textContent = 'Guardando...';
  try {
    const payload = buildParametrosPayload();
    const result = await api('/api/parametros', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    status.classList.add('ok');
    status.textContent = result.message || 'Parametros guardados';
  } catch (err) {
    status.classList.add('err');
    status.textContent = err.message;
  }
}

async function restoreParamDefaults() {
  const data = await api('/api/parametros/defaults');
  const p = data.parametros;
  $('#param-cuenta-comp').value = p.cuentas.compensacion;
  $('#param-cuenta-rech').value = p.cuentas.rechazos;
  $('#param-tipos-comp').value = (p.reglas_trans.compensacion.tipos_movimiento || []).join(',');
  $('#param-codigos-comp').value = (p.reglas_trans.compensacion.codigos_transaccion || []).join(',');
  $('#param-tipos-rech').value = (p.reglas_trans.rechazos.tipos_movimiento || []).join(',');
  $('#param-codigos-rech').value = (p.reglas_trans.rechazos.codigos_transaccion || []).join(',');
  $('#param-tolerancia').value = p.tolerancia_monto;
  $('#param-liq-default').value = (p.liquidacion && p.liquidacion.dias_habiles_post_efectivo) || 1;
  $('#param-liq-agencias').value = formatAgenciasLiquidacion(p.liquidacion && p.liquidacion.agencias);
  $('#parametros-status').textContent = 'Valores restaurados en formulario (pulse Guardar para persistir)';
  $('#parametros-status').className = 'status-msg';
}

async function loadDataDays() {
  const from = $('#range-from').value.trim();
  const to = $('#range-to').value.trim();
  let url = '/api/data/days';
  const params = new URLSearchParams();
  if (from) params.set('from', from);
  if (to) params.set('to', to);
  if (params.toString()) url += '?' + params.toString();

  const data = await api(url);
  const days = data.days || [];
  const summary = data.summary || {};

  $('#staging-summary').innerHTML = `
    <div class="kpi"><div class="label">Dias</div><div class="value">${summary.total_days || 0}</div></div>
    <div class="kpi"><div class="label">Completos</div><div class="value">${summary.complete_days || 0}</div></div>
    <div class="kpi"><div class="label">Filas TRANS</div><div class="value">${summary.trans_rows || 0}</div></div>
    <div class="kpi"><div class="label">Filas CKSCAN</div><div class="value">${summary.ckscan_rows || 0}</div></div>
    <div class="kpi"><div class="label">Filas SICOM</div><div class="value">${summary.sicom_rows || 0}</div></div>
    <div class="kpi"><div class="label">Rango cargado</div><div class="value" style="font-size:0.95rem">${summary.min_date && summary.max_date ? summary.min_date + ' — ' + summary.max_date : '—'}</div></div>
  `;

  $('#data-days-body').innerHTML = days.map(d => `
    <tr>
      <td><input type="checkbox" class="staging-row-cb" value="${d.fecha_op}"></td>
      <td><button type="button" class="fecha-link" onclick="viewStagingDay('${d.fecha_op}')">${d.fecha_op}</button></td>
      <td>${d.trans_rows || 0} ${d.trans_file ? `<small>(${esc(d.trans_file)})</small>` : ''}</td>
      <td>${d.ckscan_rows || 0} ${d.ckscan_file ? `<small>(${esc(d.ckscan_file)})</small>` : ''}</td>
      <td>${d.sicom_rows || 0} ${d.sicom_file ? `<small>(${esc(d.sicom_file)})</small>` : ''}</td>
      <td>${d.complete ? '<span class="badge Alta">Si</span>' : '<span class="badge Media">No</span>'}</td>
      <td>${esc(d.nota || '')}</td>
      <td class="actions-cell">
        ${d.complete ? `<button class="btn small primary" onclick="reconcileFromDB('${d.fecha_op}')">Conciliar</button>` : ''}
        <button class="btn small secondary" onclick="deleteDataDay('${d.fecha_op}')">Eliminar</button>
      </td>
    </tr>
  `).join('') || '<tr><td colspan="8" class="muted">Sin datos en almacen</td></tr>';

  $('#staging-select-all').checked = false;
}

const STAGING_COLUMNS = {
  trans: [
    ['fecha_op', 'Fecha'], ['row_num', 'Fila'], ['lote', 'Lote'], ['agencia', 'Agencia'],
    ['cuenta_contable', 'Cuenta'], ['cod_trans', 'Cod'], ['descripcion', 'Descripcion'],
    ['monto', 'Monto'], ['tipo_mov', 'Tipo'], ['num_cheque', 'Cheque'],
  ],
  ckscan: [
    ['fecha_op', 'Fecha'], ['row_num', 'Fila'], ['cuenta_receptor', 'Cuenta'],
    ['num_cheque', 'Cheque'], ['monto', 'Monto'], ['estado', 'Estado'], ['bic', 'BIC'], ['niu', 'NIU'],
  ],
  sicom: [
    ['fecha_op', 'Fecha'], ['row_num', 'Fila'], ['secuencia', 'Secuencia'],
    ['cuenta_receptor', 'Cuenta'], ['receptor', 'BIC'], ['monto', 'Monto'],
    ['estado', 'Estado'], ['fecha_efectiva', 'Fecha eff.'],
  ],
};

function recordsQueryParams() {
  const params = new URLSearchParams();
  params.set('source', state.stagingSource);
  params.set('limit', String(state.stagingLimit));
  params.set('offset', String(state.stagingOffset));
  const fecha = $('#records-fecha').value.trim();
  const q = $('#records-q').value.trim();
  const from = $('#range-from').value.trim();
  const to = $('#range-to').value.trim();
  if (fecha) params.set('fecha', fecha);
  if (q) params.set('q', q);
  if (!fecha && from) params.set('from', from);
  if (!fecha && to) params.set('to', to);
  return params;
}

async function loadStagingRecords() {
  const cols = STAGING_COLUMNS[state.stagingSource];
  $('#records-head').innerHTML = `<tr>${cols.map(([, label]) => `<th>${label}</th>`).join('')}</tr>`;

  try {
    const data = await api('/api/data/records?' + recordsQueryParams().toString());
    const rows = data.rows || [];
    $('#records-meta').textContent = `${data.total || 0} registros — mostrando ${data.offset + 1}-${data.offset + rows.length}`;
    $('#records-body').innerHTML = rows.map(row => `
      <tr>${cols.map(([key]) => `<td>${esc(row[key] ?? '')}</td>`).join('')}</tr>
    `).join('') || `<tr><td colspan="${cols.length}" class="muted">Sin registros para estos filtros</td></tr>`;
    $('#btn-records-prev').disabled = state.stagingOffset <= 0;
    $('#btn-records-next').disabled = data.offset + rows.length >= data.total;
  } catch (err) {
    $('#records-meta').textContent = 'Error: ' + err.message;
    $('#records-body').innerHTML = '';
  }
}

window.viewStagingDay = function(fecha) {
  $('#records-fecha').value = fecha;
  state.stagingOffset = 0;
  loadStagingRecords();
  document.getElementById('records-fecha')?.scrollIntoView({ behavior: 'smooth', block: 'center' });
};

function setStagingSource(source) {
  state.stagingSource = source;
  state.stagingOffset = 0;
  $all('.staging-tab').forEach(btn => {
    btn.classList.toggle('active', btn.dataset.source === source);
  });
  loadStagingRecords();
}

function getRangeInputs() {
  const from = $('#range-from').value.trim();
  const to = $('#range-to').value.trim();
  if (!from || !to) throw new Error('Indique fechas Desde y Hasta (YYYYMMDD)');
  if (from > to) throw new Error('Desde no puede ser mayor que Hasta');
  return { from, to };
}

function setStagingStatus(msg, ok) {
  const el = $('#staging-action-status');
  el.className = 'status-msg' + (ok ? ' ok' : ok === false ? ' err' : '');
  el.textContent = msg;
}

async function reconcileRange() {
  try {
    const { from, to } = getRangeInputs();
    if (!confirm(`Conciliar rango fusionado ${from} — ${to}? (una sola corrida)`)) return;
    setStagingStatus('Conciliando rango...', null);
    const result = await api('/api/reconcile/from-db/range', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ from, to }),
    });
    state.currentRunId = result.run_id;
    await loadRuns();
    const skipped = (result.days_skipped || []).length;
    setStagingStatus(
      `${result.message} — Run #${result.run_id}` + (skipped ? ` (${skipped} dias omitidos)` : ''),
      true
    );
    showView('dashboard');
  } catch (err) {
    setStagingStatus(err.message, false);
  }
}

async function deleteRange() {
  try {
    const { from, to } = getRangeInputs();
    if (!confirm(`Eliminar staging del rango ${from} — ${to}? Las corridas NO se borran.`)) return;
    const result = await api(`/api/data/days?from=${from}&to=${to}`, { method: 'DELETE' });
    setStagingStatus(result.message || 'Rango eliminado', true);
    loadDataDays();
    loadStagingRecords();
  } catch (err) {
    setStagingStatus(err.message, false);
  }
}

async function deleteSelectedDays() {
  const fechas = $all('.staging-row-cb:checked').map(cb => cb.value);
  if (!fechas.length) {
    setStagingStatus('Seleccione al menos un dia', false);
    return;
  }
  if (!confirm(`Eliminar ${fechas.length} dia(s) del almacen?`)) return;
  try {
    const result = await api('/api/data/days/delete', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ fechas }),
    });
    setStagingStatus(result.message, true);
    loadDataDays();
    loadStagingRecords();
  } catch (err) {
    setStagingStatus(err.message, false);
  }
}

async function purgeStaging() {
  if (!confirm('Vaciar TODO el almacen temporal? Las corridas guardadas NO se eliminan.')) return;
  if (!confirm('Confirme de nuevo: se borraran todos los CSV cargados.')) return;
  try {
    const result = await api('/api/data/staging', { method: 'DELETE' });
    setStagingStatus(result.message, true);
    loadDataDays();
    loadStagingRecords();
  } catch (err) {
    setStagingStatus(err.message, false);
  }
}

window.reconcileFromDB = async function(fecha) {
  if (!confirm(`Conciliar fecha ${fecha} desde el almacen?`)) return;
  try {
    const result = await api('/api/reconcile/from-db', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ date: fecha }),
    });
    state.currentRunId = result.run_id;
    await loadRuns();
    alert(result.message + ' — Run #' + result.run_id);
    showView('dashboard');
  } catch (err) {
    alert('Error: ' + err.message);
  }
};

window.deleteDataDay = async function(fecha) {
  if (!confirm(`Eliminar dia ${fecha} del almacen? (corridas no afectadas)`)) return;
  await api('/api/data/days/' + fecha, { method: 'DELETE' });
  loadDataDays();
};

async function submitImport(e) {
  e.preventDefault();
  const status = $('#import-status');
  status.className = 'status-msg';
  status.textContent = 'Importando...';

  const fd = new FormData();
  fd.append('date', $('#import-date').value);
  fd.append('nota', $('#import-nota').value);
  const trans = $('#import-trans').files[0];
  const ckscan = $('#import-ckscan').files[0];
  const sicom = $('#import-sicom').files[0];
  if (!trans && !ckscan && !sicom) {
    status.classList.add('err');
    status.textContent = 'Selecciona al menos un archivo';
    return;
  }
  if (trans) fd.append('trans', trans);
  if (ckscan) fd.append('ckscan', ckscan);
  if (sicom) fd.append('sicom', sicom);

  try {
    const result = await api('/api/data/import', { method: 'POST', body: fd });
    status.classList.add('ok');
    const rows = (result.results || []).map(r => `${r.source}: ${r.rows} filas`).join(', ');
    status.textContent = result.message + ' — ' + rows;
    loadDataDays();
    loadStagingRecords();
  } catch (err) {
    status.classList.add('err');
    status.textContent = err.message;
  }
}

async function submitReconcile(e) {
  e.preventDefault();
  const status = $('#reconcile-status');
  status.className = 'status-msg';
  status.textContent = 'Procesando...';

  const fd = new FormData();
  fd.append('date', $('#reconcile-date').value);
  fd.append('trans', $('#file-trans').files[0]);
  fd.append('ckscan', $('#file-ckscan').files[0]);
  fd.append('sicom', $('#file-sicom').files[0]);

  try {
    const result = await api('/api/reconcile', { method: 'POST', body: fd });
    status.classList.add('ok');
    status.textContent = result.message;
    state.currentRunId = result.run_id;
    await loadRuns();
    setTimeout(() => showView('dashboard'), 800);
  } catch (err) {
    status.classList.add('err');
    status.textContent = err.message;
  }
}

function init() {
  $all('.nav-btn').forEach(btn => {
    btn.addEventListener('click', () => showView(btn.dataset.view));
  });

  $('#run-select').addEventListener('change', e => {
    state.currentRunId = parseInt(e.target.value, 10);
    if (document.getElementById('view-dashboard').classList.contains('active')) loadDashboard();
  });

  $('#reconcile-form').addEventListener('submit', submitReconcile);
  $('#btn-filter-anomalies').addEventListener('click', loadAnomalies);
  $('#btn-filter-events').addEventListener('click', loadEvents);
  $('#btn-export-anomalies').addEventListener('click', exportAnomaliesCSV);
  $('#btn-modal-cancel').addEventListener('click', () => $('#modal').classList.add('hidden'));
  $('#btn-modal-confirm').addEventListener('click', confirmResolve);
  $('#parametros-form').addEventListener('submit', saveParametros);
  $('#btn-param-defaults').addEventListener('click', restoreParamDefaults);
  $('#import-form').addEventListener('submit', submitImport);
  $('#btn-reconcile-range').addEventListener('click', reconcileRange);
  $('#btn-delete-range').addEventListener('click', deleteRange);
  $('#btn-filter-range').addEventListener('click', () => { loadDataDays(); loadStagingRecords(); });
  $('#btn-delete-selected').addEventListener('click', deleteSelectedDays);
  $('#btn-purge-staging').addEventListener('click', purgeStaging);
  $('#staging-select-all').addEventListener('change', e => {
    $all('.staging-row-cb').forEach(cb => { cb.checked = e.target.checked; });
  });
  $all('.staging-tab').forEach(btn => {
    btn.addEventListener('click', () => setStagingSource(btn.dataset.source));
  });
  $('#btn-records-filter').addEventListener('click', () => {
    state.stagingOffset = 0;
    loadStagingRecords();
  });
  $('#records-q').addEventListener('keydown', e => {
    if (e.key === 'Enter') { state.stagingOffset = 0; loadStagingRecords(); }
  });
  $('#btn-records-prev').addEventListener('click', () => {
    state.stagingOffset = Math.max(0, state.stagingOffset - state.stagingLimit);
    loadStagingRecords();
  });
  $('#btn-records-next').addEventListener('click', () => {
    state.stagingOffset += state.stagingLimit;
    loadStagingRecords();
  });

  loadRuns().then(() => {
    if (state.currentRunId) loadDashboard();
  }).catch(err => {
    console.error(err);
    $('#kpi-grid').innerHTML = `<p class="muted">Error cargando datos: ${esc(err.message)}</p>`;
  });
}

init();
