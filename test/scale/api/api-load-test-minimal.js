import http from 'k6/http';
import ws from 'k6/ws';
import crypto from 'k6/crypto';
import { check, sleep } from 'k6';
import { Counter } from 'k6/metrics';

const PROFILE = (__ENV.PROFILE || 'baseline').toLowerCase();
const BASE_URL = (__ENV.BASE_URL || '').replace(/\/$/, '');
const ADMIN_USER_ID = __ENV.ADMIN_USER_ID || '';
const ADMIN_PASSWORD = __ENV.ADMIN_PASSWORD || '';
const CONFIRMATION = 'I_UNDERSTAND_DISPOSABLE_CLUSTER';
const TEST_PREFIX = sanitizeName(__ENV.TEST_PREFIX || 'scale').slice(0, 16) || 'scale';
const RUN_MARKER = sanitizeName(`${TEST_PREFIX}-${Date.now()}-${randomHex(8)}`);
const REQUEST_TIMEOUT = __ENV.REQUEST_TIMEOUT || '30s';
const API_V1 = '/api/v1';
const API_V2 = '/api/v2';
const cleanupFailures = new Counter('cleanup_failures');
const websocketProtocolErrors = new Counter('websocket_protocol_errors');
const websocketSubscriptionFailures = new Counter('websocket_subscription_failures');
const TOKEN_REFRESH_INTERVAL_MS = envInt('TOKEN_REFRESH_INTERVAL_SECONDS', 300) * 1000;
let activeAdminToken = '';
let activeAdminTokenIssuedAt = 0;

// Keep request metrics grouped by operation instead of retaining generated resource IDs in
// the default URL tag. The operation tag remains available for per-endpoint analysis.
const SYSTEM_TAGS = [
  'status',
  'method',
  'name',
  'group',
  'check',
  'error',
  'error_code',
  'tls_version',
  'scenario',
  'service',
  'expected_response',
  'proto',
];

export const options = profileOptions();

function profileOptions() {
  const duration = __ENV.DURATION || '2m';
  const vus = envInt('VUS', 5);
  const loadThresholds = {
    checks: ['rate>0.99'],
    cleanup_failures: ['count==0'],
    'http_req_failed{phase:load}': ['rate<0.001'],
    'http_req_duration{phase:load}': [
      `p(95)<${envInt('P95_MS', 2000)}`,
      `p(99)<${envInt('P99_MS', 5000)}`,
    ],
  };
  const baselineThresholds = {
    checks: ['rate>0.99'],
    cleanup_failures: ['count==0'],
    'http_req_failed{phase:load}': ['rate<0.001'],
  };
  const websocketThresholds = {
    ...loadThresholds,
    websocket_protocol_errors: ['count==0'],
    websocket_subscription_failures: ['count==0'],
    ws_connecting: [
      `p(95)<${envInt('WS_CONNECT_P95_MS', 2000)}`,
      `p(99)<${envInt('WS_CONNECT_P99_MS', 5000)}`,
    ],
  };
  const lifecycle = {
    setupTimeout: __ENV.SETUP_TIMEOUT || '10m',
    teardownTimeout: __ENV.TEARDOWN_TIMEOUT || '10m',
    summaryTrendStats: ['avg', 'min', 'med', 'max', 'p(90)', 'p(95)', 'p(99)'],
    systemTags: SYSTEM_TAGS,
  };

  switch (PROFILE) {
    case 'baseline':
      return {
        ...lifecycle,
        scenarios: {
          baseline: {
            executor: 'shared-iterations',
            vus: 1,
            iterations: 1,
            maxDuration: '10m',
            exec: 'baseline',
          },
        },
        thresholds: baselineThresholds,
      };
    case 'crud':
      return {
        ...lifecycle,
        scenarios: {
          crud: {
            executor: 'ramping-vus',
            startVUs: 0,
            stages: [
              { duration: __ENV.RAMP_UP || '30s', target: vus },
              { duration, target: vus },
              { duration: __ENV.RAMP_DOWN || '15s', target: 0 },
            ],
            gracefulRampDown: __ENV.GRACEFUL_RAMP_DOWN || '2m',
            exec: 'crud',
          },
        },
        thresholds: loadThresholds,
      };
    case 'websocket':
      return {
        ...lifecycle,
        scenarios: {
          websocket: {
            executor: 'constant-vus',
            vus,
            duration,
            exec: 'websocket',
          },
        },
        thresholds: websocketThresholds,
      };
    default:
      throw new Error(`Unsupported PROFILE=${PROFILE}. Use baseline, crud, or websocket.`);
  }
}

export function setup() {
  requireConfiguration();
  if (
    (PROFILE !== 'baseline' || envBool('REGISTER_FIRST_ADMIN', false)) &&
    __ENV.SCALE_TEST_CONFIRMATION !== CONFIRMATION
  ) {
    throw new Error(
      'This profile requires SCALE_TEST_CONFIRMATION=I_UNDERSTAND_DISPOSABLE_CLUSTER.',
    );
  }
  if (!envBool('CLEANUP', true) && __ENV.ALLOW_RETAINED_SCALE_DATA !== 'true') {
    throw new Error('CLEANUP=false requires ALLOW_RETAINED_SCALE_DATA=true.');
  }

  if (envBool('REGISTER_FIRST_ADMIN', false)) {
    registerFirstAdmin();
  }

  const adminToken = login(ADMIN_USER_ID, ADMIN_PASSWORD, 'setup_login');
  activeAdminToken = adminToken;
  activeAdminTokenIssuedAt = Date.now();
  return {
    adminToken,
    runMarker: RUN_MARKER,
  };
}

export function teardown(state) {
  if (!envBool('CLEANUP', true) || !state || !state.adminToken || !state.runMarker) return;
  // Teardown can run after a long test. Obtain a fresh token so cleanup does
  // not depend on the token created during setup still being valid.
  let cleanupToken = state.adminToken;
  try {
    cleanupToken = login(ADMIN_USER_ID, ADMIN_PASSWORD, 'cleanup_login');
  } catch (error) {
    cleanupFailures.add(1, { operation: 'cleanup_login' });
    console.error(`cleanup login failed: ${error}`);
  }
  cleanupLeftovers(cleanupToken, state.runMarker);
}

export function baseline(state) {
  const endpoints = [
    ['GET', `${API_V1}/auth/is-registered`, 'auth_is_registered'],
    ['GET', `${API_V1}/health`, 'health'],
    ['GET', `${API_V1}/dashboard/active-runs`, 'dashboard_active_runs'],
    ['GET', `${API_V1}/users`, 'users_list'],
    ['GET', `${API_V1}/groups`, 'groups_list'],
    ['GET', `${API_V1}/operator/targets`, 'targets_list'],
    ['GET', `${API_V1}/workflows`, 'workflows_list'],
    ['GET', `${API_V1}/registries`, 'registries_list'],
    ['GET', `${API_V1}/files`, 'files_list'],
    ['GET', `${API_V1}/cloud-credentials`, 'cloud_credentials_list'],
    ['GET', `${API_V1}/elasticsearch-configs`, 'elasticsearch_configs_list'],
    ['GET', `${API_V1}/providers`, 'providers_list'],
    ['GET', `${API_V1}/operator/signature-verification`, 'signature_verification'],
    ['GET', `${API_V2}/categories`, 'categories_list'],
    ['GET', `${API_V2}/jobs`, 'jobs_list'],
    ['GET', `${API_V1}/scenarios/run`, 'scenario_runs_list'],
  ];

  for (const [method, path, operation] of endpoints) {
    call(method, path, state.adminToken, null, operation, [200], 'load');
  }

  call(
    'POST',
    `${API_V1}/scenarios`,
    state.adminToken,
    jsonEnv('SCENARIOS_REQUEST_JSON', {}),
    'scenario_discovery',
    [200],
    'load',
  );
}

export function crud(state) {
  const ids = {
    user: `${state.runMarker}.user.${__VU}.${__ITER}@example.com`,
    group: `${state.runMarker}-group-${__VU}-${__ITER}`,
    category: `${state.runMarker}-category-${__VU}-${__ITER}`,
    file: null,
    workflow: null,
    userCreated: false,
    groupCreated: false,
    categoryCreated: false,
    fileCreated: false,
    workflowCreated: false,
    memberAdded: false,
  };
  const password = __ENV.TEST_USER_PASSWORD || randomPassword();
  const clusterAPIURL = __ENV.TEST_CLUSTER_API_URL || 'https://scale-test.invalid';

  try {
    const user = call(
      'POST',
      `${API_V1}/users`,
      state.adminToken,
      {
        userId: ids.user,
        password,
        name: 'Scale',
        surname: 'User',
        organization: 'scale-test',
        role: 'user',
      },
      'user_create',
      [201],
    );
    if (user.status !== 201) return;
    ids.userCreated = true;

    call('GET', `${API_V1}/users/${encodeURIComponent(ids.user)}`, state.adminToken, null, 'user_get', [200]);
    call(
      'PATCH',
      `${API_V1}/users/${encodeURIComponent(ids.user)}`,
      state.adminToken,
      { organization: 'scale-test-updated' },
      'user_update',
      [200],
    );

    const group = call(
      'POST',
      `${API_V1}/groups`,
      state.adminToken,
      {
        name: ids.group,
        description: 'Created by API scale test',
        clusterPermissions: { [clusterAPIURL]: { actions: ['view', 'run', 'cancel'] } },
      },
      'group_create',
      [201],
    );
    if (group.status === 201) {
      ids.groupCreated = true;
      const member = call(
        'POST',
        `${API_V1}/groups/${encodeURIComponent(ids.group)}/members`,
        state.adminToken,
        { userId: ids.user },
        'group_member_add',
        [200],
      );
      ids.memberAdded = member.status === 200;
      call(
        'GET',
        `${API_V1}/groups/${encodeURIComponent(ids.group)}/members`,
        state.adminToken,
        null,
        'group_members_get',
        [200],
      );
      call('GET', `${API_V1}/groups/${encodeURIComponent(ids.group)}`, state.adminToken, null, 'group_get', [200]);
      call(
        'PATCH',
        `${API_V1}/groups/${encodeURIComponent(ids.group)}`,
        state.adminToken,
        { description: 'Updated by API scale test' },
        'group_update',
        [200],
      );
    }

    const category = call(
      'POST',
      `${API_V2}/categories`,
      state.adminToken,
      { name: ids.category, color: '#4C9AFF', availableToAll: true },
      'category_create',
      [201],
    );
    if (category.status === 201) {
      ids.categoryCreated = true;
      call('GET', `${API_V2}/categories/${encodeURIComponent(ids.category)}`, state.adminToken, null, 'category_get', [200]);
      call(
        'PUT',
        `${API_V2}/categories/${encodeURIComponent(ids.category)}`,
        state.adminToken,
        { color: '#36B37E' },
        'category_update',
        [200],
      );
    }

    const file = call(
      'POST',
      `${API_V1}/files`,
      state.adminToken,
      {
        fileName: `${state.runMarker}-${__VU}-${__ITER}.yaml`,
        content: 'scale_test: true\n',
        description: 'Created by API scale test',
        availableToAll: true,
      },
      'file_create',
      [201],
    );
    if (file.status === 201) {
      ids.file = requireResourceID(file, 'fileId', 'file_create');
      ids.fileCreated = true;
      call('GET', `${API_V1}/files/${encodeURIComponent(ids.file)}`, state.adminToken, null, 'file_get', [200]);
      call(
        'PUT',
        `${API_V1}/files/${encodeURIComponent(ids.file)}`,
        state.adminToken,
        {
          fileName: `${state.runMarker}-${__VU}-${__ITER}.yaml`,
          content: 'scale_test: updated\n',
          description: 'Updated by API scale test',
          availableToAll: true,
        },
        'file_update',
        [200],
      );
    }

    const workflow = call(
      'POST',
      `${API_V1}/workflows`,
      state.adminToken,
      {
        workflowName: `${state.runMarker}-workflow-${__VU}-${__ITER}`,
        description: 'Created by API scale test',
        graph: {},
        availableToAll: true,
      },
      'workflow_create',
      [201],
    );
    if (workflow.status === 201) {
      ids.workflow = requireResourceID(workflow, 'workflowId', 'workflow_create');
      ids.workflowCreated = true;
      call('GET', `${API_V1}/workflows/${encodeURIComponent(ids.workflow)}`, state.adminToken, null, 'workflow_get', [200]);
      call(
        'PUT',
        `${API_V1}/workflows/${encodeURIComponent(ids.workflow)}`,
        state.adminToken,
        {
          workflowName: `${state.runMarker}-workflow-${__VU}-${__ITER}`,
          description: 'Updated by API scale test',
          graph: {},
          availableToAll: true,
        },
        'workflow_update',
        [200],
      );
    }
  } finally {
    if (envBool('CLEANUP', true)) {
      if (ids.workflowCreated) {
        call('DELETE', `${API_V1}/workflows/${encodeURIComponent(ids.workflow)}`, state.adminToken, null, 'workflow_delete', [200, 404], 'cleanup');
      }
      if (ids.fileCreated) {
        call('DELETE', `${API_V1}/files/${encodeURIComponent(ids.file)}`, state.adminToken, null, 'file_delete', [200, 404], 'cleanup');
      }
      if (ids.categoryCreated) {
        call('DELETE', `${API_V2}/categories/${encodeURIComponent(ids.category)}`, state.adminToken, null, 'category_delete', [200, 404], 'cleanup');
      }
      if (ids.memberAdded) {
        call(
          'DELETE',
          `${API_V1}/groups/${encodeURIComponent(ids.group)}/members/${encodeURIComponent(ids.user)}`,
          state.adminToken,
          null,
          'group_member_delete',
          [200, 404],
          'cleanup',
        );
      }
      if (ids.groupCreated) {
        call('DELETE', `${API_V1}/groups/${encodeURIComponent(ids.group)}`, state.adminToken, null, 'group_delete', [200, 404], 'cleanup');
      }
      if (ids.userCreated) {
        call('DELETE', `${API_V1}/users/${encodeURIComponent(ids.user)}`, state.adminToken, null, 'user_delete', [200, 404], 'cleanup');
      }
    }
  }

  sleep(envFloat('ITERATION_SLEEP_SECONDS', 1));
}

function cleanupLeftovers(token, runMarker) {
  const workflows = listMatching(
    token,
    `${API_V1}/workflows`,
    'workflows',
    (item) => item.workflowName && item.workflowName.startsWith(`${runMarker}-workflow-`),
    'workflow_cleanup_list',
  );
  for (const workflow of workflows) {
    cleanupResource(
      token,
      workflow.workflowId,
      `${API_V1}/workflows/${encodeURIComponent(workflow.workflowId)}`,
      'workflow_cleanup_delete',
    );
  }

  const files = listMatching(
    token,
    `${API_V1}/files`,
    'files',
    (item) => item.fileName && item.fileName.startsWith(`${runMarker}-`),
    'file_cleanup_list',
  );
  for (const file of files) {
    cleanupResource(
      token,
      file.fileId,
      `${API_V1}/files/${encodeURIComponent(file.fileId)}`,
      'file_cleanup_delete',
    );
  }

  const categories = listMatching(
    token,
    `${API_V2}/categories`,
    'categories',
    (item) => item.name && item.name.startsWith(`${runMarker}-category-`),
    'category_cleanup_list',
  );
  for (const category of categories) {
    cleanupResource(
      token,
      category.name,
      `${API_V2}/categories/${encodeURIComponent(category.name)}`,
      'category_cleanup_delete',
    );
  }

  const groups = listMatching(
    token,
    `${API_V1}/groups`,
    'groups',
    (item) => item.name && item.name.startsWith(`${runMarker}-group-`),
    'group_cleanup_list',
  );
  for (const group of groups) {
    cleanupResource(
      token,
      group.name,
      `${API_V1}/groups/${encodeURIComponent(group.name)}`,
      'group_cleanup_delete',
    );
  }

  const users = listMatching(
    token,
    `${API_V1}/users?page=1&limit=1000`,
    'users',
    (item) => item.userId && item.userId.startsWith(`${runMarker}.user.`),
    'user_cleanup_list',
  );
  for (const user of users) {
    cleanupResource(
      token,
      user.userId,
      `${API_V1}/users/${encodeURIComponent(user.userId)}`,
      'user_cleanup_delete',
    );
  }
}

function listMatching(token, path, responseKey, matcher, operation) {
  const response = call('GET', path, token, null, operation, [200], 'cleanup');
  if (response.status !== 200) return [];

  const items = responseJSON(response)[responseKey];
  if (!Array.isArray(items)) {
    cleanupFailures.add(1, { operation });
    return [];
  }
  return items.filter(matcher);
}

function cleanupResource(token, id, path, operation) {
  if (typeof id !== 'string' || id.length === 0) {
    cleanupFailures.add(1, { operation });
    return;
  }
  call('DELETE', path, token, null, operation, [200, 404], 'cleanup');
}

export function websocket(state) {
  const paths = (__ENV.WS_PATHS || `${API_V2}/ws/jobs`)
    .split(',')
    .map((path) => path.trim())
    .filter(Boolean);
  if (paths.length === 0) throw new Error('WS_PATHS must contain at least one supported path');

  const path = paths[(__VU - 1 + __ITER) % paths.length];
  const subscription = websocketSubscription(path);
  const wsURL = BASE_URL.replace(/^http:/, 'ws:').replace(/^https:/, 'wss:') + path;
  const holdSeconds = envInt('WS_HOLD_SECONDS', 5);
  const handshakeTimeoutMs = envInt('WS_HANDSHAKE_TIMEOUT_MS', 10000);
  const websocketToken = tokenForRequest(state.adminToken, 'load');
  let subscriptionSent = false;
  let serverResponseReceived = false;
  let protocolError = false;
  let closedBeforeResponse = false;

  const response = ws.connect(
    wsURL,
    {
      headers: {
        'Sec-WebSocket-Protocol': `access_token.${websocketToken}`,
      },
      tags: { operation: `websocket_${path}`, profile: PROFILE, phase: 'load' },
    },
    (socket) => {
      socket.on('open', () => {
        socket.send(JSON.stringify(subscription.message));
        subscriptionSent = true;
        socket.setTimeout(() => socket.close(), holdSeconds * 1000);
      });
      socket.on('message', (rawMessage) => {
        try {
          const message = JSON.parse(rawMessage);
          if (message.error) {
            protocolError = true;
            websocketProtocolErrors.add(1, { operation: `websocket_${path}` });
            return;
          }
          if (message.resource === subscription.resource) serverResponseReceived = true;
        } catch {
          protocolError = true;
          websocketProtocolErrors.add(1, { operation: `websocket_${path}` });
        }
      });
      socket.on('close', () => {
        if (subscription.expectResponse && !serverResponseReceived) closedBeforeResponse = true;
      });
      socket.on('error', () => {
        protocolError = true;
        websocketProtocolErrors.add(1, { operation: `websocket_${path}` });
      });
    },
  );

  const handshakeDuration = response && response.timings ? response.timings.duration : undefined;
  const handshakeWithinDeadline =
    typeof handshakeDuration !== 'number' || handshakeDuration <= handshakeTimeoutMs;
  const subscriptionSucceeded =
    subscriptionSent &&
    !protocolError &&
    (!subscription.expectResponse || (serverResponseReceived && !closedBeforeResponse));
  if (!subscriptionSucceeded) {
    websocketSubscriptionFailures.add(1, { operation: `websocket_${path}` });
  }

  check(response, {
    [`${path} websocket upgrade`]: (result) => result && result.status === 101,
    [`${path} subscription sent`]: () => subscriptionSent,
    [`${path} handshake within deadline`]: () => handshakeWithinDeadline,
    [`${path} server response valid`]: () => subscriptionSucceeded,
  });
}

function websocketSubscription(path) {
  const subscriptions = {
    [`${API_V2}/ws/runs`]: {
      resource: 'run',
      expectResponse: false,
      message: { action: 'subscribe', resource: 'run', ids: [] },
    },
    [`${API_V2}/ws/graphruns`]: {
      resource: 'graphrun',
      expectResponse: false,
      message: { action: 'subscribe', resource: 'graphrun', ids: [] },
    },
    [`${API_V2}/ws/jobs`]: {
      resource: 'jobs',
      expectResponse: true,
      message: { action: 'subscribe', resource: 'jobs', page: 1, limit: 20 },
    },
    [`${API_V2}/ws/dashboard/active-runs`]: {
      resource: 'dashboard',
      expectResponse: false,
      message: { action: 'subscribe', resource: 'dashboard', ids: [] },
    },
  };
  if (!subscriptions[path]) {
    throw new Error(`Unsupported WS_PATHS entry: ${path}`);
  }
  return subscriptions[path];
}

function requireConfiguration() {
  if (!BASE_URL) throw new Error('BASE_URL is required');
  if (!ADMIN_USER_ID || !ADMIN_PASSWORD) {
    throw new Error('ADMIN_USER_ID and ADMIN_PASSWORD are required');
  }

  const match = /^(https?):\/\/([^/?#]+)(\/[^?#]*)?$/i.exec(BASE_URL);
  if (!match) {
    throw new Error('BASE_URL must be a valid HTTP or HTTPS URL');
  }
  const protocol = match[1].toLowerCase();
  const authority = match[2];
  if (authority.includes('@')) {
    throw new Error('BASE_URL must not contain credentials');
  }
  if (!/^(?:\[[0-9a-f:]+\]|[a-z0-9.-]+)(?::[0-9]+)?$/i.test(authority)) {
    throw new Error('BASE_URL must contain a valid host and optional port');
  }

  const hostname = authority
    .replace(/:\d+$/, '')
    .toLowerCase()
    .replace(/^\[|\]$/g, '');
  const loopback = hostname === 'localhost' || hostname === '127.0.0.1' || hostname === '::1';
  if (protocol === 'http' && !loopback && __ENV.ALLOW_INSECURE_HTTP !== 'true') {
    throw new Error('Non-loopback HTTP requires ALLOW_INSECURE_HTTP=true');
  }
}

function registerFirstAdmin() {
  const response = call(
    'POST',
    `${API_V1}/auth/register`,
    '',
    {
      userId: ADMIN_USER_ID,
      password: ADMIN_PASSWORD,
      name: __ENV.ADMIN_NAME || 'Scale',
      surname: __ENV.ADMIN_SURNAME || 'Test',
      organization: __ENV.ADMIN_ORGANIZATION || 'scale-test',
      role: 'admin',
    },
    'auth_register',
    [201, 403],
    'setup',
  );

  if (response.status === 403) {
    console.warn('Initial admin already exists; continuing with login.');
  }
}

function login(userID, password, operation) {
  const response = call(
    'POST',
    `${API_V1}/auth/login`,
    '',
    { userId: userID, password },
    operation,
    [200],
    'setup',
  );
  const token = responseJSON(response).token;
  if (!token) throw new Error('login response did not include a token');
  return token;
}

function requireResourceID(response, field, operation) {
  const value = responseJSON(response)[field];
  const valid = typeof value === 'string' && value.length > 0;
  check(response, { [`${operation} response id`]: () => valid });
  if (!valid) throw new Error(`${operation} response did not include ${field}`);
  return value;
}

function call(method, path, token, body, operation, expected, phase = 'load') {
  const requestToken = tokenForRequest(token, phase);
  let response = sendRequest(method, path, requestToken, body, operation, phase);
  if (response.status === 401 && token && phase === 'load') {
    // Recover once if the operator's configured JWT lifetime is shorter than
    // the refresh interval or the request raced token expiration.
    activeAdminToken = login(ADMIN_USER_ID, ADMIN_PASSWORD, 'token_refresh');
    activeAdminTokenIssuedAt = Date.now();
    response = sendRequest(method, path, activeAdminToken, body, operation, phase);
  }

  const statuses = Array.isArray(expected) ? expected : [expected];
  const successful = statuses.includes(response.status);
  check(response, {
    [`${operation} status`]: () => successful,
  });
  if (phase === 'cleanup' && !successful) cleanupFailures.add(1, { operation });
  if (phase === 'setup' && !statuses.includes(response.status)) {
    throw new Error(`${operation} failed with HTTP ${response.status}`);
  }
  return response;
}

function tokenForRequest(token, phase) {
  if (!token || phase !== 'load') return token;
  if (!activeAdminToken) {
    activeAdminToken = token;
    activeAdminTokenIssuedAt = Date.now();
  } else if (Date.now() - activeAdminTokenIssuedAt >= TOKEN_REFRESH_INTERVAL_MS) {
    activeAdminToken = login(ADMIN_USER_ID, ADMIN_PASSWORD, 'token_refresh');
    activeAdminTokenIssuedAt = Date.now();
  }
  return activeAdminToken;
}

function sendRequest(method, path, token, body, operation, phase) {
  const headers = { Accept: 'application/json' };
  if (token) headers.Authorization = `Bearer ${token}`;
  if (body !== null && body !== undefined) headers['Content-Type'] = 'application/json';

  return http.request(
    method,
    `${BASE_URL}${path}`,
    body === null || body === undefined ? body : JSON.stringify(body),
    {
      headers,
      timeout: REQUEST_TIMEOUT,
      tags: { name: operation, operation, profile: PROFILE, phase },
    },
  );
}

function responseJSON(response) {
  if (!response || !response.body) return {};
  try {
    return JSON.parse(response.body);
  } catch {
    return {};
  }
}

function jsonEnv(name, fallback) {
  if (!__ENV[name]) return fallback;
  try {
    return JSON.parse(__ENV[name]);
  } catch {
    throw new Error(`${name} must contain valid JSON`);
  }
}

function envBool(name, fallback) {
  if (__ENV[name] === undefined) return fallback;
  return ['1', 'true', 'yes', 'on'].includes(String(__ENV[name]).toLowerCase());
}

function envInt(name, fallback) {
  if (__ENV[name] === undefined || __ENV[name] === '') return fallback;
  const value = Number.parseInt(__ENV[name], 10);
  return Number.isFinite(value) ? value : fallback;
}

function envFloat(name, fallback) {
  if (__ENV[name] === undefined || __ENV[name] === '') return fallback;
  const value = Number.parseFloat(__ENV[name]);
  return Number.isFinite(value) ? value : fallback;
}

function randomHex(byteCount) {
  return Array.from(new Uint8Array(crypto.randomBytes(byteCount)))
    .map((byte) => byte.toString(16).padStart(2, '0'))
    .join('');
}

function randomPassword() {
  return `${randomHex(24)}!`;
}

function sanitizeName(value) {
  return String(value)
    .toLowerCase()
    .replace(/[^a-z0-9-]/g, '-')
    .replace(/-+/g, '-')
    .replace(/^-|-$/g, '')
    .slice(0, 24);
}
