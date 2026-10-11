import http from 'k6/http';
import { check, group, sleep } from 'k6';
import { Trend, Counter, Rate } from 'k6/metrics';
import { randomIntBetween, randomItem } from 'https://jslib.k6.io/k6-utils/1.2.0/index.js';
import { textSummary } from 'https://jslib.k6.io/k6-summary/0.0.2/index.js';

const BASE_URL = 'http://localhost:8081';
const API_KEY = 'sup_live_a2f4da54_5068f3ea580c11fc36fda653d6c79c92';
const POS_IDS = ["3a00e668-1178-4ccf-a17b-18d31a57b6b7", "5c798d8f-1fe4-4c25-a687-525c74f41199"];

const headers = {
  'Content-Type': 'application/json',
  'X-API-Key': API_KEY,
};

// ---------------------------------------------------------------------------
// Métricas personalizadas
// ---------------------------------------------------------------------------
const createDuration = new Trend('nc_create_duration', true);
const emitDuration = new Trend('nc_emit_duration', true);
const siatAcceptedRate = new Rate('siat_accepted_rate');
const createErrors = new Counter('nc_create_errors');
const emitErrors = new Counter('nc_emit_errors');

const PRODUCT_CATALOG = [
  { sku: 'PROD-001', description: 'Consultoría en pedagogía - Parte 1', codigoActividad: '8550100', codigoProductoSin: 1004411, price: 1250 },
  { sku: 'PROD-002', description: 'Consultoría en pedagogía - Parte 2', codigoActividad: '8550100', codigoProductoSin: 1004411, price: 1250 },
  { sku: 'PROD-003', description: 'Material didáctico impreso', codigoActividad: '8549100', codigoProductoSin: 1004386, price: 85 },
  { sku: 'PROD-004', description: 'Licencia de plataforma virtual (mensual)', codigoActividad: '8549100', codigoProductoSin: 1004385, price: 400 },
  { sku: 'PROD-005', description: 'Soporte técnico especializado', codigoActividad: '8549100', codigoProductoSin: 1004387, price: 300 },
];

const CUSTOMERS = [
  { documentType: "CI", documentNumber: "9971522", name: "Brandon", email: "ramitpr53@gmail.com" },
  { documentType: "CI", documentNumber: "4829103", name: "Valeria Gomez", email: "valeria.gomez@gmail.com" },
  { documentType: "NIT", documentNumber: "1028394019", name: "Inversiones Tech S.R.L.", email: "contacto@techstore.bo" },
  { documentType: "CI", documentNumber: "6371829", name: "Alejandro Mamani", email: "alex.mamani@outlook.com" },
  { documentType: "CI", documentNumber: "7182934", name: "Camila Quispe", email: "camila.quispe@gmail.com" },
  { documentType: "NIT", documentNumber: "3948572018", name: "Comercializadora Andina S.A.", email: "facturacion@andina.bo" }
];

function buildRandomItems() {
  const itemCount = randomIntBetween(1, 5);
  const items = [];
  for (let i = 0; i < itemCount; i++) {
    const product = randomItem(PRODUCT_CATALOG);
    items.push({
      sku: product.sku,
      description: product.description,
      quantity: randomIntBetween(1, 10),
      price: product.price,
      codigoActividad: product.codigoActividad,
      codigoProductoSin: product.codigoProductoSin,
      unidadMedida: 57
    });
  }
  return items;
}

// Nombre corregido para que coincida con el llamado del default
function workflowAnulAndRevert(vu, iter) {
  const tag = `vu${vu}-iter${iter}`;
  const randomIndex = Math.floor(Math.random() * POS_IDS.length);
  const currentItems = buildRandomItems();
  const currentPosId = POS_IDS[randomIndex];
  
  const createPayload = JSON.stringify({
    posId: currentPosId,
    customer : {...CUSTOMERS[randomIndex]},
    items: currentItems, // CORREGIDO: "currentItemss" corregido a "currentItems"
    sector: "auto",
  });

  let invoiceId;

  group('Emitir factura de compra-venta', function () {
    const createRes = http.post(`${BASE_URL}/v1/invoices/emit`, createPayload, { headers });
    createDuration.add(createRes.timings.duration);

    const createSuccess = check(createRes, {
      [`[${tag}] creada con status 200`]: (r) => r.status === 200,
      [`[${tag}] respuesta trae id`]: (r) => !!r.json('id'),
    });

    if (!createSuccess) {
      createErrors.add(1);
      console.error(`[${tag}] Error creando factura:`, createRes.status, createRes.body);
      return;
    }

    invoiceId = createRes.json('id');
  });

  if (!invoiceId) return;

  const payload47 = JSON.stringify({
    posId: currentPosId,
    customer:{...CUSTOMERS[randomIndex]},

    invoiceType: "credit_note",
    sector: "47",
    referenceInvoiceId: invoiceId,
    
    items: currentItems.map(item => ({
      sku: item.sku,
      quantity: item.quantity,
      price: item.price,
      discount: 0, 
    })),
  });

  let invoiceId47 = null;

  group('Emitir factura al SIAT sector 47', function () {
    const emitRes = http.post(`${BASE_URL}/v1/invoices/emit`, payload47, { headers });
    emitDuration.add(emitRes.timings.duration);

    const emitOk = emitRes.status === 200 || emitRes.status === 201;
    const accepted = emitOk && emitRes.json('status') === 'ACCEPTED';
    siatAcceptedRate.add(accepted);

    check(emitRes, {
      [`[${tag}] emitida con status OK`]: () => emitOk,
      [`[${tag}] aceptada por SIAT`]: () => accepted,
    });

    if (!emitOk) {
      emitErrors.add(1);
      console.error(`[${tag}] Error emitiendo sector 47:`, emitRes.status, emitRes.body);
      return;
    }
    // CORREGIDO: Se usa emitRes en lugar de createRes
    invoiceId47 = emitRes.json('id');
  });

  if (!invoiceId47) return;

  group('Anular factura al SIAT', function () {
    const payload = JSON.stringify({ codigoMotivo: 1 });
    // Añadido /v1/ por consistencia con el resto de rutas de la API
    const annulRes = http.post(`${BASE_URL}/v1/invoices/${invoiceId47}/annul`, payload, { headers });
    emitDuration.add(annulRes.timings.duration);

    const annulOk = annulRes.status === 200;
    check(annulRes, {
      [`[${tag}] anulada con status 200`]: () => annulOk,
    });

    if (!annulOk) {
      emitErrors.add(1);
      console.error(`[${tag}] Error anulando factura:`, annulRes.status, annulRes.body);
    }
  });

  group('Revertir factura al SIAT', function () {
    const revertRes = http.post(`${BASE_URL}/v1/invoices/${invoiceId47}/annul/revert`, null, { headers });
    emitDuration.add(revertRes.timings.duration);

    const revertOk = revertRes.status === 200;
    check(revertRes, {
      [`[${tag}] revertida con status 200`]: () => revertOk,
    });

    if (!revertOk) {
      emitErrors.add(1);
      console.error(`[${tag}] Error revirtiendo anulación:`, revertRes.status, revertRes.body);
    }
  });
}

const SCENARIO = __ENV.K6_SCENARIO || 'load';

const scenarios = {
  smoke: {
    executor: 'per-vu-iterations',
    vus: 1,
    iterations: 5,
    maxDuration: '1m',
  },
  load: {
    executor: 'ramping-vus',
    startVUs: 0,
    stages: [
      { duration: '30s', target: 20 },
      { duration: '1m', target: 20 },
      { duration: '30s', target: 0 },
    ],
    gracefulRampDown: '10s',
  },
  stress: {
    executor: 'ramping-vus',
    startVUs: 0,
    stages: [
      { duration: '30s', target: 20 },
      { duration: '1m', target: 50 },
      { duration: '1m', target: 100 },
      { duration: '30s', target: 0 },
    ],
    gracefulRampDown: '10s',
  },
  spike: {
    executor: 'ramping-vus',
    startVUs: 0,
    stages: [
      { duration: '10s', target: 5 },
      { duration: '10s', target: 150 },
      { duration: '30s', target: 150 },
      { duration: '20s', target: 0 },
    ],
    gracefulRampDown: '10s',
  },
};

export const options = {
  scenarios: {
    [SCENARIO]: scenarios[SCENARIO],
  },
  thresholds: {
    http_req_failed: ['rate<0.05'],
    http_req_duration: ['p(95)<2000'],
    siat_accepted_rate: ['rate>0.95'],
  },
};

export default function () {
  workflowAnulAndRevert(__VU, __ITER); // CORREGIDO: Llama a la función correcta
  sleep(randomIntBetween(1, 3) / 10);
}

export function handleSummary(data) {
  return {
    stdout: textSummary(data, { indent: ' ', enableColors: true }),
    'summary.json': JSON.stringify(data, null, 2),
  };
}