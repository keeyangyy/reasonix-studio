---
owner: "@keeyangyy"
status: active
reviewed: 2026-12-02
---

# Studio release runbook

Workflow: `.github/workflows/release.yml` cuts the tag; `.github/workflows/build-release-windows.yml` builds, signs and publishes. Trigger: dispatch `Release` with a semver.

## 1. Owner

| Role | Person | Responsibility |
| --- | --- | --- |
| Release owner | @keeyangyy | Decides the version, writes the notes, dispatches the release, verifies, recovers. |

## 2. Preconditions

| ID | Check | Command |
| --- | --- | --- |
| P1 | The release commit is the fetched head of `origin/main`. | `git fetch origin main && git rev-parse origin/main` |
| P2 | `Studio` succeeded on that commit. A flaky job is rerun, not ignored. | `gh run list --branch main --commit <sha> --json name,conclusion` |
| P3 | `release-notes/studio/X.Y.Z.md` is in that commit. | `git cat-file -e <sha>:release-notes/studio/X.Y.Z.md` |
| P4 | The version is valid semver and above the latest tag. | `git tag -l 'studio-v*' --sort=-v:refname \| head -1` |
| P5 | The Windows signing mode is known. `true` signs with Certum and blocks the release if signing fails; anything else ships unsigned and the body says so. | `gh variable list \| grep STUDIO_SIGNING` |

## 3. Steps

1. Gather `release-notes/studio/unreleased/*.md` (one file per pull request, named by its number) into `release-notes/studio/X.Y.Z.md`, `git rm` the fragments in the same commit, and push to `main`.
2. Wait until P2 holds for the commit that contains the notes.
3. Dispatch the release workflow:

   ```bash
   gh workflow run release.yml --ref main -f version=X.Y.Z
   ```

   `release.yml` verifies the commit is documentation only, waits for the commit's `Studio` run to turn green, creates the annotated tag `studio-vX.Y.Z`, and pushes it. The tag push starts the build.

4. Watch the run until it finishes:

   ```bash
   RUN=$(gh run list --workflow build-release-windows.yml --limit 1 --json databaseId --jq '.[0].databaseId')
   gh run watch "$RUN" --exit-status
   ```

Jobs in the run:

| Job | Does | Gate |
| --- | --- | --- |
| `resolve` | Validates the tag shape and that the commit is on `main`. | fails on any other ref |
| `signing-contract` | Validates `.signpath/contracts/release-signing.yml` against the workflows that reach the Certum credentials. | fails on an undeclared signing workflow |
| `build` | Builds windows/amd64 and windows/arm64 (arm64 on a native `windows-11-arm` runner). With signing on, each leg uploads its bundle instead of packaging it. | none |
| `windows-sign-payload` | Only with `STUDIO_SIGNING_ENABLED=true`. Refuses a bundle whose PE files differ from the declared list or are not all the leg's architecture, signs the release PE files, verifies them, and records a digest of the signed tree. | shared concurrency group `certum-signing`, environment `studio-release` |
| `windows-package` | Builds each architecture's installer and zip from its signed tree as it came. | none |
| `windows-verify-package` | Checks the payload against the recorded digest, unpacks the zip and the installer, and outputs the SHA-256 of both packages. | none |
| `windows-sign-installer` | Requires both packages to hash to the checked values, signs the installer, verifies its signature, and outputs its SHA-256. | shared concurrency group `certum-signing`, environment `studio-release` |
| `windows-install-smoke` | Runs `scripts/install-smoke.ps1` with each architecture's installer: silent per-user install, checks the installed tree, uninstalls. | `publish` waits for it |
| `cli` | Builds the Windows CLI archives and `SHA256SUMS`. | fails on a missing archive |
| `publish` | Renders the notes, minisigns the artifacts, writes `latest.json`, creates the GitHub release, then writes the catalog to the `studio-latest` anchor. | environment `studio-release`; skipped unless the install smoke and all four Windows signing jobs succeeded, or signing is off |

The `studio-release` environment allows the `studio-v*` tag. It has no required reviewer.

## 4. Verification

| ID | Expected | Command |
| --- | --- | --- |
| V1 | The release carries the Windows installers, portable archives, CLI archives, `SHA256SUMS`, `latest.json`, `notes.md` and their `.minisig` files. A stable tag is GitHub latest when it is the highest stable tag; a candidate is a prerelease. | `gh release view studio-vX.Y.Z --json isPrerelease,assets --jq '.isPrerelease, (.assets \| length)'` |
| V2 | The catalog lists the new version first. | `curl -s https://github.com/keeyangyy/reasonix-studio/releases/download/studio-latest/versions.json \| jq -r '.versions[0].tag'` |
| V3 | The version manifest is served from its release. | `curl -sI https://github.com/keeyangyy/reasonix-studio/releases/download/studio-vX.Y.Z/latest.json \| head -1` |
| V4 | The body contains the version notes and the standing install text. | `gh release view studio-vX.Y.Z --json body --jq .body` |
| V5 | The manifest carries both Windows platforms, each resolving to its own installer. | `curl -s https://github.com/keeyangyy/reasonix-studio/releases/download/studio-vX.Y.Z/latest.json \| jq -r '.platforms["windows-amd64"].url, .platforms["windows-arm64"].url'` |
| V6 | The arm64 installer is signed, and every PE image in it is ARM64 except the 32-bit `resources/elevate.exe` and uninstaller. | On Windows: `Get-AuthenticodeSignature ReasonixStudio-windows-arm64-installer.exe`, then `node desktop/electron/packaging/pe.js <unpacked-zip-dir> arm64`. |
| V7 | `windows-install-smoke` ran both legs and `windows-sign-payload` / `windows-sign-installer` each show an amd64 and an arm64 leg. | `gh run view <run> --json jobs --jq '.jobs[] \| select(.name \| test("Windows\|Certum")) \| "\(.name) \(.conclusion)"'` |

## 5. Recovery

| Symptom | Cause | Action |
| --- | --- | --- |
| No run appears, or a rerun ends in `startup_failure` with no jobs. | GitHub Actions runner outage. | Wait for queued runs to drain, then `gh workflow run build-release-windows.yml --ref main -f tag=studio-vX.Y.Z`. |
| A build or publish step failed. | Workflow or runner fault. | Fix on `main` if needed, then dispatch the same tag. |
| A signing job fails with an error titled `studio-signing.*`. | A credential or an expected-signer variable is missing or malformed. | Fix it (section 7), then dispatch the same tag. |
| A signing job fails at `Connect to Certum` or `Sign the executables`. | SimplySign login, OTP or certificate problem. | Run the smoke test (section 7). To ship unsigned instead, set `STUDIO_SIGNING_ENABLED=false` and dispatch. |
| One architecture's signing leg failed. | The legs are independent and serial. | Rerun the failed jobs only (`gh run rerun <run> --failed`); a rerun the next day may fail on an expired artifact, so start the whole run again instead. |
| `publish` created the release but the catalog was not updated. | The catalog step failed after publication. | Dispatch the same tag; `publish` replaces the assets and rewrites the catalog. |
| The body is missing or wrong. | Notes are read from the tag's commit, not the branch. | `gh release edit studio-vX.Y.Z --notes-file <file>`; append the standing text from the previous body. |
| The tag points at the wrong commit and `publish` has not run. | Tagging error. | `git push origin :refs/tags/studio-vX.Y.Z`, delete the local tag, restart at step 3. |
| The tag points at the wrong commit and `publish` has run. | Tagging error after release. | Do not move the tag. Release the next patch version. |

## 6. Release note format

File: `release-notes/studio/X.Y.Z.md`, without the tag's `v`. Language: Chinese, then English (R6). Enforced by `release-note` and `doc-prose`.

| ID | Rule |
| --- | --- |
| R1 | The first line is a one-sentence summary. No other paragraph. |
| R2 | Group headings are `## 新增`, `## 变更`, `## 修复`, `## 移除`, `## 升级须知`, in that order, omitting empty ones. No deeper headings. |
| R3 | One change is one list item within 200 display columns. |
| R4 | Every item names its issue (`#123`), pull request or commit. |
| R5 | Describe what the user observes. The explanation belongs in the linked commit. |
| R6 | The same notes follow in English after a `---` line and the `<!-- lang:en -->` marker, under `## New`, `## Changed`, `## Fixed`, `## Removed`, `## Upgrade notes`, with the same items and references; R1 to R5 apply to each language. |

The published body is rendered, not copied:

| Reference | Rendered as |
| --- | --- |
| `#N`, a pull request | `#N by @author` |
| `#N`, an issue closed by merged pull requests | `#N fixed in #M by @author` |
| `#N`, an issue fixed by a direct push; a commit; a bot author | as written |
| `#N`, a discussion or no such number | as written, with a warning |

The repository owner and any login in `RELEASE_CREDIT_EXCLUDE` (comma separated) are treated like bots: never named in an item or in the list.

A `## 贡献者` list of the credited authors closes the Chinese part, and a `## Contributors` list closes the English part. A `#N` counts only at a line start or after whitespace, `(`, `（`, `、`, `，` or `,`, and never in code, an HTML comment or a link target. Write colours such as `#333` in a code span.

A lookup GitHub refuses, or cannot answer after retries, fails `publish` with a `release_credits.*` code. Preview with `node scripts/studio-release-notes.mjs release-notes/studio/X.Y.Z.md /tmp/notes.md`; it reads `GH_TOKEN`, else `gh auth token`.

```markdown
本版修复读图模型误报看不到图，并让被 ACL 残留阻塞的 Windows 安装恢复启动。

## 修复

- 读图模型不再声称看不到已附加的图片 (44150b0aa)
- Windows 安装目录带 AppContainer 包 SID 授权时窗口可以正常打开 #10435
```

## 7. Windows signing

Windows builds are signed through Certum SimplySign cloud signing with the project's certificate, the same account and certificate 1.x releases use.

| Rule | Detail |
| --- | --- |
| Signing authority | The private key stays in Certum's cloud, but whoever holds the three secrets can sign. |
| Default | Off until `STUDIO_SIGNING_ENABLED` is `true`; until then releases ship unsigned and the body says so. |
| Fail closed | With the switch on, a missing value or a failed signature blocks `publish`. |

| Name | Kind | Content |
| --- | --- | --- |
| `CERTUM_USERNAME` | repository secret | SimplySign account shared with 1.x |
| `CERTUM_OTP_URI` | repository secret | the complete `otpauth://totp/...` provisioning URI shared with 1.x |
| `CERTUM_KEY_ID` | repository secret | the certificate's 40-character SHA-1 thumbprint shared with 1.x |
| `STUDIO_SIGNING_SUBJECT` | variable | the certificate subject every signed executable must carry, exactly as the smoke test reports it |
| `STUDIO_SIGNING_ENABLED` | variable | `true` turns signing on |

Prerequisites. The environment alone does not confine the secrets: its deployment rule admits any `studio-v*` tag, and without a ruleset anyone with write access can push one, or edit a workflow on a branch the rule admits. Before enabling, the maintainer decides on:

| Setting | Effect |
| --- | --- |
| A tag ruleset on `studio-v*` restricting creation, update and deletion to maintainers | Only maintainers can start a signing release. |
| A required reviewer on `studio-release` | Every job that reads the secrets waits for a person; a release then asks for approval at each signing job and at `publish`. |
| `studio` branch protection requiring review | The workflow and scripts that do the signing change only through review. |

To enable signing:

1. Confirm the three repository secrets hold the project certificate; both lines read them, so replacing one changes 1.x too:

   ```bash
   gh secret set CERTUM_USERNAME
   gh secret set CERTUM_OTP_URI
   gh secret set CERTUM_KEY_ID
   ```

2. Run the smoke test. It signs two probes, publishes nothing, and writes the signer's subject, issuer, thumbprint and timestamp to the job summary:

   ```bash
   gh workflow run studio-certum-signing-smoke.yml --ref studio
   ```

3. Copy the subject from that summary, character for character: `gh variable set STUDIO_SIGNING_SUBJECT --body '<subject>'`.
4. Run the smoke test again. It now fails unless the signer's subject matches.
5. `gh variable set STUDIO_SIGNING_ENABLED --body true`. From the next release on, the four Windows signing jobs must succeed before `publish` runs, and the body states that Windows is signed. A missing secret or subject fails the release with an error titled `studio-signing.*`.

What is signed:

| File | Signed by | Why |
| --- | --- | --- |
| The release PE files | the project | Windows loads each one, and Smart App Control judges an unsigned DLL on its own reputation. |
| `d3dcompiler_47.dll` | Microsoft, left as shipped | Verified to carry a trusted, timestamped signature from an `O=Microsoft Corporation` signer under a Microsoft PCA, chaining to Microsoft Root Certificate Authority 2010 by thumbprint. |
| The installer | the project | Signed only after `windows-verify-package` has matched its contents. |
| `resources/elevate.exe` | nobody | `windows-package` writes it after the payload is signed; its SHA-256 is pinned instead. |
| The NSIS uninstaller | nobody | electron-builder signs it only through an in-process hook, which would put the session in the packaging job. |

The PE files are declared in `scripts/windows-signing-lib.ps1`. A PE file is a `.exe`, `.dll` or `.node` file, or any file with an `MZ` header.

A bundle holding a PE file the list does not name fails with `studio-signing.undeclared-pe`, and one missing a listed file with `studio-signing.missing-pe`. A person adds it to the right list.

The release PE files:

- `Reasonix Studio.exe`, `resources/bin/reasonix-studio-host.exe`, `resources/bin/cua-driver.exe`
- `dxcompiler.dll`, `electron_wer.dll`, `ffmpeg.dll`, `vk_swiftshader.dll`, `vulkan-1.dll`

| Rule | Detail |
| --- | --- |
| Embedded signature only | Verification reads each file's embedded signature through SignTool. `Get-AuthenticodeSignature` answers from the Windows catalog for `d3dcompiler_47.dll`. |
| `elevate.exe` pin | The hash belongs to the electron-builder in the lockfile. An upgrade that changes it fails `windows-verify-package`; review the new file and update the pin. |
| One architecture | The installer must carry exactly one application archive: `app-64.7z` for amd64, `app-arm64.7z` for arm64. |
| Architecture of the files | Every PE image in a signed tree and in the installed tree is built for the leg's architecture; only the installer-written 32-bit `resources/elevate.exe` differs. |
| arm64 packing filter | The arm64 installer is packed with `ELECTRON_BUILDER_7Z_FILTER=BCJ`. 7-Zip's default ARM64 filter produces an archive the NSIS extractor cannot decode: the installer exits 0 and installs no executable. The package check cannot see this, because it unpacks with the runner's newer 7-Zip, so `windows-install-smoke` runs the installer. |
| Installer code | The NSIS code comes from `windows-package`. Its application tree is checked; its installer logic is not. |

How the payload is carried from signing to publishing:

| Check | Where | Refuses |
| --- | --- | --- |
| Digest of every file in the signed tree, recorded as a job output of `windows-sign-payload` | `windows-verify-package` | a payload artifact replaced after signing |
| The zip's tree equals the payload, file for file | `windows-verify-package` | a file added, dropped or changed while packaging, PE or not |
| The installer's `app-64.7z`, unpacked with the runner image's 7-Zip, equals the payload plus the pinned `resources/elevate.exe` | `windows-verify-package` | the same, inside the installer |
| Both packages hash to the values `windows-verify-package` output | `windows-sign-installer`, before connecting | a package replaced after it was checked |
| The downloaded installer hashes to `windows-sign-installer`'s output and the zip to `windows-verify-package`'s, and nothing else is in the artifact | `publish` | a Windows artifact replaced after signing; fails with `studio-signing.package-hash-mismatch`, `package-hash-missing` or `package-set-mismatch` |

The SimplySign session can sign for any process on its runner while it is up. The two signing jobs therefore check out only the workflow's own commit, install no toolchain, parse no archive, and stop SimplySign after signing.

`windows-package` runs electron-builder and `windows-verify-package` unpacks its output, each on a separate runner with no secrets.

Studio and 1.x signing jobs and smoke tests share the concurrency group `certum-signing`: they run one at a time, so no two runs hold the shared SimplySign session at once.

## 8. Reference

| Name | Kind | Used by |
| --- | --- | --- |
| `CERTUM_USERNAME`, `CERTUM_OTP_URI`, `CERTUM_KEY_ID` | repository secret | Windows Authenticode signing (section 7) |
| `STUDIO_SIGNING_ENABLED` | variable | Windows signing switch |
| `STUDIO_SIGNING_SUBJECT` | variable | the signer subject every signed executable must carry; required when signing is on |
| `MINISIGN_PRIVATE_KEY`, `MINISIGN_PASSWORD` | secret | detached signatures verified by the updater |

### Published assets

| Release | Assets | Purpose |
| --- | --- | --- |
| `studio-vX.Y.Z` | `ReasonixStudio-windows-<arch>-installer.exe`, `ReasonixStudio-windows-<arch>-portable.zip`, `reasonix-windows-<arch>.zip`, `SHA256SUMS`, `latest.json`, `notes.md`, and every `.minisig` | the version a client installs |
| `studio-latest` | `versions.json`, `versions.json.minisig` | the rollback catalog every client reads |

`latest.json` keys `platforms` as `<GOOS>-<GOARCH>`. Windows updates by running the next installer; the portable archive is a download only and is never listed as a platform asset. A missing platform key fails staging with `update.no_package` naming the release page.
