# Contributing Guidelines

A contribution to `eksdemo` is a pull request. There is no board to follow and no meeting to attend: fork the
repository, make the change, and send it. What a pull request needs is that the next person can understand it and
run it, so it brings its test and its documentation with the code.


## What a pull request has

| The change | Code | Test | Documentation |
|---|---|---|---|
| A fix | The fix, and nothing next to it | A test that fails without the fix | A line under "Fixed" in [CHANGELOG.md](CHANGELOG.md) when a person can see the difference |
| A new application, `eksdemo install <name>` | A package in `pkg/application/<name>/`, added to `cmd/install/install.go` and `cmd/install/uninstall.go`. The version is pinned, with the date in a comment | A test of what it renders: the values of the chart or the manifest | A row in the Application Catalog of [README.md](README.md), and a page in `docs/` when it takes more than one command to see it work |
| A new demo | An entry in `pkg/demo/demos.yaml`: what it shows, the kind of cluster, the steps, the commands to look at it | The tests of `cmd/` and `pkg/demo/` already check the entry against the commands and the README | A row in the Demo recipes of [README.md](README.md) with the same name, a tutorial in `docs/`, and an entry in `DEMO_LOGOS` of `website/hooks.py` (an empty list when there is no logo) |
| Documentation | | | The page. The site is built from the README and `docs/`, so a link written for GitHub works there too |

One change per pull request. A fix and a new application are two pull requests.


## Run it on a real cluster

A change to an install, an uninstall, a create or a delete is run on a real EKS cluster before it is sent. Here
"validated" means that the commands were run and a result was seen, such as an HTTP answer or a node that became
Ready. An install that ends with no error does not count. The uninstall is part of the run: it leaves nothing.

Say in the pull request what you ran: the Region, the Kubernetes version, the kind of cluster (managed node groups
or EKS Auto Mode), and what you saw. [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md) shows the level of detail.

A demo says where it runs. In `pkg/demo/demos.yaml`, `checked` lists the kinds of cluster where it was run and
passed, and a test fails for a demo that is meant for a kind and has no run on it. Write only the kinds you ran. If
you could run one of the two, say so in the pull request: the other run is made before the merge.


## Checks before you send

```bash
make check
```

It runs `gofmt`, `go vet`, the tests and `golangci-lint` on the lines you changed. It needs Go at the version of
`go.mod` and [golangci-lint](https://golangci-lint.run/) 2. No workflow runs these on a pull request: the same
checks are run by hand before the merge, so a pull request that passes them here is not sent back for them.

For a change to the README or to `docs/`, build the site, which stops on a broken link:

```bash
python3 -m venv .venv && .venv/bin/pip install -r website/requirements.txt
.venv/bin/mkdocs build --strict
```


## Commits and the pull request

* The first line of a commit says the kind of change, where, and what: `fix(delete cluster): ...`,
  `feat(install): ...`, `docs: ...`. The body says why, and what was measured.
* The pull request fills the template: what it does and why, the issue it closes, and how it was tested.
* Work against the latest `main`. For a large change, open an issue first, so that your time is not wasted.


## Reporting Bugs/Feature Requests

Use the issue forms of the repository. Check the open issues, and the ones closed recently, first.

A bug report says the version (`eksdemo version`), the command, what you expected and what happened, and the kind of
cluster. A request for an application or a demo says what a person would see with it, and where the project
publishes its chart or its manifests.


## Finding contributions to work on
The open issues are the list. The ones labeled "good first issue" are a good place to start.


## Code of Conduct
This project has adopted the [Amazon Open Source Code of Conduct](https://aws.github.io/code-of-conduct).
For more information see the [Code of Conduct FAQ](https://aws.github.io/code-of-conduct-faq) or contact
opensource-codeofconduct@amazon.com with any additional questions or comments.


## Security issue notifications
If you discover a potential security issue in this project we ask that you notify AWS/Amazon Security via our [vulnerability reporting page](http://aws.amazon.com/security/vulnerability-reporting/). Please do **not** create a public github issue.


## Licensing

See the [LICENSE](LICENSE) file for our project's licensing. We will ask you to confirm the licensing of your contribution.
