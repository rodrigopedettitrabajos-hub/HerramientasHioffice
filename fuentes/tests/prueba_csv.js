// Prueba del paso "exportación de HiOffice -> CSV" (lo que después se importa en HiOffice).
// Uso (desde la carpeta fuentes, sin dependencias): node --test tests/prueba_csv.js
const test = require('node:test'), assert = require('node:assert'), fs = require('fs'), path = require('path');

// Toma las funciones tal cual están en la página, sin DOM.
const src = fs.readFileSync(path.join(__dirname, '..', 'src', 'page.template.html'), 'utf8');
const pick = name => { const i = src.indexOf('function ' + name + '('); assert.ok(i >= 0, 'falta ' + name); let d = 0, j = src.indexOf('{', i); for (; j < src.length; j++) { if (src[j] === '{') d++; else if (src[j] === '}' && !--d) break; } return src.slice(i, j + 1); };
const numTypes = src.match(/const NUM_TYPES = .*;/)[0];
const { hioTables, buildCsv, parseCsv } = new Function(numTypes + ['hioTables', 'csvNum', 'csvField', 'buildCsv', 'parseCsv'].map(pick).join('\n') + 'return { hioTables, buildCsv, parseCsv };')();

const exportacion = [{ data: [{ 0: '3', 1: 'Agua "con gas"', 2: '12.5' }, { 0: '7', 1: 'Pan; integral', 2: '3' }],
  columnTypes: ['STRING', 'STRING', 'FLOAT'], columnNames: ['Cód. Artículo', 'Descripción', 'Stock'], columnKeys: ['0', '1', '2'], index: 0 }];

test('pasa la exportación a CSV con ; y coma decimal', () => {
  const [t] = hioTables(exportacion);
  const cols = t.cols.map(c => ({ ...c, on: true, out: c.name }));
  const csv = buildCsv(t, cols, { sep: ';', dec: ',', header: true });
  assert.strictEqual(csv, 'Cód. Artículo;Descripción;Stock\r\n3;"Agua ""con gas""";12,5\r\n7;"Pan; integral";3\r\n');
});

test('respeta columnas quitadas, renombradas y reordenadas', () => {
  const [t] = hioTables(exportacion);
  const cols = [{ ...t.cols[2], on: true, out: 'Cantidad' }, { ...t.cols[1], on: false, out: 'x' }, { ...t.cols[0], on: true, out: 'Codigo' }];
  assert.strictEqual(buildCsv(t, cols, { sep: ',', dec: '.', header: true }), 'Cantidad,Codigo\r\n12.5,3\r\n3,7\r\n');
});

test('el CSV generado se vuelve a leer igual', () => {
  const [t] = hioTables(exportacion);
  const csv = buildCsv(t, t.cols.map(c => ({ ...c, on: true, out: c.name })), { sep: ';', dec: '.', header: true });
  const r = parseCsv(csv);
  assert.strictEqual(r.sep, ';');
  assert.deepStrictEqual(r.rows.slice(1), [['3', 'Agua "con gas"', '12.5'], ['7', 'Pan; integral', '3']]);
});

test('no confunde otro JSON con una exportación', () => {
  assert.strictEqual(hioTables({ dashboardsData: {} }), null);
  assert.strictEqual(hioTables([]), null);
});

test('Consumos: una fila por Numero con el total de Neto y el total general', () => {
  const { totalesPorNumero, detallePorNumero } = new Function(numTypes + pick('totalesPorNumero') + pick('detallePorNumero') + 'return { totalesPorNumero, detallePorNumero };')();
  const t = { cols: ['Empresa', 'Numero', 'Email2', 'Cód. Doc.', 'Neto'].map((name, k) => ({ key: String(k), name, type: k > 0 && k !== 2 ? 'FLOAT' : 'STRING' })),
    rows: [['VIVION', '2', 'b@v', '9', '70'], ['CONATEL', '1', 'a@c', '8', '100,5'], ['VIVION', '2', 'b@v', '7', '30']] };
  const x = totalesPorNumero(t);
  assert.deepStrictEqual(x.cab, ['Empresa', 'Numero', 'Email2', 'Neto']);
  assert.deepStrictEqual(x.num, [false, false, false, true]);
  assert.deepStrictEqual(x.filas, [['CONATEL', '1', 'a@c', '100.5'], ['VIVION', '2', 'b@v', '100'], ['', 'Total general', '', '200.5']]);
  assert.strictEqual(x.empleados, 2);
  assert.deepStrictEqual(detallePorNumero(t).filas.map(r => r[1] + '|' + r[4]), ['2|70', '1|100.5', '2|30']);   // tal como viene
});

test('revisión de clientes HIOPOS Uruguay: saca demos y pruebas, limpia el alias, ordena y pasa a mayúsculas', () => {
  const rcuArmar = new Function(src.match(/const RCU_COLS = .*;/)[0] + pick('rcuArmar') + 'return rcuArmar;')();
  const cab = ['Distribuidor', 'Cliente', 'Cliente NIF', 'Establecimiento', 'Alias', 'Tipo', 'Descon.', 'Últm. conex.', '', 'V.Instalada', 'Nombre comercial', 'NIF', 'Dirección', 'Email'];
  const fila = (cli, est, ali, con) => ['Dist', cli, '1', est, ali, 'Hostelería', '0', con, 'img.png', '1.0', 'Comercial', '2', 'Calle 1', 'a@b.c'];
  const r = rcuArmar([['Terminales'], cab,
    fila('Bar(1)', 'Bar(2)', 'Caja 1<span style="x">(9)</span>', '3 Días'),
    fila('DEMO x(1)', 'Bar(2)', 'Caja', '9 Días'),
    fila('Bar(1)', 'Local demo(2)', 'Caja', '9 Días'),
    fila('AMBIENTE PRUEBAS z(1)', 'Bar(2)', 'Caja', '9 Días'),
    fila('Bar(1)', 'Bar(2)', 'Pruebas', '9 Días'),
    fila('Café(1)', 'Café(2)', 'Mozo', '-'),
    fila('Té(1)', 'Té(2)', 'Mozo', '120 Días')]);
  assert.strictEqual(r.total, 7);
  assert.deepStrictEqual(r.filas.map(f => [f[1], f[6]]), [['TÉ(1)', 'MOZO'], ['BAR(1)', 'CAJA 1'], ['CAFÉ(1)', 'MOZO']]);
  assert.deepStrictEqual(r.filas[0], ['DIST', 'TÉ(1)', 'COMERCIAL', '1', 'TÉ(2)', '2', 'MOZO', 'HOSTELERÍA', '1.0', 'CALLE 1']);
});

test('Generar pedidos: cambia el ID del pedido y corre las fechas manteniendo sus diferencias', () => {
  const pedGenerar = new Function(pick('pedGenerar') + 'return pedGenerar;')();
  const raw = fs.readFileSync(path.join(__dirname, '..', 'src', 'plantilla_pedido.json'), 'utf8');
  const j = JSON.parse(pedGenerar(raw, '9998887772104', new Date('2026-12-10T17:00:00Z')));
  assert.strictEqual(j.code, '9998887772104');
  assert.strictEqual(j.customer.code, '00000000');   // el "code" del cliente no se toca
  assert.strictEqual(j.createdAt, '2026-12-10T17:00:00.000Z');
  assert.strictEqual(j.expiryDate, '2026-12-10T17:15:58.635Z');
  assert.strictEqual(j.delivery.expectedDeliveryTime, '2026-12-10T17:29:58.849Z');   // en la plantilla quedó antes de createdAt: día siguiente
});

// Lector de logs POS: los dos formatos del log del cliente TEF (datos inventados)
test('lee los logs del TEF (last_intent y transactions)', () => {
  const t = fs.readFileSync(path.join(__dirname, '..', 'src', 'herramientas', 'lector_logs_pos.html'), 'utf8');
  const i = t.indexOf('function parseLog('); let d = 0, j = t.indexOf('{', i); for (; j < t.length; j++) { if (t[j] === '{') d++; else if (t[j] === '}' && !--d) break; }
  const parseLog = new Function(t.slice(i, j + 1) + 'return parseLog;')();
  const intent = parseLog('=== TEF CLIENT INTENT EXTRAS ===\r\nTimestamp: 2026-01-02T10:00:00.000\r\n\r\n--- Amount ---\r\n12345\r\n\r\n--- AuthorizationId ---\r\n\r\n\r\n--- DocumentData ---\r\n<?xml version="1.0"?><Document/>\r\n\r\n--- TenderType ---\r\nCREDIT\r\n');
  assert.strictEqual(intent.length, 1);
  assert.deepStrictEqual(intent[0].map(f => [f.key, f.val]), [['Timestamp', '2026-01-02T10:00:00.000'], ['Amount', '12345'], ['AuthorizationId', ''], ['DocumentData', '<?xml version="1.0"?><Document/>'], ['TenderType', 'CREDIT']]);
  const tx = parseLog('========================================\nTIMESTAMP : 2026-01-02T10:00:00.000\nRESULTADO : APROBADO: promo OK\n--- PARAMETROS ---\nHASH      :\nPosID     : 1\n--- IMPORTE ---\nAmount    : 500\n--- DOCUMENT DATA ---\n<Document/>\n\n========================================\nTIMESTAMP : 2026-01-02T11:00:00.000\nRESULTADO : BLOQUEADO\n');
  assert.strictEqual(tx.length, 2);
  assert.deepStrictEqual(tx[0].map(f => [f.sec, f.key, f.val]), [['', 'TIMESTAMP', '2026-01-02T10:00:00.000'], ['', 'RESULTADO', 'APROBADO: promo OK'], ['PARAMETROS', 'HASH', ''], ['PARAMETROS', 'PosID', '1'], ['IMPORTE', 'Amount', '500'], ['DOCUMENT DATA', 'DOCUMENT DATA', '<Document/>']]);
});
