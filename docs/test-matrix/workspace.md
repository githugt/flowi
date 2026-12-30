# Test matrix: authentication, secrets and the workspace

Base commit f0f3dcb, branch `test/audit-workspace`. Cells: `ok`, `partial: <gap>`, `missing`, `n/a`. "Before" is the
judgement at the base commit, "now" after this change (the Notes say what changed).

Key test files (paths are relative to the module):
lib `internal/authx/*_test.go`, `engine/auth*_test.go`, `validate/*auth*_test.go`, `vault/*_test.go`, `*_api_test.go`;
cli `internal/app/testdata/script/*.txtar` (real binary), `internal/cli/*_test.go`;
app `internal/bridge/*_test.go`, `internal/vm/*_test.go`; front end `src/**/*.test.ts`.

## Authentication schemes

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| API key (header, query, cookie) | ok: authx_test, engine/auth_test | n/a | n/a | ok: authchoice, authpreview | masked in recorded request and URL |
| Basic, Bearer via header | ok: authx_test, engine/auth_schemes_test | n/a | n/a | ok | derived `Basic ...` header hidden in the result (added) |
| OAuth 2.0 client credentials, password, refresh | ok: authx_test, tokenstore_test, refusals_test | n/a | n/a | n/a | refresh rejected falls back to a fresh grant, bad/hung endpoint, cancel, no secret in errors (added) |
| OAuth 2.0 authorization code (PKCE) and device code | ok: oauth2_interactive_test, engine/auth_test | n/a | ok: promptinfo test | ok | wrong state, refusal, timeout covered |
| OAuth 1.0a | ok: authx_test (documented signature) | n/a | n/a | n/a | engine send + masking added |
| JWT (HS/RS/ES/EdDSA) | ok: authx_test; partial: key parse errors only via refusals_test | n/a | n/a | n/a | expiry/claims errors added |
| Digest | ok: authx_test, engine/auth_test | n/a | n/a | n/a | second 401 not answered covered |
| AWS SigV4 | partial: one scenario, authx_test | n/a | n/a | n/a | engine send + masking added; no body-hash or session-token case |
| Hawk | partial: documented MAC only | n/a | n/a | n/a | engine send + masking added |
| NTLM | ok: ntlm_test, engine/auth_test | n/a | n/a | n/a | |
| DPoP | ok: dpop_test (key types, nonce retry) | n/a | n/a | n/a | not sent end to end through the engine |
| RFC 9421 signatures | ok: httpsig_test (RFC vectors) | n/a | n/a | n/a | |
| mTLS (client certificate) | ok: httpx/client_test, engine/auth_test (missing cert) | n/a | n/a | n/a | |
| Flow authentication | ok: authx/flowauth_test, validate/flow_auth_test | n/a | ok: auths_flow_test | ok | |
| Required parameters, unknown parameters, no secret in errors | ok (added): refusals_test, authx_test | n/a | n/a | ok: authfieldhelp | every scheme's missing parameter is named |
| Named authentication (create, edit, rename, delete, use) | ok: auth_api_test, validate/named_auth_test | n/a | ok: auths_service_test | ok: authsscreen.test | |
| Saved OAuth tokens (list, forget) | ok: auth_tokens_api_test | ok: auth_tokens.txtar | ok | ok: authtokens.test | |
| Cookie jar (storage modes, clear, delete one) | ok: cookie_api_test, cookie_store_test | ok: cookies.txtar | ok: vm/cookies_test | n/a | |

## Vault and secrets

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Vault file encryption, key sources (keychain, passphrase, FLOWI_VAULT_KEY) | ok: vault_test, lock_test | n/a | ok: app_test (passphrase service) | ok: passphrase.test, app.svelte.test | |
| Corrupt or tampered vault | ok (added): vault/corrupt_test | n/a | n/a | n/a | not JSON, empty, truncated, wrong version, flipped byte: error, file untouched, no plaintext |
| Concurrent writes to the vault | ok (added): corrupt_test | n/a | n/a | n/a | 12 goroutines, none lost, under -race |
| Auto-lock, lock now | ok: lock_test, vault_state_api_test | n/a | ok: secrets_service_test | ok: vaultchip.test, secretsscreen.mount.test | |
| Secret set/unset/ls/get/reveal | ok: secret_api_test | ok: secret.txtar | ok: secrets_service_test | ok: secretsscreen.mount.test (added) | refused Set keeps the typed value; Show hides again |
| Secret check (CI preflight), prune | ok: secret_prune_test | ok (added): secret_check.txtar, secret_check_test | n/a | n/a | exit 2 with missing names, `--env`, json, env override, dry-run, orphans |
| Secret hosts (allow/deny) | ok: secret_hosts_api_test, engine/secrethost_test | ok: secret_hosts.txtar | n/a | n/a | |
| Providers (op, etc.) | ok: secret_provider_api_test | n/a | ok: vm/secrets_vault_test | ok | |
| Masking everywhere | ok: vault/mask_test, engine (apikey, new scheme test) | ok: secret.txtar | ok | ok: masked.test | |
| Secret usage listing | ok: secretuses_api_test | n/a | ok | ok: secretlist.test | |

## Environments

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| New, set/unset variables, kinds | ok: env_ship_api_test | ok (added): env_manage.txtar | ok: vm/environment_test | ok: envmanage.test | CLI refusals: bad kind, unknown env, secret variable, bad name |
| Save with comments, revert, colour, base | ok: env_api tests | n/a | ok (added): bridge/env_save_test | ok: enveditorreorder | bridge wiring was untested: save, failed save, drop-comments question, revert |
| Groups, move, compare | ok: env_group_api_test | n/a | ok: env_manage_test, env_compare_test | ok: envcompare.test | |
| Share into a collection, import | ok: env_ship_api_test | ok (added): env_manage.txtar | ok: env_share_test | ok: envsharewiring.test | secret written as declaration only (checked with a stored value) |
| Secret variables | ok | ok: secret.txtar | ok | ok | |

## Settings, config, telemetry

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Layers (flags, env, file), validation | ok: settings/*_test, facade_test | ok: config.txtar | ok: vm/settings_test | ok: settings.test | |
| config list/get/set/reset/explain/edit | ok | ok: config.txtar | n/a | n/a | |
| Telemetry choice and previews | ok | ok: telemetry_test | partial: vm/telemetry_test; bridge ChooseTelemetry/Dismiss thin and untested | ok: telemetrycards.test | |
| Serve tokens | ok | ok: serve_tokens.txtar | n/a | n/a | |
| Access checks (`flowi access`) | ok: access_api_test | partial: access_test (report writing); flowrun_test | n/a | n/a | |

## Workspaces, mounts, drafts, trash

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Mount, unmount, locate | ok: facade_test, workspace_test | ok: workspace.txtar | ok: manager tests | ok: managerscreen.test | |
| Relocate to a wrong folder | ok (added): facade_test | ok: workspace.txtar | partial: manager Relocate untested | n/a | other collection / not a collection / unmounted id refused, mount unchanged after reopen |
| Missing mount at first load | ok: facade_test (FLW-WS-001) | ok: workspace.txtar | ok | ok | |
| Workspaces: create, rename, use, put away, restore | ok: workspace/catalog_test | ok (added): workspaces_manage.txtar; workspaces_test | ok: workspace_list_test | ok (added): workspacesdialog.test | |
| Workspace file layout / paths | partial: workspace/paths.go helpers 0% direct | n/a | n/a | n/a | exercised indirectly through catalog and drafts |
| Search, move, delete, rename in tree | ok: facade tests | n/a | ok: workspace_*_test | ok | |
| Drafts and Scratch (create, save, discard, sweep) | ok: drafts_api_test, trash_api_test | n/a | ok: drafts_integration_test, trash_rules_test | ok: sweepdrafts.test | |
| Trash: delete/restore/purge request, flow, folder, notebook, draft | ok: trash_api_test, notebook_api_test | n/a | ok (added): trash_rules_test Restore/Delete/Empty; trash_paths_test | ok (added): trashscreen.mount.test | notebook/flow negatives added |
| Validate, fmt | ok: validate/*, format via Maintenance | ok: validate.txtar, fmt.txtar, fmt_safety.txtar | n/a | ok: problemignore.test | |
| Migrate (`--check`) | partial: Migrations 53% | ok: migrate_test | n/a | n/a | only "current" and "newer format" |
| Ignore problems | ok: ignore_api_test | ok (added): ignore.txtar, exitcode_test | ok: collection_ignored_test | ok: problemignore.test | |
| Scenarios (flowi overlays) | ok: overlay_api_test, flowioverlay tests | ok: overlay.txtar | ok (added): flowi_overlay_service_test | ok: overlaywording.test | bridge methods were untested |
| Git service, merge driver | ok: mergeconflict tests | ok (added): merge_driver.txtar, mergedriver_test | partial: git_service_test; InstallMergeDriver and runGit untested | n/a | |
| Manager: unmount, relocate, save draft, repo advice | ok | n/a | partial: vm tests cover logic, bridge wrappers untested | ok | |

## Added in this change

- lib: `vault/corrupt_test.go` (3 tests, 7 cases), `internal/authx/refusals_test.go` (5 tests), `engine/auth_schemes_test.go` (2 tests,
  6 schemes), `trash_api_test.go` (1), `facade_test.go` Relocate negatives (1).
- cli: scripts `env_manage`, `secret_check`, `workspaces_manage`, `ignore`, `merge_driver` (5 scripts, about 150 assertions);
  `exitcode_test` case.
- app Go: `bridge/flowi_overlay_service_test.go` (4), `bridge/env_save_test.go` (4), `trash_rules_test.go` (1).
- front end: `secretsscreen.mount.test.ts` (6), `trashscreen.mount.test.ts` (5), `workspacesdialog.test.ts` (7).

## Bugs found and fixed

- `cli/internal/cli/exitcode.go`: `flowi ignore add` of an error code (`ErrNotIgnorable`) exited 4 (system error); it is a
  mistake of the caller and now exits 2. Test: `exitcode_test.go` case and `ignore.txtar`.
- `cli/internal/cli/mergedriver.go`: `merge-driver install` wrote `.gitattributes` before registering the driver, so in a
  folder that is not a git repository it left the file and returned an error, and the retry in a repository said the line was
  "already there" and not "commit it". Registration now comes first. Test: `merge_driver.txtar`.

## Needs a decision

- `flowi config set secrets.allowed_hosts '*'` is accepted although `secret allow-host '*'` refuses a bare `*`. The engine
  does not treat `*` as a wildcard, so it has no effect, but the setting validator could refuse it too.
- `flowi workspaces restore` on a workspace that is already listed succeeds ("is listed again"); idempotent, kept as is.
- Gaps left: SigV4 (body hash, session token), Hawk (payload hash, ext), DPoP through the engine; bridge wrappers
  `InstallMergeDriver`, `Relocate`, `SaveDraft`, `RepoAdvice`, `ChooseTelemetry`, `SettingsService.Reset`; `workspace/paths.go`
  helpers; the `migrate` report for an outdated format (no older format exists yet).
- Front end tests for `SettingsScreen`, `TelemetryScreen`, `EnvManageScreen`, `AuthsScreen` rely on source-wiring tests
  only (no mounted test).
