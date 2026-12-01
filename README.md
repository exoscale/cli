[![Actions Status](https://github.com/exoscale/cli/workflows/CI/badge.svg?branch=master)](https://github.com/exoscale/cli/actions?query=workflow%3ACI+branch%3Amaster)

# Exoscale CLI

Manage your Exoscale infrastructure easily from the command-line with `exo`.


## Installation

Follow the steps for your platform on our [community docs](https://community.exoscale.com/tools/command-line-interface/#installation).


## Configuration

Running the `exo config` command will guide you through the initial configuration.

You can create and find API credentials in the *IAM* section of the [Exoscale Console](https://portal.exoscale.com/iam/keys).

The configuration file and all assets created during `exo` operations will be saved in the following location:

| OS | Location |
|:--|:--|
| GNU/Linux, *BSD | `$HOME/.config/exoscale/` |
| macOS | `$HOME/Library/Application Support/exoscale/` |
| Windows | `%USERPROFILE%\.exoscale\` |

The configuration parameters are then saved in an `exoscale.toml` file with the following minimum format:

```toml
defaultaccount = "account_name"

[[accounts]]
  key = "API_KEY"
  name = "account_name"
  secret = "API_SECRET"
```

The top-level `defaultaccount` parameter selects an entry from `accounts` by
name. Each account supports these parameters:

| Parameter | Description |
|:--|:--|
| `name` | Account profile name. |
| `key` | API key. |
| `secret` | API secret. Use this or `secretCommand`. |
| `secretCommand` | Command and arguments that print the API secret, for example `["pass", "show", "exoscale"]`. |
| `defaultZone` | Default zone for commands that accept `--zone`. |
| `defaultSSHKey` | Default SSH key name for instance and instance pool creation. |
| `defaultTemplate` | Default instance template name. |
| `defaultOutputFormat` | Default output format: `table`, `json`, or `text`. |
| `endpoint` | Override the Exoscale API endpoint. |
| `sosendpoint` | Override the SOS endpoint. The value may contain a `{zone}` placeholder. |
| `customHeaders` | Map of HTTP headers added to API requests. |
| `clientTimeout` | Legacy API timeout in minutes. |
| `environment` | Legacy API environment name. |

The current configuration and configuration file path can be shown with `exo config show`.

When no `endpoint` is configured, the CLI looks up the zone list on `ch-gva-2`,
and retries once on another zone if that fails. A configured
`endpoint` (or `EXOSCALE_API_ENDPOINT`) is always used as is, without fallback:
set it to pin the zone the CLI starts from, for example
`endpoint = "https://api-ch-dk-2.exoscale.com/v2"`.

### Environment variables

Command-line flags take precedence over environment variables. Environment
variables take precedence over values from the selected configuration profile.

| Variable | Description |
|:--|:--|
| `EXOSCALE_ACCOUNT` | Account profile to use. Equivalent to `--use-account`. |
| `EXOSCALE_API_ENDPOINT` | Override the Exoscale API endpoint. |
| `EXOSCALE_API_ENVIRONMENT` | Override the legacy API environment name. |
| `EXOSCALE_API_KEY` | Override the API key. Must be set with `EXOSCALE_API_SECRET`. |
| `EXOSCALE_API_SECRET` | Override the API secret. Must be set with `EXOSCALE_API_KEY`. |
| `EXOSCALE_API_TIMEOUT` | Override the legacy API timeout in minutes. |
| `EXOSCALE_CONFIG` | Path to an alternate configuration file. Equivalent to `--config`. |
| `EXOSCALE_STORAGE_API_ENDPOINT` | Override the SOS endpoint. |
| `EXOSCALE_TIMEOUT` | Per-zone timeout for list operations, for example `15s` or `1m`. Set to `-1s` to disable it. |
| `EXOSCALE_TRACE` | Enable HTTP request and response tracing. Unset it to disable tracing. Trace output may contain sensitive information. |
| `EXOSCALE_ZONE` | Override the default zone. |

For compatibility, the API key can also be read from `EXOSCALE_KEY`,
`CLOUDSTACK_KEY`, or `CLOUDSTACK_API_KEY`. The API secret can also be read from
`EXOSCALE_SECRET`, `EXOSCALE_SECRET_KEY`, `CLOUDSTACK_SECRET`, or
`CLOUDSTACK_SECRET_KEY`. `EXOSCALE_SOS_ENDPOINT` is an alias for
`EXOSCALE_STORAGE_API_ENDPOINT`.

## Usage

The `exo` CLI contains documentation for all of its commands, you can explore them by running `exo help`.
Additional information and tutorials are available [on Exoscale's community website][communitydoc].


## Integrations

### MCP

`exo mcp serve` exposes selected CLI commands as tools over `stdio`. Create,
read, update and delete commands can all be enabled independently. Nothing is
exposed by default. Repeat `--allow-command` with each exact command path.
Groups, aliases, hidden commands, `config` and `mcp` are not accepted.

For example, add this to your MCP client's server configuration:

```json
{
  "mcpServers": {
    "exoscale": {
      "command": "exo",
      "args": [
        "--use-account", "automation",
        "mcp", "serve",
        "--allow-command", "compute instance create",
        "--allow-command", "compute instance list",
        "--allow-command", "compute instance update",
        "--allow-command", "compute instance delete"
      ]
    }
  }
}
```

Use the full path to `exo` if your client cannot find it on `PATH`. Replace
`automation` with a dedicated CLI profile, or use the existing credential
environment variables. The server can list its tools without credentials.
Workers load the profile when a tool is called.

Each enabled command becomes a tool such as `exo_compute_instance_list`.
Tool input has an `arguments` array for positionals and a `flags` object using
long flag names without `--`. Booleans and numbers use JSON types. String slice
and string array flags accept arrays of strings. Other flags use their CLI
string syntax. Framework commands retain positional labels, required/optional
markers and variadic ordering in their schemas. Command-specific validation
stays in the CLI, including flags that change positional requirements.
For example:

```json
{
  "arguments": [],
  "flags": {"zone": "ch-gva-2"}
}
```

Global flags, including `--config`, `--use-account` and `--timeout`, cannot be
changed by tools. Set them when starting the server. Calls run in separate CLI
processes without a shell or interactive stdin, with JSON output enabled.
Quiet mode isn't forced, because it suppresses some command results.
Pass `"force": true` explicitly for commands that require confirmation.
Interactive commands are not supported.

Tool results contain `result` (parsed JSON, or text for commands without JSON
output) and optional `stderr`. Each output stream is capped at 1 MiB, with
`truncated: true` when output was discarded. HTTP tracing is disabled in workers
to avoid returning credential traces.

The allowlist is enforced by the server, not by MCP annotations or client
approval dialogs. It grants the full selected command, including its flags and
local file access. It is not a sandbox and does not redact secrets returned by
an allowed command. Use least-privilege Exoscale IAM credentials and only allow
commands you trust.

`--call-timeout` defaults to `5m`. Timeouts and client cancellation stop the
local process, but do not roll back cloud operations. Check the resource state
before retrying a mutation.

### Fig

When using [Fig](https://fig.io) you can run this command to output Fig completion spec:

```
exo integrations generate-fig-spec
```

## External contributions

- [setup-exoscale](https://github.com/marketplace/actions/setup-exoscale) GitHub action


[releases]: https://github.com/exoscale/cli/releases
[communitydoc]: https://community.exoscale.com/tools/command-line-interface/#configuration
