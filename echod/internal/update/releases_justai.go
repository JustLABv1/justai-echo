//go:build !panel

package update

// releases is where JustAI's releases are published. One release carries every Echo's build and root
// filesystem, each under its own key (arch_*.go), so a device takes only what was made for it. TECHO5
// has a project for each kind of device; its releases are not signed by releaseKey and never install here.
const releases = "https://github.com/JustLABv1/justai-echo/releases"
