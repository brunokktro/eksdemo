# github.com/twinj/uuid (in-repo copy)

Unmodified source of `github.com/twinj/uuid` at commit `89173bcdda19` (October 2015), MIT license, see `LICENSE`.
Test files are left out.

It is here because the AWS Session Manager plugin, which `eksdemo` uses as a library for `ssm-session` and
`connect vscode`, imports this package, and its upstream repository is no longer available. Without this copy the
build only works through a Go module proxy that still has the module cached. `go.mod` points to this folder with a
`replace` directive.
