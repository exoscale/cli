# Contributing

Thanks for taking the time to contribute!

Before opening anything, search [existing issues](https://github.com/exoscale/cli/issues) to avoid duplicates, and use the [issue templates](.github/ISSUE_TEMPLATE) when reporting a bug or requesting a feature.


## Code

`AGENTS.md` documents the project's coding conventions. It is written for LLM agents but applies to human contributors as well. The most important rules:

- New commands must use the struct-based framework (`RegisterCLICommand` in `pkg/clicmd`), not the legacy flat `cobra.Command` style.
- One package per command group, commands named `<group>_<verb>.go`. See [the folder layout section](/AGENTS.md#folder-layout).
- Deprecations go through `clicmd.Deprecate`, not by editing help strings.


## Testing

Build the binary and run the linter and unit tests with:
```shell
make build
make lint
make test-verbose
```

End-to-end behaviour is covered by [txtar](https://pkg.go.dev/golang.org/x/tools/txtar) scenarios under `tests/e2e/`. See [its README](/tests/e2e/README.md) for details.

Every user-facing change must have one or more corresponding changes in a txtar scenario. If you don't have credentials to run `with-api` tests against real Exoscale infrastructure, mention it in the pull request and a maintainer will run them for you.

Mocks and small local HTTP fakes are fine for testing CLI behaviour, including API call orchestration, error handling and cancellation.
End-to-end and acceptance tests that validate integration with Exoscale services must use the real API.


## Commit hygiene

Follow the [Conventional Commits](https://www.conventionalcommits.org/) format. Commit messages and pull request titles should be of the form:

```
<type>(<component>): <short imperative summary>
```

- `type` is one of `feat`, `fix`, `refactor`, `build`, `docs`, `ci`, `test` or `chore`.
- `component` is the affected command group or area, e.g. `compute`, `sks`, `storage`, `dbaas`.

Examples:
```
feat(compute): add security-group update command
feat(sks): VPC and ip-forwarding support on Nodepools
docs: document config and environment variables
```


## Pull requests

- Ensure the [testing commands](#testing) succeed on your local machine before opening a pull request.
- Keep pull requests small and focused on a single change. Purely stylistic refactors are best proposed as issues first.
- The pull request title should follow the [commit message format](#commit-hygiene), e.g. `feat(compute): add security-group update command`.
- Fill in the [pull request template](.github/pull_request_template.md), including the "Testing" section that describes how the change was verified.
- Add a [changelog entry](#changelog) as part of the pull request.


## Changelog

Every user-visible change must have one entry in [`CHANGELOG.md`](/CHANGELOG.md), under the `## Unreleased` section at the top. Leave already released sections untouched.

Pick the category that matches your change:

| Category | When to use it |
|:--|:--|
| Breaking changes | Existing behaviour or commands change in a way that affects current usage |
| Features | New commands or flags |
| Improvements | General enhancements to the user experience, e.g. better output, improved performance |
| Bug fixes | Wrong or unexpected behaviour corrected |
| Internal | Refactors and other changes with no user-visible impact |

The entry format is:
```
- <area>: <what changed, from the user's point of view> (#<PR number>)
```

- `area` is the affected command group, e.g. `compute`, `sks`, `storage`, `dbaas`, etc.
- Name commands in full, such as `exo compute instance-pool show`.
- Omit the entry entirely if the change has no user-visible effect and isn't worth an `Internal` note.
- If more than one PR is related to a single change, mention all PRs under the same entry separated by a comma.

Example:
```
- compute: add `exo compute security-group update` command (#981)
- api: add `exo api list-sks-nodepool-templates` to list the available SKS Nodepool Templates (#954)
```


## LLM assistance

If you used an LLM assistant for the change, mention it in the pull request description. Keep in mind that you should be able to explain and adjust every part of the change yourself, and communication in the pull request is expected to come from you, not from an LLM.
