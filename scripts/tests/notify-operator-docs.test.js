'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { execFileSync, spawnSync } = require('node:child_process');
const test = require('node:test');

const repoRoot = path.resolve(__dirname, '../..');
const notifier = path.join(repoRoot, 'scripts/notify-operator-docs.sh');
const notifyWorkflow = path.join(repoRoot, '.github/workflows/notify-operator-docs.yml');
const releaseWorkflow = path.join(repoRoot, '.github/workflows/release.yml');
const chartWorkflow = path.join(repoRoot, '.github/workflows/release-chart.yml');

function createOperatorTagFixture(t, chartWorkflowContent, tags) {
  const repo = fs.mkdtempSync(path.join(os.tmpdir(), 'operator-docs-tags-'));
  t.after(() => fs.rmSync(repo, { recursive: true, force: true }));
  const workflowPath = path.join(repo, '.github/workflows/release-chart.yml');
  fs.mkdirSync(path.dirname(workflowPath), { recursive: true });
  fs.writeFileSync(workflowPath, chartWorkflowContent);
  execFileSync('git', ['init', '-q', repo]);
  execFileSync('git', ['-C', repo, 'config', 'user.name', 'Operator docs test']);
  execFileSync('git', ['-C', repo, 'config', 'user.email', 'operator-docs-test@example.invalid']);
  execFileSync('git', ['-C', repo, 'add', '.']);
  execFileSync('git', ['-C', repo, 'commit', '-q', '-m', 'fixture']);
  const headSha = execFileSync('git', ['-C', repo, 'rev-parse', 'HEAD'], { encoding: 'utf8' }).trim();
  for (const tag of tags) execFileSync('git', ['-C', repo, 'tag', tag]);
  return { repo, workflowPath, headSha };
}

function createFakeGh(temp, { versionExists = false, versionCheckError = false } = {}) {
  const fakeBin = path.join(temp, 'bin');
  fs.mkdirSync(fakeBin, { recursive: true });
  const capture = path.join(temp, 'gh-args.txt');
  const fakeGh = path.join(fakeBin, 'gh');
  const script = [
    '#!/usr/bin/env bash',
    'if [[ "$*" == *"website/contents/content/en/docs/krkn-operator/versions/"* ]]; then',
  ];
  if (versionExists) {
    script.push('  exit 0');
  } else {
    const status = versionCheckError ? 'gh: HTTP 503: Service Unavailable' : 'gh: HTTP 404: Not Found';
    script.push(`  printf '%s\\n' '${status}' >&2`, '  exit 1');
  }
  script.push('fi', 'printf \'%s\\n\' "$@" > "$GH_ARGS_CAPTURE"', '');
  fs.writeFileSync(fakeGh, script.join('\n'));
  fs.chmodSync(fakeGh, 0o755);
  return { capture, path: `${fakeBin}${path.delimiter}${process.env.PATH}` };
}

test('dispatches the workflow input or explicit tag through the agreed event contract', (t) => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'operator-docs-notifier-'));
  t.after(() => fs.rmSync(temp, { recursive: true, force: true }));
  const fakeGh = createFakeGh(temp);
  const capture = fakeGh.capture;

  const cases = [
    {
      env: { INPUT_OPERATOR_TAG: 'v1.2.3', PUSHED_TAG: 'v8.8.8' },
      expectedTag: 'v1.2.3',
    },
    {
      env: { INPUT_OPERATOR_TAG: '', PUSHED_TAG: 'v1.2.5' },
      expectedTag: 'v1.2.5',
    },
  ];

  for (const { env, expectedTag } of cases) {
    execFileSync('bash', [notifier], {
      env: {
        ...process.env,
        ...env,
        GH_ARGS_CAPTURE: capture,
        PATH: fakeGh.path,
      },
    });

    assert.deepEqual(fs.readFileSync(capture, 'utf8').trim().split('\n'), [
      'api',
      '--method',
      'POST',
      'repos/krkn-chaos/website/dispatches',
      '-f',
      'event_type=operator-docs-release-ready',
      '-F',
      `client_payload[operator_tag]=${expectedTag}`,
    ]);
  }
});

test('fails before dispatch when the release tag is missing', () => {
  const result = spawnSync('bash', [notifier], {
    env: {
      ...process.env,
      INPUT_OPERATOR_TAG: '',
      PUSHED_TAG: '',
    },
    encoding: 'utf8',
  });
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /OPERATOR_TAG must be set/);
});

test('skips RC and other non-stable tags without dispatching a docs release', (t) => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'operator-docs-notifier-'));
  t.after(() => fs.rmSync(temp, { recursive: true, force: true }));
  const fakeGh = createFakeGh(temp);

  const cases = [
    'v1.1.0-rc7',
    'v1.2.3-rc.1',
    'v1.2.3-beta',
    'v1.2.3-pre',
    '1.2.3',
    'v1.2',
  ];

  for (const tag of cases) {
    const result = spawnSync('bash', [notifier], {
      env: {
        ...process.env,
        INPUT_OPERATOR_TAG: tag,
        GH_ARGS_CAPTURE: fakeGh.capture,
        PATH: fakeGh.path,
      },
      encoding: 'utf8',
    });

    assert.equal(result.status, 0, `${tag}: ${result.stderr}`);
    assert.match(result.stderr, /Skipping non-stable Operator release tag/i);
    assert.equal(
      fs.existsSync(fakeGh.capture),
      false,
      `${tag} must not dispatch a docs release`
    );
  }
});

test('workflow_run fallback skips an RC tag resolved from the run head SHA', (t) => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'operator-docs-fallback-'));
  t.after(() => fs.rmSync(temp, { recursive: true, force: true }));
  const fixture = createOperatorTagFixture(t, 'jobs:\n  release-chart:\n    runs-on: ubuntu-latest\n', ['v1.2.3-rc1']);
  const fakeGh = createFakeGh(temp);
  const result = spawnSync('bash', [notifier], {
    cwd: repoRoot,
    env: {
      ...process.env,
      GITHUB_EVENT_NAME: 'workflow_run',
      INPUT_OPERATOR_TAG: '',
      PUSHED_TAG: 'v1.2.3-rc1',
      WORKFLOW_RUN_HEAD_SHA: fixture.headSha,
      OPERATOR_REPO_ROOT: fixture.repo,
      SOURCE_RELEASE_CHART: fixture.workflowPath,
      GH_ARGS_CAPTURE: fakeGh.capture,
      PATH: fakeGh.path,
    },
    encoding: 'utf8',
  });

  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stderr, /Skipping non-stable Operator release tag: v1\.2\.3-rc1/i);
  assert.equal(fs.existsSync(fakeGh.capture), false);
});

test('automatic triggers skip dispatch when the version is already published on the website', (t) => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'operator-docs-notifier-'));
  t.after(() => fs.rmSync(temp, { recursive: true, force: true }));
  const fakeGh = createFakeGh(temp, { versionExists: true });

  const result = spawnSync('bash', [notifier], {
    env: {
      ...process.env,
      GITHUB_EVENT_NAME: 'workflow_call',
      INPUT_OPERATOR_TAG: 'v1.2.3',
      GH_ARGS_CAPTURE: fakeGh.capture,
      PATH: fakeGh.path,
    },
    encoding: 'utf8',
  });

  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stderr, /already published.*versions\/v1\.2\.3.*skipping dispatch/i);
  assert.equal(fs.existsSync(fakeGh.capture), false);
});

test('manual dispatch continues when the version is already published on the website', (t) => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'operator-docs-notifier-'));
  t.after(() => fs.rmSync(temp, { recursive: true, force: true }));
  const fakeGh = createFakeGh(temp, { versionExists: true });

  const result = spawnSync('bash', [notifier], {
    env: {
      ...process.env,
      GITHUB_EVENT_NAME: 'workflow_dispatch',
      INPUT_OPERATOR_TAG: 'v1.2.3',
      GH_ARGS_CAPTURE: fakeGh.capture,
      PATH: fakeGh.path,
    },
    encoding: 'utf8',
  });

  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stderr, /already published.*versions\/v1\.2\.3.*manual dispatch/i);
  assert.match(fs.readFileSync(fakeGh.capture, 'utf8'), /client_payload\[operator_tag\]=v1\.2\.3/);
});

test('fails closed without dispatching when the version lookup errors', (t) => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'operator-docs-notifier-'));
  t.after(() => fs.rmSync(temp, { recursive: true, force: true }));
  const fakeGh = createFakeGh(temp, { versionCheckError: true });

  const result = spawnSync('bash', [notifier], {
    env: {
      ...process.env,
      INPUT_OPERATOR_TAG: 'v1.2.3',
      GH_ARGS_CAPTURE: fakeGh.capture,
      PATH: fakeGh.path,
    },
    encoding: 'utf8',
  });

  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /Unable to verify whether v1\.2\.3 is already published/i);
  assert.match(result.stderr, /HTTP 503/);
  assert.equal(fs.existsSync(fakeGh.capture), false);
});

test('successful chart publication calls the reusable notifier with the exact tag', () => {
  const release = fs.readFileSync(releaseWorkflow, 'utf8');
  const chart = fs.readFileSync(chartWorkflow, 'utf8');
  const notifierConfig = fs.readFileSync(notifyWorkflow, 'utf8');

  assert.doesNotMatch(release, /^  notify-operator-docs:/m);
  assert.match(chart, /^permissions:\n  contents: read$/m);
  assert.match(chart, /notify-website:\n\s+name: Notify Website\n\s+needs: release-chart\n\s+if: \$\{\{ needs\.release-chart\.result == 'success' \}\}\n\s+uses: \.\/\.github\/workflows\/notify-operator-docs\.yml\n\s+with:\n\s+operator_tag: \$\{\{ github\.ref_name \}\}\n\s+secrets:\n\s+DOC_SYNC_BOT_APP_PRIVATE_KEY: \$\{\{ secrets\.DOC_SYNC_BOT_APP_PRIVATE_KEY \}\}/m);
  assert.match(notifierConfig, /workflow_run:/);
  assert.match(notifierConfig, /workflows: \["Release"\]/);
  assert.doesNotMatch(notifierConfig, /"Release Helm Chart"/);
  assert.match(notifierConfig, /client-id: \$\{\{ vars\.DOC_SYNC_BOT_APP_ID \}\}/);
  assert.doesNotMatch(notifierConfig, /^\s+app-id:/m);
  assert.match(notifierConfig, /github\.event\.workflow_run\.event == 'push'/);
  assert.match(notifierConfig, /github\.event\.workflow_run\.conclusion == 'success'/);
  assert.match(notifierConfig, /github\.event\.workflow_run\.head_repository\.full_name/);
  assert.doesNotMatch(notifierConfig, /^\s+GITHUB_EVENT_NAME:/m);
  assert.match(notifierConfig, /ref: main/);
  assert.match(notifierConfig, /fetch-depth: 0/);
  assert.match(notifierConfig, /INPUT_OPERATOR_TAG: \$\{\{ inputs\.operator_tag \}\}/);
  assert.doesNotMatch(notifierConfig, /release:\n\s+types: \[published\]/);
  assert.match(notifierConfig, /PUSHED_TAG: \$\{\{ github\.event\.workflow_run\.head_branch \}\}/);
  assert.match(notifierConfig, /WORKFLOW_RUN_HEAD_SHA: \$\{\{ github\.event\.workflow_run\.head_sha \}\}/);
  assert.match(notifierConfig, /SOURCE_RELEASE_CHART: operator-tag-source\/\.github\/workflows\/release-chart\.yml/);
  assert.ok(notifierConfig.indexOf('Detect whether the tag workflow already notified directly') < notifierConfig.indexOf('Mint website dispatch token'));
});

test('default-branch fallback does not dispatch for a source workflow with its direct notifier job', (t) => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'operator-docs-fallback-'));
  t.after(() => fs.rmSync(temp, { recursive: true, force: true }));
  const chart = `jobs:\n  release-chart:\n    runs-on: ubuntu-latest\n  notify-website:\n    needs: release-chart\n    uses: ./.github/workflows/notify-operator-docs.yml\n`;
  const fixture = createOperatorTagFixture(t, chart, ['v1.2.3']);
  const fakeGh = createFakeGh(temp);
  const result = spawnSync('bash', [notifier], {
    cwd: repoRoot,
    env: {
      ...process.env,
      GITHUB_EVENT_NAME: 'workflow_run',
      INPUT_OPERATOR_TAG: '',
      PUSHED_TAG: 'v1.2.3',
      WORKFLOW_RUN_HEAD_SHA: fixture.headSha,
      OPERATOR_REPO_ROOT: fixture.repo,
      SOURCE_RELEASE_CHART: fixture.workflowPath,
      GH_ARGS_CAPTURE: fakeGh.capture,
      PATH: fakeGh.path,
    },
    encoding: 'utf8',
  });

  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stderr, /already called the notifier directly; skipping fallback dispatch/i);
  assert.equal(fs.existsSync(fakeGh.capture), false);
});

test('legacy workflow-run fallback resolves a tag by head SHA instead of treating main as the release tag', (t) => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'operator-docs-fallback-'));
  t.after(() => fs.rmSync(temp, { recursive: true, force: true }));
  const fixture = createOperatorTagFixture(t, 'jobs:\n  release-chart:\n    runs-on: ubuntu-latest\n', ['v1.2.3']);
  const fakeGh = createFakeGh(temp);
  const result = spawnSync('bash', [notifier], {
    cwd: repoRoot,
    env: {
      ...process.env,
      GITHUB_EVENT_NAME: 'workflow_run',
      INPUT_OPERATOR_TAG: '',
      PUSHED_TAG: 'main',
      WORKFLOW_RUN_HEAD_SHA: fixture.headSha,
      OPERATOR_REPO_ROOT: fixture.repo,
      SOURCE_RELEASE_CHART: fixture.workflowPath,
      GH_ARGS_CAPTURE: fakeGh.capture,
      PATH: fakeGh.path,
    },
    encoding: 'utf8',
  });

  assert.equal(result.status, 0, result.stderr);
  assert.equal(fs.existsSync(fakeGh.capture), true, result.stderr);
  assert.deepEqual(fs.readFileSync(fakeGh.capture, 'utf8').trim().split('\n'), [
    'api',
    '--method',
    'POST',
    'repos/krkn-chaos/website/dispatches',
    '-f',
    'event_type=operator-docs-release-ready',
    '-F',
    'client_payload[operator_tag]=v1.2.3',
  ]);
});

test('legacy fallback honors the original tag when several tags point to the workflow run head', (t) => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'operator-docs-fallback-'));
  t.after(() => fs.rmSync(temp, { recursive: true, force: true }));
  const fixture = createOperatorTagFixture(t, 'jobs:\n  release-chart:\n    runs-on: ubuntu-latest\n', ['v1.2.3', 'v1.2.4']);
  const fakeGh = createFakeGh(temp);
  const result = spawnSync('bash', [notifier], {
    cwd: repoRoot,
    env: {
      ...process.env,
      GITHUB_EVENT_NAME: 'workflow_run',
      INPUT_OPERATOR_TAG: '',
      PUSHED_TAG: 'v1.2.4',
      WORKFLOW_RUN_HEAD_SHA: fixture.headSha,
      OPERATOR_REPO_ROOT: fixture.repo,
      SOURCE_RELEASE_CHART: fixture.workflowPath,
      GH_ARGS_CAPTURE: fakeGh.capture,
      PATH: fakeGh.path,
    },
    encoding: 'utf8',
  });

  assert.equal(result.status, 0, result.stderr);
  assert.match(fs.readFileSync(fakeGh.capture, 'utf8'), /client_payload\[operator_tag\]=v1\.2\.4/);
});

test('legacy fallback refuses to dispatch when the workflow head has no tag', (t) => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'operator-docs-fallback-'));
  t.after(() => fs.rmSync(temp, { recursive: true, force: true }));
  const fixture = createOperatorTagFixture(t, 'jobs:\n  release-chart:\n    runs-on: ubuntu-latest\n', []);
  const fakeGh = createFakeGh(temp);
  const result = spawnSync('bash', [notifier], {
    cwd: repoRoot,
    env: {
      ...process.env,
      GITHUB_EVENT_NAME: 'workflow_run',
      INPUT_OPERATOR_TAG: '',
      PUSHED_TAG: 'main',
      WORKFLOW_RUN_HEAD_SHA: fixture.headSha,
      OPERATOR_REPO_ROOT: fixture.repo,
      SOURCE_RELEASE_CHART: fixture.workflowPath,
      GH_ARGS_CAPTURE: fakeGh.capture,
      PATH: fakeGh.path,
    },
    encoding: 'utf8',
  });

  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /no tag points to workflow run head SHA/i);
  assert.equal(fs.existsSync(fakeGh.capture), false);
});

test('legacy fallback fails closed when several tags point to the run SHA and head branch is unusable', (t) => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'operator-docs-fallback-'));
  t.after(() => fs.rmSync(temp, { recursive: true, force: true }));
  const fixture = createOperatorTagFixture(t, 'jobs:\n  release-chart:\n    runs-on: ubuntu-latest\n', ['v1.2.3', 'v1.2.4']);
  const fakeGh = createFakeGh(temp);
  const result = spawnSync('bash', [notifier], {
    cwd: repoRoot,
    env: {
      ...process.env,
      GITHUB_EVENT_NAME: 'workflow_run',
      INPUT_OPERATOR_TAG: '',
      PUSHED_TAG: 'main',
      WORKFLOW_RUN_HEAD_SHA: fixture.headSha,
      OPERATOR_REPO_ROOT: fixture.repo,
      SOURCE_RELEASE_CHART: fixture.workflowPath,
      GH_ARGS_CAPTURE: fakeGh.capture,
      PATH: fakeGh.path,
    },
    encoding: 'utf8',
  });

  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /multiple tags point to workflow run head SHA/i);
  assert.equal(fs.existsSync(fakeGh.capture), false);
});

test('documents the serial release-first snapshot flow and GitHub App settings', () => {
  const readme = fs.readFileSync(path.join(repoRoot, 'README.md'), 'utf8');
  assert.match(readme, /DOC_SYNC_BOT_APP_ID/);
  assert.match(readme, /DOC_SYNC_BOT_APP_PRIVATE_KEY/);
  assert.match(readme, /content\/en\/docs\/krkn-operator\//);
  assert.match(readme, /any branch\s+names/i);
  assert.match(readme, /operator-docs-release-ready/);
  assert.match(readme, /published stable release and chart/i);
  assert.match(readme, /one Operator documentation release at a time/i);
  assert.match(readme, /snapshot PR is merged/i);
  assert.match(readme, /no Operator metadata PR/i);
  assert.match(readme, /Do not create a `versions\/<tag>\/` directory or a per-release\s+metadata file/i);
  assert.doesNotMatch(readme, /docs\/operator-source\//);
  assert.doesNotMatch(readme, /docs\/website-release\.yaml/);
  assert.doesNotMatch(readme, /pinned metadata/i);
  assert.equal(fs.existsSync(path.join(repoRoot, 'docs/website-release.yaml')), false);
});
