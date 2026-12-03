package keel

// HelmHook is a helm hook name. Its value equals the helm.sh/hook annotation
// value, so chart templates can use the same string for the annotation and the
// container args.
type HelmHook string

// Helm hook names, see https://helm.sh/docs/topics/charts_hooks/.
const (
	HelmHookPreInstall   HelmHook = "pre-install"
	HelmHookPostInstall  HelmHook = "post-install"
	HelmHookPreUpgrade   HelmHook = "pre-upgrade"
	HelmHookPostUpgrade  HelmHook = "post-upgrade"
	HelmHookPreDelete    HelmHook = "pre-delete"
	HelmHookPostDelete   HelmHook = "post-delete"
	HelmHookPreRollback  HelmHook = "pre-rollback"
	HelmHookPostRollback HelmHook = "post-rollback"
	HelmHookTest         HelmHook = "test"
)
