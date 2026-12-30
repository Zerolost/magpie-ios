set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"
mkdir -p build/full/tests
python3 ci/full/python-assets.py
for script in plugins/library/client.js plugins/gateway/client.js plugins/gateway/keys.js plugins.js pluginpages.js app.js start.js; do
  node --check --input-type=module < "build/core/source/internal/gui/assets/$script"
done
node ci/full/page-files.mjs
node ci/full/search-parity.mjs
node ci/full/catalog.mjs
node ci/full/installed.mjs
bun_version=1.4.2
if ! command -v bun >/dev/null 2>&1 || [[ "$(bun --version)" != "$bun_version" ]]; then
  bun_os=linux
  if [[ "$(uname -s)" == Darwin ]]; then bun_os=darwin; fi
  bun_arch=x64
  case "$(uname -m)" in arm64|aarch64) bun_arch=aarch64 ;; esac
  npm install --prefix "$RUNNER_TEMP/magpie-bun" --ignore-scripts --no-fund --no-audit "@oven/bun-$bun_os-$bun_arch@$bun_version"
  export PATH="$RUNNER_TEMP/magpie-bun/node_modules/@oven/bun-$bun_os-$bun_arch/bin:$PATH"
fi
[[ "$(bun --version)" == "$bun_version" ]]
export MAGPIE_TEST_MIDDLEWARE_TGZ="$RUNNER_TEMP/middleware-param-override-0.1.0.tgz"
curl --fail --silent --show-error --retry 3 --max-time 60 --output "$MAGPIE_TEST_MIDDLEWARE_TGZ" 'https://registry.npmjs.org/@magpie-community/middleware-param-override/-/middleware-param-override-0.1.0.tgz'
export MAGPIE_TEST_ZEN_TGZ="$RUNNER_TEMP/opencode-zen-free-auth-0.1.35.tgz"
export MAGPIE_TEST_GITHUB_TGZ="$RUNNER_TEMP/is-number-98e8ff1.tgz"
curl --fail --silent --show-error --retry 3 --max-time 60 --output "$MAGPIE_TEST_ZEN_TGZ" 'https://registry.npmjs.org/@magpie-community/opencode-zen-free-auth/-/opencode-zen-free-auth-0.1.35.tgz'
curl --fail --silent --show-error --retry 3 --max-time 60 --output "$MAGPIE_TEST_GITHUB_TGZ" 'https://codeload.github.com/jonschlinkert/is-number/tar.gz/98e8ff1da1a89f93d1397a24d7413ed15421c139'
export MAGPIE_TEST_WORKBUDDY_TGZ="$RUNNER_TEMP/workbuddy-0.2.75.tgz"
curl --fail --silent --show-error --retry 3 --max-time 60 --output "$MAGPIE_TEST_WORKBUDDY_TGZ" 'https://registry.npmjs.org/@magpie-community/opencode-workbuddy-auth/-/opencode-workbuddy-auth-0.2.75.tgz'
export MAGPIE_TEST_FINGERPRINT_TGZ="$RUNNER_TEMP/magpie-community-page-fingerprint-0.2.7.tgz"
export MAGPIE_TEST_FINGERPRINT_ORIGINAL_TGZ="$RUNNER_TEMP/magpie-fingerprint-0.2.0.tgz"
curl -fsSL --retry 3 --max-time 90 -o "$MAGPIE_TEST_FINGERPRINT_TGZ" https://raw.githubusercontent.com/magpie-community/plugins/dist/tgz/magpie-community-page-fingerprint-0.2.7.tgz
curl -fsSL --retry 3 --max-time 90 -o "$MAGPIE_TEST_FINGERPRINT_ORIGINAL_TGZ" https://github.com/KaranocaVe/magpie-fingerprint/releases/download/v0.2.0/magpie-fingerprint-0.2.0.tgz
export MAGPIE_TEST_FINGERPRINT_08_TGZ="$RUNNER_TEMP/magpie-community-page-fingerprint-0.2.8.tgz"
curl -fsSL --retry 3 --max-time 90 -o "$MAGPIE_TEST_FINGERPRINT_08_TGZ" https://raw.githubusercontent.com/magpie-community/plugins/dist/tgz/magpie-community-page-fingerprint-0.2.8.tgz
export MAGPIE_TEST_RACCOON_TGZ="$RUNNER_TEMP/magpie-community-opencode-raccoon-auth-0.1.46.tgz"
curl -fsSL --retry 3 --max-time 90 -o "$MAGPIE_TEST_RACCOON_TGZ" "https://raw.githubusercontent.com/magpie-community/plugins/dist/tgz/${MAGPIE_TEST_RACCOON_TGZ##*/}"
export MAGPIE_TEST_FINGERPRINT_09_TGZ="$RUNNER_TEMP/magpie-community-page-fingerprint-0.2.9.tgz"
export MAGPIE_TEST_FINGERPRINT_10_TGZ="$RUNNER_TEMP/magpie-community-page-fingerprint-0.2.10.tgz"
export MAGPIE_TEST_MODEL_QUOTA_TGZ="$RUNNER_TEMP/magpie-community-page-model-quota-0.1.2.tgz"
for fixture in "$MAGPIE_TEST_FINGERPRINT_09_TGZ" "$MAGPIE_TEST_FINGERPRINT_10_TGZ" "$MAGPIE_TEST_MODEL_QUOTA_TGZ"; do
  curl -fsSL --retry 3 --max-time 90 -o "$fixture" "https://raw.githubusercontent.com/magpie-community/plugins/dist/tgz/${fixture##*/}"
done
for fixture in "$MAGPIE_TEST_FINGERPRINT_ORIGINAL_TGZ" "$MAGPIE_TEST_FINGERPRINT_TGZ" "$MAGPIE_TEST_FINGERPRINT_08_TGZ" "$MAGPIE_TEST_FINGERPRINT_09_TGZ" "$MAGPIE_TEST_FINGERPRINT_10_TGZ" "$MAGPIE_TEST_MODEL_QUOTA_TGZ"; do
  if [[ ! -f "$fixture" || ! -s "$fixture" ]]; then
    echo "Missing or empty Fingerprint fixture: $fixture" >&2
    exit 1
  fi
done
test_failure=0
(
  cd build/core/source
  go test -json -count=1 -timeout 3m -tags nogui ./cmd/magpieios
) | tee build/full/tests/plugins.jsonl || test_failure=1
(
  cd build/core/source
  go test -json -count=1 -timeout 3m -tags nogui -run '^(TestIOSCatalogProduction|TestIOSNode22|TestMobileZlib|TestMobileHook|TestMobileProvider|TestIOSNPM|TestIOSGitHub|TestIOSPageDataReferenceAndHistoryQuotas$)' ./internal/plugin
) | tee -a build/full/tests/plugins.jsonl || test_failure=1
(
  cd build/core/source
  go test -json -count=1 -timeout 3m -tags nogui -run '^(TestQuotasOverLAN|TestIOSGatewayBatchSnapshot|TestIOSGatewayRequestEvents|TestIOSGatewayIdleWithoutBackgroundCallbacks|TestIOSGatewayBatchLifecycle|TestIOSGatewayBatchTracksRequestsStartedAfterBegin)$' ./internal/gateway
) | tee -a build/full/tests/plugins.jsonl || test_failure=1
(
  cd build/core/source
  go test -json -count=1 -timeout 3m -tags nogui -run '^(TestIOSFriendKeys|TestIOSWebShareHandler|TestIOSLibrary|TestNativeBank|TestNativeFingerprint|TestMobileMarket|TestIOSRuntimeDiagnostics|TestIOSMobileEditorRows)' ./internal/gui ./internal/library
) | tee -a build/full/tests/plugins.jsonl || test_failure=1
(
  cd build/core/source
  go test -json -count=1 -timeout 3m -tags nogui -run '^(TestIOSWebsiteUsageRoster|TestIOSNotAPIReplyDiagnosticsClassifyResponseBoundaries)$' ./internal/provider
) | tee -a build/full/tests/plugins.jsonl || test_failure=1
(
  cd build/core/source
  go test -json -count=1 -timeout 3m -tags nogui -run '^TestIOSProxy' ./internal/netproxy ./internal/gateway
) | tee -a build/full/tests/plugins.jsonl || test_failure=1
[[ "$test_failure" == 0 ]] || exit 1
python3 - <<'PY'
import json
from pathlib import Path
from typing import Any
path: Path = Path('build/full/tests/plugins.jsonl')
events: list[dict[str, Any]] = [json.loads(line) for line in path.read_text().splitlines() if line.startswith('{')]
results: dict[str, str] = {str(event['Test']): str(event['Action']) for event in events if event.get('Test') and event.get('Action') in {'pass', 'fail', 'skip'}}
passed: list[str] = sorted(name for name, action in results.items() if action == 'pass')
failed: list[str] = sorted(name for name, action in results.items() if action == 'fail')
skipped: list[str] = sorted(name for name, action in results.items() if action == 'skip')
required: set[str] = {
  'TestIOSPrivateNodeSettings','TestIOSPrivateRouting','TestIOSPrivateNodePair','TestTailProxySession','TestTailProxyDestinations',
  'TestIOSWebShareHandlerPackedAssets','TestIOSMobileEditorRows',
  'TestMobileProviderCheckinDispatch','TestMobileProviderAccountMethods','TestMobileProviderCheckRejectsUnreachableFallback',
  'TestIOSNPMRaccoonChatTransport/Checkin','TestIOSNPMNode22ChildProcessDifferential','TestIOSNPMNode22ChildProcessInstalled',
  'TestIOSNPMNode22ChildProcessBoundaries','TestIOSNPMNode22ChildProcessServiceLifecycle','TestIOSNPMNode22ChildProcessExit',
  'TestIOSProxyNoDiscovery','TestIOSProxyExplicit','TestIOSProxyDispatchFailure','TestIOSProxySocketIsolation',
  'TestIOSProxyAccountReuse','TestIOSProxyHandshakeChange','TestIOSProxyHealthRevision','TestIOSProxyProbeLimit','TestIOSProxyLatencyExpiry',
  'TestIOSNPMNodeDataProtocol','TestIOSNPMNodeDataBounds','TestIOSNPMNodeDataIsolation',
  'TestIOSNPMNodeDataPackage','TestIOSNPMNodeDataUnsafeEntries','TestIOSNPMNodeDataConcurrentAppend',
  'TestIOSNPMNodeCryptoVectors','TestIOSNPMNodeCryptoLimits','TestIOSNPMNodeTimerLifetime',
  'TestIOSNPMNodeBuiltins',
  'TestIOSNode22ExportsDifferential','TestIOSNode22CoreModuleDifferential',
  'TestIOSNode22PackageImportsDifferential','TestIOSNode22PackageTargetArrayDifferential',
  'TestIOSNode22PackageSelfReferenceDifferential',
  'TestIOSNPMNodeRuntime',
  'TestIOSNPMNodeWorker',
  'TestIOSPluginBundleNodeBuiltins',
  'TestMobileProviderAuthFailureAndScope',
  'TestMobileProviderCallbackAbortSignal',
  'TestMobileProviderCallbackLoopbackSignal',
  'TestMobileProviderAfterLoginSignal',
  'TestMobileMarketPageFingerprintDetection',
  'TestMobileMarketPageBrowserLink','TestMobileProviderSystemReturn','TestMobileProviderPageAccountBoundary',
  'TestMobileProviderPageCallback','TestMobileProviderBrowserStart','TestMobileProviderImmediateRetry','TestMobileProviderAuthorizationStartRedaction',
  'TestNativeFingerprintModelSelection','TestNativeFingerprintGuards','TestNativeFingerprintHistoryPrivacy','TestNativeFingerprintCachedStatus',
  'TestNativeBankOfflineFallbackAndRepair','TestNativeBankRejectAndPreserve','TestNativeBankReadWhileUpdatingAndCancel','TestNativeBankBoundaries',
  'TestIOSWebsiteUsageRoster',
  'TestIOSNotAPIReplyDiagnosticsClassifyResponseBoundaries',
  'TestIOSNPMCatalogFailureIsolation','TestIOSNPMCatalogInvalidActivation',
  'TestIOSCatalogProductionContextCancelsDuringResolution','TestIOSCatalogProductionResolverMatchesLegacyOutput',
  'TestIOSCatalogProductionResolverKeepsFailureIsolation','TestIOSCatalogProductionHostToolFailureIsolation',
  'TestIOSNPMNodeSocket','TestIOSNPMNodeSocketBoundaries','TestIOSNPMNodeSocketIsolation',
  'TestIOSNPMMovedLocalEntries','TestIOSNPMMovedPathBoundaries','TestIOSNPMMovedSharedPackage',
  'TestIOSNPMMovedRemove','TestIOSNPMMovedFingerprint',
  'TestIOSNPMMovedRunTool','TestIOSNPMMovedLocalReference','TestIOSNPMMovedMissingPackage',
  'TestIOSNPMCatalogMovedContainer','TestIOSNPMCatalogAtomicRead',
  'TestIOSNPMCatalogHotRuntime','TestIOSNPMCatalogRuntimeReuse','TestIOSNPMCatalogRegistryRefresh',
  'TestIOSNPMCatalogRuntimeInterrupted',
  'TestIOSNPMDownloadInterrupted','TestIOSNPMDownloadCancellation','TestIOSNPMDownloadQueueCancellation',
  'TestIOSNPMOptionalDependencyCancellation','TestIOSNPMArchiveTrailer','TestIOSNPMCachedDependencyLimits',
  'TestIOSNPMNodePackageEvents','TestIOSNPMNodeWorkerEvents',
  'TestIOSWebsiteUsageOriginalZIP',
  'TestWebShareAddressDiscoveryFiltersToPrivateLANInterfaces',
  'TestWebShareBusyCountsActiveWorkButNotLongLivedIdleRequests',
  'TestWebShareConfigPersistsOnlyAddressAndPort',
  'TestIOSWebShareHandlerAllowsAuthenticatedLANPeerWithoutClientCertificate',
  'TestIOSWebShareHandlerServesPageAndAPIToSeparateBrowsers',
  'TestIOSGatewayBatchSnapshot',
  'TestIOSGatewayRequestEvents',
  'TestIOSGatewayIdleWithoutBackgroundCallbacks',
  'TestIOSGatewayBatchLifecycle',
  'TestIOSGatewayBatchTracksRequestsStartedAfterBegin',
  'TestIOSLibraryPackages',
  'TestIOSLibraryLoopbackOnly',
  'TestIOSLibraryAttachment',
  'TestIOSLibrarySkillImport',
  'TestIOSLibrarySkillInvalidInput',
  'TestIOSPluginImportRejectsBeforeListMutation',
  'TestIOSPluginImportRunsAndIsIdempotentAcrossOffOn',
  'TestIOSPluginBundleRejectsUnsafeZIPEntries',
  'TestIOSPluginBundleRejectsInvalidManifestAndSource',
  'TestIOSPluginBundleEnforcesZIPSizeAndEntryLimits',
  'TestIOSPluginBundleBuildMatchesProviderHostContract',
  'TestIOSPluginBundleProviderRoundTrip',
  'TestIOSPluginBundleStandaloneAndWrapped',
  'TestMobileMarketAddInvokeRemove',
  'TestIOSRuntimeDiagnosticsGenerationAndCapacity',
  'TestMobileMarketNPMMiddlewareTransformsRequestAndRemoves',
  'TestMobileProviderEntryUsesGeneratedServerExport',
  'TestMobileProviderEntryPrefersExportsRootToLegacyMain',
  'TestMobileProviderCustomLoaderFetchReturnsPluginResponse',
  'TestMobileProviderFactoryStaticModelsAPIKeyAndLoader',
  'TestMobileProviderBundleToolLoadsAndRunsWithoutProvider',
  'TestMobileProviderFetchRequestUsesGoHTTP',
  'TestMobileProviderCallAPIKeyLoadAndFetch',
  'TestMobileProviderOAuthLoopbackAndRSA',
  'TestMobileProviderRSARawPaddingRoundTrip',
  'TestIOSNPMVersionRangeSemantics',
  'TestIOSNPMDependencyAlias',
  'TestIOSNPMTarballRejectsPackageEscape',
  'TestIOSNPMVerifiesRegistryIntegrity',
  'TestIOSNPMBundleDigestIncludesPackageIdentity',
  'TestIOSGitHubSpecParser',
  'TestIOSGitHubPAXGlobalHeader',
  'TestIOSGitHubRealArchive',
  'TestIOSNPMNodeFSBundle',
  'TestIOSNPMZenFreeDiscovery',
  'TestIOSNPMRaccoonChatTransport',
  'TestMobileProviderHTTPModules',
  'TestMobileProviderHTTP2AndDNS',
  'TestIOSNPMFSMetadataAndTemporaryDirectories',
  'TestIOSNPMFSCallbackMethods',
  'TestIOSNPMFSFileHandleAndStreamsDifferential',
  'TestIOSNPMFSFileHandleBoundaries',
  'TestIOSNode22ReadlineDifferential',
  'TestIOSNode22ExtraBuiltinsDifferential',
  'TestMobileProviderTracePairsRetryAndChildRequests',
  'TestMobileProviderTraceLoaderFailuresBeforeTransport',
  'TestMobileProviderTraceBuildAndCancellation',
  'TestMobileProviderTracePartialWritesAndReadErrors',
  'TestMobileZlibFormats',
  'TestMobileZlibLimits',
  'TestMobileZlibRuntime',
  'TestMobileZlibWebStreamsRuntime',
  'TestIOSNPMPageDataPersistenceAndIsolation',
  'TestIOSPageDataReferenceAndHistoryQuotas',
  'TestMobileMarketPageFingerprintGatewayHTTP',
  'TestMobileMarketPageFingerprintProxy',
  'TestMobileMarketPageNodeService',
  'TestMobileMarketPageFingerprintReferenceIntegrity',
  'TestMobileMarketPageFingerprintReferenceSourceBounds',
  'TestMobileMarketPageFingerprintReferenceAtomicConcurrent',
  'TestIOSNPMPageFingerprintDist',
  'TestIOSNPMPageFingerprintCommunity08',
  'TestIOSNPMPageFingerprintOriginal',
  'TestMobileMarketPageLifecycle',
  'TestMobileMarketPageServiceUI',
  'TestMobileMarketPageRequestDispatch',
  'TestMobileHookEntryUsesPackageHookPath',
  'TestMobileHookEntryRejectsOutsidePackage',
  'TestIOSNPMDesktopServiceUnsupported',
  'TestIOSNPMWorkerExecution',
  'TestIOSNPMWorkerLoopback',
  'TestIOSNPMWorkerBoundaries',

  'TestIOSGitHubArchiveStripsSingleRoot',
  'TestIOSGitHubArchiveRejectsSymlinks',
  'TestIOSGitHubPackageNameResolvesRegisteredBundle',
  'TestMobileProviderRespectsRefreshScope',
  'TestIOSPluginImportAcceptsDefaultHooksStrategiesAndUsage',
  'TestIOSBunHooksTypeScriptExecutes',
  'TestIOSBunToolsTypeScriptExecutes',
  'TestIOSBunHookPreservesProtectedFields',
  'TestIOSBunHookTimeoutReturnsOriginalRequest',
  'TestIOSBunToolFactoryUsesIsolatedFileStateDuringValidation',
  'TestIOSBunToolsOptionalAndDefaultParameters',
  'TestIOSBunToolsServerExports',
  'TestIOSBunResponseHookUsesConfiguredTimeout',
  'TestIOSBunResponseHookTimeoutIsRecorded',
  'TestQuotasOverLAN'
}
import os
required.update({'TestIOSFriendKeys', 'TestIOSNPMHostedModule', 'TestIOSNPMNodeTLSClient', 'TestIOSNPMNodeTLSPolicy', 'TestIOSNPMNodeTLSHandshake', 'TestIOSNPMNodeTLSCancel'})
if os.environ.get('MAGPIE_IOS_PYTHON') == '1':
  required.update({'TestIOSNPMPythonValidation', 'TestIOSNPMPythonOffline'})
missing = sorted(required.difference(passed))
rejected = [(event['Test'], event['Action']) for event in events if event.get('Test') and event.get('Action') in {'skip', 'fail'}]
if missing or rejected or not passed:
  raise SystemExit(f'Go tests missing a pass: {missing}; skipped or failed: {rejected}')
if not any(event.get('Action') == 'pass' and not event.get('Test') for event in events):
  raise SystemExit('Go package did not pass')
summary: dict[str, Any] = {'runtime': 'pinned Bun 1.4.2 reference and iPhone-compatible moejs host', 'bun_version': '1.4.2', 'reference_scope': 'TypeScript module loading and simple output only', 'passed': len(passed), 'failed': len(failed), 'skipped': len(skipped), 'required': sorted(required), 'tests': passed}
Path('build/full/tests/plugin-summary.json').write_text(json.dumps(summary, ensure_ascii=False, indent=2) + '\n')
print(summary)
PY
