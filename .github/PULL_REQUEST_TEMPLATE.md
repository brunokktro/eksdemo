<!-- Read CONTRIBUTING.md first: it says what a pull request has for each kind of change. -->

## What this does, and why

<!-- One or two sentences. What a person sees that they did not see before. -->

Closes #

## How it was tested

<!-- The commands you ran and what you saw. For an install, an uninstall, a create or a delete: on a real cluster. -->

- Region and Kubernetes version:
- Kind of cluster: <!-- managed node groups, EKS Auto Mode, or both -->
- What was checked: <!-- an HTTP answer, a node Ready, the output of a command -->
- After the uninstall or the delete: <!-- what is left: it should be nothing -->

## Checklist

- [ ] `make check` passes
- [ ] A test covers the change: it fails without it
- [ ] The documentation is in this pull request: the README row, the page in `docs/`, the changelog line
- [ ] For a demo: `checked` in `pkg/demo/demos.yaml` lists only the kinds of cluster it was run on
- [ ] One change only
